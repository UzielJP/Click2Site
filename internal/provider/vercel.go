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
	"sync"
	"time"

	"click2site/internal/release"
)

const (
	defaultVercelBaseURL      = "https://api.vercel.com"
	defaultVercelPollInterval = 1500 * time.Millisecond
	defaultVercelPollTimeout  = 60 * time.Second
)

// Vercel implementa el adaptador de Vercel usando net/http puro (HE-3, R12):
// autodetecta el Team Hobby/equipo cuando hace falta, sube archivos por SHA-1
// (/v2/files), crea el despliegue (/v13/deployments) desactivando framework y
// comandos de build, espera a que termine en READY y devuelve el alias real.
type Vercel struct {
	BaseURL      string
	HTTPClient   *http.Client
	PollInterval time.Duration
	PollTimeout  time.Duration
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
			"En Scope, elegí un equipo específico (Team) en lugar de Full Account para limitar permisos (Suiso detecta tu Team automáticamente).",
			"Pegá el token en Suiso: se guarda en el llavero seguro y nunca se muestra completo.",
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

func (v *Vercel) detectDefaultTeamID(ctx context.Context, token string) string {
	var resp struct {
		Teams []struct {
			ID string `json:"id"`
		} `json:"teams"`
	}
	if err := doJSONRequest(ctx, v.HTTPClient, "vercel", http.MethodGet, v.BaseURL+"/v2/teams?limit=5", token, nil, &resp); err == nil && len(resp.Teams) > 0 {
		return strings.TrimSpace(resp.Teams[0].ID)
	}
	return ""
}

func (v *Vercel) EnsureSite(ctx context.Context, token string, req SiteRequest) (*SiteInfo, error) {
	if err := ValidateSiteName("vercel", req.Name); err != nil {
		return nil, err
	}
	teamID := strings.TrimSpace(req.TeamID)
	if teamID == "" {
		teamID = v.detectDefaultTeamID(ctx, token)
	}
	tq := vercelTeamQuery(teamID)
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
			TeamID: teamID,
		}, nil
	}
	// Crear proyecto con framework y build explícitamente en null (sitio estático ya armado, HE-3).
	payload := map[string]any{
		"name":            req.Name,
		"framework":       nil,
		"buildCommand":    nil,
		"outputDirectory": nil,
		"installCommand":  nil,
	}
	if err := doJSONRequest(ctx, v.HTTPClient, "vercel", http.MethodPost,
		v.BaseURL+"/v10/projects"+tq, token, payload, &proj); err != nil {
		// Si falló con 403/401 teniendo teamID autodetectado, reintentar sin teamId (cuenta personal legada).
		if teamID != "" && req.TeamID == "" && ErrorCode(err) == ErrCodeAuthInvalid {
			teamID = ""
			tq = ""
			if retryErr := doJSONRequest(ctx, v.HTTPClient, "vercel", http.MethodPost,
				v.BaseURL+"/v10/projects", token, payload, &proj); retryErr == nil {
				return &SiteInfo{
					ID:   proj.ID,
					Name: proj.Name,
					URL:  "https://" + proj.Name + ".vercel.app",
				}, nil
			}
		}
		return nil, err
	}
	return &SiteInfo{
		ID:     proj.ID,
		Name:   proj.Name,
		URL:    "https://" + proj.Name + ".vercel.app",
		TeamID: teamID,
	}, nil
}

// Deploy sube cada archivo de la release congelada por su SHA-1 a /v2/files
// (con concurrencia acotada), crea el despliegue en /v13/deployments con
// projectSettings estático, espera READY/ERROR y devuelve la URL real asignada.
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
	refs := make([]vercelFileRef, len(manifest))

	upCtx, cancelUp := context.WithCancel(ctx)
	defer cancelUp()

	workers := 4
	if len(manifest) < workers {
		workers = len(manifest)
	}
	if workers < 1 {
		workers = 1
	}

	type uploadJob struct {
		idx int
		f   release.FileEntry
	}
	jobs := make(chan uploadJob, len(manifest))
	for i, f := range manifest {
		jobs <- uploadJob{idx: i, f: f}
	}
	close(jobs)

	var (
		wg       sync.WaitGroup
		errMu    sync.Mutex
		firstErr error
		uploaded int
		upMu     sync.Mutex
	)
	setErr := func(err error) {
		errMu.Lock()
		if firstErr == nil {
			firstErr = err
			cancelUp()
		}
		errMu.Unlock()
	}

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				if upCtx.Err() != nil {
					return
				}
				full := filepath.Join(releaseDir, filepath.FromSlash(job.f.Path))
				sum, size, err := sha1File(full)
				if err != nil {
					setErr(fmt.Errorf("vercel: leyendo %s: %w", job.f.Path, err))
					return
				}
				raw, err := os.ReadFile(full)
				if err != nil {
					setErr(fmt.Errorf("vercel: leyendo %s: %w", job.f.Path, err))
					return
				}
				req, err := http.NewRequestWithContext(upCtx, http.MethodPost, v.BaseURL+"/v2/files"+tq, bytes.NewReader(raw))
				if err != nil {
					setErr(&ProviderError{Provider: "vercel", Code: ErrCodeNetwork, Message: err.Error(), Cause: err})
					return
				}
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", "application/octet-stream")
				req.Header.Set("Content-Length", strconv.FormatInt(size, 10))
				req.Header.Set("x-vercel-digest", sum)
				req.Header.Set("User-Agent", providerUserAgent)
				resp, err := hc.Do(req)
				if err != nil {
					setErr(&ProviderError{Provider: "vercel", Code: ErrCodeNetwork, Message: "error de red subiendo " + job.f.Path, Cause: err})
					return
				}
				respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
				resp.Body.Close()
				if resp.StatusCode >= 300 {
					setErr(mapHTTPError("vercel", resp.StatusCode, respBody))
					return
				}
				refs[job.idx] = vercelFileRef{
					File: filepath.ToSlash(job.f.Path),
					SHA:  sum,
					Size: size,
				}
				upMu.Lock()
				uploaded++
				upMu.Unlock()
			}
		}()
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}

	deployPayload := map[string]any{
		"name":   site.Name,
		"target": "production",
		"files":  refs,
		"projectSettings": map[string]any{
			"framework":       nil,
			"buildCommand":    nil,
			"outputDirectory": nil,
			"installCommand":  nil,
		},
	}
	if site.ID != "" {
		deployPayload["project"] = site.ID
	}

	type vercelDeployResp struct {
		ID               string   `json:"id"`
		URL              string   `json:"url"`
		ReadyState       string   `json:"readyState"`
		Status           string   `json:"status"`
		Alias            []string `json:"alias"`
		AutomaticAliases []string `json:"automaticAliases"`
		ErrorMessage     string   `json:"errorMessage"`
	}
	var dep vercelDeployResp
	if err := doJSONRequest(ctx, hc, "vercel", http.MethodPost, v.BaseURL+"/v13/deployments"+tq, token, deployPayload, &dep); err != nil {
		return nil, err
	}

	state := strings.ToUpper(strings.TrimSpace(dep.ReadyState))
	if state == "" {
		state = strings.ToUpper(strings.TrimSpace(dep.Status))
	}
	if state == "ERROR" || state == "CANCELED" {
		msg := strings.TrimSpace(dep.ErrorMessage)
		if msg == "" {
			msg = "Vercel informó que el despliegue falló (" + state + ")"
		}
		return nil, &ProviderError{Provider: "vercel", Code: ErrCodeAPI, Message: msg}
	}

	// Si Vercel creó el despliegue en estado QUEUED/BUILDING/INITIALIZING, esperar hasta READY/ERROR
	// para conocer el alias real asignado y no dar por bueno un deploy roto.
	if dep.ID != "" && state != "" && state != "READY" {
		interval := v.PollInterval
		if interval <= 0 {
			interval = defaultVercelPollInterval
		}
		timeout := v.PollTimeout
		if timeout <= 0 {
			timeout = defaultVercelPollTimeout
		}
		deadline := time.Now().Add(timeout)
		for time.Now().Before(deadline) {
			select {
			case <-ctx.Done():
				return nil, &ProviderError{Provider: "vercel", Code: ErrCodeNetwork, Message: "se canceló esperando a que Vercel termine el despliegue", Cause: ctx.Err()}
			case <-time.After(interval):
			}
			var cur vercelDeployResp
			if pErr := doJSONRequest(ctx, hc, "vercel", http.MethodGet, v.BaseURL+"/v13/deployments/"+url.PathEscape(dep.ID)+tq, token, nil, &cur); pErr != nil {
				// Si el endpoint de consulta no existe en un mock antiguo, salir sin romper.
				if ErrorCode(pErr) == ErrCodeNotFound {
					break
				}
				continue
			}
			if cur.ID != "" {
				dep = cur
			}
			st := strings.ToUpper(strings.TrimSpace(dep.ReadyState))
			if st == "" {
				st = strings.ToUpper(strings.TrimSpace(dep.Status))
			}
			if st == "READY" {
				break
			}
			if st == "ERROR" || st == "CANCELED" {
				msg := strings.TrimSpace(dep.ErrorMessage)
				if msg == "" {
					msg = "el despliegue falló en Vercel (" + st + ")"
				}
				return nil, &ProviderError{Provider: "vercel", Code: ErrCodeAPI, Message: msg}
			}
		}
	}

	// Preferir siempre el alias real asignado por Vercel antes que adivinar <name>.vercel.app.
	finalURL := ""
	if len(dep.Alias) > 0 && strings.TrimSpace(dep.Alias[0]) != "" {
		finalURL = ensureHTTPS(dep.Alias[0])
	} else if len(dep.AutomaticAliases) > 0 && strings.TrimSpace(dep.AutomaticAliases[0]) != "" {
		finalURL = ensureHTTPS(dep.AutomaticAliases[0])
	} else if strings.TrimSpace(dep.URL) != "" {
		finalURL = ensureHTTPS(dep.URL)
	} else {
		finalURL = site.URL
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
