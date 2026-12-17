package share

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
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
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"click2site/internal/explorer"
	"click2site/internal/release"
	"click2site/internal/server"
)

const (
	guestCookieName       = "__fg_share_sess"
	defaultMaxGuests      = 20
	defaultMaxUploadBytes = 32 << 20  // 32 MiB por archivo
	defaultMaxRoomQuota   = 256 << 20 // 256 MiB por sala
	defaultPollTimeout    = 25 * time.Second
	defaultJoinMaxRetries = 8
	defaultJoinWindow     = 5 * time.Minute
	maxChunkSizeBytes     = 4 << 20 // 4 MiB por bloque
)

// CreateOptions configura la apertura de una sala compartida (H3 y H4).
type CreateOptions struct {
	Root           string        // carpeta compartida
	MetaDir        string        // carpeta externa para historial/papelera
	AllowDownload  bool          // permitir descarga en link de Ver
	AllowEditLink  bool          // generar también un link separado de Editar (H4-01)
	ForceFollow    bool          // "obligar a seguir" en links de Ver (H3-06)
	Password       string        // contraseña opcional (H3-07, min 8 chars)
	TTL            time.Duration // vencimiento de la sala (0 => 4 horas)
	MaxGuests      int           // 0 => 20 (límite seguro para Quick Tunnels)
	MaxUploadBytes int64         // 0 => 32 MiB
	MaxRoomQuota   int64         // 0 => 256 MiB
	AllowSecrets   bool          // confirmación explícita si el escáner detectó secretos
}

// PresenterState describe qué está mostrando el dueño (H3-04, H3-06, PEC-803).
type PresenterState struct {
	Seq       uint64       `json:"seq"`
	RelDir    string       `json:"relDir"`
	RelPath   string       `json:"relPath"`
	Position  string       `json:"position,omitempty"` // ej. página PDF, scroll %, tiempo video
	Pointer   *PointerMark `json:"pointer,omitempty"`  // marca temporal sin tocar el archivo
	UpdatedAt string       `json:"updatedAt"`
}

// PointerMark señala una zona de la vista actual sin modificar el archivo (PEC-803).
type PointerMark struct {
	X     float64 `json:"x"` // 0..100
	Y     float64 `json:"y"` // 0..100
	Label string  `json:"label,omitempty"`
}

// GuestInfo expone datos no sensibles de un invitado conectado (H3-08).
type GuestInfo struct {
	ID        string `json:"id"`
	Nickname  string `json:"nickname"`
	Color     string `json:"color"`
	Role      string `json:"role"` // view | edit
	JoinedAt  string `json:"joinedAt"`
	LastSeen  string `json:"lastSeen"`
	Following bool   `json:"following"`
}

// RoomSummary resume una sala para el panel del dueño (PEC-810).
type RoomSummary struct {
	ID                string         `json:"id"`
	Root              string         `json:"root"`
	RootName          string         `json:"rootName"`
	GuestBaseURL      string         `json:"guestBaseUrl"`
	GuestPort         int            `json:"guestPort"`
	AllowDownload     bool           `json:"allowDownload"`
	HasEditLink       bool           `json:"hasEditLink"`
	ForceFollow       bool           `json:"forceFollow"`
	PasswordProtected bool           `json:"passwordProtected"`
	CreatedAt         string         `json:"createdAt"`
	ExpiresAt         string         `json:"expiresAt"`
	GuestCount        int            `json:"guestCount"`
	Guests            []GuestInfo    `json:"guests"`
	Presenter         PresenterState `json:"presenter"`
}

// CreateResult incluye los links generados una sola vez (los tokens nunca se
// guardan en texto plano; el servidor conserva solo su hash SHA-256).
type CreateResult struct {
	Summary   RoomSummary `json:"summary"`
	ViewURL   string      `json:"viewUrl"`
	EditURL   string      `json:"editUrl,omitempty"`
	ViewQRSvg string      `json:"viewQrSvg"`
	EditQRSvg string      `json:"editQrSvg,omitempty"`
}

// SecretScanReport resume el escaneo previo antes de compartir (H3-01).
type SecretScanReport struct {
	Root     string            `json:"root"`
	Files    int               `json:"files"`
	Bytes    int64             `json:"bytes"`
	Findings []release.Finding `json:"findings"`
}

type guestSession struct {
	id        string
	nickname  string
	color     string
	role      string // view | edit
	joinedAt  time.Time
	lastSeen  time.Time
	following bool
	revoked   bool
}

type uploadSession struct {
	id         string
	relPath    string
	expectedSz int64
	written    int64
	author     string
	tempPath   string
	file       *os.File
}

// Room es una sala compartida con servidor HTTP propio estrictamente en 127.0.0.1.
type Room struct {
	id        string
	store     *explorer.Store
	createdAt time.Time
	expiresAt time.Time

	viewTokenHash [32]byte
	hasEditToken  bool
	editTokenHash [32]byte
	passwordHash  string

	allowDownload  bool
	maxGuests      int
	maxUploadBytes int64
	maxRoomQuota   int64

	ln   net.Listener
	http *http.Server
	port int

	mu            sync.Mutex
	closed        bool
	forceFollow   bool
	presenter     PresenterState
	guests        map[string]*guestSession // key = sha256(cookieToken)
	guestByID     map[string]*guestSession
	notifyCh      chan struct{}
	uploads       map[string]*uploadSession
	uploadedBytes int64
	joinFails     map[string][]time.Time
	pollTimeout   time.Duration
}

// Manager administra todas las salas compartidas activas del dueño (PEC-810).
type Manager struct {
	mu    sync.Mutex
	rooms map[string]*Room
}

// NewManager crea un administrador de salas compartidas vacío.
func NewManager() *Manager {
	return &Manager{rooms: make(map[string]*Room)}
}

// ScanBeforeShare escanea la carpeta contra el escáner de secretos antes de
// crear el link compartido (H3-01).
func ScanBeforeShare(rootDir string) (SecretScanReport, error) {
	st, err := explorer.Open(explorer.Options{Root: rootDir})
	if err != nil {
		return SecretScanReport{}, err
	}
	rep := SecretScanReport{Root: st.Root(), Findings: []release.Finding{}}
	err = filepath.WalkDir(st.Root(), func(p string, d os.DirEntry, werr error) error {
		if werr != nil || d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			return nil
		}
		rep.Files++
		rep.Bytes += info.Size()
		rel, rerr := filepath.Rel(st.Root(), p)
		if rerr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(d.Name(), ".env") {
			rep.Findings = append(rep.Findings, release.Finding{
				File:    rel,
				Pattern: "archivo .env sensible",
				Snippet: "[OCULTO]",
			})
			return nil
		}
		findings, _, serr := release.ScanFilePath(p, rel)
		if serr == nil && len(findings) > 0 {
			rep.Findings = append(rep.Findings, findings...)
		}
		return nil
	})
	return rep, err
}

// Create abre una nueva sala en su propio puerto loopback (Guía F paso 1).
func (m *Manager) Create(opts CreateOptions) (CreateResult, error) {
	st, err := explorer.Open(explorer.Options{Root: opts.Root, MetaDir: opts.MetaDir})
	if err != nil {
		return CreateResult{}, err
	}
	if !opts.AllowSecrets {
		scan, serr := ScanBeforeShare(st.Root())
		if serr == nil && len(scan.Findings) > 0 {
			return CreateResult{}, fmt.Errorf("se detectaron %d posible(s) secreto(s) en la carpeta; confirmá explícitamente antes de compartir", len(scan.Findings))
		}
	}

	var pwHash string
	if opts.Password != "" {
		h, herr := server.HashPassword(opts.Password)
		if herr != nil {
			return CreateResult{}, herr
		}
		pwHash = h
	}

	ttl := opts.TTL
	if ttl <= 0 {
		ttl = 4 * time.Hour
	}
	maxGuests := opts.MaxGuests
	if maxGuests <= 0 {
		maxGuests = defaultMaxGuests
	}
	maxUpload := opts.MaxUploadBytes
	if maxUpload <= 0 {
		maxUpload = defaultMaxUploadBytes
	}
	maxQuota := opts.MaxRoomQuota
	if maxQuota <= 0 {
		maxQuota = defaultMaxRoomQuota
	}

	viewToken, viewHash, err := newToken32()
	if err != nil {
		return CreateResult{}, err
	}
	var editToken string
	var editHash [32]byte
	if opts.AllowEditLink {
		editToken, editHash, err = newToken32()
		if err != nil {
			return CreateResult{}, err
		}
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return CreateResult{}, fmt.Errorf("share: listen loopback: %w", err)
	}
	now := time.Now().UTC()
	room := &Room{
		id:             newShortID("sala"),
		store:          st,
		createdAt:      now,
		expiresAt:      now.Add(ttl),
		viewTokenHash:  viewHash,
		hasEditToken:   opts.AllowEditLink,
		editTokenHash:  editHash,
		passwordHash:   pwHash,
		allowDownload:  opts.AllowDownload,
		forceFollow:    opts.ForceFollow,
		maxGuests:      maxGuests,
		maxUploadBytes: maxUpload,
		maxRoomQuota:   maxQuota,
		ln:             ln,
		port:           ln.Addr().(*net.TCPAddr).Port,
		presenter:      PresenterState{Seq: 1, UpdatedAt: now.Format(time.RFC3339)},
		guests:         make(map[string]*guestSession),
		guestByID:      make(map[string]*guestSession),
		notifyCh:       make(chan struct{}),
		uploads:        make(map[string]*uploadSession),
		joinFails:      make(map[string][]time.Time),
		pollTimeout:    defaultPollTimeout,
	}
	room.http = &http.Server{
		Handler:           room.handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	go func() { _ = room.http.Serve(ln) }()

	m.mu.Lock()
	m.rooms[room.id] = room
	m.mu.Unlock()

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", room.port)
	viewURL := baseURL + "/#token=" + viewToken
	viewQR, err := EncodeQR(viewURL)
	if err != nil {
		_ = m.Close(room.id)
		return CreateResult{}, err
	}
	res := CreateResult{
		Summary:   room.Summary(),
		ViewURL:   viewURL,
		ViewQRSvg: viewQR.SVG(5),
	}
	if opts.AllowEditLink {
		res.EditURL = baseURL + "/#token=" + editToken
		if eqr, qerr := EncodeQR(res.EditURL); qerr == nil {
			res.EditQRSvg = eqr.SVG(5)
		}
	}
	return res, nil
}

// Get devuelve una sala activa por ID.
func (m *Manager) Get(id string) (*Room, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rooms[id]
	return r, ok
}

// List devuelve el resumen de todas las salas abiertas (PEC-810).
func (m *Manager) List() []RoomSummary {
	m.mu.Lock()
	rooms := make([]*Room, 0, len(m.rooms))
	for _, r := range m.rooms {
		rooms = append(rooms, r)
	}
	m.mu.Unlock()

	out := make([]RoomSummary, 0, len(rooms))
	for _, r := range rooms {
		out = append(out, r.Summary())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out
}

// Close cierra e invalida instantáneamente una sala y todas sus sesiones (H3-03).
func (m *Manager) Close(id string) error {
	m.mu.Lock()
	r, ok := m.rooms[id]
	if ok {
		delete(m.rooms, id)
	}
	m.mu.Unlock()
	if !ok {
		return explorer.ErrNotFound
	}
	return r.Close()
}

// CloseAll cierra e invalida todas las salas abiertas de una vez (PEC-810).
func (m *Manager) CloseAll() int {
	m.mu.Lock()
	rooms := make([]*Room, 0, len(m.rooms))
	for id, r := range m.rooms {
		rooms = append(rooms, r)
		delete(m.rooms, id)
	}
	m.mu.Unlock()
	for _, r := range rooms {
		_ = r.Close()
	}
	return len(rooms)
}

// Close detiene el servidor de invitados e invalida sesiones/subidas en curso.
func (r *Room) Close() error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	for _, g := range r.guests {
		g.revoked = true
	}
	for id, u := range r.uploads {
		_ = u.file.Close()
		_ = os.Remove(u.tempPath)
		delete(r.uploads, id)
	}
	r.broadcastLocked()
	r.mu.Unlock()

	// Dar una ventana breve para vaciar respuestas en curso y, si algún invitado
	// mantiene un socket abierto (descarga/keep-alive), cortar al instante (H3-03).
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()
	if err := r.http.Shutdown(ctx); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return r.http.Close()
		}
		return err
	}
	return nil
}

// Summary devuelve el estado actual de la sala sin exponer tokens ni hashes.
func (r *Room) Summary() RoomSummary {
	r.mu.Lock()
	defer r.mu.Unlock()
	guests := make([]GuestInfo, 0, len(r.guestByID))
	for _, g := range r.guestByID {
		if g.revoked {
			continue
		}
		guests = append(guests, GuestInfo{
			ID:        g.id,
			Nickname:  g.nickname,
			Color:     g.color,
			Role:      g.role,
			JoinedAt:  g.joinedAt.Format(time.RFC3339),
			LastSeen:  g.lastSeen.Format(time.RFC3339),
			Following: g.following,
		})
	}
	sort.Slice(guests, func(i, j int) bool { return guests[i].JoinedAt < guests[j].JoinedAt })
	return RoomSummary{
		ID:                r.id,
		Root:              r.store.Root(),
		RootName:          filepath.Base(r.store.Root()),
		GuestBaseURL:      fmt.Sprintf("http://127.0.0.1:%d", r.port),
		GuestPort:         r.port,
		AllowDownload:     r.allowDownload,
		HasEditLink:       r.hasEditToken,
		ForceFollow:       r.forceFollow,
		PasswordProtected: r.passwordHash != "",
		CreatedAt:         r.createdAt.Format(time.RFC3339),
		ExpiresAt:         r.expiresAt.Format(time.RFC3339),
		GuestCount:        len(guests),
		Guests:            guests,
		Presenter:         r.presenter,
	}
}

// UpdatePresenter actualiza la carpeta, archivo, posición o puntero que el
// dueño está mostrando y despierta al instante todos los long-polls (H3-04).
func (r *Room) UpdatePresenter(relDir, relPath, position string, pointer *PointerMark, forceFollow *bool) (PresenterState, error) {
	if relDir != "" {
		clean, err := explorer.CleanRelPath(relDir)
		if err != nil {
			return PresenterState{}, err
		}
		relDir = clean
	}
	if relPath != "" {
		clean, err := explorer.CleanRelPath(relPath)
		if err != nil {
			return PresenterState{}, err
		}
		relPath = clean
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return PresenterState{}, errors.New("la sala está cerrada")
	}
	if forceFollow != nil {
		r.forceFollow = *forceFollow
	}
	r.presenter.Seq++
	r.presenter.RelDir = relDir
	r.presenter.RelPath = relPath
	r.presenter.Position = position
	r.presenter.Pointer = pointer
	r.presenter.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	r.broadcastLocked()
	return r.presenter, nil
}

// KickGuest expulsa a un invitado revocando su sesión al instante (H3-08).
func (r *Room) KickGuest(guestID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	g, ok := r.guestByID[guestID]
	if !ok {
		return false
	}
	g.revoked = true
	delete(r.guestByID, guestID)
	r.broadcastLocked()
	return true
}

// History lista el historial de cambios de la carpeta compartida (H4-04).
func (r *Room) History(relPath string) ([]explorer.HistoryEntry, error) {
	return r.store.ListHistory(relPath)
}

// RestoreHistory restaura una versión archivada desde el panel del dueño (H4-04).
func (r *Room) RestoreHistory(relPath, versionID string) (explorer.SaveResult, error) {
	return r.store.RestoreHistory(relPath, versionID, "dueño")
}

// GuestBaseURL devuelve la URL loopback del puerto de invitados.
func (r *Room) GuestBaseURL() string {
	return fmt.Sprintf("http://127.0.0.1:%d", r.port)
}

func (r *Room) broadcastLocked() {
	close(r.notifyCh)
	r.notifyCh = make(chan struct{})
}

func (r *Room) isExpiredOrClosedLocked() bool {
	return r.closed || time.Now().UTC().After(r.expiresAt)
}

// ---- HTTP handler del puerto de invitados ----

func (r *Room) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", r.handleGuestPage)
	mux.HandleFunc("/__share/join", r.handleJoin)
	mux.HandleFunc("/__share/logout", r.handleLogout)
	mux.HandleFunc("/__share/api/me", r.requireGuest(r.handleMe))
	mux.HandleFunc("/__share/api/poll", r.requireGuest(r.handlePoll))
	mux.HandleFunc("/__share/api/list", r.requireGuest(r.handleList))
	mux.HandleFunc("/__share/api/stat", r.requireGuest(r.handleStat))
	mux.HandleFunc("/__share/api/file", r.requireGuest(r.handleFile))
	mux.HandleFunc("/__share/api/save", r.requireEditor(r.handleSave))
	mux.HandleFunc("/__share/api/upload/init", r.requireEditor(r.handleUploadInit))
	mux.HandleFunc("/__share/api/upload/chunk", r.requireEditor(r.handleUploadChunk))
	mux.HandleFunc("/__share/api/upload/finish", r.requireEditor(r.handleUploadFinish))
	mux.HandleFunc("/__share/api/history", r.requireGuest(r.handleHistory))

	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		r.mu.Lock()
		expired := r.isExpiredOrClosedLocked()
		r.mu.Unlock()
		if expired {
			http.Error(w, "esta sala compartida venció o fue cerrada por el dueño", http.StatusGone)
			return
		}
		mux.ServeHTTP(w, req)
	})
}

func (r *Room) handleGuestPage(w http.ResponseWriter, req *http.Request) {
	if req.URL.Path != "/" {
		http.NotFound(w, req)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(guestPageHTML))
}

func (r *Room) handleJoin(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	if !r.checkSameOrigin(req) {
		http.Error(w, "origen inválido", http.StatusForbidden)
		return
	}
	ip := remoteIPOnly(req.RemoteAddr)
	if r.isJoinRateLimited(ip) {
		http.Error(w, "demasiados intentos fallidos", http.StatusTooManyRequests)
		return
	}

	req.Body = http.MaxBytesReader(w, req.Body, 8192)
	var body struct {
		Token    string `json:"token"`
		Nickname string `json:"nickname"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		http.Error(w, "solicitud inválida", http.StatusBadRequest)
		return
	}

	role, ok := r.matchLinkToken(strings.TrimSpace(body.Token))
	if !ok {
		r.recordJoinFail(ip)
		http.Error(w, "enlace inválido o revocado", http.StatusUnauthorized)
		return
	}
	if r.passwordHash != "" {
		if body.Password == "" {
			writeShareJSON(w, http.StatusUnauthorized, map[string]any{
				"error":            "se requiere contraseña",
				"passwordRequired": true,
			})
			return
		}
		if !server.VerifyPassword(body.Password, r.passwordHash) {
			r.recordJoinFail(ip)
			http.Error(w, "contraseña incorrecta", http.StatusUnauthorized)
			return
		}
	}

	r.clearJoinFails(ip)
	nick := strings.TrimSpace(body.Nickname)
	if nick == "" {
		nick = "Invitado"
	}
	if len([]rune(nick)) > 32 {
		nick = string([]rune(nick)[:32])
	}

	cookieToken, cookieHash, err := newToken32()
	if err != nil {
		http.Error(w, "error interno", http.StatusInternalServerError)
		return
	}
	cookieKey := hex.EncodeToString(cookieHash[:])

	r.mu.Lock()
	activeCount := 0
	for _, g := range r.guestByID {
		if !g.revoked {
			activeCount++
		}
	}
	if activeCount >= r.maxGuests {
		r.mu.Unlock()
		http.Error(w, "la sala alcanzó el límite de invitados simultáneos", http.StatusTooManyRequests)
		return
	}
	now := time.Now().UTC()
	gs := &guestSession{
		id:        newShortID("inv"),
		nickname:  nick,
		color:     pickGuestColor(activeCount),
		role:      role,
		joinedAt:  now,
		lastSeen:  now,
		following: role == "view",
	}
	r.guests[cookieKey] = gs
	r.guestByID[gs.id] = gs
	r.mu.Unlock()

	secure := req.TLS != nil || strings.EqualFold(req.Header.Get("X-Forwarded-Proto"), "https")
	http.SetCookie(w, &http.Cookie{
		Name:     guestCookieName,
		Value:    cookieToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  r.expiresAt,
	})
	writeShareJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"guestId":       gs.id,
		"nickname":      gs.nickname,
		"role":          gs.role,
		"allowDownload": r.allowDownload || gs.role == "edit",
		"forceFollow":   r.isForceFollowFor(gs),
		"rootName":      filepath.Base(r.store.Root()),
	})
}

func (r *Room) handleLogout(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	if c, err := req.Cookie(guestCookieName); err == nil {
		sum := sha256.Sum256([]byte(c.Value))
		key := hex.EncodeToString(sum[:])
		r.mu.Lock()
		if gs, ok := r.guests[key]; ok {
			gs.revoked = true
			delete(r.guestByID, gs.id)
			delete(r.guests, key)
		}
		r.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{
		Name:     guestCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	writeShareJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type guestHandlerFunc func(w http.ResponseWriter, req *http.Request, gs *guestSession)

func (r *Room) requireGuest(next guestHandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		gs := r.sessionFromRequest(req)
		if gs == nil {
			http.Error(w, "sesión inválida o revocada", http.StatusUnauthorized)
			return
		}
		next(w, req, gs)
	}
}

func (r *Room) requireEditor(next guestHandlerFunc) http.HandlerFunc {
	return r.requireGuest(func(w http.ResponseWriter, req *http.Request, gs *guestSession) {
		if req.Method != http.MethodPost && req.Method != http.MethodPut {
			http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
			return
		}
		if !r.checkSameOrigin(req) {
			http.Error(w, "origen o Host inválido", http.StatusForbidden)
			return
		}
		if gs.role != "edit" {
			http.Error(w, "este enlace es solo de visualización (no permite editar)", http.StatusForbidden)
			return
		}
		next(w, req, gs)
	})
}

func (r *Room) sessionFromRequest(req *http.Request) *guestSession {
	c, err := req.Cookie(guestCookieName)
	if err != nil || c.Value == "" {
		return nil
	}
	sum := sha256.Sum256([]byte(c.Value))
	key := hex.EncodeToString(sum[:])
	r.mu.Lock()
	defer r.mu.Unlock()
	gs, ok := r.guests[key]
	if !ok || gs.revoked || r.isExpiredOrClosedLocked() {
		return nil
	}
	gs.lastSeen = time.Now().UTC()
	return gs
}

func (r *Room) isForceFollowFor(gs *guestSession) bool {
	r.mu.Lock()
	ff := r.forceFollow
	r.mu.Unlock()
	return ff && gs.role == "view"
}

func (r *Room) handleMe(w http.ResponseWriter, req *http.Request, gs *guestSession) {
	r.mu.Lock()
	pres := r.presenter
	ff := r.forceFollow && gs.role == "view"
	r.mu.Unlock()
	writeShareJSON(w, http.StatusOK, map[string]any{
		"guestId":       gs.id,
		"nickname":      gs.nickname,
		"color":         gs.color,
		"role":          gs.role,
		"allowDownload": r.allowDownload || gs.role == "edit",
		"forceFollow":   ff,
		"rootName":      filepath.Base(r.store.Root()),
		"presenter":     pres,
	})
}

// handlePoll implementa long polling (sin SSE) para sincronización en <2s (H3-04).
func (r *Room) handlePoll(w http.ResponseWriter, req *http.Request, gs *guestSession) {
	since, _ := strconv.ParseUint(req.URL.Query().Get("since"), 10, 64)
	if f := req.URL.Query().Get("following"); f == "0" || f == "false" {
		r.mu.Lock()
		if !(r.forceFollow && gs.role == "view") {
			gs.following = false
		}
		r.mu.Unlock()
	} else if f == "1" || f == "true" {
		r.mu.Lock()
		gs.following = true
		r.mu.Unlock()
	}

	r.mu.Lock()
	if r.presenter.Seq > since || r.closed || gs.revoked {
		revoked := gs.revoked
		closed := r.closed
		pres := r.presenter
		ff := r.forceFollow && gs.role == "view"
		r.mu.Unlock()
		if revoked || closed {
			http.Error(w, "sesión revocada", http.StatusUnauthorized)
			return
		}
		writeShareJSON(w, http.StatusOK, map[string]any{"presenter": pres, "forceFollow": ff})
		return
	}
	ch := r.notifyCh
	timeout := r.pollTimeout
	r.mu.Unlock()

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ch:
	case <-timer.C:
	case <-req.Context().Done():
		return
	}

	r.mu.Lock()
	revoked := gs.revoked
	closed := r.closed
	pres := r.presenter
	ff := r.forceFollow && gs.role == "view"
	r.mu.Unlock()
	if revoked || closed {
		http.Error(w, "sesión revocada", http.StatusUnauthorized)
		return
	}
	writeShareJSON(w, http.StatusOK, map[string]any{"presenter": pres, "forceFollow": ff})
}

func (r *Room) handleList(w http.ResponseWriter, req *http.Request, gs *guestSession) {
	relDir := req.URL.Query().Get("dir")
	r.mu.Lock()
	ff := r.forceFollow && gs.role == "view"
	pres := r.presenter
	r.mu.Unlock()

	if ff {
		// Con "obligar a seguir", solo se expone la carpeta/archivo actual del presentador (H3-06).
		entries := []explorer.Entry{}
		if pres.RelPath != "" {
			if e, err := r.store.Stat(pres.RelPath); err == nil {
				entries = append(entries, e)
			}
		}
		writeShareJSON(w, http.StatusOK, explorer.ListResult{
			RootName: filepath.Base(r.store.Root()),
			RelDir:   pres.RelDir,
			Entries:  entries,
			Total:    len(entries),
			Limit:    len(entries),
		})
		return
	}

	offset, _ := strconv.Atoi(req.URL.Query().Get("offset"))
	limit, _ := strconv.Atoi(req.URL.Query().Get("limit"))
	res, err := r.store.List(relDir, explorer.ListOptions{
		SortBy: req.URL.Query().Get("sort"),
		Desc:   req.URL.Query().Get("desc") == "1",
		Offset: offset,
		Limit:  limit,
	})
	if err != nil {
		writeExplorerErr(w, err)
		return
	}
	writeShareJSON(w, http.StatusOK, res)
}

func (r *Room) handleStat(w http.ResponseWriter, req *http.Request, gs *guestSession) {
	relPath := req.URL.Query().Get("path")
	if !r.canAccessPath(gs, relPath) {
		http.Error(w, "modo seguir obligatorio: solo se permite ver el archivo actual del presentador", http.StatusForbidden)
		return
	}
	e, err := r.store.Stat(relPath)
	if err != nil {
		writeExplorerErr(w, err)
		return
	}
	writeShareJSON(w, http.StatusOK, e)
}

func (r *Room) handleFile(w http.ResponseWriter, req *http.Request, gs *guestSession) {
	relPath := req.URL.Query().Get("path")
	if !r.canAccessPath(gs, relPath) {
		http.Error(w, "modo seguir obligatorio: solo se permite ver el archivo actual del presentador", http.StatusForbidden)
		return
	}
	if req.URL.Query().Get("download") == "1" && !r.allowDownload && gs.role != "edit" {
		http.Error(w, "las descargas no están habilitadas en este enlace", http.StatusForbidden)
		return
	}
	f, entry, err := r.store.OpenRead(relPath)
	if err != nil {
		writeExplorerErr(w, err)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		http.Error(w, "error al leer archivo", http.StatusInternalServerError)
		return
	}
	if entry.Isolated {
		w.Header().Set("Content-Security-Policy", "sandbox")
	}
	if req.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", entry.Name))
	} else if entry.Mime != "" {
		w.Header().Set("Content-Type", entry.Mime)
	}
	http.ServeContent(w, req, entry.Name, fi.ModTime(), f)
}

func (r *Room) handleSave(w http.ResponseWriter, req *http.Request, gs *guestSession) {
	req.Body = http.MaxBytesReader(w, req.Body, r.maxUploadBytes+1024)
	var body struct {
		RelPath         string `json:"relPath"`
		Content         string `json:"content"`
		ExpectedVersion string `json:"expectedVersion"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		http.Error(w, "solicitud inválida", http.StatusBadRequest)
		return
	}
	res, err := r.store.SaveFile(body.RelPath, []byte(body.Content), explorer.SaveOptions{
		ExpectedVersion:  body.ExpectedVersion,
		KeepConflictCopy: true, // H4-03: conserva ambas versiones si cambió
		Author:           gs.nickname,
		Note:             "edición compartida",
	})
	if err != nil {
		writeExplorerErr(w, err)
		return
	}
	writeShareJSON(w, http.StatusOK, res)
}

// ---- Subida por partes (H4-02) ----

func (r *Room) handleUploadInit(w http.ResponseWriter, req *http.Request, gs *guestSession) {
	req.Body = http.MaxBytesReader(w, req.Body, 8192)
	var body struct {
		RelPath string `json:"relPath"`
		Size    int64  `json:"size"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		http.Error(w, "solicitud inválida", http.StatusBadRequest)
		return
	}
	cleanRel, err := explorer.CleanRelPath(body.RelPath)
	if err != nil || cleanRel == "" {
		http.Error(w, "ruta de destino inválida", http.StatusBadRequest)
		return
	}
	if body.Size < 0 || body.Size > r.maxUploadBytes {
		http.Error(w, fmt.Sprintf("el archivo supera el tope de %d MiB", r.maxUploadBytes>>20), http.StatusRequestEntityTooLarge)
		return
	}
	r.mu.Lock()
	if r.uploadedBytes+body.Size > r.maxRoomQuota {
		r.mu.Unlock()
		http.Error(w, "cupo total de subida de la sala alcanzado", http.StatusRequestEntityTooLarge)
		return
	}
	r.mu.Unlock()

	tmp, err := os.CreateTemp("", "fg-share-up-*")
	if err != nil {
		http.Error(w, "no se pudo preparar subida", http.StatusInternalServerError)
		return
	}
	id := newShortID("up")
	r.mu.Lock()
	r.uploads[id] = &uploadSession{
		id:         id,
		relPath:    cleanRel,
		expectedSz: body.Size,
		author:     gs.nickname,
		tempPath:   tmp.Name(),
		file:       tmp,
	}
	r.mu.Unlock()
	writeShareJSON(w, http.StatusOK, map[string]any{"uploadId": id, "chunkMaxBytes": maxChunkSizeBytes})
}

func (r *Room) handleUploadChunk(w http.ResponseWriter, req *http.Request, gs *guestSession) {
	id := req.URL.Query().Get("id")
	r.mu.Lock()
	up, ok := r.uploads[id]
	r.mu.Unlock()
	if !ok {
		http.Error(w, "subida inexistente", http.StatusNotFound)
		return
	}
	req.Body = http.MaxBytesReader(w, req.Body, maxChunkSizeBytes)
	chunk, err := io.ReadAll(req.Body)
	if err != nil {
		http.Error(w, "bloque demasiado grande o inválido", http.StatusRequestEntityTooLarge)
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if up.written+int64(len(chunk)) > r.maxUploadBytes || r.uploadedBytes+int64(len(chunk)) > r.maxRoomQuota {
		http.Error(w, "supera el límite de tamaño permitido", http.StatusRequestEntityTooLarge)
		return
	}
	n, werr := up.file.Write(chunk)
	if werr != nil {
		http.Error(w, "error escribiendo bloque", http.StatusInternalServerError)
		return
	}
	up.written += int64(n)
	r.uploadedBytes += int64(n)
	writeShareJSON(w, http.StatusOK, map[string]any{"received": up.written})
}

func (r *Room) handleUploadFinish(w http.ResponseWriter, req *http.Request, gs *guestSession) {
	id := req.URL.Query().Get("id")
	expectedVer := req.URL.Query().Get("expectedVersion")
	r.mu.Lock()
	up, ok := r.uploads[id]
	if ok {
		delete(r.uploads, id)
	}
	r.mu.Unlock()
	if !ok {
		http.Error(w, "subida inexistente", http.StatusNotFound)
		return
	}
	defer os.Remove(up.tempPath)
	_ = up.file.Sync()
	_ = up.file.Close()

	if up.expectedSz > 0 && up.written != up.expectedSz {
		http.Error(w, "tamaño subido no coincide con lo anunciado", http.StatusBadRequest)
		return
	}
	data, err := os.ReadFile(up.tempPath)
	if err != nil {
		http.Error(w, "error leyendo subida", http.StatusInternalServerError)
		return
	}
	res, err := r.store.SaveFile(up.relPath, data, explorer.SaveOptions{
		ExpectedVersion:  expectedVer,
		KeepConflictCopy: true,
		Author:           up.author,
		Note:             "subida por partes",
	})
	if err != nil {
		writeExplorerErr(w, err)
		return
	}
	writeShareJSON(w, http.StatusOK, res)
}

func (r *Room) handleHistory(w http.ResponseWriter, req *http.Request, gs *guestSession) {
	relPath := req.URL.Query().Get("path")
	hist, err := r.store.ListHistory(relPath)
	if err != nil {
		writeExplorerErr(w, err)
		return
	}
	writeShareJSON(w, http.StatusOK, map[string]any{"history": hist})
}

// ---- Helpers de seguridad ----

func (r *Room) canAccessPath(gs *guestSession, relPath string) bool {
	clean, err := explorer.CleanRelPath(relPath)
	if err != nil || clean == "" {
		return false
	}
	r.mu.Lock()
	ff := r.forceFollow && gs.role == "view"
	allowed := r.presenter.RelPath
	r.mu.Unlock()
	if !ff {
		return true
	}
	return allowed != "" && path.Clean("/"+clean) == path.Clean("/"+allowed)
}

func (r *Room) matchLinkToken(raw string) (string, bool) {
	if len(raw) < 32 {
		return "", false
	}
	sum := sha256.Sum256([]byte(raw))
	if subtle.ConstantTimeCompare(sum[:], r.viewTokenHash[:]) == 1 {
		return "view", true
	}
	if r.hasEditToken && subtle.ConstantTimeCompare(sum[:], r.editTokenHash[:]) == 1 {
		return "edit", true
	}
	return "", false
}

func (r *Room) checkSameOrigin(req *http.Request) bool {
	host := strings.TrimSpace(req.Host)
	if host == "" {
		return false
	}
	origin := strings.TrimSpace(req.Header.Get("Origin"))
	if origin == "" {
		return true // clientes sin header Origin (p. ej. curl/tests directos same-host)
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, host)
}

func (r *Room) isJoinRateLimited(ip string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	cutoff := time.Now().Add(-defaultJoinWindow)
	list := pruneTimes(r.joinFails[ip], cutoff)
	r.joinFails[ip] = list
	return len(list) >= defaultJoinMaxRetries
}

func (r *Room) recordJoinFail(ip string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-defaultJoinWindow)
	r.joinFails[ip] = append(pruneTimes(r.joinFails[ip], cutoff), now)
}

func (r *Room) clearJoinFails(ip string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.joinFails, ip)
}

func pruneTimes(ts []time.Time, cutoff time.Time) []time.Time {
	out := ts[:0]
	for _, t := range ts {
		if t.After(cutoff) {
			out = append(out, t)
		}
	}
	return out
}

func remoteIPOnly(addr string) string {
	h, _, err := net.SplitHostPort(addr)
	if err == nil && h != "" {
		return h
	}
	return addr
}

func newToken32() (string, [32]byte, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", [32]byte{}, err
	}
	tok := hex.EncodeToString(buf)
	return tok, sha256.Sum256([]byte(tok)), nil
}

func newShortID(prefix string) string {
	buf := make([]byte, 6)
	_, _ = rand.Read(buf)
	return prefix + "-" + hex.EncodeToString(buf)
}

func pickGuestColor(idx int) string {
	palette := []string{"#0b82c4", "#2aa65c", "#d97706", "#7c3aed", "#db2777", "#0891b2", "#4f46e5"}
	return palette[idx%len(palette)]
}

func writeShareJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeExplorerErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, explorer.ErrOutsideRoot):
		http.Error(w, err.Error(), http.StatusForbidden)
	case errors.Is(err, explorer.ErrNotFound):
		http.Error(w, err.Error(), http.StatusNotFound)
	case errors.Is(err, explorer.ErrConflict), errors.Is(err, explorer.ErrVersionConflict):
		http.Error(w, err.Error(), http.StatusConflict)
	default:
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}
