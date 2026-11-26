// Package cli implements the command line of frz.
package cli

import (
	"context"
	"fmt"
	"runtime/debug"

	"github.com/alecthomas/kong"
)

const description = `Runs releases on top of a changelog engine.

The engine decides the version and the release notes. frz asks it, keeps
the answer, has it write only when nothing changed in between, commits,
and tags through the tag helper. The configuration lives in
.changes/freigabezeug.yaml.`

// Globals are the flags that every command takes.
type Globals struct {
	Directory string `short:"C" name:"directory" placeholder:"DIR" help:"Run as if frz started in DIR."`
	JSON      bool   `name:"json" help:"Print exactly one JSON value on stdout."`
	Verbose   bool   `short:"v" help:"Log each command that frz runs to stderr."`
}

// CLI is the command line of frz.
type CLI struct {
	Globals

	Version kong.VersionFlag `help:"Print the version and quit."`

	Plan     PlanCmd     `cmd:"" help:"Ask the engine for the next release, and change nothing."`
	Prepare  PrepareCmd  `cmd:"" help:"Have the engine write the release of a plan, without committing it."`
	Finalize FinalizeCmd `cmd:"" help:"Tag the release commit with the latest release of the engine."`
	Release  ReleaseCmd  `cmd:"" help:"Plan, prepare, commit, and finalize a release in one go."`
	Check    CheckCmd    `cmd:"" help:"Run the check of the engine, for CI."`
	Engine   EngineCmd   `cmd:"" hidden:"" help:"Reserved for exposing builtin engines through the engine contract."`
}

// Main runs frz with args and returns its exit status.
func Main(ctx context.Context, args []string, stdio Stdio) int {
	var root CLI

	parser, err := kong.New(&root,
		kong.Name("frz"),
		kong.Description(description),
		kong.Writers(stdio.Stdout, stdio.Stderr),
		kong.Vars{"version": buildVersion()},
		kong.BindTo(ctx, (*context.Context)(nil)),
	)
	if err != nil {
		_, _ = fmt.Fprintf(stdio.Stderr, "frz: %v\n", err)

		return ExitFailure
	}

	kctx, err := parser.Parse(args)
	if err != nil {
		_, _ = fmt.Fprintf(stdio.Stderr, "frz: %v\n  run \"frz --help\" for usage\n", err)

		return ExitUsage
	}

	err = kctx.Run(newApp(root.Globals, stdio))
	if err != nil {
		_, _ = fmt.Fprintf(stdio.Stderr, "frz: %v\n", err)
	}

	return ExitCode(err)
}

// buildVersion returns the module version that frz was built from.
func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" {
		return "(unknown)"
	}

	return info.Main.Version
}
