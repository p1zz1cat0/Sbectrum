package core

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type FileItem struct {
	Path      string  `json:"path"`
	Lifecycle *string `json:"lifecycle"`
	Stale     bool    `json:"stale"`
}

// FileFilter selects stale active documents.
type FileFilter struct{ StaleOnly bool }

type RegistryItem struct {
	File      string   `json:"file"`
	Title     string   `json:"title"`
	Lifecycle string   `json:"lifecycle"`
	Status    string   `json:"status,omitempty"`
	Created   string   `json:"created,omitempty"`
	Updated   string   `json:"updated,omitempty"`
	Affects   []string `json:"affects"`
	Done      *int     `json:"done,omitempty"`
	Total     *int     `json:"total,omitempty"`
}

type OrphanItem struct {
	Path string `json:"path"`
}

// docIndex lists documented sources once. Callers test membership in the
// set; they do not stat a doc path for every undocumented source.
func docIndex(root string) (map[string]struct{}, error) {
	docs, err := listMarkdown(root, "docs")
	if err != nil {
		return nil, err
	}
	index := make(map[string]struct{}, len(docs))
	for _, doc := range docs {
		index[strings.TrimSuffix(doc, ".md")] = struct{}{}
	}
	return index, nil
}

func ListFiles(root string, filter FileFilter) ([]FileItem, error) {
	config, err := LoadConfig(root)
	if err != nil {
		return nil, err
	}
	files, err := Scan(root, config)
	if err != nil {
		return nil, err
	}
	docSet, err := docIndex(root)
	if err != nil {
		return nil, err
	}
	type activeDoc struct {
		index      int
		path       string
		sourceHash string
	}
	items := make([]FileItem, 0, len(files))
	var active []activeDoc
	var activePaths []string
	for _, file := range files {
		item := FileItem{Path: file.Path}
		if _, ok := docSet[file.Path]; ok {
			markdown, err := ReadMarkdown(DocPath(root, file.Path))
			if err != nil {
				return nil, err
			}
			lifecycle := markdown.Meta.Lifecycle
			item.Lifecycle = &lifecycle
			if lifecycle == "active" {
				active = append(active, activeDoc{
					index:      len(items),
					path:       file.Path,
					sourceHash: markdown.Meta.SourceHash,
				})
				activePaths = append(activePaths, file.Path)
			}
		}
		items = append(items, item)
	}
	if len(active) > 0 {
		hashes := NewSourceHashes(root)
		// Warm reads active hashes in one batch, not one by one.
		hashes.Warm(activePaths)
		for _, entry := range active {
			hash, err := hashes.Hash(entry.path)
			if err != nil {
				return nil, err
			}
			items[entry.index].Stale = entry.sourceHash == "" || entry.sourceHash != hash
		}
	}
	if !filter.StaleOnly {
		return items, nil
	}
	result := make([]FileItem, 0)
	for _, item := range items {
		if item.Lifecycle != nil && *item.Lifecycle == "active" && item.Stale {
			result = append(result, item)
		}
	}
	return result, nil
}

func ListRegistry(root, kind string, all bool) ([]RegistryItem, error) {
	records, err := Records(root, kind)
	if err != nil {
		return nil, err
	}
	result := make([]RegistryItem, 0, len(records))
	for _, record := range records {
		if !all && record.Lifecycle != "active" {
			continue
		}
		item := registryItem(record)
		result = append(result, item)
	}
	return result, nil
}

// ListOrphans returns the docs whose source is not in the scan. Sync removes
// them when git can restore them.
func ListOrphans(root string) ([]OrphanItem, error) {
	config, err := LoadConfig(root)
	if err != nil {
		return nil, err
	}
	files, err := Scan(root, config)
	if err != nil {
		return nil, err
	}
	current := make(map[string]bool, len(files))
	for _, file := range files {
		current[file.Path] = true
	}
	return orphanDocs(root, current)
}

func orphanDocs(root string, current map[string]bool) ([]OrphanItem, error) {
	docs, err := listMarkdown(root, "docs")
	if err != nil {
		return nil, err
	}
	result := []OrphanItem{}
	for _, doc := range docs {
		if source := strings.TrimSuffix(doc, ".md"); !current[source] {
			result = append(result, OrphanItem{Path: source})
		}
	}
	return result, nil
}

type DocQuery struct {
	Title           string       `json:"title"`
	Lifecycle       string       `json:"lifecycle"`
	Created         string       `json:"created,omitempty"`
	OverviewUpdated string       `json:"overviewUpdated,omitempty"`
	Stale           bool         `json:"stale"`
	Overview        string       `json:"overview"`
	Attachments     []Attachment `json:"attachments"`
}

// Related lists the entries that cover a file, by title. The reader queries
// an entry for its body.
type Related struct {
	Features []RegistryItem `json:"features"`
	Guides   []RegistryItem `json:"guides"`
}

type FileQuery struct {
	References      []Reference `json:"references,omitempty"`
	Kind            string      `json:"kind"`
	Target          string      `json:"target"`
	Hash            string      `json:"hash"`
	Doc             *DocQuery   `json:"doc"`
	Sections        []Section   `json:"sections,omitempty"`
	SectionWarnings []string    `json:"sectionWarnings,omitempty"`
	Related         Related     `json:"related"`
	// Affects are the files that this file's doc says it affects, then the
	// files whose docs say they affect this file.
	Affects []FileAffect `json:"affects"`
	Hint    string       `json:"hint,omitempty"`
}

func docSourceTarget(target string) (string, bool) {
	rest, ok := strings.CutPrefix(target, DotDir+"/docs/")
	if !ok || !strings.HasSuffix(rest, ".md") {
		return "", false
	}
	source := strings.TrimSuffix(rest, ".md")
	if source == "" {
		return "", false
	}
	return source, true
}

func Query(root, target string, all bool) (any, error) {
	return query(root, target, all, nil)
}

// QueryBatch reuses reverse affects across queries in one read-only CLI run.
type QueryBatch struct {
	root  string
	cache incomingCache
}

// NewQueryBatch creates a query batch for one read-only CLI run.
func NewQueryBatch(root string) *QueryBatch {
	return &QueryBatch{root: root}
}

// Query reads one target and reuses the shared reverse affects cache.
func (b *QueryBatch) Query(target string, all bool) (any, error) {
	return query(b.root, target, all, &b.cache)
}

func query(root, target string, all bool, cache *incomingCache) (any, error) {
	if source, ok := docSourceTarget(target); ok {
		target = source
	}
	if err := ValidateSourcePath(root, target); err == nil {
		result := FileQuery{Kind: "file", Target: target, Related: Related{Features: []RegistryItem{}, Guides: []RegistryItem{}}, Affects: []FileAffect{}}
		hash, err := SourceHash(root, target)
		if err != nil {
			return nil, err
		}
		result.Hash = hash
		if result.Sections, result.SectionWarnings, err = SourceSections(root, target); err != nil {
			return nil, err
		}
		var targetDoc *Markdown
		if markdown, err := ReadMarkdown(DocPath(root, target)); err == nil {
			targetDoc = &markdown
			result.Doc = &DocQuery{Title: markdown.Meta.Title, Lifecycle: markdown.Meta.Lifecycle, Created: markdown.Meta.Created, OverviewUpdated: markdown.Meta.OverviewUpdated, Stale: markdown.Meta.Lifecycle == "active" && markdown.Meta.SourceHash != hash, Overview: docText(markdown.Body), Attachments: markdown.Meta.Attachments}
		} else if errors.Is(err, os.ErrNotExist) {
			result.Hint = "write " + DocRel(target) + ", then run `sbec confirm " + target + "` to create its document"
		} else {
			return nil, err
		}
		if result.Affects, err = fileAffectsFor(root, target, targetDoc, cache); err != nil {
			return nil, err
		}
		for _, kind := range entryKinds {
			records, err := Records(root, kind)
			if err != nil {
				return nil, err
			}
			for _, record := range records {
				if !all && record.Lifecycle != "active" || !coversAny(record.Affects, target) {
					continue
				}
				// A file query gives only the title of a related entry. The
				// reader queries the entry when it needs the body.
				item := registryItem(record)
				switch kind {
				case "guides":
					result.Related.Guides = append(result.Related.Guides, item)
				default:
					result.Related.Features = append(result.Related.Features, item)
				}
			}
		}
		var bodies []string
		if result.Doc != nil {
			bodies = append(bodies, result.Doc.Overview)
		}
		result.References = queryReferences(root, bodies...)
		return result, nil
	}
	if record, ok, err := QueryFeatureChild(root, target); ok {
		return withReferences(root, record, err)
	}
	kind, file, err := ResolveRecord(root, target)
	if err != nil {
		return nil, err
	}
	if kind == "features" {
		record, err := loadFeature(root, file, all)
		return withReferences(root, record, err)
	}
	record, err := loadRecord(root, kind, file)
	return withReferences(root, record, err)
}

func coversAny(affects []string, path string) bool {
	for _, affect := range affects {
		if Covers(affect, path) {
			return true
		}
	}
	return false
}

func registryItem(record Record) RegistryItem {
	affects := record.Affects
	if affects == nil {
		affects = []string{}
	}
	item := RegistryItem{File: record.File, Title: record.Title, Lifecycle: record.Lifecycle, Status: record.Status, Created: record.Created, Updated: record.Updated, Affects: affects}
	if record.Kind == "feature" {
		item.Done, item.Total = record.Done, record.Total
	}
	return item
}

type FindHit struct {
	Kind      string  `json:"kind"`
	Target    string  `json:"target"`
	Title     string  `json:"title"`
	Lifecycle *string `json:"lifecycle"`
}

func Find(root, term string, all bool) ([]FindHit, error) {
	term = strings.ToLower(term)
	config, err := LoadConfig(root)
	if err != nil {
		return nil, err
	}
	files, err := Scan(root, config)
	if err != nil {
		return nil, err
	}
	docSet, err := docIndex(root)
	if err != nil {
		return nil, err
	}
	hits := make([]FindHit, 0)
	for _, file := range files {
		title := InferredTitle(file.Path)
		var lifecycle *string
		if _, ok := docSet[file.Path]; ok {
			markdown, err := ReadMarkdown(DocPath(root, file.Path))
			if err != nil {
				return nil, err
			}
			title = markdown.Meta.Title
			value := markdown.Meta.Lifecycle
			lifecycle = &value
		}
		if strings.Contains(strings.ToLower(filepath.Base(file.Path)), term) || strings.Contains(strings.ToLower(title), term) {
			hits = append(hits, FindHit{Kind: "file", Target: file.Path, Title: title, Lifecycle: lifecycle})
		}
	}
	for _, kind := range entryKinds {
		records, err := Records(root, kind)
		if err != nil {
			return nil, err
		}
		for _, record := range records {
			if !all && record.Lifecycle != "active" {
				continue
			}
			if strings.Contains(strings.ToLower(record.File), term) || strings.Contains(strings.ToLower(record.Title), term) {
				value := record.Lifecycle
				hits = append(hits, FindHit{Kind: strings.TrimSuffix(kind, "s"), Target: record.File, Title: record.Title, Lifecycle: &value})
			}
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		return hits[i].Kind < hits[j].Kind || hits[i].Kind == hits[j].Kind && hits[i].Target < hits[j].Target
	})
	return hits, nil
}
