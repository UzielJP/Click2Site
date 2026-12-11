package cli

import (
	"fmt"
	"net/http"
)

// cmdStart implementa `click2site start <sitio> [--json]`, volviendo a encender
// un sitio previamente publicado y apagado sin crear ni republicar uno nuevo.
func (c *ctx) cmdStart(args []string) int {
	fs := c.newFlagSet("start")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		return c.fail("invalid_args", "click2site start: se espera el nombre de un sitio")
	}
	name := fs.Arg(0)

	client, err := c.ensureDaemon()
	if err != nil {
		return c.fail("daemon_error", "click2site start: %v", err)
	}
	var resp struct {
		Site      string `json:"site"`
		Mode      string `json:"mode"`
		Status    string `json:"status"`
		LocalURL  string `json:"localUrl"`
		PublicURL string `json:"publicUrl"`
	}
	if _, err := client.do(http.MethodPost, "/start", map[string]any{"name": name}, &resp); err != nil {
		return c.fail("daemon_error", "click2site start: %v", err)
	}
	publicURL := resp.PublicURL
	if publicURL == "" {
		publicURL = c.waitPublicURL(client, name)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{
			"site":      resp.Site,
			"mode":      resp.Mode,
			"status":    "running",
			"localUrl":  resp.LocalURL,
			"publicUrl": publicURL,
		})
		return ExitOK
	}
	fmt.Fprintf(c.out, "Encendido: %s\n", resp.Site)
	fmt.Fprintf(c.out, "Local: %s\n", resp.LocalURL)
	if publicURL != "" {
		fmt.Fprintf(c.out, "Público: %s\n", publicURL)
	}
	return ExitOK
}
