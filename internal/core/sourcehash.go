package core

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// SourceHashes resolves source file identities for multiple paths.
// In a Git repository, unchanged files use the index blob id and dirty files
// use git hash-object. Outside Git, SourceHashes falls back to content sha256.
type SourceHashes struct {
	root   string
	ready  bool
	git    bool
	index  map[string]string
	dirty  map[string]bool
	cached map[string]string
}

func NewSourceHashes(root string) *SourceHashes {
	return &SourceHashes{
		root:   root,
		index:  map[string]string{},
		dirty:  map[string]bool{},
		cached: map[string]string{},
	}
}

// SourceHash returns the identity of one source file.
func SourceHash(root, path string) (string, error) {
	if os.Getenv("GIT_DIR") != "" || os.Getenv("GIT_WORK_TREE") != "" || os.Getenv("GIT_CEILING_DIRECTORIES") != "" {
		return NewSourceHashes(root).Hash(path)
	}
	file := filepath.Join(root, filepath.FromSlash(path))
	if !hasGitDir(root) {
		return HashFile(file)
	}
	oid, err := hashObject(root, file)
	if err != nil {
		// Fall back to sha256 when the detected .git entry is not a valid repository.
		if _, statErr := os.Stat(file); statErr == nil {
			if _, gitErr := git(root, nil, "rev-parse", "--git-dir"); gitErr != nil {
				return HashFile(file)
			}
		}
		return "", err
	}
	return "git:" + oid, nil
}

// Warm hashes dirty or untracked paths from the list in one git call.
func (hashes *SourceHashes) Warm(paths []string) {
	if len(paths) == 0 {
		return
	}
	hashes.load()
	if !hashes.git {
		return
	}
	absRoot, err := filepath.Abs(hashes.root)
	if err != nil {
		return
	}
	var pending []string
	var stdin strings.Builder
	seen := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		if _, dup := seen[path]; dup {
			continue
		}
		seen[path] = struct{}{}
		if _, ok := hashes.cached[path]; ok {
			continue
		}
		if _, ok := hashes.index[path]; ok && !hashes.dirty[path] {
			continue
		}
		file := filepath.Join(absRoot, filepath.FromSlash(path))
		if !safeStdinPath(file) {
			continue
		}
		pending = append(pending, path)
		stdin.WriteString(file)
		stdin.WriteByte('\n')
	}
	if len(pending) == 0 {
		return
	}
	oids, ok := hashObjects(hashes.root, stdin.String(), len(pending))
	if !ok {
		return
	}
	for i, path := range pending {
		hashes.cached[path] = oids[i]
	}
}

// Hash returns "git:<oid>" in a git repository and "sha256:<hex>" otherwise.
func (hashes *SourceHashes) Hash(path string) (string, error) {
	hashes.load()
	file := filepath.Join(hashes.root, filepath.FromSlash(path))
	if !hashes.git {
		return HashFile(file)
	}
	if oid, ok := hashes.cached[path]; ok {
		return "git:" + oid, nil
	}
	if oid, ok := hashes.index[path]; ok && !hashes.dirty[path] {
		return "git:" + oid, nil
	}
	oid, err := hashObject(hashes.root, file)
	if err != nil {
		return "", err
	}
	hashes.cached[path] = oid
	return "git:" + oid, nil
}

// load reads the index and the working tree status once. Index paths are
// relative to the workspace root, while porcelain status paths are relative to
// the repository top-level.
func (hashes *SourceHashes) load() {
	if hashes.ready {
		return
	}
	hashes.ready = true
	prefix, ok := gitWorktreePrefix(hashes.root)
	if !ok {
		return
	}
	var (
		index, status       []byte
		indexErr, statusErr error
		wg                  sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		index, indexErr = git(hashes.root, nil, "ls-files", "-s", "-z")
	}()
	go func() {
		defer wg.Done()
		status, statusErr = git(hashes.root, nil, "--no-optional-locks", "status", "--porcelain", "-z")
	}()
	wg.Wait()
	if indexErr != nil || statusErr != nil {
		return
	}
	hashes.git = true
	for rest := string(index); len(rest) > 0; {
		record, after, hasNull := strings.Cut(rest, "\x00")
		if tab := strings.IndexByte(record, '\t'); tab >= 0 {
			fields := strings.Fields(record[:tab])
			if len(fields) >= 3 {
				hashes.index[record[tab+1:]] = fields[1]
			}
		}
		if !hasNull {
			break
		}
		rest = after
	}
	for rest := string(status); len(rest) > 0; {
		entry, after, hasNull := strings.Cut(rest, "\x00")
		rest = after
		if len(entry) >= 4 {
			code, path := entry[:2], entry[3:]
			// Skip the source path that follows a rename or copy record.
			if strings.ContainsAny(code, "RC") && hasNull {
				_, rest, hasNull = strings.Cut(rest, "\x00")
			}
			if prefix != "" {
				var inRoot bool
				path, inRoot = strings.CutPrefix(path, prefix)
				if !inRoot {
					if !hasNull {
						break
					}
					continue
				}
			}
			hashes.dirty[path] = true
		}
		if !hasNull {
			break
		}
	}
}

// hasGitDir reports whether root can belong to a Git repository.
func hasGitDir(root string) bool {
	_, ok := gitWorktreePrefix(root)
	return ok
}

// gitWorktreePrefix locates the enclosing Git root and returns root's slash
// prefix inside that worktree, or "" when root is the Git root itself.
func gitWorktreePrefix(root string) (string, bool) {
	if os.Getenv("GIT_DIR") != "" || os.Getenv("GIT_WORK_TREE") != "" {
		return "", true
	}
	start, err := filepath.Abs(root)
	if err != nil {
		return "", true
	}
	if resolved, err := filepath.EvalSymlinks(start); err == nil {
		start = resolved
	}
	dir := start
	for {
		dotGit := filepath.Join(dir, ".git")
		if info, err := os.Stat(dotGit); err == nil {
			valid := !info.IsDir()
			if info.IsDir() {
				_, headErr := os.Stat(filepath.Join(dotGit, "HEAD"))
				valid = headErr == nil
			}
			if valid {
				if start == dir {
					return "", true
				}
				rel, err := filepath.Rel(dir, start)
				if err != nil || rel == "." {
					return "", true
				}
				return filepath.ToSlash(rel) + "/", true
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

// safeStdinPath rejects characters that git hash-object --stdin-paths splits or unquotes.
func safeStdinPath(file string) bool {
	return !strings.ContainsAny(file, "\r\n\"\\")
}

// hashObjects computes blob ids for newline-separated paths in one git call.
func hashObjects(root, stdin string, count int) ([]string, bool) {
	cmd := exec.Command("git", "hash-object", "--stdin-paths")
	cmd.Dir = root
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.Output()
	if err != nil {
		return nil, false
	}
	lines := strings.Split(strings.TrimRight(string(out), "\r\n"), "\n")
	if len(lines) != count {
		return nil, false
	}
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			return nil, false
		}
		lines[i] = line
	}
	return lines, true
}

// hashObject computes a blob id without writing the object database.
func hashObject(root, file string) (string, error) {
	var stderr bytes.Buffer
	cmd := exec.Command("git", "hash-object", "--", file)
	cmd.Dir = root
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if _, statErr := os.Stat(file); statErr != nil {
			return "", statErr
		}
		if message := strings.TrimSpace(stderr.String()); message != "" {
			return "", fmt.Errorf("git hash-object: %s", message)
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
