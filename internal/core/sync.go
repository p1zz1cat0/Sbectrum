package core

import (
	"bytes"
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
	RemovedOrphans   []string     `json:"removedOrphans"`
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
	report, err := syncDocuments(root)
	if err != nil {
		return report, err
	}
	report.Index, err = updateIndexOnSync(root)
	if err != nil {
		report.Warnings = append(report.Warnings, "index update: "+err.Error())
	}
	return report, nil
}

func syncDocuments(root string) (SyncReport, error) {
	report := SyncReport{Moved: []Move{}, RemovedOrphans: []string{}, RemovedEmptyDocs: []string{}, NewFiles: []string{}, StaleDocs: []string{}, BrokenLinks: []BrokenLink{}, Warnings: []string{}}
	release, err := lockConfirmed(root)
	if err != nil {
		return report, err
	}
	defer release()
	records, err := readConfirmations(root)
	if err != nil {
		return report, err
	}
	config, err := LoadConfig(root)
	if err != nil {
		return report, err
	}
	files, err := Scan(root, config)
	if err != nil {
		return report, err
	}
	report.ScannedCount = len(files)
	current := make(map[string]bool, len(files))
	for _, file := range files {
		current[file.Path] = true
	}
	renamed, err := applySyncRenames(root, current)
	if err != nil {
		return report, err
	}
	var kept []string
	if report.Moved, report.RemovedOrphans, kept, err = reconcileDocs(root, current, renamed); err != nil {
		return report, err
	}
	for _, source := range kept {
		report.Warnings = append(report.Warnings, "orphan doc kept, git cannot restore its changes: "+DocRel(source))
	}
	// Move retired registry records before checking links.
	_, warnings, err := archiveRetired(root)
	if err != nil {
		return report, err
	}
	report.Warnings = append(report.Warnings, warnings...)
	for _, move := range report.Moved {
		delete(records, move.To)
		if hash := records[move.From]; hash != "" {
			records[move.To] = hash
		}
		delete(records, move.From)
	}
	docSet, keptDocs, removedEmpty, err := collectSyncedDocs(root)
	if err != nil {
		return report, err
	}
	report.RemovedEmptyDocs = removedEmpty
	for source := range records {
		if !docSet[source] {
			delete(records, source)
		}
	}
	if err := records.save(root); err != nil {
		return report, err
	}
	docRels := make([]string, 0, len(report.RemovedOrphans)+len(removedEmpty)+2*len(report.Moved))
	for _, source := range report.RemovedOrphans {
		docRels = append(docRels, DocRel(source))
	}
	for _, source := range removedEmpty {
		docRels = append(docRels, DocRel(source))
	}
	for _, move := range report.Moved {
		docRels = append(docRels, DocRel(move.From), DocRel(move.To))
	}
	if _, err := stageChanged(root, docRels); err != nil {
		report.Warnings = append(report.Warnings, "git add: "+err.Error())
	}
	if report.StaleDocs, err = collectStaleDocs(root, records, keptDocs, current); err != nil {
		return report, err
	}
	for path := range current {
		if !docSet[path] {
			report.NewFiles = append(report.NewFiles, path)
		}
	}
	report.DocCount = len(keptDocs)
	if report.BrokenLinks, err = brokenLinks(root, keptDocs); err != nil {
		return report, err
	}
	if report.BrokenLinks == nil {
		report.BrokenLinks = []BrokenLink{}
	}
	sort.Slice(report.Moved, func(i, j int) bool { return report.Moved[i].From < report.Moved[j].From })
	sort.Strings(report.RemovedOrphans)
	sort.Strings(report.RemovedEmptyDocs)
	sort.Strings(report.NewFiles)
	sort.Strings(report.StaleDocs)
	return report, nil
}

func applySyncRenames(root string, current map[string]bool) (map[string]string, error) {
	renamed := map[string]string{}
	moves := worktreeRenames(root)
	for _, move := range moves {
		renamed[move.From] = move.To
	}
	for from, to := range committedRenames(root) {
		if current[from] || !current[to] {
			continue
		}
		if _, exists := renamed[from]; !exists {
			renamed[from] = to
		}
		moves = append(moves, Move{From: from, To: to})
	}
	if len(moves) == 0 {
		return renamed, nil
	}
	return renamed, rewriteAllAffects(root, moves)
}

func rewriteAllAffects(root string, moves []Move) error {
	targets := make(map[string]string, len(moves))
	// Apply later moves to each destination before storing it.
	for i := len(moves) - 1; i >= 0; i-- {
		move := moves[i]
		to := move.To
		if next, ok := targets[to]; ok {
			to = next
		}
		targets[move.From] = to
	}
	if err := rewriteRecordAffects(root, targets); err != nil {
		return err
	}
	return rewriteDocAffects(root, targets)
}

// reconcileDocs moves the docs of renamed sources. It removes a doc whose
// source is gone when git can restore it. It keeps the other orphan docs in
// place and returns them as kept.
func reconcileDocs(root string, current map[string]bool, renamed map[string]string) ([]Move, []string, []string, error) {
	docs, err := listMarkdown(root, "docs")
	if err != nil {
		return nil, nil, nil, err
	}
	moved, removed, kept := []Move{}, []string{}, []string{}
	for _, doc := range docs {
		source := strings.TrimSuffix(doc, ".md")
		to, renamedSource := renamed[source]
		isRenamed := renamedSource && current[to]
		if isRenamed && !docExists(root, to) {
			if err := moveDoc(root, source, to); err != nil {
				return nil, nil, nil, err
			}
			moved = append(moved, Move{From: source, To: to})
			continue
		}
		if current[source] && !isRenamed {
			continue
		}
		if !gitCanRestore(root, DotDir+"/docs/"+doc) {
			kept = append(kept, source)
			continue
		}
		path := DocPath(root, source)
		if err := os.Remove(path); err != nil {
			return nil, nil, nil, err
		}
		removeEmptyParents(filepath.Dir(path), filepath.Join(root, DotDir, "docs"))
		removed = append(removed, source)
	}
	return moved, removed, kept, nil
}

// gitCanRestore reports whether the file at rel is the same as in HEAD.
func gitCanRestore(root, rel string) bool {
	if !hasGitDir(root) {
		return false
	}
	if _, err := git(root, nil, "cat-file", "-e", "HEAD:./"+rel); err != nil {
		return false
	}
	_, err := git(root, nil, "diff", "--quiet", "HEAD", "--", rel)
	return err == nil
}

// stageChanged stages the paths in rels that have changes that are not
// staged, and returns them. Paths that git does not know are ignored.
func stageChanged(root string, rels []string) ([]string, error) {
	if len(rels) == 0 || !hasGitDir(root) {
		return nil, nil
	}
	args := append([]string{"ls-files", "-z", "--modified", "--others", "--exclude-standard", "--"}, rels...)
	output, err := git(root, nil, args...)
	if err != nil {
		return nil, err
	}
	changed := []string{}
	seen := map[string]bool{}
	for _, path := range strings.Split(string(output), "\x00") {
		if path != "" && !seen[path] {
			seen[path] = true
			changed = append(changed, path)
		}
	}
	if len(changed) == 0 {
		return nil, nil
	}
	if _, err := git(root, nil, append([]string{"add", "-A", "--"}, changed...)...); err != nil {
		return nil, err
	}
	return changed, nil
}

func collectSyncedDocs(root string) (map[string]bool, []syncedDoc, []string, error) {
	docs, err := listMarkdown(root, "docs")
	if err != nil {
		return nil, nil, nil, err
	}
	docSet := make(map[string]bool, len(docs))
	kept := make([]syncedDoc, 0, len(docs))
	removedEmpty := []string{}
	docsRoot := filepath.Join(root, DotDir, "docs")
	for _, doc := range docs {
		source := strings.TrimSuffix(doc, ".md")
		docPath := filepath.Join(docsRoot, filepath.FromSlash(doc))
		markdown, err := ReadMarkdown(docPath)
		if err != nil {
			return nil, nil, nil, err
		}
		if BodyEmpty(markdown.Body) && strings.TrimSpace(markdown.YAML) == "" {
			if err := os.Remove(docPath); err != nil {
				return nil, nil, nil, err
			}
			removeEmptyParents(filepath.Dir(docPath), docsRoot)
			removedEmpty = append(removedEmpty, source)
			continue
		}
		docSet[source] = true
		kept = append(kept, syncedDoc{
			doc:     doc,
			source:  source,
			affects: markdown.Meta.Affects,
		})
	}
	return docSet, kept, removedEmpty, nil
}

// collectStaleDocs skips a kept orphan doc, because its source is gone.
func collectStaleDocs(root string, records confirmations, kept []syncedDoc, current map[string]bool) ([]string, error) {
	stale := []string{}
	var active []syncedDoc
	var activePaths []string
	for _, item := range kept {
		if current[item.source] {
			active = append(active, item)
			activePaths = append(activePaths, item.source)
		}
	}
	if len(activePaths) == 0 {
		return stale, nil
	}
	hashes := NewSourceHashes(root)
	hashes.Warm(activePaths)
	for _, item := range active {
		hash, err := hashes.Hash(item.source)
		if err != nil {
			return nil, err
		}
		if records[item.source] != hash {
			stale = append(stale, item.source)
		}
	}
	return stale, nil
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

func removeEmptyParents(path, stop string) {
	for path != stop && strings.HasPrefix(path, stop+string(filepath.Separator)) {
		if err := os.Remove(path); err != nil {
			return
		}
		path = filepath.Dir(path)
	}
}

type syncedDoc struct {
	doc     string
	source  string
	affects []string
}

func brokenLinks(root string, docs []syncedDoc) ([]BrokenLink, error) {
	var result []BrokenLink
	for _, item := range docs {
		docRel := filepath.ToSlash(filepath.Join(DotDir, "docs", item.doc))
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
	staged := indexRenames(root, nil)
	indexOutput, err := git(root, nil, "rev-parse", "--git-path", "index")
	if err != nil {
		return staged
	}
	index := strings.TrimSpace(string(indexOutput))
	if !filepath.IsAbs(index) {
		index = filepath.Join(root, index)
	}
	temp, err := os.CreateTemp("", "sbectrum-index-*")
	if err != nil {
		return staged
	}
	temp.Close()
	defer os.Remove(temp.Name())
	source, err := os.Open(index)
	if err != nil {
		return staged
	}
	target, err := os.OpenFile(temp.Name(), os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		source.Close()
		return staged
	}
	_, copyErr := io.Copy(target, source)
	source.Close()
	target.Close()
	if copyErr != nil {
		return staged
	}
	env := []string{"GIT_INDEX_FILE=" + temp.Name()}
	if _, err := git(root, env, "add", "-A", "--ignore-errors"); err != nil {
		return staged
	}
	// The staged rename can survive a working-tree change that makes the
	// files too different for Git to detect a rename in the temporary index.
	moves := indexRenames(root, env)
	seen := map[string]bool{}
	for _, move := range moves {
		seen[move.From] = true
	}
	for _, move := range staged {
		if seen[move.From] {
			continue
		}
		if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(move.To))); err == nil && info.Mode().IsRegular() {
			moves = append(moves, move)
		}
	}
	return moves
}

func indexRenames(root string, env []string) []Move {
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
