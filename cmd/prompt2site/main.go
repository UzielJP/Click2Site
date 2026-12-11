// Command prompt2site publishes a folder from your own computer as a website.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"prompt2site/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(cli.RunWithContext(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
