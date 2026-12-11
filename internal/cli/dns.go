package cli

import (
	"fmt"
	"strings"

	"prompt2site/internal/cloudflare"
	"prompt2site/internal/dns"
)

// cmdDNS implementa `prompt2site dns guide|check|diagnose|cf-create|cf-delete` (DN-1 a DN-4).
func (c *ctx) cmdDNS(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		if c.json && len(args) == 0 {
			return c.fail("invalid_args", "prompt2site dns: indicá guide, check, diagnose, cf-create o cf-delete")
		}
		fmt.Fprintln(c.out, `Uso:
  prompt2site dns guide --domain D [--ipv4 IP] [--ipv6 IP6] [--cname TARGET] [--json]
  prompt2site dns check --domain D --expected-ip IP [--resolver 1.1.1.1:53] [--allow-external] [--json]
  prompt2site dns diagnose --domain D [--expected-ipv4 IP] [--expected-ipv6 IP6] [--json]
  prompt2site dns cf-create --zone-id Z --type A|AAAA|CNAME --name N --content V [--proxied] (--token-file F | --token-stdin) [--yes] [--json]
  prompt2site dns cf-delete --zone-id Z --record-id ID (--token-file F | --token-stdin) [--yes] [--json]`)
		if len(args) == 0 {
			return ExitError
		}
		return ExitOK
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "guide":
		return c.cmdDNSGuide(rest)
	case "check":
		return c.cmdDNSCheck(rest)
	case "diagnose":
		return c.cmdDNSDiagnose(rest)
	case "cf-create":
		return c.cmdDNSCFCreate(rest)
	case "cf-delete":
		return c.cmdDNSCFDelete(rest)
	default:
		return c.fail("invalid_args", "prompt2site dns: subcomando desconocido %q", sub)
	}
}

func (c *ctx) cmdDNSGuide(args []string) int {
	var domain, ipv4, ipv6, cname string
	fs := c.newFlagSet("dns guide")
	fs.StringVar(&domain, "domain", "", "dominio o subdominio a configurar")
	fs.StringVar(&ipv4, "ipv4", "", "IPv4 del VPS")
	fs.StringVar(&ipv6, "ipv6", "", "IPv6 del VPS (opcional)")
	fs.StringVar(&cname, "cname", "", "destino CNAME (solo subdominios)")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	g, err := dns.BuildRecordInstructions(domain, ipv4, ipv6, cname)
	if err != nil {
		return c.fail("invalid_args", "prompt2site dns guide: %v", err)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{"guide": g})
		return ExitOK
	}
	fmt.Fprintf(c.out, "Registros DNS para %s:\n", g.Domain)
	for _, r := range g.Records {
		fmt.Fprintf(c.out, "  Tipo: %-5s  Nombre: %-10s  Valor: %s  (TTL: %s)\n", r.Type, r.Name, r.Value, r.TTL)
	}
	fmt.Fprintf(c.out, "\nNota sobre Cloudflare:\n%s\n", g.CloudflareProxyTip)
	return ExitOK
}

func (c *ctx) cmdDNSCheck(args []string) int {
	var (
		domain        string
		expectedIPs   string
		resolver      string
		allowExternal bool
	)
	fs := c.newFlagSet("dns check")
	fs.StringVar(&domain, "domain", "", "dominio a comprobar")
	fs.StringVar(&expectedIPs, "expected-ip", "", "IP(s) esperada(s), separadas por coma")
	fs.StringVar(&resolver, "resolver", dns.DefaultPublicResolver, "resolver público opcional (ej. 1.1.1.1:53)")
	fs.BoolVar(&allowExternal, "allow-external", false, "permitir consulta DNS externa al resolver público")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	var ips []string
	for _, p := range strings.Split(expectedIPs, ",") {
		if t := strings.TrimSpace(p); t != "" {
			ips = append(ips, t)
		}
	}
	res, err := dns.CheckPropagation(c.runCtx, dns.PropagationOptions{
		Domain:         domain,
		ExpectedIPs:    ips,
		PublicResolver: resolver,
		AllowExternal:  allowExternal,
	})
	if err != nil {
		return c.fail("invalid_args", "prompt2site dns check: %v", err)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{"propagation": res})
		if res.Status != dns.StatusOK {
			return ExitError
		}
		return ExitOK
	}
	fmt.Fprintf(c.out, "Estado: %s — %s\n", res.Status, res.Message)
	fmt.Fprintf(c.out, "  Sistema: %s (%v)\n", res.System.Status, res.System.IPs)
	if res.Public != nil {
		fmt.Fprintf(c.out, "  Público (%s): %s (%v)\n", res.Public.Resolver, res.Public.Status, res.Public.IPs)
	} else {
		fmt.Fprintf(c.out, "  Aviso: %s Usá --allow-external para incluirlo.\n", res.ExternalQueryNotice)
	}
	if res.Status != dns.StatusOK {
		return ExitError
	}
	return ExitOK
}

func (c *ctx) cmdDNSDiagnose(args []string) int {
	var domain, ipv4, ipv6 string
	fs := c.newFlagSet("dns diagnose")
	fs.StringVar(&domain, "domain", "", "dominio a diagnosticar")
	fs.StringVar(&ipv4, "expected-ipv4", "", "IPv4 esperada del servidor")
	fs.StringVar(&ipv6, "expected-ipv6", "", "IPv6 esperada del servidor")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	rep, err := dns.Diagnose(c.runCtx, dns.DiagnoseOptions{
		Domain:       domain,
		ExpectedIPv4: ipv4,
		ExpectedIPv6: ipv6,
	})
	if err != nil {
		return c.fail("invalid_args", "prompt2site dns diagnose: %v", err)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{"report": rep})
		if !rep.OK {
			return ExitError
		}
		return ExitOK
	}
	if rep.OK {
		fmt.Fprintf(c.out, "DNS y puertos 80/443 de %s sin problemas (%v).\n", rep.Domain, rep.IPs)
		return ExitOK
	}
	fmt.Fprintf(c.out, "Diagnóstico de %s (%d problema(s)):\n", rep.Domain, len(rep.Issues))
	for _, it := range rep.Issues {
		fmt.Fprintf(c.out, "  - [%s] %s\n    Solución: %s\n", it.Code, it.Summary, it.Fix)
	}
	return ExitError
}

func (c *ctx) cmdDNSCFCreate(args []string) int {
	var (
		zoneID     string
		recType    string
		name       string
		content    string
		proxied    bool
		tokenFile  string
		tokenStdin bool
		yes        bool
	)
	fs := c.newFlagSet("dns cf-create")
	fs.StringVar(&zoneID, "zone-id", "", "ID de zona DNS en Cloudflare")
	fs.StringVar(&recType, "type", "A", "tipo de registro: A, AAAA o CNAME")
	fs.StringVar(&name, "name", "", "nombre del registro (ej. sitio.ejemplo.com)")
	fs.StringVar(&content, "content", "", "IP o destino CNAME")
	fs.BoolVar(&proxied, "proxied", false, "activar proxy naranja de Cloudflare (por defecto falso / Solo DNS)")
	fs.StringVar(&tokenFile, "token-file", "", "archivo con API Token acotado (Zone DNS:Edit)")
	fs.BoolVar(&tokenStdin, "token-stdin", false, "leer API Token desde stdin")
	fs.BoolVar(&yes, "yes", false, "confirmar creación del registro en Cloudflare")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	req := cloudflare.DNSRecordRequest{
		ZoneID:  zoneID,
		Type:    strings.ToUpper(recType),
		Name:    name,
		Content: content,
		Proxied: proxied,
	}
	if zoneID == "" || name == "" || content == "" {
		return c.fail("invalid_args", "prompt2site dns cf-create: --zone-id, --name y --content son obligatorios")
	}
	if !yes {
		if c.json {
			_ = c.outputJSON(map[string]any{"requiresConfirmation": true, "record": req})
			return ExitNeedConfirm
		}
		fmt.Fprintf(c.out, "Se creará en Cloudflare (zona %s): %s %s -> %s (proxied=%v)\n", zoneID, req.Type, req.Name, req.Content, req.Proxied)
		fmt.Fprintln(c.errOut, "Volvé a ejecutar con --yes para confirmar (código 2).")
		return ExitNeedConfirm
	}
	if (tokenFile == "" && !tokenStdin) || (tokenFile != "" && tokenStdin) {
		return c.fail("invalid_args", "indicá --token-file o --token-stdin con el API Token DNS:Edit")
	}
	apiTok, err := c.readSecretFromSource(tokenFile, tokenStdin)
	if err != nil {
		return c.fail("invalid_args", "%v", err)
	}
	cf := cloudflare.NewClient()
	cf.BaseURL = cloudflareAPIBaseURL
	created, err := cf.CreateDNSRecord(c.runCtx, apiTok, req)
	if err != nil {
		return c.fail("cloudflare_api_error", "%v", err)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{"created": created})
		return ExitOK
	}
	fmt.Fprintf(c.out, "Registro DNS creado (id: %s): %s %s -> %s.\n", created.ID, created.Type, created.Name, created.Content)
	fmt.Fprintf(c.out, "Para deshacer: prompt2site dns cf-delete --zone-id %s --record-id %s --yes\n", created.ZoneID, created.ID)
	return ExitOK
}

func (c *ctx) cmdDNSCFDelete(args []string) int {
	var (
		zoneID     string
		recordID   string
		tokenFile  string
		tokenStdin bool
		yes        bool
	)
	fs := c.newFlagSet("dns cf-delete")
	fs.StringVar(&zoneID, "zone-id", "", "ID de zona DNS en Cloudflare")
	fs.StringVar(&recordID, "record-id", "", "ID del registro DNS a eliminar")
	fs.StringVar(&tokenFile, "token-file", "", "archivo con API Token DNS:Edit")
	fs.BoolVar(&tokenStdin, "token-stdin", false, "leer API Token desde stdin")
	fs.BoolVar(&yes, "yes", false, "confirmar eliminación del registro")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	if zoneID == "" || recordID == "" {
		return c.fail("invalid_args", "--zone-id y --record-id son obligatorios")
	}
	if !yes {
		if c.json {
			_ = c.outputJSON(map[string]any{"requiresConfirmation": true, "zoneId": zoneID, "recordId": recordID})
			return ExitNeedConfirm
		}
		fmt.Fprintf(c.out, "Se eliminará el registro DNS %s en la zona %s.\n", recordID, zoneID)
		fmt.Fprintln(c.errOut, "Volvé a ejecutar con --yes para confirmar (código 2).")
		return ExitNeedConfirm
	}
	if (tokenFile == "" && !tokenStdin) || (tokenFile != "" && tokenStdin) {
		return c.fail("invalid_args", "indicá --token-file o --token-stdin")
	}
	apiTok, err := c.readSecretFromSource(tokenFile, tokenStdin)
	if err != nil {
		return c.fail("invalid_args", "%v", err)
	}
	cf := cloudflare.NewClient()
	cf.BaseURL = cloudflareAPIBaseURL
	if err := cf.DeleteDNSRecord(c.runCtx, apiTok, zoneID, recordID); err != nil {
		return c.fail("cloudflare_api_error", "%v", err)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{"deleted": recordID, "zoneId": zoneID})
		return ExitOK
	}
	fmt.Fprintf(c.out, "Registro DNS %s eliminado.\n", recordID)
	return ExitOK
}
