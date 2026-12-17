package vps

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"click2site/internal/secrets"
	"click2site/internal/server"
)

type fakeRunner struct {
	calls    []string
	handlers map[string]func(args []string, stdin io.Reader) ([]byte, error)
}

func (f *fakeRunner) Run(_ context.Context, name string, args []string, stdin io.Reader) ([]byte, error) {
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	if h, ok := f.handlers[name]; ok {
		return h(args, stdin)
	}
	return []byte("ok\n"), nil
}

func (f *fakeRunner) RunStreaming(ctx context.Context, name string, args []string, stdin io.Reader, out io.Writer) error {
	b, err := f.Run(ctx, name, args, stdin)
	if out != nil && len(b) > 0 {
		_, _ = out.Write(b)
	}
	return err
}

func (f *fakeRunner) LookPath(file string) (string, error) {
	return "", errors.New("not found") // fuerza el camino tar por SSH (compatible con Windows)
}

func newTestStore(t *testing.T, r CommandRunner) *Store {
	t.Helper()
	dir := t.TempDir()
	mem := secrets.NewMemoryBackend()
	sec := secrets.New(secrets.Options{StateDir: dir, Backend: mem})
	st := NewStore(dir, sec)
	st.Runner = r
	return st
}

// TestValidationBlocksCommandAndCaddyfileInjection verifica VP-1, VP-5 y VP-10.
func TestValidationBlocksCommandAndCaddyfileInjection(t *testing.T) {
	badNames := []string{"", "../etc", "a;rm -rf /", "sitio$(id)", "sitio`whoami`", "MAYUS", "-guion", "con espacio"}
	for _, n := range badNames {
		if ValidateServerName(n) == nil {
			t.Errorf("ValidateServerName aceptó %q", n)
		}
		if ValidateSiteName(n) == nil {
			t.Errorf("ValidateSiteName aceptó %q", n)
		}
	}

	badHosts := []string{"", "-oProxyCommand=evil", "1.2.3.4;id", "host$(cat /etc/passwd)", "host\nevil"}
	for _, h := range badHosts {
		if ValidateHost(h) == nil {
			t.Errorf("ValidateHost aceptó %q", h)
		}
	}

	badDomains := []string{"", "ejemplo.com\n{\nreverse_proxy evil\n}", "bad;domain.com", "localhost", "../a.com"}
	for _, d := range badDomains {
		if _, err := ValidateDomain(d); err == nil {
			t.Errorf("ValidateDomain aceptó %q", d)
		}
	}

	// Inyección de directivas en cabeceras de .prompt2site.json debe bloquearse siempre.
	badHeaders := map[string]string{
		"X-Test":         "ok\"\nreverse_proxy http://169.254.169.254",
		"X-Brace":        "a { evil }",
		"X-Semi":         "val; rm -rf /",
		"X-Comment":      "val # comment",
		"Bad HeaderName": "val",
	}
	for k, v := range badHeaders {
		_, err := RenderSiteCaddyfile(SiteCaddyConfig{
			SiteName: "demo",
			Domain:   "demo.ejemplo.com",
			SiteConfig: server.SiteConfig{
				Headers: map[string]string{k: v},
			},
		})
		if err == nil {
			t.Errorf("RenderSiteCaddyfile aceptó cabecera maliciosa %q=%q", k, v)
		}
	}
}

// TestProfileKeyGenAndHostKeyPinningBlocksMITM verifica VP-1, VP-2 y VP-3.
func TestProfileKeyGenAndHostKeyPinningBlocksMITM(t *testing.T) {
	currentHostKey := "203.0.113.10 ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOriginalHostKeyMaterial"
	r := &fakeRunner{
		handlers: map[string]func(args []string, stdin io.Reader) ([]byte, error){
			"ssh-keygen": func(args []string, stdin io.Reader) ([]byte, error) {
				if len(args) >= 2 && args[0] == "-lf" {
					return []byte("256 SHA256:fakefingerprint 203.0.113.10 (ED25519)\n"), nil
				}
				// Buscar flag -f <path> y generar archivos simulados.
				for i := 0; i < len(args)-1; i++ {
					if args[i] == "-f" {
						_ = os.WriteFile(args[i+1], []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nFAKE\n-----END OPENSSH PRIVATE KEY-----\n"), 0o600)
						_ = os.WriteFile(args[i+1]+".pub", []byte("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPublicKey prompt2site-prod\n"), 0o644)
					}
				}
				return []byte("ok"), nil
			},
			"ssh-keyscan": func(args []string, stdin io.Reader) ([]byte, error) {
				return []byte(currentHostKey + "\n"), nil
			},
		},
	}
	st := newTestStore(t, r)

	// VP-1: guardar perfil sin secretos.
	prof, err := st.SaveProfile(ServerProfile{Name: "prod", Host: "203.0.113.10", Port: 22, User: "deploy"})
	if err != nil {
		t.Fatal(err)
	}

	// VP-2: generar clave ed25519 protegida en internal/secrets.
	kg, err := st.GenerateSSHKey(context.Background(), "prod")
	if err != nil {
		t.Fatalf("GenerateSSHKey: %v", err)
	}
	if !strings.HasPrefix(kg.PublicKey, "ssh-ed25519 ") {
		t.Fatalf("clave pública inesperada: %q", kg.PublicKey)
	}
	// El archivo de perfiles NUNCA contiene la clave privada.
	rawProf, _ := os.ReadFile(st.profilesPath())
	if strings.Contains(string(rawProf), "PRIVATE KEY") {
		t.Fatalf("vps-servers.json expuso la clave privada")
	}

	// VP-3: primera vez devuelve status "new", luego se fija.
	id, err := st.InspectHostIdentity(context.Background(), prof.Host, prof.Port)
	if err != nil || id.Status != "new" {
		t.Fatalf("esperaba status=new, obtuve %+v err=%v", id, err)
	}
	if err := st.PinHostIdentity(id); err != nil {
		t.Fatalf("PinHostIdentity: %v", err)
	}
	id2, err := st.InspectHostIdentity(context.Background(), prof.Host, prof.Port)
	if err != nil || id2.Status != "trusted" {
		t.Fatalf("esperaba status=trusted, obtuve %+v err=%v", id2, err)
	}

	// Si la huella del servidor cambia: DEBE bloquear con ErrHostKeyChanged (sin opción de ignorar).
	currentHostKey = "203.0.113.10 ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIManInTheMiddleDifferentKey"
	id3, err := st.InspectHostIdentity(context.Background(), prof.Host, prof.Port)
	if !errors.Is(err, ErrHostKeyChanged) || id3.Status != "changed" {
		t.Fatalf("esperaba ErrHostKeyChanged, obtuve %+v err=%v", id3, err)
	}
	if err := st.PinHostIdentity(id3); !errors.Is(err, ErrHostKeyChanged) {
		t.Fatalf("PinHostIdentity permitió sobreescribir una huella cambiada: %v", err)
	}
}

// TestBootstrapScriptAndCaddyfileGeneration verifica VP-4 y VP-5.
func TestBootstrapScriptAndCaddyfileGeneration(t *testing.T) {
	// Sin firewall (por defecto): no debe habilitar ufw.
	s1, err := RenderBootstrapScript(BootstrapOptions{DeployUser: "deploy", SSHPort: 2222, ConfigureFirewall: false})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(s1, "ufw --force enable") {
		t.Errorf("el script habilitó UFW sin aceptación explícita")
	}
	if !strings.Contains(s1, "/etc/sudoers.d/prompt2site-deploy") || !strings.Contains(s1, "systemctl reload caddy") {
		t.Errorf("el script no configura la regla sudo mínima para Caddy")
	}

	// Con firewall opt-in: DEBE abrir el puerto SSH elegido antes de activar UFW.
	s2, err := RenderBootstrapScript(BootstrapOptions{DeployUser: "deploy", SSHPort: 2222, ConfigureFirewall: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s2, "ufw allow 2222/tcp") || !strings.Contains(s2, "ufw --force enable") {
		t.Errorf("el script con firewall no abrió SSH 2222/tcp antes de activar UFW")
	}

	// VP-5: Caddyfile traduce SPA, application/wasm y cabeceras seguras.
	cf, err := RenderSiteCaddyfile(SiteCaddyConfig{
		SiteName: "juego",
		Domain:   "juego.ejemplo.com",
		SiteConfig: server.SiteConfig{
			SPA: true,
			Headers: map[string]string{
				"Cross-Origin-Opener-Policy":   "same-origin",
				"Cross-Origin-Embedder-Policy": "require-corp",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"juego.ejemplo.com {",
		"root * /var/www/prompt2site/juego/current",
		`Content-Type "application/wasm"`,
		`try_files {path} /index.html`,
		`Cross-Origin-Opener-Policy "same-origin"`,
	} {
		if !strings.Contains(cf, want) {
			t.Errorf("falta %q en Caddyfile:\n%s", want, cf)
		}
	}
}

// TestDeployRollbackRemoveAndAuditTrail verifica VP-6, VP-7, VP-8, VP-9, VP-10 y VP-11.
func TestDeployRollbackRemoveAndAuditTrail(t *testing.T) {
	var sshCommands []string
	r := &fakeRunner{
		handlers: map[string]func(args []string, stdin io.Reader) ([]byte, error){
			"ssh": func(args []string, stdin io.Reader) ([]byte, error) {
				remoteCmd := args[len(args)-1]
				sshCommands = append(sshCommands, remoteCmd)
				if strings.Contains(remoteCmd, "ACTIVE:") {
					return []byte("ACTIVE:r-20261210-120000.000001\nr-20261210-120000.000001\nr-20261210-110000.000000\n"), nil
				}
				if strings.Contains(remoteCmd, "systemctl is-active caddy") {
					return []byte("active\n"), nil
				}
				return []byte("ok\n"), nil
			},
		},
	}
	st := newTestStore(t, r)
	prof, err := st.SaveProfile(ServerProfile{Name: "vps1", Host: "203.0.113.10", Port: 22, User: "deploy", KeyRef: SSHKeyRef("vps1")})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Secrets.Set(prof.KeyRef, "vps-ssh-ed25519", "FAKE-PRIV-KEY"); err != nil {
		t.Fatal(err)
	}
	if err := st.PinHostIdentity(HostIdentity{
		Host:    prof.Host,
		Port:    prof.Port,
		KeyLine: "203.0.113.10 ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKey",
	}); err != nil {
		t.Fatal(err)
	}

	siteDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<h1>hola vps</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}

	// VP-6: preparar release y subir por tar/SSH + SHA-256 + swap atómico + Caddy validate.
	plan, err := st.PrepareDeploy(DeployOptions{
		Profile:  prof,
		SiteName: "mi-sitio",
		Domain:   "mi.ejemplo.com",
		SiteDir:  siteDir,
	})
	if err != nil {
		t.Fatalf("PrepareDeploy: %v", err)
	}
	res, err := st.DeployRelease(context.Background(), DeployOptions{
		Profile:  prof,
		SiteName: "mi-sitio",
		Domain:   "mi.ejemplo.com",
		SiteDir:  siteDir,
	}, plan)
	if err != nil {
		t.Fatalf("DeployRelease: %v", err)
	}
	if res.Transport != "tar-ssh" {
		t.Fatalf("esperaba tar-ssh, obtuve %q", res.Transport)
	}

	joined := strings.Join(sshCommands, "\n")
	for _, mustRun := range []string{"tar -xf -", "sha256sum -c -", "ln -sfn", "mv -Tf", "caddy validate"} {
		if !strings.Contains(joined, mustRun) {
			t.Errorf("no se ejecutó %q durante el despliegue", mustRun)
		}
	}

	// VP-8: listar releases y volver a una versión anterior.
	rels, err := st.ListReleases(context.Background(), prof, "mi-sitio")
	if err != nil || len(rels) != 2 || !rels[0].Active {
		t.Fatalf("ListReleases inesperado: %+v err=%v", rels, err)
	}
	if err := st.Rollback(context.Background(), prof, "mi-sitio", "r-20261210-110000.000000"); err != nil {
		t.Fatalf("Rollback: %v", err)
	}

	// VP-9: estado y HTTPS con servidor TLS de prueba.
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<h1>hola vps</h1>"))
	}))
	defer ts.Close()
	// Usar transporte que redirige mi.ejemplo.com al servidor local de test.
	client := ts.Client()
	origTransport := client.Transport.(*http.Transport).Clone()
	client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		req2 := req.Clone(req.Context())
		req2.URL.Scheme = "https"
		req2.URL.Host = strings.TrimPrefix(ts.URL, "https://")
		return origTransport.RoundTrip(req2)
	})
	health, err := st.CheckSiteHTTPS(context.Background(), HealthCheckOptions{
		Domain:          "mi.ejemplo.com",
		Profile:         &prof,
		ExpectedSnippet: "hola vps",
		LookupHost:      func(ctx context.Context, host string) ([]string, error) { return []string{"203.0.113.10"}, nil },
		CheckTLS: func(ctx context.Context, host string) (time.Time, error) {
			return time.Now().Add(60 * 24 * time.Hour), nil
		},
		HTTPClient: client,
	})
	if err != nil || !health.OK || !health.CertValid || !health.CaddyActive {
		t.Fatalf("CheckSiteHTTPS inesperado: %+v err=%v", health, err)
	}

	// VP-11: retirar sitio exige escribir exactamente el nombre del sitio.
	if _, err := st.RemoveSite(context.Background(), prof, "mi-sitio", "otro-nombre"); err == nil {
		t.Fatalf("RemoveSite no bloqueó cuando el nombre escrito no coincide")
	}
	remPlan, err := st.RemoveSite(context.Background(), prof, "mi-sitio", "mi-sitio")
	if err != nil || !remPlan.Confirmed {
		t.Fatalf("RemoveSite confirmado falló: %+v err=%v", remPlan, err)
	}

	// VP-10: el rastro de auditoría guarda cada comando remoto sin secretos.
	audit, err := st.ReadAudit(100)
	if err != nil || len(audit) == 0 {
		t.Fatalf("ReadAudit vacío: %v", err)
	}
	rawAudit, _ := os.ReadFile(st.AuditPath())
	if bytes.Contains(rawAudit, []byte("FAKE-PRIV-KEY")) {
		t.Fatalf("el historial de auditoría expuso la clave privada")
	}
}

// TestDeployTriggersRollbackWhenLocalProbeFails verifica que el probe de Caddy
// no tenga un fallback trivial (test -d) y ejecute rollback automático si falla.
func TestDeployTriggersRollbackWhenLocalProbeFails(t *testing.T) {
	var sshCommands []string
	r := &fakeRunner{
		handlers: map[string]func(args []string, stdin io.Reader) ([]byte, error){
			"ssh": func(args []string, stdin io.Reader) ([]byte, error) {
				remoteCmd := args[len(args)-1]
				sshCommands = append(sshCommands, remoteCmd)
				if strings.Contains(remoteCmd, "readlink -f") {
					return []byte("/var/www/prompt2site/mi-sitio/releases/r-prev\n"), nil
				}
				if strings.Contains(remoteCmd, "curl -fsS") {
					return []byte("HTTP 502"), errors.New("exit status 22")
				}
				return []byte("ok\n"), nil
			},
		},
	}
	st := newTestStore(t, r)
	prof, err := st.SaveProfile(ServerProfile{Name: "vps-rb", Host: "203.0.113.11", Port: 22, User: "deploy", KeyRef: SSHKeyRef("vps-rb")})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Secrets.Set(prof.KeyRef, "vps-ssh-ed25519", "FAKE-PRIV-KEY"); err != nil {
		t.Fatal(err)
	}
	if err := st.PinHostIdentity(HostIdentity{
		Host:    prof.Host,
		Port:    prof.Port,
		KeyLine: "203.0.113.11 ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKeyRB",
	}); err != nil {
		t.Fatal(err)
	}

	siteDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<h1>roto</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := st.PrepareDeploy(DeployOptions{Profile: prof, SiteName: "mi-sitio", Domain: "mi.ejemplo.com", SiteDir: siteDir})
	if err != nil {
		t.Fatal(err)
	}
	res, err := st.DeployRelease(context.Background(), DeployOptions{Profile: prof, SiteName: "mi-sitio", Domain: "mi.ejemplo.com", SiteDir: siteDir}, plan)
	if err == nil {
		t.Fatalf("esperaba error cuando falla el probe HTTP local, pero DeployRelease tuvo éxito")
	}
	if !res.RolledBack {
		t.Fatalf("esperaba RolledBack=true tras falla del probe local, obtuve %+v", res)
	}
	joined := strings.Join(sshCommands, "\n")
	if strings.Contains(joined, "|| test -d") {
		t.Fatalf("el probe HTTP aún contiene el fallback inseguro '|| test -d':\n%s", joined)
	}
	if !strings.Contains(joined, "r-prev") {
		t.Fatalf("no se restauró el symlink a r-prev:\n%s", joined)
	}
}

// TestLocalProbeBasicAuthFallbackNoConcatenation evita la regresión donde el
// respaldo HTTPS->HTTP concatenaba "000" + "200" en "HTTP 000200" al fallar
// el puerto 443 en entornos HTTP-only (como el contenedor E2E de CI).
func TestLocalProbeBasicAuthFallbackNoConcatenation(t *testing.T) {
	probe := localProbeCommand("demo.example.com", true)
	if strings.Contains(probe, "|| curl") {
		t.Fatalf("localProbeCommand no debe encadenar ambos curl dentro del mismo $(...): %s", probe)
	}

	shPath, err := exec.LookPath("sh")
	if err != nil && runtime.GOOS == "windows" {
		if _, statErr := os.Stat(`C:\Program Files\Git\bin\sh.exe`); statErr == nil {
			shPath = `C:\Program Files\Git\bin\sh.exe`
			err = nil
		}
	}
	if err != nil {
		t.Skip("sh no está disponible en este entorno")
	}

	cases := []struct {
		name     string
		mockCurl string
		wantOK   bool
		wantOut  string
	}{
		{
			name: "https_refused_http_200",
			mockCurl: `curl() {
				case "$*" in
					*https://*) printf '000'; return 7 ;;
					*) printf '200'; return 0 ;;
				esac
			}`,
			wantOK: true,
		},
		{
			name: "https_401_basic_auth",
			mockCurl: `curl() {
				case "$*" in
					*https://*) printf '401'; return 0 ;;
					*) printf '500'; return 0 ;;
				esac
			}`,
			wantOK: true,
		},
		{
			name: "both_refused_reports_single_000",
			mockCurl: `curl() {
				printf '000'; return 7
			}`,
			wantOK:  false,
			wantOut: "HTTP 000",
		},
		{
			name: "https_502_not_masked_by_http",
			mockCurl: `curl() {
				case "$*" in
					*https://*) printf '502'; return 0 ;;
					*) printf '200'; return 0 ;;
				esac
			}`,
			wantOK:  false,
			wantOut: "HTTP 502",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			script := tc.mockCurl + "\n" + probe
			cmd := exec.Command(shPath, "-c", script)
			out, runErr := cmd.CombinedOutput()
			got := strings.TrimSpace(string(out))
			if tc.wantOK && runErr != nil {
				t.Fatalf("esperaba éxito, falló con %v (salida=%q)", runErr, got)
			}
			if !tc.wantOK {
				if runErr == nil {
					t.Fatalf("esperaba error, pero salió 0 (salida=%q)", got)
				}
				if got != tc.wantOut {
					t.Fatalf("salida=%q, esperaba %q", got, tc.wantOut)
				}
			}
		})
	}

	// Verificar además que DeployRelease con BasicAuthHash emite exactamente el probe seguro.
	var capturedProbe string
	r := &fakeRunner{
		handlers: map[string]func(args []string, stdin io.Reader) ([]byte, error){
			"ssh": func(args []string, stdin io.Reader) ([]byte, error) {
				cmd := args[len(args)-1]
				if strings.Contains(cmd, "http_code") {
					capturedProbe = cmd
				}
				return []byte("ok\n"), nil
			},
		},
	}
	st := newTestStore(t, r)
	prof, err := st.SaveProfile(ServerProfile{Name: "vps-pv2", Host: "203.0.113.20", Port: 22, User: "deploy", KeyRef: SSHKeyRef("vps-pv2")})
	if err != nil {
		t.Fatal(err)
	}
	_ = st.Secrets.Set(prof.KeyRef, "vps-ssh-ed25519", "FAKE-PRIV-KEY")
	_ = st.PinHostIdentity(HostIdentity{Host: prof.Host, Port: prof.Port, KeyLine: "203.0.113.20 ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKeyPV2"})
	siteDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<h1>privado</h1>"), 0o644)
	bcHash, err := HashBcrypt("clave-segura-pv2", 4)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := st.PrepareDeploy(DeployOptions{Profile: prof, SiteName: "priv", Domain: "priv.example.com", SiteDir: siteDir, BasicAuthHash: bcHash})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DeployRelease(context.Background(), DeployOptions{Profile: prof, SiteName: "priv", Domain: "priv.example.com", SiteDir: siteDir, BasicAuthHash: bcHash}, plan); err != nil {
		t.Fatalf("DeployRelease PV-2: %v", err)
	}
	if capturedProbe == "" || strings.Contains(capturedProbe, "|| curl") || !strings.Contains(capturedProbe, `if [ -z "$code" ] || [ "$code" = "000" ]`) {
		t.Fatalf("probe PV-2 inesperado: %q", capturedProbe)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
