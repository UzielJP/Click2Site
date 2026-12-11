package cli

import (
	"fmt"
	"os"

	"prompt2site/internal/autostart"
)

// newAutostartManager permite inyectar un stub en tests.
var newAutostartManager = autostart.New

// cmdAutostart implementa `prompt2site autostart on|off`.
func (c *ctx) cmdAutostart(args []string) int {
	fs := c.newFlagSet("autostart")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		return c.fail("invalid_args", "prompt2site autostart: se espera on u off")
	}
	exe, err := os.Executable()
	if err != nil {
		return c.fail("autostart_error", "prompt2site autostart: %v", err)
	}
	switch fs.Arg(0) {
	case "on":
		if err := newAutostartManager().Install(exe); err != nil {
			return c.fail("autostart_error", "prompt2site autostart: %v", err)
		}
		if c.json {
			_ = c.outputJSON(map[string]any{"autostart": true})
		} else {
			fmt.Fprintln(c.out, "Inicio automático activado.")
		}
		return ExitOK
	case "off":
		if err := newAutostartManager().Remove(); err != nil {
			return c.fail("autostart_error", "prompt2site autostart: %v", err)
		}
		if c.json {
			_ = c.outputJSON(map[string]any{"autostart": false})
		} else {
			fmt.Fprintln(c.out, "Inicio automático desactivado.")
		}
		return ExitOK
	default:
		return c.fail("invalid_args", "prompt2site autostart: se espera on u off")
	}
}
