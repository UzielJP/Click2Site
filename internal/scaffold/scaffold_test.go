package scaffold

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"click2site/internal/inspect"
	"click2site/internal/server"
)

func createAssets(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, data := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestScaffoldWasmGames(t *testing.T) {
	dir := t.TempDir()
	createAssets(t, dir, map[string]string{
		"doom.wasm":        "\x00asm\x01\x00\x00\x00",
		"doom.js":          "console.log('doom');",
		"snake/index.html": "<html><body>Snake</body></html>",
		"snake/snake.wasm": "\x00asm\x01\x00\x00\x00",
	})

	res, err := Run(Options{SourceDir: dir})
	if err != nil {
		t.Fatalf("Run() falló: %v", err)
	}
	if res.Template != "wasm-games" {
		t.Errorf("Template = %q, esperaba wasm-games", res.Template)
	}

	c, err := inspect.LoadContent(res.ContentPath)
	if err != nil {
		t.Fatalf("LoadContent falló: %v", err)
	}
	if len(c.Items) != 2 {
		t.Errorf("Items = %d, esperaba 2", len(c.Items))
	}

	cfg, err := server.LoadSiteConfig(res.ConfigPath)
	if err != nil {
		t.Fatalf("LoadSiteConfig falló: %v", err)
	}
	if cfg.Headers["Cross-Origin-Opener-Policy"] != "same-origin" {
		t.Errorf("COOP header faltante: %+v", cfg.Headers)
	}
	if cfg.Headers["Cross-Origin-Embedder-Policy"] != "require-corp" {
		t.Errorf("COEP header faltante: %+v", cfg.Headers)
	}
}

func TestScaffoldPhotoWallExplicit(t *testing.T) {
	dir := t.TempDir()
	createAssets(t, dir, map[string]string{
		"foto1.jpg": "JPG1",
		"foto2.png": "PNG2",
	})

	res, err := Run(Options{
		SourceDir: dir,
		Template:  "photo-wall",
	})
	if err != nil {
		t.Fatalf("Run() falló: %v", err)
	}
	if res.Template != "photo-wall" {
		t.Errorf("Template = %q, esperaba photo-wall", res.Template)
	}
	if len(res.Warnings) != 0 {
		t.Errorf("Warnings inesperados: %v", res.Warnings)
	}
}

func TestScaffoldWasmOnNonWasmProducesWarning(t *testing.T) {
	dir := t.TempDir()
	createAssets(t, dir, map[string]string{
		"nota.md": "# Hola",
	})

	res, err := Run(Options{
		SourceDir: dir,
		Template:  "wasm-games",
	})
	if err != nil {
		t.Fatalf("Run() no debía fallar con template forzado: %v", err)
	}
	if len(res.Warnings) == 0 {
		t.Error("esperaba warning al forzar wasm-games sobre carpeta sin .wasm")
	}
}

func TestScaffoldExistingSiteAndForce(t *testing.T) {
	t.Setenv("PROMPT2SITE_DIR", t.TempDir())
	dir := t.TempDir()
	createAssets(t, dir, map[string]string{
		"doc.md": "# Doc",
	})

	if _, err := Run(Options{SourceDir: dir}); err != nil {
		t.Fatalf("primer Run() falló: %v", err)
	}
	// Personalizar site/index.html antes de --force.
	customHTML := "<html><body>Mi cambio manual</body></html>"
	if err := os.WriteFile(filepath.Join(dir, "site", "index.html"), []byte(customHTML), 0o644); err != nil {
		t.Fatal(err)
	}

	// Segundo Run sin Force -> respalda automáticamente fuera del proyecto y regenera sin error.
	resAuto, err := Run(Options{SourceDir: dir, Force: false})
	if err != nil {
		t.Fatalf("segundo Run() automático falló: %v", err)
	}
	if resAuto.BackupDir == "" {
		t.Fatal("segundo Run() automático no devolvió BackupDir")
	}
	if strings.HasPrefix(resAuto.BackupDir, dir) {
		t.Fatalf("BackupDir %q debería quedar fuera de la carpeta del proyecto %q", resAuto.BackupDir, dir)
	}
	backedUp, err := os.ReadFile(filepath.Join(resAuto.BackupDir, "index.html"))
	if err != nil || string(backedUp) != customHTML {
		t.Fatalf("backup automático de index.html = %q (err %v), esperaba %q", backedUp, err, customHTML)
	}

	// Con Force: true -> también sigue guardando copia de respaldo y sobrescribiendo limpiamente.
	res, err := Run(Options{SourceDir: dir, Force: true})
	if err != nil {
		t.Fatalf("Run(Force: true) falló: %v", err)
	}
	if res.BackupDir == "" {
		t.Fatal("scaffold --force no devolvió BackupDir")
	}
}

// TestScaffoldSyncPreservesEditsAndReportsDiff verifica MS-6:
// Sync muestra qué se agregó/cambió/quitó antes de aplicar y, al aplicar,
// preserva HTML, CSS, JS, títulos y descripciones editados por el usuario.
func TestScaffoldSyncPreservesEditsAndReportsDiff(t *testing.T) {
	dir := t.TempDir()
	createAssets(t, dir, map[string]string{
		"a.jpg": "IMG-A-V1",
		"b.jpg": "IMG-B-V1",
	})

	res, err := Run(Options{SourceDir: dir, Template: "photo-wall"})
	if err != nil {
		t.Fatal(err)
	}

	// Personalizar HTML, CSS, JS y textos de content.json.
	siteDir := res.OutputDir
	customHTML := "<!doctype html><html><body>MI HTML PERSONALIZADO</body></html>"
	customCSS := "body { background: #123456; }"
	customJS := "// mi JS personalizado"
	_ = os.WriteFile(filepath.Join(siteDir, "index.html"), []byte(customHTML), 0o644)
	_ = os.WriteFile(filepath.Join(siteDir, "style.css"), []byte(customCSS), 0o644)
	_ = os.WriteFile(filepath.Join(siteDir, "app.js"), []byte(customJS), 0o644)

	c, err := inspect.LoadContent(res.ContentPath)
	if err != nil {
		t.Fatal(err)
	}
	c.Title = "Mi Galería Editada"
	c.Description = "Descripción escrita a mano"
	for i := range c.Items {
		if c.Items[i].Entry == "assets/a.jpg" {
			c.Items[i].Name = "Foto A Renombrada"
			c.Items[i].Description = "Nota personal de la foto A"
		}
	}
	raw, _ := os.ReadFile(res.ContentPath)
	_ = raw
	editedJSON := strings.ReplaceAll(
		strings.ReplaceAll(
			strings.ReplaceAll(string(mustJSON(t, c)), "\r\n", "\n"),
			"", "",
		),
		"", "",
	)
	if err := os.WriteFile(res.ContentPath, []byte(editedJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	// Cambios en la carpeta fuente: modificar a.jpg, quitar b.jpg, agregar c.jpg.
	_ = os.WriteFile(filepath.Join(dir, "a.jpg"), []byte("IMG-A-V2-UPDATED"), 0o644)
	_ = os.Remove(filepath.Join(dir, "b.jpg"))
	_ = os.WriteFile(filepath.Join(dir, "c.jpg"), []byte("IMG-C-NEW"), 0o644)

	// 1. Previsualización (Apply: false): muestra diff sin tocar site/.
	preview, err := Sync(SyncOptions{SourceDir: dir, Apply: false})
	if err != nil {
		t.Fatalf("Sync preview: %v", err)
	}
	if preview.Applied {
		t.Fatal("Apply:false no debería marcar Applied=true")
	}
	if strings.Join(preview.Added, ",") != "c.jpg" ||
		strings.Join(preview.Modified, ",") != "a.jpg" ||
		strings.Join(preview.Removed, ",") != "b.jpg" {
		t.Fatalf("diff inesperado: added=%v modified=%v removed=%v", preview.Added, preview.Modified, preview.Removed)
	}
	if _, err := os.Stat(filepath.Join(siteDir, "assets", "c.jpg")); !os.IsNotExist(err) {
		t.Fatal("Apply:false no debía copiar c.jpg todavía")
	}

	// 2. Aplicar (Apply: true): actualiza archivos y content.json respetando cambios manuales.
	applied, err := Sync(SyncOptions{SourceDir: dir, Apply: true})
	if err != nil {
		t.Fatalf("Sync apply: %v", err)
	}
	if !applied.Applied {
		t.Fatal("esperaba Applied=true")
	}

	// HTML, CSS y JS editados deben seguir intactos.
	for name, want := range map[string]string{
		"index.html": customHTML,
		"style.css":  customCSS,
		"app.js":     customJS,
	} {
		got, err := os.ReadFile(filepath.Join(siteDir, name))
		if err != nil || string(got) != want {
			t.Errorf("%s fue sobrescrito: got %q, want %q", name, got, want)
		}
	}

	// Assets sincronizados.
	if gotA, _ := os.ReadFile(filepath.Join(siteDir, "assets", "a.jpg")); string(gotA) != "IMG-A-V2-UPDATED" {
		t.Errorf("a.jpg no se actualizó: %q", gotA)
	}
	if _, err := os.Stat(filepath.Join(siteDir, "assets", "c.jpg")); err != nil {
		t.Errorf("c.jpg no se copió: %v", err)
	}
	if _, err := os.Stat(filepath.Join(siteDir, "assets", "b.jpg")); !os.IsNotExist(err) {
		t.Errorf("b.jpg debería haberse quitado de site/assets/")
	}

	// content.json conserva títulos y descripciones editadas e incorpora c.jpg.
	merged, err := inspect.LoadContent(res.ContentPath)
	if err != nil {
		t.Fatal(err)
	}
	if merged.Title != "Mi Galería Editada" || merged.Description != "Descripción escrita a mano" {
		t.Errorf("título/descripción del sitio no se conservaron: %q / %q", merged.Title, merged.Description)
	}
	if len(merged.Items) != 2 {
		t.Fatalf("len(Items) = %d, esperaba 2 (a.jpg y c.jpg)", len(merged.Items))
	}
	var foundA, foundC bool
	for _, it := range merged.Items {
		if it.Entry == "assets/a.jpg" {
			foundA = true
			if it.Name != "Foto A Renombrada" || it.Description != "Nota personal de la foto A" {
				t.Errorf("metadatos editados de a.jpg perdidos: %+v", it)
			}
		}
		if it.Entry == "assets/c.jpg" {
			foundC = true
		}
	}
	if !foundA || !foundC {
		t.Fatalf("items esperados faltantes (foundA=%v, foundC=%v): %+v", foundA, foundC, merged.Items)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	out, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestScaffoldCustomContentBrokenPath(t *testing.T) {
	dir := t.TempDir()
	createAssets(t, dir, map[string]string{
		"foto.jpg": "JPG",
	})

	customContentPath := filepath.Join(t.TempDir(), "custom-content.json")
	brokenJSON := `{
		"version": 1,
		"template": "photo-wall",
		"title": "Test",
		"items": [
			{
				"id": "rota",
				"name": "Ruta Rota",
				"entry": "assets/no-existe.jpg",
				"type": "image"
			}
		]
	}`
	if err := os.WriteFile(customContentPath, []byte(brokenJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := Run(Options{
		SourceDir:   dir,
		Template:    "photo-wall",
		ContentJSON: customContentPath,
	})
	if err == nil || !strings.Contains(err.Error(), "no-existe.jpg") {
		t.Fatalf("esperaba error de validación por ruta rota en content.json, obtuvo: %v", err)
	}
}

// TestScaffoldExcludesOversizedFilesWithoutBrokenLinks verifica MS-7:
// scaffold avisa de archivos grandes y no los enlaza en content.json ni deja
// enlaces rotos.
func TestScaffoldExcludesOversizedFilesWithoutBrokenLinks(t *testing.T) {
	dir := t.TempDir()
	createAssets(t, dir, map[string]string{
		"ok.jpg":     "JPG",
		"grande.mp4": strings.Repeat("v", 2048),
	})

	res, err := Run(Options{SourceDir: dir, MaxFileSize: 1024})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	c, err := inspect.LoadContent(res.ContentPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range c.Items {
		if strings.Contains(it.Entry, "grande.mp4") {
			t.Fatalf("content.json enlazó archivo grande excluido: %+v", it)
		}
	}
	if _, err := os.Stat(filepath.Join(res.OutputDir, "assets", "grande.mp4")); !os.IsNotExist(err) {
		t.Fatal("grande.mp4 no debía copiarse a site/assets/")
	}
	joined := strings.Join(res.Warnings, "\n")
	if !strings.Contains(joined, "grande.mp4") || !strings.Contains(joined, "--max-file-size") {
		t.Fatalf("Warnings de scaffold no mencionan grande.mp4 / --max-file-size: %v", res.Warnings)
	}
}

// TestScaffoldStaticRawCopyAndOptions verifica PL-2: copia la web tal cual sin
// envolverla, aplica --spa y --clean-urls, y avisa por package.json.
func TestScaffoldStaticRawCopyAndOptions(t *testing.T) {
	dir := t.TempDir()
	origHTML := "<!doctype html><html><body><h1>Sitio Propio</h1><link rel=\"stylesheet\" href=\"css/app.css\"></body></html>"
	createAssets(t, dir, map[string]string{
		"index.html":   origHTML,
		"css/app.css":  "h1 { color: red; }",
		"package.json": `{"name":"unbuilt"}`,
	})

	res, err := Run(Options{SourceDir: dir, SPA: true, CleanURLs: true})
	if err != nil {
		t.Fatalf("Run static: %v", err)
	}
	if res.Template != "static" {
		t.Fatalf("Template = %q, esperaba static", res.Template)
	}
	gotHTML, err := os.ReadFile(filepath.Join(res.OutputDir, "index.html"))
	if err != nil || string(gotHTML) != origHTML {
		t.Fatalf("index.html fue alterado: %q", string(gotHTML))
	}
	if _, err := os.Stat(filepath.Join(res.OutputDir, "css", "app.css")); err != nil {
		t.Fatalf("falta css/app.css copiado sin envolver: %v", err)
	}
	if _, err := os.Stat(filepath.Join(res.OutputDir, "content.json")); !os.IsNotExist(err) {
		t.Fatal("static no debía crear content.json envolvente")
	}
	cfg, err := server.LoadSiteConfig(res.ConfigPath)
	if err != nil || !cfg.SPA || !cfg.CleanURLs {
		t.Fatalf("config static inesperada: %+v (err %v)", cfg, err)
	}
	if !strings.Contains(strings.Join(res.Warnings, "\n"), "package.json") {
		t.Errorf("faltó aviso de package.json en scaffold: %v", res.Warnings)
	}
}

// TestScaffoldAllWave1Templates verifica que cada plantilla de ola 1 (PL-3..PL-8)
// se genera y supera Validate(outDir) sin enlaces rotos.
func TestScaffoldAllWave1Templates(t *testing.T) {
	cases := []struct {
		tmpl  string
		files map[string]string
	}{
		{"audio-player", map[string]string{"track1.mp3": "MP3", "cover.jpg": "JPG"}},
		{"data-explorer", map[string]string{"reporte.csv": "a,b\n1,2\n"}},
		{"slides", map[string]string{"slides.md": "# Hola\n\n---\n\n# Fin\n"}},
		{"changelog", map[string]string{"2026-10-01-a.md": "# A", "2026-11-01-b.md": "# B", "2026-12-01-c.md": "# C"}},
		{"kanban", map[string]string{"TODO.md": "## Por hacer\n- [ ] Uno\n## Hecho\n- [x] Dos\n"}},
		{"link-hub", map[string]string{"links.json": `{"name":"Uziel","links":[{"title":"Web","url":"https://example.com"}]}`, "avatar.png": "PNG"}},
	}
	for _, tc := range cases {
		t.Run(tc.tmpl, func(t *testing.T) {
			dir := t.TempDir()
			createAssets(t, dir, tc.files)
			res, err := Run(Options{SourceDir: dir})
			if err != nil {
				t.Fatalf("Run(%s): %v", tc.tmpl, err)
			}
			if res.Template != tc.tmpl {
				t.Fatalf("Template = %q, esperaba %q", res.Template, tc.tmpl)
			}
			errs, err := Validate(res.OutputDir)
			if err != nil || len(errs) != 0 {
				t.Fatalf("Validate(%s) falló: err=%v errs=%v", tc.tmpl, err, errs)
			}
		})
	}
}

func TestSyncPreservesEditorCustomizations(t *testing.T) {
	dir := t.TempDir()
	createAssets(t, dir, map[string]string{
		"a.jpg": "JPG-A",
	})
	res, err := Run(Options{SourceDir: dir, Template: "photo-wall"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	customJSON := filepath.Join(res.OutputDir, "custom.json")
	customCSS := filepath.Join(res.OutputDir, "custom.css")
	customAsset := filepath.Join(res.OutputDir, "custom-assets", "portada.jpg")
	if err := os.MkdirAll(filepath.Dir(customAsset), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(customJSON, []byte(`{"version":1,"style":{"theme":"menta"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(customCSS, []byte("body { letter-spacing: 0.01em; }"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(customAsset, []byte("COVER-BYTES"), 0o644); err != nil {
		t.Fatal(err)
	}

	// QuickDiff no debe reportar los archivos del editor como cambios pendientes.
	qd := QuickDiff(dir, res.OutputDir, 0)
	if qd.Count() != 0 {
		t.Fatalf("QuickDiff reportó falsos cambios por archivos del editor: %+v", qd)
	}

	// Agregar un nuevo archivo fuente y sincronizar: custom.* deben quedar intactos.
	createAssets(t, dir, map[string]string{"b.jpg": "JPG-B"})
	syncRes, err := Sync(SyncOptions{SourceDir: dir, OutputDir: res.OutputDir, Apply: true})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if len(syncRes.Added) != 1 || len(syncRes.Removed) != 0 {
		t.Fatalf("Sync inesperado: %+v", syncRes)
	}
	for _, p := range []string{customJSON, customCSS, customAsset} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("Sync eliminó archivo del editor %s: %v", p, err)
		}
	}
	if !syncRes.HasChanges() {
		t.Fatal("HasChanges debía ser true tras agregar b.jpg")
	}
	createAssets(t, dir, map[string]string{"c.jpg": "JPG-C"})
	unsynced := DetectUnsyncedSourceFiles(dir, res.OutputDir, 0)
	if len(unsynced) == 0 {
		t.Fatalf("DetectUnsyncedSourceFiles esperaba detectar c.jpg")
	}
}
