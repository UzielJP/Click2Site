package provider

import (
	"fmt"
	"strings"
)

// PasswordProtectionSupported valores estables para la matriz de capacidades (PV-3).
const (
	PasswordSupported          = "supported"
	PasswordPaidPlanOnly       = "paid_plan_only"
	PasswordExternalAccessOnly = "external_access_only"
)

// AllCapabilities devuelve la matriz honesta de capacidades de protección con
// contraseña y despliegue para todos los modos y proveedores (PV-3).
// Nunca simula protección en proveedores que no la incluyen en el plan gratuito.
func AllCapabilities() []Capabilities {
	return []Capabilities{
		{
			Mode:                   "quick",
			DisplayName:            "Enlace temporal (Cloudflare Quick Tunnel)",
			Kind:                   "local-tunnel",
			PasswordProtection:     PasswordSupported,
			PasswordProtectionNote: "Protección básica en tu servidor local (hash con sal, límite de intentos y cookie de sesión).",
			SupportsRollback:       true,
			PreservesURLOnUpdate:   true,
			ThirdPartyHosted:       false,
		},
		{
			Mode:                   "named",
			DisplayName:            "Enlace propio (Cloudflare Named Tunnel)",
			Kind:                   "local-tunnel",
			PasswordProtection:     PasswordSupported,
			PasswordProtectionNote: "Protección básica en tu servidor local (hash con sal, límite de intentos y cookie de sesión).",
			SupportsRollback:       true,
			PreservesURLOnUpdate:   true,
			ThirdPartyHosted:       false,
		},
		{
			Mode:                   "pinggy",
			DisplayName:            "Respaldo rápido Pinggy (SSH puerto 443)",
			Kind:                   "local-tunnel",
			PasswordProtection:     PasswordSupported,
			PasswordProtectionNote: "Protección básica en tu servidor local.",
			SupportsRollback:       true,
			PreservesURLOnUpdate:   false,
			ThirdPartyHosted:       false,
		},
		{
			Mode:                   "tunnl",
			DisplayName:            "Respaldo SSH open source (tunnl.gg)",
			Kind:                   "local-tunnel",
			PasswordProtection:     PasswordSupported,
			PasswordProtectionNote: "Protección básica en tu servidor local.",
			SupportsRollback:       true,
			PreservesURLOnUpdate:   false,
			ThirdPartyHosted:       false,
		},
		{
			Mode:                   "ssh",
			DisplayName:            "Respaldo SSH (localhost.run)",
			Kind:                   "local-tunnel",
			PasswordProtection:     PasswordSupported,
			PasswordProtectionNote: "Protección básica en tu servidor local.",
			SupportsRollback:       true,
			PreservesURLOnUpdate:   false,
			ThirdPartyHosted:       false,
		},
		{
			Mode:                   "vps",
			DisplayName:            "Servidor propio (VPS + Caddy)",
			Kind:                   "vps",
			PasswordProtection:     PasswordSupported,
			PasswordProtectionNote: "Protección básica nativa de Caddy (basic_auth con hash bcrypt generado antes de subir).",
			SupportsRollback:       true,
			PreservesURLOnUpdate:   true,
			ThirdPartyHosted:       false,
		},
		{
			Mode:                   "netlify",
			DisplayName:            "Netlify",
			Kind:                   "static-hosting",
			PasswordProtection:     PasswordPaidPlanOnly,
			PasswordProtectionNote: "No disponible en el plan gratuito de Netlify (requiere plan Pro o Enterprise en su panel). Click2Site no la simula.",
			SupportsRollback:       true,
			PreservesURLOnUpdate:   true,
			ThirdPartyHosted:       true,
			FreeTierTerms:          "Plan gratuito de Netlify sujeto a límites de créditos/ancho de banda vigentes en netlify.com/pricing.",
		},
		{
			Mode:                   "vercel",
			DisplayName:            "Vercel",
			Kind:                   "static-hosting",
			PasswordProtection:     PasswordPaidPlanOnly,
			PasswordProtectionNote: "No disponible en el plan Hobby de Vercel (requiere Pro + complemento de pago o Enterprise). Click2Site no la simula.",
			SupportsRollback:       true,
			PreservesURLOnUpdate:   true,
			ThirdPartyHosted:       true,
			FreeTierTerms:          "Plan Hobby de Vercel: estrictamente para uso personal y NO comercial (verificado en vercel.com/legal/terms).",
		},
		{
			Mode:                   "cloudflare-workers",
			DisplayName:            "Cloudflare Workers (Static Assets)",
			Kind:                   "static-hosting",
			PasswordProtection:     PasswordExternalAccessOnly,
			PasswordProtectionNote: "No trae contraseña compartida en subida estática directa; se configura aparte con Cloudflare Zero Trust Access en su panel. Suiso no la simula.",
			SupportsRollback:       true,
			PreservesURLOnUpdate:   true,
			ThirdPartyHosted:       true,
			FreeTierTerms:          "Plan gratuito de Cloudflare Workers Static Assets: solicitudes y tráfico estático ilimitados, hasta 20.000 archivos y 25 MiB por archivo, sin tarjeta.",
		},
		{
			Mode:                   "github-pages",
			DisplayName:            "GitHub Pages",
			Kind:                   "static-hosting",
			PasswordProtection:     PasswordPaidPlanOnly,
			PasswordProtectionNote: "En cuentas gratuitas los sitios de GitHub Pages son públicos (sitios privados requieren GitHub Enterprise). Suiso no simula contraseñas.",
			SupportsRollback:       true,
			PreservesURLOnUpdate:   true,
			ThirdPartyHosted:       true,
			FreeTierTerms:          "Plan gratuito de GitHub Pages: sin tarjeta, 1 GB por sitio (100 MB por archivo), 100 GB/mes. Uso personal, documentación o portfolios (no comercio/SaaS).",
		},
	}
}

// LookupCapability devuelve las capacidades para un modo o proveedor dado.
func LookupCapability(mode string) (Capabilities, bool) {
	norm := strings.ToLower(strings.TrimSpace(mode))
	if IsExternalProvider(norm) {
		norm = CanonicalName(norm)
	}
	for _, c := range AllCapabilities() {
		if c.Mode == norm {
			return c, true
		}
	}
	return Capabilities{}, false
}

// CheckPasswordSupport bloquea explícitamente publicar con contraseña en modos
// sin soporte real, en lugar de publicar sin protección (PV-3).
func CheckPasswordSupport(mode string) error {
	capInfo, ok := LookupCapability(mode)
	if !ok {
		return &ProviderError{
			Provider: mode,
			Code:     ErrCodeUnsupported,
			Message:  fmt.Sprintf("el modo %q no declara soporte de protección con contraseña; se bloquea la publicación por seguridad", mode),
		}
	}
	if capInfo.PasswordProtection != PasswordSupported {
		return &ProviderError{
			Provider: capInfo.Mode,
			Code:     ErrCodeUnsupported,
			Message:  fmt.Sprintf("la protección con contraseña no está disponible en %s (%s). Se bloqueó la publicación para no exponer el sitio sin contraseña; usá modo local/túnel o VPS.", capInfo.DisplayName, capInfo.PasswordProtectionNote),
		}
	}
	return nil
}
