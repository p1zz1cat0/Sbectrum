package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"sbectrum/internal/core"
)

type IndexCmd struct {
	Key       IndexKeyCmd       `cmd:"" help:"Save a key from stdin to the global 0600 .env; empty input deletes it."`
	Configure IndexConfigureCmd `cmd:"" help:"Read or change a service endpoint, model, and key environment variable."`
	Build     IndexBuildCmd     `cmd:"" help:"Embed every scanned file from scratch."`
	Update    IndexUpdateCmd    `cmd:"" help:"Embed only files that changed since the last build."`
	Status    IndexStatusCmd    `cmd:"" help:"Show the index, the judge switch, and where each API key comes from."`
	Sync      IndexSyncCmd      `cmd:"" help:"Opt in or out of incremental index updates during sync (sends changed code)."`
	Judge     IndexJudgeCmd     `cmd:"" help:"Turn the judge (deep mode of where) on or off."`
}

type IndexKeyCmd struct {
	Which string `arg:"" enum:"embedding,judge"`
}

type IndexConfigureCmd struct {
	Which    string  `arg:"" enum:"embedding,judge"`
	Endpoint *string `help:"Full HTTP(S) API endpoint URL."`
	Model    *string `help:"Model identifier."`
	KeyEnv   *string `help:"Environment variable used for the API key."`
}

type IndexBuildCmd struct{}
type IndexUpdateCmd struct{}
type IndexStatusCmd struct{}

type IndexSyncCmd struct {
	State string `arg:"" enum:"on,off"`
}

type IndexJudgeCmd struct {
	State string `arg:"" enum:"on,off"`
}

func (cmd *IndexKeyCmd) Run(ctx *Context) error {
	terminal := isTerminal(ctx.Stdin)
	if terminal && ctx.Stderr != nil {
		fmt.Fprintf(ctx.Stderr, "Enter %s API key, then press Enter to save (empty input deletes the saved key):\n", cmd.Which)
	}
	data, err := readKeyInput(ctx.Stdin, terminal)
	if err != nil {
		return err
	}
	if len(data) > 65537 {
		return errors.New("API key input exceeds 64 KiB")
	}
	status, err := core.SetKey(ctx.CWD, cmd.Which, string(data))
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(data)) == "" {
		fmt.Fprintf(ctx.Stdout, "Deleted saved %s API key (%s) from global .env.\n", cmd.Which, status.Env)
	} else {
		fmt.Fprintf(ctx.Stdout, "Saved %s API key (%s) to global .env.\n", cmd.Which, status.Env)
	}
	if status.Source == "env" {
		fmt.Fprintf(ctx.Stdout, "The process environment variable %s overrides the saved key.\n", status.Env)
	}
	return nil
}

// readKeyInput stops at Enter for terminals and at EOF for pipes.
func readKeyInput(input io.Reader, terminal bool) ([]byte, error) {
	limited := io.LimitReader(input, 65538)
	if !terminal {
		return io.ReadAll(limited)
	}
	data, err := bufio.NewReader(limited).ReadBytes('\n')
	if errors.Is(err, io.EOF) {
		err = nil
	}
	return data, err
}

func (cmd *IndexConfigureCmd) Run(ctx *Context) error {
	endpoint, err := core.SetEndpoint(ctx.CWD, cmd.Which, cmd.Endpoint, cmd.Model, cmd.KeyEnv)
	if err != nil {
		return err
	}
	fmt.Fprintf(ctx.Stdout, "%s: %s · %s · key=%s\n", cmd.Which, endpoint.Endpoint, endpoint.Model, endpoint.KeyEnv)
	return nil
}

func (cmd *IndexBuildCmd) Run(ctx *Context) error {
	return runIndexUpdate(ctx, true)
}

func (cmd *IndexUpdateCmd) Run(ctx *Context) error {
	return runIndexUpdate(ctx, false)
}

func runIndexUpdate(ctx *Context, full bool) error {
	root, err := core.Locate(ctx.CWD)
	if err != nil {
		return err
	}
	ctx.Root = root
	report, err := core.UpdateIndex(root, full, ctx.Stderr)
	if err != nil {
		return err
	}
	fmt.Fprintf(ctx.Stdout, "indexed: %d files · %d chunks · embedded %d · removed %d\n", report.Files, report.Chunks, len(report.Embedded), len(report.Removed))
	return nil
}

func (cmd *IndexStatusCmd) Run(ctx *Context) error {
	root, err := core.Locate(ctx.CWD)
	if err != nil {
		return err
	}
	ctx.Root = root
	status, err := core.GetIndexStatus(root)
	if err != nil {
		return err
	}
	if status.Indexed {
		fmt.Fprintf(ctx.Stdout, "index: %d files · %d chunks · %s\n", status.Files, status.Chunks, status.Model)
	} else {
		fmt.Fprintln(ctx.Stdout, "index: none (run: sbec index build)")
	}
	judge := "off"
	if status.JudgeEnabled {
		judge = "on"
	}
	fmt.Fprintf(ctx.Stdout, "judge: %s\n", judge)
	fmt.Fprintf(ctx.Stdout, "index update on sync: %s\n", map[bool]string{true: "on", false: "off"}[status.UpdateOnSync])
	for _, which := range []string{"embedding", "judge"} {
		key := status.Keys[which]
		service := status.Services[which]
		fmt.Fprintf(ctx.Stdout, "%s: %s · %s\n", which, service.Endpoint, service.Model)
		fmt.Fprintf(ctx.Stdout, "%s key: %s (%s)\n", which, key.Source, key.Env)
	}
	if status.RebuildRequired {
		fmt.Fprintln(ctx.Stdout, "embedding service changed; run: sbec index build")
	}
	for _, path := range status.StaleFiles {
		fmt.Fprintf(ctx.Stdout, "stale: %s\n", relPOSIX(ctx.CWD, root, path))
	}
	return nil
}

func (cmd *IndexSyncCmd) Run(ctx *Context) error {
	enabled := cmd.State == "on"
	if err := core.SetIndexSync(ctx.CWD, enabled); err != nil {
		return err
	}
	fmt.Fprintf(ctx.Stdout, "index update on sync: %s\n", cmd.State)
	return nil
}

func (cmd *IndexJudgeCmd) Run(ctx *Context) error {
	enabled := cmd.State == "on"
	if err := core.SetJudge(ctx.CWD, enabled); err != nil {
		return err
	}
	fmt.Fprintf(ctx.Stdout, "judge: %s\n", cmd.State)
	return nil
}
