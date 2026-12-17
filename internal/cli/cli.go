// Package cli implements the prompt2site command-line interface.
//
// Contract (PLAN.md, sección 4 y MC-1): todos los subcomandos aceptan --json
// con schemaVersion, devuelven errores estructurados en JSON y respetan los
// códigos de salida 0 (éxito), 1 (error) y 2 (requiere confirmación).
package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

// Version del binario CLI (inyectada vía ldflags en release).
var Version = "dev"

// Códigos de salida compartidos por todos los subcomandos.
const (
	ExitOK          = 0
	ExitError       = 1
	ExitNeedConfirm = 2
)

// ctx agrupa las opciones globales y los streams de salida.
type ctx struct {
	runCtx context.Context
	json   bool
	in     io.Reader
	out    io.Writer
	errOut io.Writer
}

// Run ejecuta la CLI leyendo de os.Stdin y devuelve el código de salida del proceso.
func Run(args []string, stdout, stderr io.Writer) int {
	return RunWithContext(context.Background(), args, os.Stdin, stdout, stderr)
}

// RunWithInput ejecuta la CLI con un stream stdin explícito (útil para --token-stdin y tests).
func RunWithInput(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return RunWithContext(context.Background(), args, stdin, stdout, stderr)
}

// RunWithContext ejecuta la CLI con contexto cancelable (útil para Ctrl+C en preview y tests).
func RunWithContext(runCtx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if runCtx == nil {
		runCtx = context.Background()
	}
	if stdin == nil {
		stdin = os.Stdin
	}
	c := &ctx{runCtx: runCtx, in: stdin, out: stdout, errOut: stderr}
	rest := args

	// --json global, aceptado antes del subcomando.
	if len(rest) > 0 && rest[0] == "--json" {
		c.json = true
		rest = rest[1:]
	}

	if len(rest) == 0 {
		if c.json {
			return c.fail("invalid_args", "click2site: falta el subcomando")
		}
		usage(stderr)
		return ExitError
	}

	cmd, cmdArgs := rest[0], rest[1:]
	// Detectar --json en los argumentos del subcomando antes de parsear flags
	// para que incluso un flag desconocido devuelva error JSON estructurado.
	for _, a := range cmdArgs {
		if a == "--" {
			break
		}
		if a == "--json" || a == "-json" || a == "--json=true" {
			c.json = true
			break
		}
	}

	switch cmd {
	case "publish":
		return c.cmdPublish(cmdArgs)
	case "preview":
		return c.cmdPreview(cmdArgs)
	case "explore":
		return c.cmdExplore(cmdArgs)
	case "inspect":
		return c.cmdInspect(cmdArgs)
	case "templates":
		return c.cmdTemplates(cmdArgs)
	case "scaffold":
		return c.cmdScaffold(cmdArgs)
	case "status":
		return c.cmdStatus(cmdArgs)
	case "logs":
		return c.cmdLogs(cmdArgs)
	case "start":
		return c.cmdStart(cmdArgs)
	case "rollback":
		return c.cmdRollback(cmdArgs)
	case "stop":
		return c.cmdStop(cmdArgs)
	case "autostart":
		return c.cmdAutostart(cmdArgs)
	case "connections":
		return c.cmdConnections(cmdArgs)
	case "provider":
		return c.cmdProvider(cmdArgs)
	case "cloudflare":
		return c.cmdCloudflare(cmdArgs)
	case "dns":
		return c.cmdDNS(cmdArgs)
	case "vps":
		return c.cmdVPS(cmdArgs)
	case "doctor":
		return c.cmdDoctor(cmdArgs)
	case "install-skill":
		return c.cmdInstallSkill(cmdArgs)
	case "mcp-serve":
		return c.cmdMCPServe(cmdArgs)
	case "daemon":
		return c.cmdDaemon(cmdArgs)
	case "help", "-h", "--help":
		usage(stdout)
		return ExitOK
	default:
		if c.json {
			return c.fail("unknown_command", "click2site: comando desconocido %q", cmd)
		}
		fmt.Fprintf(stderr, "click2site: comando desconocido %q\n", cmd)
		usage(stderr)
		return ExitError
	}
}

// newFlagSet crea un FlagSet de subcomando que ya acepta --json.
func (c *ctx) newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	if c.json {
		// En modo --json los errores de parseo se devuelven como JSON estructurado.
		fs.SetOutput(io.Discard)
	} else {
		fs.SetOutput(c.errOut)
	}
	fs.BoolVar(&c.json, "json", c.json, "salida JSON estable")
	return fs
}

// parseFlags parsea flags y convierte errores de parseo a formato JSON cuando
// --json está activo. Devuelve (ok, exitCode).
func (c *ctx) parseFlags(fs *flag.FlagSet, args []string) (bool, int) {
	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		if err == flag.ErrHelp {
			if c.json {
				fs.SetOutput(c.out)
				fs.Usage()
			}
			return false, ExitOK
		}
		if c.json {
			return false, c.fail("invalid_args", "click2site %s: %v", fs.Name(), err)
		}
		return false, ExitError
	}
	return true, ExitOK
}

// reorderArgs permite flags antes o después de los argumentos posicionales
// (el contrato de PLAN.md muestra los flags después de la carpeta; el
// paquete flag de Go detiene el parseo en el primer argumento posicional).
func reorderArgs(fs *flag.FlagSet, args []string) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			pos = append(pos, a)
			continue
		}
		name := strings.TrimLeft(a, "-")
		if eq := strings.IndexByte(name, '='); eq >= 0 {
			flags = append(flags, a)
			continue
		}
		if f := fs.Lookup(name); f != nil {
			flags = append(flags, a)
			if _, isBool := f.Value.(interface{ IsBoolFlag() bool }); isBool {
				continue
			}
			// El valor del flag viene en el siguiente argumento.
			if i+1 < len(args) {
				flags = append(flags, args[i+1])
				i++
			}
			continue
		}
		// Flag desconocido: que Parse dé el error estándar.
		flags = append(flags, a)
	}
	return append(flags, pos...)
}

func usage(w io.Writer) {
	fmt.Fprint(w, `Click2Site publica una carpeta de tu PC como sitio web.

Uso:
  click2site inspect <carpeta> [--json]     inspecciona y sugiere template
  click2site templates [--json]             lista las plantillas disponibles en el motor
  click2site scaffold <carpeta> [--template T] [--title ...] [--description ...] [--theme ...] [--update [--yes]] [--force] [--json]
  click2site preview <carpeta> [--json]     sirve vista previa local en 127.0.0.1 sin abrir túnel
  click2site explore <subcmd> [--json]      explorador y utilidades en lote nativas Go (list, search, hash, split, join, zip, unzip, strip-meta, qr)
  click2site publish <carpeta> [flags]      publica una carpeta (sin --yes: muestra el resumen y sale con código 2)
  click2site status [--json]                estado de todos los sitios y arranque automático
  click2site logs <sitio> [--json]          últimos eventos de un sitio
  click2site start <sitio> [--json]         vuelve a encender un sitio ya creado y apagado
  click2site rollback <sitio> [--release ID] [--yes] [--json]  vuelve a una release archivada conservando la URL
  click2site stop <sitio> | --all [--json]  detiene y apaga un sitio (sin borrarlo)
  click2site autostart on|off [--json]      registra o quita el inicio automático del demonio
  click2site connections <subcmd> [--json]  gestiona credenciales guardadas (list, save, delete, consent-file)
  click2site provider <subcmd> [--json]     hosting estático (list, guide, connect, oauth, deploys, rollback, capabilities)
  click2site cloudflare <subcmd> [--json]   guía, validación, verificación y túneles de Cloudflare
  click2site dns <subcmd> [--json]          instrucciones de registros, propagación y diagnóstico DNS
  click2site vps <subcmd> [--json]          despliegue en VPS propio con Caddy, HTTPS, rollback y auditoría
  click2site doctor [--fix] [--json] [--json-stream]  revisa requisitos; --fix descarga cloudflared
  click2site install-skill [--project <carpeta>]      copia las skills a los agentes detectados
  click2site mcp-serve                      servidor MCP (uso con agentes)
  click2site daemon                         uso interno: proceso de larga vida

Flags comunes:
  --json          salida JSON estable con schemaVersion
  --json-stream   eventos de progreso en tiempo real (publish y doctor --fix)
  --help          esta ayuda

Códigos de salida: 0 éxito, 1 error, 2 requiere confirmación.
`)
}
