package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/alecthomas/kong"
)

// versionFlag prints the version of freigabezeug and exits.
type versionFlag bool

func (versionFlag) Decode(*kong.DecodeContext) error { return nil }
func (versionFlag) IsBool() bool                     { return true }

// BeforeReset runs as soon as kong meets the flag, so the version prints
// before kong checks the rest of the command line.
func (versionFlag) BeforeReset(app *kong.Kong) error { //nolint:unparam // kong requires hooks to return an error.
	_, _ = fmt.Fprintln(app.Stdout, programVersion())
	app.Exit(0)

	return nil
}

// cli is the command line grammar of frz.
type cli struct {
	Directory string      `short:"C" name:"directory" placeholder:"DIR" help:"Run as if frz started in DIR."`
	JSON      bool        `name:"json" help:"Print exactly one JSON value on stdout."`
	Verbose   bool        `short:"v" help:"Log each command that frz runs to stderr."`
	Version   versionFlag `name:"version" help:"Print the version and quit."`

	Setup    setupCmd    `cmd:"" help:"Create .changes/freigabezeug.yaml for the project."`
	Plan     planCmd     `cmd:"" help:"Ask the engine for the next release, and change nothing."`
	Prepare  prepareCmd  `cmd:"" help:"Have the engine write the release of a plan, without committing it."`
	Finalize finalizeCmd `cmd:"" help:"Tag the release commit with the latest release of the engine."`
	Release  releaseCmd  `cmd:"" help:"Plan, prepare, commit, and finalize a release in one go."`
	Check    checkCmd    `cmd:"" help:"Run the check of the engine, for CI."`
	Engine   engineCmd   `cmd:"" hidden:"" help:"Reserved for exposing builtin engines through the engine contract."`
}

const description = `Runs releases on top of a changelog engine.

The engine decides the version and the release notes. frz asks it, keeps
the answer, has it write only when nothing changed in between, commits,
and tags through the tag helper. The configuration lives in
.changes/freigabezeug.yaml.`

// usageHelp is the help below a mistake in how the command line was used.
const usageHelp = `run "frz --help" for usage`

var errMissingCommand = errors.New("missing command")

// exitRequest unwinds the parser after kong printed help or version
// output. kong hands over the exit status in a callback that must not
// return, and only a panic keeps it from parsing on.
type exitRequest struct {
	status int
}

// newParser builds the parser of the grammar with the streams of the
// runtime. Commands get the context and the runtime as arguments of Run.
func newParser(ctx context.Context, grammar *cli, rt *runtime) (*kong.Kong, error) {
	return kong.New(grammar,
		kong.Name("frz"),
		kong.Description(description),
		kong.Writers(rt.stdout, rt.stderr),
		kong.Exit(func(status int) { panic(exitRequest{status: status}) }),
		kong.BindTo(ctx, (*context.Context)(nil)),
		kong.Bind(rt),
	)
}

// run runs the command line and returns the exit status.
func run(ctx context.Context, args []string, rt *runtime) (status int) {
	defer func() {
		recovered := recover()
		if recovered == nil {
			return
		}

		request, isExit := recovered.(exitRequest)
		if !isExit {
			panic(recovered)
		}

		status = request.status
	}()

	var grammar cli

	parser, err := newParser(ctx, &grammar, rt)
	if err != nil {
		return report(rt, err)
	}

	if len(args) == 0 {
		return report(rt, usageError{errMissingCommand})
	}

	kctx, err := parser.Parse(args)
	if err != nil {
		return report(rt, usageError{err})
	}

	rt.directory = grammar.Directory
	rt.json = grammar.JSON
	rt.verbose = grammar.Verbose

	return report(rt, kctx.Run())
}

// usageError marks an error of the parser as a mistake in how the command
// line was used.
type usageError struct {
	err error
}

func (e usageError) Error() string { return e.err.Error() }
func (e usageError) Unwrap() error { return e.err }

// report prints an error on stderr and returns the exit status: 0 without
// an error, and the status that exitStatus picks otherwise.
func report(rt *runtime, err error) int {
	if err == nil {
		return exitSuccess
	}

	_, _ = fmt.Fprintf(rt.stderr, "frz: %v\n", err)
	if isA[usageError](err) {
		_, _ = fmt.Fprintf(rt.stderr, "  %s\n", usageHelp)
	}

	return exitStatus(err)
}
