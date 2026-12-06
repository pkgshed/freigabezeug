package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/lmittmann/tint"

	"github.com/pkgshed/freigabezeug/internal/config"
	"github.com/pkgshed/freigabezeug/internal/engines"
	"github.com/pkgshed/freigabezeug/internal/git"
	"github.com/pkgshed/freigabezeug/internal/hooks"
	"github.com/pkgshed/freigabezeug/internal/process"
	"github.com/pkgshed/freigabezeug/internal/release"
	"github.com/pkgshed/freigabezeug/internal/taghelper"
	"github.com/pkgshed/freigabezeug/internal/terminal"
)

// runtime holds what commands take from the process: the streams, whether
// they are terminals, and the environment. Tests replace it.
type runtime struct {
	stdout io.Writer
	stderr io.Writer
	stdin  io.Reader
	// painter paints the text for stdout, and stderrPainter the text for
	// stderr. Each leaves the text plain when its stream is no terminal.
	painter       terminal.Painter
	stderrPainter terminal.Painter
	// stdoutIsTerminal reports whether stdout is a terminal, which gets
	// indented JSON even when NO_COLOR keeps the colours off.
	stdoutIsTerminal bool
	getenv           func(string) string
	// asker asks the questions of setup.
	asker asker
	// directory is the directory that -C names, or empty.
	directory string
	// json selects one JSON value on stdout instead of text.
	json bool
	// verbose logs each command that frz runs to stderr.
	verbose bool
}

// runtimeOption changes a runtime that defaultRuntime builds.
type runtimeOption func(*runtime)

// withAsker has setup ask its questions through asker, such as
// prompts.Terminal, which asks on the terminal of the process.
func withAsker(asker asker) runtimeOption {
	return func(rt *runtime) {
		rt.asker = asker
	}
}

// defaultRuntime builds the runtime of the process, with its streams and
// its environment. Without withAsker, setup finds no terminal to ask its
// questions on.
func defaultRuntime(options ...runtimeOption) *runtime {
	rt := &runtime{
		stdout:           os.Stdout,
		stderr:           os.Stderr,
		stdin:            os.Stdin,
		painter:          terminal.PainterFor(os.Stdout, os.Getenv),
		stderrPainter:    terminal.PainterFor(os.Stderr, os.Getenv),
		stdoutIsTerminal: terminal.IsTerminal(os.Stdout),
		getenv:           os.Getenv,
		asker:            noTerminal{},
	}

	for _, option := range options {
		option(rt)
	}

	return rt
}

func (rt *runtime) println(line string) {
	_, _ = fmt.Fprintln(rt.stdout, line)
}

// printLines prints each line on standard output.
func (rt *runtime) printLines(lines []string) {
	for _, line := range lines {
		rt.println(line)
	}
}

// messagePrefix starts each message of frz on stderr. The engine, git, the
// tag helper, and the hooks write to stderr too, so the prefix tells the
// messages of frz from theirs. wlz needs none, because it runs no other
// tool that writes there.
const messagePrefix = "frz: "

// note prints a note on stderr, such as why a command has nothing to do.
func (rt *runtime) note(message string) {
	paint := rt.errorPalette()
	_, _ = fmt.Fprintln(rt.stderr, messagePrefix+paint.noteLabel("note:")+" "+paint.commands(message))
}

// announceHook names a hook command on stderr right before it runs, so
// that the output that follows has an owner. stdout keeps its one value.
func (rt *runtime) announceHook(hook hooks.Hook, argv []string) {
	paint := rt.errorPalette()
	label := paint.noteLabel("hook " + string(hook) + ":")
	_, _ = fmt.Fprintln(rt.stderr, messagePrefix+label+" "+paint.literal(process.Quote(argv)))
}

// workingDirectory is the directory that -C names, or the current one.
func (rt *runtime) workingDirectory() string {
	if rt.directory == "" {
		return "."
	}

	return rt.directory
}

// absoluteDirectory is the working directory as an absolute path.
func (rt *runtime) absoluteDirectory() (string, error) {
	dir := rt.workingDirectory()

	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("resolve directory %q: %w", dir, err)
	}

	return abs, nil
}

// resolve resolves a path from the command line against the working
// directory, as if frz started there.
func (rt *runtime) resolve(path string) (string, error) {
	if filepath.IsAbs(path) {
		return path, nil
	}

	base, err := rt.absoluteDirectory()
	if err != nil {
		return "", err
	}

	return filepath.Join(base, path), nil
}

// logger logs to stderr, at debug level with --verbose. Records carry no
// time, so that two runs log the same lines.
func (rt *runtime) logger() *slog.Logger {
	level := slog.LevelWarn
	if rt.verbose {
		level = slog.LevelDebug
	}

	handler := tint.NewTextHandler(rt.stderr, &tint.Options{
		Level:   level,
		NoColor: !rt.stderrPainter.Active(),
		ReplaceAttr: func(groups []string, attr slog.Attr) slog.Attr {
			if len(groups) == 0 && attr.Key == slog.TimeKey {
				return slog.Attr{}
			}

			return attr
		},
	})

	return slog.New(handler)
}

// openProject loads the configuration of the project at or above the
// working directory, and wires its engine, its repository, its tag helper,
// and its hooks.
func (rt *runtime) openProject(ctx context.Context) (config.Config, release.Steps, error) {
	base, err := rt.absoluteDirectory()
	if err != nil {
		return config.Config{}, release.Steps{}, err
	}

	cfg, err := config.Load(base)
	if err != nil {
		return config.Config{}, release.Steps{}, err
	}

	exec := process.Exec{Logger: rt.logger()}
	// Attached commands write to stderr, so that stdout keeps one value.
	attached := process.Stdio{Stdin: rt.stdin, Output: rt.stderr}

	repo, err := git.Open(ctx, cfg.Root, exec, attached)
	if err != nil {
		return config.Config{}, release.Steps{}, err
	}

	eng, err := engines.Open(cfg.Engine, cfg.Root, exec)
	if err != nil {
		return config.Config{}, release.Steps{}, err
	}

	steps := release.Steps{
		Root:         cfg.Root,
		Engine:       eng,
		Repo:         repo,
		Replacements: cfg.Replacements,
		Tagger: taghelper.Tagger{
			Helper: cfg.TagHelper,
			Root:   cfg.Root,
			Runner: exec,
			Stdio:  attached,
		},
		Hooks: hooks.Runner{
			Set:      cfg.Hooks,
			Root:     cfg.Root,
			Attacher: exec,
			Stdio:    attached,
			Announce: rt.announceHook,
		},
	}

	return cfg, steps, nil
}

// version is the version of freigabezeug. Release builds set it through
// the linker, and "go install" records it in the build information.
var version = ""

func programVersion() string {
	if version != "" {
		return version
	}

	info, ok := debug.ReadBuildInfo()
	if !ok || slices.Contains([]string{"", "(devel)"}, info.Main.Version) {
		return "dev"
	}

	return strings.TrimPrefix(info.Main.Version, "v")
}
