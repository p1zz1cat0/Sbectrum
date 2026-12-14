package core

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Affect is one entry of a file doc's affects list. An entry with a why is
// checked: a commit that changes only one of the two files gets a reminder.
type Affect struct {
	Path string `json:"path"`
	Why  string `json:"why,omitempty"`
}

// FileAffect is an affects entry as a file query shows it. Incoming is true
// when the other file's doc declares the entry.
type FileAffect struct {
	Path     string `json:"path"`
	Why      string `json:"why,omitempty"`
	Incoming bool   `json:"incoming,omitempty"`
}

// AffectWarning tells that a commit changes Changed but not Unchanged.
type AffectWarning struct {
	Changed   string `json:"changed"`
	Unchanged string `json:"unchanged"`
	Why       string `json:"why"`
}

// parseAffects reads an affects list. An item is a bare path, or a block with
// a path and a why:
//
//	affects:
//	  - Sources/a.go
//	  - path: Sources/b.go
//	    why: reason
//
// The why uses the block form: an inline map splits fields at commas, and a
// why can contain a comma.
func parseAffects(lines []string, start int, inline string) ([]Affect, int) {
	if strings.TrimSpace(inline) == "[]" {
		return nil, start
	}
	var result []Affect
	i := start + 1
	for ; i < len(lines); i++ {
		if lines[i] != "" && !indented(lines[i]) {
			break
		}
		trimmed := strings.TrimSpace(lines[i])
		item := strings.HasPrefix(trimmed, "- ")
		text := strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))
		key, value, mapped := strings.Cut(text, ":")
		key = strings.TrimSpace(key)
		mapped = mapped && (key == "path" || key == "why")
		switch {
		case item && !mapped:
			result = append(result, Affect{Path: scalar(text)})
		case item:
			result = append(result, Affect{})
			fallthrough
		case mapped && len(result) > 0:
			if key == "path" {
				result[len(result)-1].Path = scalar(value)
			} else {
				result[len(result)-1].Why = scalar(value)
			}
		}
	}
	return result, i - 1
}

func affectPaths(affects []Affect) []string {
	paths := make([]string, 0, len(affects))
	for _, affect := range affects {
		paths = append(paths, affect.Path)
	}
	return paths
}

// checkDocAffects validates the affects list of a file doc for confirm.
func checkDocAffects(root, source string, affects []Affect) error {
	seen := map[string]bool{}
	for _, affect := range affects {
		if affect.Path == source {
			return fmt.Errorf("affects: a file cannot affect itself")
		}
		if seen[affect.Path] {
			return fmt.Errorf("affects: %s is listed twice", affect.Path)
		}
		seen[affect.Path] = true
		if err := checkAffectPath(root, affect.Path); err != nil {
			return err
		}
	}
	return nil
}

// checkAffectPath accepts any regular file in the repository, inside or
// outside the scan, but not Git metadata or a path through a symbolic link.
func checkAffectPath(root, file string) error {
	if file == "" || filepath.IsAbs(file) || filepath.ToSlash(filepath.Clean(file)) != file || file == ".." || strings.HasPrefix(file, "../") {
		return fmt.Errorf("affects: invalid repository-relative path: %q", file)
	}
	if file == ".git" || strings.HasPrefix(file, ".git/") {
		return fmt.Errorf("affects: path is Git metadata: %s", file)
	}
	path := root
	parts := strings.Split(file, "/")
	for i, part := range parts {
		path = filepath.Join(path, part)
		info, err := os.Lstat(path)
		if err != nil {
			return fmt.Errorf("affects: file not found: %s", file)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("affects: path uses a symbolic link: %s", file)
		}
		if i == len(parts)-1 && !info.Mode().IsRegular() {
			return fmt.Errorf("affects: not a regular file: %s", file)
		}
	}
	return nil
}

var (
	affectsNeedle = []byte("affects")
	fmFenceLF     = []byte("---\n")
	fmFenceCRLF   = []byte("---\r\n")
	fmFence       = []byte("---")
)

// readDocAffects reads active affects from a file doc frontmatter.
// It skips docs whose frontmatter does not mention affects.
func readDocAffects(path string, buf []byte) ([]Affect, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	n, err := io.ReadFull(file, buf)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		file.Close()
		return nil, err
	}
	data := buf[:n]
	if !bytes.HasPrefix(data, fmFenceLF) && !bytes.HasPrefix(data, fmFenceCRLF) {
		file.Close()
		return nil, nil
	}
	complete := n < len(buf)
	fm, ok := extractFrontmatterBytes(data, complete)
	if !ok && !complete {
		rest, readErr := io.ReadAll(file)
		file.Close()
		if readErr != nil {
			return nil, readErr
		}
		full := make([]byte, n+len(rest))
		copy(full, data)
		copy(full[n:], rest)
		fm, ok = extractFrontmatterBytes(full, true)
	} else {
		file.Close()
	}
	if !ok {
		return nil, fmt.Errorf("cannot save %s: its YAML frontmatter is invalid", path)
	}
	if !bytes.Contains(fm, affectsNeedle) {
		return nil, nil
	}
	yaml := string(fm)
	if strings.IndexByte(yaml, '\r') >= 0 {
		yaml = strings.ReplaceAll(yaml, "\r\n", "\n")
	}
	if err := validateFrontmatter(yaml); err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	meta, err := parseMetadata(yaml)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	if meta.Lifecycle != "active" || len(meta.DocAffects) == 0 {
		return nil, nil
	}
	return meta.DocAffects, nil
}

func extractFrontmatterBytes(data []byte, complete bool) ([]byte, bool) {
	var rest []byte
	switch {
	case bytes.HasPrefix(data, fmFenceLF):
		rest = data[4:]
	case bytes.HasPrefix(data, fmFenceCRLF):
		rest = data[5:]
	default:
		return nil, true
	}
	pos := 0
	for {
		end := bytes.IndexByte(rest[pos:], '\n')
		if end < 0 && !complete {
			return nil, false
		}
		var line []byte
		var next int
		if end < 0 {
			line = rest[pos:]
			next = len(rest)
		} else {
			line = rest[pos : pos+end]
			next = pos + end + 1
		}
		if bytes.Equal(bytes.TrimSpace(line), fmFence) {
			if pos == 0 {
				return nil, true
			}
			fmEnd := pos - 1
			if fmEnd > 0 && rest[fmEnd-1] == '\r' {
				fmEnd--
			}
			return rest[:fmEnd], true
		}
		if end < 0 {
			break
		}
		pos = next
	}
	return nil, false
}

// docAffects returns the affects of every active file doc, by source path.
// ponytail: reads every doc on each call; keep an index if a repository with
// thousands of docs makes query slow.
func docAffects(root string) (map[string][]Affect, error) {
	docs, err := listMarkdown(root, "docs")
	if err != nil {
		return nil, err
	}
	result := map[string][]Affect{}
	buf := make([]byte, 4096)
	docsRoot := filepath.Join(root, DotDir, "docs")
	for _, doc := range docs {
		affects, err := readDocAffects(filepath.Join(docsRoot, filepath.FromSlash(doc)), buf)
		if err != nil {
			return nil, err
		}
		if len(affects) > 0 {
			result[strings.TrimSuffix(doc, ".md")] = affects
		}
	}
	return result, nil
}

// fileAffects returns the files that a file affects, then the files whose
// docs say that they affect it.
func fileAffects(root, source string) ([]FileAffect, error) {
	var targetDoc *Markdown
	if markdown, err := ReadMarkdown(DocPath(root, source)); err == nil {
		targetDoc = &markdown
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return fileAffectsFor(root, source, targetDoc, nil)
}

type incomingCache struct {
	byTarget map[string][]FileAffect
}

func (c *incomingCache) lookup(root, source string, targetDoc *Markdown) ([]FileAffect, error) {
	// Keep the index only after a full scan succeeds. A partial index can
	// hide an error from a later target.
	if c.byTarget == nil {
		index, err := buildIncomingIndex(root, source, targetDoc)
		if err != nil {
			return nil, err
		}
		c.byTarget = index
	}
	return c.byTarget[source], nil
}

// buildIncomingIndex scans all file docs once and maps each target path to its
// incoming affects. It skips self links because fileAffectsFor reads them from
// the target document directly.
func buildIncomingIndex(root, cachedSource string, cachedDoc *Markdown) (map[string][]FileAffect, error) {
	docs, err := listMarkdown(root, "docs")
	if err != nil {
		return nil, err
	}
	index := map[string][]FileAffect{}
	buf := make([]byte, 4096)
	docsRoot := filepath.Join(root, DotDir, "docs")
	for _, doc := range docs {
		from := strings.TrimSuffix(doc, ".md")
		var affects []Affect
		if from == cachedSource && cachedDoc != nil {
			if cachedDoc.Meta.Lifecycle == "active" {
				affects = cachedDoc.Meta.DocAffects
			}
		} else {
			affects, err = readDocAffects(filepath.Join(docsRoot, filepath.FromSlash(doc)), buf)
			if err != nil {
				return nil, err
			}
		}
		for _, affect := range affects {
			if affect.Path == from {
				continue
			}
			index[affect.Path] = append(index[affect.Path], FileAffect{Path: from, Why: affect.Why, Incoming: true})
		}
	}
	return index, nil
}

// fileAffectsFor returns declared and incoming affects for source.
// It reuses targetDoc instead of reading the target document again.
func fileAffectsFor(root, source string, targetDoc *Markdown, cache *incomingCache) ([]FileAffect, error) {
	result := []FileAffect{}
	var incoming []FileAffect
	if targetDoc != nil && targetDoc.Meta.Lifecycle == "active" {
		for _, affect := range targetDoc.Meta.DocAffects {
			result = append(result, FileAffect{Path: affect.Path, Why: affect.Why})
			if affect.Path == source {
				incoming = append(incoming, FileAffect{Path: source, Why: affect.Why, Incoming: true})
			}
		}
	}
	if cache != nil {
		cached, err := cache.lookup(root, source, targetDoc)
		if err != nil {
			return nil, err
		}
		incoming = append(incoming, cached...)
	} else {
		docs, err := listMarkdown(root, "docs")
		if err != nil {
			return nil, err
		}
		buf := make([]byte, 4096)
		docsRoot := filepath.Join(root, DotDir, "docs")
		for _, doc := range docs {
			from := strings.TrimSuffix(doc, ".md")
			if from == source {
				continue
			}
			affects, err := readDocAffects(filepath.Join(docsRoot, filepath.FromSlash(doc)), buf)
			if err != nil {
				return nil, err
			}
			for _, affect := range affects {
				if affect.Path == source {
					incoming = append(incoming, FileAffect{Path: from, Why: affect.Why, Incoming: true})
				}
			}
		}
	}
	sort.Slice(incoming, func(i, j int) bool { return incoming[i].Path < incoming[j].Path })
	return append(result, incoming...), nil
}

// Update only the path lines. Keep the reasons and the document body.
func rewriteDocAffects(root string, targets map[string]string) error {
	docs, err := listMarkdown(root, "docs")
	if err != nil {
		return err
	}
	for _, doc := range docs {
		path := filepath.Join(root, DotDir, "docs", filepath.FromSlash(doc))
		markdown, err := ReadMarkdown(path)
		if err != nil {
			return err
		}
		if len(markdown.Meta.DocAffects) == 0 {
			continue
		}
		lines := yamlLines(markdown.YAML)
		inAffects := false
		changed := false
		for i, line := range lines {
			if !indented(line) {
				inAffects = strings.HasPrefix(line, "affects:")
				continue
			}
			trimmed := strings.TrimSpace(line)
			if !inAffects || !strings.HasPrefix(trimmed, "- ") && !strings.HasPrefix(trimmed, "path:") {
				continue
			}
			text := strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))
			value := text
			if key, rest, ok := strings.Cut(text, ":"); ok && strings.TrimSpace(key) == "path" {
				value = rest
			}
			from := scalar(value)
			if to, ok := targets[from]; ok && from != to {
				changed = true
				lines[i] = line[:strings.LastIndex(line, strings.TrimSpace(value))] + quote(to)
			}
		}
		if !changed {
			continue
		}
		markdown.YAML = strings.Join(lines, "\n")
		if err := writeAtomic(path, []byte(renderMarkdown(markdown.YAML, markdown.Body))); err != nil {
			return err
		}
	}
	return nil
}

// CheckAffects compares the staged changes with the checked affects (the
// entries with a why). It returns one warning for each pair of files with only
// one side staged. It keeps no state: one commit is the "change together"
// boundary, so a change split over two commits gets one false reminder.
func CheckAffects(root string) ([]AffectWarning, error) {
	staged, err := stagedFiles(root)
	if err != nil {
		return nil, err
	}
	result := []AffectWarning{}
	if len(staged) == 0 {
		return result, nil
	}
	all, err := docAffects(root)
	if err != nil {
		return nil, err
	}
	seen := map[[2]string]bool{}
	for from, affects := range all {
		for _, affect := range affects {
			if affect.Why == "" || staged[from] == staged[affect.Path] {
				continue
			}
			pair := [2]string{min(from, affect.Path), max(from, affect.Path)}
			if seen[pair] {
				continue
			}
			seen[pair] = true
			warning := AffectWarning{Changed: from, Unchanged: affect.Path, Why: affect.Why}
			if staged[affect.Path] {
				warning.Changed, warning.Unchanged = affect.Path, from
			}
			result = append(result, warning)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Changed < result[j].Changed || result[i].Changed == result[j].Changed && result[i].Unchanged < result[j].Unchanged
	})
	return result, nil
}

// StagePairedDocs stages the docs of the staged sources, so that a doc goes
// into the same commit as its source. It returns the staged doc paths.
// ponytail: a partial commit ("git commit <path>") uses a temporary index;
// the docs go into that index only.
func StagePairedDocs(root string) ([]string, error) {
	staged, err := stagedFiles(root)
	if err != nil {
		return nil, err
	}
	docs := []string{}
	for path := range staged {
		if !strings.HasPrefix(path, DotDir+"/") {
			docs = append(docs, DocRel(path))
		}
	}
	sort.Strings(docs)
	return stageChanged(root, docs)
}

// stagedFiles returns the staged paths. A staged submodule commit also adds
// the files that changed inside the submodule between the two commits, so a
// pair that crosses into a submodule is checked when the parent records it.
// ponytail: one level only; a submodule inside a submodule shows as its path.
func stagedFiles(root string) (map[string]bool, error) {
	output, err := git(root, nil, "diff", "--cached", "--raw", "--no-abbrev", "--no-renames", "--relative", "-z")
	if err != nil {
		return nil, err
	}
	staged := map[string]bool{}
	fields := strings.Split(string(output), "\x00")
	// Each record is ":oldmode newmode oldsha newsha status" and then the path.
	for i := 0; i+1 < len(fields); i += 2 {
		meta, path := strings.Fields(fields[i]), fields[i+1]
		staged[path] = true
		if len(meta) < 4 || meta[1] != "160000" {
			continue
		}
		args := []string{"diff", "--name-only", "--no-renames", "-z", meta[2], meta[3]}
		if strings.Trim(meta[2], "0") == "" {
			args = []string{"ls-tree", "-r", "--name-only", "-z", meta[3]}
		}
		// A submodule that is not checked out has no commits to compare;
		// only its path stays staged.
		inner, err := git(filepath.Join(root, filepath.FromSlash(path)), nil, args...)
		if err != nil {
			continue
		}
		for _, file := range strings.Split(string(inner), "\x00") {
			if file != "" {
				staged[path+"/"+file] = true
			}
		}
	}
	return staged, nil
}

// HookLine is the command that the pre-commit hook runs. The hook never
// stops a commit.
const HookLine = "command -v sbec >/dev/null 2>&1 && sbec affects check || true"

// HookResult describes the pre-commit hook state after InstallHookStatus.
type HookResult struct {
	State   string
	Path    string
	Message string
}

// InstallHook writes a pre-commit hook that runs HookLine. It does not touch a
// hook it did not write or a hooks directory that another tool manages; it
// returns a message that tells the user to add the line by hand.
func InstallHook(root string) (string, error) {
	result, err := InstallHookStatus(root)
	if err != nil {
		return "", err
	}
	return result.Message, nil
}

// InstallHookStatus writes a pre-commit hook that runs HookLine and returns
// structured hook status details.
func InstallHookStatus(root string) (HookResult, error) {
	if _, err := git(root, nil, "rev-parse", "--git-dir"); err != nil {
		return HookResult{State: "not-git"}, errors.New("not a Git repository; there is no commit to check")
	}
	manual := "add this line to your pre-commit hook: " + HookLine
	if custom, _ := git(root, nil, "config", "core.hooksPath"); len(bytes.TrimSpace(custom)) > 0 {
		return HookResult{State: "custom-hooks-path", Message: "core.hooksPath is set; " + manual}, nil
	}
	dir, err := git(root, nil, "rev-parse", "--git-path", "hooks")
	if err != nil {
		return HookResult{}, err
	}
	hooks := strings.TrimSpace(string(dir))
	if !filepath.IsAbs(hooks) {
		hooks = filepath.Join(root, hooks)
	}
	path := filepath.Join(hooks, "pre-commit")
	display := path
	if rel, err := filepath.Rel(root, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		display = filepath.ToSlash(rel)
	}
	if data, err := os.ReadFile(path); err == nil {
		if strings.Contains(string(data), HookLine) {
			return HookResult{State: "already-installed", Path: path, Message: "pre-commit hook already installed: " + display}, nil
		}
		return HookResult{State: "foreign-hook", Path: path, Message: "a pre-commit hook exists; " + manual}, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return HookResult{}, err
	}
	if err := os.MkdirAll(hooks, 0o755); err != nil {
		return HookResult{}, err
	}
	script := "#!/bin/sh\n# Written by sbec: remind about checked affects that a commit changes on one side only.\n" + HookLine + "\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		return HookResult{}, err
	}
	return HookResult{State: "installed", Path: path, Message: "pre-commit hook installed: " + display}, nil
}
