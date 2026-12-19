package share

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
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
	maxShareScanFiles     = 5000
	defaultShareScanTime  = 15 * time.Second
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
	InboxBaseDir   string        // carpeta externa para buzón aislado (<stateDir>/share-inbox)
	YjsLogDir      string        // carpeta externa opcional para log append-only de Yjs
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
	ID                string          `json:"id"`
	Root              string          `json:"root"`
	RootName          string          `json:"rootName"`
	GuestBaseURL      string          `json:"guestBaseUrl"`
	GuestPort         int             `json:"guestPort"`
	AllowDownload     bool            `json:"allowDownload"`
	HasEditLink       bool            `json:"hasEditLink"`
	ForceFollow       bool            `json:"forceFollow"`
	PasswordProtected bool            `json:"passwordProtected"`
	CreatedAt         string          `json:"createdAt"`
	ExpiresAt         string          `json:"expiresAt"`
	GuestCount        int             `json:"guestCount"`
	Guests            []GuestInfo     `json:"guests"`
	Presenter         PresenterState  `json:"presenter"`
	Laser             LaserState      `json:"laser"`
	WatchParty        WatchPartyState `json:"watchParty"`
	InboxCount        int             `json:"inboxCount"`
	PollCount         int             `json:"pollCount"`
	HasRemote         bool            `json:"hasRemote"`
}

// CreateResult incluye los links generados una sola vez (los tokens nunca se
// guardan en texto plano; el servidor conserva solo su hash SHA-256).
type CreateResult struct {
	Summary     RoomSummary `json:"summary"`
	ViewURL     string      `json:"viewUrl"`
	EditURL     string      `json:"editUrl,omitempty"`
	ViewQRSvg   string      `json:"viewQrSvg"`
	EditQRSvg   string      `json:"editQrSvg,omitempty"`
	RemoteURL   string      `json:"remoteUrl,omitempty"`
	RemoteQRSvg string      `json:"remoteQrSvg,omitempty"`
}

// SecretScanReport resume el escaneo previo antes de compartir (H3-01).
type SecretScanReport struct {
	Root            string            `json:"root"`
	Files           int               `json:"files"`
	Bytes           int64             `json:"bytes"`
	Findings        []release.Finding `json:"findings"`
	Truncated       bool              `json:"truncated,omitempty"`
	TruncatedReason string            `json:"truncatedReason,omitempty"`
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

	// Funciones en vivo (PEC-803..806, encuestas y relay Yjs)
	laser             LaserState
	watchParty        WatchPartyState
	remoteTokenHashes [][32]byte
	remoteCookies     map[string]bool
	lastRemoteCmd     *RemoteCommand
	inboxDir          string
	inboxOwnedTmp     bool
	inboxUploads      map[string]*inboxUploadSession
	inboxPendingBytes int64
	polls             map[string]*pollRecord
	pollOrder         []string
	yjs               *YjsRelay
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

var errScanLimitReached = errors.New("límite de escaneo alcanzado")

// ScanBeforeShare escanea la carpeta contra el escáner de secretos antes de
// crear el link compartido (H3-01) con tope de tiempo y archivos para nunca
// colgar la interfaz al abrir carpetas enormes.
func ScanBeforeShare(rootDir string) (SecretScanReport, error) {
	ctx, cancel := context.WithTimeout(context.Background(), defaultShareScanTime)
	defer cancel()
	return ScanBeforeShareContext(ctx, rootDir)
}

// ScanBeforeShareContext ejecuta el escaneo previo respetando cancelación y topes.
func ScanBeforeShareContext(ctx context.Context, rootDir string) (SecretScanReport, error) {
	st, err := explorer.Open(explorer.Options{Root: rootDir})
	if err != nil {
		return SecretScanReport{}, err
	}
	rep := SecretScanReport{Root: st.Root(), Findings: []release.Finding{}}
	err = filepath.WalkDir(st.Root(), func(p string, d os.DirEntry, werr error) error {
		if ctx != nil && ctx.Err() != nil {
			rep.Truncated = true
			rep.TruncatedReason = "se alcanzó el tiempo máximo de escaneo (compartí una subcarpeta más chica para revisar todos los archivos)"
			return errScanLimitReached
		}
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
		if rep.Files >= maxShareScanFiles {
			rep.Truncated = true
			rep.TruncatedReason = fmt.Sprintf("la carpeta supera %d archivos; se revisaron los primeros %d (recomendado compartir una subcarpeta)", maxShareScanFiles, maxShareScanFiles)
			return errScanLimitReached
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
	if errors.Is(err, errScanLimitReached) {
		err = nil
	}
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
	if err := room.initLiveState(opts.InboxBaseDir, opts.YjsLogDir); err != nil {
		_ = ln.Close()
		return CreateResult{}, err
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
	remoteLink, _ := room.IssueRemoteToken(baseURL)
	res := CreateResult{
		Summary:     room.Summary(),
		ViewURL:     viewURL,
		ViewQRSvg:   viewQR.SVG(5),
		RemoteURL:   remoteLink.URL,
		RemoteQRSvg: remoteLink.QRSvg,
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
	r.closeLiveStateLocked()
	ownedTmp := r.inboxOwnedTmp
	tmpInboxDir := r.inboxDir
	r.broadcastLocked()
	r.mu.Unlock()
	if ownedTmp && tmpInboxDir != "" {
		_ = os.RemoveAll(tmpInboxDir)
	}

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
	now := time.Now().UTC()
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
		Laser:             r.laserSnapshotLocked(now),
		WatchParty:        computeWatchPartyLive(r.watchParty, now),
		InboxCount:        r.inboxCountLocked(),
		PollCount:         len(r.polls),
		HasRemote:         len(r.remoteTokenHashes) > 0,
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
