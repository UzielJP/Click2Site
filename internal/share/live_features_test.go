package share

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"click2site/internal/explorer"
)

func TestLaserPointerAndEphemeralHighlights(t *testing.T) {
	dir := t.TempDir()
	origBytes := []byte("contenido intacto")
	if err := os.WriteFile(filepath.Join(dir, "slide.txt"), origBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager()
	defer mgr.CloseAll()
	created, err := mgr.Create(CreateOptions{Root: dir, MetaDir: t.TempDir(), InboxBaseDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	room, _ := mgr.Get(created.Summary.ID)
	baseURL := created.Summary.GuestBaseURL
	viewTok := extractTokenFromURL(created.ViewURL)

	guest := newGuestClient(t)
	jr := joinRoom(t, guest, baseURL, viewTok, "Invitada", "")
	jr.Body.Close()
	if jr.StatusCode != http.StatusOK {
		t.Fatalf("join falló: %d", jr.StatusCode)
	}

	// Long-poll debe recibir el láser y trazos en <2s.
	pollCh := make(chan LaserState, 1)
	go func() {
		resp, err := guest.Get(baseURL + "/__share/api/poll?since=1")
		if err != nil {
			return
		}
		defer resp.Body.Close()
		var out struct {
			Laser LaserState `json:"laser"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		pollCh <- out.Laser
	}()

	time.Sleep(40 * time.Millisecond)
	start := time.Now()
	_, err = room.UpdateLaser(LaserUpdate{
		X:      145.5, // debe acotarse a 100
		Y:      -10,   // debe acotarse a 0
		Active: true,
		Color:  "javascript:alert(1)", // color malicioso -> fallback seguro
		Label:  "Atención acá",
		TTLMs:  500,
		Strokes: []LaserStroke{
			{
				Color:  "#22c55e",
				Width:  5,
				Points: []LaserPoint{{X: 10, Y: 20}, {X: 50, Y: 60}},
			},
		},
	})
	if err != nil {
		t.Fatalf("UpdateLaser: %v", err)
	}

	select {
	case got := <-pollCh:
		if time.Since(start) > 2*time.Second {
			t.Fatalf("long-poll tardó demasiado: %v", time.Since(start))
		}
		if !got.Active || got.X != 100 || got.Y != 0 {
			t.Fatalf("coordenadas/estado láser inesperados: %+v", got)
		}
		if got.Color != "#ef4444" {
			t.Fatalf("color malicioso debía sanearse a #ef4444, obtuve %q", got.Color)
		}
		if len(got.Strokes) != 1 || len(got.Strokes[0].Points) != 2 {
			t.Fatalf("trazos efímeros inesperados: %+v", got.Strokes)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout esperando actualización láser")
	}

	// Verificar auto-fade/expiración de trazos tras TTLMs (500ms).
	time.Sleep(600 * time.Millisecond)
	snap := room.LiveState()
	if len(snap.Laser.Strokes) != 0 {
		t.Fatalf("trazos expirados debían limpiarse automáticamente, quedan %d", len(snap.Laser.Strokes))
	}

	// Verificar que ningún archivo fue tocado.
	after, _ := os.ReadFile(filepath.Join(dir, "slide.txt"))
	if !bytes.Equal(after, origBytes) {
		t.Fatal("el láser no debe modificar archivos")
	}
}

func TestPhoneRemoteControlQRScopedAndRevoked(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "charla.pdf"), []byte("%PDF-1.4"), 0o644)

	mgr := NewManager()
	defer mgr.CloseAll()
	created, err := mgr.Create(CreateOptions{Root: dir, MetaDir: t.TempDir(), InboxBaseDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	room, _ := mgr.Get(created.Summary.ID)
	baseURL := created.Summary.GuestBaseURL

	if created.RemoteURL == "" || !strings.Contains(created.RemoteURL, "/remote#") || !strings.HasPrefix(created.RemoteQRSvg, "<svg ") {
		t.Fatalf("CreateResult debe incluir RemoteURL y RemoteQRSvg: url=%q", created.RemoteURL)
	}

	// Emitir nuevo token remoto y extraerlo del fragmento.
	rlink, err := room.IssueRemoteToken(baseURL)
	if err != nil {
		t.Fatalf("IssueRemoteToken: %v", err)
	}
	u, err := url.Parse(rlink.URL)
	if err != nil || u.Path != "/remote" || len(u.Fragment) < 32 {
		t.Fatalf("RemoteURL inválida: %q", rlink.URL)
	}
	remoteTok := u.Fragment

	// Página /remote sirve HTML táctil con CSP estricto.
	phone := newGuestClient(t)
	pageResp, err := phone.Get(baseURL + "/remote")
	if err != nil {
		t.Fatal(err)
	}
	pageBody, _ := io.ReadAll(pageResp.Body)
	pageResp.Body.Close()
	if pageResp.StatusCode != http.StatusOK || !strings.Contains(string(pageBody), "Control remoto") || pageResp.Header.Get("Content-Security-Policy") == "" {
		t.Fatalf("/remote respuesta inesperada: status=%d csp=%q", pageResp.StatusCode, pageResp.Header.Get("Content-Security-Policy"))
	}

	// Autenticar teléfono vía /__share/remote/auth.
	authReq, _ := http.NewRequest(http.MethodPost, baseURL+"/__share/remote/auth", strings.NewReader(`{"token":"`+remoteTok+`"}`))
	authReq.Header.Set("Content-Type", "application/json")
	authReq.Header.Set("Origin", baseURL)
	authResp, err := phone.Do(authReq)
	if err != nil {
		t.Fatal(err)
	}
	authResp.Body.Close()
	if authResp.StatusCode != http.StatusOK {
		t.Fatalf("remote auth falló: %d", authResp.StatusCode)
	}

	// El control remoto NO puede leer archivos ni usar endpoints de invitado/editor.
	fileResp, err := phone.Get(baseURL + "/__share/api/file?path=charla.pdf")
	if err != nil {
		t.Fatal(err)
	}
	fileResp.Body.Close()
	if fileResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("token remoto NO debe poder acceder a archivos de la sala, obtuve %d", fileResp.StatusCode)
	}

	// Comandos Next / Page / Prev / Laser toggle actualizan estado.
	sendRemote := func(payload string) int {
		req, _ := http.NewRequest(http.MethodPost, baseURL+"/__share/remote/command", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", baseURL)
		resp, err := phone.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}

	if code := sendRemote(`{"action":"next"}`); code != http.StatusOK {
		t.Fatalf("remote next falló: %d", code)
	}
	if pos := room.LiveState().Presenter.Position; pos != "page=2" {
		t.Fatalf("esperaba page=2, obtuve %q", pos)
	}
	if code := sendRemote(`{"action":"page","page":7}`); code != http.StatusOK {
		t.Fatalf("remote page falló: %d", code)
	}
	if pos := room.LiveState().Presenter.Position; pos != "page=7" {
		t.Fatalf("esperaba page=7, obtuve %q", pos)
	}
	if code := sendRemote(`{"action":"prev"}`); code != http.StatusOK {
		t.Fatalf("remote prev falló: %d", code)
	}
	if pos := room.LiveState().Presenter.Position; pos != "page=6" {
		t.Fatalf("esperaba page=6, obtuve %q", pos)
	}
	if code := sendRemote(`{"action":"laser_toggle"}`); code != http.StatusOK {
		t.Fatalf("remote laser_toggle falló: %d", code)
	}
	if !room.LiveState().Laser.Active {
		t.Fatal("laser_toggle debía activar el láser")
	}

	// Revocar tokens remotos corta inmediatamente tanto cookie como header.
	room.RevokeRemoteTokens()
	if code := sendRemote(`{"action":"next"}`); code != http.StatusUnauthorized {
		t.Fatalf("tras RevokeRemoteTokens debía dar 401, obtuve %d", code)
	}
}

func TestSyncedWatchPartyDriftAndLateJoiner(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "pelicula.mp4"), []byte("fake-mp4-bytes"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "privado.txt"), []byte("no-tocar"), 0o644)

	mgr := NewManager()
	defer mgr.CloseAll()
	created, err := mgr.Create(CreateOptions{
		Root:         dir,
		MetaDir:      t.TempDir(),
		InboxBaseDir: t.TempDir(),
		ForceFollow:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	room, _ := mgr.Get(created.Summary.ID)
	baseURL := created.Summary.GuestBaseURL
	viewTok := extractTokenFromURL(created.ViewURL)

	// Path traversal rechazado.
	if _, err := room.UpdateWatchParty(WatchPartyUpdate{Active: true, RelPath: "../escape.mp4", Playing: true}); err == nil {
		t.Fatal("UpdateWatchParty debía rechazar traversal")
	}

	// Iniciar watch party en t=30s a 2.0x.
	wp, err := room.UpdateWatchParty(WatchPartyUpdate{
		Active:      true,
		RelPath:     "pelicula.mp4",
		Playing:     true,
		CurrentTime: 30.0,
		Rate:        2.0,
	})
	if err != nil || !wp.Active || !wp.Playing || wp.Rate != 2.0 {
		t.Fatalf("UpdateWatchParty inesperado: %+v err=%v", wp, err)
	}

	// Invitado que llega tarde (tras 250ms) debe saltar al timestamp en vivo > 30.3s.
	time.Sleep(250 * time.Millisecond)
	lateGuest := newGuestClient(t)
	jr := joinRoom(t, lateGuest, baseURL, viewTok, "Tardio", "")
	jr.Body.Close()

	meResp, err := lateGuest.Get(baseURL + "/__share/api/me")
	if err != nil {
		t.Fatal(err)
	}
	var meData struct {
		WatchParty WatchPartyState `json:"watchParty"`
	}
	_ = json.NewDecoder(meResp.Body).Decode(&meData)
	meResp.Body.Close()
	if !meData.WatchParty.Active || meData.WatchParty.LiveTime < 30.3 {
		t.Fatalf("recién llegado debía recibir liveTime avanzado (>30.3), obtuve %+v", meData.WatchParty)
	}

	// Incluso con forceFollow=true, el invitado puede reproducir pelicula.mp4 pero NO privado.txt.
	okMedia, _ := lateGuest.Get(baseURL + "/__share/api/file?path=pelicula.mp4")
	okMedia.Body.Close()
	if okMedia.StatusCode != http.StatusOK {
		t.Fatalf("el video activo de Watch Party debía ser accesible con forceFollow, obtuve %d", okMedia.StatusCode)
	}
	blocked, _ := lateGuest.Get(baseURL + "/__share/api/file?path=privado.txt")
	blocked.Body.Close()
	if blocked.StatusCode != http.StatusForbidden {
		t.Fatalf("archivo ajeno debía seguir bloqueado con 403, obtuve %d", blocked.StatusCode)
	}
}

func TestDeliveryInboxIsolationApproveConflictAndReject(t *testing.T) {
	dir := t.TempDir()
	inboxBase := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "existente.txt"), []byte("original-dueno"), 0o644)

	mgr := NewManager()
	defer mgr.CloseAll()

	// Rechazar si inboxBase está dentro de root.
	if _, err := mgr.Create(CreateOptions{Root: dir, MetaDir: t.TempDir(), InboxBaseDir: filepath.Join(dir, "sub-inbox")}); err == nil {
		t.Fatal("Create debía rechazar InboxBaseDir dentro de Root")
	}

	created, err := mgr.Create(CreateOptions{
		Root:           dir,
		MetaDir:        t.TempDir(),
		InboxBaseDir:   inboxBase,
		MaxUploadBytes: 1024,
		MaxRoomQuota:   2048,
	})
	if err != nil {
		t.Fatal(err)
	}
	room, _ := mgr.Get(created.Summary.ID)
	baseURL := created.Summary.GuestBaseURL
	viewTok := extractTokenFromURL(created.ViewURL)

	// Confirmar ubicación aislada <inboxBase>/<roomId>.
	wantInboxDir := filepath.Join(inboxBase, created.Summary.ID)
	if room.InboxDir() != wantInboxDir {
		t.Fatalf("InboxDir=%q, esperaba %q", room.InboxDir(), wantInboxDir)
	}

	g1 := newGuestClient(t)
	g2 := newGuestClient(t)
	r1 := joinRoom(t, g1, baseURL, viewTok, "Alumna1", "")
	r1.Body.Close()
	r2 := joinRoom(t, g2, baseURL, viewTok, "Alumna2", "")
	r2.Body.Close()

	// Rechazar traversal, dotfiles, nombres reservados Windows y tamaño excedido.
	for _, bad := range []string{
		`{"fileName":"../escape.txt","size":5}`,
		`{"fileName":".env","size":5}`,
		`{"fileName":"CON.txt","size":5}`,
		`{"fileName":"grande.bin","size":4096}`,
	} {
		req, _ := http.NewRequest(http.MethodPost, baseURL+"/__share/api/inbox/init", strings.NewReader(bad))
		req.Header.Set("Origin", baseURL)
		resp, err := g1.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			t.Fatalf("inbox init debía rechazar %s", bad)
		}
	}

	uploadInbox := func(client *http.Client, name string, parts []string) InboxItem {
		total := 0
		for _, p := range parts {
			total += len(p)
		}
		initBody, _ := json.Marshal(map[string]any{"fileName": name, "size": total, "note": "entrega"})
		req, _ := http.NewRequest(http.MethodPost, baseURL+"/__share/api/inbox/init", bytes.NewReader(initBody))
		req.Header.Set("Origin", baseURL)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var initOut struct {
			UploadID string `json:"uploadId"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&initOut)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || initOut.UploadID == "" {
			t.Fatalf("inbox init %s falló: %d", name, resp.StatusCode)
		}
		// Otro invitado NO puede inyectar bloques en el uploadId de g1.
		if client == g1 {
			hijack, _ := http.NewRequest(http.MethodPut, baseURL+"/__share/api/inbox/chunk?id="+initOut.UploadID, strings.NewReader("evil"))
			hijack.Header.Set("Origin", baseURL)
			hr, _ := g2.Do(hijack)
			hr.Body.Close()
			if hr.StatusCode != http.StatusForbidden {
				t.Fatalf("otro invitado debía recibir 403 en chunk ajeno, obtuve %d", hr.StatusCode)
			}
		}
		for _, part := range parts {
			cr, _ := http.NewRequest(http.MethodPut, baseURL+"/__share/api/inbox/chunk?id="+initOut.UploadID, strings.NewReader(part))
			cr.Header.Set("Origin", baseURL)
			cres, err := client.Do(cr)
			if err != nil {
				t.Fatal(err)
			}
			cres.Body.Close()
			if cres.StatusCode != http.StatusOK {
				t.Fatalf("inbox chunk falló: %d", cres.StatusCode)
			}
		}
		fr, _ := http.NewRequest(http.MethodPost, baseURL+"/__share/api/inbox/finish?id="+initOut.UploadID, nil)
		fr.Header.Set("Origin", baseURL)
		fres, err := client.Do(fr)
		if err != nil {
			t.Fatal(err)
		}
		var finOut struct {
			Item InboxItem `json:"item"`
		}
		_ = json.NewDecoder(fres.Body).Decode(&finOut)
		fres.Body.Close()
		if fres.StatusCode != http.StatusOK || finOut.Item.ID == "" {
			t.Fatalf("inbox finish falló: %d", fres.StatusCode)
		}
		return finOut.Item
	}

	item1 := uploadInbox(g1, "tarea.txt", []string{"hola ", "buzon"})
	itemConflict := uploadInbox(g1, "existente.txt", []string{"nuevo-invitado"})
	itemReject := uploadInbox(g2, "spam.txt", []string{"descartar"})

	// Nada se auto-publica en la carpeta compartida!
	if _, err := os.Stat(filepath.Join(dir, "tarea.txt")); !os.IsNotExist(err) {
		t.Fatal("el archivo del buzón NO debe aparecer en la carpeta compartida antes de aprobar")
	}

	list, err := room.ListInbox()
	if err != nil || len(list) != 3 {
		t.Fatalf("esperaba 3 pendientes en buzón, obtuve %d err=%v", len(list), err)
	}

	// Aprobar item1 -> se mueve atómicamente a la carpeta compartida.
	res1, _, err := room.ApproveInboxItem(item1.ID, "", false)
	if err != nil || res1.DestRel != "tarea.txt" {
		t.Fatalf("ApproveInboxItem item1 falló: %+v err=%v", res1, err)
	}
	got1, _ := os.ReadFile(filepath.Join(dir, "tarea.txt"))
	if string(got1) != "hola buzon" {
		t.Fatalf("contenido aprobado inesperado: %q", string(got1))
	}

	// Aprobar itemConflict sin overwrite -> ErrConflict, conserva ambos intactos.
	_, ci, err := room.ApproveInboxItem(itemConflict.ID, "", false)
	if !errors.Is(err, explorer.ErrConflict) || !ci.Exists {
		t.Fatalf("esperaba ErrConflict, obtuve err=%v ci=%+v", err, ci)
	}
	stillOrig, _ := os.ReadFile(filepath.Join(dir, "existente.txt"))
	if string(stillOrig) != "original-dueno" {
		t.Fatal("el archivo existente no debía sobrescribirse sin overwrite")
	}

	// Aprobar itemConflict con overwrite=true -> reemplaza y respalda en historial.
	resConf, _, err := room.ApproveInboxItem(itemConflict.ID, "", true)
	if err != nil || !resConf.Overwrote || resConf.BackupID == "" {
		t.Fatalf("ApproveInboxItem con overwrite falló: %+v err=%v", resConf, err)
	}
	replaced, _ := os.ReadFile(filepath.Join(dir, "existente.txt"))
	if string(replaced) != "nuevo-invitado" {
		t.Fatalf("contenido sobrescrito inesperado: %q", string(replaced))
	}

	// Rechazar itemReject -> borra del buzón y nunca crea spam.txt.
	if err := room.RejectInboxItem(itemReject.ID); err != nil {
		t.Fatalf("RejectInboxItem: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "spam.txt")); !os.IsNotExist(err) {
		t.Fatal("archivo rechazado nunca debe aparecer en carpeta compartida")
	}
	rem, _ := room.ListInbox()
	if len(rem) != 0 {
		t.Fatalf("esperaba buzón vacío, quedan %d", len(rem))
	}

	// Validar que itemID malicioso con traversal es rechazado.
	if err := room.RejectInboxItem("../escape"); !errors.Is(err, ErrInvalidInboxItem) {
		t.Fatalf("esperaba ErrInvalidInboxItem, obtuve %v", err)
	}
}

func TestLivePollsOneVotePerGuestAndClose(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager()
	defer mgr.CloseAll()
	created, err := mgr.Create(CreateOptions{Root: dir, MetaDir: t.TempDir(), InboxBaseDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	room, _ := mgr.Get(created.Summary.ID)
	baseURL := created.Summary.GuestBaseURL
	viewTok := extractTokenFromURL(created.ViewURL)

	g1 := newGuestClient(t)
	g2 := newGuestClient(t)
	r1 := joinRoom(t, g1, baseURL, viewTok, "Ana", "")
	r1.Body.Close()
	r2 := joinRoom(t, g2, baseURL, viewTok, "Luis", "")
	r2.Body.Close()

	poll, err := room.CreatePoll("¿Qué tema vemos primero?", []string{"Diseño", "Código", "Pruebas"})
	if err != nil || len(poll.Options) != 3 {
		t.Fatalf("CreatePoll falló: %+v err=%v", poll, err)
	}

	vote := func(c *http.Client, opt int) int {
		body, _ := json.Marshal(map[string]any{"pollId": poll.ID, "optionIndex": opt})
		req, _ := http.NewRequest(http.MethodPost, baseURL+"/__share/api/polls/vote", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", baseURL)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}

	// g1 vota opción 1 -> 200 OK.
	if code := vote(g1, 1); code != http.StatusOK {
		t.Fatalf("primer voto debía dar 200, obtuve %d", code)
	}
	// g1 intenta votar otra vez -> 409 Conflict (un voto por sesión).
	if code := vote(g1, 2); code != http.StatusConflict {
		t.Fatalf("segundo voto del mismo invitado debía dar 409, obtuve %d", code)
	}

	// Cerrar encuesta impide voto de g2.
	if _, err := room.ClosePoll(poll.ID); err != nil {
		t.Fatalf("ClosePoll: %v", err)
	}
	if code := vote(g2, 0); code != http.StatusBadRequest {
		t.Fatalf("voto en encuesta cerrada debía dar 400, obtuve %d", code)
	}

	polls := room.ListPolls("")
	if len(polls) != 1 || !polls[0].Closed || polls[0].TotalVotes != 1 || polls[0].Options[1].Votes != 1 {
		t.Fatalf("resultado final de encuesta inesperado: %+v", polls)
	}
}

func TestYjsOpaqueBinaryRelayRolesLongPollAndAppendLog(t *testing.T) {
	dir := t.TempDir()
	yjsLogDir := t.TempDir()
	mgr := NewManager()
	defer mgr.CloseAll()

	created, err := mgr.Create(CreateOptions{
		Root:          dir,
		MetaDir:       t.TempDir(),
		InboxBaseDir:  t.TempDir(),
		YjsLogDir:     yjsLogDir,
		AllowEditLink: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	baseURL := created.Summary.GuestBaseURL
	viewTok := extractTokenFromURL(created.ViewURL)
	editTok := extractTokenFromURL(created.EditURL)

	viewer := newGuestClient(t)
	editor := newGuestClient(t)
	rv := joinRoom(t, viewer, baseURL, viewTok, "Lectora", "")
	rv.Body.Close()
	re := joinRoom(t, editor, baseURL, editTok, "Editor", "")
	re.Body.Close()

	// 1. Solo editores pueden publicar en POST /yjs/update (viewer recibe 403).
	rawOpaque1 := []byte{0x00, 0x01, 0xff, 0xfe, 0x00, 0x42, 0x99} // bytes opacos binarios con NUL y no-UTF8
	vReq, _ := http.NewRequest(http.MethodPost, baseURL+"/yjs/update?doc=notas-1", bytes.NewReader(rawOpaque1))
	vReq.Header.Set("Content-Type", "application/octet-stream")
	vReq.Header.Set("Origin", baseURL)
	vResp, _ := viewer.Do(vReq)
	vResp.Body.Close()
	if vResp.StatusCode != http.StatusForbidden {
		t.Fatalf("viewer debía recibir 403 en /yjs/update, obtuve %d", vResp.StatusCode)
	}

	// 2. Editor sube actualización binaria opaca seq=1.
	eReq, _ := http.NewRequest(http.MethodPost, baseURL+"/yjs/update?doc=notas-1", bytes.NewReader(rawOpaque1))
	eReq.Header.Set("Content-Type", "application/octet-stream")
	eReq.Header.Set("Origin", baseURL)
	eResp, err := editor.Do(eReq)
	if err != nil {
		t.Fatal(err)
	}
	var pubOut struct {
		Seq uint64 `json:"seq"`
	}
	_ = json.NewDecoder(eResp.Body).Decode(&pubOut)
	eResp.Body.Close()
	if eResp.StatusCode != http.StatusOK || pubOut.Seq != 1 {
		t.Fatalf("POST /yjs/update falló: status=%d seq=%d", eResp.StatusCode, pubOut.Seq)
	}

	// 3. Viewer recibe seq=2 vía long-poll cuando editor sube en JSON base64.
	rawOpaque2 := []byte{0xde, 0xad, 0xbe, 0xef, 0x01, 0x02}
	pollCh := make(chan YjsUpdatesResponse, 1)
	go func() {
		resp, err := viewer.Get(baseURL + "/yjs/updates?doc=notas-1&since=1&timeoutMs=3000")
		if err != nil {
			return
		}
		defer resp.Body.Close()
		var out YjsUpdatesResponse
		_ = json.NewDecoder(resp.Body).Decode(&out)
		pollCh <- out
	}()

	time.Sleep(40 * time.Millisecond)
	jsonBody, _ := json.Marshal(map[string]string{"data": base64.StdEncoding.EncodeToString(rawOpaque2)})
	eReq2, _ := http.NewRequest(http.MethodPost, baseURL+"/yjs/update?doc=notas-1", bytes.NewReader(jsonBody))
	eReq2.Header.Set("Content-Type", "application/json")
	eReq2.Header.Set("Origin", baseURL)
	eResp2, _ := editor.Do(eReq2)
	eResp2.Body.Close()
	if eResp2.StatusCode != http.StatusOK {
		t.Fatalf("POST /yjs/update JSON falló: %d", eResp2.StatusCode)
	}

	select {
	case got := <-pollCh:
		if got.LastSeq != 2 || len(got.Updates) != 1 || got.Updates[0].Seq != 2 {
			t.Fatalf("long-poll Yjs inesperado: %+v", got)
		}
		dec, err := base64.StdEncoding.DecodeString(got.Updates[0].Data)
		if err != nil || !bytes.Equal(dec, rawOpaque2) {
			t.Fatalf("bytes Yjs no preservados sin alterar: got=%x want=%x", dec, rawOpaque2)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout esperando actualización Yjs")
	}

	// 4. Formato binario directo.
	binResp, err := viewer.Get(baseURL + "/yjs/updates?doc=notas-1&since=0&format=binary")
	if err != nil {
		t.Fatal(err)
	}
	binBytes, _ := io.ReadAll(binResp.Body)
	binResp.Body.Close()
	frames, err := DecodeYjsBinaryFrames(binBytes)
	if err != nil || len(frames) != 2 || frames[0].Seq != 1 || frames[1].Seq != 2 {
		t.Fatalf("DecodeYjsBinaryFrames inesperado: len=%d err=%v", len(frames), err)
	}

	// 5. Doc ID inválido rechazado.
	badReq, _ := http.NewRequest(http.MethodPost, baseURL+"/yjs/update?doc=../escape", bytes.NewReader(rawOpaque1))
	badReq.Header.Set("Origin", baseURL)
	badResp, _ := editor.Do(badReq)
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("doc con traversal debía dar 400, obtuve %d", badResp.StatusCode)
	}

	// 6. Persistencia append-only recargada en un relay nuevo y límite de tamaño.
	reloaded, err := NewYjsRelay(YjsRelayOptions{
		LogDir:         filepath.Join(yjsLogDir, created.Summary.ID),
		MaxUpdateBytes: 16,
	})
	if err != nil {
		t.Fatalf("NewYjsRelay reload: %v", err)
	}
	resReload, err := reloaded.UpdatesSince(context.Background(), "notas-1", 0, 100*time.Millisecond)
	if err != nil || resReload.LastSeq != 2 || len(resReload.Updates) != 2 {
		t.Fatalf("recarga de append log falló: %+v err=%v", resReload, err)
	}
	if _, err := reloaded.Append("notas-1", make([]byte, 32), "editor"); !errors.Is(err, ErrYjsUpdateTooLarge) {
		t.Fatalf("actualización sobre tope debía devolver ErrYjsUpdateTooLarge, obtuve %v", err)
	}
}
