package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTemplatesCLIAndSQLiteSeparateConfirmation verifica `templates --json` (AP-4)
// y la confirmación aparte obligatoria al publicar una base SQLite (PL-15).
func TestTemplatesCLIAndSQLiteSeparateConfirmation(t *testing.T) {
	stateDir := startCLITestDaemon(t)

	// 1. `prompt2site templates --json` devuelve las 20 plantillas con schemaVersion.
	code, out, errOut := runCLI(t, stateDir, "templates", "--json")
	if code != ExitOK {
		t.Fatalf("templates --json = %d (stderr: %s)", code, errOut)
	}
	for _, tpl := range []string{`"static"`, `"notebook-viewer"`, `"code-viewer"`, `"before-after"`, `"api-docs"`, `"3d-viewer"`, `"sqlite-studio"`, `"retro-emulator"`, `"app-bundle"`} {
		if !strings.Contains(out, tpl) {
			t.Errorf("templates --json no incluyó %s", tpl)
		}
	}

	// 2. Publicar una carpeta con base SQLite: incluso con --yes, sin --allow-public-db
	// debe exigir confirmación aparte (código 2, requiresSqliteConfirmation:true).
	proj := t.TempDir()
	dbHeader := append([]byte("SQLite format 3\x00"), make([]byte, 84)...)
	if err := os.WriteFile(filepath.Join(proj, "clientes.sqlite"), dbHeader, 0o644); err != nil {
		t.Fatal(err)
	}

	code, out, _ = runCLI(t, stateDir, "publish", proj, "--name", "mi-db", "--yes", "--json")
	if code != ExitNeedConfirm || !strings.Contains(out, `"requiresSqliteConfirmation": true`) {
		t.Fatalf("esperaba código 2 con requiresSqliteConfirmation sin --allow-public-db, code=%d out=%s", code, out)
	}

	// Con --yes y --allow-public-db sí permite publicar.
	code, out, errOut = runCLI(t, stateDir, "publish", proj, "--name", "mi-db", "--yes", "--allow-public-db", "--json")
	if code != ExitOK {
		t.Fatalf("publish SQLite con --allow-public-db = %d (out=%s err=%s)", code, out, errOut)
	}
}
