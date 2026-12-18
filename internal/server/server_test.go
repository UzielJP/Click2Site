package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// newTestRoot crea una release mínima para los tests.
func newTestRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("index.html", "<h1>hola</h1>")
	write("app.wasm", "\x00asm\x01\x00\x00\x00")
	write("app.js", "console.log('hola')")
	write("style.css", "body{}")
	write("data.json", `{"ok":true}`)
	write("docs/index.html", "<p>docs</p>")
	write("about.html", "<p>about</p>")
	write(".env", "SECRET=1")
	write(".prompt2site.json", `{"spa":true}`)
	write("sub/.hidden.txt", "oculto")
	write("big.bin", strings.Repeat("x", 100))
	write("app.apk", "PK\x03\x04fakeapk")
	return root
}

func newTestServer(t *testing.T, cfg SiteConfig) (*Server, string) {
	t.Helper()
	root := newTestRoot(t)
	s, err := New(Options{Root: root, Addr: "127.0.0.1:0", SiteConfig: cfg})
	if err != nil {
		t.Fatal(err)
	}
	return s, root
}

func do(t *testing.T, h http.Handler, method, target string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func TestIndex(t *testing.T) {
	s, _ := newTestServer(t, SiteConfig{})
	rr := do(t, s.Handler(), "GET", "/", nil)
	if rr.Code != 200 {
		t.Fatalf("GET / = %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "hola") {
		t.Errorf("cuerpo = %q", rr.Body.String())
	}
	if ct := rr.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q", ct)
	}
	if rr.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("falta X-Content-Type-Options: nosniff")
	}
	if rr.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("falta Referrer-Policy: no-referrer")
	}
	if rr.Header().Get("ETag") == "" {
		t.Errorf("falta ETag")
	}
}

func TestTraversal(t *testing.T) {
	s, root := newTestServer(t, SiteConfig{})
	secret := filepath.Join(filepath.Dir(root), "secret.txt")
	if err := os.WriteFile(secret, []byte("secreto"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []string{
		"/../secret.txt",
		"/a/../secret.txt",
		"/%2e%2e/secret.txt",
		"/%2E%2E/secret.txt",
		"/docs/../../secret.txt",
		"/%2e%2e%2fsecret.txt",
	}
	for _, tc := range cases {
		rr := do(t, s.Handler(), "GET", tc, nil)
		if rr.Code != 404 {
			t.Errorf("%s -> %d (esperaba 404)", tc, rr.Code)
		}
	}
}

func TestSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secreto"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "index.html"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlinks no disponibles: %v", err)
	}
	s, err := New(Options{Root: root, Addr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	rr := do(t, s.Handler(), "GET", "/link/secret.txt", nil)
	if rr.Code != 404 {
		t.Fatalf("el symlink escapó de la raíz: %d", rr.Code)
	}
}

func TestDotfiles(t *testing.T) {
	s, _ := newTestServer(t, SiteConfig{})
	for _, tc := range []string{"/.env", "/.prompt2site.json", "/sub/.hidden.txt"} {
		if rr := do(t, s.Handler(), "GET", tc, nil); rr.Code != 404 {
			t.Errorf("%s -> %d (esperaba 404)", tc, rr.Code)
		}
	}
}

func TestMIME(t *testing.T) {
	s, _ := newTestServer(t, SiteConfig{})
	cases := map[string]string{
		"/app.wasm":  "application/wasm",
		"/app.js":    "text/javascript",
		"/style.css": "text/css",
		"/data.json": "application/json",
		"/app.apk":   "application/vnd.android.package-archive",
	}
	for p, want := range cases {
		rr := do(t, s.Handler(), "GET", p, nil)
		ct := rr.Header().Get("Content-Type")
		if p == "/app.js" {
			if !strings.Contains(ct, "text/javascript") && !strings.Contains(ct, "application/javascript") {
				t.Errorf("%s: Content-Type %q no es válido para javascript", p, ct)
			}
			continue
		}
		if !strings.Contains(ct, want) {
			t.Errorf("%s: Content-Type %q no contiene %q", p, ct, want)
		}
	}
}

func TestRange(t *testing.T) {
	root := t.TempDir()
	content := "0123456789abcdefghijklmnopqrstuvwxyz"
	if err := os.WriteFile(filepath.Join(root, "f.txt"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := New(Options{Root: root, Addr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}

	rr := do(t, s.Handler(), "GET", "/f.txt", map[string]string{"Range": "bytes=0-9"})
	if rr.Code != 206 {
		t.Fatalf("Range 0-9 = %d (esperaba 206)", rr.Code)
	}
	if want := fmt.Sprintf("bytes 0-9/%d", len(content)); rr.Header().Get("Content-Range") != want {
		t.Errorf("Content-Range = %q, esperaba %q", rr.Header().Get("Content-Range"), want)
	}
	if rr.Body.String() != content[:10] {
		t.Errorf("cuerpo = %q", rr.Body.String())
	}

	rr = do(t, s.Handler(), "GET", "/f.txt", map[string]string{"Range": "bytes=-5"})
	if rr.Code != 206 || rr.Body.String() != content[len(content)-5:] {
		t.Errorf("Range sufijo = %d %q", rr.Code, rr.Body.String())
	}

	rr = do(t, s.Handler(), "GET", "/f.txt", map[string]string{"Range": "bytes=500-600"})
	if rr.Code != 416 {
		t.Errorf("Range inválido = %d (esperaba 416)", rr.Code)
	}

	rr = do(t, s.Handler(), "GET", "/f.txt", nil)
	if rr.Header().Get("Accept-Ranges") != "bytes" {
		t.Errorf("falta Accept-Ranges: bytes")
	}
}

func TestETag(t *testing.T) {
	s, _ := newTestServer(t, SiteConfig{})
	rr := do(t, s.Handler(), "GET", "/", nil)
	etag := rr.Header().Get("ETag")
	if etag == "" {
		t.Fatal("sin ETag")
	}
	rr = do(t, s.Handler(), "GET", "/", map[string]string{"If-None-Match": etag})
	if rr.Code != 304 {
		t.Fatalf("If-None-Match = %d (esperaba 304)", rr.Code)
	}
	rr = do(t, s.Handler(), "GET", "/", map[string]string{"If-None-Match": `"otro"`})
	if rr.Code != 200 {
		t.Fatalf("If-None-Match distinto = %d (esperaba 200)", rr.Code)
	}
}

func TestSPA(t *testing.T) {
	s, _ := newTestServer(t, SiteConfig{SPA: true})
	rr := do(t, s.Handler(), "GET", "/ruta/que/no/existe", nil)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "hola") {
		t.Fatalf("SPA fallback = %d %q", rr.Code, rr.Body.String())
	}
	s2, _ := newTestServer(t, SiteConfig{})
	rr = do(t, s2.Handler(), "GET", "/ruta/que/no/existe", nil)
	if rr.Code != 404 {
		t.Fatalf("sin SPA = %d (esperaba 404)", rr.Code)
	}
}

func TestCleanURLs(t *testing.T) {
	s, _ := newTestServer(t, SiteConfig{CleanURLs: true})
	rr := do(t, s.Handler(), "GET", "/about", nil)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "about") {
		t.Fatalf("cleanUrls = %d %q", rr.Code, rr.Body.String())
	}
	s2, _ := newTestServer(t, SiteConfig{})
	rr = do(t, s2.Handler(), "GET", "/about", nil)
	if rr.Code != 404 {
		t.Fatalf("sin cleanUrls = %d (esperaba 404)", rr.Code)
	}
}

func TestCustomHeaders(t *testing.T) {
	cfg := SiteConfig{Headers: map[string]string{
		"Cross-Origin-Opener-Policy":   "same-origin",
		"Cross-Origin-Embedder-Policy": "require-corp",
	}}
	s, _ := newTestServer(t, cfg)
	rr := do(t, s.Handler(), "GET", "/", nil)
	if rr.Header().Get("Cross-Origin-Opener-Policy") != "same-origin" {
		t.Errorf("falta COOP")
	}
	if rr.Header().Get("Cross-Origin-Embedder-Policy") != "require-corp" {
		t.Errorf("falta COEP")
	}
	// .prompt2site.json existe en el root pero nunca se sirve (dotfile).
	rr = do(t, s.Handler(), "GET", "/.prompt2site.json", nil)
	if rr.Code != 404 {
		t.Fatalf(".prompt2site.json servido: %d", rr.Code)
	}
}

func TestMethods(t *testing.T) {
	s, _ := newTestServer(t, SiteConfig{})
	for _, m := range []string{"POST", "PUT", "DELETE", "OPTIONS"} {
		rr := do(t, s.Handler(), m, "/", nil)
		if rr.Code != 405 {
			t.Errorf("%s = %d (esperaba 405)", m, rr.Code)
		}
	}
	rr := do(t, s.Handler(), "HEAD", "/", nil)
	if rr.Code != 200 || rr.Body.Len() != 0 {
		t.Fatalf("HEAD = %d, cuerpo %d bytes", rr.Code, rr.Body.Len())
	}
}

func TestDirRedirect(t *testing.T) {
	s, _ := newTestServer(t, SiteConfig{})
	rr := do(t, s.Handler(), "GET", "/docs", nil)
	if rr.Code != 301 || rr.Header().Get("Location") != "/docs/" {
		t.Fatalf("redirect = %d %q", rr.Code, rr.Header().Get("Location"))
	}
	// Regresión: un path con doble barra inicial nunca debe emitir redirect protocol-relative (//docs/).
	reqDouble := httptest.NewRequest("GET", "http://127.0.0.1/", nil)
	reqDouble.URL.Path = "//docs"
	rrDouble := httptest.NewRecorder()
	s.Handler().ServeHTTP(rrDouble, reqDouble)
	if rrDouble.Code != 301 || rrDouble.Header().Get("Location") != "/docs/" {
		t.Fatalf("redirect //docs = %d %q (esperaba 301 /docs/)", rrDouble.Code, rrDouble.Header().Get("Location"))
	}
	rr = do(t, s.Handler(), "GET", "/docs/", nil)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "docs") {
		t.Fatalf("docs/ = %d %q", rr.Code, rr.Body.String())
	}
}

func TestAddrValidation(t *testing.T) {
	root := t.TempDir()
	if _, err := New(Options{Root: root, Addr: "0.0.0.0:8080"}); err == nil {
		t.Fatal("0.0.0.0 debería rechazarse")
	}
	if _, err := New(Options{Root: root, Addr: ":8080"}); err == nil {
		t.Fatal("host vacío debería rechazarse")
	}
	if _, err := New(Options{Root: root, Addr: "127.0.0.1:8080"}); err != nil {
		t.Fatalf("loopback debería aceptarse: %v", err)
	}
}

func TestConfigStrict(t *testing.T) {
	dir := t.TempDir()
	writeCfg := func(content string) string {
		p := filepath.Join(dir, ".prompt2site.json")
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	ok := writeCfg(`{"version":1,"spa":true,"headers":{"X-Foo":"bar"}}`)
	if _, err := LoadSiteConfig(ok); err != nil {
		t.Fatalf("config válida rechazada: %v", err)
	}
	for _, bad := range []string{
		`{"version":1,"desconocida":true}`,
		`{"version":2}`,
		`{"headers":{"Bad Header":"x"}}`,
		`{"headers":{"Content-Length":"10"}}`,
		`{"headers":{"X-Foo":"con\nsalto"}}`,
	} {
		p := writeCfg(bad)
		if _, err := LoadSiteConfig(p); err == nil {
			t.Errorf("config inválida aceptada: %s", bad)
		}
	}
}

func TestServeLocalhost(t *testing.T) {
	s, _ := newTestServer(t, SiteConfig{})
	if err := s.Listen(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = s.Serve() }()
	deadline := time.Now().Add(3 * time.Second)
	var resp *http.Response
	for {
		r, err := http.Get("http://" + s.Addr() + "/")
		if err == nil {
			resp = r
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("el servidor no llegó a escuchar")
		}
		time.Sleep(20 * time.Millisecond)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("GET = %d", resp.StatusCode)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
}
