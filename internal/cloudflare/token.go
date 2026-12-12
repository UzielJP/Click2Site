// Package cloudflare implementa la guía, validación de tokens, verificación de
// dominio propio y creación opcional de túneles por API de Cloudflare (CS-3,
// CS-4 y CS-6), usando únicamente la biblioteca estándar de Go.
package cloudflare

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var (
	// globalAPIKeyRe coincide con la Cloudflare Global API Key (37 caracteres hex).
	globalAPIKeyRe = regexp.MustCompile(`^[0-9a-fA-F]{37}$`)
	// hostnameRe valida un hostname DNS razonable sin esquema ni ruta.
	hostnameRe = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)+$`)
)

// TokenValidation describe el resultado de validar un token de túnel de Cloudflare.
// Nunca incluye el valor del token en sus campos ni mensajes.
type TokenValidation struct {
	Valid          bool   `json:"valid"`
	IsGlobalAPIKey bool   `json:"isGlobalApiKey,omitempty"`
	AccountTag     string `json:"accountTag,omitempty"`
	TunnelID       string `json:"tunnelId,omitempty"`
	Warning        string `json:"warning,omitempty"`
	Error          string `json:"error,omitempty"`
}

// LooksLikeGlobalAPIKey informa si una cadena tiene la forma de una Global API
// Key de Cloudflare (37 dígitos hexadecimales). Nunca debe aceptarse ni pedirse.
func LooksLikeGlobalAPIKey(raw string) bool {
	return globalAPIKeyRe.MatchString(strings.TrimSpace(raw))
}

// ValidateTunnelToken valida el formato de un token de túnel de Cloudflare
// (base64/base64url de un JSON con campos "a", "t" y "s").
// Rechaza explícitamente Global API Keys y comandos completos pegados por error.
func ValidateTunnelToken(raw string) TokenValidation {
	tok := strings.TrimSpace(raw)
	if tok == "" {
		return TokenValidation{
			Valid: false,
			Error: "el token está vacío; pegá únicamente el token del túnel de Cloudflare Zero Trust",
		}
	}
	if LooksLikeGlobalAPIKey(tok) {
		return TokenValidation{
			Valid:          false,
			IsGlobalAPIKey: true,
			Error:          "lo que pegaste tiene formato de Global API Key de Cloudflare (37 caracteres hexadecimales); nunca uses tu Global API Key acá. Usá el token específico del túnel desde Cloudflare Zero Trust > Networks > Tunnels.",
		}
	}
	if strings.ContainsAny(tok, " \t\r\n") {
		if strings.Contains(strings.ToLower(tok), "cloudflared") || strings.Contains(tok, "--token") {
			return TokenValidation{
				Valid: false,
				Error: "pegaste el comando completo de cloudflared; copiá únicamente el valor del token que viene después de --token",
			}
		}
		return TokenValidation{
			Valid: false,
			Error: "el token del túnel no puede contener espacios ni saltos de línea",
		}
	}

	decoded, err := decodeBase64Flexible(tok)
	if err != nil {
		return TokenValidation{
			Valid: false,
			Error: "el token no tiene formato base64 válido de túnel de Cloudflare (suele empezar con eyJ...)",
		}
	}
	var payload struct {
		AccountTag   string `json:"a"`
		TunnelID     string `json:"t"`
		TunnelSecret string `json:"s"`
	}
	if err := json.Unmarshal(decoded, &payload); err != nil {
		return TokenValidation{
			Valid: false,
			Error: "el token no contiene la estructura JSON esperada de un túnel de Cloudflare",
		}
	}
	if strings.TrimSpace(payload.AccountTag) == "" || strings.TrimSpace(payload.TunnelID) == "" || strings.TrimSpace(payload.TunnelSecret) == "" {
		return TokenValidation{
			Valid: false,
			Error: "el token de túnel de Cloudflare está incompleto (faltan campos a, t o s)",
		}
	}
	return TokenValidation{
		Valid:      true,
		AccountTag: payload.AccountTag,
		TunnelID:   payload.TunnelID,
	}
}

func decodeBase64Flexible(s string) ([]byte, error) {
	encodings := []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	}
	for _, enc := range encodings {
		if b, err := enc.DecodeString(s); err == nil && len(b) > 0 {
			return b, nil
		}
	}
	return nil, errors.New("base64 inválido")
}

// PanelMapping describe exactamente qué configurar en "Public Hostnames" del
// panel de Cloudflare Zero Trust para publicar con dominio propio (CS-4).
type PanelMapping struct {
	Hostname    string `json:"hostname"`
	Subdomain   string `json:"subdomain,omitempty"`
	Domain      string `json:"domain"`
	PublicURL   string `json:"publicUrl"`
	ServiceType string `json:"serviceType"`
	ServiceURL  string `json:"serviceUrl"`
	PanelTarget string `json:"panelTarget"`
	Port        int    `json:"port"`
}

// BuildPanelMapping normaliza un hostname o URL pública y construye el mapeo
// exacto que debe cargarse en el panel de Cloudflare Zero Trust.
func BuildPanelMapping(hostnameOrURL string, port int) (PanelMapping, error) {
	if port < 1 || port > 65535 {
		return PanelMapping{}, fmt.Errorf("puerto local inválido (%d): elegí un puerto fijo entre 1 y 65535", port)
	}
	raw := strings.TrimSpace(hostnameOrURL)
	if raw == "" {
		return PanelMapping{}, errors.New("indicá un hostname o URL pública (por ejemplo sitio.tudominio.com)")
	}
	host := raw
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil {
			return PanelMapping{}, fmt.Errorf("URL pública inválida %q: %w", raw, err)
		}
		if u.Scheme != "https" && u.Scheme != "http" {
			return PanelMapping{}, fmt.Errorf("esquema no soportado %q (usá https://)", u.Scheme)
		}
		host = u.Hostname()
	} else {
		host = strings.TrimPrefix(host, "//")
		if idx := strings.IndexByte(host, '/'); idx >= 0 {
			host = host[:idx]
		}
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if !hostnameRe.MatchString(host) {
		return PanelMapping{}, fmt.Errorf("hostname inválido %q (ejemplo: app.tudominio.com)", host)
	}
	parts := strings.Split(host, ".")
	subdomain := ""
	domain := host
	if len(parts) > 2 {
		subdomain = strings.Join(parts[:len(parts)-2], ".")
		domain = strings.Join(parts[len(parts)-2:], ".")
	}
	return PanelMapping{
		Hostname:    host,
		Subdomain:   subdomain,
		Domain:      domain,
		PublicURL:   "https://" + host,
		ServiceType: "HTTP",
		ServiceURL:  fmt.Sprintf("http://127.0.0.1:%d", port),
		PanelTarget: fmt.Sprintf("127.0.0.1:%d", port),
		Port:        port,
	}, nil
}

// GuideStep es un paso de la guía guiada de Cloudflare (CS-3).
type GuideStep struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

// Guide contiene los pasos alineados con docs/NAMED-TUNNEL.md.
type Guide struct {
	DocRef              string        `json:"docRef"`
	Warning             string        `json:"warning"`
	APITokenTemplateURL string        `json:"apiTokenTemplateUrl,omitempty"`
	Mapping             *PanelMapping `json:"mapping,omitempty"`
	Steps               []GuideStep   `json:"steps"`
}

// TunnelAPITokenTemplateURL genera una API Token Template URL oficial de
// Cloudflare con los permisos mínimos precargados para crear túneles y registros
// DNS desde Click2Site (argotunnel:edit + dns:edit) sin buscar menús a mano.
func TunnelAPITokenTemplateURL() string {
	perms, _ := json.Marshal([]map[string]string{
		{"key": "argotunnel", "type": "edit"},
		{"key": "dns", "type": "edit"},
	})
	q := url.Values{}
	q.Set("permissionGroupKeys", string(perms))
	q.Set("accountId", "*")
	q.Set("zoneId", "all")
	q.Set("name", "Click2Site-Tunnel-DNS")
	return "https://dash.cloudflare.com/profile/api-tokens?" + q.Encode()
}

// TunnelGuide devuelve la guía paso a paso para obtener el token y configurar
// la ruta del túnel en el panel de Cloudflare Zero Trust (CS-3 / CS-4).
func TunnelGuide(hostname string, port int) Guide {
	var mapping *PanelMapping
	if hostname != "" && port > 0 {
		if m, err := BuildPanelMapping(hostname, port); err == nil {
			mapping = &m
		}
	}
	targetDesc := "127.0.0.1:PUERTO (por ejemplo 127.0.0.1:8080)"
	hostDesc := "tu dominio o subdominio (por ejemplo app.tudominio.com)"
	if mapping != nil {
		targetDesc = mapping.PanelTarget
		hostDesc = mapping.Hostname
	}
	return Guide{
		DocRef:              "docs/NAMED-TUNNEL.md",
		Warning:             "Nunca uses ni pegues tu Global API Key de Cloudflare. Usá únicamente el token específico del túnel generado en Cloudflare Zero Trust.",
		APITokenTemplateURL: TunnelAPITokenTemplateURL(),
		Mapping:             mapping,
		Steps: []GuideStep{
			{
				Number: 1,
				Title:  "Crear el túnel en Cloudflare Zero Trust",
				Detail: "Entrá a https://one.dash.cloudflare.com/ > Networks > Tunnels > Add a tunnel > Cloudflared, poné un nombre y guardá.",
			},
			{
				Number: 2,
				Title:  "Copiar solo el token del túnel",
				Detail: "En la pantalla Install and run a connector, copiá únicamente el valor que sigue a --token (empieza con eyJ...). No pegues la Global API Key ni el comando completo.",
			},
			{
				Number: 3,
				Title:  "Configurar la ruta en Public Hostnames",
				Detail: fmt.Sprintf("Agregá un Public Hostname para %s apuntando a Service Type: HTTP y URL: %s.", hostDesc, targetDesc),
			},
			{
				Number: 4,
				Title:  "Guardar y publicar de forma segura",
				Detail: "Entregá el token mediante --token-file o --token-stdin (o desde la app). Click2Site lo guarda en el llavero del sistema operativo y verifica la conexión al publicar.",
			},
		},
	}
}
