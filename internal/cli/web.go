package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"sbectrum/internal/core"
)

type ServeCmd struct {
	Port uint16 `default:"8618" help:"Web server port (0 selects an available port)."`
	Path string `arg:"" optional:"" help:"Markdown file to preview instead of stdin."`
}
type WikiCmd struct {
	Path string `arg:"" help:"Markdown file path."`
}
type AskCmd struct {
	Questions string `type:"path" help:"Question JSON file; stdin is Markdown when set."`
	JSONOutput
}

func (cmd *ServeCmd) Run(ctx *Context) error {
	if cmd.Path != "" {
		data, err := os.ReadFile(cmd.Path)
		if err != nil {
			return err
		}
		announceWikiArchive(ctx.Stderr, cmd.Path)
		return core.ServeMarkdown(string(data), cmd.Port, func(url string) { printWebURLs(ctx.Stderr, "open", url) })
	}
	if !isTerminal(ctx.Stdin) {
		data, err := io.ReadAll(ctx.Stdin)
		if err != nil {
			return fmt.Errorf("read Markdown from stdin: %w", err)
		}
		if len(data) > 0 {
			return core.ServeMarkdown(string(data), cmd.Port, func(url string) { printWebURLs(ctx.Stderr, "open", url) })
		}
	}
	root, err := core.Locate(ctx.CWD)
	if err != nil {
		return err
	}
	return core.Serve(root, cmd.Port, func(url string) {
		addresses := core.LANURLs(url)
		if len(addresses) == 0 {
			fmt.Fprintf(ctx.Stdout, "serving: %s\n", url)
		}
		for _, address := range addresses {
			fmt.Fprintf(ctx.Stderr, "lan: %s\n", address)
		}
	})
}

func printWebURLs(output io.Writer, label, url string) {
	addresses := core.LANURLs(url)
	if len(addresses) == 0 {
		fmt.Fprintf(output, "%s: %s\n", label, url)
	}
	for _, address := range addresses {
		fmt.Fprintf(output, "lan: %s\n", address)
	}
}

func (cmd *WikiCmd) Run(ctx *Context) error {
	if err := core.Wiki(cmd.Path, ctx.Stdout); err != nil {
		return err
	}
	announceWikiArchive(ctx.Stderr, cmd.Path)
	return nil
}

// announceWikiArchive stores the page in the wiki cache and reports where it
// went. The archive is a side benefit: a failure warns and keeps the command ok,
// because the page bytes already left on stdout.
func announceWikiArchive(output io.Writer, path string) {
	stored, err := core.ArchiveWikiPage(path)
	if err != nil {
		fmt.Fprintf(output, "wiki archive: %v\n", err)
		return
	}
	fmt.Fprintf(output, "saved: %s\n", stored)
}

func (cmd *AskCmd) Run(ctx *Context) error {
	var request core.AskRequest
	var err error
	if cmd.Questions != "" {
		file, openErr := os.Open(cmd.Questions)
		if openErr != nil {
			return openErr
		}
		defer file.Close()
		request, err = core.ReadAskRequest(file)
		if err == nil && !isTerminal(ctx.Stdin) {
			var data []byte
			data, err = io.ReadAll(ctx.Stdin)
			request.Markdown = string(data)
		}
	} else {
		if isTerminal(ctx.Stdin) {
			return errors.New("pipe Markdown or question JSON to sbec ask, or use --questions <file>")
		}
		request, err = core.ReadAskInput(ctx.Stdin)
	}
	if err != nil {
		return err
	}
	result, err := core.ServeAsk(request, func(url string) { printWebURLs(ctx.Stderr, "open", url) })
	if err != nil || cmd.JSON {
		return errors.Join(err, printJSON(ctx.Stdout, result))
	}
	for _, answer := range result.Answers {
		fmt.Fprintln(ctx.Stdout, strings.TrimSuffix(answer.ID+": "+answer.Choice+" — "+answer.Message, " — "))
	}
	return nil
}
