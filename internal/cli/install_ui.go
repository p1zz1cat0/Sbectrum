package cli

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"sbectrum/internal/core"
)

type VersionCmd struct{ JSONOutput }
type UpdateCmd struct {
	Version string `help:"Release version to switch to (default: latest stable)."`
	Source  string `help:"HTTPS release base URL."`
	DryRun  bool   `help:"Show the plan without changing installation state."`
	Yes     bool   `help:"Apply without an interactive confirmation."`
	JSONOutput
}

func (cmd *VersionCmd) Run(ctx *Context) error {
	info := core.CurrentVersion()
	if cmd.JSON {
		return printJSON(ctx.Stdout, info)
	}
	fmt.Fprintf(ctx.Stdout, "sbec %s (%s)\n", info.Version, info.Platform)
	return nil
}

func (cmd *UpdateCmd) Run(ctx *Context) error {
	plan, err := core.PrepareUpdate(cmd.Source, cmd.Version)
	if err != nil {
		return err
	}
	result := struct {
		Status string          `json:"status"`
		Plan   core.UpdatePlan `json:"plan"`
	}{Status: "planned", Plan: plan}

	switch {
	case cmd.DryRun:
	case !plan.Changed():
		result.Status = "unchanged"
	default:
		apply := cmd.Yes
		if !cmd.Yes {
			file, ok := ctx.Stdin.(*os.File)
			if !ok || !installTerminal(file) {
				return errors.New("non-interactive update requires --yes or --dry-run")
			}
			fmt.Fprintf(ctx.Stderr, "Update sbec from %s to %s? [y/N] ", plan.CurrentVersion, plan.TargetVersion)
			answer, _ := bufio.NewReader(file).ReadString('\n')
			answer = strings.ToLower(strings.TrimSpace(answer))
			apply = answer == "y" || answer == "yes"
		}
		result.Status = "cancelled"
		if apply {
			if err := plan.Apply(); err != nil {
				return err
			}
			result.Status = "completed"
		}
	}
	if cmd.JSON {
		return printJSON(ctx.Stdout, result)
	}
	fmt.Fprintf(ctx.Stdout, "sbec update: %s → %s (%s)\n", plan.CurrentVersion, plan.TargetVersion, result.Status)
	return nil
}

func installTerminal(file *os.File) bool {
	cmd := exec.Command("/bin/sh", "-c", "test -t 0")
	cmd.Stdin = file
	return cmd.Run() == nil
}
