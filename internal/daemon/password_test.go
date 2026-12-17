package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"click2site/internal/server"
	"click2site/internal/tunnel"
)

func TestPasswordProtectionAcrossHotUpdateAndRollbackPV1(t *testing.T) {
	t.Setenv("CLICK2SITE_DIR", t.TempDir())

	var starts atomic.Int32
	d, err := New(Options{
		TunnelFactory: func(mode string) (tunnel.Tunnel, error) {
			return &countingTunnel{mode: mode, starts: &starts}, nil
		},
		ProbePublic: func(ctx context.Context, rawURL string) bool { return true },
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- d.Run(ctx) }()
	defer func() {
		cancel()
		<-done
	}()

	deadline := time.Now().Add(10 * time.Second)
	for {
		if p := d.Port(); p > 0 {
			req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:"+strconv.Itoa(p)+"/health", nil)
			req.Header.Set("X-Click2Site-Token", d.token)
			if r, err := http.DefaultClient.Do(req); err == nil {
				r.Body.Close()
				if r.StatusCode == http.StatusOK {
					break
				}
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("daemon no arrancó a tiempo")
		}
		time.Sleep(25 * time.Millisecond)
	}

	folder := t.TempDir()
	siteDir := filepath.Join(folder, "site")
	if err := os.MkdirAll(siteDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<h1>PRIVADO V1</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}

	pwHash, err := server.HashPassword("mi-clave-pv1")
	if err != nil {
		t.Fatal(err)
	}

	// 1. Publicar V1 con contraseña.
	var pub1 struct {
		LocalURL          string `json:"localUrl"`
		PasswordProtected bool   `json:"passwordProtected"`
	}
	if status := doDaemonReq(t, d, http.MethodPost, "/publish", map[string]any{
		"name":         "priv",
		"folder":       folder,
		"siteDir":      siteDir,
		"mode":         "quick",
		"passwordHash": pwHash,
	}, &pub1); status != http.StatusOK {
		t.Fatalf("publish v1 status=%d", status)
	}
	if !pub1.PasswordProtected {
		t.Fatal("esperaba passwordProtected=true en respuesta")
	}

	// 2. GET /status expone passwordProtected=true y NUNCA passwordHash.
	rawStatus := doDaemonReqRaw(t, d, http.MethodGet, "/status", nil)
	if strings.Contains(rawStatus, "pbkdf2-sha256") || strings.Contains(rawStatus, "mi-clave-pv1") {
		t.Fatalf("GET /status filtró el hash o la contraseña: %s", rawStatus)
	}
	if !strings.Contains(rawStatus, `"passwordProtected":true`) {
		t.Fatalf("GET /status no informó passwordProtected: %s", rawStatus)
	}

	// 3. Sin cookie -> 401 sin contenido.
	resp, err := http.Get(pub1.LocalURL + "/")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized || strings.Contains(string(b), "PRIVADO V1") {
		t.Fatalf("sin auth debía bloquear con 401, obtuve %d: %s", resp.StatusCode, string(b))
	}

	// 4. Iniciar sesión para obtener cookie.
	noRedir := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse },
		Timeout:       5 * time.Second,
	}
	loginResp, err := noRedir.PostForm(pub1.LocalURL+"/__c2s_login", url.Values{"password": {"mi-clave-pv1"}, "next": {"/"}})
	if err != nil {
		t.Fatal(err)
	}
	loginResp.Body.Close()
	if loginResp.StatusCode != http.StatusSeeOther || len(loginResp.Cookies()) == 0 {
		t.Fatalf("login falló: status=%d cookies=%d", loginResp.StatusCode, len(loginResp.Cookies()))
	}
	authCookie := loginResp.Cookies()[0]

	getWithCookie := func() (int, string) {
		req, _ := http.NewRequest(http.MethodGet, pub1.LocalURL+"/", nil)
		req.AddCookie(authCookie)
		r, err := noRedir.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		data, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(data)
	}

	if code, body := getWithCookie(); code != http.StatusOK || !strings.Contains(body, "PRIVADO V1") {
		t.Fatalf("con cookie esperaba V1, obtuve %d: %s", code, body)
	}

	// 5. Listar releases para capturar el ID de V1.
	var rel1 struct {
		Releases []struct {
			ID string `json:"id"`
		} `json:"releases"`
	}
	doDaemonReq(t, d, http.MethodGet, "/releases?name=priv", nil, &rel1)
	v1ID := rel1.Releases[0].ID

	// 6. Republicar en caliente V2 (sin enviar passwordHash: debe preservar la protección).
	if err := os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<h1>PRIVADO V2</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	var pub2 map[string]any
	if status := doDaemonReq(t, d, http.MethodPost, "/publish", map[string]any{
		"name":    "priv",
		"folder":  folder,
		"siteDir": siteDir,
		"mode":    "quick",
	}, &pub2); status != http.StatusOK {
		t.Fatalf("publish v2 status=%d", status)
	}
	if code, body := getWithCookie(); code != http.StatusOK || !strings.Contains(body, "PRIVADO V2") {
		t.Fatalf("tras actualización en caliente esperaba V2, obtuve %d: %s", code, body)
	}

	// 7. Rollback a V1 -> mantiene contraseña y NO reinicia túnel.
	var rbResp map[string]any
	if status := doDaemonReq(t, d, http.MethodPost, "/rollback", map[string]any{
		"name":      "priv",
		"releaseId": v1ID,
	}, &rbResp); status != http.StatusOK {
		t.Fatalf("rollback status=%d", status)
	}
	if code, body := getWithCookie(); code != http.StatusOK || !strings.Contains(body, "PRIVADO V1") {
		t.Fatalf("tras rollback esperaba V1, obtuve %d: %s", code, body)
	}
	if starts.Load() != 1 {
		t.Fatalf("el túnel se reinició durante actualización/rollback: starts=%d", starts.Load())
	}
}

func TestDaemonSSHTunnelRateLimitIgnoresSpoofedHeaders(t *testing.T) {
	stateDir := t.TempDir()
	d := startTestDaemon(t, stateDir)

	folder := t.TempDir()
	siteDir := filepath.Join(folder, "site")
	if err := os.MkdirAll(siteDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<h1>SSH PRIVADO</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	pwHash, err := server.HashPassword("clave-ssh-segura")
	if err != nil {
		t.Fatal(err)
	}

	var pub struct {
		LocalURL string `json:"localUrl"`
	}
	if status, body := doAPI(t, d, http.MethodPost, "/publish", map[string]any{
		"name":         "priv-ssh",
		"folder":       folder,
		"siteDir":      siteDir,
		"mode":         "ssh",
		"passwordHash": pwHash,
	}, &pub); status != http.StatusOK {
		t.Fatalf("publish ssh status=%d body=%s", status, string(body))
	}

	// En modo ssh, rotar CF-Connecting-IP y X-Forwarded-For NO debe evitar el 429.
	noRedir := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse },
		Timeout:       5 * time.Second,
	}
	got429 := false
	for i := 0; i < 30; i++ {
		form := url.Values{"password": {"incorrecta"}, "next": {"/"}}
		req, err := http.NewRequest(http.MethodPost, pub.LocalURL+"/__c2s_login", strings.NewReader(form.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("CF-Connecting-IP", fmt.Sprintf("203.0.113.%d", i+1))
		req.Header.Set("X-Forwarded-For", fmt.Sprintf("198.51.100.%d", i+1))
		resp, err := noRedir.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode == http.StatusTooManyRequests {
			got429 = true
			break
		}
	}
	if !got429 {
		t.Fatal("en modo ssh, 30 intentos fallidos rotando CF-Connecting-IP y X-Forwarded-For no dispararon 429")
	}
}

func doDaemonReqRaw(t *testing.T, d *Daemon, method, path string, body any) string {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = strings.NewReader(string(b))
	}
	req, _ := http.NewRequest(method, "http://127.0.0.1:"+strconv.Itoa(d.Port())+path, rdr)
	req.Header.Set("X-Click2Site-Token", d.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return string(data)
}

func doDaemonReq(t *testing.T, d *Daemon, method, path string, body any, out any) int {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = strings.NewReader(string(b))
	}
	req, _ := http.NewRequest(method, "http://127.0.0.1:"+strconv.Itoa(d.Port())+path, rdr)
	req.Header.Set("X-Click2Site-Token", d.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		_ = json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode
}
