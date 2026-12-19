package daemon

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"click2site/internal/cloudflare"
	"click2site/internal/provider"
	"click2site/internal/release"
	"click2site/internal/scaffold"
	"click2site/internal/secrets"
	"click2site/internal/server"
	"click2site/internal/state"
)

// publishRequest es el cuerpo de POST /publish.
type publishRequest struct {
	Name          string   `json:"name"`
	Folder        string   `json:"folder"`
	SiteDir       string   `json:"siteDir"`
	ReleaseID     string   `json:"releaseId,omitempty"`
	Mode          string   `json:"mode"`
	Port          int      `json:"port"`
	AllowSecrets  bool     `json:"allowSecrets"`
	MaxFileSize   int64    `json:"maxFileSize"`
	PublicURL     string   `json:"publicURL,omitempty"`
	TunnelToken   string   `json:"tunnelToken,omitempty"`
	Modes         []string `json:"modes,omitempty"`
	PasswordHash  string   `json:"passwordHash,omitempty"`  // PV-1: solo hash salado, nunca texto plano
	ClearPassword bool     `json:"clearPassword,omitempty"` // PV-1: quitar protección básica explícitamente
}

// pendingChanges resume archivos nuevos, modificados o quitados en la carpeta
// origen que todavía no están reflejados en la página publicada.
type pendingChanges struct {
	Count     int      `json:"count"`
	Added     []string `json:"added,omitempty"`
	Modified  []string `json:"modified,omitempty"`
	Removed   []string `json:"removed,omitempty"`
	Oversized []string `json:"oversized,omitempty"`
}

// siteStatus es lo que devuelve GET /status.
type siteStatus struct {
	Name              string          `json:"name"`
	Folder            string          `json:"folder,omitempty"`
	Mode              string          `json:"mode"`
	Modes             []string        `json:"modes,omitempty"`
	Port              int             `json:"port"`
	LocalURL          string          `json:"localUrl"`
	PublicURL         string          `json:"publicUrl,omitempty"`
	Status            string          `json:"status"`
	StatusReason      string          `json:"statusReason,omitempty"`
	Healthy           bool            `json:"healthy"`
	CreatedAt         string          `json:"createdAt,omitempty"`
	LastRecovery      string          `json:"lastRecovery,omitempty"`
	MaxFileSize       int64           `json:"maxFileSize,omitempty"`
	Provider          string          `json:"provider,omitempty"`
	ProviderDeployID  string          `json:"providerDeployId,omitempty"`
	PasswordProtected bool            `json:"passwordProtected,omitempty"`
	PendingChanges    *pendingChanges `json:"pendingChanges,omitempty"`
}

var siteNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

func (d *Daemon) api() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", d.handleHealth)
	mux.HandleFunc("/version", d.handleVersion)
	mux.HandleFunc("/shutdown", d.handleShutdown)
	mux.HandleFunc("/publish", d.handlePublish)
	mux.HandleFunc("/status", d.handleStatus)
	mux.HandleFunc("/logs", d.handleLogs)
	mux.HandleFunc("/start", d.handleStart)
	mux.HandleFunc("/update", d.handleUpdate)
	mux.HandleFunc("/releases", d.handleReleases)
	mux.HandleFunc("/rollback", d.handleRollback)
	mux.HandleFunc("/stop", d.handleStop)
	mux.HandleFunc("/remove", d.handleRemove)
	mux.HandleFunc("/preview", d.handlePreview)
	mux.HandleFunc("/preview/stop", d.handlePreviewStop)
	mux.HandleFunc("/connections", d.handleConnections)
	mux.HandleFunc("/connections/save", d.handleConnectionsSave)
	mux.HandleFunc("/connections/delete", d.handleConnectionsDelete)
	mux.HandleFunc("/connections/consent-file", d.handleConnectionsConsentFile)
	mux.HandleFunc("/sites/fallback", d.handleSiteFallback)
	mux.HandleFunc("/cloudflare/verify", d.handleCloudflareVerify)
	d.registerExplorerAndShareRoutes(mux)
	d.registerLibreOfficeRoutes(mux)
	d.registerShareLiveRoutes(mux)
	d.registerToolsBatchRoutes(mux)
	d.registerPacksManageRoutes(mux)
	return d.auth(mux)
}

// isLoopbackHost comprueba que el encabezado Host corresponda estrictamente a loopback (anti DNS rebinding).
func isLoopbackHost(host string) bool {
	if host == "" {
		return true
	}
	h, _, err := net.SplitHostPort(host)
	if err != nil {
		h = strings.Trim(host, "[]")
	}
	h = strings.ToLower(strings.TrimSpace(h))
	return h == "127.0.0.1" || h == "localhost" || h == "::1"
}

// isAllowedOrigin rechaza orígenes ajenos (CSRF desde otra web hacia 127.0.0.1).
// Clientes nativos (CLI, Go net/http) no envían Origin y pasan; si Origin está
// presente debe ser http(s)://127.0.0.1, localhost o [::1].
func isAllowedOrigin(origin string) bool {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false
	}
	return isLoopbackHost(u.Host)
}

// auth exige Host/Origin de loopback y el token (X-Click2Site-Token, alias
// heredado X-Prompt2site-Token o Authorization: Bearer). Nunca se loguea el token.
func (d *Daemon) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopbackHost(r.Host) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "host no permitido"})
			return
		}
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if !isAllowedOrigin(origin) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "origen no permitido"})
			return
		}
		// Permitir CORS estrictamente entre orígenes loopback (p. ej. Android WebView
		// reconectando si el motor Go se reinició en otro puerto de 127.0.0.1).
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "X-Suiso-Token, X-Fischglas-Token, X-Click2Site-Token, X-Prompt2site-Token, Authorization, Content-Type")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		tok := r.Header.Get("X-Suiso-Token")
		if tok == "" {
			tok = r.Header.Get("X-Fischglas-Token")
		}
		if tok == "" {
			tok = r.Header.Get("X-Click2Site-Token")
		}
		if tok == "" {
			tok = r.Header.Get("X-Prompt2site-Token")
		}
		if tok == "" {
			if ah := r.Header.Get("Authorization"); strings.HasPrefix(ah, "Bearer ") {
				tok = strings.TrimPrefix(ah, "Bearer ")
			}
		}
		setPackCookie := false
		if tok == "" && strings.HasPrefix(r.URL.Path, "/packs/serve/") && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			if qTok := r.URL.Query().Get("t"); qTok != "" {
				tok = qTok
				setPackCookie = true
			} else if c, err := r.Cookie("suiso_pack_tok"); err == nil && c.Value != "" {
				sfs := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")))
				if sfs != "" && sfs != "same-origin" && sfs != "none" {
					writeJSON(w, http.StatusForbidden, map[string]any{"error": "origen no permitido"})
					return
				}
				tok = c.Value
			}
		}
		if subtle.ConstantTimeCompare([]byte(tok), []byte(d.token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "no autorizado"})
			return
		}
		if setPackCookie {
			http.SetCookie(w, &http.Cookie{
				Name:     "suiso_pack_tok",
				Value:    d.token,
				Path:     "/packs/serve/",
				HttpOnly: true,
				SameSite: http.SameSiteStrictMode,
			})
		}
		next.ServeHTTP(w, r)
	})
}

func (d *Daemon) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (d *Daemon) handleVersion(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":       Version,
		"apiVersion":    APIVersion,
		"schemaVersion": 1,
	})
}

// handleShutdown detiene ordenadamente el demonio (usado al actualizar a una
// versión más nueva del motor sin marcar sitios como stopped).
func (d *Daemon) handleShutdown(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"shuttingDown": true})
	if d.cancel != nil {
		go func() {
			time.Sleep(50 * time.Millisecond)
			d.cancel()
		}()
	}
}

func (d *Daemon) handlePublish(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req publishRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cuerpo inválido"})
		return
	}
	switch req.Mode {
	case "quick", "named", "ssh":
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "modo inválido (quick, named o ssh)"})
		return
	}
	if !siteNameRe.MatchString(req.Name) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "nombre de sitio inválido (letras, números, guiones)"})
		return
	}
	if req.ReleaseID == "" && req.SiteDir == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "siteDir es obligatorio"})
		return
	}

	releasesDir := filepath.Join(d.stateDir, "releases", req.Name)
	store := &release.Store{Dir: releasesDir}

	var (
		preparedID string
		serverCfg  server.SiteConfig
		err        error
	)
	if req.ReleaseID != "" {
		prepared, loadErr := store.LoadPrepared(req.ReleaseID)
		if loadErr != nil {
			status := http.StatusInternalServerError
			if errors.Is(loadErr, release.ErrReleaseNotFound) {
				status = http.StatusBadRequest
			}
			writeJSON(w, status, map[string]any{"error": loadErr.Error()})
			return
		}
		if len(prepared.RawSiteConfig) > 0 {
			serverCfg, err = server.ParseSiteConfig(prepared.RawSiteConfig)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
		}
		if req.SiteDir == "" {
			req.SiteDir = prepared.Folder
		}
		preparedID = req.ReleaseID
	} else {
		serverCfg, err = loadSiteConfig(req.SiteDir)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		prep, prepErr := store.Prepare(req.SiteDir, release.Options{
			MaxFileSize:  req.MaxFileSize,
			AllowSecrets: req.AllowSecrets,
		})
		if prepErr != nil {
			if se, ok := prepErr.(*release.SecretsError); ok {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "secretos encontrados", "findings": se.Findings})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": prepErr.Error()})
			return
		}
		preparedID = prep.ReleaseID
	}

	modes := req.Modes
	if len(modes) == 0 {
		modes = defaultModes(req.Mode)
	}

	// Verificar si el sitio ya está activo y podemos republicar en caliente sin
	// reiniciar el túnel (conservando la URL quick y el puerto).
	d.mu.Lock()
	old, exists := d.st.Get(req.Name)
	runningSite := d.sites[req.Name]
	d.mu.Unlock()

	hot := exists && runningSite != nil && d.canHotRepublish(old, req, modes)

	var tokenRef string
	if req.Mode == "named" {
		tokenRef = secrets.NamedTokenKey(req.Name)
		if req.TunnelToken != "" {
			if err := d.secrets.Set(tokenRef, "cloudflare-named-tunnel", req.TunnelToken); err != nil {
				status := http.StatusInternalServerError
				if errors.Is(err, secrets.ErrConsentRequired) || errors.Is(err, secrets.ErrLocked) {
					status = http.StatusBadRequest
				}
				writeJSON(w, status, map[string]any{"error": err.Error()})
				return
			}
		}
	}

	sum, err := store.Activate(preparedID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}

	if hot {
		restartedServer, err := runningSite.updateRelease(sum.ReleaseDir, serverCfg)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		d.mu.Lock()
		updated := d.currentSite(req.Name)
		updated.Folder = req.Folder
		updated.SiteDir = req.SiteDir
		updated.ReleaseDir = sum.ReleaseDir
		updated.SPA = serverCfg.SPA
		updated.CleanURLs = serverCfg.CleanURLs
		updated.Headers = serverCfg.Headers
		if req.MaxFileSize > 0 {
			updated.MaxFileSize = req.MaxFileSize
		}
		if req.ClearPassword {
			updated.PasswordHash = ""
			updated.PasswordProtected = false
			runningSite.setPasswordHash("")
		} else if req.PasswordHash != "" {
			updated.PasswordHash = req.PasswordHash
			updated.PasswordProtected = true
			runningSite.setPasswordHash(req.PasswordHash)
		}
		port := updated.Port
		d.st.Upsert(updated)
		d.st.Save()
		d.mu.Unlock()

		if restartedServer {
			d.logs.add(req.Name, fmt.Sprintf("republicado (%d archivos, cabeceras cambiadas: reiniciado solo servidor local en puerto %d)", sum.Files, port))
		} else {
			d.logs.add(req.Name, fmt.Sprintf("republicado en caliente (%d archivos, túnel y URL conservados)", sum.Files))
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"site":              req.Name,
			"releaseId":         sum.ReleaseID,
			"mode":              updated.Mode,
			"localUrl":          fmt.Sprintf("http://127.0.0.1:%d", port),
			"files":             sum.Files,
			"bytes":             sum.Bytes,
			"passwordProtected": updated.PasswordProtected,
		})
		return
	}

	if exists {
		d.stopRuntime(req.Name)
	}

	port := req.Port
	if port == 0 && exists {
		port = old.Port
	}
	if port == 0 {
		if port, err = freePort(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
	}

	pwHash := req.PasswordHash
	if pwHash == "" && !req.ClearPassword && exists {
		pwHash = old.PasswordHash
	}
	cfg := state.Site{
		Name:              req.Name,
		Folder:            req.Folder,
		SiteDir:           req.SiteDir,
		Mode:              req.Mode,
		Port:              port,
		PublicURL:         req.PublicURL,
		TunnelToken:       "", // CS-1: nunca persistir token en texto plano en state.json
		TunnelTokenRef:    tokenRef,
		Status:            "running",
		ReleaseDir:        sum.ReleaseDir,
		CreatedAt:         time.Now().Format(time.RFC3339),
		SPA:               serverCfg.SPA,
		CleanURLs:         serverCfg.CleanURLs,
		Headers:           serverCfg.Headers,
		Modes:             modes,
		FixedURL:          req.Mode == "named" && req.PublicURL != "",
		MaxFileSize:       req.MaxFileSize,
		PasswordHash:      pwHash,
		PasswordProtected: pwHash != "",
	}
	if exists {
		cfg.CreatedAt = old.CreatedAt
		if old.LastRecovery != "" {
			cfg.LastRecovery = old.LastRecovery
		}
	}
	d.mu.Lock()
	d.st.Upsert(cfg)
	d.st.Save()
	d.mu.Unlock()

	if err := d.startSiteWithConfig(cfg, serverCfg); err != nil {
		d.mu.Lock()
		updated := d.currentSite(req.Name)
		updated.Status = "stopped"
		d.st.Upsert(updated)
		d.st.Save()
		d.mu.Unlock()
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	d.logs.add(req.Name, fmt.Sprintf("publicado (%d archivos, modo %s)", sum.Files, req.Mode))
	writeJSON(w, http.StatusOK, map[string]any{
		"site":              req.Name,
		"releaseId":         sum.ReleaseID,
		"mode":              req.Mode,
		"localUrl":          fmt.Sprintf("http://127.0.0.1:%d", port),
		"files":             sum.Files,
		"bytes":             sum.Bytes,
		"passwordProtected": cfg.PasswordProtected,
	})
}

func (d *Daemon) canHotRepublish(old state.Site, req publishRequest, modes []string) bool {
	if old.Status != "running" || old.Mode != req.Mode {
		return false
	}
	if req.Port != 0 && req.Port != old.Port {
		return false
	}
	oldModes := old.Modes
	if len(oldModes) == 0 {
		oldModes = defaultModes(old.Mode)
	}
	if !stringSlicesEqual(oldModes, modes) {
		return false
	}
	if req.Mode == "named" {
		if req.PublicURL != old.PublicURL {
			return false
		}
		if req.TunnelToken != "" {
			ref := old.TunnelTokenRef
			if ref == "" {
				ref = secrets.NamedTokenKey(old.Name)
			}
			if prevTok, err := d.secrets.Get(ref); err != nil || prevTok != req.TunnelToken {
				return false
			}
		}
	}
	return true
}

func stringSlicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (d *Daemon) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	d.mu.Lock()
	d.syncExternalSitesLocked()
	snapshot := make([]state.Site, len(d.st.Sites))
	copy(snapshot, d.st.Sites)
	running := make(map[string]*site, len(d.sites))
	for k, v := range d.sites {
		running[k] = v
	}
	d.mu.Unlock()

	sites := make([]siteStatus, 0, len(snapshot))
	for _, s := range snapshot {
		modes := s.Modes
		if len(modes) == 0 {
			modes = defaultModes(s.Mode)
		}
		localURL := ""
		if s.Port > 0 {
			localURL = fmt.Sprintf("http://127.0.0.1:%d", s.Port)
		}
		st := siteStatus{
			Name:              s.Name,
			Folder:            s.Folder,
			Mode:              s.Mode,
			Modes:             modes,
			Port:              s.Port,
			LocalURL:          localURL,
			PublicURL:         s.PublicURL,
			Status:            s.Status,
			StatusReason:      s.StatusReason,
			CreatedAt:         s.CreatedAt,
			LastRecovery:      s.LastRecovery,
			MaxFileSize:       s.MaxFileSize,
			Provider:          s.Provider,
			ProviderDeployID:  s.ProviderDeployID,
			PasswordProtected: s.PasswordProtected || s.PasswordHash != "",
		}
		if s.Folder != "" {
			diff := scaffold.QuickDiff(s.Folder, s.SiteDir, s.MaxFileSize)
			if diff.Count() > 0 || len(diff.Oversized) > 0 {
				st.PendingChanges = &pendingChanges{
					Count:     diff.Count(),
					Added:     diff.Added,
					Modified:  diff.Modified,
					Removed:   diff.Removed,
					Oversized: diff.Oversized,
				}
			}
		}
		if s.Status == "running" {
			if rs, ok := running[s.Name]; ok && rs.sup != nil {
				st.Healthy = rs.sup.Healthy()
				if activeMode := rs.sup.Mode(); activeMode != "" {
					st.Mode = activeMode
				}
			}
		} else if s.Provider != "" && s.Status == "published" && s.PublicURL != "" {
			st.Healthy = true
		}
		sites = append(sites, st)
	}
	writeJSON(w, http.StatusOK, map[string]any{"sites": sites})
}

func (d *Daemon) handleLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	name := r.URL.Query().Get("name")
	writeJSON(w, http.StatusOK, map[string]any{"events": d.logs.get(name)})
}

func (d *Daemon) handleStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "se espera un nombre de sitio"})
		return
	}
	name := strings.TrimSpace(req.Name)

	d.mu.Lock()
	cfg, exists := d.st.Get(name)
	runningSite := d.sites[name]
	d.mu.Unlock()

	if !exists {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": fmt.Sprintf("sitio %q no encontrado", name)})
		return
	}
	if runningSite != nil && cfg.Status == "running" {
		writeJSON(w, http.StatusOK, map[string]any{
			"site":           cfg.Name,
			"mode":           cfg.Mode,
			"status":         "running",
			"localUrl":       fmt.Sprintf("http://127.0.0.1:%d", cfg.Port),
			"publicUrl":      cfg.PublicURL,
			"alreadyRunning": true,
		})
		return
	}

	if cfg.Mode == "named" {
		ref := cfg.TunnelTokenRef
		if ref == "" {
			ref = secrets.NamedTokenKey(cfg.Name)
		}
		if _, err := d.secrets.Get(ref); errors.Is(err, secrets.ErrLocked) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "el llavero del sistema está bloqueado; desbloquealo para encender este sitio"})
			return
		}
	}

	serverCfg := server.SiteConfig{
		Version:   1,
		SPA:       cfg.SPA,
		CleanURLs: cfg.CleanURLs,
		Headers:   cfg.Headers,
	}
	if cfg.SiteDir != "" {
		if loaded, err := loadSiteConfig(cfg.SiteDir); err == nil && (loaded.SPA || loaded.CleanURLs || len(loaded.Headers) > 0) {
			serverCfg = loaded
		}
	}

	if cfg.Mode != "named" && !cfg.FixedURL {
		cfg.PublicURL = ""
	}
	cfg.Status = "running"
	cfg.StatusReason = ""

	d.mu.Lock()
	d.st.Upsert(cfg)
	_ = d.st.Save()
	d.mu.Unlock()

	if err := d.startSiteWithConfig(cfg, serverCfg); err != nil {
		d.mu.Lock()
		failed := d.currentSite(cfg.Name)
		failed.Status = "stopped"
		d.st.Upsert(failed)
		_ = d.st.Save()
		d.mu.Unlock()
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}

	d.mu.Lock()
	cur := d.currentSite(cfg.Name)
	d.mu.Unlock()
	d.logs.add(cfg.Name, fmt.Sprintf("sitio encendido nuevamente (modo %s)", cur.Mode))
	writeJSON(w, http.StatusOK, map[string]any{
		"site":      cur.Name,
		"mode":      cur.Mode,
		"status":    "running",
		"localUrl":  fmt.Sprintf("http://127.0.0.1:%d", cur.Port),
		"publicUrl": cur.PublicURL,
	})
}

// handleUpdate sincroniza los cambios de la carpeta fuente en site/, ejecuta el
// escáner de secretos, activa la nueva release y, si el sitio está en línea,
// lo actualiza en caliente conservando exactamente la misma URL pública.
func (d *Daemon) handleUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name         string `json:"name"`
		AllowSecrets bool   `json:"allowSecrets"`
		MaxFileSize  int64  `json:"maxFileSize"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "se espera un nombre de sitio"})
		return
	}
	name := strings.TrimSpace(req.Name)

	d.mu.Lock()
	cfg, exists := d.st.Get(name)
	runningSite := d.sites[name]
	d.mu.Unlock()

	if !exists {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": fmt.Sprintf("sitio %q no encontrado", name)})
		return
	}
	if strings.TrimSpace(cfg.Folder) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "este sitio no tiene carpeta origen asociada"})
		return
	}
	siteDir := cfg.SiteDir
	if siteDir == "" {
		siteDir = filepath.Join(cfg.Folder, "site")
	}
	maxSize := req.MaxFileSize
	if maxSize <= 0 {
		maxSize = cfg.MaxFileSize
	}

	// 1. Sincronizar carpeta fuente -> site/ (preservando ediciones en content.json/HTML/CSS/JS;
	// en sitios static o sin content.json regenera limpiamente).
	var added, modified, removed []string
	if _, err := os.Stat(filepath.Join(siteDir, "content.json")); err == nil {
		if syncRes, err := scaffold.Sync(scaffold.SyncOptions{
			SourceDir:   cfg.Folder,
			OutputDir:   siteDir,
			Apply:       true,
			MaxFileSize: maxSize,
		}); err == nil {
			added = syncRes.Added
			modified = syncRes.Modified
			removed = syncRes.Removed
		} else {
			// Si site/ estaba incompleto (p. ej. faltaba .prompt2site.json), regenerar limpiamente con respaldo.
			diff := scaffold.QuickDiff(cfg.Folder, siteDir, maxSize)
			added, modified, removed = diff.Added, diff.Modified, diff.Removed
			if _, rErr := scaffold.Run(scaffold.Options{
				SourceDir:   cfg.Folder,
				OutputDir:   siteDir,
				Force:       true,
				MaxFileSize: maxSize,
			}); rErr != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": rErr.Error()})
				return
			}
		}
	} else {
		diff := scaffold.QuickDiff(cfg.Folder, siteDir, maxSize)
		added, modified, removed = diff.Added, diff.Modified, diff.Removed
		if _, err := scaffold.Run(scaffold.Options{
			SourceDir:   cfg.Folder,
			OutputDir:   siteDir,
			Force:       true,
			MaxFileSize: maxSize,
		}); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
	}

	// 2. Preparar y escanear secretos antes de activar la nueva release.
	serverCfg, err := loadSiteConfig(siteDir)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	releasesDir := filepath.Join(d.stateDir, "releases", name)
	store := &release.Store{Dir: releasesDir}
	prep, err := store.Prepare(siteDir, release.Options{
		MaxFileSize:  maxSize,
		AllowSecrets: req.AllowSecrets,
	})
	if err != nil {
		if se, ok := err.(*release.SecretsError); ok {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error":    "secretos encontrados",
				"code":     "secrets_found",
				"findings": se.Findings,
			})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	// 2b. Si el sitio está publicado en un proveedor externo (Netlify, Vercel,
	// Cloudflare Workers, GitHub Pages), volver a subir la release congelada
	// al proveedor remoto conservando la misma URL.
	if provider.IsExternalProvider(cfg.Provider) {
		lookup := d.opts.ProviderLookup
		if lookup == nil {
			lookup = provider.Lookup
		}
		p, lErr := lookup(cfg.Provider)
		if lErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": lErr.Error(), "code": provider.ErrorCode(lErr)})
			return
		}
		tok, tErr := d.secrets.Get(provider.SecretName(p.Name()))
		if tErr != nil || strings.TrimSpace(tok) == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"error": fmt.Sprintf("no hay token guardado para %s; reconectalo antes de actualizar", p.DisplayName()),
				"code":  provider.ErrCodeAuthInvalid,
			})
			return
		}
		depCtx, depCancel := context.WithTimeout(r.Context(), 5*time.Minute)
		defer depCancel()
		depRes, siteInfo, dErr := provider.DeployPrepared(depCtx, p, store, tok, prep.ReleaseID, provider.SiteRequest{
			Name:      name,
			SiteID:    cfg.ProviderSiteID,
			AccountID: cfg.ProviderAccountID,
			TeamID:    cfg.ProviderTeamID,
		})
		if dErr != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": dErr.Error(), "code": provider.ErrorCode(dErr)})
			return
		}
		d.mu.Lock()
		updated := d.currentSite(name)
		updated.SiteDir = siteDir
		updated.ReleaseDir = store.ActiveDir()
		updated.PublicURL = depRes.URL
		updated.Status = "published"
		updated.Provider = p.Name()
		if siteInfo != nil {
			updated.ProviderSiteID = siteInfo.ID
			updated.ProviderAccountID = siteInfo.AccountID
			updated.ProviderTeamID = siteInfo.TeamID
		}
		updated.ProviderDeployID = depRes.DeployID
		if maxSize > 0 {
			updated.MaxFileSize = maxSize
		}
		d.st.Upsert(updated)
		_ = d.st.Save()
		d.mu.Unlock()

		d.logs.add(name, fmt.Sprintf("actualizado en %s (%d/%d archivos subidos, +%d ~%d -%d)", p.DisplayName(), depRes.UploadedFiles, depRes.TotalFiles, len(added), len(modified), len(removed)))
		writeJSON(w, http.StatusOK, map[string]any{
			"site":          updated.Name,
			"releaseId":     prep.ReleaseID,
			"deployId":      depRes.DeployID,
			"provider":      p.Name(),
			"status":        updated.Status,
			"mode":          updated.Mode,
			"publicUrl":     updated.PublicURL,
			"files":         prep.Files,
			"bytes":         prep.Bytes,
			"uploadedFiles": depRes.UploadedFiles,
			"added":         added,
			"modified":      modified,
			"removed":       removed,
			"hotUpdated":    true,
		})
		return
	}

	sum, err := store.Activate(prep.ReleaseID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}

	// 3. Si el sitio está en línea, actualizar en caliente conservando túnel y URL pública.
	hotUpdated := false
	if runningSite != nil && cfg.Status == "running" {
		if _, err := runningSite.updateRelease(sum.ReleaseDir, serverCfg); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		hotUpdated = true
	}

	d.mu.Lock()
	updated := d.currentSite(name)
	updated.SiteDir = siteDir
	updated.ReleaseDir = sum.ReleaseDir
	updated.SPA = serverCfg.SPA
	updated.CleanURLs = serverCfg.CleanURLs
	updated.Headers = serverCfg.Headers
	if maxSize > 0 {
		updated.MaxFileSize = maxSize
	}
	d.st.Upsert(updated)
	_ = d.st.Save()
	d.mu.Unlock()

	if hotUpdated {
		d.logs.add(name, fmt.Sprintf("actualizado en caliente (%d archivos, +%d ~%d -%d, mismo enlace)", sum.Files, len(added), len(modified), len(removed)))
	} else {
		d.logs.add(name, fmt.Sprintf("actualizado (%d archivos, +%d ~%d -%d)", sum.Files, len(added), len(modified), len(removed)))
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"site":       updated.Name,
		"releaseId":  sum.ReleaseID,
		"status":     updated.Status,
		"mode":       updated.Mode,
		"localUrl":   fmt.Sprintf("http://127.0.0.1:%d", updated.Port),
		"publicUrl":  updated.PublicURL,
		"files":      sum.Files,
		"bytes":      sum.Bytes,
		"added":      added,
		"modified":   modified,
		"removed":    removed,
		"hotUpdated": hotUpdated,
	})
}

// handleReleases lista las releases locales (activa y archivadas) de un sitio (EX-2).
func (d *Daemon) handleReleases(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "se espera el parámetro name"})
		return
	}
	d.mu.Lock()
	cfg, exists := d.st.Get(name)
	d.mu.Unlock()
	if !exists {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": fmt.Sprintf("sitio %q no encontrado", name)})
		return
	}
	store := &release.Store{Dir: filepath.Join(d.stateDir, "releases", name)}
	list, err := store.ListReleases()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	activeID := ""
	for _, rec := range list {
		if rec.Active {
			activeID = rec.ID
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"site":          name,
		"activeRelease": activeID,
		"status":        cfg.Status,
		"localUrl":      fmt.Sprintf("http://127.0.0.1:%d", cfg.Port),
		"publicUrl":     cfg.PublicURL,
		"releases":      list,
	})
}

// handleRollback activa una release archivada sin reiniciar el túnel y
// conservando exactamente la misma URL pública (EX-2, MS-3).
func (d *Daemon) handleRollback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name      string `json:"name"`
		ReleaseID string `json:"releaseId"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cuerpo inválido"})
		return
	}
	name := strings.TrimSpace(req.Name)
	targetID := strings.TrimSpace(req.ReleaseID)
	if name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "se espera el nombre del sitio"})
		return
	}

	d.mu.Lock()
	cfg, exists := d.st.Get(name)
	runningSite := d.sites[name]
	d.mu.Unlock()
	if !exists {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": fmt.Sprintf("sitio %q no encontrado", name)})
		return
	}

	store := &release.Store{Dir: filepath.Join(d.stateDir, "releases", name)}
	list, err := store.ListReleases()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	prevActive := ""
	for _, rec := range list {
		if rec.Active {
			prevActive = rec.ID
		} else if targetID == "" {
			targetID = rec.ID
		}
	}
	if targetID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "no hay ninguna release anterior archivada para volver atrás"})
		return
	}

	rec, err := store.ActivateExisting(targetID)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, release.ErrReleaseNotFound) {
			status = http.StatusBadRequest
		}
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}

	hotSwapped := false
	if runningSite != nil && cfg.Status == "running" {
		serverCfg := server.SiteConfig{
			Version:   1,
			SPA:       cfg.SPA,
			CleanURLs: cfg.CleanURLs,
			Headers:   cfg.Headers,
		}
		if _, err := runningSite.updateRelease(rec.Path, serverCfg); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		hotSwapped = true
	}

	d.mu.Lock()
	updated := d.currentSite(name)
	updated.ReleaseDir = rec.Path
	d.st.Upsert(updated)
	_ = d.st.Save()
	d.mu.Unlock()

	if hotSwapped {
		d.logs.add(name, fmt.Sprintf("rollback en caliente: %s -> %s (mismo enlace)", prevActive, rec.ID))
	} else {
		d.logs.add(name, fmt.Sprintf("rollback: %s -> %s", prevActive, rec.ID))
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"site":              updated.Name,
		"releaseId":         rec.ID,
		"previousReleaseId": prevActive,
		"files":             rec.Files,
		"bytes":             rec.Bytes,
		"status":            updated.Status,
		"localUrl":          fmt.Sprintf("http://127.0.0.1:%d", updated.Port),
		"publicUrl":         updated.PublicURL,
		"hotSwapped":        hotSwapped,
	})
}

func (d *Daemon) handleStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name string `json:"name"`
		All  bool   `json:"all"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cuerpo inválido"})
		return
	}
	var stopped []string
	if req.All {
		d.mu.Lock()
		names := make([]string, len(d.st.Sites))
		for i, s := range d.st.Sites {
			names[i] = s.Name
		}
		d.mu.Unlock()
		for _, name := range names {
			if err := d.stopSite(name); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
				return
			}
			stopped = append(stopped, name)
		}
	} else {
		if req.Name == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "se espera un nombre de sitio"})
			return
		}
		if err := d.stopSite(req.Name); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		stopped = append(stopped, req.Name)
	}
	d.logs.add("", fmt.Sprintf("sitios detenidos: %s", strings.Join(stopped, ", ")))
	writeJSON(w, http.StatusOK, map[string]any{"stopped": stopped})
}

// handleRemove detiene (si estaba activo) y quita una entrada del listado de
// state.json sin borrar jamás las carpetas ni archivos del usuario.
func (d *Daemon) handleRemove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "se espera un nombre de sitio"})
		return
	}
	_ = d.stopSite(req.Name)
	d.mu.Lock()
	_, removed := d.st.Get(req.Name)
	var saveErr error
	if removed {
		d.st.Remove(req.Name)
		saveErr = d.st.Save()
	}
	d.mu.Unlock()
	if saveErr != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": saveErr.Error()})
		return
	}
	if removed {
		d.logs.add("", "sitio quitado de la lista: "+req.Name)
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": removed, "name": req.Name})
}

// handlePreview inicia (POST) o lista (GET) vistas previas locales sin túnel (MC-3).
func (d *Daemon) handlePreview(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		d.mu.Lock()
		list := make([]map[string]any, 0, len(d.previews))
		for _, p := range d.previews {
			list = append(list, map[string]any{
				"id":     p.id,
				"folder": p.folder,
				"url":    p.url,
			})
		}
		d.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"previews": list})
		return

	case http.MethodPost:
		var req struct {
			Folder       string `json:"folder"`
			SiteDir      string `json:"siteDir"`
			MaxFileSize  int64  `json:"maxFileSize"`
			AllowSecrets bool   `json:"allowSecrets"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cuerpo inválido"})
			return
		}
		siteDir := req.SiteDir
		if siteDir == "" && req.Folder != "" {
			candidate := filepath.Join(req.Folder, "site")
			if fi, err := os.Stat(candidate); err == nil && fi.IsDir() {
				siteDir = candidate
			} else {
				siteDir = req.Folder
			}
		}
		if siteDir == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "siteDir o folder es obligatorio"})
			return
		}
		serverCfg, err := loadSiteConfig(siteDir)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		tmpDir, err := os.MkdirTemp("", "prompt2site-preview-*")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		sum, err := release.StagePreview(siteDir, tmpDir, release.Options{
			MaxFileSize:  req.MaxFileSize,
			AllowSecrets: req.AllowSecrets,
		})
		if err != nil {
			_ = os.RemoveAll(tmpDir)
			if se, ok := err.(*release.SecretsError); ok {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "secretos encontrados", "findings": se.Findings})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}

		srv, err := server.New(server.Options{Root: tmpDir, Addr: "127.0.0.1:0", SiteConfig: serverCfg})
		if err != nil {
			_ = os.RemoveAll(tmpDir)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		if err := srv.Listen(); err != nil {
			_ = os.RemoveAll(tmpDir)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		go func() { _ = srv.Serve() }()

		idBuf := make([]byte, 4)
		_, _ = rand.Read(idBuf)
		id := "prev-" + hex.EncodeToString(idBuf)
		previewURL := "http://" + srv.Addr()

		p := &previewInstance{
			id:      id,
			folder:  req.Folder,
			siteDir: siteDir,
			tempDir: tmpDir,
			url:     previewURL,
			srv:     srv,
		}
		d.mu.Lock()
		d.previews[id] = p
		d.mu.Unlock()

		writeJSON(w, http.StatusOK, map[string]any{
			"id":         id,
			"url":        previewURL,
			"folder":     req.Folder,
			"files":      sum.Files,
			"bytes":      sum.Bytes,
			"excluded":   sum.Excluded,
			"unreviewed": sum.Unreviewed,
		})
		return

	default:
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
	}
}

// handlePreviewStop detiene una o todas las vistas previas locales (MC-3).
func (d *Daemon) handlePreviewStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID  string `json:"id"`
		All bool   `json:"all"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cuerpo inválido"})
		return
	}
	var stopped []string
	if req.All {
		d.mu.Lock()
		list := make([]*previewInstance, 0, len(d.previews))
		for id, p := range d.previews {
			list = append(list, p)
			stopped = append(stopped, id)
			delete(d.previews, id)
		}
		d.mu.Unlock()
		for _, p := range list {
			p.stop()
		}
	} else {
		if req.ID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "se espera id o all:true"})
			return
		}
		d.mu.Lock()
		p, ok := d.previews[req.ID]
		if ok {
			delete(d.previews, req.ID)
		}
		d.mu.Unlock()
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "vista previa no encontrada"})
			return
		}
		p.stop()
		stopped = append(stopped, req.ID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"stopped": stopped})
}

// connectionItem representa una conexión en GET /connections (CS-2, sin valores).
type connectionItem struct {
	Name          string   `json:"name"`
	Type          string   `json:"type,omitempty"`
	UpdatedAt     string   `json:"updatedAt,omitempty"`
	AffectedSites []string `json:"affectedSites,omitempty"`
}

func (d *Daemon) handleConnections(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	meta, err := d.secrets.ListMeta()
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, secrets.ErrConsentRequired) || errors.Is(err, secrets.ErrLocked) {
			status = http.StatusBadRequest
		}
		writeJSON(w, status, map[string]any{"error": err.Error(), "backend": d.secrets.BackendName()})
		return
	}
	d.mu.Lock()
	items := make([]connectionItem, 0, len(meta))
	for _, m := range meta {
		items = append(items, connectionItem{
			Name:          m.Name,
			Type:          m.Type,
			UpdatedAt:     m.UpdatedAt,
			AffectedSites: secrets.AffectedSites(d.st, m.Name),
		})
	}
	d.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"backend":     d.secrets.BackendName(),
		"fileConsent": secrets.HasFileFallbackConsent(d.stateDir),
		"connections": items,
	})
}

func (d *Daemon) handleConnectionsSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name  string `json:"name"`
		Type  string `json:"type"`
		Value string `json:"value"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cuerpo inválido"})
		return
	}
	if cloudflare.LooksLikeGlobalAPIKey(req.Value) {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": "se rechazó el valor porque tiene formato de Global API Key de Cloudflare; nunca uses tu Global API Key",
		})
		return
	}
	if req.Type == "cloudflare-named-tunnel" {
		v := cloudflare.ValidateTunnelToken(req.Value)
		if !v.Valid {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": v.Error, "validation": v})
			return
		}
	}
	if err := d.secrets.Set(req.Name, req.Type, req.Value); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, secrets.ErrConsentRequired) || errors.Is(err, secrets.ErrLocked) {
			status = http.StatusBadRequest
		}
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	d.logs.add("", fmt.Sprintf("conexión guardada: %s (%s)", req.Name, req.Type))
	writeJSON(w, http.StatusOK, map[string]any{
		"saved":   req.Name,
		"type":    req.Type,
		"backend": d.secrets.BackendName(),
	})
}

func (d *Daemon) handleConnectionsDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name    string `json:"name"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cuerpo inválido"})
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "el nombre de conexión es obligatorio"})
		return
	}
	d.mu.Lock()
	d.syncExternalSitesLocked()
	affected := secrets.AffectedSites(d.st, req.Name)
	d.mu.Unlock()
	if !req.Confirm {
		msg := "confirmá la eliminación de la conexión " + req.Name
		if len(affected) > 0 {
			msg += "; dejarán de funcionar estos sitios: " + strings.Join(affected, ", ")
		}
		writeJSON(w, http.StatusConflict, map[string]any{
			"requiresConfirmation": true,
			"name":                 req.Name,
			"affectedSites":        affected,
			"message":              msg,
		})
		return
	}
	if err := d.secrets.Delete(req.Name); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	d.logs.add("", "conexión eliminada: "+req.Name)
	writeJSON(w, http.StatusOK, map[string]any{
		"deleted":       req.Name,
		"affectedSites": affected,
	})
}

func (d *Daemon) handleConnectionsConsentFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Allow bool `json:"allow"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cuerpo inválido"})
		return
	}
	if err := secrets.SetFileFallbackConsent(d.stateDir, req.Allow); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	d.secrets.SetAllowFileFallback(req.Allow)
	writeJSON(w, http.StatusOK, map[string]any{
		"allow":   req.Allow,
		"backend": d.secrets.BackendName(),
	})
}

// handleSiteFallback actualiza el orden de respaldo de un sitio (CS-5 + HE-5).
func (d *Daemon) handleSiteFallback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name                  string   `json:"name"`
		Modes                 []string `json:"modes"`
		ConfirmProviderSwitch bool     `json:"confirmProviderSwitch,omitempty"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cuerpo inválido"})
		return
	}
	if strings.TrimSpace(req.Name) == "" || len(req.Modes) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "name y al menos un modo son obligatorios"})
		return
	}
	normModes := make([]string, 0, len(req.Modes))
	externalProviders := map[string]bool{}
	for _, raw := range req.Modes {
		m := strings.ToLower(strings.TrimSpace(raw))
		if provider.IsExternalProvider(m) {
			m = provider.CanonicalName(m)
			externalProviders[m] = true
			normModes = append(normModes, m)
			continue
		}
		switch m {
		case "quick", "named", "pinggy", "tunnl", "ssh":
			normModes = append(normModes, m)
		default:
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "modo inválido: " + raw})
			return
		}
	}
	// HE-5: nunca publicar/configurar dos proveedores externos simultáneos sin confirmación explícita.
	if len(externalProviders) > 1 && !req.ConfirmProviderSwitch {
		writeJSON(w, http.StatusConflict, map[string]any{
			"requiresConfirmation": true,
			"error":                "un sitio nunca se publica en dos proveedores externos a la vez sin confirmación explícita (cambiar de proveedor cambia la URL y deja el contenido anterior en el proveedor viejo hasta retirarlo)",
		})
		return
	}
	d.mu.Lock()
	d.syncExternalSitesLocked()
	s, ok := d.st.Get(req.Name)
	if !ok {
		d.mu.Unlock()
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sitio no encontrado"})
		return
	}
	prevProvider := s.Provider
	s.Modes = append([]string(nil), normModes...)
	d.st.Upsert(s)
	_ = d.st.Save()
	d.mu.Unlock()

	warning := fallbackURLWarning(normModes, prevProvider)
	d.logs.add(req.Name, "orden de respaldo actualizado: "+strings.Join(normModes, ", "))
	writeJSON(w, http.StatusOK, map[string]any{
		"site":             req.Name,
		"modes":            normModes,
		"urlChangeWarning": warning,
	})
}

func (d *Daemon) syncExternalSitesLocked() {
	disk, err := state.Load()
	if err != nil || disk == nil {
		return
	}
	for _, s := range disk.Sites {
		if s.Provider == "" && s.Status != "published" {
			continue
		}
		if _, running := d.sites[s.Name]; !running {
			d.st.Upsert(s)
		}
	}
}

func fallbackURLWarning(modes []string, prevProvider string) string {
	if len(modes) == 0 {
		return ""
	}
	for _, m := range modes {
		if provider.IsExternalProvider(m) {
			if prevProvider != "" && provider.CanonicalName(prevProvider) != m {
				return fmt.Sprintf("Cambiar de %s a %s cambiará la URL pública y el contenido anterior seguirá publicado en %s hasta que lo retires manualmente.", prevProvider, m, prevProvider)
			}
			if len(modes) > 1 {
				return "Usar proveedores externos en el orden de respaldo cambiará la URL pública y el contenido anterior seguirá en el proveedor viejo hasta que lo retires manualmente."
			}
		}
	}
	if modes[0] == "named" {
		for _, m := range modes[1:] {
			if m == "ssh" || m == "quick" {
				return "Pasar de named a " + m + " cambiará la URL pública mientras dure el respaldo."
			}
		}
	}
	return ""
}

// handleCloudflareVerify comprueba un sitio named y distingue token, ruta y DNS (CS-4).
func (d *Daemon) handleCloudflareVerify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name      string `json:"name"`
		PublicURL string `json:"publicUrl"`
		Port      int    `json:"port"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cuerpo inválido"})
		return
	}
	var logs []string
	if req.Name != "" {
		d.mu.Lock()
		if s, ok := d.st.Get(req.Name); ok {
			if req.PublicURL == "" {
				req.PublicURL = s.PublicURL
			}
			if req.Port == 0 {
				req.Port = s.Port
			}
		}
		d.mu.Unlock()
		for _, ev := range d.logs.get(req.Name) {
			logs = append(logs, ev.Msg)
		}
	}
	res := cloudflare.VerifyNamed(r.Context(), cloudflare.VerifyOptions{
		PublicURL:  req.PublicURL,
		LocalPort:  req.Port,
		TunnelLogs: logs,
	})
	writeJSON(w, http.StatusOK, res)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
