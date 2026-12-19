package daemon

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"click2site/internal/packs"
)

func buildSignedZipForDaemonTest(t *testing.T, priv ed25519.PrivateKey, m packs.Manifest, files map[string][]byte) (string, []byte, string) {
	t.Helper()
	m.Files = nil
	for rel, content := range files {
		sum := sha256.Sum256(content)
		m.Files = append(m.Files, packs.FileDigest{
			Path:   rel,
			SHA256: hex.EncodeToString(sum[:]),
			Size:   int64(len(content)),
		})
	}
	_, signedM, err := packs.SignManifest(m, priv)
	if err != nil {
		t.Fatalf("SignManifest: %v", err)
	}
	zipPath := filepath.Join(t.TempDir(), m.ID+"-"+m.Version+".zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	mw, _ := zw.Create("manifest.json")
	_, _ = mw.Write(signedM)
	for rel, content := range files {
		w, _ := zw.Create(rel)
		_, _ = w.Write(content)
	}
	_ = zw.Close()
	_ = f.Close()
	raw, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zsum := sha256.Sum256(raw)
	return zipPath, raw, hex.EncodeToString(zsum[:])
}

func TestDaemonPacksManageAuthOriginHostProtection(t *testing.T) {
	pub, _, err := packs.GenerateSigningKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	d := &Daemon{
		token:    "tok-packs-manage",
		stateDir: t.TempDir(),
		opts:     Options{PacksPublicKey: pub},
	}
	h := d.api()

	routes := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/packs/catalog"},
		{http.MethodPost, "/packs/toggle"},
		{http.MethodPost, "/packs/import-zip"},
		{http.MethodPost, "/packs/install"},
		{http.MethodPost, "/packs/rollback"},
		{http.MethodPost, "/packs/uninstall"},
		{http.MethodGet, "/packs/serve/ocr-studio/tesseract.min.js"},
		{http.MethodGet, "/packs/ffmpeg/status"},
		{http.MethodPost, "/packs/ffmpeg/run"},
	}

	for _, rt := range routes {
		// 1. Sin token -> 401.
		recNoTok := httptest.NewRecorder()
		h.ServeHTTP(recNoTok, httptest.NewRequest(rt.method, "http://127.0.0.1:43210"+rt.path, nil))
		if recNoTok.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s sin token dio %d, esperaba 401", rt.method, rt.path, recNoTok.Code)
		}

		// 2. Origin ajeno (CSRF) -> 403.
		reqBadOrigin := httptest.NewRequest(rt.method, "http://127.0.0.1:43210"+rt.path, nil)
		reqBadOrigin.Header.Set("X-Suiso-Token", d.token)
		reqBadOrigin.Header.Set("Origin", "https://evil.example.com")
		recBadOrigin := httptest.NewRecorder()
		h.ServeHTTP(recBadOrigin, reqBadOrigin)
		if recBadOrigin.Code != http.StatusForbidden {
			t.Fatalf("%s %s con Origin externo dio %d, esperaba 403", rt.method, rt.path, recBadOrigin.Code)
		}

		// 3. Host ajeno (DNS rebinding) -> 403.
		reqBadHost := httptest.NewRequest(rt.method, "http://evil.example.com:43210"+rt.path, nil)
		reqBadHost.Host = "evil.example.com:43210"
		reqBadHost.Header.Set("X-Suiso-Token", d.token)
		recBadHost := httptest.NewRecorder()
		h.ServeHTTP(recBadHost, reqBadHost)
		if recBadHost.Code != http.StatusForbidden {
			t.Fatalf("%s %s con Host externo dio %d, esperaba 403", rt.method, rt.path, recBadHost.Code)
		}
	}
}

func TestDaemonPacksManageFullLifecycleServeAndFFmpegEndpoints(t *testing.T) {
	pub, priv, err := packs.GenerateSigningKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	d := &Daemon{
		token:    "tok-packs-e2e",
		stateDir: t.TempDir(),
		opts:     Options{PacksPublicKey: pub},
	}
	h := d.api()

	doReq := func(method, path string, body []byte, contentType string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://127.0.0.1:43210"+path, bytes.NewReader(body))
		req.Header.Set("X-Suiso-Token", d.token)
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// 1. GET /packs/catalog devuelve los 8 paquetes pesados oficiales.
	recCat := doReq(http.MethodGet, "/packs/catalog", nil, "")
	if recCat.Code != http.StatusOK {
		t.Fatalf("GET /packs/catalog dio %d: %s", recCat.Code, recCat.Body.String())
	}
	var catResp struct {
		Packs        []packs.PackStatus `json:"packs"`
		HasPublicKey bool               `json:"hasPublicKey"`
	}
	if err := json.Unmarshal(recCat.Body.Bytes(), &catResp); err != nil || len(catResp.Packs) != 8 || !catResp.HasPublicKey {
		t.Fatalf("catálogo inesperado: err=%v len=%d hasKey=%v", err, len(catResp.Packs), catResp.HasPublicKey)
	}

	// 2. POST /packs/import-zip (offline via zipPath) instala media-studio v0.12.9.
	v1Zip, _, _ := buildSignedZipForDaemonTest(t, priv, packs.Manifest{
		ID:                        "media-studio",
		Version:                   "0.12.9",
		License:                   "MIT AND LGPL-2.1",
		Attribution:               "ffmpeg.wasm",
		Optional:                  true,
		EntryFile:                 "ffmpeg.min.js",
		MinEngine:                 "1.0.0",
		NeedsCrossOriginIsolation: true,
	}, map[string][]byte{
		"ffmpeg.min.js": []byte("export const mediaVer = '0.12.9';\n"),
	})
	impBody, _ := json.Marshal(map[string]string{"zipPath": v1Zip})
	recImp := doReq(http.MethodPost, "/packs/import-zip", impBody, "application/json")
	if recImp.Code != http.StatusOK {
		t.Fatalf("POST /packs/import-zip v1 dio %d: %s", recImp.Code, recImp.Body.String())
	}

	// 3. POST /packs/install rechaza sin confirm:true y acepta con confirm:true desde índice firmado local.
	_, v2Raw, v2SHA := buildSignedZipForDaemonTest(t, priv, packs.Manifest{
		ID:                        "media-studio",
		Version:                   "0.12.10",
		License:                   "MIT AND LGPL-2.1",
		Attribution:               "ffmpeg.wasm",
		Optional:                  true,
		EntryFile:                 "ffmpeg.min.js",
		MinEngine:                 "1.0.0",
		NeedsCrossOriginIsolation: true,
	}, map[string][]byte{
		"ffmpeg.min.js": []byte("export const mediaVer = '0.12.10';\n"),
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	idxSrv := &httptest.Server{
		Listener: ln,
		Config: &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/packs-index.json":
				_, raw, _ := packs.SignIndex(packs.PacksIndex{
					SchemaVersion: 1,
					GeneratedAt:   "2026-12-19T00:00:00Z",
					Packs: []packs.PackIndexEntry{{
						ID:                        "media-studio",
						Version:                   "0.12.10",
						License:                   "MIT AND LGPL-2.1",
						Attribution:               "ffmpeg.wasm",
						EntryFile:                 "ffmpeg.min.js",
						MinEngine:                 "1.0.0",
						NeedsCrossOriginIsolation: true,
						ArchiveURL:                "/media-0.12.10.zip",
						ArchiveSHA256:             v2SHA,
						ArchiveSize:               int64(len(v2Raw)),
					}},
				}, priv)
				_, _ = w.Write(raw)
			case "/media-0.12.10.zip":
				_, _ = w.Write(v2Raw)
			default:
				http.NotFound(w, r)
			}
		})},
	}
	idxSrv.Start()
	defer idxSrv.Close()

	noConfirmBody, _ := json.Marshal(map[string]any{"id": "media-studio", "indexUrl": idxSrv.URL + "/packs-index.json", "confirm": false})
	recNoConf := doReq(http.MethodPost, "/packs/install", noConfirmBody, "application/json")
	if recNoConf.Code != http.StatusBadRequest || !strings.Contains(recNoConf.Body.String(), "confirm_required") {
		t.Fatalf("POST /packs/install sin confirm debía dar 400 confirm_required, dio %d: %s", recNoConf.Code, recNoConf.Body.String())
	}

	confirmBody, _ := json.Marshal(map[string]any{"id": "media-studio", "indexUrl": idxSrv.URL + "/packs-index.json", "confirm": true})
	recInst := doReq(http.MethodPost, "/packs/install", confirmBody, "application/json")
	if recInst.Code != http.StatusOK {
		t.Fatalf("POST /packs/install con confirm dio %d: %s", recInst.Code, recInst.Body.String())
	}

	// 4. Por defecto los packs están desactivados (0 MB RAM -> 403 pack_disabled) hasta habilitarlos con POST /packs/toggle.
	recDis := doReq(http.MethodGet, "/packs/serve/media-studio/ffmpeg.min.js", nil, "")
	if recDis.Code != http.StatusForbidden || !strings.Contains(recDis.Body.String(), "pack_disabled") {
		t.Fatalf("GET /packs/serve desactivado debía devolver 403 pack_disabled, dio %d: %s", recDis.Code, recDis.Body.String())
	}
	togOn, _ := json.Marshal(map[string]any{"id": "media-studio", "enabled": true})
	recTogOn := doReq(http.MethodPost, "/packs/toggle", togOn, "application/json")
	if recTogOn.Code != http.StatusOK || !strings.Contains(recTogOn.Body.String(), `"enabled":true`) {
		t.Fatalf("POST /packs/toggle on falló: code=%d body=%s", recTogOn.Code, recTogOn.Body.String())
	}

	// GET /packs/serve/media-studio/ffmpeg.min.js entrega v2 con CSP + COOP/COEP + nosniff.
	recServe := doReq(http.MethodGet, "/packs/serve/media-studio/ffmpeg.min.js", nil, "")
	if recServe.Code != http.StatusOK || !strings.Contains(recServe.Body.String(), "0.12.10") {
		t.Fatalf("GET /packs/serve falló: code=%d body=%s", recServe.Code, recServe.Body.String())
	}
	if recServe.Header().Get("Cross-Origin-Opener-Policy") != "same-origin" ||
		recServe.Header().Get("Cross-Origin-Embedder-Policy") != "require-corp" ||
		recServe.Header().Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(recServe.Header().Get("Content-Security-Policy"), "default-src 'self'") {
		t.Fatalf("cabeceras de aislamiento faltantes: coop=%q coep=%q nosniff=%q csp=%q",
			recServe.Header().Get("Cross-Origin-Opener-Policy"),
			recServe.Header().Get("Cross-Origin-Embedder-Policy"),
			recServe.Header().Get("X-Content-Type-Options"),
			recServe.Header().Get("Content-Security-Policy"))
	}

	// Path traversal codificado en /packs/serve/ se bloquea con 403.
	recTrav := doReq(http.MethodGet, "/packs/serve/media-studio/%2e%2e/manifest.json", nil, "")
	if recTrav.Code != http.StatusForbidden {
		t.Fatalf("traversal en /packs/serve/ debía dar 403, dio %d", recTrav.Code)
	}

	// 5. POST /packs/rollback vuelve a 0.12.9 y /packs/serve entrega 0.12.9.
	rbBody, _ := json.Marshal(map[string]string{"id": "media-studio"})
	recRB := doReq(http.MethodPost, "/packs/rollback", rbBody, "application/json")
	if recRB.Code != http.StatusOK {
		t.Fatalf("POST /packs/rollback dio %d: %s", recRB.Code, recRB.Body.String())
	}
	recServeRB := doReq(http.MethodGet, "/packs/serve/media-studio/ffmpeg.min.js", nil, "")
	if recServeRB.Code != http.StatusOK || !strings.Contains(recServeRB.Body.String(), "0.12.9") {
		t.Fatalf("tras rollback esperaba 0.12.9, dio %d: %s", recServeRB.Code, recServeRB.Body.String())
	}

	// 6. POST /packs/import-zip también acepta subida binaria application/zip directamente desde el navegador.
	_, ocrRaw, _ := buildSignedZipForDaemonTest(t, priv, packs.Manifest{
		ID:          "ocr-studio",
		Version:     "5.1.1",
		License:     "Apache-2.0",
		Attribution: "Tesseract.js",
		Optional:    true,
		EntryFile:   "tesseract.min.js",
	}, map[string][]byte{
		"tesseract.min.js": []byte("export const ocr = '5.1.1';\n"),
	})
	recUpload := doReq(http.MethodPost, "/packs/import-zip", ocrRaw, "application/zip")
	if recUpload.Code != http.StatusOK {
		t.Fatalf("POST /packs/import-zip binario dio %d: %s", recUpload.Code, recUpload.Body.String())
	}

	// 7. POST /packs/uninstall desinstala media-studio limpiamente.
	recUn := doReq(http.MethodPost, "/packs/uninstall", rbBody, "application/json")
	if recUn.Code != http.StatusOK {
		t.Fatalf("POST /packs/uninstall dio %d: %s", recUn.Code, recUn.Body.String())
	}
	recGone := doReq(http.MethodGet, "/packs/serve/media-studio/ffmpeg.min.js", nil, "")
	if recGone.Code != http.StatusNotFound {
		t.Fatalf("tras uninstall esperaba 404, dio %d", recGone.Code)
	}

	// 8. GET /packs/ffmpeg/status devuelve JSON válido y POST /packs/ffmpeg/run rechaza traversal/parámetros inválidos.
	recFF := doReq(http.MethodGet, "/packs/ffmpeg/status", nil, "")
	if recFF.Code != http.StatusOK {
		t.Fatalf("GET /packs/ffmpeg/status dio %d: %s", recFF.Code, recFF.Body.String())
	}
	workRoot := t.TempDir()
	_ = os.WriteFile(filepath.Join(workRoot, "video.mp4"), []byte("dummy"), 0o644)
	badFFBody, _ := json.Marshal(map[string]any{
		"root":      workRoot,
		"operation": "trim",
		"inputRel":  "../escape.mp4",
		"startTime": "00:00:01",
	})
	recBadFF := doReq(http.MethodPost, "/packs/ffmpeg/run", badFFBody, "application/json")
	if recBadFF.Code != http.StatusForbidden {
		t.Fatalf("POST /packs/ffmpeg/run traversal debía dar 403, dio %d: %s", recBadFF.Code, recBadFF.Body.String())
	}
	overwriteFFBody, _ := json.Marshal(map[string]any{
		"root":      workRoot,
		"operation": "trim",
		"inputRel":  "video.mp4",
		"outputRel": "video.mp4",
		"startTime": "00:00:01",
	})
	recOverFF := doReq(http.MethodPost, "/packs/ffmpeg/run", overwriteFFBody, "application/json")
	if recOverFF.Code != http.StatusConflict {
		t.Fatalf("POST /packs/ffmpeg/run sobrescritura debía dar 409, dio %d: %s", recOverFF.Code, recOverFF.Body.String())
	}
}

func TestDaemonFactoryBundledPacksToggleQueryCookieAndBrotli(t *testing.T) {
	pub, priv, err := packs.GenerateSigningKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	bundledDir := filepath.Join(t.TempDir(), "packs")
	packDir := filepath.Join(bundledDir, "office-wasm@1.1.0")
	if err := os.MkdirAll(packDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bundledDir, "factory-pubkey.txt"), []byte(hex.EncodeToString(pub)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{
		"host.html":       []byte("<!doctype html><title>Office WASM</title>"),
		"soffice.wasm.br": []byte("BROTLI_SOFFICE_WASM"),
	}
	var digests []packs.FileDigest
	for rel, data := range files {
		if err := os.WriteFile(filepath.Join(packDir, rel), data, 0o644); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		digests = append(digests, packs.FileDigest{Path: rel, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data))})
	}
	_, signedM, err := packs.SignManifest(packs.Manifest{
		ID:                        "office-wasm",
		Version:                   "1.1.0",
		License:                   "MPL-2.0",
		Attribution:               "zetajs / LibreOffice WASM",
		Optional:                  true,
		EntryFile:                 "host.html",
		MinEngine:                 "1.0.0",
		NeedsCrossOriginIsolation: true,
		Files:                     digests,
	}, priv)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packDir, "manifest.json"), signedM, 0o644); err != nil {
		t.Fatal(err)
	}

	// Sin PacksPublicKey explícito: debe cargar factory-pubkey.txt de PacksBundledDir.
	d := &Daemon{
		token:    "tok-bundled-factory",
		stateDir: t.TempDir(),
		opts:     Options{PacksBundledDir: bundledDir},
	}
	h := d.api()

	// 1. GET /packs/catalog muestra office-wasm bundled=true, installed=true, verified=true, enabled=false.
	reqCat := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:43210/packs/catalog", nil)
	reqCat.Header.Set("X-Suiso-Token", d.token)
	recCat := httptest.NewRecorder()
	h.ServeHTTP(recCat, reqCat)
	if recCat.Code != http.StatusOK {
		t.Fatalf("GET /packs/catalog dio %d: %s", recCat.Code, recCat.Body.String())
	}
	var cat struct {
		Packs        []packs.PackStatus `json:"packs"`
		HasPublicKey bool               `json:"hasPublicKey"`
	}
	if err := json.Unmarshal(recCat.Body.Bytes(), &cat); err != nil || !cat.HasPublicKey {
		t.Fatalf("catálogo bundled inesperado: err=%v hasKey=%v", err, cat.HasPublicKey)
	}
	foundOffice := false
	for _, st := range cat.Packs {
		if st.ID == "office-wasm" {
			foundOffice = true
			if !st.Bundled || !st.Installed || !st.Verified || st.Enabled {
				t.Fatalf("estado inicial office-wasm inesperado: %+v", st)
			}
		}
	}
	if !foundOffice {
		t.Fatal("falta office-wasm en catálogo")
	}

	// 2. Habilitar con POST /packs/toggle.
	togOn, _ := json.Marshal(map[string]any{"id": "office-wasm", "enabled": true})
	reqOn := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:43210/packs/toggle", bytes.NewReader(togOn))
	reqOn.Header.Set("X-Suiso-Token", d.token)
	recOn := httptest.NewRecorder()
	h.ServeHTTP(recOn, reqOn)
	if recOn.Code != http.StatusOK {
		t.Fatalf("POST /packs/toggle dio %d: %s", recOn.Code, recOn.Body.String())
	}

	// 3. GET /packs/serve/office-wasm/host.html?t=<token> setea cookie HttpOnly SameSite=Strict.
	reqHost := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:43210/packs/serve/office-wasm/host.html?t="+d.token, nil)
	recHost := httptest.NewRecorder()
	h.ServeHTTP(recHost, reqHost)
	if recHost.Code != http.StatusOK || !strings.Contains(recHost.Body.String(), "Office WASM") {
		t.Fatalf("GET host.html?t= falló: code=%d body=%s", recHost.Code, recHost.Body.String())
	}
	cookies := recHost.Result().Cookies()
	var packCookie *http.Cookie
	for _, c := range cookies {
		if c.Name == "suiso_pack_tok" {
			packCookie = c
		}
	}
	if packCookie == nil || !packCookie.HttpOnly || packCookie.SameSite != http.SameSiteStrictMode || packCookie.Path != "/packs/serve/" {
		t.Fatalf("cookie suiso_pack_tok faltante o insegura: %+v", packCookie)
	}

	// 4. Sub-recurso hermano (soffice.wasm -> soffice.wasm.br) autentica por cookie y preserva Brotli + COOP/COEP.
	reqWasm := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:43210/packs/serve/office-wasm/soffice.wasm", nil)
	reqWasm.AddCookie(packCookie)
	reqWasm.Header.Set("Sec-Fetch-Site", "same-origin")
	recWasm := httptest.NewRecorder()
	h.ServeHTTP(recWasm, reqWasm)
	if recWasm.Code != http.StatusOK || recWasm.Header().Get("Content-Encoding") != "br" || recWasm.Header().Get("Content-Type") != "application/wasm" || recWasm.Header().Get("Cross-Origin-Embedder-Policy") != "require-corp" {
		t.Fatalf("sub-recurso .br con cookie falló: code=%d ce=%q ct=%q coep=%q", recWasm.Code, recWasm.Header().Get("Content-Encoding"), recWasm.Header().Get("Content-Type"), recWasm.Header().Get("Cross-Origin-Embedder-Policy"))
	}

	// Cookie con Sec-Fetch-Site: cross-site se bloquea con 403.
	reqCross := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:43210/packs/serve/office-wasm/soffice.wasm", nil)
	reqCross.AddCookie(packCookie)
	reqCross.Header.Set("Sec-Fetch-Site", "cross-site")
	recCross := httptest.NewRecorder()
	h.ServeHTTP(recCross, reqCross)
	if recCross.Code != http.StatusForbidden {
		t.Fatalf("cookie cross-site debía dar 403, dio %d", recCross.Code)
	}

	// 5. Deshabilitar y alterar 1 byte -> POST /packs/toggle on devuelve 403 tampered_file.
	togOff, _ := json.Marshal(map[string]any{"id": "office-wasm", "enabled": false})
	reqOff := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:43210/packs/toggle", bytes.NewReader(togOff))
	reqOff.Header.Set("X-Suiso-Token", d.token)
	recOff := httptest.NewRecorder()
	h.ServeHTTP(recOff, reqOff)
	if recOff.Code != http.StatusOK {
		t.Fatalf("POST /packs/toggle off dio %d", recOff.Code)
	}
	if err := os.WriteFile(filepath.Join(packDir, "host.html"), []byte("TAMPERED"), 0o644); err != nil {
		t.Fatal(err)
	}
	reqTamperOn := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:43210/packs/toggle", bytes.NewReader(togOn))
	reqTamperOn.Header.Set("X-Suiso-Token", d.token)
	recTamperOn := httptest.NewRecorder()
	h.ServeHTTP(recTamperOn, reqTamperOn)
	if recTamperOn.Code != http.StatusForbidden || !strings.Contains(recTamperOn.Body.String(), "tampered_file") {
		t.Fatalf("POST /packs/toggle en bundled alterado debía dar 403 tampered_file, dio %d: %s", recTamperOn.Code, recTamperOn.Body.String())
	}
}
