package daemon

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"click2site/internal/explorer"
)

func TestDaemonLibreOfficeEndpointsRequireAuthAndLoopback(t *testing.T) {
	d := &Daemon{token: "tok-lo-secret", stateDir: t.TempDir()}
	h := d.api()

	for _, ep := range []string{"/explorer/docs/office-capabilities", "/explorer/docs/office-pdf?root=/tmp&path=a.doc"} {
		// Sin token -> 401
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:43210"+ep, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("GET %s sin token dio %d, esperaba 401", ep, rec.Code)
		}

		// Token erróneo -> 401
		recBad := httptest.NewRecorder()
		reqBad := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:43210"+ep, nil)
		reqBad.Header.Set("X-Suiso-Token", "invalido")
		h.ServeHTTP(recBad, reqBad)
		if recBad.Code != http.StatusUnauthorized {
			t.Fatalf("GET %s token inválido dio %d, esperaba 401", ep, recBad.Code)
		}

		// Origin ajeno -> 403
		recOrig := httptest.NewRecorder()
		reqOrig := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:43210"+ep, nil)
		reqOrig.Header.Set("X-Suiso-Token", d.token)
		reqOrig.Header.Set("Origin", "https://evil.example")
		h.ServeHTTP(recOrig, reqOrig)
		if recOrig.Code != http.StatusForbidden {
			t.Fatalf("GET %s Origin ajeno dio %d, esperaba 403", ep, recOrig.Code)
		}

		// Host ajeno -> 403
		recHost := httptest.NewRecorder()
		reqHost := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:43210"+ep, nil)
		reqHost.Host = "evil.example:43210"
		reqHost.Header.Set("X-Suiso-Token", d.token)
		h.ServeHTTP(recHost, reqHost)
		if recHost.Code != http.StatusForbidden {
			t.Fatalf("GET %s Host ajeno dio %d, esperaba 403", ep, recHost.Code)
		}
	}
}

func TestDaemonLibreOfficeUnavailableAndConversionFlow(t *testing.T) {
	root := t.TempDir()
	stateDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "folleto.pub"), []byte("pub-content"), 0o644); err != nil {
		t.Fatal(err)
	}
	d := &Daemon{token: "tok-lo-flow", stateDir: stateDir}
	h := d.api()

	// 1. Cuando LibreOffice no está instalado -> capabilities available=false y office-pdf devuelve 503 JSON.
	restoreOff := explorer.SetLibreOfficeHooksForTest(func() string { return "" }, nil)
	reqCap := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:43210/explorer/docs/office-capabilities", nil)
	reqCap.Header.Set("X-Suiso-Token", d.token)
	recCap := httptest.NewRecorder()
	h.ServeHTTP(recCap, reqCap)
	if recCap.Code != http.StatusOK {
		restoreOff()
		t.Fatalf("capabilities dio %d: %s", recCap.Code, recCap.Body.String())
	}
	var caps explorer.LibreOfficeCapabilities
	if err := json.Unmarshal(recCap.Body.Bytes(), &caps); err != nil || caps.Available {
		restoreOff()
		t.Fatalf("esperaba available=false, obtuve err=%v caps=%+v", err, caps)
	}

	pdfURL := "http://127.0.0.1:43210/explorer/docs/office-pdf?root=" + url.QueryEscape(root) + "&path=folleto.pub"
	reqUnavail := httptest.NewRequest(http.MethodGet, pdfURL, nil)
	reqUnavail.Header.Set("X-Suiso-Token", d.token)
	recUnavail := httptest.NewRecorder()
	h.ServeHTTP(recUnavail, reqUnavail)
	restoreOff()
	if recUnavail.Code != http.StatusServiceUnavailable || !strings.Contains(recUnavail.Body.String(), "libreoffice_unavailable") {
		t.Fatalf("sin LibreOffice esperaba 503 JSON, obtuve %d: %s", recUnavail.Code, recUnavail.Body.String())
	}

	// 2. Con LibreOffice disponible: bloquea traversal (403), convierte (miss -> 200 PDF) y cachea (hit -> 200 PDF).
	fakePDF := []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n%%EOF\n")
	restoreOn := explorer.SetLibreOfficeHooksForTest(
		func() string { return "/mock/soffice" },
		func(ctx context.Context, binPath, profileDir, inputFile, outDir string) error {
			return os.WriteFile(filepath.Join(outDir, "input.pdf"), fakePDF, 0o600)
		},
	)
	defer restoreOn()

	// Traversal -> 403
	reqTrav := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:43210/explorer/docs/office-pdf?root="+url.QueryEscape(root)+"&path=../escape.pub", nil)
	reqTrav.Header.Set("X-Suiso-Token", d.token)
	recTrav := httptest.NewRecorder()
	h.ServeHTTP(recTrav, reqTrav)
	if recTrav.Code != http.StatusForbidden {
		t.Fatalf("traversal debía dar 403, obtuve %d", recTrav.Code)
	}

	// Miss -> 200 application/pdf + nosniff + X-Suiso-Office-Cache: miss
	req1 := httptest.NewRequest(http.MethodGet, pdfURL, nil)
	req1.Header.Set("X-Suiso-Token", d.token)
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK ||
		rec1.Header().Get("Content-Type") != "application/pdf" ||
		rec1.Header().Get("X-Content-Type-Options") != "nosniff" ||
		rec1.Header().Get("X-Suiso-Office-Cache") != "miss" ||
		!strings.HasPrefix(rec1.Body.String(), "%PDF-") {
		t.Fatalf("conversión miss inesperada: code=%d ct=%q cache=%q body=%q", rec1.Code, rec1.Header().Get("Content-Type"), rec1.Header().Get("X-Suiso-Office-Cache"), rec1.Body.String())
	}

	// Hit -> 200 + X-Suiso-Office-Cache: hit
	req2 := httptest.NewRequest(http.MethodGet, pdfURL, nil)
	req2.Header.Set("X-Suiso-Token", d.token)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || rec2.Header().Get("X-Suiso-Office-Cache") != "hit" {
		t.Fatalf("conversión hit inesperada: code=%d cache=%q", rec2.Code, rec2.Header().Get("X-Suiso-Office-Cache"))
	}

	// Confirmar que la caché vive bajo <stateDir>/explorer-meta/office-cache/
	cacheEntries, err := os.ReadDir(filepath.Join(stateDir, "explorer-meta", "office-cache"))
	if err != nil || len(cacheEntries) == 0 {
		t.Fatalf("esperaba archivos en <stateDir>/explorer-meta/office-cache, err=%v count=%d", err, len(cacheEntries))
	}
}
