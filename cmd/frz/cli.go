package main

import (
	"context"
	"errors"
	"fmt"

	konghelp "github.com/0x5a17ed/kong-help"
	"github.com/alecthomas/kong"
	"github.com/pkgshed/grundzeug/cli"
)

// versionFlag prints the version of freigabezeug and exits.
type versionFlag bool

func (versionFlag) Decode(*kong.DecodeContext) error { return nil }
func (versionFlag) IsBool() bool                     { return true }

// BeforeReset runs as soon as kong meets the flag, so the version prints
// before kong checks the rest of the command line.
func (versionFlag) BeforeReset(app *kong.Kong) error { //nolint:unparam // kong requires hooks to return an error.
	_, _ = fmt.Fprintln(app.Stdout, cli.Version(version))
	app.Exit(0)

	return nil
}

// commandLine is the command line grammar of frz.
type commandLine struct {
	Directory string      `short:"C" name:"directory" placeholder:"DIR" help:"Run as if frz started in DIR."`
	JSON      bool        `name:"json" help:"Print exactly one JSON value on stdout."`
	Verbose   bool        `short:"v" help:"Log each command that frz runs to stderr."`
	Version   versionFlag `name:"version" help:"Print the version and quit."`

	Setup    setupCmd    `cmd:"" help:"Create .changes/freigabezeug.yaml for the project."`
	Plan     planCmd     `cmd:"" help:"Ask the engine for the next release, and change nothing."`
	Prepare  prepareCmd  `cmd:"" help:"Have the engine write a planned release, without a commit."`
	Finalize finalizeCmd `cmd:"" help:"Tag the release commit with the latest release."`
	Release  releaseCmd  `cmd:"" help:"Plan, prepare, commit, and finalize a release in one go."`
	Notes    notesCmd    `cmd:"" help:"Print the notes of a release."`
	Check    checkCmd    `cmd:"" help:"Run the check of the engine, for CI."`
	Help     helpCmd     `cmd:"" help:"Show the help of a command."`
	Engine   engineCmd   `cmd:"" hidden:"" help:"Reserved to expose builtin engines through the engine contract."`
}

const description = "Runs releases on top of a changelog engine, " +
	"which decides the version and the release notes. " +
	"frz asks it, keeps the answer, has it write only when nothing changed in between, " +
	"commits, and tags through the tag helper.\n" +
	"\n" +
	`Run "frz COMMAND --help" for the options and arguments of a command.`

// exitRequest unwinds the parser after kong printed help or version
// output. kong hands over the exit status in a callback that must not
// return, and only a panic keeps it from parsing on.
type exitRequest struct {
	status int
}

// newParser builds the parser of the grammar with the streams of the
// runtime. Commands get the context and the runtime as arguments of Run.
func newParser(ctx context.Context, grammar *commandLine, rt *runtime) (*kong.Kong, error) {
	return kong.New(grammar,
		kong.Name("frz"),
		kong.Description(description),
		konghelp.Help(),
		kong.Writers(rt.Stdout, rt.Stderr),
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

	var grammar commandLine

	parser, err := newParser(ctx, &grammar, rt)
	if err != nil {
		return report(rt, err)
	}

	if len(args) == 0 {
		return report(rt, cli.Usagef("missing command"))
	}

	kctx, err := parser.Parse(args)
	if err != nil {
		rt.Command = parsedCommand(err)

		return report(rt, parseFailure(err))
	}

	rt.Directory = grammar.Directory
	rt.Command = commandOf(kctx)
	rt.json = grammar.JSON
	rt.verbose = grammar.Verbose

	return report(rt, kctx.Run())
}

// commandOf names the command that the parser selected, or nothing before
// it selected one.
func commandOf(kctx *kong.Context) string {
	name := ""
	for _, path := range kctx.Path {
		if path.Command != nil {
			name = path.Command.Name
		}
	}

	return name
}

// parsedCommand names the command that the parser selected before it
// failed, if any.
func parsedCommand(err error) string {
	parseError, ok := errors.AsType[*kong.ParseError](err)
	if !ok || parseError.Context == nil {
		return ""
	}

	return commandOf(parseError.Context)
}

// parseFailure is the error to report for a command line that the parser
// rejected. The parser puts the path of a command in front of the error of
// its Validate method, which the component of the message names already,
// so such an error is reported as the method returned it.
func parseFailure(err error) error {
	if fromValidate, ok := errors.AsType[*cli.UsageError](err); ok {
		return fromValidate
	}

	return &cli.UsageError{Err: err}
}

// report prints an error on stderr and returns the exit status: 0 without
// an error, and the status that exitStatus picks otherwise.
func report(rt *runtime, err error) int {
	return rt.Report(err, explainer)
}

// helpCmd shows the help of a command, as "frz COMMAND --help" does.
type helpCmd struct {
	Command []string `arg:"" optional:"" help:"The command to show the help of."`
}

func (c *helpCmd) Run(ctx context.Context, rt *runtime) error {
	var grammar commandLine

	parser, err := newParser(ctx, &grammar, rt)
	if err != nil {
		return err
	}

	_, err = parser.Parse(append(c.Command, "--help"))

	return err
}
