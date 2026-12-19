package share

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"click2site/internal/explorer"
	"click2site/internal/server"
)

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
	r.registerLiveGuestRoutes(mux)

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
	ff := r.forceFollow && gs.role == "view"
	snap := r.liveSnapshotLocked(gs.id)
	r.mu.Unlock()
	writeShareJSON(w, http.StatusOK, map[string]any{
		"guestId":       gs.id,
		"nickname":      gs.nickname,
		"color":         gs.color,
		"role":          gs.role,
		"allowDownload": r.allowDownload || gs.role == "edit",
		"forceFollow":   ff,
		"rootName":      filepath.Base(r.store.Root()),
		"presenter":     snap.Presenter,
		"seq":           snap.Seq,
		"serverNowMs":   snap.ServerNowMs,
		"laser":         snap.Laser,
		"watchParty":    snap.WatchParty,
		"polls":         snap.Polls,
		"inboxEnabled":  true,
	})
}

// handlePoll implementa long polling (sin SSE) para sincronización en <2s (H3-04, PEC-803..806).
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
		snap := r.liveSnapshotLocked(gs.id)
		ff := r.forceFollow && gs.role == "view"
		r.mu.Unlock()
		if revoked || closed {
			http.Error(w, "sesión revocada", http.StatusUnauthorized)
			return
		}
		writeShareJSON(w, http.StatusOK, map[string]any{
			"seq":           snap.Seq,
			"serverNowMs":   snap.ServerNowMs,
			"presenter":     snap.Presenter,
			"forceFollow":   ff,
			"laser":         snap.Laser,
			"watchParty":    snap.WatchParty,
			"polls":         snap.Polls,
			"remoteCommand": snap.RemoteCommand,
		})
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
	snap := r.liveSnapshotLocked(gs.id)
	ff := r.forceFollow && gs.role == "view"
	r.mu.Unlock()
	if revoked || closed {
		http.Error(w, "sesión revocada", http.StatusUnauthorized)
		return
	}
	writeShareJSON(w, http.StatusOK, map[string]any{
		"seq":           snap.Seq,
		"serverNowMs":   snap.ServerNowMs,
		"presenter":     snap.Presenter,
		"forceFollow":   ff,
		"laser":         snap.Laser,
		"watchParty":    snap.WatchParty,
		"polls":         snap.Polls,
		"remoteCommand": snap.RemoteCommand,
	})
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
	// Evitar que WriteTimeout (60 s) corte descargas grandes (.apk/.zip/video) en salas compartidas.
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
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
	wpActive := r.watchParty.Active
	wpPath := r.watchParty.RelPath
	r.mu.Unlock()
	if !ff {
		return true
	}
	cleaned := path.Clean("/" + clean)
	if allowed != "" && cleaned == path.Clean("/"+allowed) {
		return true
	}
	return wpActive && wpPath != "" && cleaned == path.Clean("/"+wpPath)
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
