package provider

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"click2site/internal/release"
)

const (
	defaultGitHubBaseURL = "https://api.github.com"
	ghMaxFileSizeBytes   = 100 << 20 // 100 MiB por archivo (límite de GitHub)
	ghMaxTotalSizeBytes  = 1 << 30   // 1 GiB por sitio en GitHub Pages
)

// GitHubPages implementa despliegue directo a GitHub Pages usando únicamente la
// Git Database REST API de GitHub (net/http, sin requerir el binario `git`).
type GitHubPages struct {
	BaseURL    string
	HTTPClient *http.Client
}

func NewGitHubPages(baseURL string) *GitHubPages {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultGitHubBaseURL
	}
	return &GitHubPages{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		HTTPClient: defaultHTTPClient(),
	}
}

func (g *GitHubPages) Name() string        { return "github-pages" }
func (g *GitHubPages) DisplayName() string { return "GitHub Pages" }

func (g *GitHubPages) Guide() ConnectionGuide {
	return ConnectionGuide{
		Provider:          "github-pages",
		DisplayName:       "GitHub Pages",
		TokenURL:          "https://github.com/settings/tokens/new?scopes=repo&description=Suiso-GitHub-Pages",
		TokenURLPrefilled: true,
		RevokeURL:         "https://github.com/settings/tokens",
		Steps: []string{
			"Abrí el enlace prearmado de GitHub e iniciá sesión en tu cuenta.",
			"El permiso «repo» ya viene marcado (o podés crear un Fine-grained token con Contents y Pages en Read & Write). Tocá «Generate token».",
			"Copiá el token (empieza con ghp_ o github_pat_) y pegalo acá: se guarda cifrado en el llavero seguro del sistema.",
		},
		ScopeWarning:     "Suiso sube tu sitio por la API REST oficial de GitHub sin necesidad de instalar Git. Podés revocar el token en cualquier momento desde github.com/settings/tokens.",
		CanScopeToTeam:   false,
		FreeTierNotice:   "Plan gratuito de GitHub Pages: sin tarjeta, hasta 1 GB por sitio (100 MB por archivo) y 100 GB/mes. En cuentas gratuitas el repositorio es público y está orientado a uso personal, documentación o portfolios (no comercio/SaaS).",
		OAuthSupported:   false,
		ThirdPartyNotice: ThirdPartyNotice("GitHub Pages"),
		SecretKeyName:    SecretName("github-pages"),
	}
}

func (g *GitHubPages) Capabilities() Capabilities {
	c, _ := LookupCapability("github-pages")
	return c
}

func (g *GitHubPages) ValidateTokenFormat(token string) error {
	t := strings.TrimSpace(token)
	if len(t) < 20 {
		return &ProviderError{Provider: "github-pages", Code: ErrCodeInvalidToken, Message: "el token de GitHub parece demasiado corto"}
	}
	if strings.ContainsAny(t, " \t\r\n") {
		return &ProviderError{Provider: "github-pages", Code: ErrCodeInvalidToken, Message: "el token de GitHub no puede contener espacios ni saltos de línea"}
	}
	return nil
}

func (g *GitHubPages) doGH(ctx context.Context, method, path, token string, reqBody, respOut any) error {
	return doJSONRequest(ctx, g.HTTPClient, "github-pages", method, g.BaseURL+path, token, reqBody, respOut)
}

func (g *GitHubPages) ValidateCredential(ctx context.Context, token string) (*CredentialInfo, error) {
	if err := g.ValidateTokenFormat(token); err != nil {
		return nil, err
	}
	var user struct {
		Login string `json:"login"`
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	if err := g.doGH(ctx, http.MethodGet, "/user", token, nil, &user); err != nil {
		return nil, err
	}
	if strings.TrimSpace(user.Login) == "" {
		return nil, &ProviderError{Provider: "github-pages", Code: ErrCodeAuthInvalid, Message: "no se pudo identificar el usuario de GitHub para este token"}
	}
	display := user.Login
	if strings.TrimSpace(user.Name) != "" {
		display = user.Name + " (@" + user.Login + ")"
	}
	return &CredentialInfo{
		Provider:    "github-pages",
		AccountID:   user.Login,
		AccountName: display,
		Email:       user.Email,
		Verified:    true,
	}, nil
}

func githubPagesURL(owner, repo string) string {
	o := strings.ToLower(strings.TrimSpace(owner))
	r := strings.TrimSpace(repo)
	if strings.EqualFold(r, o+".github.io") {
		return "https://" + o + ".github.io/"
	}
	return "https://" + o + ".github.io/" + r + "/"
}

func (g *GitHubPages) EnsureSite(ctx context.Context, token string, req SiteRequest) (*SiteInfo, error) {
	if err := ValidateSiteName("github-pages", req.Name); err != nil {
		return nil, err
	}
	owner := strings.TrimSpace(req.AccountID)
	if owner == "" {
		cred, err := g.ValidateCredential(ctx, token)
		if err != nil {
			return nil, err
		}
		owner = cred.AccountID
	}
	repoPath := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(req.Name)
	var repo struct {
		Name     string `json:"name"`
		FullName string `json:"full_name"`
	}
	if err := g.doGH(ctx, http.MethodGet, repoPath, token, nil, &repo); err == nil && repo.Name != "" {
		return &SiteInfo{
			ID:        owner + "/" + repo.Name,
			Name:      repo.Name,
			AccountID: owner,
			URL:       githubPagesURL(owner, repo.Name),
		}, nil
	}

	// Crear repositorio público inicializado para albergar la rama gh-pages.
	payload := map[string]any{
		"name":        req.Name,
		"private":     false,
		"auto_init":   true,
		"description": "Sitio estático publicado con Suiso",
	}
	if err := g.doGH(ctx, http.MethodPost, "/user/repos", token, payload, &repo); err != nil {
		return nil, err
	}
	repoName := repo.Name
	if repoName == "" {
		repoName = req.Name
	}
	return &SiteInfo{
		ID:        owner + "/" + repoName,
		Name:      repoName,
		AccountID: owner,
		URL:       githubPagesURL(owner, repoName),
	}, nil
}

func (g *GitHubPages) ownerRepo(site SiteInfo) (string, string, error) {
	if strings.Contains(site.ID, "/") {
		parts := strings.SplitN(site.ID, "/", 2)
		if parts[0] != "" && parts[1] != "" {
			return parts[0], parts[1], nil
		}
	}
	if site.AccountID != "" && site.Name != "" {
		return site.AccountID, site.Name, nil
	}
	return "", "", &ProviderError{Provider: "github-pages", Code: ErrCodeNotFound, Message: "faltan usuario o repositorio para desplegar en GitHub Pages"}
}

// Deploy sube cada archivo como blob vía Git Database API (sin binario `git`),
// crea un árbol limpio + commit en `gh-pages` (con `.nojekyll`) y activa Pages.
func (g *GitHubPages) Deploy(ctx context.Context, token string, site SiteInfo, releaseDir string, manifest []release.FileEntry) (*DeployResult, error) {
	owner, repo, err := g.ownerRepo(site)
	if err != nil {
		return nil, err
	}
	var totalBytes int64
	for _, f := range manifest {
		full := filepath.Join(releaseDir, filepath.FromSlash(f.Path))
		fi, err := os.Stat(full)
		if err != nil {
			return nil, fmt.Errorf("github-pages: leyendo %s: %w", f.Path, err)
		}
		if fi.Size() > ghMaxFileSizeBytes {
			return nil, &ProviderError{
				Provider: "github-pages",
				Code:     ErrCodeFileRejected,
				Message:  fmt.Sprintf("el archivo %q mide %.1f MiB y supera el límite de 100 MiB por archivo de GitHub", f.Path, float64(fi.Size())/(1<<20)),
			}
		}
		totalBytes += fi.Size()
	}
	if totalBytes > ghMaxTotalSizeBytes {
		return nil, &ProviderError{
			Provider: "github-pages",
			Code:     ErrCodeFileRejected,
			Message:  fmt.Sprintf("el sitio pesa %.1f MiB y supera el límite de 1 GiB de GitHub Pages", float64(totalBytes)/(1<<20)),
		}
	}

	repoPrefix := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo)

	// Consultar si ya existe la rama gh-pages para encadenar historial y soportar rollback.
	var existingRef struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	hasBranch := false
	parentSHA := ""
	if err := g.doGH(ctx, http.MethodGet, repoPrefix+"/git/ref/heads/gh-pages", token, nil, &existingRef); err == nil && existingRef.Object.SHA != "" {
		hasBranch = true
		parentSHA = existingRef.Object.SHA
	}

	type treeEntry struct {
		Path string `json:"path"`
		Mode string `json:"mode"`
		Type string `json:"type"`
		SHA  string `json:"sha"`
	}

	// Subir todos los blobs en paralelo acotado (4 workers).
	treeEntries := make([]treeEntry, len(manifest))
	upCtx, cancelUp := context.WithCancel(ctx)
	defer cancelUp()

	workers := 4
	if len(manifest) < workers {
		workers = len(manifest)
	}
	if workers < 1 {
		workers = 1
	}
	type blobJob struct {
		idx int
		f   release.FileEntry
	}
	jobs := make(chan blobJob, len(manifest))
	for i, f := range manifest {
		jobs <- blobJob{idx: i, f: f}
	}
	close(jobs)

	var (
		wg       sync.WaitGroup
		errMu    sync.Mutex
		firstErr error
		initOnce sync.Once
	)
	setErr := func(e error) {
		errMu.Lock()
		if firstErr == nil {
			firstErr = e
			cancelUp()
		}
		errMu.Unlock()
	}
	ensureNonEmptyRepo := func() {
		initOnce.Do(func() {
			_ = g.doGH(ctx, http.MethodPut, repoPrefix+"/contents/.nojekyll", token, map[string]any{
				"message": "init gh-pages",
				"content": "",
			}, nil)
		})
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
				raw, rErr := os.ReadFile(full)
				if rErr != nil {
					setErr(fmt.Errorf("github-pages: leyendo %s: %w", job.f.Path, rErr))
					return
				}
				payload := map[string]any{
					"content":  base64.StdEncoding.EncodeToString(raw),
					"encoding": "base64",
				}
				var blobResp struct {
					SHA string `json:"sha"`
				}
				bErr := g.doGH(upCtx, http.MethodPost, repoPrefix+"/git/blobs", token, payload, &blobResp)
				if bErr != nil {
					var pe *ProviderError
					if errors.As(bErr, &pe) && pe.StatusCode == http.StatusConflict {
						// Repositorio recién creado todavía vacío: inicializar una vez y reintentar.
						ensureNonEmptyRepo()
						bErr = g.doGH(upCtx, http.MethodPost, repoPrefix+"/git/blobs", token, payload, &blobResp)
					}
				}
				if bErr != nil {
					setErr(bErr)
					return
				}
				treeEntries[job.idx] = treeEntry{
					Path: strings.TrimPrefix(filepath.ToSlash(job.f.Path), "/"),
					Mode: "100644",
					Type: "blob",
					SHA:  blobResp.SHA,
				}
			}
		}()
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}

	// Agregar .nojekyll para que carpetas como _assets no sean filtradas por Jekyll.
	hasNoJekyll := false
	for _, te := range treeEntries {
		if te.Path == ".nojekyll" {
			hasNoJekyll = true
			break
		}
	}
	if !hasNoJekyll {
		var njBlob struct {
			SHA string `json:"sha"`
		}
		if err := g.doGH(ctx, http.MethodPost, repoPrefix+"/git/blobs", token, map[string]any{
			"content":  "",
			"encoding": "utf-8",
		}, &njBlob); err == nil && njBlob.SHA != "" {
			treeEntries = append(treeEntries, treeEntry{
				Path: ".nojekyll",
				Mode: "100644",
				Type: "blob",
				SHA:  njBlob.SHA,
			})
		}
	}

	// Crear tree limpio (sin base_tree para que los archivos eliminados desaparezcan).
	var treeResp struct {
		SHA string `json:"sha"`
	}
	if err := g.doGH(ctx, http.MethodPost, repoPrefix+"/git/trees", token, map[string]any{
		"tree": treeEntries,
	}, &treeResp); err != nil {
		return nil, err
	}

	// Crear commit sobre gh-pages.
	parents := []string{}
	if parentSHA != "" {
		parents = []string{parentSHA}
	}
	var commitResp struct {
		SHA string `json:"sha"`
	}
	if err := g.doGH(ctx, http.MethodPost, repoPrefix+"/git/commits", token, map[string]any{
		"message": "Publicación desde Suiso",
		"tree":    treeResp.SHA,
		"parents": parents,
	}, &commitResp); err != nil {
		return nil, err
	}

	// Actualizar o crear refs/heads/gh-pages.
	if hasBranch {
		if err := g.doGH(ctx, http.MethodPatch, repoPrefix+"/git/refs/heads/gh-pages", token, map[string]any{
			"sha":   commitResp.SHA,
			"force": true,
		}, nil); err != nil {
			return nil, err
		}
	} else {
		if err := g.doGH(ctx, http.MethodPost, repoPrefix+"/git/refs", token, map[string]any{
			"ref": "refs/heads/gh-pages",
			"sha": commitResp.SHA,
		}, nil); err != nil {
			return nil, err
		}
	}

	// Habilitar GitHub Pages apuntando a la rama gh-pages (409 = ya habilitado).
	finalURL := site.URL
	if finalURL == "" {
		finalURL = githubPagesURL(owner, repo)
	}
	var pagesResp struct {
		HTMLURL string `json:"html_url"`
	}
	pErr := g.doGH(ctx, http.MethodPost, repoPrefix+"/pages", token, map[string]any{
		"source": map[string]any{
			"branch": "gh-pages",
			"path":   "/",
		},
	}, &pagesResp)
	if pErr != nil {
		var pe *ProviderError
		if errors.As(pErr, &pe) && pe.StatusCode == http.StatusConflict {
			// Ya estaba habilitado: consultar la URL real actual.
			_ = g.doGH(ctx, http.MethodGet, repoPrefix+"/pages", token, nil, &pagesResp)
		} else {
			return nil, &ProviderError{
				Provider: "github-pages",
				Code:     ErrorCode(pErr),
				Message:  "los archivos se subieron a la rama gh-pages pero no se pudo activar GitHub Pages: " + pErr.Error(),
				Cause:    pErr,
			}
		}
	}
	if strings.TrimSpace(pagesResp.HTMLURL) != "" {
		finalURL = strings.TrimSpace(pagesResp.HTMLURL)
	}

	return &DeployResult{
		Provider:      "github-pages",
		SiteID:        owner + "/" + repo,
		SiteName:      repo,
		DeployID:      commitResp.SHA,
		URL:           finalURL,
		UploadedFiles: len(manifest),
		TotalFiles:    len(manifest),
		PreservedURL:  true,
	}, nil
}

func (g *GitHubPages) ListDeploys(ctx context.Context, token string, site SiteInfo) ([]DeployRecord, error) {
	owner, repo, err := g.ownerRepo(site)
	if err != nil {
		return nil, err
	}
	var commits []struct {
		SHA    string `json:"sha"`
		Commit struct {
			Author struct {
				Date string `json:"date"`
			} `json:"author"`
		} `json:"commit"`
	}
	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/commits?sha=gh-pages&per_page=15"
	if err := g.doGH(ctx, http.MethodGet, path, token, nil, &commits); err != nil {
		return nil, err
	}
	out := make([]DeployRecord, 0, len(commits))
	for i, c := range commits {
		out = append(out, DeployRecord{
			ID:        c.SHA,
			CreatedAt: c.Commit.Author.Date,
			State:     "ready",
			URL:       site.URL,
			Active:    i == 0,
		})
	}
	return out, nil
}

func (g *GitHubPages) ActivateDeploy(ctx context.Context, token string, site SiteInfo, deployID string) (*DeployResult, error) {
	owner, repo, err := g.ownerRepo(site)
	if err != nil {
		return nil, err
	}
	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/git/refs/heads/gh-pages"
	if err := g.doGH(ctx, http.MethodPatch, path, token, map[string]any{
		"sha":   strings.TrimSpace(deployID),
		"force": true,
	}, nil); err != nil {
		return nil, err
	}
	return &DeployResult{
		Provider:     "github-pages",
		SiteID:       owner + "/" + repo,
		SiteName:     repo,
		DeployID:     deployID,
		URL:          site.URL,
		PreservedURL: true,
	}, nil
}
