package cli

import (
	"fmt"
)

// cmdStatus implementa `prompt2site status`.
func (c *ctx) cmdStatus(args []string) int {
	fs := c.newFlagSet("status")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	client, err := c.ensureDaemon()
	if err != nil {
		return c.fail("daemon_error", "prompt2site status: %v", err)
	}
	var st statusResp
	if _, err := client.do("GET", "/status", nil, &st); err != nil {
		return c.fail("daemon_error", "prompt2site status: %v", err)
	}
	autostartEnabled, _ := newAutostartManager().Status()

	if c.json {
		_ = c.outputJSON(map[string]any{
			"sites":     st.Sites,
			"autostart": autostartEnabled,
		})
		return ExitOK
	}
	if len(st.Sites) == 0 {
		fmt.Fprintln(c.out, "No hay sitios publicados.")
	} else {
		fmt.Fprintf(c.out, "%-16s %-8s %-7s %-42s %s\n", "SITIO", "MODO", "PUERTO", "URL", "ESTADO")
		for _, s := range st.Sites {
			estado := s.Status
			if s.Status == "running" && s.PublicURL != "" {
				if s.Healthy {
					estado = "online"
				} else {
					estado = "recuperando"
				}
			}
			fmt.Fprintf(c.out, "%-16s %-8s %-7d %-42s %s\n", s.Name, s.Mode, s.Port, s.PublicURL, estado)
		}
	}
	if autostartEnabled {
		fmt.Fprintln(c.out, "Inicio automático: activo (para desactivarlo: prompt2site autostart off)")
	} else {
		fmt.Fprintln(c.out, "Inicio automático: desactivado (para activarlo: prompt2site autostart on)")
	}
	return ExitOK
}
