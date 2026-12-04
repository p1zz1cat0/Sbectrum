package cli

import (
	"fmt"
	"io"
	"strings"

	"sbectrum/internal/core"
)

func printRelatedEntry(writer io.Writer, label string, item core.RegistryItem) {
	fmt.Fprintf(writer, "%s: %s — %s\n", label, item.File, item.Title)
}

func printQuery(writer io.Writer, cwd, root string, value any) error {
	switch result := value.(type) {
	case core.FileQuery:
		defer printReferences(writer, result.References)
		targetRel := relPOSIX(cwd, root, result.Target)
		fmt.Fprintln(writer, targetRel)
		if result.Hint != "" {
			docRel := relPOSIX(cwd, root, core.DotDir+"/docs/"+result.Target+".md")
			fmt.Fprintf(writer, "write %s, then run `sbec confirm %s` to create its document\n", docRel, targetRel)
		}
		if result.Doc != nil {
			state := lifecycleSuffix(result.Doc.Lifecycle)
			if result.Doc.Stale {
				state = " · stale"
			}
			fmt.Fprintf(writer, "%s%s\n", result.Doc.Title, state)
			if overview := strings.TrimSpace(result.Doc.Overview); overview != "" {
				fmt.Fprintf(writer, "\n%s\n", overview)
			}
			if notes := strings.TrimSpace(result.Doc.Notes); notes != "" {
				fmt.Fprintf(writer, "\n## 维护笔记\n\n%s\n", notes)
			}
		}
		if len(result.Related.Guides)+len(result.Related.Features)+len(result.Affects) > 0 {
			fmt.Fprintln(writer)
		}
		if len(result.Sections) > 0 || len(result.SectionWarnings) > 0 {
			fmt.Fprintln(writer, "\n## Sections")
			for _, section := range result.Sections {
				parts := make([]string, 0, len(section.Ranges))
				for _, r := range section.Ranges {
					parts = append(parts, fmt.Sprintf("L%d-L%d", r.StartLine, r.EndLine))
				}
				fmt.Fprintf(writer, "%s  %s\n", strings.Join(parts, ", "), section.Title)
			}
			for _, warning := range result.SectionWarnings {
				fmt.Fprintf(writer, "warning: %s\n", warning)
			}
		}
		// Related entries remain useful even when the file has no document yet.
		for _, guide := range result.Related.Guides {
			printRelatedEntry(writer, "guide", guide)
		}
		for _, feature := range result.Related.Features {
			fmt.Fprintf(writer, "feature: %s — %s · %s%s\n", feature.File, feature.Title, feature.Status, progress(feature.Done, feature.Total))
		}
		for _, affect := range result.Affects {
			label := "affects"
			if affect.Incoming {
				label = "受影响"
			}
			why := ""
			if affect.Why != "" {
				why = " · " + affect.Why
			}
			fmt.Fprintf(writer, "%s: %s%s\n", label, relPOSIX(cwd, root, affect.Path), why)
		}
	case core.Record:
		defer printReferences(writer, result.References)
		fmt.Fprintf(writer, "%s: %s — %s%s\n", result.Kind, result.File, result.Title, lifecycleSuffix(result.Lifecycle))
		if result.Status != "" {
			fmt.Fprintf(writer, "status: %s%s\n", result.Status, progress(result.Done, result.Total))
		}
		if len(result.Affects) > 0 {
			affects := make([]string, len(result.Affects))
			for i, affect := range result.Affects {
				affects[i] = relPOSIX(cwd, root, affect)
			}
			fmt.Fprintf(writer, "affects: %s\n", strings.Join(affects, ", "))
		}
		if result.Feature != nil {
			fmt.Fprintf(writer, "\nSPEC\n%s\n\nREADME\n%s\n", result.Feature.Spec.Text, result.Feature.Readme.Text)
			for _, snapshot := range result.Feature.Handoffs {
				fmt.Fprintf(writer, "\nHANDOFF %s · %s\n%s\n", relPOSIX(cwd, root, snapshot.Path), snapshot.Lifecycle, snapshot.Text)
			}
			return nil
		}
		if body := core.CompactBody(result.Body, result.Parts); body != "" {
			fmt.Fprintf(writer, "\n%s\n", body)
		}
	default:
		return fmt.Errorf("unsupported query result %T", value)
	}
	return nil
}

func printReferences(writer io.Writer, references []core.Reference) {
	if len(references) == 0 {
		return
	}
	fmt.Fprintln(writer, "\n## 当前引用状态")
	for _, ref := range references {
		if ref.Warning != "" {
			fmt.Fprintf(writer, "warning: %s\n", ref.Warning)
			continue
		}
		fmt.Fprintf(writer, "%s — %s · %s · %s", ref.Token, ref.Title, ref.Status, ref.Lifecycle)
		fmt.Fprintln(writer)
	}
}
