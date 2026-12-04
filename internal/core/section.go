package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// SectionRange is a 1-based inclusive line range covering the BEGIN and END markers.
type SectionRange struct {
	StartLine int `json:"startLine"`
	EndLine   int `json:"endLine"`
}

// Section describes a named section and all its line ranges in first-seen order.
type Section struct {
	Title  string         `json:"title"`
	Ranges []SectionRange `json:"ranges"`
}

type sectionLang int

const (
	sectionLangCLike sectionLang = iota
	sectionLangGo
	sectionLangSwift
	sectionLangPython
)

// SourceSections reads a source file and extracts valid sbec:section ranges and problems.
func SourceSections(root, rel string) ([]Section, []string, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return nil, nil, err
	}
	sections, problems := ParseSections(rel, data)
	return sections, problems, nil
}

// ParseSections scans source text for standalone sbec:section BEGIN/END comments.
// It skips string literals so example markers inside raw or multiline strings do not trigger.
func ParseSections(path string, content []byte) ([]Section, []string) {
	lang := sectionLangForPath(path)
	src := string(content)

	type openSection struct {
		title     string
		startLine int
	}

	var sections []Section
	byTitle := map[string]int{}
	var problems []string
	var open *openSection

	handleComment := func(line int, text string) {
		kind, title, problem, ok := parseSectionDirective(line, text)
		if !ok {
			return
		}
		if problem != "" {
			problems = append(problems, problem)
			return
		}
		if kind == "BEGIN" {
			if open != nil {
				problems = append(problems, fmt.Sprintf("line %d: nested sbec:section BEGIN %q while %q (line %d) is still open", line, title, open.title, open.startLine))
				return
			}
			open = &openSection{title: title, startLine: line}
			return
		}
		// kind == "END"
		if open == nil {
			problems = append(problems, fmt.Sprintf("line %d: unexpected sbec:section END %q with no matching BEGIN", line, title))
			return
		}
		if open.title != title {
			problems = append(problems, fmt.Sprintf("line %d: sbec:section END %q does not match BEGIN %q (line %d)", line, title, open.title, open.startLine))
			open = nil
			return
		}
		r := SectionRange{StartLine: open.startLine, EndLine: line}
		if idx, exists := byTitle[open.title]; exists {
			sections[idx].Ranges = append(sections[idx].Ranges, r)
		} else {
			byTitle[open.title] = len(sections)
			sections = append(sections, Section{Title: open.title, Ranges: []SectionRange{r}})
		}
		open = nil
	}

	line := 1
	lineOnlySpace := true
	n := len(src)

	for i := 0; i < n; {
		ch := src[i]

		if ch == '\n' {
			line++
			lineOnlySpace = true
			i++
			continue
		}
		if ch == ' ' || ch == '\t' || ch == '\r' {
			i++
			continue
		}

		// Python line comments and string literals.
		if lang == sectionLangPython {
			if ch == '#' {
				start := i + 1
				i = advanceToEOL(src, start)
				if lineOnlySpace {
					handleComment(line, src[start:i])
				}
				lineOnlySpace = false
				continue
			}
			if next, nl, ok := skipPythonString(src, i); ok {
				line += nl
				lineOnlySpace = false
				i = next
				continue
			}
			lineOnlySpace = false
			i++
			continue
		}

		// C-like, Go, and Swift line comments.
		if ch == '/' && i+1 < n && src[i+1] == '/' {
			start := i + 2
			i = advanceToEOL(src, start)
			if lineOnlySpace {
				handleComment(line, src[start:i])
			}
			lineOnlySpace = false
			continue
		}

		// C-like, Go, and Swift block comments.
		if ch == '/' && i+1 < n && src[i+1] == '*' {
			wasOnlySpace := lineOnlySpace
			startLine := line
			bodyStart := i + 2
			endIdx, bodyEnd, nl := skipBlockComment(src, i, lang == sectionLangSwift)
			line += nl
			if wasOnlySpace && nl == 0 && restOfLineBlank(src, endIdx) {
				handleComment(startLine, src[bodyStart:bodyEnd])
			}
			lineOnlySpace = false
			i = endIdx
			continue
		}

		// Go raw strings.
		if lang == sectionLangGo && ch == '`' {
			next, nl := skipBacktickString(src, i)
			line += nl
			lineOnlySpace = false
			i = next
			continue
		}

		// Swift multiline strings.
		if lang == sectionLangSwift && strings.HasPrefix(src[i:], `"""`) {
			next, nl := skipTripleQuoted(src, i, '"', true)
			line += nl
			lineOnlySpace = false
			i = next
			continue
		}

		// C++ raw string literals: R"delim(...)delim".
		if lang == sectionLangCLike && ch == 'R' && i+1 < n && src[i+1] == '"' && (i == 0 || !isIdentChar(src[i-1])) {
			if next, nl, ok := skipCppRawString(src, i); ok {
				line += nl
				lineOnlySpace = false
				i = next
				continue
			}
		}

		// Standard double-quoted string literals.
		if ch == '"' {
			next, nl := skipQuoted(src, i, '"')
			line += nl
			lineOnlySpace = false
			i = next
			continue
		}

		// Single-quoted character literals in Go and C-like languages.
		if ch == '\'' && lang != sectionLangSwift {
			next, nl := skipQuoted(src, i, '\'')
			line += nl
			lineOnlySpace = false
			i = next
			continue
		}

		lineOnlySpace = false
		i++
	}

	if open != nil {
		problems = append(problems, fmt.Sprintf("line %d: unclosed sbec:section BEGIN %q", open.startLine, open.title))
	}
	return sections, problems
}

func sectionLangForPath(path string) sectionLang {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".py":
		return sectionLangPython
	case ".go":
		return sectionLangGo
	case ".swift":
		return sectionLangSwift
	default:
		return sectionLangCLike
	}
}

func parseSectionDirective(line int, text string) (kind, title, problem string, ok bool) {
	trimmed := strings.TrimSpace(text)
	const prefix = "sbec:section"
	if !strings.HasPrefix(trimmed, prefix) {
		return "", "", "", false
	}
	rest := trimmed[len(prefix):]
	if rest != "" && rest[0] != ' ' && rest[0] != '\t' {
		return "", "", "", false
	}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "", "", fmt.Sprintf("line %d: malformed sbec:section directive; expected BEGIN <title> or END <title>", line), true
	}
	split := strings.IndexAny(rest, " \t")
	if split < 0 {
		keyword := rest
		if keyword == "BEGIN" || keyword == "END" {
			return "", "", fmt.Sprintf("line %d: sbec:section %s requires a title", line, keyword), true
		}
		return "", "", fmt.Sprintf("line %d: invalid sbec:section keyword %q; use BEGIN or END", line, keyword), true
	}
	keyword := rest[:split]
	title = strings.TrimSpace(rest[split:])
	if keyword != "BEGIN" && keyword != "END" {
		return "", "", fmt.Sprintf("line %d: invalid sbec:section keyword %q; use BEGIN or END", line, keyword), true
	}
	if title == "" {
		return "", "", fmt.Sprintf("line %d: sbec:section %s requires a title", line, keyword), true
	}
	return keyword, title, "", true
}

func advanceToEOL(src string, i int) int {
	for i < len(src) && src[i] != '\n' && src[i] != '\r' {
		i++
	}
	return i
}

func restOfLineBlank(src string, i int) bool {
	for i < len(src) && src[i] != '\n' {
		if src[i] != ' ' && src[i] != '\t' && src[i] != '\r' {
			return false
		}
		i++
	}
	return true
}

func skipBlockComment(src string, i int, allowNested bool) (endIdx, bodyEnd, newlines int) {
	depth := 1
	i += 2
	for i < len(src) {
		if src[i] == '\n' {
			newlines++
			i++
			continue
		}
		if allowNested && src[i] == '/' && i+1 < len(src) && src[i+1] == '*' {
			depth++
			i += 2
			continue
		}
		if src[i] == '*' && i+1 < len(src) && src[i+1] == '/' {
			depth--
			if depth == 0 {
				return i + 2, i, newlines
			}
			i += 2
			continue
		}
		i++
	}
	return len(src), len(src), newlines
}

func skipBacktickString(src string, i int) (int, int) {
	newlines := 0
	i++
	for i < len(src) {
		if src[i] == '\n' {
			newlines++
		}
		if src[i] == '`' {
			return i + 1, newlines
		}
		i++
	}
	return len(src), newlines
}

func skipQuoted(src string, i int, quote byte) (int, int) {
	newlines := 0
	i++
	for i < len(src) {
		ch := src[i]
		if ch == '\\' {
			if i+1 < len(src) {
				if src[i+1] == '\n' {
					newlines++
				}
				i += 2
				continue
			}
			return len(src), newlines
		}
		if ch == '\n' {
			return i, newlines
		}
		if ch == quote {
			return i + 1, newlines
		}
		i++
	}
	return len(src), newlines
}

func skipTripleQuoted(src string, i int, quote byte, escape bool) (int, int) {
	newlines := 0
	i += 3
	for i < len(src) {
		ch := src[i]
		if escape && ch == '\\' {
			if i+1 < len(src) {
				if src[i+1] == '\n' {
					newlines++
				}
				i += 2
				continue
			}
			return len(src), newlines
		}
		if ch == '\n' {
			newlines++
			i++
			continue
		}
		if ch == quote && i+2 < len(src) && src[i+1] == quote && src[i+2] == quote {
			return i + 3, newlines
		}
		i++
	}
	return len(src), newlines
}

func skipPythonString(src string, i int) (int, int, bool) {
	j := i
	// Python string prefixes can combine at most two letters (e.g. r, f, b, u, rf, fr, rb, br).
	if i == 0 || !isIdentChar(src[i-1]) {
		for j < len(src) && j-i < 2 {
			switch src[j] {
			case 'r', 'R', 'b', 'B', 'u', 'U', 'f', 'F':
				j++
			default:
				goto donePrefix
			}
		}
	}
donePrefix:
	if j >= len(src) || (src[j] != '"' && src[j] != '\'') {
		return 0, 0, false
	}
	quote := src[j]
	if j+2 < len(src) && src[j+1] == quote && src[j+2] == quote {
		next, nl := skipTripleQuoted(src, j, quote, true)
		return next, nl, true
	}
	next, nl := skipQuoted(src, j, quote)
	return next, nl, true
}

func isIdentChar(ch byte) bool {
	return ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '_'
}

func skipCppRawString(src string, i int) (int, int, bool) {
	// Starts at R"
	j := i + 2
	delimStart := j
	for j < len(src) && src[j] != '(' {
		ch := src[j]
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' || ch == '\\' || ch == ')' || j-delimStart > 16 {
			return 0, 0, false
		}
		j++
	}
	if j >= len(src) || src[j] != '(' {
		return 0, 0, false
	}
	closing := ")" + src[delimStart:j] + `"`
	j++
	newlines := 0
	for j < len(src) {
		if strings.HasPrefix(src[j:], closing) {
			return j + len(closing), newlines, true
		}
		if src[j] == '\n' {
			newlines++
		}
		j++
	}
	return len(src), newlines, true
}
