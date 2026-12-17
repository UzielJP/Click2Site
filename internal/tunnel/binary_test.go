package tunnel

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeReleaseServer imita la API de releases de GitHub con las notas que
// publican los checksums (formato verificado en la release 2026.10.7).
func fakeReleaseServer(t *testing.T, content []byte, checksum string) (*httptest.Server, *int) {
	t.Helper()
	asset, err := AssetName()
	if err != nil {
		t.Skipf("plataforma sin asset oficial: %v", err)
	}
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			hits++
			body := fmt.Sprintf(
				`{"tag_name":"2099.1.1","assets":[{"name":%q,"browser_download_url":"http://%s/asset"}],"body":%q}`,
				asset, r.Host, "### SHA256 Checksums:\n```\n"+asset+": "+checksum+"\n```")
			fmt.Fprint(w, body)
		case "/asset":
			hits++
			w.Write(content)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func overrideReleasesAPI(t *testing.T, url string) {
	t.Helper()
	old := ReleasesAPIURL
	ReleasesAPIURL = url
	t.Cleanup(func() { ReleasesAPIURL = old })
}

func skipIfCloudflaredInPATH(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("cloudflared"); err == nil {
		t.Skip("cloudflared ya está en el PATH")
	}
}

func TestDownloadVerified(t *testing.T) {
	skipIfCloudflaredInPATH(t)
	t.Setenv("PROMPT2SITE_DIR", t.TempDir())
	asset, err := AssetName()
	if err != nil {
		t.Skipf("plataforma sin asset: %v", err)
	}
	rawContent := []byte("soy un cloudflared falso")
	content := PackageFakeAsset(asset, rawContent)
	sum := sha256.Sum256(content)
	srv, hits := fakeReleaseServer(t, content, hex.EncodeToString(sum[:]))
	overrideReleasesAPI(t, srv.URL+"/releases/latest")

	path, err := EnsureBinary()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != string(rawContent) {
		t.Fatalf("contenido = %q (err %v)", data, err)
	}
	if *hits < 2 {
		t.Fatalf("hits = %d, esperaba >= 2 (API + asset)", *hits)
	}

	// Segunda llamada: ya cacheado, sin descargas nuevas.
	before := *hits
	if _, err := EnsureBinary(); err != nil {
		t.Fatal(err)
	}
	if *hits != before {
		t.Fatalf("la segunda llamada descargó de nuevo: %d -> %d", before, *hits)
	}
}

func TestDownloadChecksumMismatch(t *testing.T) {
	skipIfCloudflaredInPATH(t)
	stateDir := t.TempDir()
	t.Setenv("PROMPT2SITE_DIR", stateDir)
	srv, _ := fakeReleaseServer(t, []byte("contenido corrupto"), strings.Repeat("a", 64))
	overrideReleasesAPI(t, srv.URL+"/releases/latest")

	if _, err := EnsureBinary(); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("err = %v, esperaba error de checksum", err)
	}
	// El binario corrupto no queda en el cache.
	if _, err := os.Stat(filepath.Join(stateDir, "bin", binName())); err == nil {
		t.Fatal("quedó un binario con checksum inválido en el cache")
	}
}

func TestChecksumFromBody(t *testing.T) {
	body := "### SHA256 Checksums:\n```\ncloudflared-windows-amd64.exe: 2493dbc168923bb3e59e5e7716f71deced92992eea9acd6e9d74f84ac7751343\n```"
	want := "2493dbc168923bb3e59e5e7716f71deced92992eea9acd6e9d74f84ac7751343"
	if got := checksumFromBody(body, "cloudflared-windows-amd64.exe"); got != want {
		t.Fatalf("got %q, esperaba %q", got, want)
	}
	if got := checksumFromBody(body, "otro-asset"); got != "" {
		t.Fatalf("asset inexistente: got %q, esperaba vacío", got)
	}
}

func TestTunnelModesAndTgzExtraction(t *testing.T) {
	if (&Quick{}).Mode() != "quick" || (&Named{}).Mode() != "named" || (&SSH{}).Mode() != "ssh" {
		t.Fatal("modos de túnel inesperados")
	}
	tgz := PackageFakeAsset("cloudflared-darwin-arm64.tgz", []byte("fake-cf-binary"))
	tgzPath := filepath.Join(t.TempDir(), "cf.tgz")
	if err := os.WriteFile(tgzPath, tgz, 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "cloudflared")
	if err := extractCloudflaredTgz(tgzPath, dst); err != nil {
		t.Fatalf("extractCloudflaredTgz: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != "fake-cf-binary" {
		t.Fatalf("binario extraído = %q err=%v", string(got), err)
	}
}
