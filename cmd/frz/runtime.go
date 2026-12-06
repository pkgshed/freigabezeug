package main

import (
	"context"
	"log/slog"

	"github.com/lmittmann/tint"
	"github.com/pkgshed/grundzeug/cliapp"

	"github.com/pkgshed/freigabezeug/internal/config"
	"github.com/pkgshed/freigabezeug/internal/engines"
	"github.com/pkgshed/freigabezeug/internal/git"
	"github.com/pkgshed/freigabezeug/internal/hooks"
	"github.com/pkgshed/freigabezeug/internal/process"
	"github.com/pkgshed/freigabezeug/internal/release"
	"github.com/pkgshed/freigabezeug/internal/taghelper"
)

// runtime holds what commands take from the process: the runtime that the
// programs of pkgshed share, with the streams and the environment, and what
// only frz needs on top. Tests replace it.
type runtime struct {
	*cliapp.Runtime
	// asker asks the questions of setup.
	asker asker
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

// newRuntime builds the runtime of frz around a shared runtime. Messages
// also paint the commands of wlz and git that they quote. Without
// withAsker, setup finds no terminal to ask its questions on.
func newRuntime(shared *cliapp.Runtime, options ...runtimeOption) *runtime {
	shared.PaintedPrograms = []string{"wlz", "git"}
	rt := &runtime{Runtime: shared, asker: noTerminal{}}

	for _, option := range options {
		option(rt)
	}

	return rt
}

// defaultRuntime builds the runtime of the process, with its streams and
// its environment.
func defaultRuntime(options ...runtimeOption) *runtime {
	return newRuntime(cliapp.NewRuntime("frz"), options...)
}

// announceHook names a hook command on stderr right before it runs, so
// that the output that follows has an owner. stdout keeps its one value.
func (rt *runtime) announceHook(hook hooks.Hook, argv []string) {
	command := rt.ErrorPalette().Literal(process.Quote(argv))
	rt.Announce("hook "+string(hook)+":", command)
}

// logger logs to stderr, at debug level with --verbose. Records carry no
// time, so that two runs log the same lines.
func (rt *runtime) logger() *slog.Logger {
	level := slog.LevelWarn
	if rt.verbose {
		level = slog.LevelDebug
	}

	handler := tint.NewTextHandler(rt.Stderr, &tint.Options{
		Level:   level,
		NoColor: !rt.StderrPainter.Active(),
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
	base, err := rt.AbsoluteDirectory()
	if err != nil {
		return config.Config{}, release.Steps{}, err
	}

	cfg, err := config.Load(base)
	if err != nil {
		return config.Config{}, release.Steps{}, err
	}

	exec := process.Exec{Logger: rt.logger()}
	// Attached commands write to stderr, so that stdout keeps one value.
	attached := process.Stdio{Stdin: rt.Stdin, Output: rt.Stderr}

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
