package core

import (
	"os"
	"path/filepath"
	"strings"
)

// appendGitignore adds missing lines and leaves existing content unchanged.
func appendGitignore(root string, lines []string) ([]string, error) {
	path := filepath.Join(root, ".gitignore")
	existing, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	present := map[string]bool{}
	for _, line := range strings.Split(string(existing), "\n") {
		present[strings.TrimSpace(line)] = true
	}
	var added []string
	for _, line := range lines {
		if !present[line] {
			added = append(added, line)
			present[line] = true
		}
	}
	if len(added) == 0 {
		return nil, nil
	}
	var builder strings.Builder
	builder.Write(existing)
	if len(existing) > 0 && !strings.HasSuffix(string(existing), "\n") {
		builder.WriteByte('\n')
	}
	for _, line := range added {
		builder.WriteString(line)
		builder.WriteByte('\n')
	}
	return added, writeAtomic(path, []byte(builder.String()))
}
