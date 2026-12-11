package cli

import (
	"fmt"

	"prompt2site/internal/inspect"
)

// cmdInspect implementa `prompt2site inspect <carpeta> [--max-file-size N] [--json]`.
func (c *ctx) cmdInspect(args []string) int {
	var maxFileSize int64
	fs := c.newFlagSet("inspect")
	fs.Int64Var(&maxFileSize, "max-file-size", 0, "tamaño máximo de archivo en bytes (0 = 64 MiB)")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		return c.fail("invalid_args", "prompt2site inspect: se espera exactamente una carpeta")
	}

	dir := fs.Arg(0)
	res, err := inspect.InspectWithOptions(dir, inspect.Options{MaxFileSize: maxFileSize})
	if err != nil {
		return c.fail("inspect_error", "prompt2site inspect: %v", err)
	}

	if c.json {
		if err := c.outputJSON(res); err != nil {
			return c.fail("internal_error", "prompt2site inspect: %v", err)
		}
		return ExitOK
	}

	fmt.Fprintf(c.out, "Template sugerido: %s (confianza: %s)\n", res.SuggestedTemplate, res.Confidence)
	if res.Reason != "" {
		fmt.Fprintf(c.out, "Motivo: %s\n", res.Reason)
	}
	fmt.Fprintf(c.out, "Archivos: %d (%d bytes)\n", res.FileCount, res.TotalBytes)
	if len(res.Items) > 0 {
		fmt.Fprintln(c.out, "Elementos principales:")
		limit := len(res.Items)
		if limit > 10 {
			limit = 10
		}
		for i := 0; i < limit; i++ {
			it := res.Items[i]
			fmt.Fprintf(c.out, "  - [%s] %s (%s, %d bytes)\n", it.Type, it.RelPath, it.Name, it.Size)
		}
		if len(res.Items) > limit {
			fmt.Fprintf(c.out, "  ... y %d más\n", len(res.Items)-limit)
		}
	}
	for _, w := range res.Warnings {
		fmt.Fprintf(c.out, "Aviso: %s\n", w)
	}
	return ExitOK
}
