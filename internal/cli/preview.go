package cli

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"prompt2site/internal/release"
	"prompt2site/internal/scaffold"
	"prompt2site/internal/server"
)

// cmdPreview implementa `prompt2site preview <carpeta> [--max-file-size N] [--allow-secrets] [--json]` (MC-3).
// Sirve en un puerto libre de 127.0.0.1 la release exacta que se publicaría,
// con las mismas cabeceras y exclusiones, sin abrir túnel ni tocar sitios publicados.
func (c *ctx) cmdPreview(args []string) int {
	var (
		maxFileSize  int64
		allowSecrets bool
	)
	fs := c.newFlagSet("preview")
	fs.Int64Var(&maxFileSize, "max-file-size", 0, "tamaño máximo de archivo en bytes (0 = 64 MiB)")
	fs.BoolVar(&allowSecrets, "allow-secrets", false, "previsualizar aunque el escáner encuentre secretos")

	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		return c.fail("invalid_args", "prompt2site preview: se espera exactamente una carpeta")
	}

	folder := fs.Arg(0)
	abs, err := filepath.Abs(folder)
	if err != nil {
		return c.fail("preview_error", "prompt2site preview: %v", err)
	}
	siteDir := filepath.Join(abs, "site")
	if fi, err := os.Stat(siteDir); err != nil || !fi.IsDir() {
		if _, scErr := scaffold.Run(scaffold.Options{SourceDir: abs, MaxFileSize: maxFileSize}); scErr != nil {
			return c.fail("scaffold_error", "prompt2site preview: no existe %s y falló el scaffold automático (%v)", siteDir, scErr)
		}
	}
	serverCfg, err := loadSiteConfig(siteDir)
	if err != nil {
		return c.fail("invalid_config", "prompt2site preview: %v", err)
	}

	tmpDir, err := os.MkdirTemp("", "prompt2site-preview-*")
	if err != nil {
		return c.fail("preview_error", "prompt2site preview: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	sum, err := release.StagePreview(siteDir, tmpDir, release.Options{
		MaxFileSize:  maxFileSize,
		AllowSecrets: allowSecrets,
	})
	if err != nil {
		if se, ok := err.(*release.SecretsError); ok {
			c.printSecrets(se)
			return ExitError
		}
		return c.fail("preview_error", "prompt2site preview: %v", err)
	}

	srv, err := server.New(server.Options{
		Root:       tmpDir,
		Addr:       "127.0.0.1:0",
		SiteConfig: serverCfg,
	})
	if err != nil {
		return c.fail("preview_error", "prompt2site preview: %v", err)
	}
	if err := srv.Listen(); err != nil {
		return c.fail("preview_error", "prompt2site preview: %v", err)
	}

	url := "http://" + srv.Addr()
	if c.json {
		_ = c.outputJSON(map[string]any{
			"url":        url,
			"folder":     abs,
			"files":      sum.Files,
			"bytes":      sum.Bytes,
			"excluded":   sum.Excluded,
			"unreviewed": sum.Unreviewed,
			"warnings":   sum.Warnings,
		})
	} else {
		fmt.Fprintf(c.out, "Vista previa local: %s\n", url)
		fmt.Fprintf(c.out, "Archivos: %d (%d bytes)\n", sum.Files, sum.Bytes)
		fmt.Fprintln(c.out, "Sin túnel ni cambios en sitios publicados. Presioná Ctrl+C para detener.")
	}

	serveErr := make(chan error, 1)
	go func() {
		err := srv.Serve()
		if err != nil && err != http.ErrServerClosed {
			serveErr <- err
			return
		}
		serveErr <- nil
	}()

	select {
	case <-c.runCtx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = srv.Shutdown(shutCtx)
		cancel()
		<-serveErr
		return ExitOK
	case err := <-serveErr:
		if err != nil {
			return c.fail("preview_error", "prompt2site preview: %v", err)
		}
		return ExitOK
	}
}
