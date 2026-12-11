// Package dns implementa las utilidades de DNS del Hito 5 (DN-1 a DN-4):
// instrucciones exactas de registros A/AAAA/CNAME, comprobación de propagación
// contra resolver del sistema y uno público configurable, y diagnóstico de
// problemas comunes con acciones concretas, usando únicamente Go stdlib.
package dns

import (
	"context"
	"errors"
	"fmt"
	"net"
	"regexp"
	"sort"
	"strings"
	"time"
)

const DefaultPublicResolver = "1.1.1.1:53"

var domainRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)

// ValidateDomain verifica que un dominio tenga formato DNS válido y sin caracteres peligrosos.
func ValidateDomain(raw string) (string, error) {
	d := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(raw), "."))
	if d == "" || len(d) > 253 || !domainRe.MatchString(d) {
		return "", fmt.Errorf("dominio inválido %q (ejemplo: sitio.tudominio.com)", raw)
	}
	return d, nil
}

// IsApexDomain indica si el dominio parece ser una raíz (dos etiquetas como ejemplo.com).
func IsApexDomain(domain string) bool {
	parts := strings.Split(strings.TrimSuffix(strings.ToLower(domain), "."), ".")
	return len(parts) == 2
}

// RecordSpec es un registro DNS listo para copiar en el proveedor del usuario (DN-1).
type RecordSpec struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Value string `json:"value"`
	TTL   string `json:"ttl"`
	Note  string `json:"note,omitempty"`
}

// RecordGuide contiene los registros recomendados y la explicación del proxy Cloudflare.
type RecordGuide struct {
	Domain             string       `json:"domain"`
	IsApex             bool         `json:"isApex"`
	Records            []RecordSpec `json:"records"`
	CloudflareProxyTip string       `json:"cloudflareProxyTip"`
}

// BuildRecordInstructions devuelve los registros exactos A/AAAA (o CNAME en subdominios)
// listos para copiar y explica el efecto del proxy de Cloudflare sobre certificados HTTPS (DN-1).
func BuildRecordInstructions(domain, ipv4, ipv6, cnameTarget string) (RecordGuide, error) {
	clean, err := ValidateDomain(domain)
	if err != nil {
		return RecordGuide{}, err
	}
	apex := IsApexDomain(clean)
	hostLabel := "@"
	if !apex {
		parts := strings.Split(clean, ".")
		hostLabel = strings.Join(parts[:len(parts)-2], ".")
	}

	var recs []RecordSpec
	if ipv4 != "" {
		ip := net.ParseIP(strings.TrimSpace(ipv4))
		if ip == nil || ip.To4() == nil {
			return RecordGuide{}, fmt.Errorf("dirección IPv4 inválida %q", ipv4)
		}
		recs = append(recs, RecordSpec{
			Type:  "A",
			Name:  hostLabel,
			Value: ip.To4().String(),
			TTL:   "Automático (o 300 s)",
			Note:  "Apunta " + clean + " a la IPv4 de tu servidor",
		})
	}
	if ipv6 != "" {
		ip := net.ParseIP(strings.TrimSpace(ipv6))
		if ip == nil || ip.To4() != nil {
			return RecordGuide{}, fmt.Errorf("dirección IPv6 inválida %q", ipv6)
		}
		recs = append(recs, RecordSpec{
			Type:  "AAAA",
			Name:  hostLabel,
			Value: ip.String(),
			TTL:   "Automático (o 300 s)",
			Note:  "Apunta " + clean + " a la IPv6 de tu servidor (asegurate de que el VPS escuche en IPv6)",
		})
	}
	if cnameTarget != "" {
		target, err := ValidateDomain(cnameTarget)
		if err != nil {
			return RecordGuide{}, fmt.Errorf("destino CNAME inválido: %w", err)
		}
		if apex {
			return RecordGuide{}, errors.New("no podés crear un registro CNAME estándar en el dominio raíz; usá registros A/AAAA con la IP del servidor")
		}
		recs = append(recs, RecordSpec{
			Type:  "CNAME",
			Name:  hostLabel,
			Value: target,
			TTL:   "Automático (o 300 s)",
			Note:  "Alias válido únicamente para subdominios",
		})
	}
	if len(recs) == 0 {
		return RecordGuide{}, errors.New("indicá al menos una IPv4, IPv6 o un destino CNAME para generar las instrucciones")
	}

	return RecordGuide{
		Domain:             clean,
		IsApex:             apex,
		Records:            recs,
		CloudflareProxyTip: "Proxy de Cloudflare (nube naranja vs nube gris): si activás la nube naranja al publicar en tu VPS con Caddy, Cloudflare intercepta el tráfico y puede impedir que Caddy valide el certificado HTTPS inicial (o generar bucles de redirección si SSL está en Flexible). Recomendación: empezá en modo 'Solo DNS' (nube gris) hasta que HTTPS funcione en el VPS; si después activás el proxy naranja, configurá SSL/TLS en modo 'Full (strict)'.",
	}, nil
}

// Estados de propagación (DN-2).
const (
	StatusNotFound = "not_found"
	StatusWrongIP  = "wrong_ip"
	StatusOK       = "ok"
)

// PropagationOptions configura la comprobación de propagación DNS (DN-2).
type PropagationOptions struct {
	Domain         string
	ExpectedIPs    []string
	PublicResolver string // vacío => 1.1.1.1:53
	AllowExternal  bool   // debe ser true para consultar el resolver público externo
	// Hooks inyectables para pruebas unitarias deterministas.
	SystemLookup func(ctx context.Context, host string) ([]string, error)
	PublicLookup func(ctx context.Context, resolverAddr, host string) ([]string, error)
}

// ResolverCheck resume el resultado de un resolver puntual.
type ResolverCheck struct {
	Resolver string   `json:"resolver"`
	Status   string   `json:"status"` // ok, wrong_ip, not_found
	IPs      []string `json:"ips,omitempty"`
	Error    string   `json:"error,omitempty"`
}

// PropagationResult combina los resultados del resolver del sistema y del público.
type PropagationResult struct {
	Domain              string         `json:"domain"`
	ExpectedIPs         []string       `json:"expectedIps"`
	Status              string         `json:"status"` // ok, wrong_ip, not_found
	Message             string         `json:"message"`
	ExternalQueryNotice string         `json:"externalQueryNotice"`
	System              ResolverCheck  `json:"system"`
	Public              *ResolverCheck `json:"public,omitempty"`
}

// CheckPropagation consulta el resolver del sistema y (si AllowExternal es true)
// el resolver público configurable, clasificando en not_found, wrong_ip u ok (DN-2).
func CheckPropagation(ctx context.Context, opts PropagationOptions) (PropagationResult, error) {
	domain, err := ValidateDomain(opts.Domain)
	if err != nil {
		return PropagationResult{}, err
	}
	expected := normalizeIPList(opts.ExpectedIPs)
	if len(expected) == 0 {
		return PropagationResult{}, errors.New("indicá al menos una IP esperada del servidor")
	}
	pubAddr := strings.TrimSpace(opts.PublicResolver)
	if pubAddr == "" {
		pubAddr = DefaultPublicResolver
	}
	if !strings.Contains(pubAddr, ":") {
		pubAddr += ":53"
	}

	sysFn := opts.SystemLookup
	if sysFn == nil {
		sysFn = func(ctx context.Context, host string) ([]string, error) {
			return net.DefaultResolver.LookupHost(ctx, host)
		}
	}
	sysIPs, sysErr := sysFn(ctx, domain)
	sysCheck := evaluateIPs("sistema", expected, sysIPs, sysErr)

	res := PropagationResult{
		Domain:              domain,
		ExpectedIPs:         expected,
		ExternalQueryNotice: fmt.Sprintf("Comprobar contra %s realiza una consulta DNS externa fuera de tu red local.", pubAddr),
		System:              sysCheck,
	}

	overall := sysCheck.Status
	if opts.AllowExternal {
		pubFn := opts.PublicLookup
		if pubFn == nil {
			pubFn = lookupWithCustomResolver
		}
		pubIPs, pubErr := pubFn(ctx, pubAddr, domain)
		pubCheck := evaluateIPs(pubAddr, expected, pubIPs, pubErr)
		res.Public = &pubCheck

		if sysCheck.Status == StatusOK && pubCheck.Status == StatusOK {
			overall = StatusOK
		} else if sysCheck.Status == StatusWrongIP || pubCheck.Status == StatusWrongIP {
			overall = StatusWrongIP
		} else if sysCheck.Status == StatusNotFound || pubCheck.Status == StatusNotFound {
			overall = StatusNotFound
		}
	}

	res.Status = overall
	switch overall {
	case StatusOK:
		res.Message = fmt.Sprintf("Correcto: %s ya apunta a %s.", domain, strings.Join(expected, ", "))
	case StatusWrongIP:
		res.Message = fmt.Sprintf("Apunta a otra IP: %s resuelve a direcciones distintas de %s.", domain, strings.Join(expected, ", "))
	default:
		res.Message = fmt.Sprintf("No encontrado: %s todavía no tiene registros propagados. Esperá unos minutos y reintentá.", domain)
	}
	return res, nil
}

func lookupWithCustomResolver(ctx context.Context, resolverAddr, host string) ([]string, error) {
	r := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			d := net.Dialer{Timeout: 4 * time.Second}
			return d.DialContext(ctx, network, resolverAddr)
		},
	}
	return r.LookupHost(ctx, host)
}

func evaluateIPs(resolver string, expected, found []string, err error) ResolverCheck {
	if err != nil || len(found) == 0 {
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		return ResolverCheck{Resolver: resolver, Status: StatusNotFound, Error: msg}
	}
	normFound := normalizeIPList(found)
	expSet := make(map[string]bool, len(expected))
	for _, ip := range expected {
		expSet[ip] = true
	}
	matchedAny := false
	allExpected := true
	for _, ip := range normFound {
		if expSet[ip] {
			matchedAny = true
		} else {
			allExpected = false
		}
	}
	if matchedAny && allExpected {
		return ResolverCheck{Resolver: resolver, Status: StatusOK, IPs: normFound}
	}
	return ResolverCheck{Resolver: resolver, Status: StatusWrongIP, IPs: normFound}
}

func normalizeIPList(raw []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range raw {
		ip := net.ParseIP(strings.TrimSpace(s))
		if ip == nil {
			continue
		}
		norm := ip.String()
		if !seen[norm] {
			seen[norm] = true
			out = append(out, norm)
		}
	}
	sort.Strings(out)
	return out
}

// DiagnoseIssue representa un problema detectado y su arreglo concreto (DN-3).
type DiagnoseIssue struct {
	Code    string `json:"code"`
	Summary string `json:"summary"`
	Fix     string `json:"fix"`
}

// DiagnoseOptions configura el diagnóstico de DNS y conectividad (DN-3).
type DiagnoseOptions struct {
	Domain       string
	ExpectedIPv4 string
	ExpectedIPv6 string
	// Hooks inyectables para pruebas unitarias.
	LookupIPs   func(ctx context.Context, host string) ([]string, error)
	LookupCNAME func(ctx context.Context, host string) (string, error)
	DialTCP     func(ctx context.Context, addr string) error
}

// DiagnoseReport agrupa todos los hallazgos del diagnóstico DNS/HTTPS.
type DiagnoseReport struct {
	Domain string          `json:"domain"`
	OK     bool            `json:"ok"`
	IPs    []string        `json:"ips,omitempty"`
	CNAME  string          `json:"cname,omitempty"`
	Issues []DiagnoseIssue `json:"issues,omitempty"`
}

// Diagnose detecta: registro faltante, IP errada, IPv6 sin servicio, puertos
// 80 o 443 cerrados y CNAME en la raíz, cada uno con su solución (DN-3).
func Diagnose(ctx context.Context, opts DiagnoseOptions) (DiagnoseReport, error) {
	domain, err := ValidateDomain(opts.Domain)
	if err != nil {
		return DiagnoseReport{}, err
	}
	lookupIPs := opts.LookupIPs
	if lookupIPs == nil {
		lookupIPs = net.DefaultResolver.LookupHost
	}
	lookupCNAME := opts.LookupCNAME
	if lookupCNAME == nil {
		lookupCNAME = net.DefaultResolver.LookupCNAME
	}
	dialTCP := opts.DialTCP
	if dialTCP == nil {
		dialTCP = func(ctx context.Context, addr string) error {
			d := net.Dialer{Timeout: 4 * time.Second}
			conn, err := d.DialContext(ctx, "tcp", addr)
			if err != nil {
				return err
			}
			_ = conn.Close()
			return nil
		}
	}

	report := DiagnoseReport{Domain: domain}

	// 1. CNAME en la raíz.
	if cname, cErr := lookupCNAME(ctx, domain); cErr == nil {
		cleanCNAME := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(cname), "."))
		if cleanCNAME != "" && cleanCNAME != domain {
			report.CNAME = cleanCNAME
			if IsApexDomain(domain) {
				report.Issues = append(report.Issues, DiagnoseIssue{
					Code:    "apex_cname",
					Summary: fmt.Sprintf("Se detectó un CNAME en el dominio raíz (%s -> %s).", domain, cleanCNAME),
					Fix:     "Eliminá el CNAME en la raíz y creá registros A (IPv4) y opcionalmente AAAA (IPv6) apuntando a la IP de tu servidor.",
				})
			}
		}
	}

	// 2. Registros A/AAAA y comparación con IPs esperadas.
	foundRaw, ipErr := lookupIPs(ctx, domain)
	found := normalizeIPList(foundRaw)
	report.IPs = found
	if ipErr != nil || len(found) == 0 {
		report.Issues = append(report.Issues, DiagnoseIssue{
			Code:    "missing_record",
			Summary: fmt.Sprintf("No se encontró ningún registro A/AAAA para %s.", domain),
			Fix:     fmt.Sprintf("Creá un registro A apuntando %s a la IP de tu servidor (usá `prompt2site dns guide` para copiarlo).", domain),
		})
		return report, nil
	}

	var foundV4, foundV6 []string
	for _, s := range found {
		ip := net.ParseIP(s)
		if ip == nil {
			continue
		}
		if ip.To4() != nil {
			foundV4 = append(foundV4, ip.To4().String())
		} else {
			foundV6 = append(foundV6, ip.String())
		}
	}

	var expected []string
	if opts.ExpectedIPv4 != "" {
		if ip := net.ParseIP(strings.TrimSpace(opts.ExpectedIPv4)); ip != nil && ip.To4() != nil {
			expected = append(expected, ip.To4().String())
		}
	}
	if opts.ExpectedIPv6 != "" {
		if ip := net.ParseIP(strings.TrimSpace(opts.ExpectedIPv6)); ip != nil && ip.To4() == nil {
			expected = append(expected, ip.String())
		}
	}
	if len(expected) > 0 {
		expSet := map[string]bool{}
		for _, ip := range expected {
			expSet[ip] = true
		}
		wrong := false
		for _, ip := range found {
			if !expSet[ip] {
				wrong = true
				break
			}
		}
		if wrong {
			report.Issues = append(report.Issues, DiagnoseIssue{
				Code:    "wrong_ip",
				Summary: fmt.Sprintf("%s resuelve a %s, pero se esperaba %s.", domain, strings.Join(found, ", "), strings.Join(expected, ", ")),
				Fix:     fmt.Sprintf("Editá el registro DNS de %s para que apunte únicamente a %s (si usás Cloudflare proxy naranja, pasalo a 'Solo DNS' temporalmente).", domain, strings.Join(expected, ", ")),
			})
		}
	}

	// 3. IPv6 publicado sin servicio en el VPS.
	if len(foundV6) > 0 {
		v6Target := net.JoinHostPort(foundV6[0], "443")
		v6Port80 := net.JoinHostPort(foundV6[0], "80")
		if dialTCP(ctx, v6Target) != nil && dialTCP(ctx, v6Port80) != nil {
			report.Issues = append(report.Issues, DiagnoseIssue{
				Code:    "ipv6_unreachable",
				Summary: fmt.Sprintf("Existe un registro AAAA (%s), pero el servidor no responde por IPv6 en los puertos 80/443.", foundV6[0]),
				Fix:     "Habilitá IPv6 en el firewall y en Caddy en tu servidor, o eliminá el registro AAAA si tu VPS solo atiende por IPv4.",
			})
		}
	}

	// 4. Puertos 80 y 443 cerrados (sobre IPv4 si existe, o primer IP disponible).
	probeHost := found[0]
	if len(foundV4) > 0 {
		probeHost = foundV4[0]
	}
	p80Closed := dialTCP(ctx, net.JoinHostPort(probeHost, "80")) != nil
	p443Closed := dialTCP(ctx, net.JoinHostPort(probeHost, "443")) != nil
	if p80Closed || p443Closed {
		var closed []string
		if p80Closed {
			closed = append(closed, "80")
		}
		if p443Closed {
			closed = append(closed, "443")
		}
		report.Issues = append(report.Issues, DiagnoseIssue{
			Code:    "ports_closed",
			Summary: fmt.Sprintf("Los puertos %s están cerrados o inaccesibles en %s.", strings.Join(closed, " y "), probeHost),
			Fix:     "Asegurate de que Caddy esté corriendo (`systemctl status caddy`) y de abrir los puertos 80/tcp y 443/tcp en el firewall del VPS y en el panel de tu proveedor.",
		})
	}

	report.OK = len(report.Issues) == 0
	return report, nil
}
