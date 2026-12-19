// Package app implementa el servidor local y la interfaz gráfica de escritorio
// de prompt2site en 127.0.0.1 (Hito 2 · AP-1 a AP-10 y LA-5), sin IA, sin
// telemetría y comunicándose exclusivamente con el motor vía ui/bridge.
package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"click2site-ui/bridge"
)

// Version de la aplicación de escritorio (inyectable vía ldflags en release).
var Version = "dev"

// DefaultReleasesURL es el endpoint público de GitHub usado únicamente cuando
// el usuario presiona manualmente "Buscar actualizaciones" (LA-5).
const DefaultReleasesURL = "https://api.github.com/repos/UzielJP/Click2Site/releases/latest"

// Server sirve la interfaz gráfica de escritorio exclusivamente en 127.0.0.1.
type Server struct {
	Client      *bridge.Client
	ReleasesURL string
	HTTPClient  *http.Client
	PickFn      func(context.Context) (string, error)
	OpenURLFn   func(string) error
	OnQuit      func()

	token          string
	ln             net.Listener
	srv            *http.Server
	pickMu         sync.Mutex
	pickActive     bool
	lastAct        atomic.Int64
	activeStreams  atomic.Int32
	windowClosedAt atomic.Int64
	pubMu          sync.Mutex
	pubJobs        map[string]*publishJob
	editorMu       sync.Mutex
	editorSessions map[string]editorSession
	standalone     *standaloneStore
	openSubMu      sync.Mutex
	openSubs       map[chan string]struct{}
}

type publishJobStep struct {
	Step    string `json:"step"`
	Status  string `json:"status"` // "running", "ok", "error"
	Message string `json:"message"`
	Percent int    `json:"percent"`
}

type publishJob struct {
	mu        sync.Mutex
	ID        string           `json:"id"`
	Done      bool             `json:"done"`
	OK        bool             `json:"ok"`
	Percent   int              `json:"percent"`
	PublicURL string           `json:"publicUrl,omitempty"`
	LocalURL  string           `json:"localUrl,omitempty"`
	Site      string           `json:"site,omitempty"`
	Error     string           `json:"error,omitempty"`
	Steps     []publishJobStep `json:"steps"`
}

// TouchActivity registra actividad reciente de la ventana de escritorio (heartbeat).
func (s *Server) TouchActivity() {
	s.lastAct.Store(time.Now().UnixNano())
}

// LastActivity devuelve el instante de la última actividad recibida desde la ventana.
func (s *Server) LastActivity() time.Time {
	ns := s.lastAct.Load()
	if ns == 0 {
		return time.Time{}
	}
	return time.Unix(0, ns)
}

// ActiveWindows devuelve cuántas ventanas tienen abierto el canal keepalive SSE.
func (s *Server) ActiveWindows() int {
	return int(s.activeStreams.Load())
}

// IsBusy devuelve true si hay un diálogo nativo del SO abierto (por ejemplo PickFolder).
func (s *Server) IsBusy() bool {
	s.pickMu.Lock()
	defer s.pickMu.Unlock()
	return s.pickActive
}

// WindowClosedAt devuelve el instante del último aviso explícito de cierre de ventana.
func (s *Server) WindowClosedAt() time.Time {
	ns := s.windowClosedAt.Load()
	if ns == 0 {
		return time.Time{}
	}
	return time.Unix(0, ns)
}

func cleanUserPath(raw string) string {
	s := strings.TrimSpace(raw)
	for len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	return s
}

// NewServer crea una instancia de la interfaz de escritorio con token aleatorio.
func NewServer(client *bridge.Client) (*Server, error) {
	if client == nil {
		client = &bridge.Client{}
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	return &Server{
		Client:         client,
		ReleasesURL:    DefaultReleasesURL,
		HTTPClient:     &http.Client{Timeout: 10 * time.Second},
		PickFn:         PickFolder,
		OpenURLFn:      OpenURL,
		token:          hex.EncodeToString(buf),
		pubJobs:        make(map[string]*publishJob),
		editorSessions: make(map[string]editorSession),
		standalone:     newStandaloneStore(),
	}, nil
}

// Token devuelve el token de sesión de esta instancia (útil para pruebas).
func (s *Server) Token() string { return s.token }

// Listen abre un puerto libre estrictamente en 127.0.0.1 (R1).
func (s *Server) Listen() (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	s.ln = ln
	s.srv = &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	return "http://" + ln.Addr().String(), nil
}

// Serve atiende peticiones HTTP hasta que Shutdown sea invocado.
func (s *Server) Serve() error {
	if s.srv == nil || s.ln == nil {
		return errors.New("app: llamá a Listen() antes de Serve()")
	}
	return s.srv.Serve(s.ln)
}

// Shutdown detiene limpiamente el servidor de la interfaz (sin detener sitios publicados, AP-9).
func (s *Server) Shutdown(ctx context.Context) error {
	if s.srv == nil {
		return nil
	}
	return s.srv.Shutdown(ctx)
}

// Handler construye el enrutador HTTP de la interfaz gráfica.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(frontendFS, "frontend")
	staticFS := http.FileServer(http.FS(sub))

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("hb") == "1" {
			s.TouchActivity()
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	// Canal SSE de vida de ventana: mantiene la conexión TCP abierta incluso si
	// Chromium minimiza o estrangula timers en segundo plano, evitando cierres en falso.
	mux.HandleFunc("/window-stream", func(w http.ResponseWriter, r *http.Request) {
		tok := r.Header.Get("X-UI-Token")
		if tok == "" {
			tok = r.URL.Query().Get("t")
		}
		if subtle.ConstantTimeCompare([]byte(tok), []byte(s.token)) != 1 {
			http.Error(w, "no autorizado", http.StatusUnauthorized)
			return
		}
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming no soportado", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Connection", "keep-alive")
		w.WriteHeader(http.StatusOK)

		s.windowClosedAt.Store(0)
		s.activeStreams.Add(1)
		s.TouchActivity()
		defer func() {
			s.activeStreams.Add(-1)
			s.TouchActivity()
		}()

		openCh := s.subscribeStandaloneOpen()
		defer s.unsubscribeStandaloneOpen(openCh)

		_, _ = io.WriteString(w, ": connected\n\n")
		flusher.Flush()

		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case sessID := <-openCh:
				s.TouchActivity()
				if _, err := fmt.Fprintf(w, "event: standalone-open\ndata: %s\n\n", sessID); err != nil {
					return
				}
				flusher.Flush()
			case <-ticker.C:
				s.TouchActivity()
				if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
					return
				}
				flusher.Flush()
			}
		}
	})

	mux.HandleFunc("/window-closed", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
			return
		}
		tok := r.Header.Get("X-UI-Token")
		if tok == "" {
			tok = r.URL.Query().Get("t")
		}
		if subtle.ConstantTimeCompare([]byte(tok), []byte(s.token)) != 1 {
			http.Error(w, "no autorizado", http.StatusUnauthorized)
			return
		}
		s.windowClosedAt.Store(time.Now().UnixNano())
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	mux.HandleFunc("/editor-preview/", s.handleEditorPreview)

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			raw, err := fs.ReadFile(sub, "index.html")
			if err != nil {
				http.Error(w, "interfaz no disponible", http.StatusInternalServerError)
				return
			}
			inject := fmt.Sprintf("<script>window.__P2S_UI_TOKEN__=%q;</script></head>", s.token)
			rendered := bytes.Replace(raw, []byte("</head>"), []byte(inject), 1)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			_, _ = w.Write(rendered)
			return
		}
		// Evitar caché vieja en el perfil persistente de Edge/Chrome tras actualizar la app.
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if strings.HasSuffix(strings.ToLower(r.URL.Path), ".wasm") {
			w.Header().Set("Content-Type", "application/wasm")
		}
		staticFS.ServeHTTP(w, r)
	})

	apiMux := http.NewServeMux()
	apiMux.HandleFunc("/api/bootstrap", s.handleBootstrap)
	apiMux.HandleFunc("/api/locations", s.handleLocations)
	apiMux.HandleFunc("/api/daemon/status", s.handleDaemonStatus)
	apiMux.HandleFunc("/api/daemon/start", s.handleDaemonStart)
	apiMux.HandleFunc("/api/daemon/stop", s.handleDaemonStop)
	apiMux.HandleFunc("/api/doctor", s.handleDoctor)
	apiMux.HandleFunc("/api/doctor/fix", s.handleDoctorFix)
	apiMux.HandleFunc("/api/folder/pick", s.handleFolderPick)
	apiMux.HandleFunc("/api/folder/inspect", s.handleFolderInspect)
	apiMux.HandleFunc("/api/templates", s.handleTemplates)
	apiMux.HandleFunc("/api/scaffold", s.handleScaffold)
	apiMux.HandleFunc("/api/preview/start", s.handlePreviewStart)
	apiMux.HandleFunc("/api/preview/stop", s.handlePreviewStop)
	apiMux.HandleFunc("/api/open-url", s.handleOpenURL)
	apiMux.HandleFunc("/api/publish/prepare", s.handlePublishPrepare)
	apiMux.HandleFunc("/api/publish/confirm", s.handlePublishConfirm)
	apiMux.HandleFunc("/api/publish/start", s.handlePublishStart)
	apiMux.HandleFunc("/api/publish/progress", s.handlePublishProgress)
	apiMux.HandleFunc("/api/sites", s.handleSites)
	apiMux.HandleFunc("/api/sites/logs", s.handleSiteLogs)
	apiMux.HandleFunc("/api/sites/start", s.handleSiteStart)
	apiMux.HandleFunc("/api/sites/update", s.handleSiteUpdate)
	apiMux.HandleFunc("/api/sites/releases", s.handleSiteReleases)
	apiMux.HandleFunc("/api/sites/rollback", s.handleSiteRollback)
	apiMux.HandleFunc("/api/sites/stop", s.handleSiteStop)
	apiMux.HandleFunc("/api/sites/remove", s.handleSiteRemove)
	apiMux.HandleFunc("/api/sites/fallback", s.handleSiteFallback)
	apiMux.HandleFunc("/api/connections", s.handleConnections)
	apiMux.HandleFunc("/api/connections/delete", s.handleConnectionsDelete)
	apiMux.HandleFunc("/api/providers", s.handleProviders)
	apiMux.HandleFunc("/api/providers/connect", s.handleProviderConnect)
	apiMux.HandleFunc("/api/providers/oauth", s.handleProviderOAuth)
	apiMux.HandleFunc("/api/providers/deploys", s.handleProviderDeploys)
	apiMux.HandleFunc("/api/providers/rollback", s.handleProviderRollback)
	apiMux.HandleFunc("/api/capabilities", s.handleCapabilities)
	apiMux.HandleFunc("/api/cloudflare/guide", s.handleCloudflareGuide)
	apiMux.HandleFunc("/api/cloudflare/verify", s.handleCloudflareVerify)
	apiMux.HandleFunc("/api/cloudflare/create-tunnel", s.handleCloudflareCreateTunnel)
	apiMux.HandleFunc("/api/vps/list", s.handleVPSList)
	apiMux.HandleFunc("/api/vps/add", s.handleVPSAdd)
	apiMux.HandleFunc("/api/vps/keygen", s.handleVPSKeygen)
	apiMux.HandleFunc("/api/vps/trust", s.handleVPSTrust)
	apiMux.HandleFunc("/api/vps/test", s.handleVPSTest)
	apiMux.HandleFunc("/api/vps/bootstrap", s.handleVPSBootstrap)
	apiMux.HandleFunc("/api/vps/deploy", s.handleVPSDeploy)
	apiMux.HandleFunc("/api/vps/releases", s.handleVPSReleases)
	apiMux.HandleFunc("/api/vps/rollback", s.handleVPSRollback)
	apiMux.HandleFunc("/api/vps/status", s.handleVPSStatus)
	apiMux.HandleFunc("/api/vps/audit", s.handleVPSAudit)
	apiMux.HandleFunc("/api/dns/guide", s.handleDNSGuide)
	apiMux.HandleFunc("/api/dns/check", s.handleDNSCheck)
	apiMux.HandleFunc("/api/autostart", s.handleAutostart)
	apiMux.HandleFunc("/api/updates/check", s.handleUpdatesCheck)
	apiMux.HandleFunc("/api/editor/load", s.handleEditorLoad)
	apiMux.HandleFunc("/api/editor/save", s.handleEditorSave)
	apiMux.HandleFunc("/api/editor/restore", s.handleEditorRestore)
	apiMux.HandleFunc("/api/editor/upload-image", s.handleEditorUploadImage)
	apiMux.HandleFunc("/api/editor/compress-image", s.handleEditorCompressImage)
	apiMux.HandleFunc("/api/editor/code", s.handleEditorCode)
	apiMux.HandleFunc("/api/editor/create-post", s.handleEditorCreatePost)
	apiMux.HandleFunc("/api/shutdown", s.handleShutdown)
	s.registerStandaloneRoutes(mux, apiMux)
	s.registerExplorerAndShareProxy(mux, apiMux)

	mux.Handle("/api/", s.requireToken(apiMux))
	return s.requireLoopbackHost(mux)
}

// isLoopbackHostValue verifica que el Host corresponda estrictamente a loopback.
func isLoopbackHostValue(host string) bool {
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

// isAllowedUIOrigin impide que otra web haga peticiones a la UI local en 127.0.0.1.
func isAllowedUIOrigin(origin string) bool {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false
	}
	return isLoopbackHostValue(u.Host)
}

// requireLoopbackHost protege contra ataques DNS rebinding y orígenes ajenos.
func (s *Server) requireLoopbackHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopbackHostValue(r.Host) {
			http.Error(w, "host no permitido", http.StatusForbidden)
			return
		}
		if !isAllowedUIOrigin(r.Header.Get("Origin")) {
			http.Error(w, "origen no permitido", http.StatusForbidden)
			return
		}
		// Habilita aislamiento cross-origin en 127.0.0.1 para SharedArrayBuffer
		// (packs WASM como office-wasm) sin romper visores ni vistas previas locales.
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("Cross-Origin-Embedder-Policy", "credentialless")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-UI-Token")), []byte(s.token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "no autorizado"})
			return
		}
		s.TouchActivity()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	eng := s.Client.CheckAndEnsureDaemon(r.Context())
	autostart := false
	if out, code, err := s.Client.RunCLI(r.Context(), "status"); err == nil && code == 0 {
		var st struct {
			Autostart bool `json:"autostart"`
		}
		if json.Unmarshal(out, &st) == nil {
			autostart = st.Autostart
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"uiVersion": Version,
		"platform":  runtime.GOOS + "/" + runtime.GOARCH,
		"engine":    eng,
		"autostart": autostart,
	})
}

func (s *Server) handleDoctor(w http.ResponseWriter, r *http.Request) {
	out, _, err := s.Client.RunCLI(r.Context(), "doctor")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeRawJSON(w, http.StatusOK, out)
}

func (s *Server) handleDoctorFix(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Confirm bool `json:"confirm"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil || !req.Confirm {
		writeJSON(w, http.StatusConflict, map[string]any{
			"requiresConfirmation": true,
			"error":                "confirmá la descarga oficial de cloudflared antes de reparar",
		})
		return
	}
	var events []json.RawMessage
	code, err := s.Client.RunCLIStream(r.Context(), func(ev json.RawMessage) {
		events = append(events, ev)
	}, "doctor", "--fix", "--json-stream")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"exitCode": code, "events": events})
}

func (s *Server) handleFolderPick(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	s.pickMu.Lock()
	if s.pickActive {
		s.pickMu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{
			"busy":      true,
			"cancelled": true,
			"message":   "El selector de carpetas ya está abierto.",
		})
		return
	}
	s.pickActive = true
	s.pickMu.Unlock()
	defer func() {
		s.pickMu.Lock()
		s.pickActive = false
		s.pickMu.Unlock()
	}()

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	folder, err := s.PickFn(ctx)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"cancelled": true, "message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"folder": folder})
}

// InspectFolderWarnings detecta carpetas vacías, enormes o carpetas personales
// del sistema (Inicio, Documentos, Descargas, Escritorio) para AP-3.
func InspectFolderWarnings(folder string, totalFiles int, totalBytes int64) []string {
	var warnings []string
	if totalFiles == 0 {
		warnings = append(warnings, "La carpeta está vacía: agregá archivos antes de generar tu sitio.")
	}
	if totalBytes > 200*1024*1024 || totalFiles > 500 {
		warnings = append(warnings, "Esta carpeta es muy grande: revisá los archivos antes de publicar. Los mayores a 64 MiB se excluyen por defecto.")
	}
	if IsPersonalSystemFolder(folder) {
		warnings = append(warnings, "Cuidado: esta parece ser una carpeta personal del sistema (Inicio, Documentos, Descargas o Escritorio). Elegí una subcarpeta específica para no exponer archivos privados.")
	}
	return warnings
}

// IsPersonalSystemFolder detecta si folder es la carpeta de usuario o una de
// sus carpetas personales principales (AP-3).
func IsPersonalSystemFolder(folder string) bool {
	abs, err := filepath.Abs(strings.TrimSpace(folder))
	if err != nil {
		return false
	}
	cleanAbs := filepath.Clean(abs)
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		cleanHome := filepath.Clean(home)
		if strings.EqualFold(cleanAbs, cleanHome) {
			return true
		}
		for _, sub := range []string{"Documents", "Documentos", "Downloads", "Descargas", "Desktop", "Escritorio", "Pictures", "Imágenes"} {
			if strings.EqualFold(cleanAbs, filepath.Join(cleanHome, sub)) {
				return true
			}
		}
	}
	base := strings.ToLower(filepath.Base(cleanAbs))
	parent := strings.ToLower(filepath.Base(filepath.Dir(cleanAbs)))
	if parent == "users" || parent == "home" {
		return true
	}
	if base == "documents" || base == "documentos" || base == "downloads" || base == "descargas" || base == "desktop" || base == "escritorio" {
		// Solo si está directamente bajo una carpeta de usuario.
		grandparent := strings.ToLower(filepath.Base(filepath.Dir(filepath.Dir(cleanAbs))))
		if grandparent == "users" || grandparent == "home" {
			return true
		}
	}
	return false
}

func (s *Server) handleFolderInspect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Folder      string `json:"folder"`
		MaxFileSize string `json:"maxFileSize"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "indicá una carpeta válida"})
		return
	}
	req.Folder = cleanUserPath(req.Folder)
	if req.Folder == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "indicá una carpeta válida"})
		return
	}
	args := []string{"inspect", req.Folder}
	if b := parseHumanBytes(req.MaxFileSize); b > 0 {
		args = append(args, "--max-file-size", strconv.FormatInt(b, 10))
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	out, code, err := s.Client.RunCLI(ctx, args...)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if code != 0 {
		writeRawJSON(w, http.StatusBadRequest, out)
		return
	}
	var parsed struct {
		FileCount  int   `json:"fileCount"`
		TotalBytes int64 `json:"totalBytes"`
	}
	_ = json.Unmarshal(out, &parsed)
	var rawInspect json.RawMessage = out
	siteDirInfo, siteDirErr := os.Stat(filepath.Join(req.Folder, "site"))
	fi, statErr := os.Stat(filepath.Join(req.Folder, "site", "index.html"))
	writeJSON(w, http.StatusOK, map[string]any{
		"inspect":         rawInspect,
		"hasSiteDir":      siteDirErr == nil && siteDirInfo.IsDir(),
		"hasExistingSite": statErr == nil && !fi.IsDir(),
		"uiWarnings":      InspectFolderWarnings(req.Folder, parsed.FileCount, parsed.TotalBytes),
	})
}

func (s *Server) handleTemplates(w http.ResponseWriter, r *http.Request) {
	out, code, err := s.Client.RunCLI(r.Context(), "templates")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if code != 0 {
		writeRawJSON(w, http.StatusBadRequest, out)
		return
	}
	writeRawJSON(w, http.StatusOK, out)
}

func (s *Server) handleScaffold(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Folder      string `json:"folder"`
		Template    string `json:"template"`
		Title       string `json:"title"`
		Description string `json:"description"`
		Theme       string `json:"theme"`
		MaxFileSize string `json:"maxFileSize"`
		Mode        string `json:"mode"` // generate, force, update-preview, update-apply
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "carpeta obligatoria"})
		return
	}
	req.Folder = cleanUserPath(req.Folder)
	if req.Folder == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "carpeta obligatoria"})
		return
	}
	args := []string{"scaffold", req.Folder}
	switch req.Mode {
	case "update-preview":
		args = append(args, "--update")
	case "update-apply":
		args = append(args, "--update", "--yes")
	case "force":
		args = append(args, "--force")
		if req.Template != "" {
			args = append(args, "--template", req.Template)
		}
	default:
		if _, err := os.Stat(filepath.Join(req.Folder, "site")); err == nil {
			args = append(args, "--force")
		}
		if req.Template != "" {
			args = append(args, "--template", req.Template)
		}
	}
	if req.Mode != "update-preview" && req.Mode != "update-apply" {
		if req.Title != "" {
			args = append(args, "--title", req.Title)
		}
		if req.Description != "" {
			args = append(args, "--description", req.Description)
		}
		if req.Theme != "" {
			args = append(args, "--theme", req.Theme)
		}
	}
	if b := parseHumanBytes(req.MaxFileSize); b > 0 {
		args = append(args, "--max-file-size", strconv.FormatInt(b, 10))
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	out, code, err := s.Client.RunCLI(ctx, args...)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if code != 0 && !(req.Mode == "update-preview" && code == 2) {
		writeRawJSON(w, http.StatusBadRequest, out)
		return
	}
	var raw json.RawMessage = out
	writeJSON(w, http.StatusOK, map[string]any{"exitCode": code, "result": raw})
}

func (s *Server) handlePreviewStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Folder      string `json:"folder"`
		MaxFileSize string `json:"maxFileSize"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "carpeta obligatoria"})
		return
	}
	req.Folder = cleanUserPath(req.Folder)
	if req.Folder == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "carpeta obligatoria"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	body := map[string]any{
		"folder":       req.Folder,
		"allowSecrets": true,
	}
	if b := parseHumanBytes(req.MaxFileSize); b > 0 {
		body["maxFileSize"] = b
	}
	var resp map[string]any
	status, err := s.Client.CallDaemon(ctx, http.MethodPost, "/preview", body, &resp)
	if err != nil && status == 0 {
		if eng := s.Client.CheckAndEnsureDaemon(ctx); eng.OK {
			status, err = s.Client.CallDaemon(ctx, http.MethodPost, "/preview", body, &resp)
		}
	}
	if err != nil {
		if status == 0 {
			status = http.StatusInternalServerError
		}
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handlePreviewStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID  string `json:"id"`
		All bool   `json:"all"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req)
	var resp map[string]any
	_, err := s.Client.CallDaemon(r.Context(), http.MethodPost, "/preview/stop", req, &resp)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleOpenURL(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "URL inválida"})
		return
	}
	u := strings.TrimSpace(req.URL)
	if !strings.HasPrefix(u, "http://127.0.0.1:") && !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "mailto:") {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "solo se abren enlaces https://, mailto: o locales 127.0.0.1"})
		return
	}
	if err := s.OpenURLFn(u); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"opened": u})
}

type uiPublishReq struct {
	Folder                    string `json:"folder"`
	Name                      string `json:"name"`
	ReleaseID                 string `json:"releaseId"`
	Mode                      string `json:"mode"`
	SSHFallback               bool   `json:"sshFallback"`
	PublicURL                 string `json:"publicUrl"`
	Port                      int    `json:"port"`
	TunnelToken               string `json:"tunnelToken"`
	MaxFileSize               string `json:"maxFileSize"`
	AllowSecrets              bool   `json:"allowSecrets"`
	ConfirmSecretsSecondCheck bool   `json:"confirmSecretsSecondCheck"`
	AllowPublicDB             bool   `json:"allowPublicDb"`
	TeamID                    string `json:"teamId"`
	ConfirmProviderSwitch     bool   `json:"confirmProviderSwitch"`
	Password                  string `json:"password"`
	ClearPassword             bool   `json:"clearPassword"`
}

func isUIExternalProvider(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "netlify", "vercel", "cloudflare-workers", "cloudflare-pages", "github-pages":
		return true
	default:
		return false
	}
}

func buildPublishArgs(req uiPublishReq, confirm bool) ([]string, string, func()) {
	cleanup := func() {}
	mode := req.Mode
	if mode == "" {
		mode = "quick"
	}
	args := []string{"publish", req.Folder, "--mode", mode}
	if req.Name != "" {
		args = append(args, "--name", req.Name)
	}
	if b := parseHumanBytes(req.MaxFileSize); b > 0 {
		args = append(args, "--max-file-size", strconv.FormatInt(b, 10))
	}
	if !isUIExternalProvider(mode) {
		if req.SSHFallback {
			args = append(args, "--fallback", mode+",pinggy,tunnl,ssh")
		} else {
			args = append(args, "--fallback", "none")
		}
	}
	if req.TeamID != "" {
		args = append(args, "--team-id", req.TeamID)
	}
	if req.ConfirmProviderSwitch {
		args = append(args, "--confirm-provider-switch")
	}
	if req.ClearPassword {
		args = append(args, "--clear-password")
	}
	stdin := ""
	if mode == "named" {
		if req.Port > 0 {
			args = append(args, "--port", strconv.Itoa(req.Port))
		}
		if req.PublicURL != "" {
			args = append(args, "--public-url", req.PublicURL)
		}
		if req.TunnelToken != "" {
			args = append(args, "--token-stdin")
			stdin = req.TunnelToken + "\n"
		}
	}
	// PV-1 / R4: la contraseña jamás se pasa en argumentos; viaja por stdin o archivo 0600 efímero.
	if req.Password != "" {
		if stdin == "" {
			args = append(args, "--password-stdin")
			stdin = req.Password + "\n"
		} else if tmp, err := os.CreateTemp("", "c2s-pw-*"); err == nil {
			_ = tmp.Chmod(0o600)
			_, _ = tmp.WriteString(req.Password + "\n")
			_ = tmp.Close()
			tmpPath := tmp.Name()
			args = append(args, "--password-file", tmpPath)
			cleanup = func() { _ = os.Remove(tmpPath) }
		}
	}
	if confirm {
		args = append(args, "--yes")
		if req.ReleaseID != "" {
			args = append(args, "--release", req.ReleaseID)
		}
		if req.AllowSecrets {
			args = append(args, "--allow-secrets")
		}
		if req.AllowPublicDB {
			args = append(args, "--allow-public-db")
		}
	}
	return args, stdin, cleanup
}

func (s *Server) handlePublishPrepare(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req uiPublishReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<18)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "carpeta obligatoria"})
		return
	}
	req.Folder = cleanUserPath(req.Folder)
	if req.Folder == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "carpeta obligatoria"})
		return
	}
	args, stdin, cleanup := buildPublishArgs(req, false)
	defer cleanup()
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	out, code, err := s.Client.RunCLIWithStdin(ctx, stdin, args...)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if code == 1 {
		status = http.StatusBadRequest
	}
	writeRawJSON(w, status, out)
}

func (s *Server) handlePublishConfirm(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req uiPublishReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<18)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "carpeta obligatoria"})
		return
	}
	req.Folder = cleanUserPath(req.Folder)
	if req.Folder == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "carpeta obligatoria"})
		return
	}
	if req.AllowSecrets && !req.ConfirmSecretsSecondCheck {
		writeJSON(w, http.StatusConflict, map[string]any{
			"requiresConfirmation": true,
			"error":                "publicar con secretos exige una segunda confirmación explícita",
		})
		return
	}
	args, stdin, cleanup := buildPublishArgs(req, true)
	defer cleanup()
	ctx, cancel := context.WithTimeout(r.Context(), 80*time.Second)
	defer cancel()
	out, code, err := s.Client.RunCLIWithStdin(ctx, stdin, args...)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if code == 2 {
		status = http.StatusConflict
	} else if code != 0 {
		status = http.StatusBadRequest
	}
	writeRawJSON(w, status, out)
}

func (s *Server) handleSites(w http.ResponseWriter, r *http.Request) {
	var resp map[string]any
	if _, err := s.Client.CallDaemon(r.Context(), http.MethodGet, "/status", nil, &resp); err != nil {
		// Si el demonio está apagado, igual mostramos los sitios ya creados desde state.json
		// como "stopped" para que el usuario pueda encender cualquiera con un clic.
		saved := s.loadSavedSitesOffline()
		writeJSON(w, http.StatusOK, map[string]any{"sites": saved, "daemonError": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) loadSavedSitesOffline() []map[string]any {
	out := []map[string]any{}
	stDir, err := s.Client.StateDirPath()
	if err != nil || stDir == "" {
		return out
	}
	data, err := os.ReadFile(filepath.Join(stDir, "state.json"))
	if err != nil {
		return out
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	var parsed struct {
		Sites []struct {
			Name              string   `json:"name"`
			Folder            string   `json:"folder"`
			Mode              string   `json:"mode"`
			Modes             []string `json:"modes"`
			Port              int      `json:"port"`
			PublicURL         string   `json:"publicURL"`
			Status            string   `json:"status"`
			Provider          string   `json:"provider"`
			ProviderDeployID  string   `json:"providerDeployId"`
			PasswordProtected bool     `json:"passwordProtected"`
			CreatedAt         string   `json:"createdAt"`
			LastRecovery      string   `json:"lastRecovery"`
		} `json:"sites"`
	}
	if json.Unmarshal(data, &parsed) != nil {
		return out
	}
	for _, st := range parsed.Sites {
		if st.Name == "" {
			continue
		}
		status := "stopped"
		pubURL := ""
		healthy := false
		if st.Provider != "" && st.PublicURL != "" {
			status = "published"
			pubURL = st.PublicURL
			healthy = true
		}
		localURL := ""
		if st.Port > 0 {
			localURL = fmt.Sprintf("http://127.0.0.1:%d", st.Port)
		}
		out = append(out, map[string]any{
			"name":              st.Name,
			"folder":            st.Folder,
			"mode":              st.Mode,
			"modes":             st.Modes,
			"port":              st.Port,
			"localUrl":          localURL,
			"publicUrl":         pubURL,
			"status":            status,
			"healthy":           healthy,
			"provider":          st.Provider,
			"providerDeployId":  st.ProviderDeployID,
			"passwordProtected": st.PasswordProtected,
			"createdAt":         st.CreatedAt,
			"lastRecovery":      st.LastRecovery,
		})
	}
	return out
}

func (s *Server) handleSiteLogs(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	var resp map[string]any
	if _, err := s.Client.CallDaemon(r.Context(), http.MethodGet, "/logs?name="+url.QueryEscape(name), nil, &resp); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleSiteStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "nombre de sitio obligatorio"})
		return
	}
	name := strings.TrimSpace(req.Name)

	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	defer cancel()

	// Asegurar que el demonio esté encendido antes de volver a levantar el sitio.
	if eng := s.Client.CheckAndEnsureDaemon(ctx); !eng.OK {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": eng.Error})
		return
	}

	var resp map[string]any
	status, err := s.Client.CallDaemon(ctx, http.MethodPost, "/start", map[string]any{"name": name}, &resp)
	if err != nil {
		if status == 0 {
			status = http.StatusInternalServerError
		}
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}

	// Esperar brevemente (hasta 20 s) para devolver la URL pública lista si el túnel responde rápido.
	if pub, _ := resp["publicUrl"].(string); pub == "" {
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			var st struct {
				Sites []struct {
					Name      string `json:"name"`
					Status    string `json:"status"`
					PublicURL string `json:"publicUrl"`
					LocalURL  string `json:"localUrl"`
				} `json:"sites"`
			}
			if _, err := s.Client.CallDaemon(ctx, http.MethodGet, "/status", nil, &st); err == nil {
				done := false
				for _, it := range st.Sites {
					if it.Name == name {
						if it.PublicURL != "" {
							resp["publicUrl"] = it.PublicURL
							if it.LocalURL != "" {
								resp["localUrl"] = it.LocalURL
							}
							done = true
						} else if it.Status != "running" {
							done = true
						}
						break
					}
				}
				if done {
					break
				}
			}
			select {
			case <-ctx.Done():
				writeJSON(w, http.StatusOK, resp)
				return
			case <-time.After(300 * time.Millisecond):
			}
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleSiteUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name                      string `json:"name"`
		AllowSecrets              bool   `json:"allowSecrets"`
		ConfirmSecretsSecondCheck bool   `json:"confirmSecretsSecondCheck"`
		MaxFileSize               string `json:"maxFileSize"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "nombre de sitio obligatorio"})
		return
	}
	if req.AllowSecrets && !req.ConfirmSecretsSecondCheck {
		writeJSON(w, http.StatusConflict, map[string]any{
			"requiresConfirmation": true,
			"error":                "actualizar con secretos exige una segunda confirmación explícita",
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()

	if eng := s.Client.CheckAndEnsureDaemon(ctx); !eng.OK {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": eng.Error})
		return
	}

	body := map[string]any{
		"name":         strings.TrimSpace(req.Name),
		"allowSecrets": req.AllowSecrets,
	}
	if b := parseHumanBytes(req.MaxFileSize); b > 0 {
		body["maxFileSize"] = b
	}

	var resp map[string]any
	status, err := s.Client.CallDaemon(ctx, http.MethodPost, "/update", body, &resp)
	if err != nil {
		if status == 0 {
			status = http.StatusInternalServerError
		}
		if resp != nil && resp["code"] == "secrets_found" {
			writeJSON(w, status, resp)
			return
		}
		if resp != nil {
			if msg, ok := resp["error"].(string); ok && msg != "" {
				writeJSON(w, status, map[string]any{"error": msg})
				return
			}
		}
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleSiteReleases(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "nombre de sitio obligatorio"})
		return
	}
	var resp map[string]any
	if status, err := s.Client.CallDaemon(r.Context(), http.MethodGet, "/releases?name="+url.QueryEscape(name), nil, &resp); err == nil {
		writeJSON(w, http.StatusOK, resp)
		return
	} else if status == http.StatusNotFound {
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	// Fallback CLI (si el demonio está apagado).
	out, code, err := s.Client.RunCLI(r.Context(), "rollback", name)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if code != 0 && code != 2 {
		writeRawJSON(w, http.StatusBadRequest, out)
		return
	}
	writeRawJSON(w, http.StatusOK, out)
}

func (s *Server) handleSiteRollback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name      string `json:"name"`
		ReleaseID string `json:"releaseId"`
		Confirm   bool   `json:"confirm"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "nombre de sitio obligatorio"})
		return
	}
	if !req.Confirm {
		writeJSON(w, http.StatusConflict, map[string]any{
			"requiresConfirmation": true,
			"error":                "confirmá antes de volver a una versión anterior",
		})
		return
	}
	var resp map[string]any
	if status, err := s.Client.CallDaemon(r.Context(), http.MethodPost, "/rollback", map[string]any{
		"name":      strings.TrimSpace(req.Name),
		"releaseId": strings.TrimSpace(req.ReleaseID),
	}, &resp); err == nil {
		writeJSON(w, http.StatusOK, resp)
		return
	} else if status >= 400 && status < 500 {
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	args := []string{"rollback", strings.TrimSpace(req.Name), "--yes"}
	if strings.TrimSpace(req.ReleaseID) != "" {
		args = append(args, "--release", strings.TrimSpace(req.ReleaseID))
	}
	out, code, err := s.Client.RunCLI(r.Context(), args...)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if code != 0 {
		writeRawJSON(w, http.StatusBadRequest, out)
		return
	}
	writeRawJSON(w, http.StatusOK, out)
}

func (s *Server) handleSiteStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name string `json:"name"`
		All  bool   `json:"all"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cuerpo inválido"})
		return
	}
	var resp map[string]any
	if _, err := s.Client.CallDaemon(r.Context(), http.MethodPost, "/stop", req, &resp); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleSiteRemove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "nombre de sitio obligatorio"})
		return
	}
	var resp map[string]any
	if _, err := s.Client.CallDaemon(r.Context(), http.MethodPost, "/remove", req, &resp); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleDaemonStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	var ver struct {
		Version       string `json:"version"`
		APIVersion    int    `json:"apiVersion"`
		SchemaVersion int    `json:"schemaVersion"`
	}
	if _, err := s.Client.CallDaemon(ctx, http.MethodGet, "/version", nil, &ver); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"running": false,
			"error":   err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"running":       true,
		"version":       ver.Version,
		"apiVersion":    ver.APIVersion,
		"schemaVersion": ver.SchemaVersion,
	})
}

func (s *Server) handleDaemonStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	eng := s.Client.CheckAndEnsureDaemon(ctx)
	status := http.StatusOK
	if !eng.OK {
		status = http.StatusInternalServerError
	}
	writeJSON(w, status, map[string]any{
		"running":       eng.DaemonRunning,
		"ok":            eng.OK,
		"version":       eng.Version,
		"apiVersion":    eng.APIVersion,
		"schemaVersion": eng.SchemaVersion,
		"error":         eng.Error,
	})
}

func (s *Server) handleDaemonStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	var resp map[string]any
	if _, err := s.Client.CallDaemon(ctx, http.MethodPost, "/shutdown", nil, &resp); err != nil {
		// Si ya estaba detenido, devolvemos éxito limpio.
		writeJSON(w, http.StatusOK, map[string]any{
			"running": false,
			"stopped": true,
			"message": "El demonio local ya estaba apagado.",
		})
		return
	}
	// Esperar brevemente hasta que deje de responder.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		pctx, pcancel := context.WithTimeout(ctx, 250*time.Millisecond)
		_, err := s.Client.CallDaemon(pctx, http.MethodGet, "/health", nil, nil)
		pcancel()
		if err != nil {
			break
		}
		time.Sleep(120 * time.Millisecond)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"running": false,
		"stopped": true,
		"message": "Demonio local detenido.",
	})
}

// handlePublishStart inicia la publicación en segundo plano transmitiendo el
// progreso real paso a paso desde `prompt2site publish --yes --json-stream`.
func (s *Server) handlePublishStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req uiPublishReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<18)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "carpeta obligatoria"})
		return
	}
	req.Folder = cleanUserPath(req.Folder)
	if req.Folder == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "carpeta obligatoria"})
		return
	}
	if req.AllowSecrets && !req.ConfirmSecretsSecondCheck {
		writeJSON(w, http.StatusConflict, map[string]any{
			"requiresConfirmation": true,
			"error":                "publicar con secretos exige una segunda confirmación explícita",
		})
		return
	}

	idBuf := make([]byte, 8)
	_, _ = rand.Read(idBuf)
	jobID := "pub-" + hex.EncodeToString(idBuf)

	steps := []publishJobStep{
		{Step: "prepare", Status: "running", Message: "Preparando archivos y verificando seguridad", Percent: 25},
		{Step: "daemon", Status: "pending", Message: "Conectando con el demonio local", Percent: 48},
		{Step: "publish", Status: "pending", Message: "Activando servidor local de tu página", Percent: 72},
		{Step: "tunnel", Status: "pending", Message: "Creando enlace seguro en internet", Percent: 100},
	}
	if isUIExternalProvider(req.Mode) {
		steps = []publishJobStep{
			{Step: "prepare", Status: "running", Message: "Preparando y escaneando la release congelada", Percent: 35},
			{Step: "publish", Status: "pending", Message: "Subiendo archivos al proveedor externo (" + req.Mode + ")", Percent: 100},
		}
	}
	job := &publishJob{
		ID:      jobID,
		Percent: 12,
		Steps:   steps,
	}

	s.pubMu.Lock()
	if s.pubJobs == nil {
		s.pubJobs = make(map[string]*publishJob)
	}
	if len(s.pubJobs) > 20 {
		for k, v := range s.pubJobs {
			v.mu.Lock()
			done := v.Done
			v.mu.Unlock()
			if done {
				delete(s.pubJobs, k)
			}
		}
	}
	s.pubJobs[jobID] = job
	s.pubMu.Unlock()

	args, stdin, cleanup := buildPublishArgs(req, true)
	args = append(args, "--json-stream")

	go func() {
		defer cleanup()
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()

		code, err := s.Client.RunCLIStreamWithStdin(ctx, stdin, func(raw json.RawMessage) {
			var ev struct {
				Step    string         `json:"step"`
				Status  string         `json:"status"`
				Message string         `json:"message"`
				Data    map[string]any `json:"data"`
				Error   *struct {
					Code    string `json:"code"`
					Message string `json:"message"`
				} `json:"error"`
			}
			if json.Unmarshal(raw, &ev) != nil {
				return
			}
			job.mu.Lock()
			defer job.mu.Unlock()

			if ev.Data != nil {
				if u, ok := ev.Data["publicUrl"].(string); ok && u != "" {
					job.PublicURL = u
				}
				if l, ok := ev.Data["localUrl"].(string); ok && l != "" {
					job.LocalURL = l
				}
				if sn, ok := ev.Data["site"].(string); ok && sn != "" {
					job.Site = sn
				}
			}

			stepStatus := "running"
			switch ev.Status {
			case "ok":
				stepStatus = "ok"
			case "error", "needs_confirmation":
				stepStatus = "error"
			case "started":
				stepStatus = "running"
			}

			pctByStep := map[string][2]int{
				"prepare": {18, 32},
				"daemon":  {42, 52},
				"publish": {62, 76},
				"tunnel":  {84, 100},
				"verify":  {94, 100},
			}
			if pair, ok := pctByStep[ev.Step]; ok {
				nextPct := pair[0]
				if stepStatus == "ok" {
					nextPct = pair[1]
				}
				if nextPct > job.Percent {
					job.Percent = nextPct
				}
			}

			matched := false
			for i := range job.Steps {
				if job.Steps[i].Step == ev.Step {
					job.Steps[i].Status = stepStatus
					if strings.TrimSpace(ev.Message) != "" {
						job.Steps[i].Message = ev.Message
					}
					matched = true
					break
				}
			}
			if !matched && ev.Step != "" {
				job.Steps = append(job.Steps, publishJobStep{
					Step:    ev.Step,
					Status:  stepStatus,
					Message: ev.Message,
					Percent: job.Percent,
				})
			}

			if ev.Error != nil && ev.Error.Message != "" {
				job.Error = ev.Error.Message
			} else if ev.Status == "error" || ev.Status == "needs_confirmation" {
				if ev.Message != "" {
					job.Error = ev.Message
				}
			}
		}, args...)

		job.mu.Lock()
		defer job.mu.Unlock()
		if err != nil {
			if job.Error == "" {
				job.Error = err.Error()
			}
			job.OK = false
			job.Done = true
			return
		}
		if code != 0 {
			if job.Error == "" {
				job.Error = fmt.Sprintf("No se pudo publicar el sitio (código %d).", code)
			}
			job.OK = false
			job.Done = true
			return
		}
		for i := range job.Steps {
			if job.Steps[i].Status != "error" {
				job.Steps[i].Status = "ok"
			}
		}
		job.Percent = 100
		job.OK = true
		job.Done = true
	}()

	writeJSON(w, http.StatusOK, map[string]any{
		"id":      job.ID,
		"percent": job.Percent,
		"steps":   job.Steps,
	})
}

func (s *Server) handlePublishProgress(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	s.pubMu.Lock()
	job := s.pubJobs[id]
	s.pubMu.Unlock()
	if job == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "publicación no encontrada"})
		return
	}
	job.mu.Lock()
	stepsCopy := make([]publishJobStep, len(job.Steps))
	copy(stepsCopy, job.Steps)
	snap := map[string]any{
		"id":        job.ID,
		"done":      job.Done,
		"ok":        job.OK,
		"percent":   job.Percent,
		"publicUrl": job.PublicURL,
		"localUrl":  job.LocalURL,
		"site":      job.Site,
		"error":     job.Error,
		"steps":     stepsCopy,
	}
	job.mu.Unlock()
	writeJSON(w, http.StatusOK, snap)
}

// parseHumanBytes convierte tamaños en bytes ("268435456") o con sufijo humano
// ("64MiB", "256MB", "512MiB", "1GiB") a bytes int64. Devuelve 0 si está vacío o es inválido.
func parseHumanBytes(raw string) int64 {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if s == "" {
		return 0
	}
	s = strings.ReplaceAll(s, " ", "")
	if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
		return n
	}
	type unit struct {
		suf  string
		mult int64
	}
	units := []unit{
		{"GIB", 1 << 30},
		{"GB", 1 << 30},
		{"MIB", 1 << 20},
		{"MB", 1 << 20},
		{"KIB", 1 << 10},
		{"KB", 1 << 10},
		{"B", 1},
	}
	for _, u := range units {
		if strings.HasSuffix(s, u.suf) {
			num := strings.TrimSpace(strings.TrimSuffix(s, u.suf))
			if v, err := strconv.ParseFloat(num, 64); err == nil && v > 0 {
				return int64(v * float64(u.mult))
			}
			return 0
		}
	}
	return 0
}

func (s *Server) handleSiteFallback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req map[string]any
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cuerpo inválido"})
		return
	}
	var resp map[string]any
	status, err := s.Client.CallDaemon(r.Context(), http.MethodPost, "/sites/fallback", req, &resp)
	if err != nil {
		if status == http.StatusConflict && resp != nil {
			writeJSON(w, http.StatusConflict, resp)
			return
		}
		if status == 0 {
			status = http.StatusInternalServerError
		}
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleConnections(w http.ResponseWriter, r *http.Request) {
	out, code, err := s.Client.RunCLI(r.Context(), "connections", "list")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if code != 0 {
		status = http.StatusBadRequest
	}
	writeRawJSON(w, status, out)
}

func (s *Server) handleConnectionsDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name    string `json:"name"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil || req.Name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "nombre obligatorio"})
		return
	}
	args := []string{"connections", "delete", req.Name}
	if req.Confirm {
		args = append(args, "--yes")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	out, code, err := s.Client.RunCLI(ctx, args...)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if code == 2 {
		status = http.StatusConflict
	} else if code != 0 {
		status = http.StatusBadRequest
	}
	writeRawJSON(w, status, out)
}

func (s *Server) handleCloudflareGuide(w http.ResponseWriter, r *http.Request) {
	out, _, err := s.Client.RunCLI(r.Context(), "cloudflare", "guide")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeRawJSON(w, http.StatusOK, out)
}

func (s *Server) handleCloudflareVerify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req map[string]any
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cuerpo inválido"})
		return
	}
	var resp map[string]any
	if _, err := s.Client.CallDaemon(r.Context(), http.MethodPost, "/cloudflare/verify", req, &resp); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleCloudflareCreateTunnel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		AccountID string `json:"accountId"`
		ZoneID    string `json:"zoneId"`
		Name      string `json:"name"`
		Hostname  string `json:"hostname"`
		Port      int    `json:"port"`
		APIToken  string `json:"apiToken"`
		Yes       bool   `json:"yes"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cuerpo inválido"})
		return
	}
	if req.Port <= 0 {
		req.Port = 8080
	}
	if strings.TrimSpace(req.APIToken) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "falta apiToken de Cloudflare"})
		return
	}
	args := []string{
		"cloudflare", "create-tunnel",
		"--account-id", strings.TrimSpace(req.AccountID),
		"--zone-id", strings.TrimSpace(req.ZoneID),
		"--name", strings.TrimSpace(req.Name),
		"--hostname", strings.TrimSpace(req.Hostname),
		"--port", strconv.Itoa(req.Port),
		"--token-stdin",
	}
	if req.Yes {
		args = append(args, "--yes")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	out, code, err := s.Client.RunCLIWithStdin(ctx, strings.TrimSpace(req.APIToken)+"\n", args...)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if code == 2 {
		status = http.StatusConflict
	} else if code != 0 {
		status = http.StatusBadRequest
	}
	writeRawJSON(w, status, out)
}

func (s *Server) handleVPSList(w http.ResponseWriter, r *http.Request) {
	out, _, err := s.Client.RunCLI(r.Context(), "vps", "list")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeRawJSON(w, http.StatusOK, out)
}

func (s *Server) handleVPSAdd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name string `json:"name"`
		Host string `json:"host"`
		Port int    `json:"port"`
		User string `json:"user"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cuerpo inválido"})
		return
	}
	if req.Port == 0 {
		req.Port = 22
	}
	if req.User == "" {
		req.User = "deploy"
	}
	out, code, err := s.Client.RunCLI(r.Context(), "vps", "add", "--name", req.Name, "--host", req.Host, "--port", strconv.Itoa(req.Port), "--user", req.User)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if code != 0 {
		status = http.StatusBadRequest
	}
	writeRawJSON(w, status, out)
}

func (s *Server) handleVPSKeygen(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Server string `json:"server"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil || req.Server == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "servidor obligatorio"})
		return
	}
	out, code, err := s.Client.RunCLI(r.Context(), "vps", "keygen", "--server", req.Server)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if code != 0 {
		status = http.StatusBadRequest
	}
	writeRawJSON(w, status, out)
}

func (s *Server) handleVPSTrust(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Server string `json:"server"`
		Yes    bool   `json:"yes"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil || strings.TrimSpace(req.Server) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "servidor obligatorio"})
		return
	}
	args := []string{"vps", "trust", "--server", strings.TrimSpace(req.Server)}
	if req.Yes {
		args = append(args, "--yes")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	out, code, err := s.Client.RunCLI(ctx, args...)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if code == 2 {
		status = http.StatusConflict
	} else if code != 0 {
		status = http.StatusBadRequest
	}
	writeRawJSON(w, status, out)
}

func (s *Server) handleVPSTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Server string `json:"server"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil || strings.TrimSpace(req.Server) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "servidor obligatorio"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	out, code, err := s.Client.RunCLI(ctx, "vps", "test", "--server", strings.TrimSpace(req.Server))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if code != 0 {
		status = http.StatusBadRequest
	}
	writeRawJSON(w, status, out)
}

func (s *Server) handleVPSBootstrap(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Server   string `json:"server"`
		Firewall bool   `json:"firewall"`
		SSHPort  int    `json:"sshPort"`
		Yes      bool   `json:"yes"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil || strings.TrimSpace(req.Server) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "servidor obligatorio"})
		return
	}
	args := []string{"vps", "bootstrap", "--server", strings.TrimSpace(req.Server)}
	if req.Firewall {
		args = append(args, "--firewall")
	}
	if req.SSHPort > 0 {
		args = append(args, "--ssh-port", strconv.Itoa(req.SSHPort))
	}
	if req.Yes {
		args = append(args, "--yes")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	out, code, err := s.Client.RunCLI(ctx, args...)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if code == 2 {
		status = http.StatusConflict
	} else if code != 0 {
		status = http.StatusBadRequest
	}
	writeRawJSON(w, status, out)
}

func (s *Server) handleVPSDeploy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Folder       string `json:"folder"`
		Server       string `json:"server"`
		Site         string `json:"site"`
		Domain       string `json:"domain"`
		Password     string `json:"password"`
		AuthUser     string `json:"authUser"`
		AllowSecrets bool   `json:"allowSecrets"`
		Yes          bool   `json:"yes"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil ||
		strings.TrimSpace(req.Folder) == "" || strings.TrimSpace(req.Server) == "" ||
		strings.TrimSpace(req.Site) == "" || strings.TrimSpace(req.Domain) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "folder, server, site y domain son obligatorios"})
		return
	}
	args := []string{
		"vps", "deploy", cleanUserPath(req.Folder),
		"--server", strings.TrimSpace(req.Server),
		"--site", strings.TrimSpace(req.Site),
		"--domain", strings.TrimSpace(req.Domain),
	}
	if strings.TrimSpace(req.AuthUser) != "" {
		args = append(args, "--auth-user", strings.TrimSpace(req.AuthUser))
	}
	if req.AllowSecrets {
		args = append(args, "--allow-secrets")
	}
	if req.Yes {
		args = append(args, "--yes")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	var (
		out  []byte
		code int
		err  error
	)
	if req.Password != "" {
		args = append(args, "--password-stdin")
		out, code, err = s.Client.RunCLIWithStdin(ctx, req.Password+"\n", args...)
	} else {
		out, code, err = s.Client.RunCLI(ctx, args...)
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if code == 2 {
		status = http.StatusConflict
	} else if code != 0 {
		status = http.StatusBadRequest
	}
	writeRawJSON(w, status, out)
}

func (s *Server) handleVPSReleases(w http.ResponseWriter, r *http.Request) {
	serverName := strings.TrimSpace(r.URL.Query().Get("server"))
	siteName := strings.TrimSpace(r.URL.Query().Get("site"))
	if serverName == "" || siteName == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "server y site son obligatorios"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	out, code, err := s.Client.RunCLI(ctx, "vps", "releases", "--server", serverName, "--site", siteName)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if code != 0 {
		status = http.StatusBadRequest
	}
	writeRawJSON(w, status, out)
}

func (s *Server) handleVPSRollback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Server  string `json:"server"`
		Site    string `json:"site"`
		Release string `json:"release"`
		Yes     bool   `json:"yes"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil ||
		strings.TrimSpace(req.Server) == "" || strings.TrimSpace(req.Site) == "" || strings.TrimSpace(req.Release) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "server, site y release son obligatorios"})
		return
	}
	args := []string{"vps", "rollback", "--server", strings.TrimSpace(req.Server), "--site", strings.TrimSpace(req.Site), "--release", strings.TrimSpace(req.Release)}
	if req.Yes {
		args = append(args, "--yes")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	out, code, err := s.Client.RunCLI(ctx, args...)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if code == 2 {
		status = http.StatusConflict
	} else if code != 0 {
		status = http.StatusBadRequest
	}
	writeRawJSON(w, status, out)
}

func (s *Server) handleVPSStatus(w http.ResponseWriter, r *http.Request) {
	domain := strings.TrimSpace(r.URL.Query().Get("domain"))
	serverName := strings.TrimSpace(r.URL.Query().Get("server"))
	if domain == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "domain es obligatorio"})
		return
	}
	args := []string{"vps", "status", "--domain", domain}
	if serverName != "" {
		args = append(args, "--server", serverName)
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	out, code, err := s.Client.RunCLI(ctx, args...)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if code != 0 {
		status = http.StatusBadRequest
	}
	writeRawJSON(w, status, out)
}

func (s *Server) handleVPSAudit(w http.ResponseWriter, r *http.Request) {
	out, _, err := s.Client.RunCLI(r.Context(), "vps", "audit", "--limit", "40")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeRawJSON(w, http.StatusOK, out)
}

func (s *Server) handleDNSGuide(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Domain string `json:"domain"`
		IPv4   string `json:"ipv4"`
		IPv6   string `json:"ipv6"`
		CNAME  string `json:"cname"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cuerpo inválido"})
		return
	}
	args := []string{"dns", "guide", "--domain", req.Domain}
	if req.IPv4 != "" {
		args = append(args, "--ipv4", req.IPv4)
	}
	if req.IPv6 != "" {
		args = append(args, "--ipv6", req.IPv6)
	}
	if req.CNAME != "" {
		args = append(args, "--cname", req.CNAME)
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	out, code, err := s.Client.RunCLI(ctx, args...)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if code != 0 {
		status = http.StatusBadRequest
	}
	writeRawJSON(w, status, out)
}

func (s *Server) handleDNSCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Domain        string `json:"domain"`
		ExpectedIP    string `json:"expectedIp"`
		AllowExternal bool   `json:"allowExternal"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cuerpo inválido"})
		return
	}
	args := []string{"dns", "check", "--domain", req.Domain, "--expected-ip", req.ExpectedIP}
	if req.AllowExternal {
		args = append(args, "--allow-external")
	}
	out, _, err := s.Client.RunCLI(r.Context(), args...)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeRawJSON(w, http.StatusOK, out)
}

func (s *Server) handleAutostart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cuerpo inválido"})
		return
	}
	arg := "off"
	if req.Enabled {
		arg = "on"
	}
	out, code, err := s.Client.RunCLI(r.Context(), "autostart", arg)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if code != 0 {
		status = http.StatusBadRequest
	}
	writeRawJSON(w, status, out)
}

// handleUpdatesCheck consulta releases públicas en GitHub SOLO cuando el
// usuario lo pide explícitamente (LA-5; sin actualizador automático).
func (s *Server) handleUpdatesCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ConfirmExternal bool `json:"confirmExternal"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil || !req.ConfirmExternal {
		writeJSON(w, http.StatusConflict, map[string]any{
			"requiresConfirmation": true,
			"message":              "Esta acción realiza una consulta externa a GitHub Releases. Confirmá para continuar.",
		})
		return
	}
	endpoint := s.ReleasesURL
	if endpoint == "" {
		endpoint = DefaultReleasesURL
	}
	httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, endpoint, nil)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	httpReq.Header.Set("Accept", "application/vnd.github+json")
	httpReq.Header.Set("User-Agent", "Suiso-ui")
	hc := s.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := hc.Do(httpReq)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "no se pudo consultar GitHub Releases: " + err.Error()})
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		writeJSON(w, http.StatusOK, map[string]any{
			"currentVersion": Version,
			"latestVersion":  Version,
			"message":        fmt.Sprintf("Todavía no hay una versión publicada en GitHub Releases (versión instalada: %s).", Version),
		})
		return
	}
	if resp.StatusCode >= 400 {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": fmt.Sprintf("GitHub respondió HTTP %d", resp.StatusCode)})
		return
	}
	var rel struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 512*1024)).Decode(&rel); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "respuesta inválida de GitHub"})
		return
	}
	msg := fmt.Sprintf("Última versión publicada: %s (instalada: %s).", rel.TagName, Version)
	if rel.TagName == Version || "v"+Version == rel.TagName {
		msg = fmt.Sprintf("Ya tenés la última versión (%s).", rel.TagName)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"currentVersion": Version,
		"latestVersion":  rel.TagName,
		"releaseUrl":     rel.HTMLURL,
		"message":        msg,
	})
}

// handleShutdown cierra limpiamente el proceso de la interfaz gráfica sin
// detener los sitios publicados en el demonio local (AP-9).
func (s *Server) handleShutdown(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"closing": true,
		"message": "Interfaz cerrada. Tus sitios publicados siguen activos en segundo plano hasta que los detengas.",
	})
	if s.OnQuit != nil {
		go func() {
			time.Sleep(150 * time.Millisecond)
			s.OnQuit()
		}()
	}
}

func (s *Server) handleProviders(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	out, code, err := s.Client.RunCLI(ctx, "provider", "list")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if code != 0 {
		status = http.StatusBadRequest
	}
	writeRawJSON(w, status, out)
}

func (s *Server) handleCapabilities(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	out, code, err := s.Client.RunCLI(ctx, "provider", "capabilities")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if code != 0 {
		status = http.StatusBadRequest
	}
	writeRawJSON(w, status, out)
}

func (s *Server) handleProviderConnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Provider    string `json:"provider"`
		Token       string `json:"token"`
		ConfirmTest bool   `json:"confirmTest"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil || strings.TrimSpace(req.Provider) == "" || strings.TrimSpace(req.Token) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "proveedor y token son obligatorios"})
		return
	}
	args := []string{"provider", "connect", strings.TrimSpace(req.Provider), "--token-stdin"}
	if req.ConfirmTest {
		args = append(args, "--yes")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	defer cancel()
	out, code, err := s.Client.RunCLIWithStdin(ctx, strings.TrimSpace(req.Token)+"\n", args...)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if code == 2 {
		status = http.StatusConflict
	} else if code != 0 {
		status = http.StatusBadRequest
	}
	writeRawJSON(w, status, out)
}

func (s *Server) handleProviderOAuth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Provider     string `json:"provider"`
		ClientID     string `json:"clientId"`
		RedirectPort int    `json:"redirectPort"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil || strings.TrimSpace(req.Provider) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "proveedor obligatorio para OAuth"})
		return
	}
	args := []string{"provider", "oauth", strings.TrimSpace(req.Provider)}
	if cid := strings.TrimSpace(req.ClientID); cid != "" {
		args = append(args, "--client-id", cid)
	}
	if req.RedirectPort > 0 {
		args = append(args, "--redirect-port", strconv.Itoa(req.RedirectPort))
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	out, code, err := s.Client.RunCLI(ctx, args...)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if code != 0 {
		status = http.StatusBadRequest
	}
	writeRawJSON(w, status, out)
}

func (s *Server) handleProviderDeploys(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "nombre de sitio obligatorio"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	out, code, err := s.Client.RunCLI(ctx, "provider", "deploys", name)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if code != 0 {
		status = http.StatusBadRequest
	}
	writeRawJSON(w, status, out)
}

func (s *Server) handleProviderRollback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name     string `json:"name"`
		DeployID string `json:"deployId"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.DeployID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "name y deployId son obligatorios"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	defer cancel()
	out, code, err := s.Client.RunCLI(ctx, "provider", "rollback", strings.TrimSpace(req.Name), "--deploy", strings.TrimSpace(req.DeployID), "--yes")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if code != 0 {
		status = http.StatusBadRequest
	}
	writeRawJSON(w, status, out)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeRawJSON(w http.ResponseWriter, status int, raw []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}
