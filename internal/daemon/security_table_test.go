package daemon

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"click2site/internal/packs"
)

// allExplorerShareEndpoints lista los endpoints protegidos del bloque explorador,
// compartir en vivo, puente LibreOffice, herramientas batch/etiquetas, Yjs relay,
// multiusuario/TOTP y gestor de packs firmados Ed25519 (todos bajo d.auth(mux)).
var allExplorerShareEndpoints = []struct {
	method string
	path   string
}{
	{http.MethodGet, "/explorer/list"},
	{http.MethodGet, "/explorer/search"},
	{http.MethodGet, "/explorer/stat"},
	{http.MethodGet, "/explorer/file"},
	{http.MethodPost, "/explorer/mkdir"},
	{http.MethodPost, "/explorer/copy"},
	{http.MethodPost, "/explorer/move"},
	{http.MethodPost, "/explorer/rename"},
	{http.MethodPost, "/explorer/trash"},
	{http.MethodPost, "/explorer/trash/restore"},
	{http.MethodPost, "/explorer/trash/purge"},
	{http.MethodPost, "/explorer/save"},
	{http.MethodPost, "/explorer/save-binary"},
	{http.MethodGet, "/explorer/history"},
	{http.MethodPost, "/explorer/history/restore"},
	{http.MethodGet, "/explorer/archive/list"},
	{http.MethodPost, "/explorer/archive/extract"},
	{http.MethodPost, "/explorer/archive/create"},
	{http.MethodGet, "/explorer/ooxml/xlsx"},
	{http.MethodPost, "/explorer/ooxml/xlsx/edit"},
	{http.MethodGet, "/explorer/ooxml/docx"},
	{http.MethodPost, "/explorer/ooxml/docx/edit"},
	{http.MethodGet, "/explorer/ooxml/pptx"},
	{http.MethodPost, "/explorer/ooxml/pptx/edit"},
	{http.MethodGet, "/explorer/tools/hash"},
	{http.MethodPost, "/explorer/tools/split"},
	{http.MethodPost, "/explorer/tools/join"},
	{http.MethodGet, "/explorer/tools/eml"},
	{http.MethodPost, "/explorer/tools/eml/save-attachment"},
	{http.MethodGet, "/explorer/tools/image-meta"},
	{http.MethodPost, "/explorer/tools/strip-meta"},
	{http.MethodPost, "/explorer/tools/diff"},
	{http.MethodPost, "/explorer/tools/batch-rename/preview"},
	{http.MethodPost, "/explorer/tools/batch-rename/apply"},
	{http.MethodPost, "/explorer/tools/batch-rename/undo"},
	{http.MethodGet, "/explorer/tools/duplicates"},
	{http.MethodGet, "/explorer/tags"},
	{http.MethodGet, "/explorer/pdf/inspect"},
	{http.MethodPost, "/explorer/pdf/rotate"},
	{http.MethodPost, "/explorer/pdf/split"},
	{http.MethodPost, "/explorer/pdf/merge"},
	{http.MethodGet, "/explorer/audio/meta"},
	{http.MethodGet, "/explorer/ebook/epub"},
	{http.MethodGet, "/explorer/ebook/cbz"},
	{http.MethodGet, "/explorer/ebook/cbz/page"},
	{http.MethodGet, "/explorer/docs/odt"},
	{http.MethodGet, "/explorer/docs/odp"},
	{http.MethodGet, "/explorer/docs/rtf"},
	{http.MethodGet, "/explorer/docs/legacy"},
	{http.MethodGet, "/explorer/docs/office-capabilities"},
	{http.MethodGet, "/explorer/docs/office-pdf"},
	{http.MethodGet, "/explorer/builder/list"},
	{http.MethodPost, "/explorer/builder/save"},
	{http.MethodPost, "/explorer/builder/export-html"},
	{http.MethodGet, "/share/scan"},
	{http.MethodPost, "/share/create"},
	{http.MethodGet, "/share/list"},
	{http.MethodPost, "/share/presenter"},
	{http.MethodPost, "/share/kick"},
	{http.MethodPost, "/share/close"},
	{http.MethodPost, "/share/close-all"},
	{http.MethodGet, "/share/history"},
	{http.MethodPost, "/share/history/restore"},
	{http.MethodPost, "/share/tunnel/start"},
	{http.MethodPost, "/share/tunnel/stop"},
	{http.MethodGet, "/share/tunnel/status"},
	{http.MethodGet, "/share/live/state"},
	{http.MethodGet, "/share/live/poll"},
	{http.MethodPost, "/share/laser"},
	{http.MethodPost, "/share/remote/token"},
	{http.MethodGet, "/share/remote/qr"},
	{http.MethodPost, "/share/remote/revoke"},
	{http.MethodPost, "/share/watchparty"},
	{http.MethodGet, "/share/inbox/list"},
	{http.MethodPost, "/share/inbox/approve"},
	{http.MethodPost, "/share/inbox/reject"},
	{http.MethodGet, "/share/polls"},
	{http.MethodPost, "/share/polls/create"},
	{http.MethodPost, "/share/polls/close"},
	{http.MethodPost, "/yjs/update"},
	{http.MethodGet, "/yjs/updates"},
	{http.MethodGet, "/yjs/docs"},
	{http.MethodPost, "/share/yjs/update"},
	{http.MethodGet, "/share/yjs/updates"},
	{http.MethodGet, "/share/yjs/docs"},
	{http.MethodGet, "/sites/users"},
	{http.MethodPost, "/sites/users/add"},
	{http.MethodPost, "/sites/users/role"},
	{http.MethodPost, "/sites/users/password"},
	{http.MethodPost, "/sites/users/revoke"},
	{http.MethodPost, "/sites/users/delete"},
	{http.MethodPost, "/sites/users/totp/enable"},
	{http.MethodPost, "/sites/users/totp/disable"},
	{http.MethodPost, "/sites/users/totp/verify"},
	{http.MethodGet, "/sites/users/audit"},
	{http.MethodGet, "/share/sites/users"},
	{http.MethodPost, "/share/sites/users/add"},
	{http.MethodPost, "/share/sites/users/role"},
	{http.MethodPost, "/share/sites/users/password"},
	{http.MethodPost, "/share/sites/users/revoke"},
	{http.MethodPost, "/share/sites/users/delete"},
	{http.MethodPost, "/share/sites/users/totp/enable"},
	{http.MethodPost, "/share/sites/users/totp/disable"},
	{http.MethodPost, "/share/sites/users/totp/verify"},
	{http.MethodGet, "/share/sites/users/audit"},
	{http.MethodGet, "/packs/catalog"},
	{http.MethodPost, "/packs/toggle"},
	{http.MethodPost, "/packs/import-zip"},
	{http.MethodPost, "/packs/install"},
	{http.MethodPost, "/packs/rollback"},
	{http.MethodPost, "/packs/uninstall"},
	{http.MethodGet, "/packs/serve/ocr-studio/tesseract.min.js"},
	{http.MethodGet, "/packs/ffmpeg/status"},
	{http.MethodPost, "/packs/ffmpeg/run"},
	{http.MethodGet, "/qr"},
}

func TestDaemonAll56ExplorerShareEndpointsRejectWithoutToken(t *testing.T) {
	if len(allExplorerShareEndpoints) != 115 {
		t.Fatalf("esperaba 115 endpoints en la tabla, hay %d", len(allExplorerShareEndpoints))
	}
	d := &Daemon{token: "secreto-valido-12345"}
	h := d.api()

	for _, ep := range allExplorerShareEndpoints {
		t.Run("sin_token_"+ep.path, func(t *testing.T) {
			req := httptest.NewRequest(ep.method, "http://127.0.0.1:43210"+ep.path, strings.NewReader("{}"))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("%s %s sin token devolvió %d, esperaba 401", ep.method, ep.path, rec.Code)
			}
		})
		t.Run("token_invalido_"+ep.path, func(t *testing.T) {
			req := httptest.NewRequest(ep.method, "http://127.0.0.1:43210"+ep.path, strings.NewReader("{}"))
			req.Header.Set("X-Click2Site-Token", "token-erroneo")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("%s %s con token erróneo devolvió %d, esperaba 401", ep.method, ep.path, rec.Code)
			}
		})
	}
}

func TestDaemonBlocksForeignOriginAndHostOnWrites(t *testing.T) {
	d := &Daemon{token: "tok-local-seguro"}
	h := d.api()

	writePaths := []string{
		"/explorer/save",
		"/explorer/mkdir",
		"/explorer/trash",
		"/explorer/rename",
		"/explorer/tools/batch-rename/preview",
		"/explorer/tools/batch-rename/apply",
		"/explorer/tools/batch-rename/undo",
		"/explorer/tags",
		"/share/create",
		"/share/tunnel/start",
		"/share/laser",
		"/share/remote/token",
		"/share/watchparty",
		"/share/inbox/approve",
		"/share/polls/create",
		"/yjs/update",
		"/sites/users/add",
		"/sites/users/totp/enable",
		"/packs/toggle",
		"/packs/install",
		"/packs/import-zip",
		"/packs/rollback",
		"/packs/uninstall",
		"/packs/ffmpeg/run",
		"/publish",
	}
	badOrigins := []string{
		"https://evil.example",
		"http://atacante.local:8080",
		"null",
		"javascript://127.0.0.1",
		"file://",
	}
	for _, p := range writePaths {
		for _, orig := range badOrigins {
			req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:43210"+p, strings.NewReader("{}"))
			req.Header.Set("X-Click2Site-Token", d.token)
			req.Header.Set("Origin", orig)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("POST %s con Origin=%q devolvió %d, esperaba 403", p, orig, rec.Code)
			}
		}
	}

	badHosts := []string{"evil.example:43210", "192.168.1.99:43210", "0.0.0.0:43210", "127.0.0.1.evil.test:80"}
	for _, host := range badHosts {
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:43210/explorer/save", strings.NewReader("{}"))
		req.Host = host
		req.Header.Set("X-Click2Site-Token", d.token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("POST /explorer/save con Host=%q devolvió %d, esperaba 403", host, rec.Code)
		}
	}

	// Un Origin loopback válido con token válido sí pasa la barrera de seguridad.
	reqOK := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:43210/health", nil)
	reqOK.Header.Set("X-Click2Site-Token", d.token)
	reqOK.Header.Set("Origin", "http://127.0.0.1:51234")
	recOK := httptest.NewRecorder()
	h.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK || recOK.Header().Get("Access-Control-Allow-Origin") != "http://127.0.0.1:51234" {
		t.Fatalf("GET /health con Origin loopback válido devolvió %d (ACAO=%q)", recOK.Code, recOK.Header().Get("Access-Control-Allow-Origin"))
	}

	// Preflight OPTIONS entre puertos loopback (reconexión Android WebView) devuelve 204;
	// desde un origen externo sigue bloqueado con 403.
	reqOptOK := httptest.NewRequest(http.MethodOptions, "http://127.0.0.1:43210/explorer/list", nil)
	reqOptOK.Header.Set("Origin", "http://127.0.0.1:51234")
	recOptOK := httptest.NewRecorder()
	h.ServeHTTP(recOptOK, reqOptOK)
	if recOptOK.Code != http.StatusNoContent {
		t.Fatalf("OPTIONS loopback devolvió %d, esperaba 204", recOptOK.Code)
	}
	reqOptBad := httptest.NewRequest(http.MethodOptions, "http://127.0.0.1:43210/explorer/list", nil)
	reqOptBad.Header.Set("Origin", "https://evil.example")
	recOptBad := httptest.NewRecorder()
	h.ServeHTTP(recOptBad, reqOptBad)
	if recOptBad.Code != http.StatusForbidden {
		t.Fatalf("OPTIONS origen ajeno devolvió %d, esperaba 403", recOptBad.Code)
	}
}

func TestDaemonExplorerFileThumbnailDownscalesImage(t *testing.T) {
	dir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 800, 600))
	for y := 0; y < 600; y++ {
		for x := 0; x < 800; x++ {
			img.Set(x, y, color.RGBA{R: 30, G: 140, B: 220, A: 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "foto.png"), pngBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	d := &Daemon{token: "tok-thumb", stateDir: t.TempDir()}
	h := d.api()

	u := "http://127.0.0.1:43210/explorer/file?root=" + url.QueryEscape(dir) + "&path=foto.png&thumb=1"
	req := httptest.NewRequest(http.MethodGet, u, nil)
	req.Header.Set("X-Fischglas-Token", d.token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("GET thumb=1 code=%d ct=%q", rec.Code, rec.Header().Get("Content-Type"))
	}
	decoded, err := jpeg.Decode(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("miniatura JPEG inválida: %v", err)
	}
	b := decoded.Bounds()
	if b.Dx() > thumbMaxEdge || b.Dy() > thumbMaxEdge || b.Dx() != 160 || b.Dy() != 120 {
		t.Fatalf("dimensiones inesperadas de miniatura: %dx%d (esperaba 160x120)", b.Dx(), b.Dy())
	}
}

func TestDaemonOptionalPacksEndpointsRequireTokenAndServeVerifiedOnly(t *testing.T) {
	stateDir := t.TempDir()
	d := &Daemon{token: "tok-packs-fischglas", stateDir: stateDir}
	h := d.api()

	// 1. Sin token ambos endpoints rechazan con 401.
	for _, p := range []string{"/explorer/packs", "/explorer/packs/file?id=ocr-studio&path=tesseract.min.js"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:43210"+p, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("GET %s sin token dio %d, esperaba 401", p, rec.Code)
		}
	}

	// 2. Con X-Fischglas-Token devuelve los 8 paquetes pesados oficiales en orden.
	reqList := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:43210/explorer/packs", nil)
	reqList.Header.Set("X-Fischglas-Token", d.token)
	recList := httptest.NewRecorder()
	h.ServeHTTP(recList, reqList)
	if recList.Code != http.StatusOK {
		t.Fatalf("GET /explorer/packs dio %d (%s)", recList.Code, recList.Body.String())
	}
	var listed struct {
		Packs []packs.PackStatus `json:"packs"`
	}
	if err := json.Unmarshal(recList.Body.Bytes(), &listed); err != nil || len(listed.Packs) != 8 {
		t.Fatalf("respuesta /explorer/packs inesperada: err=%v len=%d", err, len(listed.Packs))
	}

	// 3. Instalar un paquete ocr-studio verificado localmente con SHA-256 y comprobar que se sirve con nosniff.
	spec := listed.Packs[0].OfficialPackSpec
	packDir := packs.PackDirPath(stateDir, spec)
	if err := os.MkdirAll(packDir, 0o755); err != nil {
		t.Fatal(err)
	}
	jsBody := []byte("export const ocrSmoke = '5.1.1';\n")
	if err := os.WriteFile(filepath.Join(packDir, spec.EntryFile), jsBody, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(jsBody)
	manifestRaw, _ := json.Marshal(packs.Manifest{
		ID:          spec.ID,
		Version:     spec.PinnedVersion,
		License:     spec.License,
		Attribution: spec.Attribution,
		Optional:    true,
		Files:       []packs.FileDigest{{Path: spec.EntryFile, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(jsBody))}},
	})
	_ = os.WriteFile(filepath.Join(packDir, "manifest.json"), manifestRaw, 0o644)

	reqFile := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:43210/explorer/packs/file?id=ocr-studio&path=tesseract.min.js", nil)
	reqFile.Header.Set("X-Fischglas-Token", d.token)
	recFile := httptest.NewRecorder()
	h.ServeHTTP(recFile, reqFile)
	if recFile.Code != http.StatusOK || recFile.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(recFile.Body.String(), "ocrSmoke") {
		t.Fatalf("GET /explorer/packs/file verificado falló: code=%d hdr=%q body=%q", recFile.Code, recFile.Header().Get("X-Content-Type-Options"), recFile.Body.String())
	}

	// 4. Si se altera el archivo en disco, el demonio bloquea inmediatamente con 403.
	_ = os.WriteFile(filepath.Join(packDir, spec.EntryFile), []byte("alterado"), 0o644)
	recTamper := httptest.NewRecorder()
	h.ServeHTTP(recTamper, reqFile)
	if recTamper.Code != http.StatusForbidden {
		t.Fatalf("GET /explorer/packs/file alterado debía devolver 403, obtuve %d", recTamper.Code)
	}
}
