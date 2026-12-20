package core

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Retired records live outside the repository. A text search of the
// repository shows single lines without frontmatter, so a reader cannot see
// that a matched line is out of date.

var repoIDPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

func retired(lifecycle string) bool {
	return lifecycle == "superseded" || lifecycle == "archived"
}

func newRepoID() string {
	var bytes [8]byte
	rand.Read(bytes[:])
	return hex.EncodeToString(bytes[:])
}

// archiveDir returns ~/.sbectrum/archive/<id> for the repository at root. The
// id comes from config.toml, so clones and moved checkouts share one archive.
// When create is true and config.toml has no id, archiveDir writes a new id.
// When create is false and there is no id, it returns "".
func archiveDir(root string, create bool) (string, error) {
	raw, err := readConfigMap(root)
	if err != nil {
		return "", err
	}
	id, _ := raw["id"].(string)
	if id == "" {
		if !create {
			return "", nil
		}
		id = newRepoID()
		raw["id"] = id
		if err := writeConfigMap(root, raw); err != nil {
			return "", err
		}
	}
	if !repoIDPattern.MatchString(id) {
		return "", fmt.Errorf("invalid config.toml: id must be 16 lower-case hex digits")
	}
	home, err := globalConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "archive", id), nil
}

// archiveRetired moves each retired unit to the archive and stages its removal.
// A unit is a feature directory, a handoff, or a guide. A handoff of a
// done feature is retired too. Paths in the archive are relative to .sbectrum/.
// A unit whose archive path holds different content stays in the repository,
// and archiveRetired returns a warning for it.
func archiveRetired(root string) ([]string, []string, error) {
	units, err := retiredUnits(root)
	if err != nil || len(units) == 0 {
		return nil, nil, err
	}
	dir, err := archiveDir(root, true)
	if err != nil {
		return nil, nil, err
	}
	var moved, warnings []string
	for _, unit := range units {
		conflict, err := archiveUnit(root, dir, unit)
		if err != nil {
			return moved, warnings, err
		}
		if conflict != "" {
			warnings = append(warnings, "retired record kept, the archive has a different "+conflict)
			continue
		}
		moved = append(moved, DotDir+"/"+unit)
	}
	if _, err := stageChanged(root, moved); err != nil {
		warnings = append(warnings, "git add: "+err.Error())
	}
	return moved, warnings, nil
}

func retiredUnits(root string) ([]string, error) {
	var units []string
	guides, err := listMarkdown(root, "guides")
	if err != nil {
		return nil, err
	}
	for _, file := range guides {
		markdown, err := ReadMarkdown(filepath.Join(root, DotDir, "guides", filepath.FromSlash(file)))
		if err != nil {
			return nil, err
		}
		if retired(markdown.Meta.Lifecycle) {
			units = append(units, "guides/"+file)
		}
	}
	features, err := featureFiles(root)
	if err != nil {
		return nil, err
	}
	for _, file := range features {
		record, err := loadFeature(root, file)
		if err != nil {
			return nil, err
		}
		if record.Feature == nil {
			if retired(record.Lifecycle) {
				units = append(units, "features/"+file)
			}
			continue
		}
		if retired(record.Lifecycle) {
			units = append(units, "features/"+strings.TrimSuffix(file, ".md"))
			continue
		}
		for _, handoff := range record.Feature.Handoffs {
			if retired(handoff.Lifecycle) || record.Status == "done" {
				units = append(units, strings.TrimPrefix(handoff.Path, DotDir+"/"))
			}
		}
	}
	return units, nil
}

// archiveUnit copies every file of unit into dir, then removes unit from the
// repository. If an archive file exists with different content, archiveUnit
// changes nothing and returns the conflicting path.
func archiveUnit(root, dir, unit string) (string, error) {
	from := filepath.Join(root, DotDir, filepath.FromSlash(unit))
	to := filepath.Join(dir, filepath.FromSlash(unit))
	copies := map[string][]byte{}
	err := filepath.WalkDir(from, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		copies[filepath.Join(to, rel)] = data
		return nil
	})
	if err != nil {
		return "", err
	}
	for target, data := range copies {
		if existing, err := os.ReadFile(target); err == nil && !bytes.Equal(existing, data) {
			rel, _ := filepath.Rel(dir, target)
			return filepath.ToSlash(rel), nil
		}
	}
	for target, data := range copies {
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return "", err
		}
		if err := writeAtomic(target, data); err != nil {
			return "", err
		}
	}
	if err := os.RemoveAll(from); err != nil {
		return "", err
	}
	removeEmptyParents(filepath.Dir(from), filepath.Join(root, DotDir))
	return "", nil
}

// archiveFile copies a live file into the archive with its final metadata.
// A conflicting archive leaves the live file unchanged.
func archiveFile(from, to string, data []byte) error {
	existing, err := os.ReadFile(to)
	if err == nil && !bytes.Equal(existing, data) {
		return fmt.Errorf("the archive has a different %s", filepath.Base(to))
	}
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0700); err != nil {
		return err
	}
	if err := writeAtomic(to, data); err != nil {
		return err
	}
	return os.Remove(from)
}

// ArchiveHit is one archived Markdown file whose name or title matches.
type ArchiveHit struct {
	Path  string `json:"path"`
	Title string `json:"title"`
}

// FindArchived searches the names and titles of archived records. Path is
// absolute.
func FindArchived(root, term string) ([]ArchiveHit, error) {
	dir, err := archiveDir(root, false)
	if err != nil || dir == "" {
		return nil, err
	}
	term = strings.ToLower(term)
	var hits []ArchiveHit
	err = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".md") {
			return err
		}
		// An archived file with bad frontmatter still matches by name.
		markdown, _ := ReadMarkdown(path)
		title := markdown.Meta.Title
		if title == "" {
			if source, err := filepath.Rel(filepath.Join(dir, "docs"), path); err == nil && !strings.HasPrefix(filepath.ToSlash(source), "../") {
				title = InferredTitle(strings.TrimSuffix(source, ".md"))
			}
		}
		if strings.Contains(strings.ToLower(filepath.Base(path)), term) || strings.Contains(strings.ToLower(title), term) {
			hits = append(hits, ArchiveHit{Path: path, Title: title})
		}
		return nil
	})
	if os.IsNotExist(err) {
		return nil, nil
	}
	return hits, err
}
