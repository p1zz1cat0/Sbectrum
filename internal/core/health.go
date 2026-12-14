package core

import (
	"strconv"
	"strings"
)

// HealthReport contains document status.
type HealthReport struct {
	Files        int      `json:"files"`
	Documented   int      `json:"documented"`
	Stale        []string `json:"stale"`
	Undocumented []string `json:"undocumented"`
	Orphans      []string `json:"orphans"`
	Warnings     []string `json:"warnings"`
}

// NeedsAttention checks stale docs and orphans.
// Undocumented files stay informational because docs are written on demand.
func (report HealthReport) NeedsAttention() bool {
	return len(report.Stale) > 0 || len(report.Orphans) > 0
}

// documentHealth reads document status. It writes nothing.
func documentHealth(root string) (HealthReport, error) {
	report := HealthReport{Stale: []string{}, Undocumented: []string{}, Orphans: []string{}, Warnings: []string{}}
	files, err := ListFiles(root, FileFilter{})
	if err != nil {
		return report, err
	}
	report.Files = len(files)
	current := make(map[string]bool, len(files))
	for _, file := range files {
		current[file.Path] = true
		if file.Lifecycle == nil {
			report.Undocumented = append(report.Undocumented, file.Path)
			continue
		}
		report.Documented++
		if *file.Lifecycle == "active" && file.Stale {
			report.Stale = append(report.Stale, file.Path)
		}
	}
	orphans, err := orphanDocs(root, current)
	if err != nil {
		return report, err
	}
	for _, orphan := range orphans {
		report.Orphans = append(report.Orphans, orphan.Path)
	}
	return report, nil
}

// healthLineCap keeps a large repository from pasting thousands of paths into a
// prompt; the counts stay exact.
const healthLineCap = 8

// HealthLines renders the summary, then the paths that need somebody. Empty
// paths print nothing, so a hook can inject the output as-is.
func HealthLines(report HealthReport) []string {
	lines := []string{healthSummary(report)}
	lines = append(lines, pathLines("stale", report.Stale)...)
	lines = append(lines, pathLines("孤儿", report.Orphans)...)
	lines = append(lines, pathLines("无文档", report.Undocumented)...)
	for _, warning := range report.Warnings {
		lines = append(lines, "warning: "+warning)
	}
	return lines
}

func healthSummary(report HealthReport) string {
	return "文件 " + strconv.Itoa(report.Files) +
		" · 有文档 " + strconv.Itoa(report.Documented) +
		" · 无文档 " + strconv.Itoa(len(report.Undocumented)) +
		" · stale " + strconv.Itoa(len(report.Stale)) +
		" · 孤儿 " + strconv.Itoa(len(report.Orphans))
}

func pathLines(label string, paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	shown := paths
	if len(shown) > healthLineCap {
		shown = shown[:healthLineCap]
	}
	line := label + ": " + strings.Join(shown, ", ")
	if rest := len(paths) - len(shown); rest > 0 {
		line += " … 还有 " + strconv.Itoa(rest) + " 个"
	}
	return []string{line}
}
