// Command mujina makes a small copy of a Postgres database, with nobody in it.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/Joaopedroaquino/mujina/internal/cli"
)

func main() { os.Exit(run()) }

func run() int {
	// The first Ctrl-C deletes what was made so far. A second one does not wait.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop)
	return cli.Run(ctx, os.Args[1:], cli.Terminal(os.Stdout, os.Stderr, os.Getenv))
}
