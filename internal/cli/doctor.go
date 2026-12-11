package cli

import (
	"fmt"

	"prompt2site/internal/doctor"
)

// Inyectables para tests sin red.
var (
	doctorRunFunc = doctor.Run
	doctorFixFunc = doctor.Fix
)

// cmdDoctor implementa `prompt2site doctor [--fix] [--json] [--json-stream]`.
func (c *ctx) cmdDoctor(args []string) int {
	var (
		fix        bool
		jsonStream bool
	)
	fs := c.newFlagSet("doctor")
	fs.BoolVar(&fix, "fix", false, "descarga cloudflared si falta")
	fs.BoolVar(&jsonStream, "json-stream", false, "emitir eventos de progreso en formato NDJSON (un evento por línea)")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}

	if jsonStream {
		c.emitStream("check", "started", "Revisando requisitos del entorno", nil, nil)
	}
	checks := doctorRunFunc()
	if jsonStream {
		c.emitStream("check", "ok", "Revisión inicial completada", map[string]any{"checks": checks}, nil)
	}

	if fix {
		if jsonStream {
			c.emitStream("fix", "started", "Verificando o descargando cloudflared", nil, nil)
		}
		ch, err := doctorFixFunc()
		if err == nil {
			if jsonStream {
				c.emitStream("fix", "ok", "cloudflared listo: "+ch.Detail, map[string]any{"check": ch}, nil)
			}
			checks = doctorRunFunc()
		} else {
			if jsonStream {
				c.emitStream("fix", "error", "No se pudo reparar cloudflared: "+err.Error(), nil, &cliErrorBody{
					Code:    "doctor_fix_failed",
					Message: err.Error(),
				})
			} else if !c.json {
				fmt.Fprintf(c.errOut, "prompt2site doctor --fix: %v\n", err)
			}
		}
	}

	allOK := true
	for _, ch := range checks {
		if ch.Status == "error" {
			allOK = false
		}
	}

	if jsonStream {
		status := "ok"
		msg := "Todos los requisitos están en orden"
		var errBody *cliErrorBody
		if !allOK {
			status = "error"
			msg = "Faltan requisitos obligatorios"
			errBody = &cliErrorBody{Code: "doctor_failed", Message: msg}
		}
		c.emitStream("verify", status, msg, map[string]any{"checks": checks, "ok": allOK}, errBody)
		if !allOK {
			return ExitError
		}
		return ExitOK
	}

	if c.json {
		payload := map[string]any{"checks": checks, "ok": allOK}
		if !allOK {
			payload["error"] = cliErrorBody{
				Code:    "doctor_failed",
				Message: "faltan requisitos; probá `prompt2site doctor --fix`",
			}
		}
		_ = c.outputJSON(payload)
	} else {
		for _, ch := range checks {
			icon := "ok"
			switch ch.Status {
			case "warn":
				icon = "aviso"
			case "error":
				icon = "FALTA"
			}
			line := fmt.Sprintf("[%s] %s", icon, ch.Name)
			if ch.Detail != "" {
				line += ": " + ch.Detail
			}
			fmt.Fprintln(c.out, line)
		}
		if !allOK && !fix {
			fmt.Fprintln(c.errOut, "prompt2site doctor: faltan requisitos; probá `prompt2site doctor --fix`.")
		}
	}
	if !allOK {
		return ExitError
	}
	return ExitOK
}
