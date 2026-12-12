package provider

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"click2site/internal/release"
)

const defaultCloudflareBaseURL = "https://api.cloudflare.com/client/v4"

var cfGlobalAPIKeyRe = regexp.MustCompile(`^[0-9a-fA-F]{37}$`)

// CloudflareWorkers implementa HE-4 sobre Cloudflare Workers Static Assets
// (el producto vigente recomendado oficialmente por Cloudflare para sitios
// estáticos en reemplazo de la subida directa de Pages), usando únicamente
// net/http y API Token con permisos mínimos (nunca Global API Key).
type CloudflareWorkers struct {
	BaseURL    string
	HTTPClient *http.Client
}

func NewCloudflareWorkers(baseURL string) *CloudflareWorkers {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultCloudflareBaseURL
	}
	return &CloudflareWorkers{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		HTTPClient: defaultHTTPClient(),
	}
}

func (c *CloudflareWorkers) Name() string        { return "cloudflare-workers" }
func (c *CloudflareWorkers) DisplayName() string { return "Cloudflare Workers (Static Assets)" }

// CloudflareWorkersTokenTemplateURL devuelve la API Token Template URL oficial
// de Cloudflare con el nombre y permisos mínimos precargados (Workers Scripts:
// Edit + Account Settings: Read) para crear el token en 2 clics sin buscar menús
// ni registrar una app central.
func CloudflareWorkersTokenTemplateURL() string {
	perms, _ := json.Marshal([]map[string]string{
		{"key": "workers_scripts", "type": "edit"},
		{"key": "account_settings", "type": "read"},
	})
	q := url.Values{}
	q.Set("permissionGroupKeys", string(perms))
	q.Set("accountId", "*")
	q.Set("zoneId", "all")
	q.Set("name", "Click2Site-Workers")
	return "https://dash.cloudflare.com/profile/api-tokens?" + q.Encode()
}

func (c *CloudflareWorkers) Guide() ConnectionGuide {
	return ConnectionGuide{
		Provider:          "cloudflare-workers",
		DisplayName:       "Cloudflare Workers (Static Assets)",
		TokenURL:          CloudflareWorkersTokenTemplateURL(),
		TokenURLPrefilled: true,
		RevokeURL:         "https://dash.cloudflare.com/profile/api-tokens",
		Steps: []string{
			"Tocá el botón para abrir el enlace prearmado de Cloudflare e iniciá sesión (podés entrar con Google, Apple, GitHub o correo).",
			"El formulario ya viene prellenado con el nombre «Click2Site-Workers» y los permisos mínimos exactos (Workers Scripts: Edit + Account Settings: Read): solo tocá «Continue to summary» → «Create Token».",
			"Copiá el API Token generado y pegalo acá (nunca pegues tu Global API Key de 37 caracteres: Click2Site la rechaza automáticamente).",
		},
		ScopeWarning:          "Este enlace prearmado solicita solo permisos mínimos (Workers Scripts:Edit y Account Settings:Read). Nunca uses tu Global API Key; podés revocar el token en dash.cloudflare.com/profile/api-tokens.",
		CanScopeToTeam:        true,
		FreeTierNotice:        "Cloudflare recomienda Workers Static Assets para todos los sitios estáticos nuevos (sujeto a límites vigentes del plan gratuito en developers.cloudflare.com).",
		OAuthSupported:        true,
		OAuthClientConfigured: HasBuiltInOAuthClient("cloudflare-workers"),
		OAuthNote:             "Cloudflare soporta Self-Managed OAuth Clients con PKCE S256 sin secreto (dash.cloudflare.com/oauth2/auth). Para habilitarlo a terceros exige registrar un cliente OAuth Público y verificar un dominio propio por DNS TXT; mientras tanto el enlace prearmado arriba funciona sin registrar nada.",
		ThirdPartyNotice:      ThirdPartyNotice("Cloudflare Workers"),
		SecretKeyName:         SecretName("cloudflare-workers"),
	}
}

func (c *CloudflareWorkers) Capabilities() Capabilities {
	capInfo, _ := LookupCapability("cloudflare-workers")
	return capInfo
}

func (c *CloudflareWorkers) ValidateTokenFormat(token string) error {
	t := strings.TrimSpace(token)
	if t == "" {
		return &ProviderError{Provider: "cloudflare-workers", Code: ErrCodeInvalidToken, Message: "el API Token de Cloudflare está vacío"}
	}
	if cfGlobalAPIKeyRe.MatchString(t) {
		return &ProviderError{
			Provider: "cloudflare-workers",
			Code:     ErrCodeInvalidToken,
			Message:  "parece ser una Global API Key de Cloudflare (37 caracteres hexadecimales). Click2Site nunca pide ni acepta Global API Key; creá un API Token acotado a Workers Scripts:Edit",
		}
	}
	if len(t) < 20 || strings.ContainsAny(t, " \t\r\n") {
		return &ProviderError{Provider: "cloudflare-workers", Code: ErrCodeInvalidToken, Message: "formato de API Token de Cloudflare inválido"}
	}
	return nil
}

func (c *CloudflareWorkers) ValidateCredential(ctx context.Context, token string) (*CredentialInfo, error) {
	if err := c.ValidateTokenFormat(token); err != nil {
		return nil, err
	}
	var verify struct {
		Success bool `json:"success"`
		Result  struct {
			Status string `json:"status"`
		} `json:"result"`
	}
	if err := doJSONRequest(ctx, c.HTTPClient, "cloudflare-workers", http.MethodGet, c.BaseURL+"/user/tokens/verify", token, nil, &verify); err != nil {
		return nil, err
	}
	if !verify.Success || strings.ToLower(verify.Result.Status) != "active" {
		return nil, &ProviderError{Provider: "cloudflare-workers", Code: ErrCodeAuthInvalid, Message: "el API Token de Cloudflare no está activo"}
	}

	var accts struct {
		Success bool `json:"success"`
		Result  []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"result"`
	}
	accountID, accountName := "", ""
	if err := doJSONRequest(ctx, c.HTTPClient, "cloudflare-workers", http.MethodGet, c.BaseURL+"/accounts?per_page=5", token, nil, &accts); err == nil && len(accts.Result) > 0 {
		accountID = accts.Result[0].ID
		accountName = accts.Result[0].Name
	}
	return &CredentialInfo{
		Provider:    "cloudflare-workers",
		AccountID:   accountID,
		AccountName: accountName,
		Verified:    true,
	}, nil
}

func (c *CloudflareWorkers) EnsureSite(ctx context.Context, token string, req SiteRequest) (*SiteInfo, error) {
	if err := ValidateSiteName("cloudflare-workers", req.Name); err != nil {
		return nil, err
	}
	accountID := strings.TrimSpace(req.AccountID)
	if accountID == "" {
		cred, err := c.ValidateCredential(ctx, token)
		if err != nil {
			return nil, err
		}
		accountID = cred.AccountID
	}
	if accountID == "" {
		return nil, &ProviderError{Provider: "cloudflare-workers", Code: ErrCodeAuthInvalid, Message: "no se pudo detectar ninguna cuenta de Cloudflare para este token"}
	}
	subdomain := req.Name
	var subResp struct {
		Success bool `json:"success"`
		Result  struct {
			Subdomain string `json:"subdomain"`
		} `json:"result"`
	}
	if err := doJSONRequest(ctx, c.HTTPClient, "cloudflare-workers", http.MethodGet,
		c.BaseURL+"/accounts/"+url.PathEscape(accountID)+"/workers/subdomain", token, nil, &subResp); err == nil && subResp.Result.Subdomain != "" {
		subdomain = req.Name + "." + subResp.Result.Subdomain
	}
	return &SiteInfo{
		ID:        req.Name,
		Name:      req.Name,
		AccountID: accountID,
		URL:       "https://" + subdomain + ".workers.dev",
	}, nil
}

// Deploy implementa la subida directa oficial de Workers Static Assets:
//  1. POST /accounts/{id}/workers/scripts/{name}/assets-upload-session (manifiesto hash 32-hex + tamaño)
//  2. POST /accounts/{id}/workers/assets/upload?base64=true con Bearer JWT de sesión (multipart por bucket)
//  3. PUT  /accounts/{id}/workers/scripts/{name} adjuntando el completion JWT de assets.
func (c *CloudflareWorkers) Deploy(ctx context.Context, token string, site SiteInfo, releaseDir string, manifest []release.FileEntry) (*DeployResult, error) {
	if site.AccountID == "" || site.Name == "" {
		return nil, &ProviderError{Provider: "cloudflare-workers", Code: ErrCodeNotFound, Message: "faltan accountId o nombre de script para desplegar en Cloudflare"}
	}
	type assetMeta struct {
		Hash string `json:"hash"`
		Size int64  `json:"size"`
	}
	assetManifest := make(map[string]assetMeta, len(manifest))
	fileByHash := make(map[string]string, len(manifest))

	for _, f := range manifest {
		full := filepath.Join(releaseDir, filepath.FromSlash(f.Path))
		raw, err := os.ReadFile(full)
		if err != nil {
			return nil, fmt.Errorf("cloudflare-workers: leyendo %s: %w", f.Path, err)
		}
		sum := sha256.Sum256(raw)
		hash32 := hex.EncodeToString(sum[:16])
		webPath := "/" + strings.TrimPrefix(filepath.ToSlash(f.Path), "/")
		assetManifest[webPath] = assetMeta{Hash: hash32, Size: int64(len(raw))}
		fileByHash[hash32] = full
	}

	// Paso 1: iniciar sesión de subida de assets.
	var sessResp struct {
		Success bool `json:"success"`
		Result  struct {
			JWT     string     `json:"jwt"`
			Buckets [][]string `json:"buckets"`
		} `json:"result"`
	}
	sessURL := c.BaseURL + "/accounts/" + url.PathEscape(site.AccountID) + "/workers/scripts/" + url.PathEscape(site.Name) + "/assets-upload-session"
	if err := doJSONRequest(ctx, c.HTTPClient, "cloudflare-workers", http.MethodPost, sessURL, token, map[string]any{"manifest": assetManifest}, &sessResp); err != nil {
		return nil, err
	}

	completionJWT := sessResp.Result.JWT
	uploaded := 0
	hc := c.HTTPClient
	if hc == nil {
		hc = defaultHTTPClient()
	}

	// Paso 2: subir cada bucket faltante usando el JWT de sesión (base64 multipart).
	uploadURL := c.BaseURL + "/accounts/" + url.PathEscape(site.AccountID) + "/workers/assets/upload?base64=true"
	for _, bucket := range sessResp.Result.Buckets {
		if len(bucket) == 0 {
			continue
		}
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		for _, h := range bucket {
			full := fileByHash[h]
			raw, err := os.ReadFile(full)
			if err != nil {
				return nil, fmt.Errorf("cloudflare-workers: leyendo hash %s: %w", h, err)
			}
			ct := mime.TypeByExtension(filepath.Ext(full))
			if ct == "" {
				ct = "application/octet-stream"
			}
			hdr := textproto.MIMEHeader{}
			hdr.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, h, h))
			hdr.Set("Content-Type", ct)
			part, err := mw.CreatePart(hdr)
			if err != nil {
				return nil, err
			}
			if _, err := part.Write([]byte(base64.StdEncoding.EncodeToString(raw))); err != nil {
				return nil, err
			}
			uploaded++
		}
		if err := mw.Close(); err != nil {
			return nil, err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, uploadURL, &body)
		if err != nil {
			return nil, &ProviderError{Provider: "cloudflare-workers", Code: ErrCodeNetwork, Message: err.Error(), Cause: err}
		}
		req.Header.Set("Authorization", "Bearer "+sessResp.Result.JWT)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("User-Agent", "Click2Site/1.0")
		resp, err := hc.Do(req)
		if err != nil {
			return nil, &ProviderError{Provider: "cloudflare-workers", Code: ErrCodeNetwork, Message: "error de red subiendo assets a Cloudflare", Cause: err}
		}
		respData, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		if resp.StatusCode >= 300 {
			return nil, mapHTTPError("cloudflare-workers", resp.StatusCode, respData)
		}
		var upResp struct {
			Result struct {
				JWT string `json:"jwt"`
			} `json:"result"`
		}
		if json.Unmarshal(respData, &upResp) == nil && upResp.Result.JWT != "" {
			completionJWT = upResp.Result.JWT
		}
	}

	// Paso 3: publicar atómicamente el Worker con sus assets adjuntos.
	var putBody bytes.Buffer
	mw := multipart.NewWriter(&putBody)
	metaJSON, _ := json.Marshal(map[string]any{
		"main_module":        "worker.mjs",
		"compatibility_date": "2026-01-01",
		"assets": map[string]any{
			"jwt": completionJWT,
		},
	})
	metaHdr := textproto.MIMEHeader{}
	metaHdr.Set("Content-Disposition", `form-data; name="metadata"`)
	metaHdr.Set("Content-Type", "application/json")
	mp, err := mw.CreatePart(metaHdr)
	if err != nil {
		return nil, err
	}
	_, _ = mp.Write(metaJSON)

	modHdr := textproto.MIMEHeader{}
	modHdr.Set("Content-Disposition", `form-data; name="worker.mjs"; filename="worker.mjs"`)
	modHdr.Set("Content-Type", "application/javascript+module")
	modPart, err := mw.CreatePart(modHdr)
	if err != nil {
		return nil, err
	}
	_, _ = modPart.Write([]byte("export default { async fetch(req, env) { return env.ASSETS.fetch(req); } };\n"))
	if err := mw.Close(); err != nil {
		return nil, err
	}

	scriptURL := c.BaseURL + "/accounts/" + url.PathEscape(site.AccountID) + "/workers/scripts/" + url.PathEscape(site.Name)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, scriptURL, &putBody)
	if err != nil {
		return nil, &ProviderError{Provider: "cloudflare-workers", Code: ErrCodeNetwork, Message: err.Error(), Cause: err}
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("User-Agent", "Click2Site/1.0")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, &ProviderError{Provider: "cloudflare-workers", Code: ErrCodeNetwork, Message: "error de red finalizando Worker en Cloudflare", Cause: err}
	}
	respData, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, mapHTTPError("cloudflare-workers", resp.StatusCode, respData)
	}
	var deployResp struct {
		Result struct {
			ID string `json:"id"`
		} `json:"result"`
	}
	_ = json.Unmarshal(respData, &deployResp)
	depID := deployResp.Result.ID
	if depID == "" {
		depID = "cf-" + site.Name
	}

	return &DeployResult{
		Provider:      "cloudflare-workers",
		SiteID:        site.Name,
		SiteName:      site.Name,
		DeployID:      depID,
		URL:           site.URL,
		UploadedFiles: uploaded,
		TotalFiles:    len(manifest),
		PreservedURL:  true,
	}, nil
}

func (c *CloudflareWorkers) ListDeploys(ctx context.Context, token string, site SiteInfo) ([]DeployRecord, error) {
	var resp struct {
		Result struct {
			Items []struct {
				ID        string `json:"id"`
				CreatedOn string `json:"created_on"`
			} `json:"items"`
		} `json:"result"`
	}
	u := c.BaseURL + "/accounts/" + url.PathEscape(site.AccountID) + "/workers/scripts/" + url.PathEscape(site.Name) + "/versions"
	if err := doJSONRequest(ctx, c.HTTPClient, "cloudflare-workers", http.MethodGet, u, token, nil, &resp); err != nil {
		return nil, err
	}
	out := make([]DeployRecord, 0, len(resp.Result.Items))
	for i, it := range resp.Result.Items {
		out = append(out, DeployRecord{
			ID:        it.ID,
			CreatedAt: it.CreatedOn,
			State:     "ready",
			URL:       site.URL,
			Active:    i == 0,
		})
	}
	return out, nil
}

func (c *CloudflareWorkers) ActivateDeploy(ctx context.Context, token string, site SiteInfo, deployID string) (*DeployResult, error) {
	u := c.BaseURL + "/accounts/" + url.PathEscape(site.AccountID) + "/workers/scripts/" + url.PathEscape(site.Name) + "/deployments"
	payload := map[string]any{
		"strategy": "percentage",
		"versions": []map[string]any{
			{"version_id": deployID, "percentage": 100},
		},
	}
	if err := doJSONRequest(ctx, c.HTTPClient, "cloudflare-workers", http.MethodPost, u, token, payload, nil); err != nil {
		return nil, err
	}
	return &DeployResult{
		Provider:     "cloudflare-workers",
		SiteID:       site.Name,
		SiteName:     site.Name,
		DeployID:     deployID,
		URL:          site.URL,
		PreservedURL: true,
	}, nil
}
