package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"prompt2site/internal/daemon"
)

// cmdDaemon implementa `click2site daemon` (uso interno: proceso de larga
// vida; la CLI lo lanza sola cuando hace falta).
func (c *ctx) cmdDaemon(args []string) int {
	fs := c.newFlagSet("daemon")
	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		if err == flag.ErrHelp {
			return ExitOK
		}
		return ExitError
	}
	d, err := daemon.New(daemon.Options{})
	if err != nil {
		fmt.Fprintf(c.errOut, "click2site daemon: %v\n", err)
		return ExitError
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fmt.Fprintf(c.out, "click2site daemon iniciado (pid %d)\n", os.Getpid())
	if err := d.Run(ctx); err != nil {
		fmt.Fprintf(c.errOut, "click2site daemon: %v\n", err)
		return ExitError
	}
	return ExitOK
}
