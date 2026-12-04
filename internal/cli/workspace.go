package cli

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"sbectrum/internal/core"
)

type InitCmd struct {
	Path string `arg:"" optional:"" help:"Directory to initialize (default: cwd)."`
}

type SyncCmd struct{}

func (cmd *InitCmd) Run(ctx *Context) error {
	path := cmd.Path
	if path == "" {
		path = ctx.CWD
	} else if !filepath.IsAbs(path) {
		path = filepath.Join(ctx.CWD, path)
	}
	absTarget, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	ctx.Root = absTarget
	root, config, err := core.Init(absTarget)
	if err != nil {
		if errors.Is(err, core.ErrAlreadyInitialized) {
			return fmt.Errorf("Already initialized at %s/", relPOSIX(ctx.CWD, absTarget, core.DotDir))
		}
		return err
	}
	fmt.Fprintf(ctx.Stdout, "Initialized %s/\n", relPOSIX(ctx.CWD, root, core.DotDir))
	if len(config.SourceRoots) != 1 || config.SourceRoots[0] != "." {
		fmt.Fprintf(ctx.Stdout, "sourceRoots: %s\n", strings.Join(config.SourceRoots, ", "))
	}
	// A repository outside Git has no commit to check, so it gets no hook.
	hook, hookErr := core.InstallHookStatus(root)
	switch {
	case hookErr != nil && hook.State == "not-git":
		fmt.Fprintln(ctx.Stdout, "Skipped pre-commit hook (not a Git repository)")
	case hookErr != nil:
		fmt.Fprintf(ctx.Stdout, "Skipped pre-commit hook (%s)\n", sanitizeWorkspacePaths(ctx.CWD, root, hookErr.Error()))
	case hook.State == "installed":
		fmt.Fprintf(ctx.Stdout, "Installed pre-commit hook at %s\n", relFromAbs(ctx.CWD, hook.Path))
	case hook.State == "already-installed":
		fmt.Fprintf(ctx.Stdout, "Pre-commit hook already installed at %s\n", relFromAbs(ctx.CWD, hook.Path))
	default:
		fmt.Fprintln(ctx.Stdout, hook.Message)
	}
	return nil
}

func (cmd *SyncCmd) Run(ctx *Context) error {
	root, err := core.Locate(ctx.CWD)
	if err != nil {
		return err
	}
	ctx.Root = root
	report, err := core.Sync(root)
	if err != nil {
		return err
	}
	for _, warning := range report.Warnings {
		fmt.Fprintf(ctx.Stderr, "warning: %s\n", sanitizeWorkspacePaths(ctx.CWD, root, warning))
	}
	changed := false
	for _, move := range report.Moved {
		fromDoc := relPOSIX(ctx.CWD, root, core.DotDir+"/docs/"+move.From+".md")
		toDoc := relPOSIX(ctx.CWD, root, core.DotDir+"/docs/"+move.To+".md")
		fmt.Fprintf(ctx.Stdout, "moved · %s · %s\n", fromDoc, toDoc)
		changed = true
	}
	for _, path := range report.Orphans {
		doc := relPOSIX(ctx.CWD, root, core.DotDir+"/docs/"+path+".md")
		orphan := relPOSIX(ctx.CWD, root, core.DotDir+"/orphans/"+path+".md")
		fmt.Fprintf(ctx.Stdout, "orphaned · %s · %s\n", doc, orphan)
		changed = true
	}
	for _, path := range report.RemovedEmptyDocs {
		doc := relPOSIX(ctx.CWD, root, core.DotDir+"/docs/"+path+".md")
		fmt.Fprintf(ctx.Stdout, "removed empty · %s\n", doc)
		changed = true
	}
	for _, link := range report.BrokenLinks {
		doc := relPOSIX(ctx.CWD, root, link.Doc)
		target := link.Target
		if !filepath.IsAbs(target) && !strings.HasPrefix(target, "~") && target != ".." && !strings.Contains(filepath.ToSlash(target), "../") {
			target = relPOSIX(ctx.CWD, root, target)
		}
		fmt.Fprintf(ctx.Stdout, "broken link · %s · %s\n", doc, target)
		changed = true
	}
	if report.Index != nil {
		fmt.Fprintf(ctx.Stdout, "indexed: %d files · %d chunks · embedded %d · removed %d\n", report.Index.Files, report.Index.Chunks, len(report.Index.Embedded), len(report.Index.Removed))
		changed = true
	}
	if !changed {
		fmt.Fprintln(ctx.Stdout, "up to date")
	}
	return nil
}

type AffectsCmd struct {
	Check AffectsCheckCmd `cmd:"" help:"Remind about checked affects that the staged changes touch on one side only."`
	Hook  AffectsHookCmd  `cmd:"" help:"Install the pre-commit hook that runs affects check."`
}
type AffectsCheckCmd struct{}
type AffectsHookCmd struct{}

// Run prints one line for each checked pair with one side staged. It is a
// reminder: the exit code does not depend on the warnings.
func (cmd *AffectsCheckCmd) Run(ctx *Context) error {
	root, err := core.Locate(ctx.CWD)
	if err != nil {
		return err
	}
	ctx.Root = root
	warnings, err := core.CheckAffects(root)
	if err != nil {
		return err
	}
	for _, warning := range warnings {
		fmt.Fprintf(ctx.Stdout, "affects: %s changed, %s not · %s\n",
			relPOSIX(ctx.CWD, root, warning.Changed),
			relPOSIX(ctx.CWD, root, warning.Unchanged),
			warning.Why)
	}
	return nil
}

func (cmd *AffectsHookCmd) Run(ctx *Context) error {
	root, err := core.Locate(ctx.CWD)
	if err != nil {
		return err
	}
	ctx.Root = root
	hook, err := core.InstallHookStatus(root)
	if err != nil {
		return err
	}
	switch hook.State {
	case "installed":
		fmt.Fprintf(ctx.Stdout, "pre-commit hook installed: %s\n", relFromAbs(ctx.CWD, hook.Path))
	case "already-installed":
		fmt.Fprintf(ctx.Stdout, "pre-commit hook already installed: %s\n", relFromAbs(ctx.CWD, hook.Path))
	default:
		fmt.Fprintln(ctx.Stdout, hook.Message)
	}
	return nil
}

type StatusCmd struct {
	Quiet bool `help:"Print nothing when documentation needs no attention (for hooks)."`
}

// Run prints the one-screen summary. It is read-only.
func (cmd *StatusCmd) Run(ctx *Context) error {
	root, err := core.Locate(ctx.CWD)
	if err != nil {
		return err
	}
	ctx.Root = root
	status, err := core.Status(root)
	if err != nil {
		return err
	}
	health := status.HealthReport
	if cmd.Quiet && !health.NeedsAttention() && len(health.Warnings) == 0 {
		return nil
	}
	for _, warning := range health.Warnings {
		fmt.Fprintf(ctx.Stderr, "warning: %s\n", sanitizeWorkspacePaths(ctx.CWD, root, warning))
	}
	fmt.Fprintf(ctx.Stdout, "files %d · stale %d · orphans %d\n", health.Files, len(health.Stale), len(health.Orphans))
	fmt.Fprintf(ctx.Stdout, "features %d · in-progress %d\n", status.Features, status.InProgress)
	return nil
}
