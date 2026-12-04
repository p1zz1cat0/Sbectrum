package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"sbectrum/internal/core"
)

type ConfirmCmd struct {
	Changed bool     `help:"Confirm added or modified .sbectrum/ Markdown files in Git."`
	Paths   []string `arg:"" optional:"" help:".sbectrum files, or source paths for their file docs (or - for stdin)."`
}

type NewCmd struct {
	Feature NewFeatureCmd `cmd:"" help:"Create a feature."`
	Guide   NewGuideCmd   `cmd:"" help:"Create a module guide."`
	Handoff NewHandoffCmd `cmd:"" help:"Create an active handoff snapshot for a feature."`
}

type NewFeatureCmd struct {
	Title   string   `required:"" help:"Display title (seeds the slug)."`
	Affects []string `help:"Source paths (comma separated or repeated)."`
	Status  string   `enum:"planned,in-progress,done" default:"planned"`
	Body    bool     `help:"Read the SPEC body from stdin instead of creating an empty one."`
}

type NewHandoffCmd struct {
	Feature string `required:"" help:"Feature reference."`
	Title   string `required:""`
	Body    bool   `help:"Read the snapshot body from stdin."`
}

type NewGuideCmd struct {
	Title   string   `required:"" help:"Display title (seeds the slug)."`
	Affects []string `required:"" help:"Files or directories the guide covers (comma separated or repeated)."`
	Body    bool     `help:"Read the body from stdin instead of creating an empty one."`
}

type EditCmd struct {
	Targets   []string `arg:"" optional:"" help:"Source paths or registry refs (or - for stdin)."`
	Title     *string  `help:"New title; omitted keeps the current one."`
	Lifecycle *string  `enum:"active,superseded,archived" help:"Retire or revive."`
	Status    *string  `enum:"planned,in-progress,done" help:"Feature status."`
	Link      []string `help:"Attach source paths, or directories for a guide (comma separated or repeated)."`
	Unlink    []string `help:"Detach paths (comma separated or repeated)."`
}

type confirmItem struct {
	display string
	repoDoc string
	err     error
}

func (cmd *ConfirmCmd) Run(ctx *Context) error {
	root, err := core.Locate(ctx.CWD)
	if err != nil {
		return err
	}
	ctx.Root = root
	var targets []string
	var fromPipe bool
	if len(cmd.Paths) > 0 || !cmd.Changed {
		targets, fromPipe, err = collectTargets(ctx, cmd.Paths)
		if err != nil {
			return err
		}
	}
	if !cmd.Changed && !fromPipe && len(targets) == 0 {
		return errors.New("confirm needs paths, --changed, or stdin")
	}
	var items []confirmItem
	seen := map[string]bool{}
	if cmd.Changed {
		changed, err := core.ChangedDocs(root)
		if err != nil {
			return err
		}
		for _, doc := range changed {
			if seen[doc] {
				continue
			}
			seen[doc] = true
			items = append(items, confirmItem{
				display: relPOSIX(ctx.CWD, root, doc),
				repoDoc: doc,
			})
		}
	}
	for _, raw := range targets {
		resolved, err := resolveInputPath(root, ctx.CWD, raw, false)
		if err != nil {
			items = append(items, confirmItem{display: raw, err: err})
			continue
		}
		repoDoc := resolved
		if !strings.HasPrefix(repoDoc, core.DotDir+"/") {
			repoDoc = core.DotDir + "/docs/" + repoDoc + ".md"
		}
		if seen[repoDoc] {
			continue
		}
		seen[repoDoc] = true
		items = append(items, confirmItem{
			display: relPOSIX(ctx.CWD, root, repoDoc),
			repoDoc: repoDoc,
		})
	}
	succeeded := 0
	var failures []string
	for _, item := range items {
		if item.err != nil {
			failures = append(failures, fmt.Sprintf("%s: %s", item.display, sanitizeWorkspacePaths(ctx.CWD, root, item.err.Error())))
			continue
		}
		if _, err := core.Confirm(root, root, []string{item.repoDoc}); err != nil {
			failures = append(failures, formatConfirmFailure(ctx.CWD, root, item.display, item.repoDoc, err))
			continue
		}
		succeeded++
	}
	if succeeded > 0 || len(failures) == 0 {
		fmt.Fprintf(ctx.Stdout, "confirmed %d\n", succeeded)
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

func formatConfirmFailure(cwd, root, display, repoDoc string, err error) string {
	reason := err.Error()
	var probs core.ConfirmProblems
	if errors.As(err, &probs) && len(probs) > 0 {
		reason = strings.TrimPrefix(probs[0], repoDoc+": ")
	}
	if rest, ok := strings.CutPrefix(reason, "source "); ok {
		if src, tail, hasColon := strings.Cut(rest, ": "); hasColon {
			reason = "source " + relPOSIX(cwd, root, src) + ": " + tail
		}
	}
	return fmt.Sprintf("%s: %s", display, sanitizeWorkspacePaths(cwd, root, reason))
}

func (cmd *NewFeatureCmd) Run(ctx *Context) error {
	return runNew(ctx, "features", cmd.Title, cmd.Status, cmd.Affects, cmd.Body)
}

func (cmd *NewHandoffCmd) Run(ctx *Context) error {
	root, err := core.Locate(ctx.CWD)
	if err != nil {
		return err
	}
	ctx.Root = root
	featureRef, err := resolveInputPath(root, ctx.CWD, cmd.Feature, true)
	if err != nil {
		return err
	}
	text, err := readBody(ctx.Stdin, cmd.Body)
	if err != nil {
		return err
	}
	snapshot, err := core.NewHandoffBody(root, featureRef, cmd.Title, text)
	if err != nil {
		return err
	}
	fmt.Fprintln(ctx.Stdout, "created · "+relPOSIX(ctx.CWD, root, snapshot.Path))
	return nil
}

func (cmd *NewGuideCmd) Run(ctx *Context) error {
	return runNew(ctx, "guides", cmd.Title, "", cmd.Affects, cmd.Body)
}

// readBody reads the whole of stdin when the caller asked for a body.
func readBody(stdin io.Reader, want bool) (string, error) {
	if !want {
		return "", nil
	}
	data, err := io.ReadAll(stdin)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func runNew(ctx *Context, kind, title, status string, affects []string, withBody bool) error {
	root, err := core.Locate(ctx.CWD)
	if err != nil {
		return err
	}
	ctx.Root = root
	resolvedAffects, err := resolveInputPaths(root, ctx.CWD, affects, false)
	if err != nil {
		return err
	}
	text, err := readBody(ctx.Stdin, withBody)
	if err != nil {
		return err
	}
	record, err := core.NewRecordBody(root, kind, title, status, resolvedAffects, text)
	if err != nil {
		return err
	}
	created := core.DotDir + "/" + kind + "/" + record.File
	if record.Feature != nil {
		created = record.Feature.Spec.Path
	}
	fmt.Fprintln(ctx.Stdout, "created · "+relPOSIX(ctx.CWD, root, created))
	return nil
}

func (cmd *EditCmd) Run(ctx *Context) error {
	root, err := core.Locate(ctx.CWD)
	if err != nil {
		return err
	}
	ctx.Root = root
	if cmd.Title == nil && cmd.Lifecycle == nil && cmd.Status == nil && len(cmd.Link) == 0 && len(cmd.Unlink) == 0 {
		return fmt.Errorf("edit needs at least one change")
	}
	targets, fromPipe, err := collectTargets(ctx, cmd.Targets)
	if err != nil {
		return err
	}
	if !fromPipe && len(targets) == 0 {
		return errors.New("edit needs targets or stdin")
	}
	links, err := resolveInputPaths(root, ctx.CWD, cmd.Link, false)
	if err != nil {
		return err
	}
	unlinks, err := resolveInputPaths(root, ctx.CWD, cmd.Unlink, false)
	if err != nil {
		return err
	}
	edit := core.Edit{Title: cmd.Title, Link: links, Unlink: unlinks}
	if cmd.Lifecycle != nil {
		edit.Lifecycle = *cmd.Lifecycle
	}
	if cmd.Status != nil {
		edit.Status = *cmd.Status
	}
	succeeded := 0
	var failures []string
	for _, raw := range targets {
		resolved, err := resolveInputPath(root, ctx.CWD, raw, true)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %s", raw, sanitizeWorkspacePaths(ctx.CWD, root, err.Error())))
			continue
		}
		display := displayTarget(ctx.CWD, root, raw, resolved)
		if _, err := core.EditTarget(root, resolved, edit); err != nil {
			failures = append(failures, fmt.Sprintf("%s: %s", display, sanitizeWorkspacePaths(ctx.CWD, root, err.Error())))
			continue
		}
		succeeded++
	}
	if succeeded > 0 || len(failures) == 0 {
		fmt.Fprintf(ctx.Stdout, "updated %d\n", succeeded)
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
