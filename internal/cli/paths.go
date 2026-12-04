package cli

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"sbectrum/internal/core"
)

// reportedError marks an error whose details were already written to stderr.
type reportedError struct {
	message string
}

func (e reportedError) Error() string {
	return e.message
}

// collectTargets reads target names from positional arguments, "-" placeholders,
// or piped stdin. Empty lines are ignored.
func collectTargets(ctx *Context, args []string) ([]string, bool, error) {
	hasDash := false
	for _, arg := range args {
		if arg == "-" {
			hasDash = true
			break
		}
	}
	if hasDash {
		stdinLines, err := readTargetLines(ctx.Stdin)
		if err != nil {
			return nil, true, err
		}
		targets := make([]string, 0, len(args)+len(stdinLines))
		for _, arg := range args {
			if arg == "-" {
				targets = append(targets, stdinLines...)
				continue
			}
			if trimmed := strings.TrimSpace(arg); trimmed != "" {
				targets = append(targets, trimmed)
			}
		}
		return targets, true, nil
	}
	if len(args) == 0 {
		if isTerminal(ctx.Stdin) {
			return nil, false, nil
		}
		lines, err := readTargetLines(ctx.Stdin)
		if err != nil {
			return nil, true, err
		}
		return lines, true, nil
	}
	return args, false, nil
}

func readTargetLines(reader io.Reader) ([]string, error) {
	if reader == nil {
		return nil, nil
	}
	buf := bufio.NewReader(reader)
	var lines []string
	for {
		line, err := buf.ReadString('\n')
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			lines = append(lines, trimmed)
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return lines, nil
			}
			return nil, err
		}
	}
}

// resolveInputPath normalizes a CWD-relative, repo-root-relative, or absolute
// input path to a repository-relative POSIX path. When allowRegistryRef is
// true, inputs that do not map to workspace files stay unchanged for record
// resolution.
func resolveInputPath(root, cwd, input string, allowRegistryRef bool) (string, error) {
	if input == "" {
		if allowRegistryRef {
			return "", nil
		}
		return "", errors.New("empty path")
	}
	slash := filepath.ToSlash(input)
	if filepath.IsAbs(input) {
		if rel, ok := relFromRoot(root, input); ok {
			return rel, nil
		}
		return "", errors.New("outside the workspace")
	}
	if input == "." || input == ".." || strings.HasPrefix(slash, "./") || strings.HasPrefix(slash, "../") {
		if rel, ok := relFromRoot(root, filepath.Join(cwd, filepath.FromSlash(slash))); ok {
			return rel, nil
		}
		return "", errors.New("outside the workspace")
	}
	cwdRel, cwdOK := relFromRoot(root, filepath.Join(cwd, filepath.FromSlash(slash)))
	rootRel := filepath.ToSlash(filepath.Clean(filepath.FromSlash(slash)))
	rootOK := rootRel != ".." && !strings.HasPrefix(rootRel, "../")
	switch {
	case cwdOK && workspaceEntryExists(root, cwdRel):
		return cwdRel, nil
	case rootOK && workspaceEntryExists(root, rootRel):
		return rootRel, nil
	case rootOK && strings.HasPrefix(rootRel, core.DotDir+"/"):
		return rootRel, nil
	case allowRegistryRef:
		return input, nil
	case cwdOK:
		return cwdRel, nil
	default:
		return "", errors.New("outside the workspace")
	}
}

func resolveInputPaths(root, cwd string, inputs []string, allowRegistryRef bool) ([]string, error) {
	resolved := make([]string, 0, len(inputs))
	for _, input := range inputs {
		value, err := resolveInputPath(root, cwd, input, allowRegistryRef)
		if err != nil {
			return nil, err
		}
		resolved = append(resolved, value)
	}
	return resolved, nil
}

// resolveWherePaths normalizes CWD-relative and repo-root-relative --path
// filters for semantic search while preserving glob patterns.
func resolveWherePaths(root, cwd string, patterns []string) ([]string, error) {
	resolved := make([]string, 0, len(patterns))
	for _, pattern := range patterns {
		if pattern == "" {
			resolved = append(resolved, pattern)
			continue
		}
		slash := filepath.ToSlash(pattern)
		if filepath.IsAbs(pattern) {
			if rel, ok := relFromRoot(root, pattern); ok {
				resolved = append(resolved, rel)
			} else {
				resolved = append(resolved, pattern)
			}
			continue
		}
		if strings.ContainsAny(slash, "*?[\\") {
			if strings.HasPrefix(slash, "./") || strings.HasPrefix(slash, "../") {
				prefix, rest := splitGlobPattern(slash)
				absPrefix := filepath.Join(cwd, filepath.FromSlash(prefix))
				if rel, ok := relFromRoot(root, absPrefix); ok {
					resolved = append(resolved, joinSlash(rel, rest))
				} else {
					resolved = append(resolved, joinSlash("../outside", rest))
				}
				continue
			}
			prefix, rest := splitGlobPattern(slash)
			if prefix != "" && prefix != "." {
				cwdRel, cwdOK := relFromRoot(root, filepath.Join(cwd, filepath.FromSlash(prefix)))
				if cwdOK && workspacePathExists(root, cwdRel) {
					resolved = append(resolved, joinSlash(cwdRel, rest))
					continue
				}
			}
			resolved = append(resolved, slash)
			continue
		}
		rel, err := resolveInputPath(root, cwd, pattern, false)
		if err != nil {
			// Pass an escaping relative form so Core reports its standard --path error.
			resolved = append(resolved, "../"+filepath.Base(pattern))
			continue
		}
		resolved = append(resolved, rel)
	}
	return resolved, nil
}

func splitGlobPattern(pattern string) (prefix, rest string) {
	idx := strings.IndexAny(pattern, "*?[\\")
	if idx < 0 {
		return pattern, ""
	}
	slash := strings.LastIndexByte(pattern[:idx], '/')
	if slash < 0 {
		return "", pattern
	}
	return pattern[:slash], pattern[slash+1:]
}

func joinSlash(prefix, rest string) string {
	if prefix == "" || prefix == "." {
		return rest
	}
	if rest == "" {
		return prefix
	}
	return strings.TrimSuffix(prefix, "/") + "/" + rest
}

func relFromRoot(root, abs string) (string, bool) {
	cleanRoot := filepath.Clean(root)
	cleanAbs := filepath.Clean(abs)
	if rel, err := filepath.Rel(cleanRoot, cleanAbs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(rel), true
	}
	evalRoot, errRoot := filepath.EvalSymlinks(cleanRoot)
	evalAbs, errAbs := evalSymlinksOrParent(cleanAbs)
	if errRoot == nil && errAbs == nil {
		if rel, err := filepath.Rel(evalRoot, evalAbs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return filepath.ToSlash(rel), true
		}
	}
	return "", false
}

func evalSymlinksOrParent(abs string) (string, error) {
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved, nil
	}
	dir, base := filepath.Split(abs)
	if dir == "" || dir == abs {
		return abs, nil
	}
	resolvedDir, err := filepath.EvalSymlinks(filepath.Clean(dir))
	if err != nil {
		return "", err
	}
	return filepath.Join(resolvedDir, base), nil
}

func workspacePathExists(root, rel string) bool {
	if rel == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil
}

func workspaceEntryExists(root, rel string) bool {
	if workspacePathExists(root, rel) {
		return true
	}
	if !strings.HasPrefix(rel, core.DotDir+"/") {
		if _, err := os.Stat(core.DocPath(root, rel)); err == nil {
			return true
		}
	}
	return false
}

// relPOSIX converts a repository-relative POSIX path to a CWD-relative POSIX path.
func relPOSIX(cwd, root, repoRel string) string {
	if repoRel == "" {
		return ""
	}
	if cwd == "" || root == "" {
		return repoRel
	}
	abs := filepath.Join(root, filepath.FromSlash(repoRel))
	return relFromAbs(cwd, abs)
}

// relFromAbs converts an absolute path to a CWD-relative POSIX path.
func relFromAbs(cwd, abs string) string {
	if cwd == "" {
		return filepath.ToSlash(abs)
	}
	cleanCWD := filepath.Clean(cwd)
	cleanAbs := filepath.Clean(abs)
	if rel, err := filepath.Rel(cleanCWD, cleanAbs); err == nil {
		return filepath.ToSlash(rel)
	}
	evalCWD, errCWD := filepath.EvalSymlinks(cleanCWD)
	evalAbs, errAbs := evalSymlinksOrParent(cleanAbs)
	if errCWD == nil && errAbs == nil {
		if rel, err := filepath.Rel(evalCWD, evalAbs); err == nil {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(abs)
}

func displayTarget(cwd, root, raw, resolved string) string {
	if resolved == "" {
		return raw
	}
	if filepath.IsAbs(raw) || workspaceEntryExists(root, resolved) || strings.HasPrefix(resolved, core.DotDir+"/") {
		return relPOSIX(cwd, root, resolved)
	}
	return raw
}

// sanitizeWorkspacePaths replaces workspace absolute paths in text with
// CWD-relative POSIX paths so stderr never leaks absolute workspace paths.
func sanitizeWorkspacePaths(cwd, root, text string) string {
	if root == "" || text == "" {
		return text
	}
	candidates := []string{filepath.Clean(root)}
	if eval, err := filepath.EvalSymlinks(candidates[0]); err == nil && eval != candidates[0] {
		candidates = append(candidates, eval)
	}
	for _, prefix := range candidates {
		if prefix == "" || prefix == string(filepath.Separator) {
			continue
		}
		text = replaceAbsPrefix(cwd, prefix, text)
	}
	return text
}

func replaceAbsPrefix(cwd, prefix, text string) string {
	var out strings.Builder
	pos := 0
	for {
		idx := strings.Index(text[pos:], prefix)
		if idx < 0 {
			out.WriteString(text[pos:])
			break
		}
		start := pos + idx
		if start > 0 && !isPathBoundaryBefore(text[start-1]) {
			out.WriteString(text[pos : start+len(prefix)])
			pos = start + len(prefix)
			continue
		}
		end := start + len(prefix)
		if end < len(text) && text[end] == filepath.Separator {
			end = scanAbsPathEnd(text, end)
			out.WriteString(text[pos:start])
			out.WriteString(relFromAbs(cwd, text[start:end]))
			pos = end
			continue
		}
		if end == len(text) || isPathBoundaryAfter(text[end]) {
			out.WriteString(text[pos:start])
			out.WriteString(relFromAbs(cwd, prefix))
			pos = end
			continue
		}
		out.WriteString(text[pos : start+len(prefix)])
		pos = start + len(prefix)
	}
	return out.String()
}

func isPathBoundaryBefore(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == ':' || b == '"' || b == '\'' || b == '(' || b == '='
}

func isPathBoundaryAfter(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == ':' || b == '"' || b == '\'' || b == ')' || b == ','
}

func scanAbsPathEnd(text string, start int) int {
	for i := start; i < len(text); i++ {
		switch text[i] {
		case '\n', '\r', '"', '\'', ')', '\x00':
			return i
		case ':':
			if i+1 == len(text) || text[i+1] == ' ' || text[i+1] == '\n' || text[i+1] == '\r' {
				return i
			}
		}
	}
	return len(text)
}
