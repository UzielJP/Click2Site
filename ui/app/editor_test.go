package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"prompt2site-ui/bridge"
)

func makeTestEditorServer(t *testing.T) (*Server, string, string) {
	t.Helper()
	t.Setenv("PROMPT2SITE_DIR", t.TempDir())
	srv, err := NewServer(&bridge.Client{StateDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	siteDir := filepath.Join(folder, "site")
	if err := os.MkdirAll(filepath.Join(siteDir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<!doctype html><html><body><h1 id=\"site-title\">Demo</h1></body></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siteDir, "utils.js"), []byte("function applyCustomizations(){}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siteDir, "content.json"), []byte(`{"version":1,"template":"audio-player","title":"Mis demos","description":"5 pistas","theme":"light","items":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siteDir, ".env"), []byte("SECRET=no-debe-servirse"), 0o644); err != nil {
		t.Fatal(err)
	}
	return srv, folder, siteDir
}

func doEditorJSON(t *testing.T, srv *Server, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var rdr *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rdr = bytes.NewReader(raw)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, "http://127.0.0.1:8080"+path, rdr)
	req.Host = "127.0.0.1:8080"
	req.Header.Set("X-UI-Token", srv.Token())
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	return rec
}

func makeSamplePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	var seed uint32 = 1337
	next := func() uint8 {
		seed = seed*1664525 + 1013904223
		return uint8(seed >> 24)
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((x*255/max(1, w) + int(next()%32)) % 256),
				G: uint8((y*255/max(1, h) + int(next()%32)) % 256),
				B: uint8(((x+y)*127/max(1, w+h) + int(next()%32)) % 256),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestEditorLoadSaveRestoreAndPreviewSecurity(t *testing.T) {
	srv, folder, siteDir := makeTestEditorServer(t)

	// 1. Cargar editor
	rec := doEditorJSON(t, srv, http.MethodPost, "/api/editor/load", map[string]any{"folder": folder})
	if rec.Code != http.StatusOK {
		t.Fatalf("load status=%d body=%s", rec.Code, rec.Body.String())
	}
	var loadResp struct {
		SessionID    string              `json:"sessionId"`
		PreviewClean string              `json:"previewClean"`
		SupportsLive bool                `json:"supportsLive"`
		Custom       EditorCustomConfig  `json:"custom"`
		History      []editorHistoryMeta `json:"history"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &loadResp); err != nil {
		t.Fatal(err)
	}
	if loadResp.SessionID == "" || !loadResp.SupportsLive {
		t.Fatalf("load inesperado: %+v", loadResp)
	}
	if len(loadResp.History) != 1 || loadResp.History[0].Summary != "Versión original" {
		t.Fatalf("esperaba 1 versión inicial, obtuvo: %+v", loadResp.History)
	}
	origVersionID := loadResp.History[0].ID

	// 2. Preview local sirve index.html y bloquea dotfiles y traversal
	prevReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080"+loadResp.PreviewClean, nil)
	prevReq.Host = "127.0.0.1:8080"
	prevRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(prevRec, prevReq)
	if prevRec.Code != http.StatusOK || !strings.Contains(prevRec.Body.String(), "Mis demos") && !strings.Contains(prevRec.Body.String(), "Demo") {
		t.Fatalf("preview index falló: %d %s", prevRec.Code, prevRec.Body.String())
	}

	envReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080"+loadResp.PreviewClean+".env", nil)
	envReq.Host = "127.0.0.1:8080"
	envRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(envRec, envReq)
	if envRec.Code == http.StatusOK {
		t.Fatalf("el preview sirvió .env: %d", envRec.Code)
	}

	// 3. Guardar cambios y verificar escritura en custom.json + historial fuera de site/
	updated := loadResp.Custom
	updated.Texts.Title = "Mis demos 2026"
	updated.Style.Theme = "menta"
	updated.Style.Font = "clasica"
	updated.Style.Buttons = "planos"

	saveRec := doEditorJSON(t, srv, http.MethodPost, "/api/editor/save", map[string]any{
		"sessionId": loadResp.SessionID,
		"custom":    updated,
		"summary":   "Cambio de título y tema Menta",
	})
	if saveRec.Code != http.StatusOK {
		t.Fatalf("save status=%d body=%s", saveRec.Code, saveRec.Body.String())
	}
	var saveResp struct {
		OK      bool                `json:"ok"`
		History []editorHistoryMeta `json:"history"`
	}
	if err := json.Unmarshal(saveRec.Body.Bytes(), &saveResp); err != nil {
		t.Fatal(err)
	}
	if !saveResp.OK || len(saveResp.History) < 2 {
		t.Fatalf("save inesperado: %+v", saveResp)
	}
	if _, err := os.Stat(filepath.Join(siteDir, "custom.json")); err != nil {
		t.Fatalf("falta site/custom.json: %v", err)
	}
	// Verificar que content.json sincronizó el título.
	cRaw, _ := os.ReadFile(filepath.Join(siteDir, "content.json"))
	if !strings.Contains(string(cRaw), "Mis demos 2026") {
		t.Fatalf("content.json no sincronizó el título: %s", string(cRaw))
	}

	// 4. Restaurar la versión original
	restRec := doEditorJSON(t, srv, http.MethodPost, "/api/editor/restore", map[string]any{
		"sessionId": loadResp.SessionID,
		"versionId": origVersionID,
	})
	if restRec.Code != http.StatusOK {
		t.Fatalf("restore status=%d body=%s", restRec.Code, restRec.Body.String())
	}
	var restResp struct {
		OK     bool               `json:"ok"`
		Custom EditorCustomConfig `json:"custom"`
	}
	if err := json.Unmarshal(restRec.Body.Bytes(), &restResp); err != nil {
		t.Fatal(err)
	}
	if !restResp.OK || restResp.Custom.Style.Theme != "cielo" || restResp.Custom.Texts.Title != "Mis demos" {
		t.Fatalf("restore no recuperó estado original: %+v", restResp.Custom)
	}
}

func TestEditorUploadAndCompressImage(t *testing.T) {
	srv, folder, siteDir := makeTestEditorServer(t)

	rec := doEditorJSON(t, srv, http.MethodPost, "/api/editor/load", map[string]any{"folder": folder})
	if rec.Code != http.StatusOK {
		t.Fatalf("load: %d %s", rec.Code, rec.Body.String())
	}
	var loadResp struct {
		SessionID string `json:"sessionId"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &loadResp)

	// 1. Subir archivo que NO es imagen debe ser rechazado
	badRec := doEditorJSON(t, srv, http.MethodPost, "/api/editor/upload-image", map[string]any{
		"sessionId":  loadResp.SessionID,
		"filename":   "malo.png",
		"dataBase64": base64.StdEncoding.EncodeToString([]byte("<script>alert(1)</script>")),
	})
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("esperaba 400 para contenido no-imagen, obtuvo %d", badRec.Code)
	}

	// 2. Subir PNG grande (1800x1200) -> guardar solo en site/custom-assets/
	bigPNG := makeSamplePNG(t, 1800, 1200)
	upRec := doEditorJSON(t, srv, http.MethodPost, "/api/editor/upload-image", map[string]any{
		"sessionId":  loadResp.SessionID,
		"filename":   "../Portada Grande!!.png",
		"dataBase64": base64.StdEncoding.EncodeToString(bigPNG),
	})
	if upRec.Code != http.StatusOK {
		t.Fatalf("upload: %d %s", upRec.Code, upRec.Body.String())
	}
	var upResp struct {
		Image editorImageItem `json:"image"`
	}
	if err := json.Unmarshal(upRec.Body.Bytes(), &upResp); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(upResp.Image.Path, "custom-assets/") {
		t.Fatalf("ruta inesperada: %q", upResp.Image.Path)
	}
	// La carpeta original del usuario debe seguir sin ningún archivo nuevo.
	origEntries, _ := os.ReadDir(folder)
	if len(origEntries) != 1 || origEntries[0].Name() != "site" {
		t.Fatalf("upload tocó la carpeta original del usuario: %v", origEntries)
	}

	// 3. Achicar (compress-image) reduce peso y dimensiones sin tocar el original
	cmpRec := doEditorJSON(t, srv, http.MethodPost, "/api/editor/compress-image", map[string]any{
		"sessionId": loadResp.SessionID,
		"imagePath": upResp.Image.Path,
	})
	if cmpRec.Code != http.StatusOK {
		t.Fatalf("compress: %d %s", cmpRec.Code, cmpRec.Body.String())
	}
	var cmpResp struct {
		NewPath string `json:"newPath"`
		OldSize int64  `json:"oldSize"`
		NewSize int64  `json:"newSize"`
	}
	if err := json.Unmarshal(cmpRec.Body.Bytes(), &cmpResp); err != nil {
		t.Fatal(err)
	}
	if cmpResp.NewPath == "" || cmpResp.NewSize >= cmpResp.OldSize {
		t.Fatalf("compress no redujo el tamaño: %+v", cmpResp)
	}
	if _, err := os.Stat(filepath.Join(siteDir, filepath.FromSlash(cmpResp.NewPath))); err != nil {
		t.Fatalf("falta imagen optimizada: %v", err)
	}
}
