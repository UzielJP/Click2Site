package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"click2site/internal/release"
	"click2site/internal/state"
)

func TestCLIRollbackExitCodesAndJSON(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("CLICK2SITE_DIR", stateDir)
	t.Setenv("PROMPT2SITE_DIR", "")

	siteDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<h1>v1</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	store := &release.Store{Dir: filepath.Join(stateDir, "releases", "web-cli")}
	sum1, err := store.Publish(siteDir, release.Options{})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(25 * time.Millisecond)
	if err := os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<h1>v2</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	sum2, err := store.Publish(siteDir, release.Options{})
	if err != nil {
		t.Fatal(err)
	}
	st, err := state.Load()
	if err != nil {
		t.Fatal(err)
	}
	st.Upsert(state.Site{
		Name:       "web-cli",
		Folder:     siteDir,
		SiteDir:    siteDir,
		Mode:       "quick",
		Port:       8099,
		PublicURL:  "https://demo.trycloudflare.com",
		Status:     "stopped",
		ReleaseDir: sum2.ReleaseDir,
	})
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}

	// 1. Sitio inexistente -> código 1
	var out, errBuf bytes.Buffer
	code := Run([]string{"rollback", "no-existe", "--json"}, &out, &errBuf)
	if code != ExitError {
		t.Fatalf("sitio inexistente: code=%d, esperaba 1; out=%s", code, out.String())
	}

	// 2. Sin --yes -> código 2 con lista de releases y targetRelease = v1
	out.Reset()
	errBuf.Reset()
	code = Run([]string{"rollback", "web-cli", "--json"}, &out, &errBuf)
	if code != ExitNeedConfirm {
		t.Fatalf("sin --yes: code=%d, esperaba 2; out=%s err=%s", code, out.String(), errBuf.String())
	}
	var preview struct {
		SchemaVersion        int                     `json:"schemaVersion"`
		TargetRelease        string                  `json:"targetRelease"`
		RequiresConfirmation bool                    `json:"requiresConfirmation"`
		Releases             []release.ReleaseRecord `json:"releases"`
	}
	if err := json.Unmarshal(out.Bytes(), &preview); err != nil {
		t.Fatalf("JSON inválido: %v\nraw=%s", err, out.String())
	}
	if preview.SchemaVersion != 1 || !preview.RequiresConfirmation || len(preview.Releases) != 2 {
		t.Fatalf("preview inesperado: %+v", preview)
	}
	if preview.TargetRelease != filepath.Base(sum1.ReleaseDir) {
		t.Fatalf("TargetRelease = %q, esperaba %q", preview.TargetRelease, filepath.Base(sum1.ReleaseDir))
	}

	// 3. Con --yes -> código 0 y el puntero activo vuelve a v1
	out.Reset()
	errBuf.Reset()
	code = Run([]string{"rollback", "web-cli", "--release", preview.TargetRelease, "--yes", "--json"}, &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("con --yes: code=%d, esperaba 0; out=%s err=%s", code, out.String(), errBuf.String())
	}
	if got := store.ActiveDir(); got != sum1.ReleaseDir {
		t.Fatalf("ActiveDir = %q, esperaba %q", got, sum1.ReleaseDir)
	}
	raw, err := os.ReadFile(filepath.Join(store.ActiveDir(), "index.html"))
	if err != nil || string(raw) != "<h1>v1</h1>" {
		t.Fatalf("contenido tras rollback inesperado: %q (%v)", string(raw), err)
	}
}
