package templates

import (
	"io/fs"
	"strings"
	"testing"
)

func TestListReturnsEmbeddedTemplates(t *testing.T) {
	list, err := List()
	if err != nil {
		t.Fatalf("List() falló: %v", err)
	}
	required := []string{
		"audio-player", "changelog", "data-explorer", "docs",
		"file-gallery", "kanban", "landing", "link-hub",
		"photo-wall", "slides", "static", "wasm-games",
	}
	got := map[string]TemplateMeta{}
	for _, tmpl := range list {
		got[tmpl.Name] = tmpl
		if tmpl.DisplayName == "" || tmpl.Description == "" {
			t.Errorf("template %q tiene metadatos incompletos: %+v", tmpl.Name, tmpl)
		}
	}
	for _, name := range required {
		if _, ok := got[name]; !ok {
			t.Errorf("falta el template esperado %q en List()", name)
		}
	}
}

func TestGetWasmGames(t *testing.T) {
	meta, err := Get("wasm-games")
	if err != nil {
		t.Fatalf("Get(wasm-games) falló: %v", err)
	}
	if meta.Name != "wasm-games" || meta.Version != 1 {
		t.Errorf("meta inesperado: %+v", meta)
	}
	if meta.Prompt2siteConfig.Headers["Cross-Origin-Opener-Policy"] != "same-origin" {
		t.Errorf("falta header COOP en wasm-games: %+v", meta.Prompt2siteConfig.Headers)
	}
	if meta.Prompt2siteConfig.Headers["Cross-Origin-Embedder-Policy"] != "require-corp" {
		t.Errorf("falta header COEP en wasm-games: %+v", meta.Prompt2siteConfig.Headers)
	}
}

func TestGetNonExistent(t *testing.T) {
	if _, err := Get("inexistente"); err == nil {
		t.Fatal("esperaba error para template inexistente")
	}
}

func TestFilesContainsRequiredAssets(t *testing.T) {
	names := []string{
		"file-gallery", "photo-wall", "landing", "docs", "wasm-games",
		"audio-player", "data-explorer", "slides", "changelog", "kanban", "link-hub",
	}
	requiredFiles := []string{"template.json", "index.html", "style.css", "app.js", "reset.css", "utils.js"}

	for _, name := range names {
		tFS, err := Files(name)
		if err != nil {
			t.Fatalf("Files(%q) falló: %v", name, err)
		}
		for _, req := range requiredFiles {
			data, err := fs.ReadFile(tFS, req)
			if err != nil {
				t.Errorf("template %q no contiene %q: %v", name, req, err)
				continue
			}
			if len(data) == 0 {
				t.Errorf("template %q tiene archivo %q vacío", name, req)
			}
		}
	}
}

func TestSharedAssetsExposeP2SAndCSSAliases(t *testing.T) {
	tFS, err := Files("link-hub")
	if err != nil {
		t.Fatalf("Files(link-hub): %v", err)
	}
	utilsRaw, err := fs.ReadFile(tFS, "utils.js")
	if err != nil {
		t.Fatalf("leer utils.js: %v", err)
	}
	utils := string(utilsRaw)
	for _, sym := range []string{"Prompt2siteUtils", "global.P2S", "initTheme", "renderMarkdown", "parseMarkdown", "loadContent", "escapeHtml", "sanitizeUrl", "formatBytes"} {
		if !strings.Contains(utils, sym) {
			t.Errorf("utils.js no expone %q", sym)
		}
	}

	cssRaw, err := fs.ReadFile(tFS, "reset.css")
	if err != nil {
		t.Fatalf("leer reset.css: %v", err)
	}
	css := string(cssRaw)
	for _, tok := range []string{"--surface:", "--fg:", "--muted:"} {
		if !strings.Contains(css, tok) {
			t.Errorf("reset.css no define el alias CSS %q", tok)
		}
	}
}

func TestOverlayFSAndInvalidTemplateNames(t *testing.T) {
	for _, bad := range []string{"", "_shared", "../docs", `a\b`} {
		if _, err := Get(bad); err == nil {
			t.Errorf("Get(%q) debía fallar", bad)
		}
		if _, err := Files(bad); err == nil {
			t.Errorf("Files(%q) debía fallar", bad)
		}
	}

	tFS, err := Files("docs")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tFS.Open("../escape"); err == nil {
		t.Fatal("Open con ruta inválida debía fallar")
	}
	entries, err := fs.ReadDir(tFS, ".")
	if err != nil || len(entries) < 4 {
		t.Fatalf("ReadDir(.): len=%d err=%v", len(entries), err)
	}
	f, err := tFS.Open(".")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.IsDir() || fi.Name() != "." || fi.Size() != 0 || fi.Mode() == 0 || fi.Sys() != nil {
		t.Fatalf("Stat(.) inesperado: %+v err=%v", fi, err)
	}
	_ = fi.ModTime()
	if _, err := f.Read(make([]byte, 4)); err == nil {
		t.Fatal("Read en directorio debía fallar")
	}
	rdf := f.(fs.ReadDirFile)
	part1, err := rdf.ReadDir(2)
	if err != nil || len(part1) != 2 {
		t.Fatalf("ReadDir(2): len=%d err=%v", len(part1), err)
	}
	rest, err := rdf.ReadDir(-1)
	if err != nil || len(rest) == 0 {
		t.Fatalf("ReadDir(-1): len=%d err=%v", len(rest), err)
	}
	eofPart, err := rdf.ReadDir(2)
	if err != nil || len(eofPart) != 0 {
		t.Fatalf("ReadDir tras fin: len=%d err=%v", len(eofPart), err)
	}
}
