package cli

import (
	"fmt"
)

// cmdStop implementa `prompt2site stop <sitio>` y `prompt2site stop --all`.
func (c *ctx) cmdStop(args []string) int {
	all := false
	fs := c.newFlagSet("stop")
	fs.BoolVar(&all, "all", false, "detener todos los sitios")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	name := ""
	if fs.NArg() > 0 {
		name = fs.Arg(0)
	}
	if !all && name == "" {
		return c.fail("invalid_args", "prompt2site stop: se espera un sitio o --all")
	}
	client, err := c.ensureDaemon()
	if err != nil {
		return c.fail("daemon_error", "prompt2site stop: %v", err)
	}
	var resp struct {
		Stopped []string `json:"stopped"`
	}
	if _, err := client.do("POST", "/stop", map[string]any{"name": name, "all": all}, &resp); err != nil {
		return c.fail("daemon_error", "prompt2site stop: %v", err)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{
			"stopped": resp.Stopped,
		})
		return ExitOK
	}
	for _, n := range resp.Stopped {
		fmt.Fprintf(c.out, "Detenido: %s\n", n)
	}
	return ExitOK
}
