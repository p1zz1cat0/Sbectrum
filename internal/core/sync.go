package core

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type Move struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type BrokenLink struct {
	Doc    string `json:"doc"`
	Target string `json:"target"`
}

type SyncReport struct {
	Moved            []Move       `json:"moved"`
	Orphans          []string     `json:"orphans"`
	RemovedEmptyDocs []string     `json:"removedEmptyDocs"`
	NewFiles         []string     `json:"newFiles"`
	StaleDocs        []string     `json:"staleDocs"`
	BrokenLinks      []BrokenLink `json:"brokenLinks"`
	Warnings         []string     `json:"warnings"`
	ScannedCount     int          `json:"scannedCount"`
	DocCount         int          `json:"docCount"`
	Index            *IndexReport `json:"index,omitempty"`
}

func Sync(root string) (SyncReport, error) {
	report := SyncReport{Moved: []Move{}, Orphans: []string{}, RemovedEmptyDocs: []string{}, NewFiles: []string{}, StaleDocs: []string{}, BrokenLinks: []BrokenLink{}, Warnings: []string{}}
	config, err := LoadConfig(root)
	if err != nil {
		return report, err
	}
	files, err := Scan(root, config)
	if err != nil {
		return report, err
	}
	report.ScannedCount = len(files)
	current := map[string]bool{}
	for _, file := range files {
		current[file.Path] = true
	}

	renamed := map[string]string{}
	for _, move := range worktreeRenames(root) {
		renamed[move.From] = move.To
		if err := RewriteAffects(root, move.From, move.To); err != nil {
			return report, err
		}
		if err := rewriteDocAffects(root, move.From, move.To); err != nil {
			return report, err
		}
	}
	committed := committedRenames(root)
	for from, to := range committed {
		if !current[from] && current[to] {
			if _, exists := renamed[from]; !exists {
				renamed[from] = to
			}
			if err := RewriteAffects(root, from, to); err != nil {
				return report, err
			}
			if err := rewriteDocAffects(root, from, to); err != nil {
				return report, err
			}
		}
	}

	docs, err := listMarkdown(root, "docs")
	if err != nil {
		return report, err
	}
	for _, doc := range docs {
		source := strings.TrimSuffix(doc, ".md")
		if to, ok := renamed[source]; ok && current[to] {
			if docExists(root, to) {
				if err := moveToOrphan(root, source); err != nil {
					return report, err
				}
				report.Orphans = append(report.Orphans, source)
			} else {
				if err := moveDoc(root, source, to); err != nil {
					return report, err
				}
				report.Moved = append(report.Moved, Move{From: source, To: to})
			}
			continue
		}
		if !current[source] {
			if err := moveToOrphan(root, source); err != nil {
				return report, err
			}
			report.Orphans = append(report.Orphans, source)
		}
	}

	docs, err = listMarkdown(root, "docs")
	if err != nil {
		return report, err
	}
	docSet := make(map[string]bool, len(docs))
	kept := make([]syncedDoc, 0, len(docs))
	var activePaths []string
	docsRoot := filepath.Join(root, DotDir, "docs")
	for _, doc := range docs {
		source := strings.TrimSuffix(doc, ".md")
		docPath := filepath.Join(docsRoot, filepath.FromSlash(doc))
		markdown, err := ReadMarkdown(docPath)
		if err != nil {
			return report, err
		}
		if BodyEmpty(markdown.Body) {
			if err := os.Remove(docPath); err != nil {
				return report, err
			}
			removeEmptyParents(filepath.Dir(docPath), docsRoot)
			report.RemovedEmptyDocs = append(report.RemovedEmptyDocs, source)
			continue
		}
		docSet[source] = true
		kept = append(kept, syncedDoc{
			doc:         doc,
			source:      source,
			lifecycle:   markdown.Meta.Lifecycle,
			sourceHash:  markdown.Meta.SourceHash,
			attachments: markdown.Meta.Attachments,
			affects:     markdown.Meta.Affects,
		})
		if markdown.Meta.Lifecycle == "active" {
			activePaths = append(activePaths, source)
		}
	}
	if len(activePaths) > 0 {
		hashes := NewSourceHashes(root)
		hashes.Warm(activePaths)
		for _, item := range kept {
			if item.lifecycle != "active" {
				continue
			}
			hash, err := hashes.Hash(item.source)
			if err != nil {
				return report, err
			}
			if item.sourceHash == "" || item.sourceHash != hash {
				report.StaleDocs = append(report.StaleDocs, item.source)
			}
		}
	}
	for path := range current {
		if !docSet[path] {
			report.NewFiles = append(report.NewFiles, path)
		}
	}
	report.DocCount = len(kept)
	report.BrokenLinks, err = brokenLinks(root, kept)
	if err != nil {
		return report, err
	}
	if report.BrokenLinks == nil {
		report.BrokenLinks = []BrokenLink{}
	}
	sort.Slice(report.Moved, func(i, j int) bool { return report.Moved[i].From < report.Moved[j].From })
	sort.Strings(report.Orphans)
	sort.Strings(report.RemovedEmptyDocs)
	sort.Strings(report.NewFiles)
	sort.Strings(report.StaleDocs)
	report.Index, err = updateIndexOnSync(root)
	if err != nil {
		report.Warnings = append(report.Warnings, "index update: "+err.Error())
	}
	return report, nil
}

func moveDoc(root, from, to string) error {
	source, target := DocPath(root, from), DocPath(root, to)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	if err := os.Rename(source, target); err != nil {
		return err
	}
	removeEmptyParents(filepath.Dir(source), filepath.Join(root, DotDir, "docs"))
	return nil
}

func moveToOrphan(root, source string) error {
	from := DocPath(root, source)
	to := filepath.Join(root, DotDir, "orphans", filepath.FromSlash(source)+".md")
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(to); err == nil {
		return fmt.Errorf("orphan already exists: %s", source)
	}
	if err := os.Rename(from, to); err != nil {
		return err
	}
	removeEmptyParents(filepath.Dir(from), filepath.Join(root, DotDir, "docs"))
	return nil
}

func removeEmptyParents(path, stop string) {
	for path != stop && strings.HasPrefix(path, stop+string(filepath.Separator)) {
		if err := os.Remove(path); err != nil {
			return
		}
		path = filepath.Dir(path)
	}
}

type syncedDoc struct {
	doc         string
	source      string
	lifecycle   string
	sourceHash  string
	attachments []Attachment
	affects     []string
}

func brokenLinks(root string, docs []syncedDoc) ([]BrokenLink, error) {
	var result []BrokenLink
	for _, item := range docs {
		docRel := filepath.ToSlash(filepath.Join(DotDir, "docs", item.doc))
		for _, attachment := range item.attachments {
			if attachment.Path != "" && !validTarget(root, attachment.Path) {
				result = append(result, BrokenLink{Doc: docRel, Target: attachment.Path})
			}
		}
		for _, target := range item.affects {
			if !validTarget(root, target) {
				result = append(result, BrokenLink{Doc: docRel, Target: target})
			}
		}
	}
	for _, kind := range entryKinds {
		records, err := Records(root, kind)
		if err != nil {
			return nil, err
		}
		for _, record := range records {
			docRel := recordRelPath(root, kind, record.File)
			for _, target := range record.Affects {
				if !validTarget(root, target) {
					result = append(result, BrokenLink{Doc: docRel, Target: target})
				}
			}
			for _, attachment := range record.Attachments {
				if attachment.Path != "" && !validTarget(root, attachment.Path) {
					result = append(result, BrokenLink{Doc: docRel, Target: attachment.Path})
				}
			}
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Doc < result[j].Doc || result[i].Doc == result[j].Doc && result[i].Target < result[j].Target
	})
	return result, nil
}

func validTarget(root, target string) bool {
	if filepath.IsAbs(target) || target == ".." || strings.Contains(filepath.ToSlash(target), "../") || strings.HasPrefix(target, "~") {
		return false
	}
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(target)))
	return err == nil
}

func git(root string, env []string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), env...)
	return cmd.Output()
}

func worktreeRenames(root string) []Move {
	if !hasGitDir(root) {
		return nil
	}
	if _, err := git(root, nil, "rev-parse", "--verify", "HEAD"); err != nil {
		return nil
	}
	indexOutput, err := git(root, nil, "rev-parse", "--git-path", "index")
	if err != nil {
		return nil
	}
	index := strings.TrimSpace(string(indexOutput))
	if !filepath.IsAbs(index) {
		index = filepath.Join(root, index)
	}
	temp, err := os.CreateTemp("", "sbectrum-index-*")
	if err != nil {
		return nil
	}
	temp.Close()
	defer os.Remove(temp.Name())
	source, err := os.Open(index)
	if err != nil {
		return nil
	}
	target, err := os.OpenFile(temp.Name(), os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		source.Close()
		return nil
	}
	_, copyErr := io.Copy(target, source)
	source.Close()
	target.Close()
	if copyErr != nil {
		return nil
	}
	env := []string{"GIT_INDEX_FILE=" + temp.Name()}
	if _, err := git(root, env, "add", "-A", "--ignore-errors"); err != nil {
		return nil
	}
	output, err := git(root, env, "diff", "--cached", "-M", "--name-status", "-z", "--diff-filter=R", "HEAD")
	if err != nil {
		return nil
	}
	return parseRenames(output)
}

func committedRenames(root string) map[string]string {
	if !hasGitDir(root) {
		return map[string]string{}
	}
	output, err := git(root, nil, "log", "-z", "--name-status", "-M", "--diff-filter=R", "--format=%x1e", "-n", "30")
	if err != nil {
		return map[string]string{}
	}
	result := map[string]string{}
	for _, block := range bytes.Split(output, []byte{0x1e}) {
		for _, move := range parseRenames(block) {
			if _, exists := result[move.From]; !exists {
				result[move.From] = move.To
			}
		}
	}
	return result
}

func parseRenames(output []byte) []Move {
	fields := bytes.Split(output, []byte{0})
	var moves []Move
	for i := 0; i+2 < len(fields); {
		status := strings.TrimSpace(string(fields[i]))
		if strings.HasPrefix(status, "R") {
			moves = append(moves, Move{From: strings.TrimSpace(string(fields[i+1])), To: strings.TrimSpace(string(fields[i+2]))})
			i += 3
		} else {
			i++
		}
	}
	return moves
}
