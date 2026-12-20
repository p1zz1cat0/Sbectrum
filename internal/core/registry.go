package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

var lifecycles = map[string]bool{"active": true, "superseded": true, "archived": true}

// recordStatuses keeps feature status values separate from document lifecycle.
var recordStatuses = map[string]map[string]bool{
	"features": {"planned": true, "in-progress": true, "done": true},
}

var registryKinds = map[string]bool{"features": true, "guides": true}

// entryKinds are the registry kinds attached to source paths through affects.
var entryKinds = []string{"features", "guides"}

// Covers reports whether an affects entry names path itself or a directory
// that contains it. Guides declare directories; other kinds list files only.
func Covers(affect, path string) bool {
	return affect == path || strings.HasPrefix(path, strings.TrimSuffix(affect, "/")+"/")
}

// validateAffect checks one affects entry. A guide boundary can be a
// directory or a file anywhere in the repository; the other kinds need a
// scanned source file.
func validateAffect(root, kind, path string) error {
	if kind != "guides" {
		return ValidateSourcePath(root, path)
	}
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(path)))
	if path == "" || filepath.IsAbs(path) || clean != path || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return fmt.Errorf("invalid repository-relative path: %s", path)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(path))); err != nil {
		return fmt.Errorf("path not found: %s", path)
	}
	return nil
}

func validStatus(kind, status string) bool {
	set, ok := recordStatuses[kind]
	if !ok {
		return false
	}
	return set[status]
}

func defaultStatus(kind string) string {
	switch kind {
	case "features":
		return "planned"
	}
	return ""
}

type Record struct {
	References  []Reference     `json:"references,omitempty"`
	Kind        string          `json:"kind,omitempty"`
	File        string          `json:"file"`
	Title       string          `json:"title"`
	Lifecycle   string          `json:"lifecycle"`
	Status      string          `json:"status,omitempty"`
	Created     string          `json:"created,omitempty"`
	Updated     string          `json:"updated,omitempty"`
	Affects     []string        `json:"affects,omitempty"`
	Attachments []Attachment    `json:"attachments,omitempty"`
	Body        string          `json:"body,omitempty"`
	Feature     *FeatureContent `json:"feature,omitempty"`
	// Parts splits Body for kinds with sentinel parts (EntryParts).
	Parts []Part `json:"parts,omitempty"`
	Done  *int   `json:"done,omitempty"`
	Total *int   `json:"total,omitempty"`
}

// recordFromMarkdown is the single place frontmatter turns into a Record, so
// every kind picks up its own fields consistently.
func recordFromMarkdown(kind, file string, markdown Markdown) Record {
	record := Record{Kind: strings.TrimSuffix(kind, "s"), File: file, Title: markdown.Meta.Title, Lifecycle: markdown.Meta.Lifecycle, Created: markdown.Meta.Created, Updated: markdown.Meta.Updated, Affects: markdown.Meta.Affects, Attachments: markdown.Meta.Attachments, Body: markdown.Body, Parts: namedParts(kind, markdown.Body)}
	switch kind {
	case "features":
		record.Status = markdown.Meta.Status
		done, total := CheckboxProgress(markdown.Body)
		record.Done, record.Total = &done, &total
	}
	return record
}

func Records(root, kind string) ([]Record, error) {
	if !registryKinds[kind] {
		return nil, fmt.Errorf("unknown registry kind: %s", kind)
	}
	files, err := listMarkdown(root, kind)
	if kind == "features" {
		files, err = featureFiles(root)
	}
	if err != nil {
		return nil, err
	}
	result := make([]Record, 0, len(files))
	for _, file := range files {
		if kind == "features" {
			record, err := loadFeature(root, file)
			if err != nil {
				return nil, err
			}
			result = append(result, record)
			continue
		}
		markdown, err := ReadMarkdown(recordPath(root, kind, file))
		if err != nil {
			return nil, err
		}
		record := recordFromMarkdown(kind, file, markdown)
		result = append(result, record)
	}
	return result, nil
}

// nextRecordFile picks the next numeric prefix for a kind.
func nextRecordFile(root, kind, title string) (string, error) {
	records, err := Records(root, kind)
	if err != nil {
		return "", err
	}
	next := 1
	for _, record := range records {
		if len(record.File) >= 4 {
			if n, err := strconv.Atoi(record.File[:4]); err == nil && n >= next {
				next = n + 1
			}
		}
	}
	return fmt.Sprintf("%04d-%s.md", next, slug(title, strings.TrimSuffix(kind, "s"))), nil
}

func NewRecord(root, kind, title, status string, affects []string) (Record, error) {
	return NewRecordBody(root, kind, title, status, affects, "")
}

// NewRecordBody creates and confirms a feature or guide. A feature SPEC
// accepts free Markdown.
func NewRecordBody(root, kind, title, status string, affects []string, text string) (Record, error) {
	if !registryKinds[kind] {
		return Record{}, fmt.Errorf("unknown registry kind: %s", kind)
	}
	if strings.TrimSpace(title) == "" {
		return Record{}, fmt.Errorf("title must not be empty")
	}
	if kind == "guides" && len(affects) == 0 {
		return Record{}, fmt.Errorf("%s --affects must not be empty", strings.TrimSuffix(kind, "s"))
	}
	if status == "" {
		status = defaultStatus(kind)
	}
	if status != "" && !validStatus(kind, status) {
		return Record{}, fmt.Errorf("unknown status %q for %s", status, kind)
	}
	for _, path := range affects {
		if err := validateAffect(root, kind, path); err != nil {
			return Record{}, err
		}
	}
	release, err := lockRegistry(root)
	if err != nil {
		return Record{}, err
	}
	defer release()
	file, err := nextRecordFile(root, kind, title)
	if err != nil {
		return Record{}, err
	}
	yaml := "title: " + quote(title) + "\nlifecycle: active\ncreated: " + quote(today())
	if status != "" {
		yaml += "\nstatus: " + quote(status)
	}
	yaml = updateList(yaml, "affects", uniqueSorted(affects))
	parent := filepath.Join(root, DotDir, kind)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return Record{}, err
	}
	path := DotDir + "/" + kind + "/" + file
	readme := ""
	var directory string
	if kind == "features" {
		directory = featureDirectory(root, file)
		if err := os.Mkdir(directory, 0o755); err != nil {
			if os.IsExist(err) {
				return Record{}, fmt.Errorf("feature destination exists: %s", DotDir+"/features/"+strings.TrimSuffix(file, ".md"))
			}
			return Record{}, err
		}
		path = featureRelative(file, "SPEC.md")
		readme = featureRelative(file, "README.md")
	}
	target := filepath.Join(root, filepath.FromSlash(path))
	rollback := func(cause error) error {
		if directory != "" {
			return errors.Join(cause, os.RemoveAll(directory))
		}
		return errors.Join(cause, os.Remove(target))
	}
	if err := writeAtomic(target, []byte(renderMarkdown(yaml, strings.TrimSpace(text)))); err != nil {
		if directory != "" {
			return Record{}, rollback(err)
		}
		return Record{}, err
	}
	paths := []string{path}
	if readme != "" {
		if err := writeAtomic(filepath.Join(root, filepath.FromSlash(readme)), nil); err != nil {
			return Record{}, rollback(err)
		}
		paths = append(paths, readme)
	}
	if _, err := Confirm(root, root, paths); err != nil {
		return Record{}, rollback(err)
	}
	record, err := loadRecord(root, kind, file)
	if err != nil {
		return Record{}, rollback(err)
	}
	return record, nil
}

func slug(title, fallback string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(title) {
		if r <= unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			b.WriteRune(r)
			dash = false
		} else if b.Len() > 0 && !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	value := strings.Trim(b.String(), "-")
	if value == "" {
		return fallback
	}
	return value
}

func ResolveRecord(root, ref string) (string, string, error) {
	ref = strings.TrimPrefix(ref, DotDir+"/")
	if kind, file, qualified := strings.Cut(ref, "/"); qualified && contains(entryKinds, kind) {
		records, err := Records(root, kind)
		if err != nil {
			return "", "", err
		}
		for _, record := range records {
			if record.File == file || kind == "features" && record.File == featureRef(file) {
				return kind, record.File, nil
			}
		}
		return "", "", fmt.Errorf("no %s entry matches %q", kind, file)
	}
	type hit struct{ kind, file string }
	var hits []hit
	for _, kind := range entryKinds {
		records, err := Records(root, kind)
		if err != nil {
			return "", "", err
		}
		for _, record := range records {
			exact := record.File == ref || kind == "features" && record.File == featureRef(ref) || (len(ref) == 4 && allDigits(ref) && strings.HasPrefix(record.File, ref+"-"))
			fuzzy := strings.Contains(strings.ToLower(record.Title), strings.ToLower(ref))
			if exact || fuzzy {
				hits = append(hits, hit{kind, record.File})
			}
		}
	}
	if len(hits) == 0 {
		return "", "", fmt.Errorf("no feature or guide matches %q", ref)
	}
	if len(hits) > 1 {
		var candidates []string
		for _, hit := range hits {
			candidates = append(candidates, hit.kind+"/"+hit.file)
		}
		return "", "", fmt.Errorf("target %q is ambiguous: %s", ref, strings.Join(candidates, ", "))
	}
	return hits[0].kind, hits[0].file, nil
}

func loadRecord(root, kind, file string) (Record, error) {
	if kind == "features" {
		return loadFeature(root, file)
	}
	markdown, err := ReadMarkdown(filepath.Join(root, DotDir, kind, filepath.FromSlash(file)))
	if err != nil {
		return Record{}, err
	}
	return recordFromMarkdown(kind, file, markdown), nil
}

type Edit struct {
	Title     *string
	Lifecycle string
	Status    string
	Link      []string
	Unlink    []string
	Target    *string
}

func EditTarget(root, target string, edit Edit) (any, error) {
	if edit.Title != nil && strings.TrimSpace(*edit.Title) == "" {
		return nil, fmt.Errorf("title must not be empty")
	}
	if source, ok := docSourceTarget(target); ok {
		target = source
	}
	if err := ValidateSourcePath(root, target); err == nil {
		return editDocTarget(root, target, edit)
	}
	result, err := editTarget(root, target, edit)
	if err != nil || !retired(edit.Lifecycle) && edit.Status != "done" {
		return result, err
	}
	// The result is read before the edited record leaves the repository.
	if _, _, err := archiveRetired(root); err != nil {
		return nil, err
	}
	return result, nil
}

func editTarget(root, target string, edit Edit) (any, error) {
	if relative, child, ok := featureChild(root, target); ok {
		return editFeatureChild(root, target, relative, child, edit)
	}
	return editRecordTarget(root, target, edit)
}

func editDocTarget(root, target string, edit Edit) (any, error) {
	if edit.Title != nil || edit.Status != "" || len(edit.Link) > 0 || len(edit.Unlink) > 0 || edit.Target != nil || !retired(edit.Lifecycle) {
		return nil, fmt.Errorf("file docs only support --lifecycle superseded or archived; edit affects directly")
	}
	release, err := lockConfirmed(root)
	if err != nil {
		return nil, err
	}
	defer release()
	records, err := readConfirmations(root)
	if err != nil {
		return nil, err
	}
	path := DocPath(root, target)
	markdown, err := ReadMarkdown(path)
	if err != nil {
		return nil, err
	}
	// The archive retains the retirement reason. The live document has no lifecycle field.
	contents := renderMarkdown(updateScalar(markdown.YAML, "lifecycle", edit.Lifecycle), markdown.Body)
	dir, err := archiveDir(root, true)
	if err != nil {
		return nil, err
	}
	archived := filepath.Join(dir, "docs", filepath.FromSlash(target)+".md")
	if err := archiveFile(path, archived, []byte(contents)); err != nil {
		return nil, err
	}
	delete(records, target)
	if err := records.save(root); err != nil {
		return nil, err
	}
	removeEmptyParents(filepath.Dir(path), filepath.Join(root, DotDir, "docs"))
	if _, err := stageChanged(root, []string{DocRel(target)}); err != nil {
		return nil, err
	}
	return map[string]any{"kind": "doc", "path": target, "title": InferredTitle(target), "lifecycle": edit.Lifecycle}, nil
}

func editFeatureChild(root, target, relative, child string, edit Edit) (any, error) {
	if child == "README.md" || edit.Title != nil || edit.Status != "" || len(edit.Link) > 0 || len(edit.Unlink) > 0 || edit.Target != nil {
		return nil, fmt.Errorf("handoff editing only supports --lifecycle; edit child text directly")
	}
	if !lifecycles[edit.Lifecycle] {
		return nil, fmt.Errorf("invalid handoff lifecycle")
	}
	path := filepath.Join(root, filepath.FromSlash(relative))
	markdown, err := ReadMarkdown(path)
	if err != nil {
		return nil, err
	}
	if edit.Lifecycle == "active" {
		if err := ensureNoOtherActiveHandoff(root, relative); err != nil {
			return nil, err
		}
	}
	if err := writeAtomic(path, []byte(renderMarkdown(updateScalar(markdown.YAML, "lifecycle", edit.Lifecycle), markdown.Body))); err != nil {
		return nil, err
	}
	record, _, err := QueryFeatureChild(root, target)
	return record, err
}

func ensureNoOtherActiveHandoff(root, relative string) error {
	dir := strings.Split(strings.TrimPrefix(relative, DotDir+"/features/"), "/")[0]
	record, err := loadFeature(root, dir+".md")
	if err != nil {
		return err
	}
	for _, snapshot := range record.Feature.Handoffs {
		if snapshot.Lifecycle == "active" && snapshot.Path != relative {
			return fmt.Errorf("another handoff is active; supersede it first")
		}
	}
	return nil
}

func editRecordTarget(root, target string, edit Edit) (any, error) {
	kind, file, err := ResolveRecord(root, target)
	if err != nil {
		return nil, err
	}
	if err := validateRecordEdit(root, kind, edit); err != nil {
		return nil, err
	}
	path := recordPath(root, kind, file)
	markdown, err := ReadMarkdown(path)
	if err != nil {
		return nil, err
	}
	if edit.Title != nil {
		markdown.YAML = updateScalar(markdown.YAML, "title", *edit.Title)
	}
	if edit.Lifecycle != "" {
		markdown.YAML = updateScalar(markdown.YAML, "lifecycle", edit.Lifecycle)
	}
	if edit.Status != "" {
		markdown.YAML = updateScalar(markdown.YAML, "status", edit.Status)
	}
	if len(edit.Link) > 0 || len(edit.Unlink) > 0 {
		affects := mergeRecordAffects(markdown.Meta.Affects, edit.Link, edit.Unlink)
		markdown.YAML = updateList(markdown.YAML, "affects", uniqueSorted(affects))
	}
	if err := writeAtomic(path, []byte(renderMarkdown(markdown.YAML, markdown.Body))); err != nil {
		return nil, err
	}
	return loadRecord(root, kind, file)
}

func validateRecordEdit(root, kind string, edit Edit) error {
	if kind != "features" && edit.Status != "" {
		return fmt.Errorf("--status is only valid for features")
	}
	if edit.Lifecycle != "" && !lifecycles[edit.Lifecycle] {
		return fmt.Errorf("unknown lifecycle %q", edit.Lifecycle)
	}
	if edit.Status != "" && !validStatus(kind, edit.Status) {
		return fmt.Errorf("unknown status %q for %s", edit.Status, kind)
	}
	for _, path := range append(append([]string{}, edit.Link...), edit.Unlink...) {
		if err := validateAffect(root, kind, path); err != nil {
			return err
		}
	}
	return nil
}

func mergeRecordAffects(existing, link, unlink []string) []string {
	affects := append([]string{}, existing...)
	for _, linked := range link {
		if !contains(affects, linked) {
			affects = append(affects, linked)
		}
	}
	for _, unlinked := range unlink {
		affects = remove(affects, unlinked)
	}
	return affects
}

func rewriteRecordAffects(root string, targets map[string]string) error {
	for _, kind := range entryKinds {
		records, err := Records(root, kind)
		if err != nil {
			return err
		}
		for _, record := range records {
			values := record.Affects
			changed := false
			for i, path := range values {
				if to, ok := targets[path]; ok && path != to {
					values[i] = to
					changed = true
				}
			}
			if !changed {
				continue
			}
			path := recordPath(root, kind, record.File)
			markdown, err := ReadMarkdown(path)
			if err != nil {
				return err
			}
			markdown.YAML = updateList(markdown.YAML, "affects", uniqueSorted(values))
			if err := writeAtomic(path, []byte(renderMarkdown(markdown.YAML, markdown.Body))); err != nil {
				return err
			}
		}
	}
	return nil
}

func allDigits(value string) bool {
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func contains(values []string, value string) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}

func remove(values []string, value string) []string {
	result := values[:0]
	for _, item := range values {
		if item != value {
			result = append(result, item)
		}
	}
	return result
}

func uniqueSorted(values []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" && !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	sort.Strings(result)
	return result
}
