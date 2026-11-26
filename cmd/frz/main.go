// Command frz runs releases on top of a changelog engine.
//
// The engine, such as wandelzeug, owns the change data and decides the next
// version and the release notes. frz asks the engine, keeps its answer, has
// it write the release only when nothing changed in between, commits, and
// tags through a configurable tag helper. It never works out a version on
// its own. The only files of the project that it writes are those of the
// replacements, which keep the version in other files in step, after the
// engine wrote the release.
//
// Each project keeps the configuration of frz in .changes/freigabezeug.yaml.
// A plan file carries the answer of the engine from "frz plan" to
// "frz prepare", so that a bot can prepare a release branch, and run
// "frz finalize" after the merge.
//
// Run "frz --help" for the command reference.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/pkgshed/freigabezeug/internal/prompts"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	rt := defaultRuntime()
	rt.asker = prompts.Terminal{}
	status := run(ctx, os.Args[1:], rt)
	stop()
	os.Exit(status)
}
