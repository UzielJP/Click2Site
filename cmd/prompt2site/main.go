// Command prompt2site es un alias de compatibilidad temporal hacia click2site (EX-1).
// Emite una advertencia por stderr (sin ensuciar stdout/--json) y delega al motor actual.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"click2site/internal/cli"
)

func main() {
	fmt.Fprintln(os.Stderr, "Aviso: el comando «prompt2site» pasó a llamarse «click2site» y se retirará en una versión futura. Usá «click2site» en su lugar.")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(cli.RunWithContext(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
