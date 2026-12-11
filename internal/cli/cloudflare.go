package cli

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"prompt2site/internal/cloudflare"
	"prompt2site/internal/secrets"
)

// cloudflareAPIBaseURL permite inyectar un servidor de pruebas en tests de CLI.
var cloudflareAPIBaseURL = cloudflare.DefaultAPIBaseURL

// verifyNamedHook permite simular la verificación de dominio propio en tests.
var verifyNamedHook = cloudflare.VerifyNamed

// cmdCloudflare implementa `prompt2site cloudflare guide|validate-token|verify|create-tunnel|cleanup-tunnel`
// para CS-3, CS-4 y CS-6.
func (c *ctx) cmdCloudflare(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		if c.json && len(args) == 0 {
			return c.fail("invalid_args", "prompt2site cloudflare: indicá guide, validate-token, verify, create-tunnel o cleanup-tunnel")
		}
		fmt.Fprintln(c.out, `Uso:
  prompt2site cloudflare guide [--hostname H] [--port P] [--json]
  prompt2site cloudflare validate-token (--token-file F | --token-stdin) [--json]
  prompt2site cloudflare verify --public-url URL [--port P] [--site S] [--json]
  prompt2site cloudflare create-tunnel --account-id A --zone-id Z --name N --hostname H --port P (--token-file F | --token-stdin) [--yes] [--json]
  prompt2site cloudflare cleanup-tunnel --account-id A [--tunnel-id T] [--zone-id Z] [--dns-record-id D] (--token-file F | --token-stdin) [--yes] [--json]`)
		if len(args) == 0 {
			return ExitError
		}
		return ExitOK
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "guide":
		return c.cmdCloudflareGuide(rest)
	case "validate-token":
		return c.cmdCloudflareValidateToken(rest)
	case "verify":
		return c.cmdCloudflareVerify(rest)
	case "create-tunnel":
		return c.cmdCloudflareCreateTunnel(rest)
	case "cleanup-tunnel":
		return c.cmdCloudflareCleanupTunnel(rest)
	default:
		return c.fail("invalid_args", "prompt2site cloudflare: subcomando desconocido %q", sub)
	}
}

func (c *ctx) cmdCloudflareGuide(args []string) int {
	var (
		hostname string
		port     int
	)
	fs := c.newFlagSet("cloudflare guide")
	fs.StringVar(&hostname, "hostname", "", "dominio o subdominio deseado (ej. app.tudominio.com)")
	fs.IntVar(&port, "port", 8080, "puerto local fijo en 127.0.0.1")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	guide := cloudflare.TunnelGuide(hostname, port)
	if c.json {
		_ = c.outputJSON(map[string]any{"guide": guide})
		return ExitOK
	}
	fmt.Fprintf(c.out, "Guía de Cloudflare Named Tunnel (%s)\n", guide.DocRef)
	fmt.Fprintf(c.out, "Importante: %s\n\n", guide.Warning)
	for _, s := range guide.Steps {
		fmt.Fprintf(c.out, "%d. %s\n   %s\n", s.Number, s.Title, s.Detail)
	}
	if guide.Mapping != nil {
		fmt.Fprintf(c.out, "\nMapeo exacto en Public Hostnames:\n  Hostname:     %s\n  Service Type: %s\n  URL:          %s\n",
			guide.Mapping.Hostname, guide.Mapping.ServiceType, guide.Mapping.PanelTarget)
	}
	return ExitOK
}

func (c *ctx) cmdCloudflareValidateToken(args []string) int {
	var (
		tokenFile  string
		tokenStdin bool
	)
	fs := c.newFlagSet("cloudflare validate-token")
	fs.StringVar(&tokenFile, "token-file", "", "archivo que contiene el token del túnel")
	fs.BoolVar(&tokenStdin, "token-stdin", false, "leer el token del túnel desde stdin")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	if (tokenFile == "" && !tokenStdin) || (tokenFile != "" && tokenStdin) {
		return c.fail("invalid_args", "indicá --token-file o --token-stdin (nunca pases tokens por argumento)")
	}
	tok, err := c.readSecretFromSource(tokenFile, tokenStdin)
	if err != nil {
		return c.fail("invalid_args", "%v", err)
	}
	res := cloudflare.ValidateTunnelToken(tok)
	if c.json {
		_ = c.outputJSON(map[string]any{"validation": res})
		if !res.Valid {
			return ExitError
		}
		return ExitOK
	}
	if !res.Valid {
		fmt.Fprintf(c.errOut, "Token inválido: %s\n", res.Error)
		return ExitError
	}
	fmt.Fprintf(c.out, "Token de túnel Cloudflare válido (tunnelId: %s).\n", res.TunnelID)
	return ExitOK
}

func (c *ctx) cmdCloudflareVerify(args []string) int {
	var (
		publicURL string
		port      int
		siteName  string
	)
	fs := c.newFlagSet("cloudflare verify")
	fs.StringVar(&publicURL, "public-url", "", "URL pública a verificar (https://...)")
	fs.IntVar(&port, "port", 0, "puerto local del sitio")
	fs.StringVar(&siteName, "site", "", "nombre del sitio en el demonio (opcional, para revisar logs del túnel)")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	var tunnelLogs []string
	if siteName != "" {
		if client, err := c.ensureDaemon(); err == nil {
			var resp struct {
				Events []struct {
					Msg string `json:"msg"`
				} `json:"events"`
			}
			if _, err := client.do(http.MethodGet, "/logs?name="+url.QueryEscape(siteName), nil, &resp); err == nil {
				for _, ev := range resp.Events {
					tunnelLogs = append(tunnelLogs, ev.Msg)
				}
			}
		}
	}
	if publicURL == "" {
		return c.fail("invalid_args", "prompt2site cloudflare verify: --public-url es obligatorio")
	}
	res := verifyNamedHook(c.runCtx, cloudflare.VerifyOptions{
		PublicURL:  publicURL,
		LocalPort:  port,
		TunnelLogs: tunnelLogs,
	})
	if c.json {
		_ = c.outputJSON(map[string]any{"verification": res})
		if !res.OK {
			return ExitError
		}
		return ExitOK
	}
	if res.OK {
		fmt.Fprintf(c.out, "OK: %s\n", res.Message)
		return ExitOK
	}
	fmt.Fprintf(c.errOut, "Falla (%s): %s\n", res.Cause, res.Message)
	if res.NextStep != "" {
		fmt.Fprintf(c.errOut, "Siguiente paso: %s\n", res.NextStep)
	}
	return ExitError
}

func (c *ctx) cmdCloudflareCreateTunnel(args []string) int {
	var (
		accountID  string
		zoneID     string
		tunnelName string
		hostname   string
		port       int
		siteName   string
		tokenFile  string
		tokenStdin bool
		yes        bool
	)
	fs := c.newFlagSet("cloudflare create-tunnel")
	fs.StringVar(&accountID, "account-id", "", "ID de cuenta de Cloudflare")
	fs.StringVar(&zoneID, "zone-id", "", "ID de la zona DNS en Cloudflare")
	fs.StringVar(&tunnelName, "name", "", "nombre del túnel a crear")
	fs.StringVar(&hostname, "hostname", "", "dominio o subdominio público (ej. app.tudominio.com)")
	fs.IntVar(&port, "port", 8080, "puerto local fijo en 127.0.0.1")
	fs.StringVar(&siteName, "site", "", "nombre del sitio para guardar el token del túnel en el almacén seguro")
	fs.StringVar(&tokenFile, "token-file", "", "archivo con el API Token acotado (Cloudflare Tunnel:Edit y Zone DNS:Edit)")
	fs.BoolVar(&tokenStdin, "token-stdin", false, "leer el API Token acotado desde stdin")
	fs.BoolVar(&yes, "yes", false, "confirmar la creación de recursos en Cloudflare")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	req := cloudflare.TunnelCreateRequest{
		AccountID:  accountID,
		ZoneID:     zoneID,
		TunnelName: tunnelName,
		Hostname:   hostname,
		Port:       port,
	}
	plan, err := cloudflare.PlanTunnelCreation(req)
	if err != nil {
		return c.fail("invalid_args", "prompt2site cloudflare create-tunnel: %v", err)
	}
	if !yes {
		if c.json {
			_ = c.outputJSON(map[string]any{"plan": plan, "requiresConfirmation": true})
			return ExitNeedConfirm
		}
		fmt.Fprintln(c.out, "Plan de creación en Cloudflare (requiere confirmación con --yes):")
		for i, act := range plan.Actions {
			fmt.Fprintf(c.out, "  %d. %s\n", i+1, act)
		}
		fmt.Fprintf(c.out, "Permisos mínimos requeridos en el API Token:\n  - %s\n", strings.Join(plan.RequiredPermissions, "\n  - "))
		fmt.Fprintln(c.errOut, "prompt2site cloudflare create-tunnel: ejecutá con --yes para crear estos recursos (código 2).")
		return ExitNeedConfirm
	}
	if (tokenFile == "" && !tokenStdin) || (tokenFile != "" && tokenStdin) {
		return c.fail("invalid_args", "indicá --token-file o --token-stdin con el API Token acotado")
	}
	apiToken, err := c.readSecretFromSource(tokenFile, tokenStdin)
	if err != nil {
		return c.fail("invalid_args", "%v", err)
	}
	cf := cloudflare.NewClient()
	cf.BaseURL = cloudflareAPIBaseURL
	res, err := cf.CreateTunnelWithRoute(c.runCtx, apiToken, req)
	if err != nil {
		if c.json {
			_ = c.outputJSON(map[string]any{
				"error":            cliErrorBody{Code: "cloudflare_api_error", Message: err.Error()},
				"createdResources": res.Resources,
			})
			return ExitError
		}
		fmt.Fprintf(c.errOut, "Error creando túnel en Cloudflare: %v\n", err)
		if res.Resources.TunnelID != "" || res.Resources.DNSRecordID != "" {
			fmt.Fprintf(c.errOut, "Recursos ya creados que podés borrar con `prompt2site cloudflare cleanup-tunnel`:\n")
			if res.Resources.TunnelID != "" {
				fmt.Fprintf(c.errOut, "  - Tunnel ID: %s\n", res.Resources.TunnelID)
			}
			if res.Resources.DNSRecordID != "" {
				fmt.Fprintf(c.errOut, "  - DNS Record ID: %s\n", res.Resources.DNSRecordID)
			}
		}
		return ExitError
	}

	savedKey := ""
	if siteName != "" && res.TunnelToken != "" {
		store, _, _, sErr := c.openSecretsAndState()
		if sErr == nil {
			key := secrets.NamedTokenKey(siteName)
			if err := store.Set(key, "cloudflare-named-tunnel", res.TunnelToken); err == nil {
				savedKey = key
			}
		}
	}
	if c.json {
		_ = c.outputJSON(map[string]any{
			"resources": res.Resources,
			"mapping":   res.Mapping,
			"savedKey":  savedKey,
		})
		return ExitOK
	}
	fmt.Fprintf(c.out, "Túnel %q creado (%s) y enrutado a %s (%s).\n",
		res.Resources.TunnelName, res.Resources.TunnelID, res.Mapping.PublicURL, res.Mapping.ServiceURL)
	if savedKey != "" {
		fmt.Fprintf(c.out, "Token del túnel guardado de forma segura como %q.\n", savedKey)
	}
	return ExitOK
}

func (c *ctx) cmdCloudflareCleanupTunnel(args []string) int {
	var (
		accountID   string
		zoneID      string
		tunnelID    string
		dnsRecordID string
		tokenFile   string
		tokenStdin  bool
		yes         bool
	)
	fs := c.newFlagSet("cloudflare cleanup-tunnel")
	fs.StringVar(&accountID, "account-id", "", "ID de cuenta de Cloudflare")
	fs.StringVar(&zoneID, "zone-id", "", "ID de zona DNS en Cloudflare")
	fs.StringVar(&tunnelID, "tunnel-id", "", "ID del túnel a eliminar")
	fs.StringVar(&dnsRecordID, "dns-record-id", "", "ID del registro DNS a eliminar")
	fs.StringVar(&tokenFile, "token-file", "", "archivo con el API Token acotado")
	fs.BoolVar(&tokenStdin, "token-stdin", false, "leer el API Token desde stdin")
	fs.BoolVar(&yes, "yes", false, "confirmar la eliminación en Cloudflare")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	if tunnelID == "" && dnsRecordID == "" {
		return c.fail("invalid_args", "indicá --tunnel-id y/o --dns-record-id para limpiar")
	}
	res := cloudflare.CreatedResources{
		AccountID:   accountID,
		ZoneID:      zoneID,
		TunnelID:    tunnelID,
		DNSRecordID: dnsRecordID,
	}
	if !yes {
		if c.json {
			_ = c.outputJSON(map[string]any{"requiresConfirmation": true, "resources": res})
			return ExitNeedConfirm
		}
		fmt.Fprintf(c.out, "Se eliminarán en Cloudflare: tunnelId=%q dnsRecordId=%q.\n", tunnelID, dnsRecordID)
		fmt.Fprintln(c.errOut, "Volvé a ejecutar con --yes para confirmar (código 2).")
		return ExitNeedConfirm
	}
	if (tokenFile == "" && !tokenStdin) || (tokenFile != "" && tokenStdin) {
		return c.fail("invalid_args", "indicá --token-file o --token-stdin")
	}
	apiToken, err := c.readSecretFromSource(tokenFile, tokenStdin)
	if err != nil {
		return c.fail("invalid_args", "%v", err)
	}
	cf := cloudflare.NewClient()
	cf.BaseURL = cloudflareAPIBaseURL
	clean := cf.CleanupResources(c.runCtx, apiToken, res)
	if c.json {
		_ = c.outputJSON(map[string]any{"cleanup": clean})
		if len(clean.Errors) > 0 {
			return ExitError
		}
		return ExitOK
	}
	fmt.Fprintf(c.out, "Limpieza completada (túnel borrado=%v, DNS borrado=%v).\n", clean.DeletedTunnel, clean.DeletedDNSRecord)
	if len(clean.Errors) > 0 {
		fmt.Fprintf(c.errOut, "Errores durante la limpieza: %s\n", strings.Join(clean.Errors, "; "))
		return ExitError
	}
	return ExitOK
}
