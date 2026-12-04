package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/alecthomas/kong"
)

type CLI struct {
	Version VersionCmd `cmd:"" help:"Show this binary's version and platform."`
	Update  UpdateCmd  `cmd:"" help:"Check for a shared CLI update and ask before installing."`
	Init    InitCmd    `cmd:"" help:"Create .sbectrum/ in a repository."`
	Sync    SyncCmd    `cmd:"" help:"Reconcile sources and docs."`
	New     NewCmd     `cmd:"" help:"Create a feature, guide, or handoff snapshot."`
	Affects AffectsCmd `cmd:"" help:"Check the affects of file docs at commit time."`
	Status  StatusCmd  `cmd:"" help:"Show documentation health and feature progress."`
	List    ListCmd    `cmd:"" help:"Enumerate files, features, guides or orphans."`
	Query   QueryCmd   `cmd:"" help:"Show targets with their related docs."`
	Find    FindCmd    `cmd:"" help:"Search file names and titles."`
	Where   WhereCmd   `cmd:"" help:"Find source files by what they do (semantic search)."`
	Index   IndexCmd   `cmd:"" help:"Build or inspect the semantic search index."`
	Confirm ConfirmCmd `cmd:"" help:"Assert docs you edited or reread match the source now."`
	Edit    EditCmd    `cmd:"" help:"Edit document metadata or lifecycle."`
	Serve   ServeCmd   `cmd:"" help:"Serve a read-only local viewer."`
	Wiki    WikiCmd    `cmd:"" help:"Output a Markdown file unchanged for temporary knowledge alignment."`
	Ask     AskCmd     `cmd:"" help:"Read Markdown or question JSON from stdin; wait for answers on a local page."`
}

type JSONOutput struct {
	JSON bool `help:"Machine-readable output."`
}

type Context struct {
	CWD    string
	Root   string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// IsCommand tells if name is a top-level command of sbec. The desktop app
// runs as sbec when its first argument is one, because dispatch starts
// os.Executable() as sbec.
func IsCommand(name string) bool {
	var root CLI
	parser, err := kong.New(&root, kong.Name("sbec"))
	if err != nil {
		return false
	}
	for _, node := range parser.Model.Children {
		if node.Name == name {
			return true
		}
		for _, alias := range node.Aliases {
			if alias == name {
				return true
			}
		}
	}
	return false
}

func Main(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	var root CLI
	parser, err := kong.New(&root,
		kong.Name("sbec"),
		kong.Description("Handwritten docs attached to the source tree."),
		kong.Writers(stdout, stderr),
		kong.Exit(func(int) {}),
	)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	helpRequested := len(args) == 0
	if helpRequested {
		args = []string{"--help"}
	} else {
		for _, arg := range args {
			if arg == "--help" || arg == "-h" {
				helpRequested = true
				break
			}
		}
	}
	kctx, err := parser.Parse(args)
	if err != nil {
		if helpRequested {
			return 0
		}
		fmt.Fprintln(stderr, err)
		return 1
	}
	if helpRequested {
		// kong prints the help text through its own exit hook, which this entry point
		// swallows to keep the exit code contract; without this, `init --help` would run.
		return 0
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	ctx := &Context{CWD: cwd, Stdin: stdin, Stdout: stdout, Stderr: stderr}
	if err := kctx.Run(ctx); err != nil {
		var reported reportedError
		if !errors.As(err, &reported) {
			fmt.Fprintln(stderr, sanitizeWorkspacePaths(ctx.CWD, ctx.Root, err.Error()))
		}
		return 1
	}
	return 0
}

func isTerminal(reader io.Reader) bool {
	file, ok := reader.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func printJSON(writer io.Writer, value any) error {
	encoder := json.NewEncoder(writer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}
