package provider

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"click2site/internal/release"
)

const defaultVercelBaseURL = "https://api.vercel.com"

// Vercel implementa el adaptador de Vercel usando net/http puro (HE-3, R12):
// sube archivos por hash SHA-1 (/v2/files), crea el despliegue (/v13/deployments)
// desactivando explícitamente la detección de framework (framework: null) y
// soporta selección de proyecto y rollback.
type Vercel struct {
	BaseURL    string
	HTTPClient *http.Client
}

func NewVercel(baseURL string) *Vercel {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultVercelBaseURL
	}
	return &Vercel{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		HTTPClient: defaultHTTPClient(),
	}
}

func (v *Vercel) Name() string        { return "vercel" }
func (v *Vercel) DisplayName() string { return "Vercel" }

func (v *Vercel) Guide() ConnectionGuide {
	return ConnectionGuide{
		Provider:    "vercel",
		DisplayName: "Vercel",
		TokenURL:    "https://vercel.com/account/tokens",
		RevokeURL:   "https://vercel.com/account/tokens",
		Steps: []string{
			"Abrí Vercel en tu navegador e iniciá sesión (podés entrar con Google, GitHub o correo).",
			"Entrá en Account Settings -> Tokens y tocá «Create Token».",
			"En Scope, elegí un equipo específico (Team) en lugar de Full Account para limitar permisos.",
			"Pegá el token en Click2Site: se guarda en el llavero seguro y nunca se muestra completo.",
		},
		ScopeWarning:          "Vercel permite limitar el token a un solo equipo (Team) al crearlo. Si elegís «Full Account», tendrá acceso amplio a toda tu cuenta; podés revocarlo desde vercel.com/account/tokens.",
		CanScopeToTeam:        true,
		FreeTierNotice:        "Condición verificada del plan gratuito Hobby de Vercel: está limitado estrictamente a uso personal y NO comercial (proyectos comerciales requieren plan Pro).",
		OAuthSupported:        true,
		OAuthClientConfigured: HasBuiltInOAuthClient("vercel"),
		OAuthNote:             "Sign in with Vercel soporta OAuth 2.0 + PKCE sin secreto (requiere registrar una App en Team Settings -> Apps). Como el formulario manual solo pide nombre, Scope (cuenta o Team) y expiración, el botón directo arriba es muy rápido.",
		ThirdPartyNotice:      ThirdPartyNotice("Vercel"),
		SecretKeyName:         SecretName("vercel"),
	}
}

func (v *Vercel) Capabilities() Capabilities {
	c, _ := LookupCapability("vercel")
	return c
}

func (v *Vercel) ValidateTokenFormat(token string) error {
	t := strings.TrimSpace(token)
	if len(t) < 20 {
		return &ProviderError{Provider: "vercel", Code: ErrCodeInvalidToken, Message: "el token de Vercel parece demasiado corto"}
	}
	if strings.ContainsAny(t, " \t\r\n") {
		return &ProviderError{Provider: "vercel", Code: ErrCodeInvalidToken, Message: "el token de Vercel no puede contener espacios ni saltos de línea"}
	}
	return nil
}

func (v *Vercel) ValidateCredential(ctx context.Context, token string) (*CredentialInfo, error) {
	if err := v.ValidateTokenFormat(token); err != nil {
		return nil, err
	}
	var resp struct {
		User struct {
			ID       string `json:"id"`
			UID      string `json:"uid"`
			Username string `json:"username"`
			Email    string `json:"email"`
		} `json:"user"`
	}
	if err := doJSONRequest(ctx, v.HTTPClient, "vercel", http.MethodGet, v.BaseURL+"/v2/user", token, nil, &resp); err != nil {
		return nil, err
	}
	id := resp.User.ID
	if id == "" {
		id = resp.User.UID
	}
	return &CredentialInfo{
		Provider:    "vercel",
		AccountID:   id,
		AccountName: resp.User.Username,
		Email:       resp.User.Email,
		Verified:    true,
	}, nil
}

func vercelTeamQuery(teamID string) string {
	if strings.TrimSpace(teamID) == "" {
		return ""
	}
	return "?teamId=" + url.QueryEscape(strings.TrimSpace(teamID))
}

func (v *Vercel) EnsureSite(ctx context.Context, token string, req SiteRequest) (*SiteInfo, error) {
	if err := ValidateSiteName("vercel", req.Name); err != nil {
		return nil, err
	}
	tq := vercelTeamQuery(req.TeamID)
	var proj struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	err := doJSONRequest(ctx, v.HTTPClient, "vercel", http.MethodGet,
		v.BaseURL+"/v9/projects/"+url.PathEscape(req.Name)+tq, token, nil, &proj)
	if err == nil && proj.ID != "" {
		return &SiteInfo{
			ID:     proj.ID,
			Name:   proj.Name,
			URL:    "https://" + proj.Name + ".vercel.app",
			TeamID: req.TeamID,
		}, nil
	}
	// Crear proyecto con framework explícitamente en null (estáticos ya armados, HE-3).
	payload := map[string]any{
		"name":      req.Name,
		"framework": nil,
	}
	if err := doJSONRequest(ctx, v.HTTPClient, "vercel", http.MethodPost,
		v.BaseURL+"/v10/projects"+tq, token, payload, &proj); err != nil {
		return nil, err
	}
	return &SiteInfo{
		ID:     proj.ID,
		Name:   proj.Name,
		URL:    "https://" + proj.Name + ".vercel.app",
		TeamID: req.TeamID,
	}, nil
}

// Deploy sube cada archivo de la release congelada por su SHA-1 a /v2/files y
// luego crea el despliegue en /v13/deployments con projectSettings.framework=null.
// Si falla la subida de cualquier archivo, nunca se crea el despliegue y el sitio
// en producción no cambia (HE-3).
func (v *Vercel) Deploy(ctx context.Context, token string, site SiteInfo, releaseDir string, manifest []release.FileEntry) (*DeployResult, error) {
	type vercelFileRef struct {
		File string `json:"file"`
		SHA  string `json:"sha"`
		Size int64  `json:"size"`
	}
	hc := v.HTTPClient
	if hc == nil {
		hc = defaultHTTPClient()
	}
	tq := vercelTeamQuery(site.TeamID)
	refs := make([]vercelFileRef, 0, len(manifest))
	uploaded := 0

	for _, f := range manifest {
		full := filepath.Join(releaseDir, filepath.FromSlash(f.Path))
		sum, size, err := sha1File(full)
		if err != nil {
			return nil, fmt.Errorf("vercel: leyendo %s: %w", f.Path, err)
		}
		raw, err := os.ReadFile(full)
		if err != nil {
			return nil, fmt.Errorf("vercel: leyendo %s: %w", f.Path, err)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.BaseURL+"/v2/files"+tq, bytes.NewReader(raw))
		if err != nil {
			return nil, &ProviderError{Provider: "vercel", Code: ErrCodeNetwork, Message: err.Error(), Cause: err}
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/octet-stream")
		req.Header.Set("Content-Length", strconv.FormatInt(size, 10))
		req.Header.Set("x-vercel-digest", sum)
		req.Header.Set("User-Agent", "Click2Site/1.0")
		resp, err := hc.Do(req)
		if err != nil {
			return nil, &ProviderError{Provider: "vercel", Code: ErrCodeNetwork, Message: "error de red subiendo " + f.Path, Cause: err}
		}
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if resp.StatusCode >= 300 {
			return nil, mapHTTPError("vercel", resp.StatusCode, respBody)
		}
		uploaded++
		refs = append(refs, vercelFileRef{
			File: filepath.ToSlash(f.Path),
			SHA:  sum,
			Size: size,
		})
	}

	deployPayload := map[string]any{
		"name":   site.Name,
		"target": "production",
		"files":  refs,
		"projectSettings": map[string]any{
			"framework": nil,
		},
	}
	if site.ID != "" {
		deployPayload["project"] = site.ID
	}

	var dep struct {
		ID    string   `json:"id"`
		URL   string   `json:"url"`
		Alias []string `json:"alias"`
	}
	if err := doJSONRequest(ctx, hc, "vercel", http.MethodPost, v.BaseURL+"/v13/deployments"+tq, token, deployPayload, &dep); err != nil {
		return nil, err
	}

	finalURL := site.URL
	if len(dep.Alias) > 0 && dep.Alias[0] != "" {
		finalURL = ensureHTTPS(dep.Alias[0])
	} else if finalURL == "" && dep.URL != "" {
		finalURL = ensureHTTPS(dep.URL)
	}
	return &DeployResult{
		Provider:      "vercel",
		SiteID:        site.ID,
		SiteName:      site.Name,
		DeployID:      dep.ID,
		URL:           finalURL,
		UploadedFiles: uploaded,
		TotalFiles:    len(manifest),
		PreservedURL:  true,
	}, nil
}

func (v *Vercel) ListDeploys(ctx context.Context, token string, site SiteInfo) ([]DeployRecord, error) {
	q := url.Values{}
	if site.ID != "" {
		q.Set("projectId", site.ID)
	}
	if site.TeamID != "" {
		q.Set("teamId", site.TeamID)
	}
	q.Set("target", "production")
	q.Set("limit", "15")

	var resp struct {
		Deployments []struct {
			UID       string `json:"uid"`
			ID        string `json:"id"`
			URL       string `json:"url"`
			State     string `json:"state"`
			CreatedAt int64  `json:"createdAt"`
		} `json:"deployments"`
	}
	if err := doJSONRequest(ctx, v.HTTPClient, "vercel", http.MethodGet, v.BaseURL+"/v6/deployments?"+q.Encode(), token, nil, &resp); err != nil {
		return nil, err
	}
	out := make([]DeployRecord, 0, len(resp.Deployments))
	for i, d := range resp.Deployments {
		id := d.UID
		if id == "" {
			id = d.ID
		}
		out = append(out, DeployRecord{
			ID:        id,
			CreatedAt: strconv.FormatInt(d.CreatedAt, 10),
			State:     strings.ToLower(d.State),
			URL:       ensureHTTPS(d.URL),
			Active:    i == 0,
		})
	}
	return out, nil
}

func (v *Vercel) ActivateDeploy(ctx context.Context, token string, site SiteInfo, deployID string) (*DeployResult, error) {
	tq := vercelTeamQuery(site.TeamID)
	projKey := site.ID
	if projKey == "" {
		projKey = site.Name
	}
	if err := doJSONRequest(ctx, v.HTTPClient, "vercel", http.MethodPost,
		v.BaseURL+"/v9/projects/"+url.PathEscape(projKey)+"/rollback/"+url.PathEscape(deployID)+tq,
		token, map[string]any{}, nil); err != nil {
		return nil, err
	}
	return &DeployResult{
		Provider:     "vercel",
		SiteID:       site.ID,
		SiteName:     site.Name,
		DeployID:     deployID,
		URL:          site.URL,
		PreservedURL: true,
	}, nil
}

func ensureHTTPS(hostOrURL string) string {
	s := strings.TrimSpace(hostOrURL)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		return s
	}
	return "https://" + s
}
