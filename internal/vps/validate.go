// Package vps implementa el despliegue en VPS propio (Ubuntu/Debian LTS) con
// Caddy, HTTPS automático, llaves SSH dedicadas protegidas con internal/secrets,
// verificación estricta de huella del servidor, subidas atómicas con rollback y
// rastro de auditoría (Hito 5 · VP-1 a VP-11), usando únicamente Go stdlib.
package vps

import (
	"fmt"
	"net"
	"regexp"
	"strings"
)

var (
	serverNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
	siteNameRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
	sshUserRe    = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)
	hostNameRe   = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$`)
	domainRe     = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)
	releaseIDRe  = regexp.MustCompile(`^r-[0-9]{8}-[0-9]{6}(?:\.[0-9]{6})?$`)
	headerKeyRe  = regexp.MustCompile(`^[A-Za-z0-9-]+$`)
)

// ValidateServerName valida el alias local de un perfil de VPS (VP-1, VP-10).
func ValidateServerName(name string) error {
	if !serverNameRe.MatchString(name) {
		return fmt.Errorf("nombre de servidor inválido %q (usá solo minúsculas, números, guiones y guión bajo)", name)
	}
	return nil
}

// ValidateSiteName valida el identificador de un sitio en el VPS (VP-5, VP-10).
func ValidateSiteName(name string) error {
	if !siteNameRe.MatchString(name) {
		return fmt.Errorf("nombre de sitio inválido %q (usá solo minúsculas, números, guiones y guión bajo)", name)
	}
	return nil
}

// ValidateHost valida una IP (IPv4/IPv6) o nombre de host sin metacaracteres de shell.
func ValidateHost(host string) error {
	h := strings.TrimSpace(host)
	if h == "" || len(h) > 253 || strings.HasPrefix(h, "-") {
		return fmt.Errorf("host inválido %q", host)
	}
	if strings.ContainsAny(h, " \t\r\n;|&$`\"'\\/<>(){}[]!*?~") {
		return fmt.Errorf("host inválido %q: contiene caracteres no permitidos", host)
	}
	if ip := net.ParseIP(h); ip != nil {
		return nil
	}
	if !hostNameRe.MatchString(h) {
		return fmt.Errorf("host inválido %q (esperado IP o hostname válido)", host)
	}
	return nil
}

// ValidatePort valida un puerto TCP entre 1 y 65535.
func ValidatePort(port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("puerto inválido %d (debe estar entre 1 y 65535)", port)
	}
	return nil
}

// ValidateUser valida el nombre de usuario SSH en Linux (sin espacios ni metacaracteres).
func ValidateUser(user string) error {
	if !sshUserRe.MatchString(user) {
		return fmt.Errorf("usuario SSH inválido %q (minúsculas, números, guiones y guión bajo)", user)
	}
	return nil
}

// ValidateDomain valida el dominio HTTPS del sitio en el VPS.
func ValidateDomain(domain string) (string, error) {
	d := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), "."))
	if d == "" || len(d) > 253 || !domainRe.MatchString(d) {
		return "", fmt.Errorf("dominio inválido %q", domain)
	}
	return d, nil
}

// ValidateReleaseID valida un identificador de release remoto r-YYYYMMDD-HHMMSS[.uuuuuu].
func ValidateReleaseID(id string) error {
	if !releaseIDRe.MatchString(id) {
		return fmt.Errorf("identificador de release inválido %q", id)
	}
	return nil
}

// ValidateHeaderPair rechaza cualquier cabecera capaz de inyectar directivas en Caddyfile (VP-5, VP-10).
func ValidateHeaderPair(key, value string) error {
	if !headerKeyRe.MatchString(key) {
		return fmt.Errorf("nombre de cabecera inválido %q", key)
	}
	if value == "" || len(value) > 1024 {
		return fmt.Errorf("valor de cabecera inválido para %q", key)
	}
	// Bloquear saltos de línea, llaves, comillas, backticks, backslashes, # y caracteres de control.
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("valor de cabecera inválido para %q: contiene caracteres de control", key)
		}
		switch r {
		case '"', '\'', '`', '\\', '{', '}', '#', ';', '\n', '\r', '\t':
			return fmt.Errorf("valor de cabecera inválido para %q: contiene el carácter prohibido %q", key, r)
		}
	}
	return nil
}

// shellQuote escapa de forma segura un valor en comillas simples POSIX.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
