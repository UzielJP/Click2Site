package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"click2site-ui/bridge"
)

func TestExplorerAndShareProxyRespectsAuthAndLoopback(t *testing.T) {
	// Simular el servidor HTTP del demonio en 127.0.0.1 con token.
	const daemonTok = "daemon-test-token-123"
	fakeDaemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Click2Site-Token") != daemonTok {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/explorer/list":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"total":1,"entries":[{"name":"foto.png","relPath":"foto.png"}]}`))
		case "/explorer/file":
			w.Header().Set("Content-Security-Policy", "sandbox")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<h1>aislado</h1>"))
		case "/qr":
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write([]byte("<svg></svg>"))
		case "/explorer/ebook/cbz/page":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("PNGDATA"))
		case "/explorer/docs/office-capabilities":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"available":true,"engine":"libreoffice"}`))
		case "/explorer/docs/office-pdf":
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write([]byte("%PDF-1.4"))
		case "/packs/catalog":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"packs":[{"id":"ocr-studio","bundled":true,"enabled":false}],"ffmpeg":{"available":false}}`))
		case "/packs/toggle":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true,"pack":{"id":"ocr-studio","bundled":true,"enabled":true},"packs":[{"id":"ocr-studio","bundled":true,"enabled":true}]}`))
		case "/packs/serve/disabled-pack/a.js":
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"code":"pack_disabled","error":"paquete desactivado"}`))
		case "/packs/serve/media-studio/ffmpeg.mjs":
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'wasm-unsafe-eval' blob:")
			w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
			w.Header().Set("Cross-Origin-Embedder-Policy", "require-corp")
			w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			_, _ = w.Write([]byte("export const mediaPack = true;"))
		case "/packs/serve/office-wasm/host.html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'wasm-unsafe-eval' blob:")
			w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
			w.Header().Set("Cross-Origin-Embedder-Policy", "require-corp")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			_, _ = w.Write([]byte("<!doctype html><title>Office</title>"))
		case "/packs/serve/office-wasm/soffice.wasm":
			w.Header().Set("Content-Type", "application/wasm")
			w.Header().Set("Content-Encoding", "br")
			w.Header().Set("Vary", "Accept-Encoding")
			w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
			w.Header().Set("Cross-Origin-Embedder-Policy", "require-corp")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			_, _ = w.Write([]byte("BR_WASM"))
		case "/packs/serve/office-wasm/soffice.data":
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Encoding", "br")
			_, _ = w.Write([]byte("BR_DATA"))
		case "/packs/serve/ocr-studio/lang-data/spa.traineddata.gz":
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write([]byte("GZ_DATA"))
		case "/packs/serve/web-studio/grapes.min.css":
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
			_, _ = w.Write([]byte("body{}"))
		case "/packs/serve/code-studio/meta.json":
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_, _ = w.Write([]byte(`{"ok":true}`))
		case "/packs/serve/diagram-studio/icon.svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write([]byte("<svg/>"))
		case "/packs/serve/audio-studio/wavesurfer.min.js":
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
			_, _ = w.Write([]byte("window.WaveSurfer={};"))
		case "/explorer/tools/batch-rename/preview":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"items":[],"canApply":false}`))
		case "/explorer/tags":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"allTags":[],"favoritesCount":0}`))
		case "/share/live/state":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"live":{"seq":1}}`))
		case "/yjs/updates":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"doc":"d1","lastSeq":3,"updates":[]}`))
		case "/sites/users":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"users":[]}`))
		case "/sites/users/totp/enable":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer fakeDaemon.Close()

	u, _ := url.Parse(fakeDaemon.URL)
	port, _ := strconv.Atoi(u.Port())
	stateDir := t.TempDir()
	infoBytes, _ := json.Marshal(bridge.DaemonInfo{PID: os.Getpid(), Port: port, Token: daemonTok})
	if err := os.WriteFile(filepath.Join(stateDir, "daemon.json"), infoBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	srv, err := NewServer(&bridge.Client{StateDir: stateDir, HTTPClient: fakeDaemon.Client()})
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()

	// 0. / expone COOP/COEP/CORP para window.crossOriginIsolated === true (SharedArrayBuffer en office-wasm).
	recRoot := httptest.NewRecorder()
	h.ServeHTTP(recRoot, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/", nil))
	if recRoot.Code != http.StatusOK ||
		recRoot.Header().Get("Cross-Origin-Opener-Policy") != "same-origin" ||
		recRoot.Header().Get("Cross-Origin-Embedder-Policy") != "credentialless" ||
		recRoot.Header().Get("Cross-Origin-Resource-Policy") != "same-origin" {
		t.Fatalf("/ debe exponer COOP/COEP/CORP: code=%d coop=%q coep=%q corp=%q",
			recRoot.Code,
			recRoot.Header().Get("Cross-Origin-Opener-Policy"),
			recRoot.Header().Get("Cross-Origin-Embedder-Policy"),
			recRoot.Header().Get("Cross-Origin-Resource-Policy"))
	}

	// 1. /api/explorer/list sin token UI -> 401.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/explorer/list?root=/tmp", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("sin token esperaba 401, obtuve %d", rec.Code)
	}

	// 2. /api/explorer/list con token UI -> 200 reenviado al demonio.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/explorer/list?root=/tmp", nil)
	req.Header.Set("X-UI-Token", srv.Token())
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "foto.png") {
		t.Fatalf("proxy list falló: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// 3. /explorer-file conserva CSP: sandbox y exige token UI.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1/explorer-file?root=/tmp&path=x.html", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("/explorer-file sin token debía dar 401, obtuve %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1/explorer-file?root=/tmp&path=x.html&t="+srv.Token(), nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Security-Policy") != "sandbox" {
		t.Fatalf("/explorer-file falló: code=%d csp=%q", rec.Code, rec.Header().Get("Content-Security-Policy"))
	}

	// 4. /qr-image con token UI -> SVG.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1/qr-image?text=hola&t="+srv.Token(), nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<svg>") {
		t.Fatalf("/qr-image falló: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// 5. /explorer-cbz-page exige token UI y reenvía la imagen de página.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1/explorer-cbz-page?root=/tmp&path=c.cbz&page=0", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("/explorer-cbz-page sin token debía dar 401, obtuve %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1/explorer-cbz-page?root=/tmp&path=c.cbz&page=0&t="+srv.Token(), nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "PNGDATA" {
		t.Fatalf("/explorer-cbz-page falló: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// 5b. /api/explorer/docs/office-capabilities y /explorer-office-pdf exigen token UI y reenvían al demonio.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/explorer/docs/office-capabilities", nil)
	req.Header.Set("X-UI-Token", srv.Token())
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"available":true`) {
		t.Fatalf("office-capabilities falló: code=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1/explorer-office-pdf?root=/tmp&path=f.pub", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("/explorer-office-pdf sin token debía dar 401, obtuve %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1/explorer-office-pdf?root=/tmp&path=f.pub&t="+srv.Token(), nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "%PDF-1.4" {
		t.Fatalf("/explorer-office-pdf falló: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// 5c. /api/packs/*, /packs-serve/*, /api/explorer/tools/*, /api/explorer/tags, /api/share/*, /api/yjs/*, /api/sites/users*
	// preservan cabeceras de seguridad (CSP, COOP/COEP, nosniff) y exigen token UI.
	for _, p := range []string{
		"/api/packs/catalog",
		"/api/packs/serve/media-studio/ffmpeg.mjs",
		"/api/explorer/tags",
		"/api/share/live/state?roomId=r1",
		"/api/yjs/updates?doc=d1&since=0",
		"/api/sites/users?site=demo",
	} {
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1"+p, nil)
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("GET %s sin token debía dar 401, obtuve %d", p, rec.Code)
		}
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1"+p, nil)
		req.Header.Set("X-UI-Token", srv.Token())
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s con token falló: code=%d body=%s", p, rec.Code, rec.Body.String())
		}
		if strings.HasPrefix(p, "/api/packs/serve/") {
			if rec.Header().Get("Cross-Origin-Opener-Policy") != "same-origin" ||
				rec.Header().Get("Cross-Origin-Embedder-Policy") != "require-corp" ||
				!strings.Contains(rec.Header().Get("Content-Security-Policy"), "default-src 'self'") {
				t.Fatalf("cabeceras COOP/COEP/CSP no preservadas en %s: coop=%q coep=%q csp=%q",
					p, rec.Header().Get("Cross-Origin-Opener-Policy"),
					rec.Header().Get("Cross-Origin-Embedder-Policy"),
					rec.Header().Get("Content-Security-Policy"))
			}
		}
	}
	// /packs-serve/ con ?t= preserva COOP/COEP, CSP y emite cookie HttpOnly SameSite=Strict para sub-recursos.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1/packs-serve/office-wasm/host.html?t="+srv.Token(), nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Cross-Origin-Embedder-Policy") != "require-corp" || !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("/packs-serve/ host.html falló: code=%d coep=%q ct=%q", rec.Code, rec.Header().Get("Cross-Origin-Embedder-Policy"), rec.Header().Get("Content-Type"))
	}
	var packCookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == "suiso_pack_tok" {
			packCookie = c
		}
	}
	if packCookie == nil || !packCookie.HttpOnly || packCookie.SameSite != http.SameSiteStrictMode || packCookie.Path != "/packs-serve/" {
		t.Fatalf("cookie /packs-serve/ faltante o insegura: %+v", packCookie)
	}

	// Sub-recursos (.wasm/.data con Brotli, .js, .mjs, .css, .gz, .json, .svg) autentican con cookie same-origin y preservan Content-Type + Content-Encoding.
	for _, tc := range []struct {
		path   string
		wantCT string
		wantCE string
	}{
		{"/packs-serve/office-wasm/soffice.wasm", "application/wasm", "br"},
		{"/packs-serve/office-wasm/soffice.data", "application/octet-stream", "br"},
		{"/packs-serve/ocr-studio/lang-data/spa.traineddata.gz", "application/octet-stream", ""},
		{"/packs-serve/media-studio/ffmpeg.mjs", "application/javascript; charset=utf-8", ""},
		{"/packs-serve/audio-studio/wavesurfer.min.js", "application/javascript; charset=utf-8", ""},
		{"/packs-serve/web-studio/grapes.min.css", "text/css; charset=utf-8", ""},
		{"/packs-serve/code-studio/meta.json", "application/json; charset=utf-8", ""},
		{"/packs-serve/diagram-studio/icon.svg", "image/svg+xml", ""},
	} {
		recSub := httptest.NewRecorder()
		reqSub := httptest.NewRequest(http.MethodGet, "http://127.0.0.1"+tc.path, nil)
		reqSub.AddCookie(packCookie)
		reqSub.Header.Set("Sec-Fetch-Site", "same-origin")
		h.ServeHTTP(recSub, reqSub)
		if recSub.Code != http.StatusOK || recSub.Header().Get("Content-Type") != tc.wantCT || recSub.Header().Get("Content-Encoding") != tc.wantCE {
			t.Fatalf("GET %s falló: code=%d ct=%q ce=%q", tc.path, recSub.Code, recSub.Header().Get("Content-Type"), recSub.Header().Get("Content-Encoding"))
		}
	}

	// /packs-serve/ sin token ni cookie -> 401; cookie cross-site -> 403; pack desactivado -> 403 pack_disabled.
	recNoTok := httptest.NewRecorder()
	h.ServeHTTP(recNoTok, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/packs-serve/office-wasm/soffice.wasm", nil))
	if recNoTok.Code != http.StatusUnauthorized {
		t.Fatalf("/packs-serve/ sin token debía dar 401, dio %d", recNoTok.Code)
	}
	recCross := httptest.NewRecorder()
	reqCross := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/packs-serve/office-wasm/soffice.wasm", nil)
	reqCross.AddCookie(packCookie)
	reqCross.Header.Set("Sec-Fetch-Site", "cross-site")
	h.ServeHTTP(recCross, reqCross)
	if recCross.Code != http.StatusForbidden {
		t.Fatalf("/packs-serve/ cookie cross-site debía dar 403, dio %d", recCross.Code)
	}
	recDis := httptest.NewRecorder()
	h.ServeHTTP(recDis, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/packs-serve/disabled-pack/a.js?t="+srv.Token(), nil))
	if recDis.Code != http.StatusForbidden || !strings.Contains(recDis.Body.String(), "pack_disabled") {
		t.Fatalf("/packs-serve/ disabled debía propagar 403 pack_disabled, dio %d: %s", recDis.Code, recDis.Body.String())
	}

	// POST /api/packs/toggle exige token UI y reenvía al demonio.
	recTogNoTok := httptest.NewRecorder()
	h.ServeHTTP(recTogNoTok, httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/packs/toggle", strings.NewReader(`{"id":"ocr-studio","enabled":true}`)))
	if recTogNoTok.Code != http.StatusUnauthorized {
		t.Fatalf("POST /api/packs/toggle sin token debía dar 401, dio %d", recTogNoTok.Code)
	}
	recTog := httptest.NewRecorder()
	reqTog := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/packs/toggle", strings.NewReader(`{"id":"ocr-studio","enabled":true}`))
	reqTog.Header.Set("X-UI-Token", srv.Token())
	h.ServeHTTP(recTog, reqTog)
	if recTog.Code != http.StatusOK || !strings.Contains(recTog.Body.String(), `"enabled":true`) {
		t.Fatalf("POST /api/packs/toggle falló: code=%d body=%s", recTog.Code, recTog.Body.String())
	}

	// POST /api/explorer/tools/batch-rename/preview y /api/sites/users/totp/enable con token UI.
	for _, p := range []string{"/api/explorer/tools/batch-rename/preview", "/api/sites/users/totp/enable"} {
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1"+p, strings.NewReader("{}"))
		req.Header.Set("X-UI-Token", srv.Token())
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST %s con token falló: code=%d body=%s", p, rec.Code, rec.Body.String())
		}
	}

	// 6. Escritura con Origin ajeno o Host ajeno se bloquea con 403 incluso con token UI válido.
	for _, p := range []string{"/api/explorer/save", "/api/share/create", "/api/packs/toggle", "/api/packs/install", "/api/sites/users/totp/enable", "/api/explorer/tools/batch-rename/apply"} {
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1"+p, strings.NewReader("{}"))
		req.Header.Set("X-UI-Token", srv.Token())
		req.Header.Set("Origin", "https://malicious.example")
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("POST %s con Origin ajeno debía dar 403, obtuve %d", p, rec.Code)
		}

		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1"+p, strings.NewReader("{}"))
		req.Host = "evil.example:8080"
		req.Header.Set("X-UI-Token", srv.Token())
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("POST %s con Host ajeno debía dar 403, obtuve %d", p, rec.Code)
		}
	}
}
