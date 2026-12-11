package cli

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"prompt2site/internal/mcp"
)

// cmdMCPServe implementa `click2site mcp-serve`.
func (c *ctx) cmdMCPServe(args []string) int {
	fs := c.newFlagSet("mcp-serve")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return ExitOK
		}
		return ExitError
	}

	in := c.in
	if in == nil {
		in = os.Stdin
	}

	srv := mcp.New(in, c.out, c.errOut)

	srv.PublishFunc = func(p mcp.PublishSiteParams) (any, error) {
		client, err := c.ensureDaemon()
		if err != nil {
			return nil, err
		}
		abs, err := filepath.Abs(p.Path)
		if err != nil {
			return nil, err
		}
		siteDir := filepath.Join(abs, "site")
		name := p.Name
		if name == "" {
			name = sanitizeName(filepath.Base(abs))
		}
		opts := publishOpts{mode: p.Mode}
		req := map[string]any{
			"name":    name,
			"folder":  abs,
			"siteDir": siteDir,
			"mode":    p.Mode,
			"modes":   opts.fallbackModes(),
		}
		var resp publishResp
		if _, err := client.do(http.MethodPost, "/publish", req, &resp); err != nil {
			return nil, err
		}
		pubURL := c.waitPublicURL(client, name)
		return map[string]any{
			"published": true,
			"site":      resp.Site,
			"mode":      resp.Mode,
			"localUrl":  resp.LocalURL,
			"publicUrl": pubURL,
		}, nil
	}

	srv.StatusFunc = func() (any, error) {
		client, err := c.ensureDaemon()
		if err != nil {
			return nil, err
		}
		var st statusResp
		if _, err := client.do(http.MethodGet, "/status", nil, &st); err != nil {
			return nil, err
		}
		return st, nil
	}

	srv.StopFunc = func(p mcp.StopSiteParams) (any, error) {
		client, err := c.ensureDaemon()
		if err != nil {
			return nil, err
		}
		var resp struct {
			Stopped []string `json:"stopped"`
		}
		if _, err := client.do(http.MethodPost, "/stop", map[string]any{"name": p.Name, "all": p.All}, &resp); err != nil {
			return nil, err
		}
		return resp, nil
	}

	runCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := srv.Run(runCtx); err != nil && runCtx.Err() == nil {
		fmt.Fprintf(c.errOut, "click2site mcp-serve: %v\n", err)
		return ExitError
	}
	return ExitOK
}
