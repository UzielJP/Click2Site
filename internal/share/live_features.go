package share

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"click2site/internal/explorer"
)

const (
	remoteCookieName      = "__fg_remote_sess"
	defaultLaserTTLMs     = 8000
	maxLaserStrokes       = 64
	maxLaserStrokePoints  = 512
	maxActiveRemoteTokens = 4
	maxPollsPerRoom       = 50
	maxPollOptions        = 10
	maxInboxPendingItems  = 100
)

var (
	// ErrAlreadyVoted indica que el invitado ya emitió su voto en la encuesta.
	ErrAlreadyVoted = errors.New("ya votaste en esta encuesta")
	// ErrPollClosed indica que la encuesta fue cerrada por el dueño.
	ErrPollClosed = errors.New("la encuesta está cerrada")
	// ErrInvalidInboxItem indica que el identificador de buzón es inválido.
	ErrInvalidInboxItem = errors.New("identificador de archivo en buzón inválido")

	hexColorRe  = regexp.MustCompile(`^#[0-9a-fA-F]{3,8}$`)
	inboxItemRe = regexp.MustCompile(`^inb-[0-9a-f]{12}$`)
	winReserved = map[string]bool{
		"con": true, "prn": true, "aux": true, "nul": true,
		"com1": true, "com2": true, "com3": true, "com4": true, "com5": true,
		"com6": true, "com7": true, "com8": true, "com9": true,
		"lpt1": true, "lpt2": true, "lpt3": true, "lpt4": true, "lpt5": true,
		"lpt6": true, "lpt7": true, "lpt8": true, "lpt9": true,
	}
)

// ---- PEC-803: Puntero láser y resaltados efímeros ----

// LaserPoint representa un punto porcentual (0..100) dentro del visor.
type LaserPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// LaserStroke representa un trazo de resaltado temporal que se desvanece solo.
type LaserStroke struct {
	ID        string       `json:"id,omitempty"`
	Color     string       `json:"color,omitempty"`
	Width     float64      `json:"width,omitempty"`
	Points    []LaserPoint `json:"points"`
	ExpiresAt string       `json:"expiresAt,omitempty"`
	expiresAt time.Time
}

// LaserState describe el puntero láser y trazos efímeros sin tocar ningún archivo.
type LaserState struct {
	X         float64       `json:"x"`
	Y         float64       `json:"y"`
	Active    bool          `json:"active"`
	Color     string        `json:"color,omitempty"`
	Label     string        `json:"label,omitempty"`
	Strokes   []LaserStroke `json:"strokes,omitempty"`
	TTLMs     int           `json:"ttlMs,omitempty"`
	UpdatedAt string        `json:"updatedAt,omitempty"`
}

// LaserUpdate es el pedido del dueño para actualizar láser y/o resaltados.
type LaserUpdate struct {
	X            float64       `json:"x"`
	Y            float64       `json:"y"`
	Active       bool          `json:"active"`
	Color        string        `json:"color,omitempty"`
	Label        string        `json:"label,omitempty"`
	Strokes      []LaserStroke `json:"strokes,omitempty"`
	AppendStroke bool          `json:"appendStroke,omitempty"`
	ClearStrokes bool          `json:"clearStrokes,omitempty"`
	TTLMs        int           `json:"ttlMs,omitempty"`
}

// ---- PEC-804: Teléfono como control remoto vía QR ----

// RemoteLink contiene la URL única y QR para controlar la presentación desde el teléfono.
type RemoteLink struct {
	RoomID    string `json:"roomId"`
	URL       string `json:"url"`
	QRSvg     string `json:"qrSvg"`
	ExpiresAt string `json:"expiresAt"`
}

// RemoteCommand registra la última acción enviada desde el teléfono remoto.
type RemoteCommand struct {
	Seq       uint64  `json:"seq"`
	Action    string  `json:"action"` // prev | next | page | laser_toggle | laser_move | clear_laser | play_toggle
	Page      int     `json:"page,omitempty"`
	X         float64 `json:"x,omitempty"`
	Y         float64 `json:"y,omitempty"`
	Active    *bool   `json:"active,omitempty"`
	UpdatedAt string  `json:"updatedAt"`
}

// ---- PEC-806: Sala de cine sincronizada (Watch Party) ----

// WatchPartyState sincroniza la reproducción multimedia entre todos los participantes.
type WatchPartyState struct {
	Active      bool    `json:"active"`
	RelPath     string  `json:"relPath"`
	Playing     bool    `json:"playing"`
	CurrentTime float64 `json:"currentTime"`
	Rate        float64 `json:"rate"`
	UpdatedAt   string  `json:"updatedAt"`
	UpdatedAtMs int64   `json:"updatedAtMs"`
	LiveTime    float64 `json:"liveTime"`
}

// WatchPartyUpdate es el pedido del dueño para actualizar la sala de cine.
type WatchPartyUpdate struct {
	Active      bool    `json:"active"`
	RelPath     string  `json:"relPath"`
	Playing     bool    `json:"playing"`
	CurrentTime float64 `json:"currentTime"`
	Rate        float64 `json:"rate"`
}

// ---- PEC-805: Buzón de entrega aislado (Inbox) ----

// InboxItem describe un archivo pendiente subido por un invitado al buzón aislado.
type InboxItem struct {
	ID          string `json:"id"`
	FileName    string `json:"fileName"`
	RelTarget   string `json:"relTarget"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
	Author      string `json:"author"`
	GuestID     string `json:"guestId"`
	Note        string `json:"note,omitempty"`
	SubmittedAt string `json:"submittedAt"`
	Status      string `json:"status"`
}

// InboxApproveResult detalla el resultado de aprobar un elemento del buzón.
type InboxApproveResult struct {
	Item      InboxItem      `json:"item"`
	DestRel   string         `json:"destRelPath"`
	Entry     explorer.Entry `json:"entry"`
	Overwrote bool           `json:"overwrote,omitempty"`
	BackupID  string         `json:"backupVersionId,omitempty"`
}

type inboxUploadSession struct {
	id         string
	guestID    string
	author     string
	relTarget  string
	fileName   string
	note       string
	expectedSz int64
	written    int64
	tempPath   string
	file       *os.File
	hasher     io.Writer
	sumFn      func() []byte
}

// ---- Encuestas en vivo (Live Polls) ----

// PollOption es una opción votable de una encuesta en vivo.
type PollOption struct {
	Index int    `json:"index"`
	Label string `json:"label"`
	Votes int    `json:"votes"`
}

// LivePoll es la vista serializable de una encuesta en vivo.
type LivePoll struct {
	ID         string       `json:"id"`
	Question   string       `json:"question"`
	Options    []PollOption `json:"options"`
	Closed     bool         `json:"closed"`
	TotalVotes int          `json:"totalVotes"`
	CreatedAt  string       `json:"createdAt"`
	MyVote     *int         `json:"myVote,omitempty"`
}

type pollRecord struct {
	id        string
	question  string
	options   []PollOption
	closed    bool
	total     int
	createdAt string
	voters    map[string]int // guestID -> optionIndex
}

// LiveSnapshot agrupa el estado en vivo de una sala para dueño e invitados.
type LiveSnapshot struct {
	Seq           uint64          `json:"seq"`
	ServerNowMs   int64           `json:"serverNowMs"`
	Presenter     PresenterState  `json:"presenter"`
	Laser         LaserState      `json:"laser"`
	WatchParty    WatchPartyState `json:"watchParty"`
	Polls         []LivePoll      `json:"polls"`
	RemoteCommand *RemoteCommand  `json:"remoteCommand,omitempty"`
	InboxCount    int             `json:"inboxCount"`
	HasRemote     bool            `json:"hasRemote"`
}

func (r *Room) initLiveState(inboxBaseDir, yjsLogDir string) error {
	r.remoteCookies = make(map[string]bool)
	r.inboxUploads = make(map[string]*inboxUploadSession)
	r.polls = make(map[string]*pollRecord)
	r.pollOrder = nil

	if inboxBaseDir != "" {
		absInboxBase, err := filepath.Abs(inboxBaseDir)
		if err != nil {
			return fmt.Errorf("share: inbox dir inválido: %w", err)
		}
		// Garantizar que el buzón NUNCA viva dentro de la carpeta compartida.
		if absInboxBase == r.store.Root() || strings.HasPrefix(absInboxBase, r.store.Root()+string(os.PathSeparator)) {
			return errors.New("share: el directorio de buzón no puede estar dentro de la carpeta compartida")
		}
		r.inboxDir = filepath.Join(absInboxBase, r.id)
	} else if r.store.MetaDir() != "" {
		r.inboxDir = filepath.Join(r.store.MetaDir(), "share-inbox", r.id)
	} else {
		tmp, err := os.MkdirTemp("", "suiso-share-inbox-*")
		if err != nil {
			return err
		}
		r.inboxDir = tmp
		r.inboxOwnedTmp = true
	}

	var docLogDir string
	if yjsLogDir != "" {
		docLogDir = filepath.Join(yjsLogDir, r.id)
	}
	relay, err := NewYjsRelay(YjsRelayOptions{
		LogDir:      docLogDir,
		PollTimeout: r.pollTimeout,
	})
	if err != nil {
		return err
	}
	r.yjs = relay
	return nil
}

func (r *Room) closeLiveStateLocked() {
	r.remoteTokenHashes = nil
	r.remoteCookies = make(map[string]bool)
	for id, u := range r.inboxUploads {
		if u.file != nil {
			_ = u.file.Close()
		}
		_ = os.Remove(u.tempPath)
		delete(r.inboxUploads, id)
	}
	if r.yjs != nil {
		r.yjs.Close()
	}
}

// Yjs devuelve el relay CRDT opaco de la sala.
func (r *Room) Yjs() *YjsRelay {
	return r.yjs
}

// InboxDir devuelve la ruta aislada del buzón de la sala.
func (r *Room) InboxDir() string {
	return r.inboxDir
}

// ---- PEC-803: Métodos de láser y resaltados ----

// UpdateLaser actualiza la posición del puntero láser y trazos efímeros sin tocar archivos.
func (r *Room) UpdateLaser(upd LaserUpdate) (LaserState, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.isExpiredOrClosedLocked() {
		return LaserState{}, errors.New("la sala está cerrada o vencida")
	}
	now := time.Now().UTC()
	r.pruneExpiredLaserLocked(now)

	ttlMs := upd.TTLMs
	if ttlMs <= 0 {
		ttlMs = defaultLaserTTLMs
	}
	if ttlMs < 500 {
		ttlMs = 500
	}
	if ttlMs > 60000 {
		ttlMs = 60000
	}
	color := sanitizeHexColor(upd.Color, "#ef4444")
	label := strings.TrimSpace(upd.Label)
	if len([]rune(label)) > 48 {
		label = string([]rune(label)[:48])
	}

	r.laser.X = clampPercent(upd.X)
	r.laser.Y = clampPercent(upd.Y)
	r.laser.Active = upd.Active
	r.laser.Color = color
	r.laser.Label = label
	r.laser.TTLMs = ttlMs
	r.laser.UpdatedAt = now.Format(time.RFC3339Nano)

	if upd.ClearStrokes {
		r.laser.Strokes = nil
	} else if len(upd.Strokes) > 0 {
		sanitized := sanitizeLaserStrokes(upd.Strokes, now, time.Duration(ttlMs)*time.Millisecond, color)
		if upd.AppendStroke {
			r.laser.Strokes = append(r.laser.Strokes, sanitized...)
			if len(r.laser.Strokes) > maxLaserStrokes {
				r.laser.Strokes = append([]LaserStroke(nil), r.laser.Strokes[len(r.laser.Strokes)-maxLaserStrokes:]...)
			}
		} else {
			r.laser.Strokes = sanitized
		}
	}

	if r.laser.Active {
		r.presenter.Pointer = &PointerMark{X: r.laser.X, Y: r.laser.Y, Label: r.laser.Label}
	} else {
		r.presenter.Pointer = nil
	}
	r.presenter.Seq++
	r.presenter.UpdatedAt = now.Format(time.RFC3339Nano)
	r.broadcastLocked()
	return r.laserSnapshotLocked(now), nil
}

func (r *Room) pruneExpiredLaserLocked(now time.Time) {
	if len(r.laser.Strokes) == 0 {
		return
	}
	kept := r.laser.Strokes[:0]
	for _, s := range r.laser.Strokes {
		if !s.expiresAt.IsZero() && now.After(s.expiresAt) {
			continue
		}
		kept = append(kept, s)
	}
	if len(kept) == 0 {
		r.laser.Strokes = nil
	} else {
		r.laser.Strokes = kept
	}
}

func (r *Room) laserSnapshotLocked(now time.Time) LaserState {
	r.pruneExpiredLaserLocked(now)
	cp := r.laser
	if len(r.laser.Strokes) > 0 {
		cp.Strokes = make([]LaserStroke, len(r.laser.Strokes))
		for i, s := range r.laser.Strokes {
			pts := make([]LaserPoint, len(s.Points))
			copy(pts, s.Points)
			s.Points = pts
			cp.Strokes[i] = s
		}
	}
	return cp
}

func sanitizeLaserStrokes(in []LaserStroke, now time.Time, defaultTTL time.Duration, fallbackColor string) []LaserStroke {
	limit := len(in)
	if limit > maxLaserStrokes {
		limit = maxLaserStrokes
	}
	out := make([]LaserStroke, 0, limit)
	for i := 0; i < limit; i++ {
		st := in[i]
		if len(st.Points) == 0 {
			continue
		}
		pLimit := len(st.Points)
		if pLimit > maxLaserStrokePoints {
			pLimit = maxLaserStrokePoints
		}
		pts := make([]LaserPoint, pLimit)
		for j := 0; j < pLimit; j++ {
			pts[j] = LaserPoint{
				X: clampPercent(st.Points[j].X),
				Y: clampPercent(st.Points[j].Y),
			}
		}
		width := st.Width
		if width <= 0 {
			width = 4
		}
		if width > 20 {
			width = 20
		}
		id := strings.TrimSpace(st.ID)
		if id == "" {
			id = newShortID("str")
		}
		exp := now.Add(defaultTTL)
		if st.ExpiresAt != "" {
			if parsed, err := time.Parse(time.RFC3339Nano, st.ExpiresAt); err == nil && parsed.After(now) && parsed.Before(now.Add(65*time.Second)) {
				exp = parsed
			}
		}
		out = append(out, LaserStroke{
			ID:        id,
			Color:     sanitizeHexColor(st.Color, fallbackColor),
			Width:     width,
			Points:    pts,
			ExpiresAt: exp.Format(time.RFC3339Nano),
			expiresAt: exp,
		})
	}
	return out
}

func clampPercent(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func sanitizeHexColor(raw, fallback string) string {
	s := strings.TrimSpace(raw)
	if hexColorRe.MatchString(s) {
		return s
	}
	return fallback
}

// ---- PEC-804: Control remoto desde teléfono vía QR ----

// IssueRemoteToken emite un token de control remoto con alcance limitado a la sala.
// Nunca guarda el token en texto plano (solo su hash SHA-256).
func (r *Room) IssueRemoteToken(baseURL string) (RemoteLink, error) {
	r.mu.Lock()
	if r.isExpiredOrClosedLocked() {
		r.mu.Unlock()
		return RemoteLink{}, errors.New("la sala está cerrada o vencida")
	}
	r.mu.Unlock()

	tok, hash, err := newToken32()
	if err != nil {
		return RemoteLink{}, err
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = r.GuestBaseURL()
	}
	remoteURL := base + "/remote#" + tok
	qr, err := EncodeQR(remoteURL)
	if err != nil {
		return RemoteLink{}, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.isExpiredOrClosedLocked() {
		return RemoteLink{}, errors.New("la sala está cerrada o vencida")
	}
	r.remoteTokenHashes = append(r.remoteTokenHashes, hash)
	if len(r.remoteTokenHashes) > maxActiveRemoteTokens {
		r.remoteTokenHashes = append([][32]byte(nil), r.remoteTokenHashes[len(r.remoteTokenHashes)-maxActiveRemoteTokens:]...)
	}
	return RemoteLink{
		RoomID:    r.id,
		URL:       remoteURL,
		QRSvg:     qr.SVG(5),
		ExpiresAt: r.expiresAt.Format(time.RFC3339),
	}, nil
}

// RevokeRemoteTokens invalida de inmediato todos los tokens y sesiones remotas de la sala.
func (r *Room) RevokeRemoteTokens() {
	r.mu.Lock()
	r.remoteTokenHashes = nil
	r.remoteCookies = make(map[string]bool)
	r.mu.Unlock()
}

func (r *Room) matchRemoteToken(raw string) bool {
	if len(raw) < 32 {
		return false
	}
	sum := sha256.Sum256([]byte(raw))
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.isExpiredOrClosedLocked() {
		return false
	}
	for _, h := range r.remoteTokenHashes {
		if subtle.ConstantTimeCompare(sum[:], h[:]) == 1 {
			return true
		}
	}
	return false
}

func (r *Room) isRemoteAuthorized(req *http.Request) bool {
	if tok := strings.TrimSpace(req.Header.Get("X-Share-Remote-Token")); tok != "" {
		return r.matchRemoteToken(tok)
	}
	c, err := req.Cookie(remoteCookieName)
	if err != nil || c.Value == "" {
		return false
	}
	sum := sha256.Sum256([]byte(c.Value))
	key := hex.EncodeToString(sum[:])
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.isExpiredOrClosedLocked() {
		return false
	}
	return r.remoteCookies[key]
}

// ApplyRemoteCommand ejecuta una acción del control remoto (prev/next/page/laser/play).
func (r *Room) ApplyRemoteCommand(action string, page int, x, y float64, active *bool) (RemoteCommand, error) {
	act := strings.ToLower(strings.TrimSpace(action))
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.isExpiredOrClosedLocked() {
		return RemoteCommand{}, errors.New("la sala está cerrada o vencida")
	}
	now := time.Now().UTC()
	curPage := parsePageFromPosition(r.presenter.Position)

	switch act {
	case "prev":
		if curPage > 1 {
			curPage--
		} else {
			curPage = 1
		}
		r.presenter.Position = fmt.Sprintf("page=%d", curPage)
		page = curPage
	case "next":
		if curPage < 1 {
			curPage = 1
		}
		curPage++
		r.presenter.Position = fmt.Sprintf("page=%d", curPage)
		page = curPage
	case "page":
		if page < 1 || page > 100000 {
			return RemoteCommand{}, errors.New("número de página inválido (1..100000)")
		}
		r.presenter.Position = fmt.Sprintf("page=%d", page)
	case "laser_toggle":
		nextActive := !r.laser.Active
		if active != nil {
			nextActive = *active
		}
		r.laser.Active = nextActive
		if r.laser.X == 0 && r.laser.Y == 0 {
			r.laser.X = 50
			r.laser.Y = 50
		}
		if r.laser.Color == "" {
			r.laser.Color = "#ef4444"
		}
		r.laser.UpdatedAt = now.Format(time.RFC3339Nano)
		if r.laser.Active {
			r.presenter.Pointer = &PointerMark{X: r.laser.X, Y: r.laser.Y, Label: r.laser.Label}
		} else {
			r.presenter.Pointer = nil
		}
		val := r.laser.Active
		active = &val
	case "laser_move":
		r.laser.X = clampPercent(x)
		r.laser.Y = clampPercent(y)
		r.laser.Active = true
		if r.laser.Color == "" {
			r.laser.Color = "#ef4444"
		}
		r.laser.UpdatedAt = now.Format(time.RFC3339Nano)
		r.presenter.Pointer = &PointerMark{X: r.laser.X, Y: r.laser.Y, Label: r.laser.Label}
		x, y = r.laser.X, r.laser.Y
		val := true
		active = &val
	case "clear_laser":
		r.laser.Active = false
		r.laser.Strokes = nil
		r.laser.UpdatedAt = now.Format(time.RFC3339Nano)
		r.presenter.Pointer = nil
		val := false
		active = &val
	case "play_toggle":
		if r.watchParty.Active {
			snap := computeWatchPartyLive(r.watchParty, now)
			r.watchParty.CurrentTime = snap.LiveTime
			r.watchParty.Playing = !r.watchParty.Playing
			r.watchParty.UpdatedAt = now.Format(time.RFC3339Nano)
			r.watchParty.UpdatedAtMs = now.UnixMilli()
			val := r.watchParty.Playing
			active = &val
		}
	default:
		return RemoteCommand{}, fmt.Errorf("acción remota inválida: %q", action)
	}

	r.presenter.Seq++
	r.presenter.UpdatedAt = now.Format(time.RFC3339Nano)
	cmd := RemoteCommand{
		Seq:       r.presenter.Seq,
		Action:    act,
		Page:      page,
		X:         x,
		Y:         y,
		Active:    active,
		UpdatedAt: now.Format(time.RFC3339Nano),
	}
	r.lastRemoteCmd = &cmd
	r.broadcastLocked()
	return cmd, nil
}

func parsePageFromPosition(pos string) int {
	pos = strings.TrimSpace(pos)
	if pos == "" {
		return 1
	}
	for _, part := range strings.Split(pos, "&") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) == 2 && strings.EqualFold(kv[0], "page") {
			if n, err := strconv.Atoi(strings.TrimSpace(kv[1])); err == nil && n >= 1 {
				return n
			}
		}
	}
	if n, err := strconv.Atoi(pos); err == nil && n >= 1 {
		return n
	}
	return 1
}

// ---- PEC-806: Sala de cine sincronizada (Watch Party) ----

// UpdateWatchParty actualiza el estado multimedia sincronizado y notifica vía long-poll.
func (r *Room) UpdateWatchParty(upd WatchPartyUpdate) (WatchPartyState, error) {
	var cleanRel string
	if upd.Active {
		if strings.TrimSpace(upd.RelPath) == "" {
			return WatchPartyState{}, errors.New("se requiere relPath para iniciar la sala de cine")
		}
		var err error
		cleanRel, err = explorer.CleanRelPath(upd.RelPath)
		if err != nil || cleanRel == "" {
			return WatchPartyState{}, explorer.ErrOutsideRoot
		}
		entry, err := r.store.Stat(cleanRel)
		if err != nil {
			return WatchPartyState{}, err
		}
		if entry.IsDir {
			return WatchPartyState{}, explorer.ErrIsDir
		}
	}

	curTime := upd.CurrentTime
	if curTime < 0 {
		curTime = 0
	}
	rate := upd.Rate
	if rate <= 0 {
		rate = 1.0
	}
	if rate < 0.25 {
		rate = 0.25
	}
	if rate > 4.0 {
		rate = 4.0
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.isExpiredOrClosedLocked() {
		return WatchPartyState{}, errors.New("la sala está cerrada o vencida")
	}
	now := time.Now().UTC()
	r.watchParty = WatchPartyState{
		Active:      upd.Active,
		RelPath:     cleanRel,
		Playing:     upd.Active && upd.Playing,
		CurrentTime: curTime,
		Rate:        rate,
		UpdatedAt:   now.Format(time.RFC3339Nano),
		UpdatedAtMs: now.UnixMilli(),
		LiveTime:    curTime,
	}
	r.presenter.Seq++
	r.presenter.UpdatedAt = now.Format(time.RFC3339Nano)
	r.broadcastLocked()
	return computeWatchPartyLive(r.watchParty, now), nil
}

// WatchParty devuelve el estado actual con el timestamp en vivo calculado para recién llegados.
func (r *Room) WatchParty() WatchPartyState {
	r.mu.Lock()
	defer r.mu.Unlock()
	return computeWatchPartyLive(r.watchParty, time.Now().UTC())
}

func computeWatchPartyLive(wp WatchPartyState, now time.Time) WatchPartyState {
	out := wp
	if out.Rate <= 0 {
		out.Rate = 1.0
	}
	if out.Active && out.Playing && out.UpdatedAtMs > 0 {
		elapsedSec := float64(now.UnixMilli()-out.UpdatedAtMs) / 1000.0
		if elapsedSec > 0 {
			out.LiveTime = out.CurrentTime + elapsedSec*out.Rate
		} else {
			out.LiveTime = out.CurrentTime
		}
	} else {
		out.LiveTime = out.CurrentTime
	}
	return out
}

// ---- PEC-805: Buzón de entrega aislado (Inbox) ----

func sanitizeInboxRelTarget(raw string) (string, error) {
	clean, err := explorer.CleanRelPath(strings.TrimSpace(raw))
	if err != nil || clean == "" {
		return "", explorer.ErrOutsideRoot
	}
	segs := strings.Split(clean, "/")
	for _, seg := range segs {
		if seg == "" || seg == "." || seg == ".." {
			return "", explorer.ErrOutsideRoot
		}
		if strings.HasPrefix(seg, ".") {
			return "", errors.New("el buzón no permite archivos o carpetas ocultos (dotfiles)")
		}
		lower := strings.ToLower(seg)
		if lower == "node_modules" {
			return "", errors.New("ruta no permitida en buzón")
		}
		base := lower
		if dot := strings.IndexByte(base, '.'); dot >= 0 {
			base = base[:dot]
		}
		if winReserved[base] {
			return "", explorer.ErrInvalidName
		}
	}
	return clean, nil
}

func (r *Room) ensureInboxDir() error {
	if err := os.MkdirAll(r.inboxDir, 0o700); err != nil {
		return err
	}
	return nil
}

// ListInbox devuelve los archivos pendientes en el buzón aislado de la sala.
func (r *Room) ListInbox() ([]InboxItem, error) {
	r.mu.Lock()
	dir := r.inboxDir
	r.mu.Unlock()
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []InboxItem{}, nil
	}
	if err != nil {
		return nil, err
	}
	items := make([]InboxItem, 0)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".json")
		if !inboxItemRe.MatchString(id) {
			continue
		}
		raw, rerr := os.ReadFile(filepath.Join(dir, e.Name()))
		if rerr != nil {
			continue
		}
		var item InboxItem
		if json.Unmarshal(raw, &item) != nil || item.ID != id {
			continue
		}
		if _, serr := os.Stat(filepath.Join(dir, id+".blob")); serr != nil {
			continue
		}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].SubmittedAt > items[j].SubmittedAt })
	return items, nil
}

func (r *Room) inboxCountLocked() int {
	entries, err := os.ReadDir(r.inboxDir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") && inboxItemRe.MatchString(strings.TrimSuffix(e.Name(), ".json")) {
			n++
		}
	}
	return n
}

// ApproveInboxItem mueve de forma atómica un archivo pendiente del buzón hacia la carpeta
// compartida tras validar la cárcel de rutas y comprobar conflictos.
func (r *Room) ApproveInboxItem(itemID, destRelPath string, overwrite bool) (InboxApproveResult, explorer.ConflictInfo, error) {
	if !inboxItemRe.MatchString(itemID) {
		return InboxApproveResult{}, explorer.ConflictInfo{}, ErrInvalidInboxItem
	}

	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return InboxApproveResult{}, explorer.ConflictInfo{}, errors.New("la sala está cerrada")
	}
	dir := r.inboxDir
	r.mu.Unlock()

	metaPath := filepath.Join(dir, itemID+".json")
	blobPath := filepath.Join(dir, itemID+".blob")
	rawMeta, err := os.ReadFile(metaPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return InboxApproveResult{}, explorer.ConflictInfo{}, explorer.ErrNotFound
		}
		return InboxApproveResult{}, explorer.ConflictInfo{}, err
	}
	var item InboxItem
	if err := json.Unmarshal(rawMeta, &item); err != nil || item.ID != itemID {
		return InboxApproveResult{}, explorer.ConflictInfo{}, ErrInvalidInboxItem
	}
	if _, err := os.Stat(blobPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return InboxApproveResult{}, explorer.ConflictInfo{}, explorer.ErrNotFound
		}
		return InboxApproveResult{}, explorer.ConflictInfo{}, err
	}

	target := strings.TrimSpace(destRelPath)
	if target == "" {
		target = item.RelTarget
	}
	cleanTarget, err := sanitizeInboxRelTarget(target)
	if err != nil {
		return InboxApproveResult{}, explorer.ConflictInfo{}, err
	}
	dstAbs, cleanRel, err := r.store.ResolveNew(cleanTarget)
	if err != nil {
		return InboxApproveResult{}, explorer.ConflictInfo{}, err
	}

	var existed bool
	if fi, serr := os.Lstat(dstAbs); serr == nil {
		existed = true
		ci := explorer.ConflictInfo{
			TargetRelPath: cleanRel,
			Exists:        true,
			IsDir:         fi.IsDir(),
			Size:          fi.Size(),
			ModTime:       fi.ModTime().UTC().Format(time.RFC3339),
		}
		if fi.IsDir() || !overwrite {
			return InboxApproveResult{}, ci, explorer.ErrConflict
		}
	} else if !errors.Is(serr, os.ErrNotExist) {
		return InboxApproveResult{}, explorer.ConflictInfo{}, serr
	}

	var backupID string
	var entry explorer.Entry
	if existed && overwrite {
		// Usar SaveFile del explorador para conservar respaldo automático en historial.
		data, rerr := os.ReadFile(blobPath)
		if rerr != nil {
			return InboxApproveResult{}, explorer.ConflictInfo{}, rerr
		}
		saveRes, serr := r.store.SaveFile(cleanRel, data, explorer.SaveOptions{
			Author: "dueño (buzón: " + item.Author + ")",
			Note:   "aprobado desde buzón",
		})
		if serr != nil {
			return InboxApproveResult{}, explorer.ConflictInfo{}, serr
		}
		backupID = saveRes.BackupVersionID
		entry = saveRes.Entry
		_ = os.Remove(blobPath)
	} else {
		if err := os.MkdirAll(filepath.Dir(dstAbs), 0o755); err != nil {
			return InboxApproveResult{}, explorer.ConflictInfo{}, err
		}
		// Verificar nuevamente la cárcel tras crear subdirectorios.
		dstAbs, cleanRel, err = r.store.ResolveNew(cleanTarget)
		if err != nil {
			return InboxApproveResult{}, explorer.ConflictInfo{}, err
		}
		if err := atomicMoveFileNonExec(blobPath, dstAbs); err != nil {
			return InboxApproveResult{}, explorer.ConflictInfo{}, err
		}
		entry, err = r.store.Stat(cleanRel)
		if err != nil {
			return InboxApproveResult{}, explorer.ConflictInfo{}, err
		}
	}
	_ = os.Remove(metaPath)

	r.mu.Lock()
	r.inboxPendingBytes -= item.Size
	if r.inboxPendingBytes < 0 {
		r.inboxPendingBytes = 0
	}
	r.presenter.Seq++
	r.presenter.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	r.broadcastLocked()
	r.mu.Unlock()

	item.Status = "approved"
	return InboxApproveResult{
		Item:      item,
		DestRel:   cleanRel,
		Entry:     entry,
		Overwrote: existed && overwrite,
		BackupID:  backupID,
	}, explorer.ConflictInfo{}, nil
}

// RejectInboxItem elimina un archivo pendiente del buzón sin tocar la carpeta compartida.
func (r *Room) RejectInboxItem(itemID string) error {
	if !inboxItemRe.MatchString(itemID) {
		return ErrInvalidInboxItem
	}
	r.mu.Lock()
	dir := r.inboxDir
	r.mu.Unlock()

	metaPath := filepath.Join(dir, itemID+".json")
	blobPath := filepath.Join(dir, itemID+".blob")
	var sz int64
	if raw, err := os.ReadFile(metaPath); err == nil {
		var item InboxItem
		if json.Unmarshal(raw, &item) == nil {
			sz = item.Size
		}
	} else if errors.Is(err, os.ErrNotExist) {
		if _, serr := os.Stat(blobPath); errors.Is(serr, os.ErrNotExist) {
			return explorer.ErrNotFound
		}
	}
	_ = os.Remove(blobPath)
	_ = os.Remove(metaPath)

	r.mu.Lock()
	r.inboxPendingBytes -= sz
	if r.inboxPendingBytes < 0 {
		r.inboxPendingBytes = 0
	}
	r.presenter.Seq++
	r.presenter.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	r.broadcastLocked()
	r.mu.Unlock()
	return nil
}

func atomicMoveFileNonExec(srcPath, dstPath string) error {
	// Preparar archivo temporal en el mismo directorio destino (mismo filesystem)
	// con permisos 0644 (nunca ejecutable), copiar, sincronizar y renombrar atómicamente.
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dstPath), ".suiso-inb-*")
	if err != nil {
		_ = src.Close()
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	_ = tmp.Chmod(0o644)
	if _, err := io.Copy(tmp, src); err != nil {
		_ = tmp.Close()
		_ = src.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = src.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = src.Close()
		return err
	}
	_ = src.Close()
	if err := os.Rename(tmpName, dstPath); err != nil {
		return err
	}
	cleanup = false
	_ = os.Remove(srcPath)
	return nil
}

// ---- Encuestas en vivo (Live Polls) ----

// CreatePoll crea una encuesta nueva en la sala y la difunde por long-poll.
func (r *Room) CreatePoll(question string, options []string) (LivePoll, error) {
	q := strings.TrimSpace(question)
	if q == "" {
		return LivePoll{}, errors.New("la pregunta de la encuesta no puede estar vacía")
	}
	if len([]rune(q)) > 240 {
		return LivePoll{}, errors.New("la pregunta supera 240 caracteres")
	}
	cleanOpts := make([]PollOption, 0, len(options))
	for _, raw := range options {
		lbl := strings.TrimSpace(raw)
		if lbl == "" {
			continue
		}
		if len([]rune(lbl)) > 120 {
			lbl = string([]rune(lbl)[:120])
		}
		cleanOpts = append(cleanOpts, PollOption{Index: len(cleanOpts), Label: lbl})
	}
	if len(cleanOpts) < 2 {
		return LivePoll{}, errors.New("la encuesta requiere al menos 2 opciones")
	}
	if len(cleanOpts) > maxPollOptions {
		return LivePoll{}, fmt.Errorf("la encuesta admite hasta %d opciones", maxPollOptions)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.isExpiredOrClosedLocked() {
		return LivePoll{}, errors.New("la sala está cerrada o vencida")
	}
	if len(r.polls) >= maxPollsPerRoom {
		return LivePoll{}, errors.New("se alcanzó el máximo de encuestas en esta sala")
	}
	now := time.Now().UTC()
	rec := &pollRecord{
		id:        newShortID("poll"),
		question:  q,
		options:   cleanOpts,
		createdAt: now.Format(time.RFC3339),
		voters:    make(map[string]int),
	}
	r.polls[rec.id] = rec
	r.pollOrder = append(r.pollOrder, rec.id)
	r.presenter.Seq++
	r.presenter.UpdatedAt = now.Format(time.RFC3339Nano)
	r.broadcastLocked()
	return rec.snapshot(""), nil
}

// VotePoll registra el voto único de un invitado (controlado en el servidor).
func (r *Room) VotePoll(pollID, guestID string, optionIndex int) (LivePoll, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.isExpiredOrClosedLocked() {
		return LivePoll{}, errors.New("la sala está cerrada o vencida")
	}
	rec, ok := r.polls[pollID]
	if !ok {
		return LivePoll{}, explorer.ErrNotFound
	}
	if rec.closed {
		return LivePoll{}, ErrPollClosed
	}
	if optionIndex < 0 || optionIndex >= len(rec.options) {
		return LivePoll{}, errors.New("opción de encuesta inválida")
	}
	if _, already := rec.voters[guestID]; already {
		return rec.snapshot(guestID), ErrAlreadyVoted
	}
	rec.voters[guestID] = optionIndex
	rec.options[optionIndex].Votes++
	rec.total++
	r.presenter.Seq++
	r.presenter.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	r.broadcastLocked()
	return rec.snapshot(guestID), nil
}

// ClosePoll cierra una encuesta impidiendo nuevos votos.
func (r *Room) ClosePoll(pollID string) (LivePoll, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.isExpiredOrClosedLocked() {
		return LivePoll{}, errors.New("la sala está cerrada o vencida")
	}
	rec, ok := r.polls[pollID]
	if !ok {
		return LivePoll{}, explorer.ErrNotFound
	}
	rec.closed = true
	r.presenter.Seq++
	r.presenter.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	r.broadcastLocked()
	return rec.snapshot(""), nil
}

// ListPolls devuelve todas las encuestas de la sala (más recientes primero).
func (r *Room) ListPolls(guestID string) []LivePoll {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.pollsSnapshotLocked(guestID)
}

func (r *Room) pollsSnapshotLocked(guestID string) []LivePoll {
	out := make([]LivePoll, 0, len(r.pollOrder))
	for i := len(r.pollOrder) - 1; i >= 0; i-- {
		if rec, ok := r.polls[r.pollOrder[i]]; ok {
			out = append(out, rec.snapshot(guestID))
		}
	}
	return out
}

func (p *pollRecord) snapshot(guestID string) LivePoll {
	opts := make([]PollOption, len(p.options))
	copy(opts, p.options)
	lp := LivePoll{
		ID:         p.id,
		Question:   p.question,
		Options:    opts,
		Closed:     p.closed,
		TotalVotes: p.total,
		CreatedAt:  p.createdAt,
	}
	if guestID != "" {
		if choice, ok := p.voters[guestID]; ok {
			c := choice
			lp.MyVote = &c
		}
	}
	return lp
}

// LiveState devuelve la foto completa del estado en vivo de la sala.
func (r *Room) LiveState() LiveSnapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.liveSnapshotLocked("")
}

// WaitLiveChange espera hasta que la secuencia de la sala supere since o venza el timeout.
func (r *Room) WaitLiveChange(ctx <-chan struct{}, since uint64, timeout time.Duration) (LiveSnapshot, bool) {
	if timeout <= 0 || timeout > 30*time.Second {
		timeout = r.pollTimeout
	}
	r.mu.Lock()
	if r.presenter.Seq > since || r.closed {
		snap := r.liveSnapshotLocked("")
		closed := r.closed
		r.mu.Unlock()
		return snap, !closed
	}
	ch := r.notifyCh
	r.mu.Unlock()

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ch:
	case <-timer.C:
	case <-ctx:
		return LiveSnapshot{}, false
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	return r.liveSnapshotLocked(""), !r.closed
}

func (r *Room) liveSnapshotLocked(guestID string) LiveSnapshot {
	now := time.Now().UTC()
	var rcCopy *RemoteCommand
	if r.lastRemoteCmd != nil {
		c := *r.lastRemoteCmd
		rcCopy = &c
	}
	return LiveSnapshot{
		Seq:           r.presenter.Seq,
		ServerNowMs:   now.UnixMilli(),
		Presenter:     r.presenter,
		Laser:         r.laserSnapshotLocked(now),
		WatchParty:    computeWatchPartyLive(r.watchParty, now),
		Polls:         r.pollsSnapshotLocked(guestID),
		RemoteCommand: rcCopy,
		InboxCount:    r.inboxCountLocked(),
		HasRemote:     len(r.remoteTokenHashes) > 0,
	}
}

// ---- Handlers HTTP en el servidor de invitados ----

func (r *Room) registerLiveGuestRoutes(mux *http.ServeMux) {
	// Control remoto desde teléfono (PEC-804)
	mux.HandleFunc("/remote", r.handleRemotePage)
	mux.HandleFunc("/__share/remote/auth", r.handleRemoteAuth)
	mux.HandleFunc("/__share/remote/state", r.handleRemoteState)
	mux.HandleFunc("/__share/remote/command", r.handleRemoteCommand)

	// Buzón de entrega aislado (PEC-805) — disponible para cualquier invitado autenticado
	mux.HandleFunc("/__share/api/inbox/init", r.requireGuestPost(r.handleInboxInit))
	mux.HandleFunc("/__share/api/inbox/chunk", r.requireGuestPost(r.handleInboxChunk))
	mux.HandleFunc("/__share/api/inbox/finish", r.requireGuestPost(r.handleInboxFinish))

	// Encuestas en vivo
	mux.HandleFunc("/__share/api/polls", r.requireGuest(r.handleGuestPolls))
	mux.HandleFunc("/__share/api/polls/vote", r.requireGuestPost(r.handleGuestPollVote))

	// Yjs CRDT Opaque Binary Relay (POST solo editores; GET invitados)
	mux.HandleFunc("/yjs/update", r.requireEditor(r.handleYjsUpdate))
	mux.HandleFunc("/yjs/updates", r.requireGuest(r.handleYjsUpdates))
	mux.HandleFunc("/__share/api/yjs/update", r.requireEditor(r.handleYjsUpdate))
	mux.HandleFunc("/__share/api/yjs/updates", r.requireGuest(r.handleYjsUpdates))
}

func (r *Room) requireGuestPost(next guestHandlerFunc) http.HandlerFunc {
	return r.requireGuest(func(w http.ResponseWriter, req *http.Request, gs *guestSession) {
		if req.Method != http.MethodPost && req.Method != http.MethodPut {
			http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
			return
		}
		if !r.checkSameOrigin(req) {
			http.Error(w, "origen o Host inválido", http.StatusForbidden)
			return
		}
		next(w, req, gs)
	})
}

func (r *Room) handleRemotePage(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'")
	_, _ = w.Write([]byte(remotePageHTML))
}

func (r *Room) handleRemoteAuth(w http.ResponseWriter, req *http.Request) {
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
	req.Body = http.MaxBytesReader(w, req.Body, 4096)
	var body struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		http.Error(w, "solicitud inválida", http.StatusBadRequest)
		return
	}
	if !r.matchRemoteToken(strings.TrimSpace(body.Token)) {
		r.recordJoinFail(ip)
		http.Error(w, "token remoto inválido o revocado", http.StatusUnauthorized)
		return
	}
	r.clearJoinFails(ip)

	cookieTok, cookieHash, err := newToken32()
	if err != nil {
		http.Error(w, "error interno", http.StatusInternalServerError)
		return
	}
	key := hex.EncodeToString(cookieHash[:])
	r.mu.Lock()
	r.remoteCookies[key] = true
	snap := r.liveSnapshotLocked("")
	r.mu.Unlock()

	secure := req.TLS != nil || strings.EqualFold(req.Header.Get("X-Forwarded-Proto"), "https")
	http.SetCookie(w, &http.Cookie{
		Name:     remoteCookieName,
		Value:    cookieTok,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  r.expiresAt,
	})
	writeShareJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"roomId":   r.id,
		"rootName": filepath.Base(r.store.Root()),
		"state":    snap,
	})
}

func (r *Room) handleRemoteState(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	if !r.isRemoteAuthorized(req) {
		http.Error(w, "control remoto no autorizado", http.StatusUnauthorized)
		return
	}
	writeShareJSON(w, http.StatusOK, map[string]any{
		"roomId":   r.id,
		"rootName": filepath.Base(r.store.Root()),
		"state":    r.LiveState(),
	})
}

func (r *Room) handleRemoteCommand(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	if !r.checkSameOrigin(req) {
		http.Error(w, "origen inválido", http.StatusForbidden)
		return
	}
	if !r.isRemoteAuthorized(req) {
		http.Error(w, "control remoto no autorizado", http.StatusUnauthorized)
		return
	}
	req.Body = http.MaxBytesReader(w, req.Body, 4096)
	var body struct {
		Action string  `json:"action"`
		Page   int     `json:"page"`
		X      float64 `json:"x"`
		Y      float64 `json:"y"`
		Active *bool   `json:"active"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		http.Error(w, "solicitud inválida", http.StatusBadRequest)
		return
	}
	cmd, err := r.ApplyRemoteCommand(body.Action, body.Page, body.X, body.Y, body.Active)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeShareJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"command": cmd,
		"state":   r.LiveState(),
	})
}

func (r *Room) handleInboxInit(w http.ResponseWriter, req *http.Request, gs *guestSession) {
	if req.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	req.Body = http.MaxBytesReader(w, req.Body, 8192)
	var body struct {
		FileName  string `json:"fileName"`
		RelTarget string `json:"relTarget"`
		Size      int64  `json:"size"`
		Note      string `json:"note"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		http.Error(w, "solicitud inválida", http.StatusBadRequest)
		return
	}
	rawTarget := strings.TrimSpace(body.RelTarget)
	if rawTarget == "" {
		rawTarget = strings.TrimSpace(body.FileName)
	}
	cleanTarget, err := sanitizeInboxRelTarget(rawTarget)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if body.Size < 0 || body.Size > r.maxUploadBytes {
		http.Error(w, fmt.Sprintf("el archivo supera el tope de %d MiB", r.maxUploadBytes>>20), http.StatusRequestEntityTooLarge)
		return
	}
	note := strings.TrimSpace(body.Note)
	if len([]rune(note)) > 200 {
		note = string([]rune(note)[:200])
	}

	r.mu.Lock()
	if r.inboxCountLocked()+len(r.inboxUploads) >= maxInboxPendingItems {
		r.mu.Unlock()
		http.Error(w, "el buzón alcanzó el límite de entregas pendientes", http.StatusTooManyRequests)
		return
	}
	if r.uploadedBytes+r.inboxPendingBytes+body.Size > r.maxRoomQuota {
		r.mu.Unlock()
		http.Error(w, "cupo total del buzón/sala alcanzado", http.StatusRequestEntityTooLarge)
		return
	}
	r.mu.Unlock()

	if err := r.ensureInboxDir(); err != nil {
		http.Error(w, "no se pudo preparar el buzón", http.StatusInternalServerError)
		return
	}
	tmp, err := os.CreateTemp(r.inboxDir, "inb-tmp-*")
	if err != nil {
		http.Error(w, "no se pudo crear archivo temporal de buzón", http.StatusInternalServerError)
		return
	}
	_ = tmp.Chmod(0o600)
	h := sha256.New()
	id := newShortID("inbup")
	r.mu.Lock()
	r.inboxUploads[id] = &inboxUploadSession{
		id:         id,
		guestID:    gs.id,
		author:     gs.nickname,
		relTarget:  cleanTarget,
		fileName:   path.Base(cleanTarget),
		note:       note,
		expectedSz: body.Size,
		tempPath:   tmp.Name(),
		file:       tmp,
		hasher:     h,
		sumFn:      func() []byte { return h.Sum(nil) },
	}
	r.mu.Unlock()
	writeShareJSON(w, http.StatusOK, map[string]any{
		"uploadId":      id,
		"chunkMaxBytes": maxChunkSizeBytes,
		"relTarget":     cleanTarget,
	})
}

func (r *Room) handleInboxChunk(w http.ResponseWriter, req *http.Request, gs *guestSession) {
	if req.Method != http.MethodPut && req.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	id := req.URL.Query().Get("id")
	r.mu.Lock()
	up, ok := r.inboxUploads[id]
	if ok && up.guestID != gs.id {
		r.mu.Unlock()
		http.Error(w, "entrega pertenece a otro invitado", http.StatusForbidden)
		return
	}
	r.mu.Unlock()
	if !ok {
		http.Error(w, "entrega en buzón inexistente", http.StatusNotFound)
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
	up, ok = r.inboxUploads[id]
	if !ok {
		http.Error(w, "entrega finalizada o cancelada", http.StatusNotFound)
		return
	}
	nextWritten := up.written + int64(len(chunk))
	if nextWritten > r.maxUploadBytes || (up.expectedSz > 0 && nextWritten > up.expectedSz) || r.uploadedBytes+r.inboxPendingBytes+int64(len(chunk)) > r.maxRoomQuota {
		http.Error(w, "supera el límite de tamaño o cupo del buzón", http.StatusRequestEntityTooLarge)
		return
	}
	n, werr := up.file.Write(chunk)
	if werr != nil {
		http.Error(w, "error escribiendo bloque en buzón", http.StatusInternalServerError)
		return
	}
	_, _ = up.hasher.Write(chunk[:n])
	up.written += int64(n)
	r.inboxPendingBytes += int64(n)
	writeShareJSON(w, http.StatusOK, map[string]any{"received": up.written})
}

func (r *Room) handleInboxFinish(w http.ResponseWriter, req *http.Request, gs *guestSession) {
	if req.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	id := req.URL.Query().Get("id")
	r.mu.Lock()
	up, ok := r.inboxUploads[id]
	if ok && up.guestID != gs.id {
		r.mu.Unlock()
		http.Error(w, "entrega pertenece a otro invitado", http.StatusForbidden)
		return
	}
	if ok {
		delete(r.inboxUploads, id)
	}
	r.mu.Unlock()
	if !ok {
		http.Error(w, "entrega en buzón inexistente", http.StatusNotFound)
		return
	}
	_ = up.file.Sync()
	_ = up.file.Close()

	if up.expectedSz > 0 && up.written != up.expectedSz {
		_ = os.Remove(up.tempPath)
		r.mu.Lock()
		r.inboxPendingBytes -= up.written
		if r.inboxPendingBytes < 0 {
			r.inboxPendingBytes = 0
		}
		r.mu.Unlock()
		http.Error(w, "tamaño subido no coincide con lo anunciado", http.StatusBadRequest)
		return
	}

	itemID := newInboxID()
	blobPath := filepath.Join(r.inboxDir, itemID+".blob")
	metaPath := filepath.Join(r.inboxDir, itemID+".json")
	if err := os.Rename(up.tempPath, blobPath); err != nil {
		_ = os.Remove(up.tempPath)
		http.Error(w, "no se pudo guardar archivo en buzón", http.StatusInternalServerError)
		return
	}
	_ = os.Chmod(blobPath, 0o600)

	item := InboxItem{
		ID:          itemID,
		FileName:    up.fileName,
		RelTarget:   up.relTarget,
		Size:        up.written,
		SHA256:      hex.EncodeToString(up.sumFn()),
		Author:      up.author,
		GuestID:     up.guestID,
		Note:        up.note,
		SubmittedAt: time.Now().UTC().Format(time.RFC3339),
		Status:      "pending",
	}
	rawMeta, _ := json.MarshalIndent(item, "", "  ")
	if err := writeFileAtomic0600(metaPath, rawMeta); err != nil {
		_ = os.Remove(blobPath)
		http.Error(w, "no se pudo registrar metadatos del buzón", http.StatusInternalServerError)
		return
	}

	r.mu.Lock()
	r.presenter.Seq++
	r.presenter.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	r.broadcastLocked()
	r.mu.Unlock()

	writeShareJSON(w, http.StatusOK, map[string]any{"ok": true, "item": item})
}

func (r *Room) handleGuestPolls(w http.ResponseWriter, req *http.Request, gs *guestSession) {
	if req.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	writeShareJSON(w, http.StatusOK, map[string]any{"polls": r.ListPolls(gs.id)})
}

func (r *Room) handleGuestPollVote(w http.ResponseWriter, req *http.Request, gs *guestSession) {
	if req.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	req.Body = http.MaxBytesReader(w, req.Body, 4096)
	var body struct {
		PollID      string `json:"pollId"`
		OptionIndex int    `json:"optionIndex"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		http.Error(w, "solicitud inválida", http.StatusBadRequest)
		return
	}
	poll, err := r.VotePoll(strings.TrimSpace(body.PollID), gs.id, body.OptionIndex)
	if err != nil {
		switch {
		case errors.Is(err, ErrAlreadyVoted):
			writeShareJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "poll": poll})
		case errors.Is(err, explorer.ErrNotFound):
			http.Error(w, "encuesta no encontrada", http.StatusNotFound)
		default:
			http.Error(w, err.Error(), http.StatusBadRequest)
		}
		return
	}
	writeShareJSON(w, http.StatusOK, map[string]any{"ok": true, "poll": poll})
}

func (r *Room) handleYjsUpdate(w http.ResponseWriter, req *http.Request, gs *guestSession) {
	r.yjs.HandleUpdate(w, req, gs.nickname)
}

func (r *Room) handleYjsUpdates(w http.ResponseWriter, req *http.Request, gs *guestSession) {
	r.yjs.HandleUpdates(w, req)
}

func newInboxID() string {
	buf := make([]byte, 6)
	_, _ = rand.Read(buf)
	return "inb-" + hex.EncodeToString(buf)
}

func writeFileAtomic0600(target string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(target), ".suiso-meta-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	_ = tmp.Chmod(0o600)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, target); err != nil {
		return err
	}
	cleanup = false
	return nil
}
