package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// defaultMaxConns es el límite de conexiones simultáneas por defecto.
const defaultMaxConns = 128

// Options configura el servidor estático.
type Options struct {
	Root                        string          // directorio de la release a servir
	Addr                        string          // solo loopback, formato host:puerto
	SiteConfig                  SiteConfig      // .prompt2site.json ya parseado (cero si no existe)
	MaxConns                    int             // 0 => defaultMaxConns
	PasswordHash                string          // PV-1: hash PBKDF2-SHA256 salado opcional (vacío = público)
	MultiUser                   *MultiUserStore // PEC-404: cuentas locales opcionales por sitio con TOTP 2FA y audit.jsonl
	AuthMaxAttempts             int             // 0 => defaultMaxAuthRetries (8)
	AuthWindow                  time.Duration   // 0 => defaultAuthWindow (5m)
	TrustCloudflareHeaders      bool            // FG-001: confiar en CF-Connecting-IP solo tras túnel Cloudflare (quick/named)
	TrustForwardedFor           bool            // FG-001: confiar en X-Forwarded-For solo tras proxy inverso propio
	AuthGlobalSlowdownThreshold int             // FG-001: fallos globales en ventana antes de demorar (0 => max(16, AuthMaxAttempts*2))
	AuthGlobalSlowdownStep      time.Duration   // FG-001: demora por fallo extra global (0 => 250ms; <0 desactiva)
	AuthGlobalSlowdownMax       time.Duration   // FG-001: tope de demora global por intento (0 => 2s)
	OnPasswordRehash            func(string)    // FG-002: callback invocado al rehashear un hash legado al iniciar sesión

	ReadHeaderTimeout time.Duration // 0 => 5 s
	ReadTimeout       time.Duration // 0 => 10 s
	WriteTimeout      time.Duration // 0 => 120 s
	IdleTimeout       time.Duration // 0 => 60 s
}

// Server sirve una release estática solo en loopback.
type Server struct {
	opts                   Options
	mu                     sync.RWMutex
	root                   string          // raíz absoluta con symlinks resueltos
	passwordHash           string          // PV-1: solo hash salado, nunca texto plano
	multiUser              *MultiUserStore // PEC-404: almacén opcional de usuarios por sitio
	trustCloudflareHeaders bool            // FG-001: verdadero solo con túnel Cloudflare activo
	trustForwardedFor      bool            // FG-001: verdadero solo con proxy propio configurado
	handler                http.Handler
	http                   *http.Server
	ln                     net.Listener
	maxConns               int
}

// New valida las opciones y prepara el handler.
func New(opts Options) (*Server, error) {
	if opts.Root == "" {
		return nil, errors.New("server: Root es obligatorio")
	}
	if opts.Addr == "" {
		return nil, errors.New("server: Addr es obligatorio")
	}
	host, _, err := net.SplitHostPort(opts.Addr)
	if err != nil {
		return nil, fmt.Errorf("server: Addr inválida %q: %w", opts.Addr, err)
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return nil, fmt.Errorf("server: solo se permite loopback (127.0.0.1), recibido %q", host)
	}

	root, err := resolveRootDir(opts.Root)
	if err != nil {
		return nil, err
	}

	maxConns := opts.MaxConns
	if maxConns <= 0 {
		maxConns = defaultMaxConns
	}

	s := &Server{
		opts:                   opts,
		root:                   root,
		passwordHash:           opts.PasswordHash,
		multiUser:              opts.MultiUser,
		trustCloudflareHeaders: opts.TrustCloudflareHeaders,
		trustForwardedFor:      opts.TrustForwardedFor,
		maxConns:               maxConns,
	}
	s.handler = newAuthGate(s, &staticHandler{s: s})
	s.http = &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: pick(opts.ReadHeaderTimeout, 5*time.Second),
		ReadTimeout:       pick(opts.ReadTimeout, 10*time.Second),
		WriteTimeout:      pick(opts.WriteTimeout, 120*time.Second),
		IdleTimeout:       pick(opts.IdleTimeout, 60*time.Second),
		MaxHeaderBytes:    1 << 20,
	}
	return s, nil
}

func resolveRootDir(dir string) (string, error) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("server: root: %w", err)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("server: root no resoluble: %w", err)
	}
	if fi, err := os.Stat(root); err != nil || !fi.IsDir() {
		return "", fmt.Errorf("server: root no es un directorio: %s", root)
	}
	return root, nil
}

// SetRoot cambia atómicamente el directorio raíz que sirve el servidor sin
// cortar conexiones ni descargas en curso.
func (s *Server) SetRoot(dir string) error {
	root, err := resolveRootDir(dir)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.root = root
	s.mu.Unlock()
	return nil
}

func (s *Server) currentRoot() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.root
}

// SetPasswordHash actualiza atómicamente el hash de protección básica sin
// reiniciar el servidor ni el túnel (PV-1 + MS-3 + EX-2).
func (s *Server) SetPasswordHash(hash string) {
	s.mu.Lock()
	s.passwordHash = hash
	s.mu.Unlock()
}

func (s *Server) currentPasswordHash() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.passwordHash
}

// SetMultiUser actualiza atómicamente el almacén multiusuario (PEC-404) sin reiniciar el servidor.
func (s *Server) SetMultiUser(store *MultiUserStore) {
	s.mu.Lock()
	s.multiUser = store
	s.mu.Unlock()
}

func (s *Server) currentMultiUser() *MultiUserStore {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.multiUser
}

// upgradePasswordHash reemplaza el hash solo si sigue siendo expectedOld (CAS),
// evitando pisar un cambio de contraseña concurrente al rehashear en login.
func (s *Server) upgradePasswordHash(expectedOld, newHash string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.passwordHash != expectedOld {
		return false
	}
	s.passwordHash = newHash
	return true
}

// SetTrustCloudflareHeaders actualiza atómicamente si el servidor debe confiar
// en CF-Connecting-IP (solo cuando recibe tráfico de un túnel Cloudflare
// activo en loopback; nunca en acceso directo ni modo ssh).
func (s *Server) SetTrustCloudflareHeaders(trust bool) {
	s.mu.Lock()
	s.trustCloudflareHeaders = trust
	s.mu.Unlock()
}

func (s *Server) trustProxyHeaders() (cloudflare, forwardedFor bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.trustCloudflareHeaders, s.trustForwardedFor
}

func pick(v, def time.Duration) time.Duration {
	if v > 0 {
		return v
	}
	return def
}

// Handler expone el handler (para tests).
func (s *Server) Handler() http.Handler { return s.handler }

// Listen abre el socket TCP en Addr de forma síncrona para verificar que el
// puerto está disponible antes de lanzar Serve en segundo plano.
func (s *Server) Listen() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ln != nil {
		return nil
	}
	ln, err := net.Listen("tcp", s.opts.Addr)
	if err != nil {
		return fmt.Errorf("server: listen: %w", err)
	}
	s.ln = ln
	return nil
}

// Serve escucha en Addr y sirve hasta que Shutdown cierre el servidor.
func (s *Server) Serve() error {
	if err := s.Listen(); err != nil {
		return err
	}
	s.mu.RLock()
	ln := s.ln
	s.mu.RUnlock()
	return s.http.Serve(&limitedListener{Listener: ln, sem: make(chan struct{}, s.maxConns)})
}

// Addr devuelve la dirección real en la que escucha (útil con puerto 0).
func (s *Server) Addr() string {
	s.mu.RLock()
	ln := s.ln
	s.mu.RUnlock()
	if ln != nil {
		return ln.Addr().String()
	}
	return s.opts.Addr
}

// Shutdown cierra el servidor de forma ordenada.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.http.Shutdown(ctx)
}

// staticHandler implementa la lógica de servido: GET/HEAD, anti traversal,
// anti symlinks, SPA, cleanUrls, ETag y Range.
type staticHandler struct {
	s *Server
}

func (h *staticHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	h.servePath(w, r)
}

func (h *staticHandler) servePath(w http.ResponseWriter, r *http.Request) {
	cfg := h.s.opts.SiteConfig
	root := h.s.currentRoot()
	upath := r.URL.Path
	if upath == "" {
		upath = "/"
	}

	// Anti traversal y dotfiles: se inspeccionan los segmentos ya
	// decodificados (net/http decodifica %2e%2e -> ..). Nunca se sirven
	// archivos ocultos, lo que también excluye .prompt2site.json.
	if strings.ContainsRune(upath, 0) || strings.Contains(upath, "\\") {
		h.notFound(w)
		return
	}
	for _, seg := range strings.Split(upath, "/") {
		if seg == ".." || (strings.HasPrefix(seg, ".") && seg != ".") {
			h.notFound(w)
			return
		}
	}

	clean := path.Clean(upath)
	if !strings.HasPrefix(clean, "/") {
		clean = "/" + clean
	}
	rel := strings.TrimPrefix(clean, "/")
	full := filepath.Join(root, filepath.FromSlash(rel))

	if h.serveFile(w, r, root, full) {
		return
	}
	// cleanUrls: /about -> about.html
	if cfg.CleanURLs && h.serveFile(w, r, root, full+".html") {
		return
	}

	// ¿Es un directorio con index.html?
	if fi, err := os.Stat(full); err == nil && fi.IsDir() {
		index := filepath.Join(full, "index.html")
		if _, ok := h.resolve(root, index); ok {
			if !strings.HasSuffix(upath, "/") {
				target := strings.TrimRight(clean, "/") + "/"
				if r.URL.RawQuery != "" {
					target += "?" + r.URL.RawQuery
				}
				http.Redirect(w, r, target, http.StatusMovedPermanently)
				return
			}
			if h.serveFile(w, r, root, index) {
				return
			}
		}
	}

	// SPA: cualquier ruta que no resuelve a un archivo cae en index.html.
	if cfg.SPA && h.serveFile(w, r, root, filepath.Join(root, "index.html")) {
		return
	}
	h.notFound(w)
}

// serveFile intenta servir un archivo; devuelve false si no existe o no es
// un archivo regular seguro.
func (h *staticHandler) serveFile(w http.ResponseWriter, r *http.Request, root, file string) bool {
	resolved, ok := h.resolve(root, file)
	if !ok {
		return false
	}
	fi, err := os.Stat(resolved)
	if err != nil || !fi.Mode().IsRegular() {
		return false
	}
	f, err := os.Open(resolved)
	if err != nil {
		return false
	}
	defer f.Close()

	w.Header().Set("Content-Type", contentTypeFor(resolved))
	for name, value := range h.s.opts.SiteConfig.Headers {
		w.Header().Set(name, value)
	}
	etag := fmt.Sprintf(`"%x-%x"`, fi.ModTime().Unix(), fi.Size())
	w.Header().Set("ETag", etag)

	if inm := r.Header.Get("If-None-Match"); inm != "" && etagMatches(inm, etag) {
		w.WriteHeader(http.StatusNotModified)
		return true
	}
	// ServeContent maneja Range (206/416), If-Modified-Since, HEAD y
	// Content-Length, respetando el Content-Type ya fijado.
	// Quitamos el límite fijo de escritura para transferencias de archivos
	// grandes (.apk, .zip, video) sobre redes móviles o túneles lentos.
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	http.ServeContent(w, r, filepath.Base(resolved), fi.ModTime(), f)
	return true
}

// resolve evalúa symlinks y verifica que el resultado quede dentro de la
// raíz (EvalSymlinks + verificación de prefijo; PLAN.md, sección 8).
func (h *staticHandler) resolve(root, p string) (string, bool) {
	rp, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "", false
	}
	if rp == root {
		return rp, true
	}
	if strings.HasPrefix(rp, root+string(os.PathSeparator)) {
		return rp, true
	}
	return "", false
}

func (h *staticHandler) notFound(w http.ResponseWriter) {
	http.Error(w, "not found", http.StatusNotFound)
}

// etagMatches compara If-None-Match (listas, prefijos W/ y comodín *).
func etagMatches(header, etag string) bool {
	for _, part := range strings.Split(header, ",") {
		p := strings.TrimPrefix(strings.TrimSpace(part), "W/")
		if p == "*" || p == etag {
			return true
		}
	}
	return false
}

// limitedListener limita las conexiones simultáneas con backpressure: si se
// alcanza el tope, Accept espera a que se libere un slot.
type limitedListener struct {
	net.Listener
	sem chan struct{}
}

func (l *limitedListener) Accept() (net.Conn, error) {
	l.sem <- struct{}{}
	c, err := l.Listener.Accept()
	if err != nil {
		<-l.sem
		return nil, err
	}
	return &limitedConn{Conn: c, release: func() { <-l.sem }}, nil
}

// limitedConn libera el slot de conexión al cerrarse.
type limitedConn struct {
	net.Conn
	once    sync.Once
	release func()
}

func (c *limitedConn) Close() error {
	c.once.Do(c.release)
	return c.Conn.Close()
}
