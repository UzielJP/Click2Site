package bridge

import (
	"context"
	"encoding/json"
	"go/parser"
	"go/token"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestUINeverImportsEngineInternal verifica BA-3: ningún archivo Go dentro de
// ui/ importa paquetes de internal/ del motor.
func TestUINeverImportsEngineInternal(t *testing.T) {
	uiRoot := filepath.Join("..")
	fset := token.NewFileSet()
	err := filepath.WalkDir(uiRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".go") {
			return err
		}
		f, err := parser.ParseFile(fset, p, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			path := strings.Trim(imp.Path.Value, `"`)
			if strings.HasPrefix(path, "click2site/internal/") || path == "click2site/internal" ||
				strings.HasPrefix(path, "prompt2site/internal/") || path == "prompt2site/internal" {
				t.Errorf("%s importa %q del motor, violando BA-3", p, path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCallDaemonLoopbackWithToken(t *testing.T) {
	const tok = "test-daemon-token-123"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Click2Site-Token") != tok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer srv.Close()

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}

	stateDir := t.TempDir()
	raw, _ := json.Marshal(DaemonInfo{PID: os.Getpid(), Port: port, Token: tok})
	if err := os.WriteFile(filepath.Join(stateDir, "daemon.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}

	c := &Client{StateDir: stateDir, HTTPClient: srv.Client()}
	var out struct {
		OK bool `json:"ok"`
	}
	code, err := c.CallDaemon(context.Background(), http.MethodGet, "/health", nil, &out)
	if err != nil || code != http.StatusOK || !out.OK {
		t.Fatalf("CallDaemon = (%d, %v, %+v), esperaba 200 ok=true", code, err, out)
	}
}

func TestDefaultStateDirPrefersFischglasAndSendsFischglasToken(t *testing.T) {
	const tok = "fg-token-abc"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Fischglas-Token") != tok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer srv.Close()

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, _ := strconv.Atoi(u.Port())
	fgDir := t.TempDir()
	raw, _ := json.Marshal(DaemonInfo{PID: os.Getpid(), Port: port, Token: tok})
	if err := os.WriteFile(filepath.Join(fgDir, "daemon.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FISCHGLAS_DIR", fgDir)
	t.Setenv("CLICK2SITE_DIR", "")
	t.Setenv("PROMPT2SITE_DIR", "")

	c := &Client{HTTPClient: srv.Client()}
	gotDir, err := c.StateDirPath()
	if err != nil || gotDir != fgDir {
		t.Fatalf("StateDirPath = (%q, %v), esperaba %q", gotDir, err, fgDir)
	}
	var out struct {
		OK bool `json:"ok"`
	}
	code, err := c.CallDaemon(context.Background(), http.MethodGet, "/health", nil, &out)
	if err != nil || code != http.StatusOK || !out.OK {
		t.Fatalf("CallDaemon con FISCHGLAS_DIR/X-Fischglas-Token = (%d, %v, %+v)", code, err, out)
	}
}

func TestProxyDaemonBuffersAndForwardsPostRequests(t *testing.T) {
	const tok = "proxy-token-99"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Fischglas-Token") != tok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/explorer/mkdir" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	stateDir := t.TempDir()
	raw, _ := json.Marshal(DaemonInfo{PID: os.Getpid(), Port: port, Token: tok})
	if err := os.WriteFile(filepath.Join(stateDir, "daemon.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}

	c := &Client{StateDir: stateDir, HTTPClient: srv.Client()}
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/explorer/mkdir", strings.NewReader(`{"root":"/tmp","relPath":"demo"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	if err := c.ProxyDaemon(context.Background(), rec, req, "/explorer/mkdir"); err != nil {
		t.Fatalf("ProxyDaemon falló: %v", err)
	}
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("ProxyDaemon respuesta inesperada: code=%d body=%s", rec.Code, rec.Body.String())
	}
}
