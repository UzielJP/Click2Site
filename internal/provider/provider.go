// Package provider define la interfaz común de proveedores de hosting estático
// (Hito 8 · EX-3 / HE-0) y sus adaptadores sin dependencias externas de Go
// usando únicamente net/http (R12).
package provider

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"click2site/internal/release"
)

// Códigos de error estables para el contrato JSON del motor (EX-3, MC-1).
const (
	ErrCodeAuthInvalid  = "provider_auth_invalid"
	ErrCodeRateLimited  = "provider_rate_limited"
	ErrCodeFileRejected = "provider_file_rejected"
	ErrCodeSiteConflict = "provider_site_conflict"
	ErrCodeNotFound     = "provider_not_found"
	ErrCodeNetwork      = "provider_network_error"
	ErrCodeInvalidToken = "provider_token_invalid"
	ErrCodeInvalidName  = "provider_site_name_invalid"
	ErrCodeUnsupported  = "provider_unsupported_feature"
	ErrCodeAPI          = "provider_api_error"
)

// ProviderError encapsula errores de proveedor con un código estable para JSON.
type ProviderError struct {
	Provider   string `json:"provider"`
	Code       string `json:"code"`
	StatusCode int    `json:"statusCode,omitempty"`
	Message    string `json:"message"`
	Cause      error  `json:"-"`
}

func (e *ProviderError) Error() string {
	if e.Provider != "" {
		return fmt.Sprintf("%s (%s): %s", e.Provider, e.Code, e.Message)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *ProviderError) Unwrap() error { return e.Cause }

// ErrorCode extrae el código estable de un error de proveedor (o ErrCodeAPI).
func ErrorCode(err error) string {
	var pe *ProviderError
	if errors.As(err, &pe) && pe.Code != "" {
		return pe.Code
	}
	return ErrCodeAPI
}

// ConnectionGuide describe el flujo guiado de conexión sin terminal (HE-1, HE-3, HE-4).
type ConnectionGuide struct {
	Provider              string   `json:"provider"`
	DisplayName           string   `json:"displayName"`
	TokenURL              string   `json:"tokenUrl"`
	TokenURLPrefilled     bool     `json:"tokenUrlPrefilled,omitempty"`
	RevokeURL             string   `json:"revokeUrl"`
	Steps                 []string `json:"steps"`
	ScopeWarning          string   `json:"scopeWarning"`
	CanScopeToTeam        bool     `json:"canScopeToTeam"`
	FreeTierNotice        string   `json:"freeTierNotice"`
	OAuthSupported        bool     `json:"oauthSupported"`
	OAuthClientConfigured bool     `json:"oauthClientConfigured,omitempty"`
	OAuthNote             string   `json:"oauthNote,omitempty"`
	ThirdPartyNotice      string   `json:"thirdPartyNotice"`
	SecretKeyName         string   `json:"secretKeyName"`
}

// CredentialInfo resume la cuenta validada por una llamada de prueba explícita.
type CredentialInfo struct {
	Provider    string `json:"provider"`
	AccountID   string `json:"accountId,omitempty"`
	AccountName string `json:"accountName,omitempty"`
	Email       string `json:"email,omitempty"`
	Verified    bool   `json:"verified"`
}

// SiteRequest configura la creación o selección de un sitio/proyecto remoto.
type SiteRequest struct {
	Name      string `json:"name"`
	AccountID string `json:"accountId,omitempty"`
	TeamID    string `json:"teamId,omitempty"`
	SiteID    string `json:"siteId,omitempty"`
}

// SiteInfo identifica el sitio/proyecto en el proveedor remoto.
type SiteInfo struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	AccountID string `json:"accountId,omitempty"`
	TeamID    string `json:"teamId,omitempty"`
}

// DeployResult describe un despliegue exitoso (o restaurado) en un proveedor.
type DeployResult struct {
	Provider      string `json:"provider"`
	SiteID        string `json:"siteId"`
	SiteName      string `json:"siteName"`
	DeployID      string `json:"deployId"`
	URL           string `json:"url"`
	UploadedFiles int    `json:"uploadedFiles"`
	TotalFiles    int    `json:"totalFiles"`
	PreservedURL  bool   `json:"preservedUrl"`
}

// DeployRecord resume un despliegue histórico disponible para rollback remoto.
type DeployRecord struct {
	ID        string `json:"id"`
	CreatedAt string `json:"createdAt"`
	State     string `json:"state"`
	URL       string `json:"url,omitempty"`
	Active    bool   `json:"active"`
}

// Capabilities describe qué funciones soporta realmente cada modo/proveedor (PV-3).
type Capabilities struct {
	Mode                   string `json:"mode"`
	DisplayName            string `json:"displayName"`
	Kind                   string `json:"kind"`               // "local-tunnel", "vps", "static-hosting"
	PasswordProtection     string `json:"passwordProtection"` // "supported", "paid_plan_only", "external_access_only"
	PasswordProtectionNote string `json:"passwordProtectionNote"`
	SupportsRollback       bool   `json:"supportsRollback"`
	PreservesURLOnUpdate   bool   `json:"preservesUrlOnUpdate"`
	ThirdPartyHosted       bool   `json:"thirdPartyHosted"`
	FreeTierTerms          string `json:"freeTierTerms,omitempty"`
}

// Provider es el contrato único de proveedores de hosting estático (EX-3 / HE-0).
// Toda implementación usa únicamente stdlib (net/http, R12) y jamás loguea tokens (R4).
type Provider interface {
	Name() string
	DisplayName() string
	Guide() ConnectionGuide
	Capabilities() Capabilities
	ValidateTokenFormat(token string) error
	ValidateCredential(ctx context.Context, token string) (*CredentialInfo, error)
	EnsureSite(ctx context.Context, token string, req SiteRequest) (*SiteInfo, error)
	Deploy(ctx context.Context, token string, site SiteInfo, releaseDir string, manifest []release.FileEntry) (*DeployResult, error)
	ListDeploys(ctx context.Context, token string, site SiteInfo) ([]DeployRecord, error)
	ActivateDeploy(ctx context.Context, token string, site SiteInfo, deployID string) (*DeployResult, error)
}

// PublishSummary combina el resumen de release congelada (R2/R3/MS-1) con los
// avisos obligatorios de proveedor externo (R11) antes de cualquier subida.
type PublishSummary struct {
	Provider             string          `json:"provider"`
	ProviderDisplayName  string          `json:"providerDisplayName"`
	SiteName             string          `json:"siteName"`
	Release              release.Summary `json:"release"`
	ThirdPartyNotice     string          `json:"thirdPartyNotice"`
	FreeTierNotice       string          `json:"freeTierNotice,omitempty"`
	PublicNotice         string          `json:"publicNotice"`
	SwitchWarning        string          `json:"switchWarning,omitempty"`
	RequiresConfirmation bool            `json:"requiresConfirmation"`
}

var validSiteSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,61}[a-z0-9]?$`)

// ValidateSiteName valida que el nombre de sitio/proyecto solo use letras
// minúsculas, números y guiones (HE-3 / HE-4).
func ValidateSiteName(providerName, name string) error {
	n := strings.TrimSpace(name)
	if n == "" || !validSiteSlugRe.MatchString(n) || strings.Contains(n, "---") {
		return &ProviderError{
			Provider: providerName,
			Code:     ErrCodeInvalidName,
			Message:  fmt.Sprintf("nombre de proyecto inválido %q: usá solo letras minúsculas, números y guiones (sin espacios ni '---')", name),
		}
	}
	return nil
}

// SecretName devuelve el identificador canónico en CS-1 para un proveedor.
func SecretName(providerName string) string {
	return "provider:" + CanonicalName(providerName)
}

// CanonicalName normaliza alias (p. ej. "cloudflare-pages" -> "cloudflare-workers").
func CanonicalName(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "netlify":
		return "netlify"
	case "vercel":
		return "vercel"
	case "cloudflare-workers", "cloudflare-pages", "cf-pages", "cloudflare":
		return "cloudflare-workers"
	case "github-pages", "gh-pages", "github":
		return "github-pages"
	case "mock":
		return "mock"
	default:
		return strings.ToLower(strings.TrimSpace(name))
	}
}

// IsExternalProvider indica si el modo corresponde a un proveedor de hosting estático.
func IsExternalProvider(mode string) bool {
	switch CanonicalName(mode) {
	case "netlify", "vercel", "cloudflare-workers", "github-pages", "mock":
		return true
	default:
		return false
	}
}

// ThirdPartyNotice devuelve el aviso obligatorio de R11 para cualquier proveedor externo.
func ThirdPartyNotice(displayName string) string {
	return fmt.Sprintf("Atención (R11): tu contenido quedará alojado en servidores externos de %s, bajo sus términos de servicio y condiciones de privacidad, y el sitio será público.", displayName)
}

// PrepareForProvider ejecuta el escáner de secretos y prepara la release congelada
// (MS-1, R2, R3) ANTES de hablar con cualquier proveedor externo, adjuntando R11.
func PrepareForProvider(p Provider, store *release.Store, folder, siteName, previousProvider string, opts release.Options) (*PublishSummary, error) {
	if err := ValidateSiteName(p.Name(), siteName); err != nil {
		return nil, err
	}
	sum, err := store.Prepare(folder, opts)
	if err != nil {
		return nil, err
	}
	g := p.Guide()
	out := &PublishSummary{
		Provider:             p.Name(),
		ProviderDisplayName:  p.DisplayName(),
		SiteName:             siteName,
		Release:              sum,
		ThirdPartyNotice:     ThirdPartyNotice(p.DisplayName()),
		FreeTierNotice:       g.FreeTierNotice,
		PublicNotice:         "El sitio publicado será accesible públicamente desde internet.",
		RequiresConfirmation: true,
	}
	if previousProvider != "" && CanonicalName(previousProvider) != p.Name() {
		out.SwitchWarning = fmt.Sprintf(
			"Este sitio estaba publicado en %q. Cambiar a %q cambiará la URL pública y el contenido anterior seguirá publicado en %q hasta que lo retires manualmente. Confirmá explícitamente para continuar.",
			previousProvider, p.DisplayName(), previousProvider,
		)
	}
	return out, nil
}

// DeployPrepared verifica la integridad de la release congelada por releaseId
// (MS-1) y delega la subida al proveedor sin re-leer archivos modificados fuera
// de pending/<releaseId>.
func DeployPrepared(ctx context.Context, p Provider, store *release.Store, token, releaseID string, siteReq SiteRequest) (*DeployResult, *SiteInfo, error) {
	if err := ValidateSiteName(p.Name(), siteReq.Name); err != nil {
		return nil, nil, err
	}
	sum, err := store.LoadPrepared(releaseID)
	if err != nil {
		return nil, nil, err
	}
	pendingDir := filepath.Join(store.Dir, "pending", releaseID)
	site, err := p.EnsureSite(ctx, token, siteReq)
	if err != nil {
		return nil, nil, err
	}
	res, err := p.Deploy(ctx, token, *site, pendingDir, sum.FileList)
	if err != nil {
		return nil, site, err
	}
	// Archivar también una copia local consistente en el store del sitio.
	_, _ = store.Activate(releaseID)
	return res, site, nil
}

// Lookup construye el proveedor de hosting estático integrado.
func Lookup(name string) (Provider, error) {
	switch CanonicalName(name) {
	case "netlify":
		return NewNetlify(""), nil
	case "vercel":
		return NewVercel(""), nil
	case "cloudflare-workers":
		return NewCloudflareWorkers(""), nil
	case "github-pages":
		return NewGitHubPages(""), nil
	default:
		return nil, &ProviderError{
			Provider: name,
			Code:     ErrCodeNotFound,
			Message:  fmt.Sprintf("proveedor %q no soportado (disponibles: netlify, vercel, cloudflare-workers, github-pages)", name),
		}
	}
}

// All lista los proveedores de hosting estático integrados.
func All() []Provider {
	return []Provider{
		NewCloudflareWorkers(""),
		NewNetlify(""),
		NewVercel(""),
		NewGitHubPages(""),
	}
}
