package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

type FeatureDocument struct {
	Path string `json:"path"`
	Text string `json:"text"`
}
type FeatureHandoff struct {
	FeatureDocument
	Title     string `json:"title"`
	Lifecycle string `json:"lifecycle"`
	Created   string `json:"created,omitempty"`
}
type FeatureContent struct {
	Spec     FeatureDocument  `json:"spec"`
	Readme   FeatureDocument  `json:"readme"`
	Handoffs []FeatureHandoff `json:"handoffs"`
}

// featureDirectory keeps the original file reference as the feature identity.
func featureDirectory(root, file string) string {
	return filepath.Join(root, DotDir, "features", strings.TrimSuffix(file, ".md"))
}
func recordPath(root, kind, file string) string {
	flat := filepath.Join(root, DotDir, kind, filepath.FromSlash(file))
	if kind == "features" {
		if info, err := os.Stat(flat); err == nil && !info.IsDir() {
			return flat
		}
		return filepath.Join(featureDirectory(root, file), "SPEC.md")
	}
	return flat
}

func recordRelPath(root, kind, file string) string {
	path := recordPath(root, kind, file)
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return filepath.ToSlash(filepath.Join(DotDir, kind, file))
	}
	return filepath.ToSlash(rel)
}
func featureFiles(root string) ([]string, error) {
	files, err := listMarkdown(root, "features")
	if err != nil {
		return nil, err
	}
	result := []string{}
	seen := map[string]bool{}
	for _, file := range files {
		ref := ""
		if !strings.Contains(file, "/") {
			ref = file
		} else if strings.Count(file, "/") == 1 && strings.HasSuffix(file, "/SPEC.md") {
			ref = strings.TrimSuffix(file, "/SPEC.md") + ".md"
		}
		if ref == "" {
			continue
		}
		if seen[ref] {
			return nil, fmt.Errorf("feature has both legacy and directory layouts: %s", ref)
		}
		seen[ref] = true
		result = append(result, ref)
	}
	sort.Strings(result)
	return result, nil
}
func featureRef(ref string) string {
	ref = strings.TrimSuffix(ref, "/SPEC.md")
	if !strings.HasSuffix(ref, ".md") && strings.Contains(ref, "-") {
		ref += ".md"
	}
	return ref
}
func featureRelative(file, name string) string {
	return DotDir + "/features/" + strings.TrimSuffix(file, ".md") + "/" + name
}

func loadFeature(root, file string) (Record, error) {
	path := recordPath(root, "features", file)
	markdown, err := ReadMarkdown(path)
	if err != nil {
		return Record{}, err
	}
	record := recordFromMarkdown("features", file, markdown)
	if filepath.Base(path) != "SPEC.md" {
		return record, nil
	}
	readmePath := featureRelative(file, "README.md")
	readme, err := ReadMarkdown(filepath.Join(root, filepath.FromSlash(readmePath)))
	if err != nil {
		return record, err
	}
	content := FeatureContent{Spec: FeatureDocument{Path: featureRelative(file, "SPEC.md"), Text: strings.TrimSpace(markdown.Body)}, Readme: FeatureDocument{Path: readmePath, Text: strings.TrimSpace(readme.Body)}, Handoffs: []FeatureHandoff{}}
	files, err := listMarkdown(root, "features/"+strings.TrimSuffix(file, ".md")+"/handoffs")
	if err != nil {
		return record, err
	}
	active := 0
	for _, snapshot := range files {
		if strings.Contains(snapshot, "/") {
			return record, fmt.Errorf("handoff must be a direct Markdown child: %s", snapshot)
		}
		relative := featureRelative(file, "handoffs/"+snapshot)
		handoff, err := ReadMarkdown(filepath.Join(root, filepath.FromSlash(relative)))
		if err != nil {
			return record, err
		}
		if !lifecycles[handoff.Meta.Lifecycle] {
			return record, fmt.Errorf("invalid handoff lifecycle: %s", relative)
		}
		if handoff.Meta.Lifecycle == "active" {
			active++
		}
		content.Handoffs = append(content.Handoffs, FeatureHandoff{FeatureDocument: FeatureDocument{Path: relative, Text: strings.TrimSpace(handoff.Body)}, Title: handoff.Meta.Title, Lifecycle: handoff.Meta.Lifecycle, Created: handoff.Meta.Created})
	}
	if active > 1 {
		return record, fmt.Errorf("feature %s has multiple active handoffs; supersede older snapshots", file)
	}
	record.Feature = &content
	// Keep the existing body and parts fields for older JSON readers.
	progress := content.Readme.Text
	for _, handoff := range content.Handoffs {
		if handoff.Text != "" {
			progress += "\n\n" + handoff.Text
		}
	}
	record.Body = JoinParts(entryParts["features"], []string{content.Spec.Text, strings.TrimSpace(progress)})
	record.Parts = namedParts("features", record.Body)
	// Progress comes from the plan in SPEC only. README holds knowledge and
	// handoffs hold snapshots; their checkboxes are not plan steps.
	done, total := CheckboxProgress(content.Spec.Text)
	record.Done, record.Total = &done, &total
	return record, nil
}

// lockRegistry serializes record creation and snapshot rotation.
func lockRegistry(root string) (func(), error) {
	dir := filepath.Join(root, DotDir, "feature-state")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
		file.Close()
		return nil, err
	}
	if _, err := appendGitignore(root, []string{DotDir + "/feature-state/"}); err != nil {
		file.Close()
		return nil, err
	}
	return func() { syscall.Flock(int(file.Fd()), syscall.LOCK_UN); file.Close() }, nil
}

// NewHandoff creates a snapshot and retires the previous active snapshot.
func NewHandoff(root, ref, title string) (FeatureHandoff, error) {
	return NewHandoffBody(root, ref, title, "")
}

// NewHandoffBody creates and confirms a snapshot with a free Markdown body.
func NewHandoffBody(root, ref, title, text string) (FeatureHandoff, error) {
	release, err := lockRegistry(root)
	if err != nil {
		return FeatureHandoff{}, err
	}
	defer release()
	kind, file, err := ResolveRecord(root, ref)
	if err != nil {
		return FeatureHandoff{}, err
	}
	if kind != "features" || strings.TrimSpace(title) == "" {
		return FeatureHandoff{}, fmt.Errorf("handoff needs a feature and a nonempty title")
	}
	record, err := loadFeature(root, file)
	if err != nil {
		return FeatureHandoff{}, err
	}
	if record.Feature == nil {
		return FeatureHandoff{}, fmt.Errorf("migrate legacy feature %s first", file)
	}
	if record.Status == "done" {
		return FeatureHandoff{}, fmt.Errorf("feature %s is done; its handoffs go to the archive", file)
	}
	next := 1
	for _, handoff := range record.Feature.Handoffs {
		var number int
		if _, err := fmt.Sscanf(filepath.Base(handoff.Path), "%d-", &number); err == nil && number >= next {
			next = number + 1
		}
	}
	name := fmt.Sprintf("%04d-%s.md", next, slug(title, "handoff"))
	relative := featureRelative(file, "handoffs/"+name)
	path := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return FeatureHandoff{}, err
	}
	created := today()
	yaml := "title: " + quote(title) + "\nlifecycle: active\ncreated: " + quote(created)
	staged, err := os.CreateTemp(filepath.Dir(path), ".handoff-")
	if err != nil {
		return FeatureHandoff{}, err
	}
	staged.Close()
	defer os.Remove(staged.Name())
	if err := writeAtomic(staged.Name(), []byte(renderMarkdown(yaml, strings.TrimSpace(text)))); err != nil {
		return FeatureHandoff{}, err
	}
	originals := map[string][]byte{}
	restore := func(cause error) error {
		for old, data := range originals {
			if err := writeAtomic(old, data); err != nil {
				cause = errors.Join(cause, err)
			}
		}
		return cause
	}
	for _, handoff := range record.Feature.Handoffs {
		if handoff.Lifecycle != "active" {
			continue
		}
		previous, err := ReadMarkdown(filepath.Join(root, filepath.FromSlash(handoff.Path)))
		if err != nil {
			return FeatureHandoff{}, restore(err)
		}
		oldPath := filepath.Join(root, filepath.FromSlash(handoff.Path))
		data, err := os.ReadFile(oldPath)
		if err != nil {
			return FeatureHandoff{}, restore(err)
		}
		originals[oldPath] = data
		if err := writeAtomic(oldPath, []byte(renderMarkdown(updateScalar(previous.YAML, "lifecycle", "superseded"), previous.Body))); err != nil {
			return FeatureHandoff{}, restore(err)
		}
	}
	if err := os.Rename(staged.Name(), path); err != nil {
		return FeatureHandoff{}, restore(err)
	}
	if _, err := Confirm(root, root, []string{relative}); err != nil {
		return FeatureHandoff{}, restore(errors.Join(err, os.Remove(path)))
	}
	if _, _, err := archiveRetired(root); err != nil {
		return FeatureHandoff{}, err
	}
	return FeatureHandoff{FeatureDocument: FeatureDocument{Path: relative}, Title: title, Lifecycle: "active", Created: created}, nil
}

// featureChild resolves a child path without changing the parent metadata.
func featureChild(root, target string) (string, string, bool) {
	target = strings.TrimPrefix(target, DotDir+"/")
	if !strings.HasPrefix(target, "features/") {
		return "", "", false
	}
	inner := strings.TrimPrefix(target, "features/")
	dir, child, ok := strings.Cut(inner, "/")
	if !ok || dir == "" || dir == ".." {
		return "", "", false
	}
	if child != "README.md" && !(strings.HasPrefix(child, "handoffs/") && strings.Count(child, "/") == 1 && strings.HasSuffix(child, ".md")) {
		return "", "", false
	}
	if _, err := os.Stat(filepath.Join(root, DotDir, "features", dir, "SPEC.md")); err != nil {
		return "", "", false
	}
	return DotDir + "/features/" + inner, child, true
}

func QueryFeatureChild(root, target string) (Record, bool, error) {
	relative, child, ok := featureChild(root, target)
	if !ok {
		return Record{}, false, nil
	}
	markdown, err := ReadMarkdown(filepath.Join(root, filepath.FromSlash(relative)))
	if err != nil {
		return Record{}, true, err
	}
	kind := "readme"
	if strings.HasPrefix(child, "handoffs/") {
		kind = "handoff"
	}
	return recordFromMarkdown(kind, strings.TrimPrefix(relative, DotDir+"/features/"), markdown), true, nil
}

// MigrateFeatures preserves legacy progress in the first handoff snapshot.
func MigrateFeatures(root string) ([]string, error) {
	release, err := lockRegistry(root)
	if err != nil {
		return nil, err
	}
	defer release()
	files, err := featureFiles(root)
	if err != nil {
		return nil, err
	}
	migrated := []string{}
	for _, file := range files {
		legacy := filepath.Join(root, DotDir, "features", file)
		data, err := os.ReadFile(legacy)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		markdown, err := ReadMarkdown(legacy)
		if err != nil {
			return nil, err
		}
		parts, err := SplitParts(markdown.Body, entryParts["features"])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		directory := featureDirectory(root, file)
		if _, err := os.Stat(directory); err == nil {
			return nil, fmt.Errorf("migration destination exists: %s", DotDir+"/features/"+strings.TrimSuffix(file, ".md"))
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		staging, err := os.MkdirTemp(filepath.Dir(directory), ".feature-migrate-")
		if err != nil {
			return nil, err
		}
		cleanup := func() { os.RemoveAll(staging) }
		if err := writeAtomic(filepath.Join(staging, "SPEC.md"), []byte(renderMarkdown(markdown.YAML, parts[0]))); err != nil {
			cleanup()
			return nil, err
		}
		if err := writeAtomic(filepath.Join(staging, "README.md"), []byte("")); err != nil {
			cleanup()
			return nil, err
		}
		if strings.TrimSpace(parts[1]) != "" {
			yaml := "title: " + quote("迁移前进展快照") + "\nlifecycle: active"
			if markdown.Meta.Created != "" {
				yaml += "\ncreated: " + quote(markdown.Meta.Created)
			}
			if err := os.MkdirAll(filepath.Join(staging, "handoffs"), 0755); err != nil {
				cleanup()
				return nil, err
			}
			if err := writeAtomic(filepath.Join(staging, "handoffs", "0001-migrated.md"), []byte(renderMarkdown(yaml, parts[1]))); err != nil {
				cleanup()
				return nil, err
			}
		}
		latest, err := os.ReadFile(legacy)
		if err != nil || string(latest) != string(data) {
			cleanup()
			return nil, fmt.Errorf("feature changed during migration: %s", file)
		}
		if err := os.Rename(staging, directory); err != nil {
			cleanup()
			return nil, err
		}
		if err := os.Remove(legacy); err != nil {
			os.RemoveAll(directory)
			return nil, err
		}
		migrated = append(migrated, file)
	}
	return migrated, nil
}
