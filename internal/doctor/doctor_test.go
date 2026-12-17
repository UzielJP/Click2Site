package doctor

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"click2site/internal/tunnel"
)

func TestRunChecks(t *testing.T) {
	t.Setenv("PROMPT2SITE_DIR", t.TempDir())
	checks := Run()
	if len(checks) < 4 {
		t.Fatalf("checks = %d, esperaba al menos 4", len(checks))
	}
	for _, ch := range checks {
		switch ch.Status {
		case "ok", "warn", "error":
		default:
			t.Errorf("estado inválido %q en %s", ch.Status, ch.Name)
		}
	}
	for _, ch := range checks {
		if ch.Name == "directorio de estado" && ch.Status != "ok" {
			t.Errorf("directorio de estado = %s: %s", ch.Status, ch.Detail)
		}
	}
}

func TestFixDownloads(t *testing.T) {
	if _, err := exec.LookPath("cloudflared"); err == nil {
		t.Skip("cloudflared ya instalado en el PATH")
	}
	t.Setenv("PROMPT2SITE_DIR", t.TempDir())

	asset, err := tunnel.AssetName()
	if err != nil {
		t.Skipf("plataforma sin asset: %v", err)
	}
	rawContent := []byte("cloudflared falso")
	content := tunnel.PackageFakeAsset(asset, rawContent)
	sum := sha256.Sum256(content)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			fmt.Fprintf(w,
				`{"tag_name":"2099.1.1","assets":[{"name":%q,"browser_download_url":"http://%s/asset"}],"body":%q}`,
				asset, r.Host, "### SHA256 Checksums:\n```\n"+asset+": "+hex.EncodeToString(sum[:])+"\n```")
		case "/asset":
			w.Write(content)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	old := tunnel.ReleasesAPIURL
	tunnel.ReleasesAPIURL = srv.URL + "/releases/latest"
	t.Cleanup(func() { tunnel.ReleasesAPIURL = old })

	ch, err := Fix()
	if err != nil || ch.Status != "ok" {
		t.Fatalf("Fix = %+v, %v", ch, err)
	}
}

func TestFixAlreadyPresent(t *testing.T) {
	if _, err := exec.LookPath("cloudflared"); err != nil {
		t.Skip("cloudflared no está en el PATH")
	}
	ch, err := Fix()
	if err != nil || ch.Status != "ok" {
		t.Fatalf("Fix = %+v, %v", ch, err)
	}
}

func TestDoctorErrorPaths(t *testing.T) {
	tmp := t.TempDir()
	blocker := filepath.Join(tmp, "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	t.Setenv("CLICK2SITE_DIR", blocker)
	t.Setenv("PATH", tmp)
	checks := Run()
	foundErr := false
	for _, c := range checks {
		if c.Name == "directorio de estado" && c.Status == "error" {
			foundErr = true
		}
	}
	if !foundErr {
		t.Fatalf("esperaba error en directorio de estado, obtuve: %+v", checks)
	}

	t.Setenv("CLICK2SITE_DIR", t.TempDir())
	old := tunnel.ReleasesAPIURL
	tunnel.ReleasesAPIURL = srv.URL + "/broken"
	t.Cleanup(func() { tunnel.ReleasesAPIURL = old })
	if ch, err := Fix(); err == nil || ch.Status != "error" {
		t.Fatalf("esperaba error en Fix con API rota, obtuve %+v err=%v", ch, err)
	}
}
