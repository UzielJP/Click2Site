package daemon

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"click2site/internal/explorer"
	"click2site/internal/server"
	"click2site/internal/share"
)

// registerShareLiveRoutes monta los endpoints del dueño para:
// - PEC-803..806: láser, control remoto QR, sala de cine, buzón aislado, encuestas
// - Relay binario opaco Yjs CRDT (/yjs/update, /yjs/updates y alias /share/yjs/*)
// - PEC-404: multiusuario local por sitio + TOTP 2FA + audit.jsonl (/sites/users/* y alias /share/sites/users/*)
// Todos heredan d.auth(mux) con validación estricta de Host loopback, Origin y token.
func (d *Daemon) registerShareLiveRoutes(mux *http.ServeMux) {
	// Estado en vivo y long-poll del dueño
	mux.HandleFunc("/share/live/state", d.handleShareLiveState)
	mux.HandleFunc("/share/live/poll", d.handleShareLivePoll)

	// PEC-803: Puntero láser y resaltados efímeros
	mux.HandleFunc("/share/laser", d.handleShareLaser)

	// PEC-804: Teléfono como control remoto vía QR
	mux.HandleFunc("/share/remote/token", d.handleShareRemoteToken)
	mux.HandleFunc("/share/remote/qr", d.handleShareRemoteQR)
	mux.HandleFunc("/share/remote/revoke", d.handleShareRemoteRevoke)

	// PEC-806: Sala de cine sincronizada (Watch Party)
	mux.HandleFunc("/share/watchparty", d.handleShareWatchParty)

	// PEC-805: Buzón de entrega aislado (listar / aprobar / rechazar)
	mux.HandleFunc("/share/inbox/list", d.handleShareInboxList)
	mux.HandleFunc("/share/inbox/approve", d.handleShareInboxApprove)
	mux.HandleFunc("/share/inbox/reject", d.handleShareInboxReject)

	// Encuestas en vivo
	mux.HandleFunc("/share/polls", d.handleSharePollsList)
	mux.HandleFunc("/share/polls/create", d.handleSharePollsCreate)
	mux.HandleFunc("/share/polls/close", d.handleSharePollsClose)

	// Relay CRDT opaco Yjs (rutas canónicas + alias bajo /share/ para proxy UI)
	mux.HandleFunc("/yjs/update", d.handleDaemonYjsUpdate)
	mux.HandleFunc("/yjs/updates", d.handleDaemonYjsUpdates)
	mux.HandleFunc("/yjs/docs", d.handleDaemonYjsDocs)
	mux.HandleFunc("/share/yjs/update", d.handleDaemonYjsUpdate)
	mux.HandleFunc("/share/yjs/updates", d.handleDaemonYjsUpdates)
	mux.HandleFunc("/share/yjs/docs", d.handleDaemonYjsDocs)

	// PEC-404: Multiusuario por sitio + TOTP 2FA + audit.jsonl
	mux.HandleFunc("/sites/users", d.handleSiteUsersList)
	mux.HandleFunc("/sites/users/add", d.handleSiteUsersAdd)
	mux.HandleFunc("/sites/users/role", d.handleSiteUsersRole)
	mux.HandleFunc("/sites/users/password", d.handleSiteUsersPassword)
	mux.HandleFunc("/sites/users/revoke", d.handleSiteUsersRevoke)
	mux.HandleFunc("/sites/users/delete", d.handleSiteUsersDelete)
	mux.HandleFunc("/sites/users/totp/enable", d.handleSiteUsersTOTPEnable)
	mux.HandleFunc("/sites/users/totp/disable", d.handleSiteUsersTOTPDisable)
	mux.HandleFunc("/sites/users/totp/verify", d.handleSiteUsersTOTPVerify)
	mux.HandleFunc("/sites/users/audit", d.handleSiteUsersAudit)

	mux.HandleFunc("/share/sites/users", d.handleSiteUsersList)
	mux.HandleFunc("/share/sites/users/add", d.handleSiteUsersAdd)
	mux.HandleFunc("/share/sites/users/role", d.handleSiteUsersRole)
	mux.HandleFunc("/share/sites/users/password", d.handleSiteUsersPassword)
	mux.HandleFunc("/share/sites/users/revoke", d.handleSiteUsersRevoke)
	mux.HandleFunc("/share/sites/users/delete", d.handleSiteUsersDelete)
	mux.HandleFunc("/share/sites/users/totp/enable", d.handleSiteUsersTOTPEnable)
	mux.HandleFunc("/share/sites/users/totp/disable", d.handleSiteUsersTOTPDisable)
	mux.HandleFunc("/share/sites/users/totp/verify", d.handleSiteUsersTOTPVerify)
	mux.HandleFunc("/share/sites/users/audit", d.handleSiteUsersAudit)
}

// ---- Estado en vivo y long-poll ----

func (d *Daemon) handleShareLiveState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	room, ok := d.shares.Get(r.URL.Query().Get("roomId"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sala no encontrada"})
		return
	}
	inbox, _ := room.ListInbox()
	writeJSON(w, http.StatusOK, map[string]any{
		"summary": room.Summary(),
		"live":    room.LiveState(),
		"inbox":   inbox,
	})
}

func (d *Daemon) handleShareLivePoll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	room, ok := d.shares.Get(r.URL.Query().Get("roomId"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sala no encontrada"})
		return
	}
	since, _ := strconv.ParseUint(r.URL.Query().Get("since"), 10, 64)
	timeout := 20 * time.Second
	if tms, err := strconv.Atoi(r.URL.Query().Get("timeoutMs")); err == nil && tms > 0 {
		if tms < 50 {
			tms = 50
		}
		if tms > 30000 {
			tms = 30000
		}
		timeout = time.Duration(tms) * time.Millisecond
	}
	snap, alive := room.WaitLiveChange(r.Context().Done(), since, timeout)
	if !alive {
		writeJSON(w, http.StatusGone, map[string]any{"error": "la sala fue cerrada"})
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

// ---- PEC-803: Láser y resaltados ----

func (d *Daemon) handleShareLaser(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		RoomID string `json:"roomId"`
		share.LaserUpdate
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256*1024)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	room, ok := d.shares.Get(req.RoomID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sala no encontrada"})
		return
	}
	st, err := room.UpdateLaser(req.LaserUpdate)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"laser": st})
}

// ---- PEC-804: Teléfono como control remoto vía QR ----

func (d *Daemon) effectiveRoomBaseURL(roomID string, room *share.Room, explicit string) string {
	if b := strings.TrimSpace(explicit); b != "" {
		return b
	}
	d.mu.Lock()
	tun, ok := d.shareTunnels[roomID]
	d.mu.Unlock()
	if ok && tun != nil {
		tun.mu.Lock()
		pub := strings.TrimSpace(tun.publicURL)
		tun.mu.Unlock()
		if pub != "" {
			return pub
		}
	}
	return room.GuestBaseURL()
}

func (d *Daemon) handleShareRemoteToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		RoomID  string `json:"roomId"`
		BaseURL string `json:"baseUrl"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	room, ok := d.shares.Get(req.RoomID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sala no encontrada"})
		return
	}
	base := d.effectiveRoomBaseURL(req.RoomID, room, req.BaseURL)
	link, err := room.IssueRemoteToken(base)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, link)
}

func (d *Daemon) handleShareRemoteQR(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	roomID := strings.TrimSpace(r.URL.Query().Get("roomId"))
	room, ok := d.shares.Get(roomID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sala no encontrada"})
		return
	}
	base := d.effectiveRoomBaseURL(roomID, room, r.URL.Query().Get("baseUrl"))
	link, err := room.IssueRemoteToken(base)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format == "png" {
		qr, qerr := share.EncodeQR(link.URL)
		if qerr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": qerr.Error()})
			return
		}
		pngBytes, perr := qr.PNG(8)
		if perr != nil {
			http.Error(w, "error generando PNG", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Content-Disposition", `attachment; filename="remote-qr.png"`)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(pngBytes)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(link.QRSvg))
}

func (d *Daemon) handleShareRemoteRevoke(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		RoomID string `json:"roomId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	room, ok := d.shares.Get(req.RoomID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sala no encontrada"})
		return
	}
	room.RevokeRemoteTokens()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- PEC-806: Sala de cine sincronizada ----

func (d *Daemon) handleShareWatchParty(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		room, ok := d.shares.Get(r.URL.Query().Get("roomId"))
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "sala no encontrada"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"watchParty":  room.WatchParty(),
			"serverNowMs": time.Now().UTC().UnixMilli(),
		})
	case http.MethodPost:
		var req struct {
			RoomID string `json:"roomId"`
			share.WatchPartyUpdate
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
			return
		}
		room, ok := d.shares.Get(req.RoomID)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "sala no encontrada"})
			return
		}
		wp, err := room.UpdateWatchParty(req.WatchPartyUpdate)
		if err != nil {
			writeExplorerStatus(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"watchParty":  wp,
			"serverNowMs": time.Now().UTC().UnixMilli(),
		})
	default:
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
	}
}

// ---- PEC-805: Buzón de entrega aislado ----

func (d *Daemon) handleShareInboxList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	room, ok := d.shares.Get(r.URL.Query().Get("roomId"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sala no encontrada"})
		return
	}
	items, err := room.ListInbox()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "inboxDir": room.InboxDir()})
}

func (d *Daemon) handleShareInboxApprove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		RoomID      string `json:"roomId"`
		ItemID      string `json:"itemId"`
		DestRelPath string `json:"destRelPath"`
		Overwrite   bool   `json:"overwrite"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	room, ok := d.shares.Get(req.RoomID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sala no encontrada"})
		return
	}
	res, ci, err := room.ApproveInboxItem(req.ItemID, req.DestRelPath, req.Overwrite)
	if errors.Is(err, explorer.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "code": "conflict", "conflict": ci})
		return
	}
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) handleShareInboxReject(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		RoomID string `json:"roomId"`
		ItemID string `json:"itemId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	room, ok := d.shares.Get(req.RoomID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sala no encontrada"})
		return
	}
	if err := room.RejectInboxItem(req.ItemID); err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- Encuestas en vivo ----

func (d *Daemon) handleSharePollsList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	room, ok := d.shares.Get(r.URL.Query().Get("roomId"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sala no encontrada"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"polls": room.ListPolls("")})
}

func (d *Daemon) handleSharePollsCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		RoomID   string   `json:"roomId"`
		Question string   `json:"question"`
		Options  []string `json:"options"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	room, ok := d.shares.Get(req.RoomID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sala no encontrada"})
		return
	}
	poll, err := room.CreatePoll(req.Question, req.Options)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"poll": poll})
}

func (d *Daemon) handleSharePollsClose(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		RoomID string `json:"roomId"`
		PollID string `json:"pollId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	room, ok := d.shares.Get(req.RoomID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sala no encontrada"})
		return
	}
	poll, err := room.ClosePoll(req.PollID)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"poll": poll})
}

// ---- Yjs CRDT Opaque Binary Relay (dueño / colaborativo local o sala) ----

func (d *Daemon) resolveYjsRelay(roomID string) (*share.YjsRelay, error) {
	rid := strings.TrimSpace(roomID)
	if rid != "" {
		room, ok := d.shares.Get(rid)
		if !ok {
			return nil, explorer.ErrNotFound
		}
		return room.Yjs(), nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.yjs == nil {
		relay, err := share.NewYjsRelay(share.YjsRelayOptions{
			LogDir: filepath.Join(d.stateDir, "yjs-local"),
		})
		if err != nil {
			return nil, err
		}
		d.yjs = relay
	}
	return d.yjs, nil
}

func (d *Daemon) handleDaemonYjsUpdate(w http.ResponseWriter, r *http.Request) {
	relay, err := d.resolveYjsRelay(r.URL.Query().Get("roomId"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	relay.HandleUpdate(w, r, "dueño")
}

func (d *Daemon) handleDaemonYjsUpdates(w http.ResponseWriter, r *http.Request) {
	relay, err := d.resolveYjsRelay(r.URL.Query().Get("roomId"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	relay.HandleUpdates(w, r)
}

func (d *Daemon) handleDaemonYjsDocs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	relay, err := d.resolveYjsRelay(r.URL.Query().Get("roomId"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"docs": relay.ListDocs()})
}

// ---- PEC-404: Multiusuario por sitio + TOTP 2FA + audit.jsonl ----

func (d *Daemon) openSiteMultiUser(siteName string, createIfMissing bool) (*server.MultiUserStore, error) {
	name := strings.TrimSpace(siteName)
	if !siteNameRe.MatchString(name) {
		return nil, errors.New("nombre de sitio inválido")
	}
	authDir := filepath.Join(d.stateDir, "site-auth", name)

	d.mu.Lock()
	if d.siteAuth == nil {
		d.siteAuth = make(map[string]*server.MultiUserStore)
	}
	if cached, ok := d.siteAuth[name]; ok {
		d.mu.Unlock()
		return cached, nil
	}
	d.mu.Unlock()

	if !createIfMissing {
		if _, err := os.Stat(filepath.Join(authDir, "users.json")); errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
	}

	st, err := server.OpenMultiUserStore(name, authDir)
	if err != nil {
		return nil, err
	}

	d.mu.Lock()
	if existing, ok := d.siteAuth[name]; ok {
		d.mu.Unlock()
		return existing, nil
	}
	d.siteAuth[name] = st
	runningSite := d.sites[name]
	d.mu.Unlock()

	if runningSite != nil {
		runningSite.setMultiUser(st)
	}
	return st, nil
}

func (d *Daemon) attachMultiUserToRunningSite(siteName string, store *server.MultiUserStore) {
	d.mu.Lock()
	runningSite := d.sites[siteName]
	d.mu.Unlock()
	if runningSite != nil {
		runningSite.setMultiUser(store)
	}
}

func (d *Daemon) handleSiteUsersList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	siteName := strings.TrimSpace(r.URL.Query().Get("site"))
	if !siteNameRe.MatchString(siteName) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "nombre de sitio inválido"})
		return
	}
	store, err := d.openSiteMultiUser(siteName, false)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if store == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"site":             siteName,
			"multiUserEnabled": false,
			"users":            []server.SiteUserView{},
		})
		return
	}
	users := store.ListUsers()
	writeJSON(w, http.StatusOK, map[string]any{
		"site":             siteName,
		"multiUserEnabled": len(users) > 0,
		"users":            users,
	})
}

func (d *Daemon) handleSiteUsersAdd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Site       string `json:"site"`
		Username   string `json:"username"`
		Password   string `json:"password"`
		Role       string `json:"role"`
		EnableTOTP bool   `json:"enableTotp"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	store, err := d.openSiteMultiUser(req.Site, true)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	view, totpSec, otpURI, err := store.AddUser(req.Username, req.Password, req.Role, req.EnableTOTP)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, server.ErrUserExists) {
			status = http.StatusConflict
		}
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	d.attachMultiUserToRunningSite(strings.TrimSpace(req.Site), store)

	resp := map[string]any{"user": view}
	if req.EnableTOTP && otpURI != "" {
		resp["totpSecret"] = totpSec
		resp["otpauthUri"] = otpURI
		if qr, qerr := share.EncodeQR(otpURI); qerr == nil {
			resp["qrSvg"] = qr.SVG(5)
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (d *Daemon) handleSiteUsersRole(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Site     string `json:"site"`
		Username string `json:"username"`
		Role     string `json:"role"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	store, err := d.openSiteMultiUser(req.Site, false)
	if err != nil || store == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "usuario no encontrado"})
		return
	}
	view, err := store.SetRole(req.Username, req.Role)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, server.ErrUserNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": view})
}

func (d *Daemon) handleSiteUsersPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Site     string `json:"site"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	store, err := d.openSiteMultiUser(req.Site, false)
	if err != nil || store == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "usuario no encontrado"})
		return
	}
	if err := store.UpdatePassword(req.Username, req.Password); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, server.ErrUserNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (d *Daemon) handleSiteUsersRevoke(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Site     string `json:"site"`
		Username string `json:"username"`
		Revoked  bool   `json:"revoked"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	store, err := d.openSiteMultiUser(req.Site, false)
	if err != nil || store == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "usuario no encontrado"})
		return
	}
	view, err := store.SetRevoked(req.Username, req.Revoked)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, server.ErrUserNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": view})
}

func (d *Daemon) handleSiteUsersDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Site     string `json:"site"`
		Username string `json:"username"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	store, err := d.openSiteMultiUser(req.Site, false)
	if err != nil || store == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "usuario no encontrado"})
		return
	}
	if err := store.DeleteUser(req.Username); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, server.ErrUserNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (d *Daemon) handleSiteUsersTOTPEnable(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Site     string `json:"site"`
		Username string `json:"username"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	store, err := d.openSiteMultiUser(req.Site, false)
	if err != nil || store == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "usuario no encontrado"})
		return
	}
	view, sec, uri, err := store.EnableTOTP(req.Username)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, server.ErrUserNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	resp := map[string]any{
		"user":       view,
		"totpSecret": sec,
		"otpauthUri": uri,
	}
	if qr, qerr := share.EncodeQR(uri); qerr == nil {
		resp["qrSvg"] = qr.SVG(5)
	}
	writeJSON(w, http.StatusOK, resp)
}

func (d *Daemon) handleSiteUsersTOTPDisable(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Site     string `json:"site"`
		Username string `json:"username"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	store, err := d.openSiteMultiUser(req.Site, false)
	if err != nil || store == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "usuario no encontrado"})
		return
	}
	view, err := store.DisableTOTP(req.Username)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, server.ErrUserNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": view})
}

func (d *Daemon) handleSiteUsersTOTPVerify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Site     string `json:"site"`
		Username string `json:"username"`
		Code     string `json:"code"`
		Consume  bool   `json:"consume"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	store, err := d.openSiteMultiUser(req.Site, false)
	if err != nil || store == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "usuario no encontrado"})
		return
	}
	valid, err := store.VerifyUserTOTP(req.Username, req.Code, time.Now().UTC(), req.Consume)
	if err != nil {
		if errors.Is(err, server.ErrTOTPReplay) {
			writeJSON(w, http.StatusConflict, map[string]any{"valid": false, "error": err.Error()})
			return
		}
		if errors.Is(err, server.ErrInvalidTOTPCode) {
			writeJSON(w, http.StatusOK, map[string]any{"valid": false})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]any{"valid": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"valid": valid})
}

func (d *Daemon) handleSiteUsersAudit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	siteName := strings.TrimSpace(r.URL.Query().Get("site"))
	if !siteNameRe.MatchString(siteName) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "nombre de sitio inválido"})
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	store, err := d.openSiteMultiUser(siteName, false)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if store == nil {
		writeJSON(w, http.StatusOK, map[string]any{"site": siteName, "events": []server.AuditEvent{}})
		return
	}
	events, err := store.ReadAudit(limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"site": siteName, "events": events})
}
