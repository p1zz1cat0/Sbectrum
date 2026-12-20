package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"sbectrum/internal/core"
)

type ListCmd struct {
	Kind  string `arg:"" optional:"" enum:"files,features,guides,orphans" default:"files"`
	Stale bool   `help:"Only stale active docs (files only)."`
}

type QueryCmd struct {
	Targets []string `arg:"" optional:"" help:"Source paths, or feature or guide refs (or - for stdin)."`
}

type FindCmd struct {
	Term string `arg:"" help:"Name or title substring."`
	All  bool   `help:"Include archived records outside the repository."`
}

type WhereCmd struct {
	Term string   `arg:"" help:"What the code does, in plain words."`
	Fast bool     `help:"Skip the judge: embedding similarity only."`
	Top  int      `help:"Number of hits (default 5, max 50)."`
	Path []string `help:"Limit to repository-relative files, directories, or globs; repeat for a union." sep:"none"`
}

func (cmd *ListCmd) Run(ctx *Context) error {
	root, err := core.Locate(ctx.CWD)
	if err != nil {
		return err
	}
	ctx.Root = root
	if cmd.Stale && cmd.Kind != "files" {
		return fmt.Errorf("--stale is only valid for `list files`")
	}
	var items any
	switch cmd.Kind {
	case "files":
		items, err = core.ListFiles(root, core.FileFilter{StaleOnly: cmd.Stale})
	case "features", "guides":
		items, err = core.ListRegistry(root, cmd.Kind)
	case "orphans":
		items, err = core.ListOrphans(root)
	}
	if err != nil {
		return err
	}
	return printItems(ctx.Stdout, ctx.CWD, root, cmd.Kind, items)
}

func (cmd *QueryCmd) Run(ctx *Context) error {
	root, err := core.Locate(ctx.CWD)
	if err != nil {
		return err
	}
	ctx.Root = root
	targets, fromPipe, err := collectTargets(ctx, cmd.Targets)
	if err != nil {
		return err
	}
	if !fromPipe && len(targets) == 0 {
		return errors.New("query needs targets or stdin")
	}
	var batch *core.QueryBatch
	if len(targets) > 1 {
		batch = core.NewQueryBatch(root)
	}
	printed := 0
	var failures []string
	for _, raw := range targets {
		resolved, err := resolveInputPath(root, ctx.CWD, raw, true)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %s", raw, sanitizeWorkspacePaths(ctx.CWD, root, err.Error())))
			continue
		}
		display := displayTarget(ctx.CWD, root, raw, resolved)
		var value any
		if batch != nil {
			value, err = batch.Query(resolved)
		} else {
			value, err = core.Query(root, resolved)
		}
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %s", display, sanitizeWorkspacePaths(ctx.CWD, root, err.Error())))
			continue
		}
		if printed > 0 {
			fmt.Fprint(ctx.Stdout, "\n---\n\n")
		}
		if err := printQuery(ctx.Stdout, ctx.CWD, root, value); err != nil {
			failures = append(failures, fmt.Sprintf("%s: %s", display, sanitizeWorkspacePaths(ctx.CWD, root, err.Error())))
			continue
		}
		printed++
	}
	if len(failures) > 0 {
		for _, line := range failures {
			if ctx.Stderr != nil {
				fmt.Fprintln(ctx.Stderr, line)
			}
		}
		return reportedError{message: strings.Join(failures, "\n")}
	}
	return nil
}

func (cmd *FindCmd) Run(ctx *Context) error {
	root, err := core.Locate(ctx.CWD)
	if err != nil {
		return err
	}
	ctx.Root = root
	hits, err := core.Find(root, cmd.Term)
	if err != nil {
		return err
	}
	for _, hit := range hits {
		target := hit.Target
		if hit.Kind == "file" {
			target = relPOSIX(ctx.CWD, root, target)
		}
		fmt.Fprintf(ctx.Stdout, "%s — %s · %s\n", target, hit.Title, hit.Kind)
	}
	if !cmd.All {
		return nil
	}
	archived, err := core.FindArchived(root, cmd.Term)
	if err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	for _, hit := range archived {
		path := hit.Path
		if home != "" && strings.HasPrefix(path, home+string(filepath.Separator)) {
			path = "~" + path[len(home):]
		}
		fmt.Fprintf(ctx.Stdout, "%s — %s · archived\n", filepath.ToSlash(path), hit.Title)
	}
	return nil
}

func (cmd *WhereCmd) Run(ctx *Context) error {
	root, err := core.Locate(ctx.CWD)
	if err != nil {
		return err
	}
	ctx.Root = root
	paths, err := resolveWherePaths(root, ctx.CWD, cmd.Path)
	if err != nil {
		return err
	}
	result, err := core.Where(root, cmd.Term, cmd.Fast, cmd.Top, paths...)
	if err != nil {
		return err
	}
	if result.Stale && ctx.Stderr != nil {
		fmt.Fprintln(ctx.Stderr, "warning: semantic index is out of date; run: sbec index update")
	}
	for _, hit := range result.Hits {
		fmt.Fprintf(ctx.Stdout, "%s  %.3f\n", relPOSIX(ctx.CWD, root, hit.Target), hit.Score)
	}
	return nil
}

func printItems(writer io.Writer, cwd, root, kind string, items any) error {
	switch values := items.(type) {
	case []core.FileItem:
		for _, item := range values {
			fmt.Fprintln(writer, relPOSIX(cwd, root, item.Path))
		}
	case []core.RegistryItem:
		for _, item := range values {
			switch kind {
			case "features":
				specRel := featureDocRelPath(root, item.File)
				fmt.Fprintf(writer, "%s · %s%s · %s\n",
					relPOSIX(cwd, root, specRel),
					item.Status,
					progress(item.Done, item.Total),
					item.Title,
				)
			default:
				guideRel := core.DotDir + "/guides/" + item.File
				fmt.Fprintf(writer, "%s · %s\n",
					relPOSIX(cwd, root, guideRel),
					item.Title,
				)
			}
		}
	case []core.OrphanItem:
		for _, item := range values {
			fmt.Fprintln(writer, relPOSIX(cwd, root, core.DocRel(item.Path)))
		}
	}
	return nil
}

func featureDocRelPath(root, file string) string {
	flat := filepath.Join(root, core.DotDir, "features", filepath.FromSlash(file))
	if info, err := os.Stat(flat); err == nil && !info.IsDir() {
		return core.DotDir + "/features/" + file
	}
	return core.DotDir + "/features/" + strings.TrimSuffix(file, ".md") + "/SPEC.md"
}

// progress returns " done/total", or "" when there are no checkboxes.
func progress(done, total *int) string {
	if done == nil || total == nil || *total == 0 {
		return ""
	}
	return fmt.Sprintf(" %d/%d", *done, *total)
}
