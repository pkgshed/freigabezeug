package cli

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/lmittmann/tint"

	"github.com/pkgshed/freigabezeug/internal/config"
	"github.com/pkgshed/freigabezeug/internal/engine/contract"
	"github.com/pkgshed/freigabezeug/internal/git"
	"github.com/pkgshed/freigabezeug/internal/output"
	"github.com/pkgshed/freigabezeug/internal/process"
	"github.com/pkgshed/freigabezeug/internal/release"
	"github.com/pkgshed/freigabezeug/internal/taghelper"
)

// Stdio holds the streams of frz and what they are connected to.
type Stdio struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	// StdoutTerminal and StderrTerminal tell whether the streams are
	// terminals.
	StdoutTerminal bool
	StderrTerminal bool
	// NoColor turns colours off.
	NoColor bool
}

// OSStdio returns the streams of the process.
func OSStdio() Stdio {
	return Stdio{
		Stdin:          os.Stdin,
		Stdout:         os.Stdout,
		Stderr:         os.Stderr,
		StdoutTerminal: output.IsTerminal(os.Stdout),
		StderrTerminal: output.IsTerminal(os.Stderr),
		NoColor:        output.NoColor(),
	}
}

// App holds what every command needs: the global flags and the streams.
type App struct {
	globals Globals
	stdio   Stdio
	exec    process.Exec
}

func newApp(globals Globals, stdio Stdio) *App {
	return &App{
		globals: globals,
		stdio:   stdio,
		exec:    process.Exec{Logger: newLogger(globals, stdio)},
	}
}

// newLogger logs to stderr, at debug level with --verbose. Records carry no
// time, so that two runs log the same lines.
func newLogger(globals Globals, stdio Stdio) *slog.Logger {
	level := slog.LevelWarn
	if globals.Verbose {
		level = slog.LevelDebug
	}

	handler := tint.NewTextHandler(stdio.Stderr, &tint.Options{
		Level:   level,
		NoColor: !stdio.StderrTerminal || stdio.NoColor,
		ReplaceAttr: func(groups []string, attr slog.Attr) slog.Attr {
			if len(groups) == 0 && attr.Key == slog.TimeKey {
				return slog.Attr{}
			}

			return attr
		},
	})

	return slog.New(handler)
}

func (a *App) printer() output.Printer {
	return output.New(a.stdio.Stdout, output.Options{
		JSON:     a.globals.JSON,
		Terminal: a.stdio.StdoutTerminal,
		NoColor:  a.stdio.NoColor,
	})
}

// baseDir is the directory that frz runs as if it started in.
func (a *App) baseDir() (string, error) {
	dir := a.globals.Directory
	if dir == "" {
		dir = "."
	}

	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("resolve directory %q: %w", dir, err)
	}

	return abs, nil
}

// resolve resolves a path from the command line against the base
// directory, as if frz started there.
func (a *App) resolve(path string) (string, error) {
	if filepath.IsAbs(path) {
		return path, nil
	}

	base, err := a.baseDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(base, path), nil
}

// project loads the configuration and wires the engine, the repository,
// and the tag helper of the project.
func (a *App) project(ctx context.Context) (config.Config, release.Steps, error) {
	base, err := a.baseDir()
	if err != nil {
		return config.Config{}, release.Steps{}, err
	}

	cfg, err := config.Load(base)
	if err != nil {
		return config.Config{}, release.Steps{}, err
	}

	// Attached commands write to stderr, so that stdout keeps one value.
	attached := process.Stdio{Stdin: a.stdio.Stdin, Output: a.stdio.Stderr}

	repo, err := git.Open(ctx, cfg.Root, a.exec, attached)
	if err != nil {
		return config.Config{}, release.Steps{}, err
	}

	steps := release.Steps{
		Engine: contract.New(cfg.Engine.Command, cfg.Root, a.exec),
		Repo:   repo,
		Tagger: taghelper.Tagger{
			Helper: cfg.TagHelper,
			Root:   cfg.Root,
			Runner: a.exec,
			Stdio:  attached,
		},
	}

	return cfg, steps, nil
}
