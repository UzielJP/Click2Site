// Command fischglas es el binario canónico de Fischglas (explorador universal de
// archivos, 21 visores offline, compartir carpetas por salas y publicación web).
// Mantiene `click2site` como alias totalmente compatible (Paso 8 / NOTAS.md).
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"click2site/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(cli.RunWithContext(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
