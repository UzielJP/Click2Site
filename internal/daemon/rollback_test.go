package daemon

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"click2site/internal/tunnel"
)

type countingTunnel struct {
	mode   string
	starts *atomic.Int32
}

func (f *countingTunnel) Mode() string { return f.mode }
func (f *countingTunnel) Run(ctx context.Context, port int, events chan<- tunnel.Event) error {
	f.starts.Add(1)
	for _, typ := range []tunnel.EventType{tunnel.EventURLReady, tunnel.EventReady} {
		select {
		case events <- tunnel.Event{Type: typ, URL: "http://public.test", PID: 4242}:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	<-ctx.Done()
	return ctx.Err()
}

// TestRollbackLocalPreservesTunnelAndURL verifica EX-2: publicar v1, publicar v2,
// listar releases, volver a v1 y comprobar que se sirve v1 sin reiniciar el túnel
// y conservando la URL pública.
func TestRollbackLocalPreservesTunnelAndURL(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("CLICK2SITE_DIR", stateDir)
	t.Setenv("PROMPT2SITE_DIR", "")

	var tunnelStarts atomic.Int32
	d, err := New(Options{
		TunnelFactory: func(mode string) (tunnel.Tunnel, error) {
			return &countingTunnel{mode: mode, starts: &tunnelStarts}, nil
		},
		ProbePublic: func(ctx context.Context, url string) bool { return url == "http://public.test" },
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = d.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })

	deadline := time.Now().Add(10 * time.Second)
	for {
		if info, err := loadDaemonInfo(stateDir); err == nil && info.alive() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("el demonio no arrancó")
		}
		time.Sleep(50 * time.Millisecond)
	}

	siteDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<h1>v1</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Publicar v1
	var pub1 struct {
		LocalURL  string `json:"localUrl"`
		PublicURL string `json:"publicUrl"`
	}
	code, raw := doAPI(t, d, http.MethodPost, "/publish", map[string]any{
		"name":    "demo-rb",
		"siteDir": siteDir,
		"mode":    "quick",
	}, &pub1)
	if code != http.StatusOK {
		t.Fatalf("publish v1 status=%d body=%s", code, string(raw))
	}

	// Esperar a que el túnel emita URL pública
	waitURL := time.Now().Add(5 * time.Second)
	for time.Now().Before(waitURL) {
		var st struct {
			Sites []struct {
				Name      string `json:"name"`
				PublicURL string `json:"publicUrl"`
			} `json:"sites"`
		}
		doAPI(t, d, http.MethodGet, "/status", nil, &st)
		if len(st.Sites) == 1 && st.Sites[0].PublicURL != "" {
			pub1.PublicURL = st.Sites[0].PublicURL
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	// 2. Publicar v2 (esperando 20 ms para timestamp distinto en r-*)
	time.Sleep(25 * time.Millisecond)
	if err := os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<h1>v2</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	var pub2 struct {
		LocalURL string `json:"localUrl"`
	}
	code, raw = doAPI(t, d, http.MethodPost, "/publish", map[string]any{
		"name":    "demo-rb",
		"siteDir": siteDir,
		"mode":    "quick",
	}, &pub2)
	if code != http.StatusOK {
		t.Fatalf("publish v2 status=%d body=%s", code, string(raw))
	}

	fetchBody := func(u string) string {
		t.Helper()
		resp, err := http.Get(u)
		if err != nil {
			t.Fatalf("GET %s: %v", u, err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}
	if got := fetchBody(pub1.LocalURL + "/"); !strings.Contains(got, "<h1>v2</h1>") {
		t.Fatalf("esperaba v2 antes del rollback, obtuvo %q", got)
	}

	// 3. Listar releases y elegir la anterior (v1)
	var relResp struct {
		ActiveRelease string `json:"activeRelease"`
		Releases      []struct {
			ID     string `json:"id"`
			Active bool   `json:"active"`
			Files  int    `json:"files"`
		} `json:"releases"`
	}
	code, raw = doAPI(t, d, http.MethodGet, "/releases?name=demo-rb", nil, &relResp)
	if code != http.StatusOK || len(relResp.Releases) != 2 {
		t.Fatalf("GET /releases inesperado: code=%d body=%s", code, string(raw))
	}
	var v1ID string
	for _, r := range relResp.Releases {
		if !r.Active {
			v1ID = r.ID
		}
	}
	if v1ID == "" {
		t.Fatalf("no se encontró release archivada v1 en %+v", relResp.Releases)
	}

	// 4. Ejecutar rollback a v1 y verificar que sirve v1 sin reiniciar el túnel
	var rbResp struct {
		ReleaseID  string `json:"releaseId"`
		PublicURL  string `json:"publicUrl"`
		HotSwapped bool   `json:"hotSwapped"`
	}
	code, raw = doAPI(t, d, http.MethodPost, "/rollback", map[string]any{
		"name":      "demo-rb",
		"releaseId": v1ID,
	}, &rbResp)
	if code != http.StatusOK || !rbResp.HotSwapped || rbResp.ReleaseID != v1ID {
		t.Fatalf("POST /rollback inesperado: code=%d resp=%+v raw=%s", code, rbResp, string(raw))
	}
	if rbResp.PublicURL != pub1.PublicURL {
		t.Fatalf("la URL pública cambió tras rollback: antes=%q después=%q", pub1.PublicURL, rbResp.PublicURL)
	}
	if got := fetchBody(pub1.LocalURL + "/"); !strings.Contains(got, "<h1>v1</h1>") {
		t.Fatalf("esperaba v1 tras el rollback, obtuvo %q", got)
	}
	if starts := tunnelStarts.Load(); starts != 1 {
		t.Fatalf("el túnel se reinició durante el rollback: starts=%d, esperaba 1", starts)
	}
}
