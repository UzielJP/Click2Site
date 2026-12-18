package provider

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"click2site/internal/release"
)

const (
	defaultNetlifyBaseURL      = "https://api.netlify.com/api/v1"
	defaultNetlifyPollInterval = 1200 * time.Millisecond
	defaultNetlifyPollTimeout  = 45 * time.Second
)

// Netlify implementa el adaptador de Netlify usando exclusivamente net/http y la
// API de file-digest deploy + restore (Hito 9 · HE-1 y HE-2, R12).
type Netlify struct {
	BaseURL      string
	HTTPClient   *http.Client
	PollInterval time.Duration
	PollTimeout  time.Duration
}

func NewNetlify(baseURL string) *Netlify {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultNetlifyBaseURL
	}
	return &Netlify{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		HTTPClient: defaultHTTPClient(),
	}
}

func (n *Netlify) Name() string        { return "netlify" }
func (n *Netlify) DisplayName() string { return "Netlify" }

func (n *Netlify) Guide() ConnectionGuide {
	return ConnectionGuide{
		Provider:    "netlify",
		DisplayName: "Netlify",
		TokenURL:    "https://app.netlify.com/user/applications#personal-access-tokens",
		RevokeURL:   "https://app.netlify.com/user/applications#personal-access-tokens",
		Steps: []string{
			"Abrí Netlify en tu navegador e iniciá sesión (podés entrar con Google, GitHub o correo).",
			"En User settings -> Applications -> Personal access tokens, tocá «New access token».",
			"Poné una descripción (ej. Click2Site) y generá el token.",
			"Pegalo en Click2Site: se guarda en el llavero seguro del sistema y nunca se muestra completo.",
		},
		ScopeWarning:          "Importante: un Personal Access Token de Netlify otorga acceso amplio a toda tu cuenta. Podés revocarlo en cualquier momento desde User settings -> Applications -> Personal access tokens (cambiar la contraseña de Netlify también invalida todos los tokens).",
		CanScopeToTeam:        false,
		FreeTierNotice:        "Plan gratuito de Netlify sujeto a límites de créditos y ancho de banda vigentes en netlify.com/pricing.",
		OAuthSupported:        true,
		OAuthClientConfigured: HasBuiltInOAuthClient("netlify"),
		OAuthNote:             "Netlify soporta OAuth 2.0 + PKCE (requiere registrar una OAuth App a nombre del proyecto). Como los PAT de Netlify no piden elegir permisos granulares, el botón de arriba suele tomar solo 2 clics.",
		ThirdPartyNotice:      ThirdPartyNotice("Netlify"),
		SecretKeyName:         SecretName("netlify"),
	}
}

func (n *Netlify) Capabilities() Capabilities {
	c, _ := LookupCapability("netlify")
	return c
}

func (n *Netlify) ValidateTokenFormat(token string) error {
	t := strings.TrimSpace(token)
	if len(t) < 20 {
		return &ProviderError{Provider: "netlify", Code: ErrCodeInvalidToken, Message: "el token de Netlify parece demasiado corto (revisá que lo hayas copiado completo)"}
	}
	if strings.ContainsAny(t, " \t\r\n") {
		return &ProviderError{Provider: "netlify", Code: ErrCodeInvalidToken, Message: "el token de Netlify no puede contener espacios ni saltos de línea"}
	}
	return nil
}

func (n *Netlify) ValidateCredential(ctx context.Context, token string) (*CredentialInfo, error) {
	if err := n.ValidateTokenFormat(token); err != nil {
		return nil, err
	}
	var user struct {
		ID       string `json:"id"`
		FullName string `json:"full_name"`
		Email    string `json:"email"`
	}
	if err := doJSONRequest(ctx, n.HTTPClient, "netlify", http.MethodGet, n.BaseURL+"/user", token, nil, &user); err != nil {
		return nil, err
	}
	return &CredentialInfo{
		Provider:    "netlify",
		AccountID:   user.ID,
		AccountName: user.FullName,
		Email:       user.Email,
		Verified:    true,
	}, nil
}

func (n *Netlify) EnsureSite(ctx context.Context, token string, req SiteRequest) (*SiteInfo, error) {
	if err := ValidateSiteName("netlify", req.Name); err != nil {
		return nil, err
	}
	// 1. Si ya tenemos SiteID guardado, verificarlo directamente para conservar URL.
	if req.SiteID != "" {
		var existing struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			SSLURL string `json:"ssl_url"`
			URL    string `json:"url"`
		}
		err := doJSONRequest(ctx, n.HTTPClient, "netlify", http.MethodGet, n.BaseURL+"/sites/"+url.PathEscape(req.SiteID), token, nil, &existing)
		if err == nil && existing.ID != "" {
			u := existing.SSLURL
			if u == "" {
				u = existing.URL
			}
			return &SiteInfo{ID: existing.ID, Name: existing.Name, URL: u}, nil
		}
	}

	// 2. Buscar sitio existente del usuario con ese nombre.
	var list []struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		SSLURL string `json:"ssl_url"`
		URL    string `json:"url"`
	}
	if err := doJSONRequest(ctx, n.HTTPClient, "netlify", http.MethodGet, n.BaseURL+"/sites?name="+url.QueryEscape(req.Name), token, nil, &list); err == nil {
		for _, s := range list {
			if strings.EqualFold(s.Name, req.Name) {
				u := s.SSLURL
				if u == "" {
					u = s.URL
				}
				return &SiteInfo{ID: s.ID, Name: s.Name, URL: u}, nil
			}
		}
	}

	// 3. Crear sitio nuevo.
	var created struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		SSLURL string `json:"ssl_url"`
		URL    string `json:"url"`
	}
	if err := doJSONRequest(ctx, n.HTTPClient, "netlify", http.MethodPost, n.BaseURL+"/sites", token, map[string]any{"name": req.Name}, &created); err != nil {
		var pe *ProviderError
		if errors.As(err, &pe) && pe.StatusCode == http.StatusUnprocessableEntity {
			return nil, &ProviderError{
				Provider:   "netlify",
				Code:       ErrCodeSiteConflict,
				StatusCode: pe.StatusCode,
				Message:    fmt.Sprintf("el nombre %q ya está tomado en netlify.app por otra cuenta; probá con un nombre distinto", req.Name),
				Cause:      err,
			}
		}
		return nil, err
	}
	u := created.SSLURL
	if u == "" {
		u = created.URL
	}
	return &SiteInfo{ID: created.ID, Name: created.Name, URL: u}, nil
}

// Deploy sube exactamente la release congelada usando la API de file-digest de
// Netlify: si un archivo falla a medias, el deploy nunca se publica y el sitio
// en vivo no cambia (HE-2).
func (n *Netlify) Deploy(ctx context.Context, token string, site SiteInfo, releaseDir string, manifest []release.FileEntry) (*DeployResult, error) {
	if site.ID == "" {
		return nil, &ProviderError{Provider: "netlify", Code: ErrCodeNotFound, Message: "falta site.ID para desplegar en Netlify"}
	}
	digests := make(map[string]string, len(manifest))
	pathBySHA := make(map[string][]string, len(manifest))
	for _, f := range manifest {
		full := filepath.Join(releaseDir, filepath.FromSlash(f.Path))
		sum, _, err := sha1File(full)
		if err != nil {
			return nil, fmt.Errorf("netlify: leyendo %s: %w", f.Path, err)
		}
		webPath := "/" + strings.TrimPrefix(filepath.ToSlash(f.Path), "/")
		digests[webPath] = sum
		pathBySHA[sum] = append(pathBySHA[sum], webPath)
	}

	var dep struct {
		ID        string   `json:"id"`
		State     string   `json:"state"`
		Required  []string `json:"required"`
		SSLURL    string   `json:"ssl_url"`
		URL       string   `json:"url"`
		DeployURL string   `json:"deploy_ssl_url"`
	}
	if err := doJSONRequest(ctx, n.HTTPClient, "netlify", http.MethodPost,
		n.BaseURL+"/sites/"+url.PathEscape(site.ID)+"/deploys",
		token, map[string]any{"files": digests}, &dep); err != nil {
		return nil, err
	}

	uploaded := 0
	hc := n.HTTPClient
	if hc == nil {
		hc = defaultHTTPClient()
	}
	for _, reqSHA := range dep.Required {
		for _, webPath := range pathBySHA[reqSHA] {
			relPath := strings.TrimPrefix(webPath, "/")
			raw, err := os.ReadFile(filepath.Join(releaseDir, filepath.FromSlash(relPath)))
			if err != nil {
				return nil, fmt.Errorf("netlify: leyendo %s: %w", relPath, err)
			}
			escaped := escapeURLPathSegments(relPath)
			putURL := n.BaseURL + "/deploys/" + url.PathEscape(dep.ID) + "/files/" + escaped
			req, err := http.NewRequestWithContext(ctx, http.MethodPut, putURL, bytes.NewReader(raw))
			if err != nil {
				return nil, &ProviderError{Provider: "netlify", Code: ErrCodeNetwork, Message: err.Error(), Cause: err}
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/octet-stream")
			req.Header.Set("User-Agent", providerUserAgent)
			resp, err := hc.Do(req)
			if err != nil {
				return nil, &ProviderError{Provider: "netlify", Code: ErrCodeNetwork, Message: "error de red subiendo " + relPath, Cause: err}
			}
			respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			resp.Body.Close()
			if resp.StatusCode >= 300 {
				return nil, mapHTTPError("netlify", resp.StatusCode, respBody)
			}
			uploaded++
		}
	}

	// Confirmar brevemente que el deploy pase a ready (si el endpoint existe y no estaba ready ya).
	if dep.ID != "" && !strings.EqualFold(dep.State, "ready") {
		interval := n.PollInterval
		if interval <= 0 {
			interval = defaultNetlifyPollInterval
		}
		timeout := n.PollTimeout
		if timeout <= 0 {
			timeout = defaultNetlifyPollTimeout
		}
		deadline := time.Now().Add(timeout)
		for time.Now().Before(deadline) {
			var cur struct {
				State        string `json:"state"`
				SSLURL       string `json:"ssl_url"`
				URL          string `json:"url"`
				ErrorMessage string `json:"error_message"`
			}
			pErr := doJSONRequest(ctx, hc, "netlify", http.MethodGet, n.BaseURL+"/deploys/"+url.PathEscape(dep.ID), token, nil, &cur)
			if pErr != nil {
				if ErrorCode(pErr) == ErrCodeNotFound {
					break
				}
			} else {
				if cur.SSLURL != "" {
					dep.SSLURL = cur.SSLURL
				}
				if cur.URL != "" {
					dep.URL = cur.URL
				}
				st := strings.ToLower(strings.TrimSpace(cur.State))
				if st == "ready" {
					break
				}
				if st == "error" {
					msg := strings.TrimSpace(cur.ErrorMessage)
					if msg == "" {
						msg = "Netlify informó un error al finalizar el despliegue"
					}
					return nil, &ProviderError{Provider: "netlify", Code: ErrCodeAPI, Message: msg}
				}
			}
			select {
			case <-ctx.Done():
				return nil, &ProviderError{Provider: "netlify", Code: ErrCodeNetwork, Message: "se canceló esperando la confirmación de Netlify", Cause: ctx.Err()}
			case <-time.After(interval):
			}
		}
	}

	finalURL := site.URL
	if dep.SSLURL != "" {
		finalURL = dep.SSLURL
	} else if dep.URL != "" && finalURL == "" {
		finalURL = dep.URL
	}
	return &DeployResult{
		Provider:      "netlify",
		SiteID:        site.ID,
		SiteName:      site.Name,
		DeployID:      dep.ID,
		URL:           finalURL,
		UploadedFiles: uploaded,
		TotalFiles:    len(manifest),
		PreservedURL:  true,
	}, nil
}

func (n *Netlify) ListDeploys(ctx context.Context, token string, site SiteInfo) ([]DeployRecord, error) {
	var raw []struct {
		ID        string `json:"id"`
		CreatedAt string `json:"created_at"`
		State     string `json:"state"`
		SSLURL    string `json:"ssl_url"`
		DeployURL string `json:"deploy_ssl_url"`
	}
	if err := doJSONRequest(ctx, n.HTTPClient, "netlify", http.MethodGet,
		n.BaseURL+"/sites/"+url.PathEscape(site.ID)+"/deploys?per_page=15", token, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]DeployRecord, 0, len(raw))
	for i, d := range raw {
		u := d.DeployURL
		if u == "" {
			u = d.SSLURL
		}
		out = append(out, DeployRecord{
			ID:        d.ID,
			CreatedAt: d.CreatedAt,
			State:     d.State,
			URL:       u,
			Active:    i == 0 && d.State == "ready",
		})
	}
	return out, nil
}

func (n *Netlify) ActivateDeploy(ctx context.Context, token string, site SiteInfo, deployID string) (*DeployResult, error) {
	var restored struct {
		ID     string `json:"id"`
		SSLURL string `json:"ssl_url"`
		URL    string `json:"url"`
	}
	if err := doJSONRequest(ctx, n.HTTPClient, "netlify", http.MethodPost,
		n.BaseURL+"/sites/"+url.PathEscape(site.ID)+"/deploys/"+url.PathEscape(deployID)+"/restore",
		token, map[string]any{}, &restored); err != nil {
		return nil, err
	}
	u := site.URL
	if restored.SSLURL != "" {
		u = restored.SSLURL
	} else if restored.URL != "" && u == "" {
		u = restored.URL
	}
	id := restored.ID
	if id == "" {
		id = deployID
	}
	return &DeployResult{
		Provider:     "netlify",
		SiteID:       site.ID,
		SiteName:     site.Name,
		DeployID:     id,
		URL:          u,
		PreservedURL: true,
	}, nil
}

func escapeURLPathSegments(rel string) string {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}
