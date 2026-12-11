package cloudflare

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Causas diferenciadas al verificar una publicación con dominio propio (CS-4).
const (
	CauseOK         = "ok"
	CauseToken      = "token"
	CauseDNS        = "dns"
	CausePanelRoute = "panel_route"
	CauseNetwork    = "network"
)

// VerifyOptions configura la comprobación de un sitio publicado en modo named.
type VerifyOptions struct {
	PublicURL  string
	LocalPort  int
	TunnelLogs []string
	// Hooks opcionales para pruebas unitarias sin tocar internet.
	LookupHost func(ctx context.Context, host string) ([]string, error)
	HTTPClient *http.Client
}

// VerifyResult informa si la URL pública responde con el contenido publicado y,
// en caso de falla, distingue entre token, ruta del panel y DNS (CS-4).
type VerifyResult struct {
	OK          bool          `json:"ok"`
	Cause       string        `json:"cause"`
	Message     string        `json:"message"`
	NextStep    string        `json:"nextStep,omitempty"`
	StatusCode  int           `json:"statusCode,omitempty"`
	DNSResolved []string      `json:"dnsResolved,omitempty"`
	Mapping     *PanelMapping `json:"mapping,omitempty"`
}

// VerifyNamed comprueba que la URL pública de un sitio named responda con el
// contenido publicado localmente. Si falla, distingue entre token inválido,
// DNS faltante/erróneo y ruta del panel mal apuntada.
func VerifyNamed(ctx context.Context, opts VerifyOptions) VerifyResult {
	var mapping *PanelMapping
	if opts.PublicURL != "" && opts.LocalPort > 0 {
		if m, err := BuildPanelMapping(opts.PublicURL, opts.LocalPort); err == nil {
			mapping = &m
		}
	}

	// 1. Revisar logs del túnel primero para detectar errores claros de token.
	if hasTokenFailureInLogs(opts.TunnelLogs) {
		return VerifyResult{
			OK:       false,
			Cause:    CauseToken,
			Message:  "Cloudflare rechazó el token del túnel.",
			NextStep: "Revisá que el token corresponda al túnel correcto en Cloudflare Zero Trust > Networks > Tunnels y volvé a guardarlo (nunca uses la Global API Key).",
			Mapping:  mapping,
		}
	}

	u, err := url.Parse(strings.TrimSpace(opts.PublicURL))
	if err != nil || u.Hostname() == "" {
		return VerifyResult{
			OK:       false,
			Cause:    CauseDNS,
			Message:  fmt.Sprintf("la URL pública %q no es válida", opts.PublicURL),
			NextStep: "Indicá una URL con formato https://subdominio.tudominio.com.",
			Mapping:  mapping,
		}
	}
	host := u.Hostname()

	lookup := opts.LookupHost
	if lookup == nil {
		lookup = net.DefaultResolver.LookupHost
	}
	addrs, dnsErr := lookup(ctx, host)
	if dnsErr != nil || len(addrs) == 0 {
		return VerifyResult{
			OK:       false,
			Cause:    CauseDNS,
			Message:  fmt.Sprintf("el dominio %s todavía no resuelve en DNS.", host),
			NextStep: fmt.Sprintf("Verificá en Cloudflare Zero Trust que el Public Hostname %s esté creado y que el dominio use los servidores DNS de Cloudflare. Esperá unos segundos y reintentá.", host),
			Mapping:  mapping,
		}
	}

	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}

	// Obtener referencia local (si se pasó puerto local) para confirmar que la URL
	// pública realmente entrega el contenido publicado y no otro servicio.
	var localHash string
	if opts.LocalPort > 0 {
		localURL := fmt.Sprintf("http://127.0.0.1:%d/", opts.LocalPort)
		if lStatus, lBody, lErr := fetchSnippet(ctx, client, localURL); lErr == nil && lStatus >= 200 && lStatus < 400 {
			localHash = hashBytes(lBody)
		}
	}

	status, body, httpErr := fetchSnippet(ctx, client, opts.PublicURL)
	if httpErr != nil {
		if isDNSError(httpErr) {
			return VerifyResult{
				OK:          false,
				Cause:       CauseDNS,
				Message:     fmt.Sprintf("no se pudo resolver %s al consultar la URL pública.", host),
				NextStep:    "Revisá el registro DNS del dominio en Cloudflare y volvé a probar en unos minutos.",
				DNSResolved: addrs,
				Mapping:     mapping,
			}
		}
		return VerifyResult{
			OK:          false,
			Cause:       CauseNetwork,
			Message:     fmt.Sprintf("no se pudo conectar con %s (%v).", opts.PublicURL, httpErr),
			NextStep:    "Comprobá tu conexión a internet y que el túnel de cloudflared esté conectado.",
			DNSResolved: addrs,
			Mapping:     mapping,
		}
	}

	bodyLower := strings.ToLower(string(body))
	if status == http.StatusUnauthorized || status == http.StatusForbidden && strings.Contains(bodyLower, "invalid tunnel token") {
		return VerifyResult{
			OK:          false,
			Cause:       CauseToken,
			StatusCode:  status,
			Message:     "el acceso al túnel falló por autenticación.",
			NextStep:    "Verificá el token del túnel o las reglas de Cloudflare Access para ese hostname.",
			DNSResolved: addrs,
			Mapping:     mapping,
		}
	}

	// Errores típicos de Cloudflare cuando el DNS existe pero el túnel o el puerto
	// configurado en Public Hostnames no coincide (502, 503, 530 / error 1033).
	if status == http.StatusBadGateway || status == http.StatusServiceUnavailable || status == 530 ||
		strings.Contains(bodyLower, "error 1033") || strings.Contains(bodyLower, "argo tunnel error") ||
		strings.Contains(bodyLower, "cloudflare tunnel error") {
		target := "127.0.0.1:PUERTO"
		if mapping != nil {
			target = mapping.PanelTarget
		}
		return VerifyResult{
			OK:          false,
			Cause:       CausePanelRoute,
			StatusCode:  status,
			Message:     fmt.Sprintf("Cloudflare alcanzó el dominio %s, pero la ruta del panel no llega al sitio local (HTTP %d).", host, status),
			NextStep:    fmt.Sprintf("En Cloudflare Zero Trust > Public Hostnames revisá que %s apunte a Service Type: HTTP y URL: %s.", host, target),
			DNSResolved: addrs,
			Mapping:     mapping,
		}
	}

	if status == http.StatusNotFound {
		target := "127.0.0.1:PUERTO"
		if mapping != nil {
			target = mapping.PanelTarget
		}
		return VerifyResult{
			OK:          false,
			Cause:       CausePanelRoute,
			StatusCode:  status,
			Message:     fmt.Sprintf("el dominio %s respondió HTTP 404 (la ruta del panel no coincide con el sitio publicado).", host),
			NextStep:    fmt.Sprintf("Confirmá en Public Hostnames que %s tenga Path vacío y URL %s.", host, target),
			DNSResolved: addrs,
			Mapping:     mapping,
		}
	}

	if status < 200 || status >= 400 {
		return VerifyResult{
			OK:          false,
			Cause:       CausePanelRoute,
			StatusCode:  status,
			Message:     fmt.Sprintf("la URL pública %s devolvió un estado inesperado (HTTP %d).", opts.PublicURL, status),
			NextStep:    "Revisá la ruta del panel en Cloudflare Zero Trust y los registros del sitio con `prompt2site logs`.",
			DNSResolved: addrs,
			Mapping:     mapping,
		}
	}

	if localHash != "" && hashBytes(body) != localHash {
		target := "127.0.0.1:PUERTO"
		if mapping != nil {
			target = mapping.PanelTarget
		}
		return VerifyResult{
			OK:          false,
			Cause:       CausePanelRoute,
			StatusCode:  status,
			Message:     fmt.Sprintf("la URL %s respondió HTTP %d, pero el contenido no coincide con el sitio local publicado.", opts.PublicURL, status),
			NextStep:    fmt.Sprintf("Verificá que en Public Hostnames %s apunte exactamente a HTTP %s y no a otro puerto o servicio.", host, target),
			DNSResolved: addrs,
			Mapping:     mapping,
		}
	}

	return VerifyResult{
		OK:          true,
		Cause:       CauseOK,
		StatusCode:  status,
		Message:     fmt.Sprintf("la URL %s responde correctamente con el contenido publicado.", opts.PublicURL),
		DNSResolved: addrs,
		Mapping:     mapping,
	}
}

func hasTokenFailureInLogs(logs []string) bool {
	for _, line := range logs {
		low := strings.ToLower(line)
		if strings.Contains(low, "invalid tunnel token") ||
			strings.Contains(low, "failed to parse tunnel token") ||
			strings.Contains(low, "unauthorized") ||
			strings.Contains(low, "authentication failed") ||
			strings.Contains(low, "provided tunnel token is not valid") ||
			strings.Contains(low, "error decoding tunnel token") {
			return true
		}
	}
	return false
}

func fetchSnippet(ctx context.Context, client *http.Client, targetURL string) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("User-Agent", "prompt2site-verifier")
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, body, nil
}

func hashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func isDNSError(err error) bool {
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return true
	}
	low := strings.ToLower(err.Error())
	return strings.Contains(low, "no such host") || strings.Contains(low, "lookup ")
}
