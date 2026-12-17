package share

import (
	"bytes"
	"encoding/json"
	"image/png"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestQREncoderSpecVectorsAndOutputs(t *testing.T) {
	// Verificar vectores ISO/IEC 18004 para bits de formato (ECC L) y versión (V7..V10).
	if got := qrFormatBitsL(0); got != 0x77C4 {
		t.Fatalf("qrFormatBitsL(0) = 0x%04X, esperaba 0x77C4", got)
	}
	if got := qrVersionBits(7); got != 0x07C94 {
		t.Fatalf("qrVersionBits(7) = 0x%05X, esperaba 0x07C94", got)
	}

	// Codificar una URL típica con token de 64 hex chars.
	sampleURL := "https://fancy-words-123.trycloudflare.com/#token=" + strings.Repeat("a", 64)
	qr, err := EncodeQR(sampleURL)
	if err != nil {
		t.Fatalf("EncodeQR: %v", err)
	}
	if qr.Version < 1 || qr.Version > 10 || qr.Size != 17+4*qr.Version {
		t.Fatalf("dimensiones QR inesperadas: v=%d size=%d", qr.Version, qr.Size)
	}
	// Comprobar patrón de búsqueda (finder) superior izquierdo (3,3 oscuro, 0,0 oscuro, 1,1 claro).
	if !qr.Modules[0][0] || qr.Modules[1][1] || !qr.Modules[3][3] {
		t.Fatal("patrón finder superior izquierdo inválido")
	}
	svg := qr.SVG(4)
	if !strings.HasPrefix(svg, "<svg ") || !strings.Contains(svg, "</svg>") {
		t.Fatalf("SVG inválido: %s", svg[:min(80, len(svg))])
	}
	pngBytes, err := qr.PNG(4)
	if err != nil {
		t.Fatalf("PNG: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("png.Decode falló: %v", err)
	}
	wantDim := (qr.Size + 8) * 4
	if img.Bounds().Dx() != wantDim || img.Bounds().Dy() != wantDim {
		t.Fatalf("dimensión PNG = %dx%d, esperaba %d", img.Bounds().Dx(), img.Bounds().Dy(), wantDim)
	}
}

func TestShareSecretsScanBlocksUnlessConfirmed(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("API_KEY=sk-secret-1234567890"), 0o644); err != nil {
		t.Fatal(err)
	}
	mgr := NewManager()
	defer mgr.CloseAll()

	scan, err := ScanBeforeShare(dir)
	if err != nil || len(scan.Findings) == 0 {
		t.Fatalf("ScanBeforeShare debía detectar .env: %+v err=%v", scan, err)
	}
	if _, err := mgr.Create(CreateOptions{Root: dir, MetaDir: t.TempDir()}); err == nil {
		t.Fatal("Create debía bloquear si hay secretos sin AllowSecrets")
	}
	res, err := mgr.Create(CreateOptions{Root: dir, MetaDir: t.TempDir(), AllowSecrets: true})
	if err != nil || res.ViewURL == "" {
		t.Fatalf("Create con AllowSecrets=true falló: %v", err)
	}
}

func extractTokenFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	q, _ := url.ParseQuery(u.Fragment)
	return q.Get("token")
}

func newGuestClient(t *testing.T) *http.Client {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar, Timeout: 5 * time.Second}
	t.Cleanup(c.CloseIdleConnections)
	return c
}

func joinRoom(t *testing.T, client *http.Client, baseURL, token, nick, pw string) *http.Response {
	t.Helper()
	payload, _ := json.Marshal(map[string]string{
		"token":    token,
		"nickname": nick,
		"password": pw,
	})
	req, err := http.NewRequest(http.MethodPost, baseURL+"/__share/join", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", baseURL)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestShareViewEditRolesForceFollowKickAndRevoke(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "publico.txt"), []byte("archivo uno"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "otro.txt"), []byte("archivo dos"), 0o644)

	mgr := NewManager()
	defer mgr.CloseAll()

	created, err := mgr.Create(CreateOptions{
		Root:          dir,
		MetaDir:       t.TempDir(),
		AllowDownload: false,
		AllowEditLink: true,
		ForceFollow:   true,
		Password:      "sala-segura-2026",
		TTL:           time.Hour,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	room, ok := mgr.Get(created.Summary.ID)
	if !ok {
		t.Fatal("sala no encontrada")
	}
	baseURL := created.Summary.GuestBaseURL
	viewToken := extractTokenFromURL(created.ViewURL)
	editToken := extractTokenFromURL(created.EditURL)

	// 1. Link reenviado sin contraseña -> 401 (H3-07).
	viewerClient := newGuestClient(t)
	rNoPw := joinRoom(t, viewerClient, baseURL, viewToken, "Ana", "")
	rNoPw.Body.Close()
	if rNoPw.StatusCode != http.StatusUnauthorized {
		t.Fatalf("join sin contraseña debía dar 401, obtuve %d", rNoPw.StatusCode)
	}

	// 2. Join válido con contraseña (rol Ver).
	rJoin := joinRoom(t, viewerClient, baseURL, viewToken, "Ana", "sala-segura-2026")
	var joinInfo struct {
		GuestID string `json:"guestId"`
		Role    string `json:"role"`
	}
	_ = json.NewDecoder(rJoin.Body).Decode(&joinInfo)
	rJoin.Body.Close()
	if rJoin.StatusCode != http.StatusOK || joinInfo.Role != "view" {
		t.Fatalf("join Ver falló: status=%d info=%+v", rJoin.StatusCode, joinInfo)
	}

	// 3. Long polling despierta al instante (<2s) cuando el dueño cambia de archivo (H3-04).
	pollDone := make(chan PresenterState, 1)
	go func() {
		resp, err := viewerClient.Get(baseURL + "/__share/api/poll?since=1")
		if err != nil {
			return
		}
		defer resp.Body.Close()
		var out struct {
			Presenter PresenterState `json:"presenter"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		pollDone <- out.Presenter
	}()
	time.Sleep(40 * time.Millisecond)
	start := time.Now()
	if _, err := room.UpdatePresenter("", "publico.txt", "page=1", &PointerMark{X: 40, Y: 60}, nil); err != nil {
		t.Fatalf("UpdatePresenter: %v", err)
	}
	select {
	case ps := <-pollDone:
		if ps.RelPath != "publico.txt" || time.Since(start) > 2*time.Second {
			t.Fatalf("sync presentador inesperada: %+v dur=%v", ps, time.Since(start))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("long polling no recibió actualización del presentador en <2s")
	}

	// 4. Con "obligar a seguir", el servidor entrega SOLO publico.txt y bloquea otro.txt con 403 (H3-06).
	respOK, err := viewerClient.Get(baseURL + "/__share/api/file?path=publico.txt")
	if err != nil {
		t.Fatal(err)
	}
	bodyOK, _ := io.ReadAll(respOK.Body)
	respOK.Body.Close()
	if respOK.StatusCode != http.StatusOK || string(bodyOK) != "archivo uno" {
		t.Fatalf("archivo mostrado debía devolver 200, obtuve %d %q", respOK.StatusCode, string(bodyOK))
	}

	respBlocked, err := viewerClient.Get(baseURL + "/__share/api/file?path=otro.txt")
	if err != nil {
		t.Fatal(err)
	}
	respBlocked.Body.Close()
	if respBlocked.StatusCode != http.StatusForbidden {
		t.Fatalf("archivo distinto con obligar a seguir debía dar 403, obtuve %d", respBlocked.StatusCode)
	}

	// 5. Link de Ver recibe 403 ante cualquier escritura (H4-01).
	saveReq, _ := http.NewRequest(http.MethodPost, baseURL+"/__share/api/save", strings.NewReader(`{"relPath":"publico.txt","content":"hack"}`))
	saveReq.Header.Set("Content-Type", "application/json")
	saveReq.Header.Set("Origin", baseURL)
	respWrite, err := viewerClient.Do(saveReq)
	if err != nil {
		t.Fatal(err)
	}
	respWrite.Body.Close()
	if respWrite.StatusCode != http.StatusForbidden {
		t.Fatalf("link de Ver debía recibir 403 al escribir, obtuve %d", respWrite.StatusCode)
	}

	// 6. Expulsar al invitado corta su sesión al instante (H3-08).
	if !room.KickGuest(joinInfo.GuestID) {
		t.Fatal("KickGuest no encontró al invitado")
	}
	respAfterKick, err := viewerClient.Get(baseURL + "/__share/api/me")
	if err != nil {
		t.Fatal(err)
	}
	respAfterKick.Body.Close()
	if respAfterKick.StatusCode != http.StatusUnauthorized {
		t.Fatalf("invitado expulsado debía recibir 401, obtuve %d", respAfterKick.StatusCode)
	}

	// 7. Editor entra con link de editar, y al cerrar la sala el acceso se corta al instante (H3-03).
	editorClient := newGuestClient(t)
	rEd := joinRoom(t, editorClient, baseURL, editToken, "Luis", "sala-segura-2026")
	rEd.Body.Close()
	if rEd.StatusCode != http.StatusOK {
		t.Fatalf("join Editar falló: %d", rEd.StatusCode)
	}
	if err := mgr.Close(created.Summary.ID); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if respClosed, err := editorClient.Get(baseURL + "/__share/api/me"); err == nil {
		respClosed.Body.Close()
		if respClosed.StatusCode != http.StatusGone && respClosed.StatusCode != http.StatusUnauthorized {
			t.Fatalf("sala cerrada debía rechazar acceso, obtuve %d", respClosed.StatusCode)
		}
	}
}

func TestShareChunkedUploadConflictPreservationAndHistory(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "notas.md"), []byte("inicial"), 0o644)

	mgr := NewManager()
	defer mgr.CloseAll()

	created, err := mgr.Create(CreateOptions{
		Root:           dir,
		MetaDir:        t.TempDir(),
		AllowEditLink:  true,
		MaxUploadBytes: 2048,
	})
	if err != nil {
		t.Fatal(err)
	}
	room, _ := mgr.Get(created.Summary.ID)
	baseURL := created.Summary.GuestBaseURL
	editToken := extractTokenFromURL(created.EditURL)

	ed1 := newGuestClient(t)
	ed2 := newGuestClient(t)
	r1 := joinRoom(t, ed1, baseURL, editToken, "Editor1", "")
	r1.Body.Close()
	r2 := joinRoom(t, ed2, baseURL, editToken, "Editor2", "")
	r2.Body.Close()

	// Ambos leen la misma versión inicial.
	var stInit struct {
		Version string `json:"version"`
	}
	respSt, _ := ed1.Get(baseURL + "/__share/api/stat?path=notas.md")
	_ = json.NewDecoder(respSt.Body).Decode(&stInit)
	respSt.Body.Close()

	// Editor1 guarda v2.
	p1, _ := json.Marshal(map[string]string{"relPath": "notas.md", "content": "cambio editor 1", "expectedVersion": stInit.Version})
	req1, _ := http.NewRequest(http.MethodPost, baseURL+"/__share/api/save", bytes.NewReader(p1))
	req1.Header.Set("Origin", baseURL)
	resp1, _ := ed1.Do(req1)
	var out1 struct {
		BackupVersionID string `json:"backupVersionId"`
		Conflict        bool   `json:"conflict"`
	}
	_ = json.NewDecoder(resp1.Body).Decode(&out1)
	resp1.Body.Close()
	if resp1.StatusCode != http.StatusOK || out1.Conflict || out1.BackupVersionID == "" {
		t.Fatalf("save editor 1 inesperado: status=%d out=%+v", resp1.StatusCode, out1)
	}

	// Editor2 guarda con la versión vieja -> conflicto conservando ambas versiones (H4-03).
	p2, _ := json.Marshal(map[string]string{"relPath": "notas.md", "content": "cambio editor 2", "expectedVersion": stInit.Version})
	req2, _ := http.NewRequest(http.MethodPost, baseURL+"/__share/api/save", bytes.NewReader(p2))
	req2.Header.Set("Origin", baseURL)
	resp2, _ := ed2.Do(req2)
	var out2 struct {
		Conflict         bool   `json:"conflict"`
		ConflictCopyPath string `json:"conflictCopyPath"`
	}
	_ = json.NewDecoder(resp2.Body).Decode(&out2)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK || !out2.Conflict || out2.ConflictCopyPath == "" {
		t.Fatalf("save editor 2 debía marcar conflicto con copia: status=%d out=%+v", resp2.StatusCode, out2)
	}

	// Historial muestra quién editó y permite restaurar versión inicial (H4-04).
	hist, err := room.History("notas.md")
	if err != nil || len(hist) == 0 || hist[0].Author != "Editor1" {
		t.Fatalf("historial inesperado: %+v err=%v", hist, err)
	}
	if _, err := room.RestoreHistory("notas.md", out1.BackupVersionID); err != nil {
		t.Fatalf("RestoreHistory: %v", err)
	}
	gotOrig, _ := os.ReadFile(filepath.Join(dir, "notas.md"))
	if string(gotOrig) != "inicial" {
		t.Fatalf("tras restaurar esperaba 'inicial', obtuve %q", string(gotOrig))
	}

	// Subida por partes (H4-02) + rechazo al superar tope.
	bigInit, _ := http.NewRequest(http.MethodPost, baseURL+"/__share/api/upload/init", strings.NewReader(`{"relPath":"grande.bin","size":99999}`))
	bigInit.Header.Set("Origin", baseURL)
	respBig, _ := ed1.Do(bigInit)
	respBig.Body.Close()
	if respBig.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("archivo sobre el tope debía dar 413, obtuve %d", respBig.StatusCode)
	}

	initReq, _ := http.NewRequest(http.MethodPost, baseURL+"/__share/api/upload/init", strings.NewReader(`{"relPath":"subido.txt","size":10}`))
	initReq.Header.Set("Origin", baseURL)
	respInit, _ := ed1.Do(initReq)
	var initOut struct {
		UploadID string `json:"uploadId"`
	}
	_ = json.NewDecoder(respInit.Body).Decode(&initOut)
	respInit.Body.Close()
	if respInit.StatusCode != http.StatusOK || initOut.UploadID == "" {
		t.Fatalf("upload init falló: %d", respInit.StatusCode)
	}
	for _, part := range []string{"hola ", "mundo"} {
		cr, _ := http.NewRequest(http.MethodPut, baseURL+"/__share/api/upload/chunk?id="+initOut.UploadID, strings.NewReader(part))
		cr.Header.Set("Origin", baseURL)
		cres, _ := ed1.Do(cr)
		cres.Body.Close()
		if cres.StatusCode != http.StatusOK {
			t.Fatalf("upload chunk falló: %d", cres.StatusCode)
		}
	}
	fr, _ := http.NewRequest(http.MethodPost, baseURL+"/__share/api/upload/finish?id="+initOut.UploadID, nil)
	fr.Header.Set("Origin", baseURL)
	fres, _ := ed1.Do(fr)
	fres.Body.Close()
	if fres.StatusCode != http.StatusOK {
		t.Fatalf("upload finish falló: %d", fres.StatusCode)
	}
	uploaded, _ := os.ReadFile(filepath.Join(dir, "subido.txt"))
	if string(uploaded) != "hola mundo" {
		t.Fatalf("archivo subido por partes inválido: %q", string(uploaded))
	}
}
