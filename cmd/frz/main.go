// Command frz runs releases on top of a changelog engine.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/pkgshed/freigabezeug/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := cli.Main(ctx, os.Args[1:], cli.OSStdio())
	stop()
	os.Exit(code)
}
