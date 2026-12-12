package tunnel

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"click2site/internal/state"
)

// ReleasesAPIURL es la API de releases de cloudflared (variable para tests).
var ReleasesAPIURL = "https://api.github.com/repos/cloudflare/cloudflared/releases/latest"

// FindBinary busca cloudflared en el PATH o en <estado>/bin.
func FindBinary() (string, bool) {
	if p, err := exec.LookPath("cloudflared"); err == nil {
		return p, true
	}
	if d, err := state.Dir(); err == nil {
		p := filepath.Join(d, "bin", binName())
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			return p, true
		}
	}
	return "", false
}

func binName() string {
	if runtime.GOOS == "windows" {
		return "cloudflared.exe"
	}
	return "cloudflared"
}

// EnsureBinary devuelve una ruta de cloudflared utilizable: PATH primero,
// luego el cache, y si no existe lo descarga SOLO desde las releases
// oficiales de Cloudflare en GitHub, verificando el checksum SHA256 que
// Cloudflare publica en las notas de cada release (formato "<asset>: <sha>",
// verificado el 2026-11-03 en la release 2026.10.7).
func EnsureBinary() (string, error) {
	if p, ok := FindBinary(); ok {
		return p, nil
	}
	stateDir, err := state.Dir()
	if err != nil {
		return "", err
	}
	cacheDir := filepath.Join(stateDir, "bin")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", err
	}
	return downloadOfficial(cacheDir)
}

// releaseAsset es un asset de una release de GitHub.
type releaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type releaseInfo struct {
	TagName string         `json:"tag_name"`
	Assets  []releaseAsset `json:"assets"`
	Body    string         `json:"body"`
}

// AssetName devuelve el nombre del asset oficial para esta plataforma.
// Cloudflare no publica binarios windows-arm64 (verificado en 2026.10.7).
func AssetName() (string, error) {
	switch {
	case runtime.GOOS == "windows" && runtime.GOARCH == "amd64":
		return "cloudflared-windows-amd64.exe", nil
	case runtime.GOOS == "windows" && runtime.GOARCH == "386":
		return "cloudflared-windows-386.exe", nil
	case runtime.GOOS == "darwin" && runtime.GOARCH == "amd64":
		return "cloudflared-darwin-amd64.tgz", nil
	case runtime.GOOS == "darwin" && runtime.GOARCH == "arm64":
		return "cloudflared-darwin-arm64.tgz", nil
	case runtime.GOOS == "linux" && runtime.GOARCH == "amd64":
		return "cloudflared-linux-amd64", nil
	case runtime.GOOS == "linux" && runtime.GOARCH == "386":
		return "cloudflared-linux-386", nil
	case runtime.GOOS == "linux" && runtime.GOARCH == "arm":
		return "cloudflared-linux-arm", nil
	case runtime.GOOS == "linux" && runtime.GOARCH == "arm64":
		return "cloudflared-linux-arm64", nil
	}
	return "", fmt.Errorf("no hay binario oficial de cloudflared para %s/%s (instalalo manualmente)", runtime.GOOS, runtime.GOARCH)
}

// downloadOfficial descarga y verifica el binario oficial.
func downloadOfficial(cacheDir string) (string, error) {
	name, err := AssetName()
	if err != nil {
		return "", err
	}
	client := &http.Client{Timeout: 10 * time.Minute}

	req, err := http.NewRequest(http.MethodGet, ReleasesAPIURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "prompt2site")
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("no se pudo consultar las releases de cloudflared: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("releases de cloudflared: HTTP %d", resp.StatusCode)
	}
	var rel releaseInfo
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rel); err != nil {
		return "", fmt.Errorf("releases de cloudflared: JSON inválido: %w", err)
	}

	downloadURL := ""
	for _, a := range rel.Assets {
		if a.Name == name {
			downloadURL = a.BrowserDownloadURL
		}
	}
	if downloadURL == "" {
		return "", fmt.Errorf("la release %s no publica %q", rel.TagName, name)
	}
	want := checksumFromBody(rel.Body, name)
	if want == "" {
		return "", fmt.Errorf("la release %s no publica el checksum de %q", rel.TagName, name)
	}

	dl, err := http.Get(downloadURL)
	if err != nil {
		return "", fmt.Errorf("descarga de cloudflared: %w", err)
	}
	defer dl.Body.Close()
	if dl.StatusCode != http.StatusOK {
		return "", fmt.Errorf("descarga de cloudflared: HTTP %d", dl.StatusCode)
	}
	tmp, err := os.CreateTemp(cacheDir, "cloudflared-*.download")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmp, h), dl.Body); err != nil {
		tmp.Close()
		return "", fmt.Errorf("descarga de cloudflared: %w", err)
	}
	tmp.Close()
	got := hex.EncodeToString(h.Sum(nil))
	if got != want {
		return "", fmt.Errorf("checksum de cloudflared no coincide (esperado %s, obtenido %s)", want, got)
	}

	dest := filepath.Join(cacheDir, binName())
	if strings.HasSuffix(name, ".tgz") {
		if err := extractCloudflaredTgz(tmpName, dest); err != nil {
			return "", err
		}
	} else {
		if runtime.GOOS == "windows" {
			os.Remove(dest)
		}
		if err := os.Rename(tmpName, dest); err != nil {
			return "", err
		}
	}
	if err := os.Chmod(dest, 0o755); err != nil && runtime.GOOS != "windows" {
		return "", err
	}
	return dest, nil
}

// checksumFromBody extrae el sha256 de las notas de la release.
func checksumFromBody(body, asset string) string {
	re := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(asset) + `:\s*([0-9a-fA-F]{64})\s*$`)
	if m := re.FindStringSubmatch(body); m != nil {
		return strings.ToLower(m[1])
	}
	return ""
}

// extractCloudflaredTgz extrae el binario del .tgz de macOS.
func extractCloudflaredTgz(tgz, dest string) error {
	f, err := os.Open(tgz)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return errors.New("el .tgz de cloudflared no contiene el binario")
		}
		if err != nil {
			return err
		}
		if hdr.Name != "cloudflared" || !hdr.FileInfo().Mode().IsRegular() {
			continue
		}
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, tr)
		return err
	}
}

// PackageFakeAsset empaqueta un binario en un archivo .tgz si el nombre del asset
// termina en .tgz (como en macOS), o devuelve el payload tal cual en otros casos.
func PackageFakeAsset(name string, payload []byte) []byte {
	if !strings.HasSuffix(name, ".tgz") {
		return payload
	}
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	hdr := &tar.Header{
		Name: "cloudflared",
		Mode: 0755,
		Size: int64(len(payload)),
	}
	_ = tw.WriteHeader(hdr)
	_, _ = tw.Write(payload)
	_ = tw.Close()
	_ = gw.Close()
	return buf.Bytes()
}
