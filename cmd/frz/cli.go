package main

import (
	"context"

	"github.com/alecthomas/kong"
	"github.com/pkgshed/grundzeug/cliapp"
	"github.com/pkgshed/grundzeug/kongrun"
)

// commandLine is the command line grammar of frz.
type commandLine struct {
	//nolint:lll // A struct tag doesn't break.
	Directory string           `short:"C" name:"directory" placeholder:"DIR" complete:"dirs" help:"Run as if frz started in DIR."`
	JSON      bool             `name:"json" help:"Print exactly one JSON value on stdout."`
	Verbose   bool             `short:"v" help:"Log each command that frz runs to stderr."`
	Version   kong.VersionFlag `name:"version" help:"Print the version and quit."`

	Setup    setupCmd    `cmd:"" help:"Create .changes/freigabezeug.yaml for the project."`
	Plan     planCmd     `cmd:"" help:"Ask the engine for the next release, and change nothing."`
	Prepare  prepareCmd  `cmd:"" help:"Have the engine write a planned release, without a commit."`
	Finalize finalizeCmd `cmd:"" help:"Tag the release commit with the latest release."`
	Release  releaseCmd  `cmd:"" help:"Plan, prepare, commit, and finalize a release in one go."`
	Notes    notesCmd    `cmd:"" help:"Print the notes of a release."`
	Check    checkCmd    `cmd:"" help:"Run the check of the engine, for CI."`
	Engine   engineCmd   `cmd:"" hidden:"" help:"Reserved to expose builtin engines through the engine contract."`

	// The commands that every program of pkgshed shares, from kongrun.
	Help       kongrun.Help       `cmd:"" help:"Show the help of a command."`
	Completion kongrun.Completion `cmd:"" help:"Print a shell completion script."`
}

const description = "Runs releases on top of a changelog engine, " +
	"which decides the version and the release notes. " +
	"frz asks it, keeps the answer, has it write only when nothing changed in between, " +
	"commits, and tags through the tag helper.\n" +
	"\n" +
	`Run "frz COMMAND --help" for the options and arguments of a command.`

// run runs the command line and returns the exit status. Commands get the
// context and the runtime of frz as arguments of their Run method.
func run(ctx context.Context, args []string, rt *runtime) int {
	program := kongrun.Program[commandLine]{
		Description: description,
		Version:     cliapp.Version(version),
		Bindings:    []any{rt},
		Parsed: func(grammar *commandLine) {
			rt.Directory = grammar.Directory
			rt.json = grammar.JSON
			rt.verbose = grammar.Verbose
		},
		Explainer: explainer,
	}

	return kongrun.Run(ctx, rt.Runtime, args, program)
}
