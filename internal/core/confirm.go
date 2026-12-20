package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ConfirmResult reports one confirmed file. Rewritten is false when the file
// already had the normalized bytes.
type ConfirmResult struct {
	Path      string `json:"path"`
	Kind      string `json:"kind"`
	Rewritten bool   `json:"rewritten"`
}

// ConfirmProblems collects every validation failure of one confirm call, so the
// writer can fix all files in one pass.
type ConfirmProblems []string

func (problems ConfirmProblems) Error() string {
	return "confirm rejected, nothing written:\n" + strings.Join(problems, "\n")
}

// Confirm asserts that documents are true for the source as it is now —
// after someone edited them directly, or reread them unchanged. It validates
// them, records the source identity of each file doc and normalizes registry
// metadata. Paths are .sbectrum files, or source paths for
// their file docs. All files are checked before any is written.
func Confirm(root, cwd string, paths []string) ([]ConfirmResult, error) {
	type pending struct {
		result   ConfirmResult
		file     string
		contents string
	}
	var problems ConfirmProblems
	var batch []pending
	var records confirmations
	for _, path := range paths {
		rel, err := workspacePath(root, cwd, path)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", path, err))
			continue
		}
		source, isDoc := docSourceTarget(rel)
		if isDoc && records == nil {
			release, err := lockConfirmed(root)
			if err != nil {
				return nil, err
			}
			defer release()
			records, err = readConfirmations(root)
			if err != nil {
				return nil, err
			}
		}
		file := filepath.Join(root, filepath.FromSlash(rel))
		markdown, err := readConfirmableFile(file)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", rel, err))
			continue
		}
		kind, contents, err := confirmFile(root, rel, markdown)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", rel, err))
			continue
		}
		if isDoc {
			hash, err := SourceHash(root, source)
			if err != nil {
				problems = append(problems, fmt.Sprintf("%s: %v", rel, err))
				continue
			}
			records[source] = hash
		}
		batch = append(batch, pending{ConfirmResult{Path: rel, Kind: kind, Rewritten: markdown.raw != contents}, file, contents})
	}
	if len(problems) > 0 {
		return nil, problems
	}
	results := make([]ConfirmResult, 0, len(batch))
	for _, item := range batch {
		if item.result.Rewritten {
			if err := writeAtomic(item.file, []byte(item.contents)); err != nil {
				return nil, err
			}
		}
		results = append(results, item.result)
	}
	if records != nil {
		if err := records.save(root); err != nil {
			return nil, err
		}
	}
	return results, nil
}

// workspacePath maps a cwd-relative, repo-relative, or absolute path to a
// .sbectrum file path relative to the workspace root.
func workspacePath(root, cwd, path string) (string, error) {
	slash := filepath.ToSlash(path)
	var rel string
	switch {
	case filepath.IsAbs(path):
		r, err := filepath.Rel(root, path)
		if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("outside the workspace")
		}
		rel = filepath.ToSlash(r)
	case path == "." || path == ".." || strings.HasPrefix(slash, "./") || strings.HasPrefix(slash, "../"):
		r, err := filepath.Rel(root, filepath.Join(cwd, filepath.FromSlash(slash)))
		if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("outside the workspace")
		}
		rel = filepath.ToSlash(r)
	default:
		r, err := filepath.Rel(root, filepath.Join(cwd, filepath.FromSlash(slash)))
		cwdValid := err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
		cwdRel := filepath.ToSlash(r)
		rootRel := filepath.ToSlash(filepath.Clean(filepath.FromSlash(slash)))
		rootValid := rootRel != ".." && !strings.HasPrefix(rootRel, "../")
		switch {
		case cwdValid && docOrSourceExists(root, cwdRel):
			rel = cwdRel
		case rootValid && docOrSourceExists(root, rootRel):
			rel = rootRel
		case rootValid && strings.HasPrefix(rootRel, DotDir+"/"):
			rel = rootRel
		case cwdValid:
			rel = cwdRel
		default:
			return "", fmt.Errorf("outside the workspace")
		}
	}
	if !strings.HasPrefix(rel, DotDir+"/") {
		rel = DotDir + "/docs/" + rel + ".md"
	}
	return rel, nil
}

func docOrSourceExists(root, rel string) bool {
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
		return true
	}
	if !strings.HasPrefix(rel, DotDir+"/") {
		if _, err := os.Stat(DocPath(root, rel)); err == nil {
			return true
		}
	}
	return false
}

// ChangedDocs collects added or modified confirmable .sbectrum/ Markdown files
// from the Git index and working tree. Unmodified stale docs are excluded.
func ChangedDocs(root string) ([]string, error) {
	if _, err := git(root, nil, "rev-parse", "--is-inside-work-tree"); err != nil {
		return nil, errors.New("confirm --changed requires a Git repository")
	}
	prefixOut, err := git(root, nil, "rev-parse", "--show-prefix")
	if err != nil {
		return nil, err
	}
	prefix := strings.TrimRight(string(prefixOut), "\r\n")
	statusOut, err := git(root, nil, "--no-optional-locks", "status", "--porcelain=v1", "-z", "--untracked-files=all", "--", DotDir)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var paths []string
	for rest := string(statusOut); len(rest) > 0; {
		entry, after, hasNull := strings.Cut(rest, "\x00")
		rest = after
		if len(entry) >= 4 {
			code, path := entry[:2], entry[3:]
			// A rename record has the old path after the destination.
			var original string
			if strings.ContainsAny(code, "RC") && hasNull {
				original, rest, hasNull = strings.Cut(rest, "\x00")
				if !strings.Contains(code, "R") {
					original = ""
				}
			}
			if prefix != "" {
				var ok bool
				path, ok = strings.CutPrefix(path, prefix)
				if originalPath, inWorkspace := strings.CutPrefix(original, prefix); inWorkspace {
					original = originalPath
				} else {
					original = ""
				}
				if !ok {
					if !hasNull {
						break
					}
					continue
				}
			}
			deleted := code == "!!" || code[1] == 'D' || (code[0] == 'D' && code[1] == ' ')
			if !deleted && isConfirmableDoc(path) && !seen[path] {
				if info, statErr := os.Stat(filepath.Join(root, filepath.FromSlash(path))); statErr == nil && !info.IsDir() && !unchangedRename(root, original, path) {
					seen[path] = true
					paths = append(paths, path)
				}
			}
		}
		if !hasNull {
			break
		}
	}
	sort.Strings(paths)
	return paths, nil
}

// unchangedRename skips a document whose path changed but whose content is
// still the same. Moving a stale document does not confirm it.
func unchangedRename(root, original, target string) bool {
	if original == "" {
		return false
	}
	previous, err := git(root, nil, "show", "HEAD:./"+original)
	if err != nil {
		return false
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(target)))
	return err == nil && string(data) == string(previous)
}

func isConfirmableDoc(rel string) bool {
	if !strings.HasPrefix(rel, DotDir+"/") || !strings.HasSuffix(rel, ".md") {
		return false
	}
	inner := strings.TrimPrefix(rel, DotDir+"/")
	kind, name, ok := strings.Cut(inner, "/")
	if !ok || name == "" {
		return false
	}
	switch kind {
	case "docs":
		return true
	case "guides":
		return !strings.Contains(name, "/")
	case "features":
		if !strings.Contains(name, "/") {
			return true
		}
		parts := strings.Split(name, "/")
		if len(parts) == 2 && (parts[1] == "SPEC.md" || parts[1] == "README.md") {
			return true
		}
		return len(parts) == 3 && parts[1] == "handoffs"
	default:
		return false
	}
}

func readConfirmableFile(file string) (Markdown, error) {
	if !strings.HasSuffix(file, ".md") {
		return Markdown{}, fmt.Errorf("not a Markdown document")
	}
	markdown, err := ReadMarkdown(file)
	if os.IsNotExist(err) {
		return Markdown{}, fmt.Errorf("file not found")
	}
	return markdown, err
}

func confirmFile(root, rel string, markdown Markdown) (string, string, error) {
	inner := strings.TrimPrefix(rel, DotDir+"/")
	kind, name, _ := strings.Cut(inner, "/")
	if kind == "docs" {
		source := strings.TrimSuffix(name, ".md")
		if err := confirmDoc(root, source, markdown); err != nil {
			return "", "", err
		}
		return "doc", markdown.raw, nil
	}
	previous, inHead := headVersion(root, rel)
	if kind == "features" && strings.Contains(name, "/") {
		pieces := strings.Split(name, "/")
		if len(pieces) == 2 && pieces[1] == "SPEC.md" {
			contents, err := confirmFeatureSpec(root, markdown, previous, inHead)
			return "feature", contents, err
		}
		if _, child, ok := featureChild(root, rel); ok {
			if child == "README.md" {
				if strings.TrimSpace(markdown.YAML) != "" {
					return "", "", fmt.Errorf("README has no feature metadata")
				}
				return "readme", renderMarkdown("", markdown.Body), nil
			}
			if hasKey(markdown.YAML, "status") || hasKey(markdown.YAML, "affects") {
				return "", "", fmt.Errorf("handoff must not duplicate feature metadata")
			}
			if strings.TrimSpace(markdown.Meta.Title) == "" {
				return "", "", fmt.Errorf("handoff needs a title")
			}
			if markdown.Meta.Lifecycle == "active" {
				siblings, err := listMarkdown(root, "features/"+pieces[0]+"/handoffs")
				if err != nil {
					return "", "", err
				}
				for _, sibling := range siblings {
					otherPath := DotDir + "/features/" + pieces[0] + "/handoffs/" + sibling
					if otherPath == rel {
						continue
					}
					other, err := ReadMarkdown(filepath.Join(root, filepath.FromSlash(otherPath)))
					if err != nil {
						return "", "", err
					}
					if other.Meta.Lifecycle == "active" {
						return "", "", fmt.Errorf("another handoff is active; supersede it first")
					}
				}
			}
			yaml, err := checkCommon(markdown)
			if err != nil {
				return "", "", err
			}
			yaml = recordDates(yaml, inHead, strings.TrimSpace(markdown.Body) != strings.TrimSpace(previous.Body))
			return "handoff", renderMarkdown(yaml, markdown.Body), nil
		}
	}
	switch {
	case contains(entryKinds, kind) && !strings.Contains(name, "/"):
		contents, err := confirmEntry(root, kind, markdown, previous, inHead)
		return strings.TrimSuffix(kind, "s"), contents, err
	}
	return "", "", fmt.Errorf("confirm handles file docs, features and guides")
}

func confirmDoc(root, source string, markdown Markdown) error {
	if err := ValidateSourcePath(root, source); err != nil {
		return err
	}
	if markdown.hasFrontmatter() {
		for _, line := range yamlLines(markdown.YAML) {
			if !indented(line) && strings.TrimSpace(line) != "" && !strings.HasPrefix(line, "#") {
				key, _, _ := strings.Cut(line, ":")
				if strings.TrimSpace(key) != "affects" {
					return fmt.Errorf("file doc frontmatter only supports affects")
				}
			}
		}
		if len(markdown.Meta.DocAffects) == 0 {
			return fmt.Errorf("remove frontmatter when the document has no affects")
		}
	}
	if err := checkDocAffects(root, source, markdown.Meta.DocAffects); err != nil {
		return err
	}
	if strings.Contains(markdown.Body, Sentinel("overview")) || strings.Contains(markdown.Body, Sentinel("notes")) {
		legacy, err := legacyNotes()
		if err != nil {
			return err
		}
		if !legacy {
			return fmt.Errorf("the body contains %s / %s sentinels; remove them, or set legacy_notes = true in ~/.sbectrum/config.toml to keep the legacy format", Sentinel("overview"), Sentinel("notes"))
		}
	}
	if _, problems, err := SourceSections(root, source); err != nil {
		return err
	} else if len(problems) > 0 {
		return fmt.Errorf("source %s: %s", source, strings.Join(problems, "; "))
	}
	return nil
}

func confirmEntry(root, kind string, markdown Markdown, previous Markdown, inHead bool) (string, error) {
	if strings.TrimSpace(markdown.Meta.Title) == "" {
		return "", fmt.Errorf("frontmatter needs a title")
	}
	yaml, err := checkCommon(markdown)
	if err != nil {
		return "", err
	}
	if kind == "features" {
		if !validStatus(kind, markdown.Meta.Status) {
			return "", fmt.Errorf("unknown status %q (planned, in-progress, done)", markdown.Meta.Status)
		}
	} else if hasKey(yaml, "status") {
		return "", fmt.Errorf("only features have a status")
	}
	if kind == "guides" && len(markdown.Meta.Affects) == 0 {
		return "", fmt.Errorf("a %s needs affects", strings.TrimSuffix(kind, "s"))
	}
	for _, path := range markdown.Meta.Affects {
		if err := validateAffect(root, kind, path); err != nil {
			return "", err
		}
	}
	body := markdown.Body
	if names := entryParts[kind]; names != nil {
		parts, err := SplitParts(body, names)
		if err != nil {
			return "", err
		}
		body = JoinParts(names, parts)
	}
	yaml = updateList(yaml, "affects", uniqueSorted(markdown.Meta.Affects))
	yaml = recordDates(yaml, inHead, strings.TrimSpace(body) != strings.TrimSpace(previous.Body))
	return renderMarkdown(yaml, body), nil
}

func checkCommon(markdown Markdown) (string, error) {
	if !lifecycles[markdown.Meta.Lifecycle] {
		return "", fmt.Errorf("unknown lifecycle %q (active, superseded, archived)", markdown.Meta.Lifecycle)
	}
	if !hasKey(markdown.YAML, "lifecycle") {
		return updateScalar(markdown.YAML, "lifecycle", "active"), nil
	}
	return markdown.YAML, nil
}

// recordDates writes created for a file new since HEAD and the update date
// when the body changed against HEAD. A file outside git counts as new.
// ponytail: comparing against HEAD means a second confirm on a later day of
// the same uncommitted edit moves the date again; store a body hash if that
// ever matters.
func recordDates(yaml string, inHead, changed bool) string {
	if !inHead {
		if !hasKey(yaml, "created") {
			yaml = updateScalar(yaml, "created", today())
		}
		return yaml
	}
	if changed {
		yaml = updateScalar(yaml, "updated", today())
	}
	return yaml
}

// headVersion reads the committed version of a workspace file, if any.
func headVersion(root, rel string) (Markdown, bool) {
	// "./" keeps the path relative to the workspace when the git root is above it.
	data, err := git(root, nil, "show", "HEAD:./"+rel)
	if err != nil {
		return Markdown{}, false
	}
	yaml, body, ok := splitFrontmatter(string(data))
	if !ok {
		return Markdown{}, true
	}
	return Markdown{YAML: yaml, Body: body}, true
}

func hasKey(yaml, key string) bool {
	for _, line := range yamlLines(yaml) {
		if !indented(line) && strings.HasPrefix(line, key+":") {
			return true
		}
	}
	return false
}

func confirmFeatureSpec(root string, markdown, previous Markdown, inHead bool) (string, error) {
	if strings.TrimSpace(markdown.Meta.Title) == "" {
		return "", fmt.Errorf("SPEC needs a title")
	}
	yaml, err := checkCommon(markdown)
	if err != nil {
		return "", err
	}
	if !validStatus("features", markdown.Meta.Status) {
		return "", fmt.Errorf("invalid feature status")
	}
	for _, path := range markdown.Meta.Affects {
		if err := validateAffect(root, "features", path); err != nil {
			return "", err
		}
	}
	yaml = updateList(yaml, "affects", uniqueSorted(markdown.Meta.Affects))
	yaml = recordDates(yaml, inHead, strings.TrimSpace(markdown.Body) != strings.TrimSpace(previous.Body))
	return renderMarkdown(yaml, markdown.Body), nil
}
