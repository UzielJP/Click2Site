package state

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCleanMachineLegacyStateMigration(t *testing.T) {
	// Simular máquina limpia con estado heredado (prompt2site, click2site y
	// fischglas) verificando migración sin pérdida al directorio canónico suiso.
	for _, legacyName := range []string{"prompt2site", "click2site", "fischglas"} {
		t.Run("from-"+legacyName, func(t *testing.T) {
			t.Setenv("SUISO_DIR", "")
			t.Setenv("FISCHGLAS_DIR", "")
			t.Setenv("CLICK2SITE_DIR", "")
			t.Setenv("PROMPT2SITE_DIR", "")

			fakeRoot := t.TempDir()
			var legacyDir, expectedNewDir string
			if runtime.GOOS == "windows" {
				t.Setenv("APPDATA", fakeRoot)
				legacyDir = filepath.Join(fakeRoot, legacyName)
				expectedNewDir = filepath.Join(fakeRoot, "suiso")
			} else {
				t.Setenv("HOME", fakeRoot)
				legacyDir = filepath.Join(fakeRoot, "."+legacyName)
				expectedNewDir = filepath.Join(fakeRoot, ".suiso")
			}

			// Poblar estado heredado: un sitio publicado con su release, secretos y un daemon.json volátil.
			relDir := filepath.Join(legacyDir, "releases", "mi-web", "r-20260101-120000.000000")
			if err := os.MkdirAll(relDir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(relDir, "index.html"), []byte("<h1>Hola v1</h1>"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(legacyDir, "releases", "mi-web", "active"), []byte("r-20260101-120000.000000\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			legacyFile := &File{
				Version: 1,
				path:    filepath.Join(legacyDir, "state.json"),
				Sites: []Site{{
					Name:           "mi-web",
					Folder:         filepath.Join(fakeRoot, "carpeta-web"),
					SiteDir:        filepath.Join(fakeRoot, "carpeta-web", "site"),
					Mode:           "named",
					Port:           8085,
					PublicURL:      "https://demo.example.com",
					TunnelTokenRef: "cf-tunnel-demo",
					Status:         "stopped",
					ReleaseDir:     relDir,
				}},
			}
			if err := legacyFile.Save(); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(legacyDir, "secrets.json"), []byte(`{"cf-tunnel-demo":"secret-value-123"}`), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(legacyDir, "secrets-index.json"), []byte(`[{"name":"cf-tunnel-demo","type":"cloudflare-tunnel"}]`), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(legacyDir, "secrets-file-consent"), []byte("consent-file-0600=true\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			// daemon.json viejo no debe copiarse porque contiene PID/puerto volátiles.
			if err := os.WriteFile(filepath.Join(legacyDir, "daemon.json"), []byte(`{"pid":99999,"port":12345,"token":"old"}`), 0o600); err != nil {
				t.Fatal(err)
			}

			// 1. Dir() debe resolver al directorio canónico fischglas y migrar automáticamente.
			gotDir, err := Dir()
			if err != nil {
				t.Fatalf("Dir(): %v", err)
			}
			if !samePath(gotDir, expectedNewDir) {
				t.Fatalf("Dir() = %q, esperaba %q", gotDir, expectedNewDir)
			}

			// 2. Verificar que state.json se migró y reescribió ReleaseDir al nuevo árbol.
			migrated, err := Load()
			if err != nil {
				t.Fatalf("Load() tras migración: %v", err)
			}
			site, ok := migrated.Get("mi-web")
			if !ok {
				t.Fatalf("el sitio mi-web se perdió tras la migración: %+v", migrated.Sites)
			}
			if !strings.HasPrefix(strings.ToLower(site.ReleaseDir), strings.ToLower(expectedNewDir)) {
				t.Fatalf("ReleaseDir no fue reescrito al nuevo estado: %q", site.ReleaseDir)
			}
			if raw, err := os.ReadFile(filepath.Join(site.ReleaseDir, "index.html")); err != nil || string(raw) != "<h1>Hola v1</h1>" {
				t.Fatalf("release migrada ilegible (%v): %q", err, string(raw))
			}

			// 3. Verificar que las conexiones/secretos y consentimiento se conservaron intactos.
			for _, f := range []string{"secrets.json", "secrets-index.json", "secrets-file-consent"} {
				if _, err := os.Stat(filepath.Join(expectedNewDir, f)); err != nil {
					t.Fatalf("falta archivo de credenciales migrado %s: %v", f, err)
				}
			}

			// 4. daemon.json volátil no debe copiarse.
			if _, err := os.Stat(filepath.Join(expectedNewDir, "daemon.json")); !os.IsNotExist(err) {
				t.Fatalf("daemon.json volátil no debía migrarse")
			}

			// 5. Idempotencia: una segunda llamada no sobrescribe cambios nuevos.
			migrated.Upsert(Site{Name: "segundo-sitio", Mode: "quick", Status: "stopped"})
			if err := migrated.Save(); err != nil {
				t.Fatal(err)
			}
			didMigrate, err := MigrateLegacyDir(legacyDir, expectedNewDir)
			if err != nil || didMigrate {
				t.Fatalf("segunda migración debía ser no-op (didMigrate=%v, err=%v)", didMigrate, err)
			}
			after, err := Load()
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := after.Get("segundo-sitio"); !ok {
				t.Fatalf("la segunda comprobación sobrescribió state.json nuevo")
			}
		})
	}
}
