package core

import (
	"fmt"
	"regexp"
	"strings"
)

// Reference contains the current state of a reference in a displayed body.
type Reference struct {
	Token     string `json:"token"`
	Kind      string `json:"kind"`
	File      string `json:"file,omitempty"`
	Title     string `json:"title,omitempty"`
	Lifecycle string `json:"lifecycle,omitempty"`
	Status    string `json:"status,omitempty"`
	Warning   string `json:"warning,omitempty"`
}

var referenceToken = regexp.MustCompile(`\[\[(feature):([0-9]{4,})\]\]`)

func queryReferences(root string, bodies ...string) []Reference {
	var result []Reference
	seen := map[string]bool{}
	records := map[string][]Record{}
	errors := map[string]error{}
	for _, body := range bodies {
		text := referenceProse(body)
		for _, match := range referenceToken.FindAllStringSubmatchIndex(text, -1) {
			start := match[0]
			escapes := 0
			for i := start - 1; i >= 0 && text[i] == '\\'; i-- {
				escapes++
			}
			if escapes%2 != 0 {
				continue
			}
			token, kind, id := text[start:match[1]], text[match[2]:match[3]], text[match[4]:match[5]]
			if seen[token] {
				continue
			}
			seen[token] = true
			ref := Reference{Token: token, Kind: kind}
			// Resolve only the target. Do not query its body or update its state.
			dir := kind + "s"
			if _, ok := records[dir]; !ok {
				records[dir], errors[dir] = Records(root, dir)
			}
			err := errors[dir]
			var hits []Record
			if err == nil {
				for _, record := range records[dir] {
					if strings.HasPrefix(record.File, id+"-") {
						hits = append(hits, record)
					}
				}
				switch len(hits) {
				case 0:
					err = fmt.Errorf("no %s entry with id %s", kind, id)
				case 1:
					record := hits[0]
					ref.File, ref.Title, ref.Lifecycle, ref.Status = record.File, record.Title, record.Lifecycle, record.Status
				default:
					err = fmt.Errorf("ambiguous %s id %s", kind, id)
				}
			}
			if err != nil {
				ref.Warning = fmt.Sprintf("cannot resolve %s: %v", token, err)
			}
			result = append(result, ref)
		}
	}
	return result
}

// referenceProse removes comments, code blocks and code spans from the scan.
func referenceProse(body string) string {
	body = htmlComment.ReplaceAllString(body, "")
	var prose strings.Builder
	fence := byte(0)
	width := 0
	for _, line := range strings.Split(body, "\n") {
		container := line
		for {
			quoted := strings.TrimLeft(container, " ")
			if len(container)-len(quoted) > 3 || !strings.HasPrefix(quoted, ">") {
				break
			}
			container = strings.TrimPrefix(strings.TrimPrefix(quoted, ">"), " ")
		}
		trimmed := strings.TrimLeft(container, " ")
		indent := len(container) - len(trimmed)
		n := 0
		if indent <= 3 && len(trimmed) > 0 && (trimmed[0] == '`' || trimmed[0] == '~') {
			for n < len(trimmed) && trimmed[n] == trimmed[0] {
				n++
			}
		}
		if fence != 0 {
			if n >= width && trimmed[0] == fence && strings.TrimSpace(trimmed[n:]) == "" {
				fence = 0
			}
			prose.WriteByte('\n')
			continue
		}
		if n >= 3 && (trimmed[0] == '~' || !strings.Contains(trimmed[n:], "`")) {
			fence, width = trimmed[0], n
			prose.WriteByte('\n')
			continue
		}
		if indent >= 4 || strings.HasPrefix(container, "\t") {
			prose.WriteByte('\n')
			continue
		}
		prose.WriteString(line)
		prose.WriteByte('\n')
	}
	text := prose.String()
	var out strings.Builder
	for i := 0; i < len(text); {
		if text[i] != '`' {
			out.WriteByte(text[i])
			i++
			continue
		}
		escapes := 0
		for j := i - 1; j >= 0 && text[j] == '\\'; j-- {
			escapes++
		}
		if escapes%2 != 0 {
			out.WriteByte(text[i])
			i++
			continue
		}
		end := i + 1
		for end < len(text) && text[end] == '`' {
			end++
		}
		close := end
		found := false
		for close < len(text) {
			if text[close] != '`' {
				close++
				continue
			}
			run := close + 1
			for run < len(text) && text[run] == '`' {
				run++
			}
			if run-close == end-i {
				i = run
				found = true
				out.WriteByte(' ')
				break
			}
			close = run
		}
		if !found {
			out.WriteString(text[i:end])
			i = end
		}
	}
	return out.String()
}

func withReferences(root string, record Record, err error) (Record, error) {
	if err == nil {
		bodies := []string{record.Body}
		if feature := record.Feature; feature != nil {
			bodies = []string{feature.Spec.Text, feature.Readme.Text}
			for _, handoff := range feature.Handoffs {
				bodies = append(bodies, handoff.Text)
			}
		}
		record.References = queryReferences(root, bodies...)
	}
	return record, err
}
