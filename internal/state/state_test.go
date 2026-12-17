package state

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestLoadSaveRoundtrip(t *testing.T) {
	t.Setenv("PROMPT2SITE_DIR", t.TempDir())
	f, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Sites) != 0 {
		t.Fatalf("sitios = %d", len(f.Sites))
	}
	f.Upsert(Site{Name: "demo", Mode: "quick", Port: 8080, Status: "running", TunnelToken: "secreto"})
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}

	g, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	s, ok := g.Get("demo")
	if !ok || s.Port != 8080 || s.TunnelToken != "secreto" {
		t.Fatalf("sitio = %+v ok=%v", s, ok)
	}
	g.Remove("demo")
	if _, ok := g.Get("demo"); ok {
		t.Fatal("Remove no eliminó el sitio")
	}
}

func TestSavePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("0600 se verifica solo en Unix")
	}
	t.Setenv("PROMPT2SITE_DIR", t.TempDir())
	f, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	f.Upsert(Site{Name: "demo"})
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("permisos = %o, esperaba 600", fi.Mode().Perm())
	}
}

func TestReleasesDirUsesBase(t *testing.T) {
	t.Setenv("PROMPT2SITE_DIR", t.TempDir())
	got, err := ReleasesDir("../subir")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(got) != "subir" {
		t.Fatalf("base = %s", filepath.Base(got))
	}
}

func TestStateBOMCorruptJSONAndUpsertReplace(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLICK2SITE_DIR", dir)

	if target, legacy, err := DefaultDirs(); err != nil || target == "" || legacy == "" {
		t.Fatalf("DefaultDirs: %q %q %v", target, legacy, err)
	}

	p, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	// UTF-8 BOM + version 0 debe normalizarse a version 1.
	bomJSON := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"sites":[{"name":"a","port":1234}]}`)...)
	if err := os.WriteFile(p, bomJSON, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := Load()
	if err != nil || f.Version != 1 || len(f.Sites) != 1 {
		t.Fatalf("Load BOM: %+v err=%v", f, err)
	}
	// Upsert reemplaza el sitio existente.
	f.Upsert(Site{Name: "a", Port: 5678})
	s, ok := f.Get("a")
	if !ok || s.Port != 5678 || len(f.Sites) != 1 {
		t.Fatalf("Upsert replace falló: %+v", f.Sites)
	}
	// Save desde File con path vacío usa Path() por defecto.
	emptyPathFile := &File{Version: 1, Sites: f.Sites}
	if err := emptyPathFile.Save(); err != nil {
		t.Fatalf("Save sin path: %v", err)
	}

	// JSON corrupto debe devolver error.
	if err := os.WriteFile(p, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil {
		t.Fatal("Load debía fallar con JSON corrupto")
	}
}
