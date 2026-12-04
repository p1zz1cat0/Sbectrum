package core

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

// Wiki writes the file bytes without parsing or adding text.
func Wiki(path string, output io.Writer) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = io.Copy(output, file)
	return err
}

// wikiDir returns the archive directory, normally ~/.sbectrum/wiki.
func wikiDir() (string, error) {
	dir, err := ensureGlobalConfigDir()
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "wiki")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	return dir, nil
}

// ArchiveWikiPage copies a page into the wiki archive and returns the stored
// path. The page name holds the local date and the page title. The copy starts
// with an HTML comment that holds the absolute source path; the page renderer
// drops raw HTML, so the comment never shows on the web page.
//
// A page with the same name and the same bytes reuses its stored file. A page
// with the same name but other bytes gets a numbered suffix, so no page is lost.
// The archive never removes old pages.
func ArchiveWikiPage(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return "", err
	}
	dir, err := wikiDir()
	if err != nil {
		return "", err
	}
	if filepath.Dir(abs) == dir {
		return abs, nil
	}
	stored := "<!-- source: " + abs + " -->\n\n" + string(data)
	base := time.Now().Format("2006-01-02") + "-" + wikiSlug(wikiTitle(data, abs))
	for index := 1; index <= 99; index++ {
		name := base + ".md"
		if index > 1 {
			name = fmt.Sprintf("%s-%d.md", base, index)
		}
		target := filepath.Join(dir, name)
		before, readErr := os.ReadFile(target)
		if readErr == nil {
			if string(before) == stored {
				return target, nil
			}
			continue
		}
		if !errors.Is(readErr, os.ErrNotExist) {
			return "", readErr
		}
		return target, writeAtomicMode(target, []byte(stored), 0600)
	}
	return "", fmt.Errorf("wiki archive holds 99 pages named %s", base)
}

// wikiTitleLimit caps a page title, so a long heading stays a readable name.
const wikiTitleLimit = 60

// wikiTitle returns the first level-one heading outside code fences. A page
// without one uses its source file name.
func wikiTitle(data []byte, path string) string {
	title := ""
	var marker byte
	width := 0
	for _, line := range strings.Split(strings.ToValidUTF8(string(data), "\uFFFD"), "\n") {
		onMarker, onRun, onRest, onFence := wikiFence(line)
		if marker != 0 {
			// Only the same marker with the same or greater length closes the fence.
			if onFence && onMarker == marker && onRun >= width && strings.TrimSpace(onRest) == "" {
				marker = 0
			}
			continue
		}
		if onFence {
			marker, width = onMarker, onRun
			continue
		}
		if text, ok := wikiH1(line); ok {
			title = text
			break
		}
	}
	if title == "" {
		title = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	if runes := []rune(title); len(runes) > wikiTitleLimit {
		title = string(runes[:wikiTitleLimit])
	}
	return title
}

// wikiH1 returns the text of a level-one ATX heading.
func wikiH1(line string) (string, bool) {
	text := strings.TrimLeft(line, " \t")
	if !strings.HasPrefix(text, "# ") && !strings.HasPrefix(text, "#\t") {
		return "", false
	}
	text = wikiTrimClosingHashes(strings.TrimSpace(text[1:]))
	return text, text != ""
}

// wikiTrimClosingHashes drops a closing run of # characters. The run needs a
// space before it, so a heading like `C#` keeps its text.
func wikiTrimClosingHashes(text string) string {
	trimmed := strings.TrimRight(text, " \t")
	end := len(trimmed)
	for end > 0 && trimmed[end-1] == '#' {
		end--
	}
	if end == len(trimmed) || end == 0 {
		return trimmed
	}
	if trimmed[end-1] != ' ' && trimmed[end-1] != '\t' {
		return trimmed
	}
	return strings.TrimRight(trimmed[:end], " \t")
}

// wikiFence splits a code fence line into its marker, marker length and the
// text after the marker. A fence uses three or more backticks or tildes.
func wikiFence(line string) (byte, int, string, bool) {
	text := strings.TrimLeft(line, " \t")
	if text == "" || (text[0] != '`' && text[0] != '~') {
		return 0, 0, "", false
	}
	run := 0
	for run < len(text) && text[run] == text[0] {
		run++
	}
	if run < 3 {
		return 0, 0, "", false
	}
	return text[0], run, text[run:], true
}

// wikiSlug keeps letters and digits of a name and joins the rest with single
// dashes, so a dated page name stays readable in a file list.
func wikiSlug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			dash = false
		} else if b.Len() > 0 && !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	value := strings.Trim(b.String(), "-")
	if value == "" {
		return "page"
	}
	return value
}
