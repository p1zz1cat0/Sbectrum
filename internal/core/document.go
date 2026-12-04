package core

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)

type Attachment struct {
	Path  string `json:"path,omitempty"`
	URL   string `json:"url,omitempty"`
	Title string `json:"title,omitempty"`
}

type Metadata struct {
	Title           string
	Lifecycle       string
	SourceHash      string
	Created         string
	Updated         string
	OverviewUpdated string
	Status          string
	Affects         []string
	Attachments     []Attachment
	// DocAffects is the affects list with the why of each item. Affects has
	// only the paths.
	DocAffects []Affect
}

type Markdown struct {
	YAML string
	Body string
	Meta Metadata
}

func ReadMarkdown(path string) (Markdown, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Markdown{}, err
	}
	yaml, body, ok := splitFrontmatter(string(data))
	if !ok {
		return Markdown{}, fmt.Errorf("cannot save %s: its YAML frontmatter is invalid", path)
	}
	if err := validateFrontmatter(yaml); err != nil {
		return Markdown{}, fmt.Errorf("cannot read %s: %w", path, err)
	}
	meta, err := parseMetadata(yaml)
	if err != nil {
		return Markdown{}, fmt.Errorf("cannot read %s: %w", path, err)
	}
	return Markdown{YAML: yaml, Body: body, Meta: meta}, nil
}

var ownedFrontmatterKeys = map[string]uint16{
	"title":            1 << 0,
	"lifecycle":        1 << 1,
	"source_hash":      1 << 2,
	"created":          1 << 3,
	"updated":          1 << 4,
	"overview_updated": 1 << 5,
	"status":           1 << 6,
	"affects":          1 << 8,
	"attachments":      1 << 9,
}

func validateFrontmatter(yaml string) error {
	var seen uint16
	for rest := yaml; ; {
		line, after, hasNewline := strings.Cut(rest, "\n")
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !indented(line) && !strings.HasPrefix(trimmed, "#") {
			key, _, ok := strings.Cut(line, ":")
			if !ok {
				return fmt.Errorf("invalid top-level frontmatter line %q", line)
			}
			key = strings.TrimSpace(key)
			if bit := ownedFrontmatterKeys[key]; bit != 0 {
				if seen&bit != 0 {
					return fmt.Errorf("duplicate frontmatter key %q", key)
				}
				seen |= bit
			}
		}
		if !hasNewline {
			break
		}
		rest = after
	}
	return nil
}

func splitFrontmatter(text string) (string, string, bool) {
	if strings.IndexByte(text, '\r') >= 0 {
		text = strings.ReplaceAll(text, "\r\n", "\n")
	}
	if !strings.HasPrefix(text, "---\n") {
		return "", text, true
	}
	rest := text[4:]
	pos := 0
	for {
		end := strings.IndexByte(rest[pos:], '\n')
		var line string
		var next int
		if end < 0 {
			line = rest[pos:]
			next = len(rest)
		} else {
			line = rest[pos : pos+end]
			next = pos + end + 1
		}
		if strings.TrimSpace(line) == "---" {
			yaml := ""
			if pos > 0 {
				yaml = rest[:pos-1]
			}
			body := ""
			if end >= 0 {
				body = strings.TrimPrefix(rest[next:], "\n")
			}
			return yaml, body, true
		}
		if end < 0 {
			break
		}
		pos = next
	}
	return "", text, false
}

func parseMetadata(yaml string) (Metadata, error) {
	meta := Metadata{Lifecycle: "active", Status: "planned", Affects: []string{}, Attachments: []Attachment{}}
	if yaml == "" {
		return meta, nil
	}
	lineIndex := 0
	for rest := yaml; ; lineIndex++ {
		line, after, hasNewline := strings.Cut(rest, "\n")
		if line != "" && line[0] != ' ' && line[0] != '\t' {
			if key, value, ok := strings.Cut(line, ":"); ok {
				key, value = strings.TrimSpace(key), strings.TrimSpace(value)
				switch key {
				case "affects", "attachments":
					return parseMetadataFromLines(meta, strings.Split(yaml, "\n"), lineIndex)
				default:
					applyScalarField(&meta, key, value)
				}
			}
		}
		if !hasNewline {
			break
		}
		rest = after
	}
	return meta, nil
}

func parseMetadataFromLines(meta Metadata, lines []string, start int) (Metadata, error) {
	for i := start; i < len(lines); i++ {
		line := lines[i]
		if line == "" || line[0] == ' ' || line[0] == '\t' {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch key {
		case "affects":
			meta.DocAffects, i = parseAffects(lines, i, value)
			meta.Affects = affectPaths(meta.DocAffects)
		case "attachments":
			meta.Attachments, i = parseAttachments(lines, i)
		default:
			applyScalarField(&meta, key, value)
		}
	}
	return meta, nil
}

func applyScalarField(meta *Metadata, key, value string) {
	switch key {
	case "title":
		meta.Title = scalar(value)
	case "lifecycle":
		if value != "" {
			meta.Lifecycle = scalar(value)
		}
	case "source_hash":
		meta.SourceHash = scalar(value)
	case "created":
		meta.Created = scalar(value)
	case "updated":
		meta.Updated = scalar(value)
	case "overview_updated":
		meta.OverviewUpdated = scalar(value)
	case "status":
		if value != "" {
			meta.Status = scalar(value)
		}
	}
}

func scalar(value string) string {
	value = strings.TrimSpace(value)
	if unquoted, err := strconv.Unquote(value); err == nil {
		return unquoted
	}
	return strings.Trim(value, "'\"")
}

func parseStringList(lines []string, start int, inline string) ([]string, int) {
	if strings.TrimSpace(inline) == "[]" {
		return []string{}, start
	}
	var values []string
	i := start + 1
	for ; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if lines[i] != "" && lines[i][0] != ' ' && lines[i][0] != '\t' {
			break
		}
		if strings.HasPrefix(trimmed, "- ") {
			values = append(values, scalar(strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))))
		}
	}
	return values, i - 1
}

func parseAttachments(lines []string, start int) ([]Attachment, int) {
	var result []Attachment
	i := start + 1
	for ; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if lines[i] != "" && lines[i][0] != ' ' && lines[i][0] != '\t' {
			break
		}
		if !strings.HasPrefix(trimmed, "- {") {
			continue
		}
		fields := strings.Split(strings.TrimSuffix(strings.TrimPrefix(trimmed, "- {"), "}"), ",")
		attachment := Attachment{}
		for _, field := range fields {
			key, value, ok := strings.Cut(field, ":")
			if !ok {
				continue
			}
			switch strings.TrimSpace(key) {
			case "path":
				attachment.Path = scalar(value)
			case "url":
				attachment.URL = scalar(value)
			case "title":
				attachment.Title = scalar(value)
			}
		}
		result = append(result, attachment)
	}
	return result, i - 1
}

func quote(value string) string {
	return strconv.Quote(strings.ReplaceAll(value, "\n", " "))
}

func updateScalar(yaml, key, value string) string {
	lines := yamlLines(yaml)
	prefix := key + ":"
	for i, line := range lines {
		if !indented(line) && strings.HasPrefix(line, prefix) {
			old := strings.TrimSpace(strings.TrimPrefix(line, prefix))
			if old == "|" || old == ">" || old == "|-" || old == ">-" {
				end := i + 1
				for end < len(lines) && (lines[end] == "" || indented(lines[end])) {
					end++
				}
				lines = append(lines[:i+1], lines[end:]...)
			}
			lines[i] = key + ": " + quote(value)
			return strings.Join(lines, "\n")
		}
	}
	insert := 0
	if key != "title" {
		for i, line := range lines {
			if !indented(line) && strings.HasPrefix(line, "title:") {
				insert = i + 1
				break
			}
		}
	}
	lines = append(lines, "")
	copy(lines[insert+1:], lines[insert:])
	lines[insert] = key + ": " + quote(value)
	return strings.Join(lines, "\n")
}

func updateList(yaml, key string, values []string) string {
	lines := yamlLines(yaml)
	prefix := key + ":"
	start, end := -1, -1
	for i, line := range lines {
		if !indented(line) && strings.HasPrefix(line, prefix) {
			start, end = i, i+1
			for end < len(lines) && (lines[end] == "" || indented(lines[end])) {
				end++
			}
			break
		}
	}
	replacement := []string{key + ": []"}
	if len(values) > 0 {
		replacement = []string{key + ":"}
		for _, value := range values {
			replacement = append(replacement, "  - "+quote(value))
		}
	}
	if start < 0 {
		return strings.TrimSuffix(yaml, "\n") + "\n" + strings.Join(replacement, "\n")
	}
	lines = append(lines[:start], append(replacement, lines[end:]...)...)
	return strings.Join(lines, "\n")
}

func yamlLines(yaml string) []string {
	if strings.TrimSpace(yaml) == "" {
		return []string{}
	}
	return strings.Split(strings.Trim(yaml, "\n"), "\n")
}

func indented(line string) bool {
	return strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
}

// renderMarkdown always ends the file with exactly one newline: generated docs
// are committed, and a missing trailing newline shows up in every git diff.
// An empty yaml writes no frontmatter block. Feature README files are free
// Markdown and carry no metadata.
func renderMarkdown(yaml, body string) string {
	frontmatter := ""
	if strings.TrimSpace(yaml) != "" {
		frontmatter = "---\n" + strings.Trim(yaml, "\n") + "\n---\n\n"
	}
	if strings.TrimSpace(body) == "" {
		return frontmatter
	}
	return frontmatter + strings.TrimRight(body, "\n") + "\n"
}

func InferredTitle(sourcePath string) string {
	name := filepath.Base(sourcePath)
	return strings.TrimSuffix(name, filepath.Ext(name))
}

// today dates created / updated fields. Only confirm and new call it; sync
// never writes a date, so sync stays idempotent. Tests replace it.
var today = func() string { return time.Now().Format("2006-01-02") }

// A body is split into fixed parts by sentinel comments. Sentinels instead of
// headings leave every Markdown heading free for the writer.
const (
	OverviewSentinel = "<!-- sbectrum:overview -->"
	NotesSentinel    = "<!-- sbectrum:notes -->"
)

// docParts are the parts of a file doc; entryParts the parts of each entry
// kind that has them. Guides keep a free body.
var (
	docParts   = []string{"overview", "notes"}
	entryParts = map[string][]string{
		"features": {"goal", "progress"},
	}
)

// Part is one named part of a body, as `query --json` reports it.
type Part struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

func Sentinel(name string) string { return "<!-- sbectrum:" + name + " -->" }

// SplitParts returns the raw text of each named part. Every sentinel appears
// once, in order, with only comments before the first. A body with no text
// (comments only) has empty parts.
func SplitParts(body string, names []string) ([]string, error) {
	if strings.IndexByte(body, '\r') >= 0 {
		body = strings.ReplaceAll(body, "\r\n", "\n")
	}
	parts := make([]string, len(names))
	if strings.TrimSpace(htmlComment.ReplaceAllString(body, "")) == "" {
		return parts, nil
	}
	layout := make([]string, len(names))
	for i, name := range names {
		layout[i] = Sentinel(name)
	}
	for _, sentinel := range layout {
		if strings.Count(body, sentinel) != 1 {
			return nil, fmt.Errorf("the body needs these lines, each once and in this order: %s", strings.Join(layout, ", "))
		}
	}
	before, rest, _ := strings.Cut(body, layout[0])
	if strings.TrimSpace(htmlComment.ReplaceAllString(before, "")) != "" {
		return nil, fmt.Errorf("text before %s belongs to no part; move it below that line", layout[0])
	}
	for i := 1; i < len(names); i++ {
		text, after, found := strings.Cut(rest, layout[i])
		if !found {
			return nil, fmt.Errorf("the body needs these lines in this order: %s", strings.Join(layout, ", "))
		}
		parts[i-1], rest = strings.TrimSpace(text), after
	}
	parts[len(names)-1] = strings.TrimSpace(rest)
	return parts, nil
}

// JoinParts renders parts in the sentinel layout; empty parts keep their line.
func JoinParts(names, parts []string) string {
	blocks := make([]string, len(names))
	for i, name := range names {
		blocks[i] = Sentinel(name) + "\n\n" + strings.TrimSpace(parts[i])
	}
	return strings.Join(blocks, "\n\n")
}

// DocParts returns the raw overview and notes of a file doc body.
func DocParts(body string) (overview, notes string, err error) {
	parts, err := SplitParts(body, docParts)
	if err != nil {
		return "", "", err
	}
	return parts[0], parts[1], nil
}

// DocBody renders a file doc body in the sentinel layout.
func DocBody(overview, notes string) string {
	return JoinParts(docParts, []string{overview, notes})
}

// EntryParts names the parts of an entry body; nil for a free body.
func EntryParts(kind string) []string { return entryParts[kind] }

// CompactBody is a body for reading in a terminal or inline context: only
// the parts with text, each under its sentinel line. A free body is trimmed.
func CompactBody(body string, parts []Part) string {
	if parts == nil {
		return strings.TrimSpace(body)
	}
	blocks := []string{}
	for _, part := range parts {
		if visibleText(part.Text) != "" {
			blocks = append(blocks, Sentinel(part.Name)+"\n\n"+part.Text)
		}
	}
	return strings.Join(blocks, "\n\n")
}

// namedParts reads a body as Parts for JSON; nil when the kind has no parts
// or the body is malformed (`confirm` reports that).
func namedParts(kind, body string) []Part {
	names := entryParts[kind]
	if names == nil {
		return nil
	}
	texts, err := SplitParts(body, names)
	if err != nil {
		return nil
	}
	parts := make([]Part, len(names))
	for i, name := range names {
		parts[i] = Part{Name: name, Text: texts[i]}
	}
	return parts
}

// docText returns the visible overview and notes; a malformed body reads as
// empty here and is reported by `confirm`.
func docText(body string) (string, string) {
	overview, notes, _ := DocParts(body)
	return visibleText(overview), visibleText(notes)
}

func visibleText(text string) string {
	return strings.TrimSpace(htmlComment.ReplaceAllString(text, ""))
}

func BodyEmpty(body string) bool {
	overview, notes := docText(body)
	return overview == "" && notes == ""
}

func CheckboxProgress(body string) (int, int) {
	done, total := 0, 0
	for _, line := range strings.Split(body, "\n") {
		item := strings.TrimLeft(line, " \t")
		if strings.HasPrefix(item, "- [x]") || strings.HasPrefix(item, "- [X]") || strings.HasPrefix(item, "* [x]") || strings.HasPrefix(item, "* [X]") {
			done++
			total++
		} else if strings.HasPrefix(item, "- [ ]") || strings.HasPrefix(item, "* [ ]") {
			total++
		}
	}
	return done, total
}

func listMarkdown(root, kind string) ([]string, error) {
	base := filepath.Clean(filepath.Join(root, DotDir, kind))
	basePrefix := base + string(filepath.Separator)
	var files []string
	err := filepath.WalkDir(base, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".md") && !strings.EqualFold(filepath.Ext(path), ".md") {
			return nil
		}
		var rel string
		if strings.HasPrefix(path, basePrefix) {
			rel = path[len(basePrefix):]
		} else {
			rel, _ = filepath.Rel(base, path)
		}
		if filepath.Separator != '/' {
			rel = filepath.ToSlash(rel)
		}
		files = append(files, rel)
		return nil
	})
	if os.IsNotExist(err) {
		return []string{}, nil
	}
	sort.Strings(files)
	return files, err
}
