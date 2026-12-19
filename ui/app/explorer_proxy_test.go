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
			_, _ = w.Write([]byte(`{"packs":[{"id":"ocr-studio"}],"ffmpeg":{"available":false}}`))
		case "/packs/serve/media-studio/ffmpeg.mjs":
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'")
			w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
			w.Header().Set("Cross-Origin-Embedder-Policy", "require-corp")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			_, _ = w.Write([]byte("export const mediaPack = true;"))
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
	// /packs-serve/ con ?t= preserva COOP/COEP y CSP.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1/packs-serve/media-studio/ffmpeg.mjs?t="+srv.Token(), nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Cross-Origin-Embedder-Policy") != "require-corp" {
		t.Fatalf("/packs-serve/ falló: code=%d coep=%q", rec.Code, rec.Header().Get("Cross-Origin-Embedder-Policy"))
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
	for _, p := range []string{"/api/explorer/save", "/api/share/create", "/api/packs/install", "/api/sites/users/totp/enable", "/api/explorer/tools/batch-rename/apply"} {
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
