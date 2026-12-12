// Command click2site publishes a folder from your own computer as a website.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"click2site/internal/cli"
)

func main() {
	if len(os.Args) > 0 {
		base := strings.ToLower(strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe"))
		if base == "prompt2site" {
			fmt.Fprintln(os.Stderr, "Aviso: el binario «prompt2site» está en transición y pasó a llamarse «click2site». Usá «click2site» en su lugar.")
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(cli.RunWithContext(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
