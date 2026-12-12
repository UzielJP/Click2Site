package vps

import (
	"fmt"
	"sort"
	"strings"

	"click2site/internal/server"
)

// BootstrapOptions configura la preparación transparente e idempotente de un VPS
// Ubuntu o Debian LTS (VP-4).
type BootstrapOptions struct {
	DeployUser        string // default: "deploy"
	SSHPort           int    // default: 22 (se mantiene abierto si se habilita UFW)
	ConfigureFirewall bool   // opt-in explícito: false por defecto
	DeployPubKey      string // clave pública opcional para autorizar al usuario deploy
}

// RenderBootstrapScript genera un script bash completo, visible, idempotente y
// auditable que instala Caddy desde su repositorio oficial, crea el usuario
// deploy con permisos mínimos y sudoers acotado a recargar/validar Caddy, y
// opcionalmente configura UFW manteniendo SSH abierto (VP-4).
func RenderBootstrapScript(opts BootstrapOptions) (string, error) {
	user := opts.DeployUser
	if user == "" {
		user = "deploy"
	}
	if err := ValidateUser(user); err != nil {
		return "", err
	}
	sshPort := opts.SSHPort
	if sshPort == 0 {
		sshPort = 22
	}
	if err := ValidatePort(sshPort); err != nil {
		return "", err
	}
	pubKey := strings.TrimSpace(opts.DeployPubKey)
	if pubKey != "" {
		if strings.ContainsAny(pubKey, "\r\n") || !strings.HasPrefix(pubKey, "ssh-") {
			return "", fmt.Errorf("clave pública SSH inválida para el bootstrap")
		}
	}

	var b strings.Builder
	b.WriteString("#!/usr/bin/env bash\n")
	b.WriteString("# Script de preparación idempotente de prompt2site (Ubuntu/Debian LTS)\n")
	b.WriteString("# Instala Caddy desde el repositorio oficial, crea el usuario '" + user + "' y\n")
	b.WriteString("# una regla de sudo limitada exclusivamente a validar y recargar Caddy.\n")
	b.WriteString("set -euo pipefail\n\n")

	b.WriteString("echo '[1/5] Instalando requisitos base...'\n")
	b.WriteString("export DEBIAN_FRONTEND=noninteractive\n")
	b.WriteString("apt-get update -qq\n")
	b.WriteString("apt-get install -y -qq debian-keyring debian-archive-keyring apt-transport-https curl gnupg ca-certificates tar\n\n")

	b.WriteString("echo '[2/5] Instalando Caddy desde su repositorio oficial...'\n")
	b.WriteString("if ! command -v caddy >/dev/null 2>&1; then\n")
	b.WriteString("  curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/gpg.key' | gpg --dearmor --yes -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg\n")
	b.WriteString("  curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt' > /etc/apt/sources.list.d/caddy-stable.list\n")
	b.WriteString("  apt-get update -qq\n")
	b.WriteString("  apt-get install -y -qq caddy\n")
	b.WriteString("fi\n")
	b.WriteString("systemctl enable --now caddy\n\n")

	b.WriteString("echo '[3/5] Creando usuario " + user + " y carpetas de sitios...'\n")
	b.WriteString("if ! id -u " + shellQuote(user) + " >/dev/null 2>&1; then\n")
	b.WriteString("  useradd --create-home --shell /bin/bash " + shellQuote(user) + "\n")
	b.WriteString("fi\n")
	b.WriteString("install -d -m 0755 -o " + shellQuote(user) + " -g " + shellQuote(user) + " /var/www/prompt2site\n")
	b.WriteString("install -d -m 0755 -o " + shellQuote(user) + " -g " + shellQuote(user) + " /etc/caddy/sites-enabled\n")
	if pubKey != "" {
		b.WriteString("install -d -m 0700 -o " + shellQuote(user) + " -g " + shellQuote(user) + " /home/" + user + "/.ssh\n")
		b.WriteString("touch /home/" + user + "/.ssh/authorized_keys\n")
		b.WriteString("grep -qxF " + shellQuote(pubKey) + " /home/" + user + "/.ssh/authorized_keys || echo " + shellQuote(pubKey) + " >> /home/" + user + "/.ssh/authorized_keys\n")
		b.WriteString("chown " + shellQuote(user+":"+user) + " /home/" + user + "/.ssh/authorized_keys\n")
		b.WriteString("chmod 0600 /home/" + user + "/.ssh/authorized_keys\n")
	}
	b.WriteString("\n")

	b.WriteString("echo '[4/5] Configurando importación en /etc/caddy/Caddyfile y sudo acotado...'\n")
	b.WriteString("touch /etc/caddy/Caddyfile\n")
	b.WriteString("if ! grep -qxF 'import /etc/caddy/sites-enabled/*.caddy' /etc/caddy/Caddyfile; then\n")
	b.WriteString("  printf '\\nimport /etc/caddy/sites-enabled/*.caddy\\n' >> /etc/caddy/Caddyfile\n")
	b.WriteString("fi\n")
	b.WriteString("cat <<'EOF' > /etc/sudoers.d/prompt2site-deploy\n")
	b.WriteString("# Regla mínima: solo permite validar la configuración y recargar Caddy.\n")
	b.WriteString(user + " ALL=(root) NOPASSWD: /usr/bin/caddy validate --config /etc/caddy/Caddyfile, /usr/bin/systemctl reload caddy, /bin/systemctl reload caddy\n")
	b.WriteString("EOF\n")
	b.WriteString("chmod 0440 /etc/sudoers.d/prompt2site-deploy\n")
	b.WriteString("visudo -cf /etc/sudoers.d/prompt2site-deploy\n")
	b.WriteString("caddy validate --config /etc/caddy/Caddyfile\n")
	b.WriteString("systemctl reload caddy\n\n")

	if opts.ConfigureFirewall {
		b.WriteString("echo '[5/5] Configurando firewall UFW (manteniendo SSH abierto)...'\n")
		b.WriteString("apt-get install -y -qq ufw\n")
		b.WriteString(fmt.Sprintf("ufw allow %d/tcp comment 'SSH'\n", sshPort))
		b.WriteString("ufw allow 80/tcp comment 'HTTP'\n")
		b.WriteString("ufw allow 443/tcp comment 'HTTPS'\n")
		b.WriteString("ufw --force enable\n")
	} else {
		b.WriteString("echo '[5/5] Firewall UFW no modificado (solo se configura si se acepta explícitamente).'\n")
	}
	b.WriteString("echo 'Preparación del VPS completada correctamente.'\n")
	return b.String(), nil
}

// SiteCaddyConfig describe la configuración Caddy de un sitio individual (VP-5, PV-2).
type SiteCaddyConfig struct {
	SiteName      string
	Domain        string
	SiteConfig    server.SiteConfig
	BasicAuthUser string // default "click2site" si BasicAuthHash != ""
	BasicAuthHash string // hash bcrypt ($2a$/$2b$) generado localmente antes de subir
}

// RenderSiteCaddyfile genera un archivo /etc/caddy/sites-enabled/<site>.caddy
// seguro contra inyección de directivas, traduciendo SPA, cleanUrls,
// application/wasm y cabeceras de .prompt2site.json (VP-5).
func RenderSiteCaddyfile(cfg SiteCaddyConfig) (string, error) {
	if err := ValidateSiteName(cfg.SiteName); err != nil {
		return "", err
	}
	domain, err := ValidateDomain(cfg.Domain)
	if err != nil {
		return "", err
	}

	if cfg.BasicAuthHash != "" {
		authUser := strings.TrimSpace(cfg.BasicAuthUser)
		if authUser == "" {
			authUser = "click2site"
		}
		if err := ValidateBasicAuthUser(authUser); err != nil {
			return "", err
		}
		if err := ValidateBcryptHash(cfg.BasicAuthHash); err != nil {
			return "", err
		}
		cfg.BasicAuthUser = authUser
	}

	keys := make([]string, 0, len(cfg.SiteConfig.Headers))
	for k, v := range cfg.SiteConfig.Headers {
		if err := ValidateHeaderPair(k, v); err != nil {
			return "", err
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)

	rootDir := "/var/www/prompt2site/" + cfg.SiteName + "/current"

	var b strings.Builder
	b.WriteString("# Generado automáticamente por prompt2site para el sitio " + cfg.SiteName + "\n")
	b.WriteString(domain + " {\n")
	b.WriteString("\troot * " + rootDir + "\n")
	b.WriteString("\tencode zstd gzip\n\n")

	if cfg.BasicAuthHash != "" {
		b.WriteString("\t# Protección básica con contraseña (PV-2 / R13)\n")
		b.WriteString("\tbasic_auth {\n")
		b.WriteString("\t\t" + cfg.BasicAuthUser + " " + cfg.BasicAuthHash + "\n")
		b.WriteString("\t}\n\n")
	}

	// Tipo MIME explícito para WebAssembly.
	b.WriteString("\t@wasm path *.wasm\n")
	b.WriteString("\theader @wasm Content-Type \"application/wasm\"\n")

	// Cabeceras base de seguridad y cabeceras del usuario (.prompt2site.json).
	b.WriteString("\theader {\n")
	b.WriteString("\t\tX-Content-Type-Options \"nosniff\"\n")
	b.WriteString("\t\tReferrer-Policy \"strict-origin-when-cross-origin\"\n")
	for _, k := range keys {
		b.WriteString(fmt.Sprintf("\t\t%s \"%s\"\n", k, cfg.SiteConfig.Headers[k]))
	}
	b.WriteString("\t}\n\n")

	// Rutas SPA o cleanUrls.
	if cfg.SiteConfig.SPA {
		b.WriteString("\ttry_files {path} /index.html\n")
	} else if cfg.SiteConfig.CleanURLs {
		b.WriteString("\ttry_files {path} {path}.html {path}/ =404\n")
	}

	b.WriteString("\tfile_server\n")
	b.WriteString("}\n")
	return b.String(), nil
}
