package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDNSAndVPSCLICommands verifica las rutas CLI de Hito 5 (DN-1..DN-4 y VP-1..VP-11).
func TestDNSAndVPSCLICommands(t *testing.T) {
	stateDir := t.TempDir()

	// DN-1: guía de registros DNS con explicación de proxy Cloudflare.
	code, out, errOut := runCLI(t, stateDir, "dns", "guide", "--domain", "app.ejemplo.com", "--ipv4", "203.0.113.10", "--json")
	if code != ExitOK {
		t.Fatalf("dns guide = %d (stderr: %s)", code, errOut)
	}
	if !strings.Contains(out, `"203.0.113.10"`) || !strings.Contains(out, "nube gris") {
		t.Fatalf("dns guide incompleto: %s", out)
	}

	// DN-4: cf-create sin --yes devuelve código 2.
	code, out, _ = runCLI(t, stateDir, "dns", "cf-create", "--zone-id", "z1", "--type", "A", "--name", "app.ejemplo.com", "--content", "203.0.113.10", "--json")
	if code != ExitNeedConfirm || !strings.Contains(out, `"requiresConfirmation": true`) {
		t.Fatalf("dns cf-create sin --yes = %d out=%s", code, out)
	}

	// VP-1: registrar servidor y listar sin secretos.
	code, out, errOut = runCLI(t, stateDir, "vps", "add", "--name", "mi-vps", "--host", "203.0.113.10", "--port", "22", "--user", "deploy", "--json")
	if code != ExitOK {
		t.Fatalf("vps add = %d (stderr: %s)", code, errOut)
	}
	code, out, _ = runCLI(t, stateDir, "vps", "list", "--json")
	if code != ExitOK || !strings.Contains(out, `"mi-vps"`) {
		t.Fatalf("vps list = %d out=%s", code, out)
	}

	// VP-4: bootstrap sin --yes muestra script completo y sale con código 2.
	code, out, _ = runCLI(t, stateDir, "vps", "bootstrap", "--server", "mi-vps", "--json")
	if code != ExitNeedConfirm || !strings.Contains(out, "caddy") || !strings.Contains(out, "sudoers.d/prompt2site-deploy") {
		t.Fatalf("vps bootstrap sin --yes = %d out=%s", code, out)
	}

	// VP-6: vps deploy sin --yes congela release, escanea secretos y muestra Caddyfile + código 2.
	proj := t.TempDir()
	siteDir := filepath.Join(proj, "site")
	if err := os.MkdirAll(siteDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<h1>hola</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runCLI(t, stateDir, "vps", "deploy", proj, "--server", "mi-vps", "--site", "demo", "--domain", "demo.ejemplo.com", "--json")
	if code != ExitNeedConfirm || !strings.Contains(out, "demo.ejemplo.com {") {
		t.Fatalf("vps deploy sin --yes = %d out=%s err=%s", code, out, errOut)
	}

	// VP-8: vps rollback sin --yes pide confirmación (código 2).
	code, out, _ = runCLI(t, stateDir, "vps", "rollback", "--server", "mi-vps", "--site", "demo", "--release", "r-20261210-120000.000000", "--json")
	if code != ExitNeedConfirm {
		t.Fatalf("vps rollback sin --yes = %d, esperaba 2 (%s)", code, out)
	}

	// VP-11: vps remove sin --confirm-name exacto devuelve código 2 y lista rutas a borrar.
	code, out, _ = runCLI(t, stateDir, "vps", "remove", "--server", "mi-vps", "--site", "demo", "--json")
	if code != ExitNeedConfirm || !strings.Contains(out, "/var/www/prompt2site/demo") {
		t.Fatalf("vps remove sin confirmar = %d out=%s", code, out)
	}
}
