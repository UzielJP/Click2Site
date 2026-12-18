package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"click2site/internal/state"
)

// TestCleanMachineMigrationAndLegacyBinaryWarning verifica EX-1 en máquina limpia:
//  1. Compila ambos binarios (`click2site` y el alias temporal `prompt2site`).
//  2. Crea únicamente un directorio heredado `prompt2site` con sitios y conexiones.
//  3. Comprueba que `click2site` migra el estado sin perder sitios ni conexiones.
//  4. Comprueba que el binario viejo `prompt2site` sigue funcionando con advertencia
//     en stderr sin corromper la salida `--json` en stdout.
func TestCleanMachineMigrationAndLegacyBinaryWarning(t *testing.T) {
	if testing.Short() {
		t.Skip("omitido con -short")
	}
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	binDir := t.TempDir()
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	fischBin := filepath.Join(binDir, "fischglas"+ext)
	newBin := filepath.Join(binDir, "click2site"+ext)
	oldBin := filepath.Join(binDir, "prompt2site"+ext)

	build := func(outPath, pkg string) {
		t.Helper()
		cmd := exec.Command("go", "build", "-o", outPath, pkg)
		cmd.Dir = repoRoot
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go build %s: %v\n%s", pkg, err, string(out))
		}
	}
	build(fischBin, "./cmd/fischglas")
	build(newBin, "./cmd/click2site")
	build(oldBin, "./cmd/prompt2site")

	// Simular máquina limpia con solo el directorio de estado previo de click2site.
	fakeRoot := t.TempDir()
	var legacyDir, newStateDir string
	if runtime.GOOS == "windows" {
		legacyDir = filepath.Join(fakeRoot, "click2site")
		newStateDir = filepath.Join(fakeRoot, "fischglas")
	} else {
		legacyDir = filepath.Join(fakeRoot, ".click2site")
		newStateDir = filepath.Join(fakeRoot, ".fischglas")
	}
	relDir := filepath.Join(legacyDir, "releases", "sitio-viejo", "r-20260102-100000.000000")
	if err := os.MkdirAll(relDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(relDir, "index.html"), []byte("<h1>Sitio migrado</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	stJSON, _ := json.MarshalIndent(state.File{
		Version: 1,
		Sites: []state.Site{{
			Name:           "sitio-viejo",
			Folder:         filepath.Join(fakeRoot, "mi-carpeta"),
			SiteDir:        filepath.Join(fakeRoot, "mi-carpeta", "site"),
			Mode:           "named",
			Port:           8091,
			PublicURL:      "https://viejo.example.com",
			TunnelTokenRef: "cf-migrado",
			Status:         "stopped",
			ReleaseDir:     relDir,
		}},
	}, "", "  ")
	if err := os.WriteFile(filepath.Join(legacyDir, "state.json"), stJSON, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "secrets.json"), []byte(`{"cf-migrado":"tok-super-secreto"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "secrets-index.json"), []byte(`[{"name":"cf-migrado","type":"cloudflare-tunnel"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "secrets-file-consent"), []byte("consent-file-0600=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cleanEnv := func(extra ...string) []string {
		var env []string
		for _, kv := range os.Environ() {
			up := strings.ToUpper(kv)
			if strings.HasPrefix(up, "FISCHGLAS_DIR=") || strings.HasPrefix(up, "CLICK2SITE_DIR=") || strings.HasPrefix(up, "PROMPT2SITE_DIR=") ||
				strings.HasPrefix(up, "APPDATA=") || strings.HasPrefix(up, "HOME=") {
				continue
			}
			env = append(env, kv)
		}
		if runtime.GOOS == "windows" {
			env = append(env, "APPDATA="+fakeRoot)
		} else {
			env = append(env, "HOME="+fakeRoot)
		}
		return append(env, extra...)
	}

	// 1. Ejecutar `fischglas templates --json` y `fischglas vps list --json` dispara la migración automática a fischglas.
	cmdNew := exec.Command(fischBin, "templates", "--json")
	cmdNew.Env = cleanEnv()
	var newOut, newErr bytes.Buffer
	cmdNew.Stdout = &newOut
	cmdNew.Stderr = &newErr
	if err := cmdNew.Run(); err != nil {
		t.Fatalf("fischglas templates falló: %v\nstderr=%s", err, newErr.String())
	}

	cmdMig := exec.Command(fischBin, "vps", "list", "--json")
	cmdMig.Env = cleanEnv()
	if out, err := cmdMig.CombinedOutput(); err != nil {
		t.Fatalf("fischglas vps list (disparador de migración) falló: %v\n%s", err, string(out))
	}

	// Confirmar que el alias `click2site` también funciona sin romper JSON usando el estado migrado.
	cmdAlias := exec.Command(newBin, "connections", "list", "--json")
	cmdAlias.Env = cleanEnv("FISCHGLAS_DIR=" + newStateDir)
	if out, err := cmdAlias.CombinedOutput(); err != nil || !strings.Contains(string(out), `"cf-migrado"`) {
		t.Fatalf("alias click2site falló tras migrar a fischglas: %v\n%s", err, string(out))
	}

	// Confirmar que el directorio `click2site` fue creado con el sitio y las conexiones migradas.
	migratedStateRaw, err := os.ReadFile(filepath.Join(newStateDir, "state.json"))
	if err != nil {
		t.Fatalf("no se migró state.json a %s: %v", newStateDir, err)
	}
	var migratedState state.File
	if err := json.Unmarshal(migratedStateRaw, &migratedState); err != nil {
		t.Fatal(err)
	}
	migratedSite, ok := migratedState.Get("sitio-viejo")
	if !ok {
		t.Fatalf("sitio-viejo no figura en state.json migrado: %+v", migratedState.Sites)
	}
	if !strings.HasPrefix(strings.ToLower(migratedSite.ReleaseDir), strings.ToLower(newStateDir)) {
		t.Fatalf("ReleaseDir no apunta al nuevo estado: %q", migratedSite.ReleaseDir)
	}
	if _, err := os.Stat(filepath.Join(migratedSite.ReleaseDir, "index.html")); err != nil {
		t.Fatalf("archivo de release migrado faltante: %v", err)
	}

	// Comprobar `connections list --json` usando el estado migrado (aislado del llavero real).
	cmdConn := exec.Command(newBin, "connections", "list", "--json")
	cmdConn.Env = cleanEnv("CLICK2SITE_DIR=" + newStateDir)
	var connOut, connErr bytes.Buffer
	cmdConn.Stdout = &connOut
	cmdConn.Stderr = &connErr
	if err := cmdConn.Run(); err != nil {
		t.Fatalf("click2site connections list falló: %v\nstderr=%s", err, connErr.String())
	}
	if !strings.Contains(connOut.String(), `"cf-migrado"`) || !strings.Contains(connOut.String(), `"sitio-viejo"`) {
		t.Fatalf("connections list no devolvió la conexión y sitio migrados: %s", connOut.String())
	}
	if strings.Contains(connOut.String(), "tok-super-secreto") {
		t.Fatalf("connections list filtró el valor del secreto en stdout")
	}

	// 2. El binario viejo `prompt2site` sigue funcionando, devuelve JSON limpio en stdout y avisa en stderr.
	cmdOld := exec.Command(oldBin, "connections", "list", "--json")
	cmdOld.Env = cleanEnv("CLICK2SITE_DIR=" + newStateDir)
	var oldOut, oldErr bytes.Buffer
	cmdOld.Stdout = &oldOut
	cmdOld.Stderr = &oldErr
	if err := cmdOld.Run(); err != nil {
		t.Fatalf("binario heredado prompt2site falló: %v\nstderr=%s", err, oldErr.String())
	}
	if !strings.Contains(strings.ToLower(oldErr.String()), "click2site") {
		t.Fatalf("el binario heredado prompt2site no imprimió advertencia en stderr: %q", oldErr.String())
	}
	var parsedOld map[string]any
	if err := json.Unmarshal(oldOut.Bytes(), &parsedOld); err != nil {
		t.Fatalf("stdout --json del binario heredado quedó corrompido: %v\nraw=%s", err, oldOut.String())
	}
}
