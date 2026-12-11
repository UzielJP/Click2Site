package inspect

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInspectWasmGames(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"index.html": "<html></html>",
	}
	for i := 1; i <= 5; i++ {
		files[fmt.Sprintf("game%d.wasm", i)] = "\x00asm\x01\x00\x00\x00"
	}
	writeFiles(t, dir, files)

	res, err := Inspect(dir)
	if err != nil {
		t.Fatalf("Inspect falló: %v", err)
	}
	if res.SuggestedTemplate != "wasm-games" {
		t.Errorf("SuggestedTemplate = %q, esperaba wasm-games", res.SuggestedTemplate)
	}
	if res.Confidence != "high" {
		t.Errorf("Confidence = %q, esperaba high", res.Confidence)
	}
	if res.FileCount != 6 {
		t.Errorf("FileCount = %d, esperaba 6", res.FileCount)
	}
	if len(res.Content.Items) != 5 {
		t.Errorf("Content.Items = %d, esperaba 5 juegos WASM", len(res.Content.Items))
	}
	if err := ValidateContent(&res.Content); err != nil {
		t.Errorf("Content inválido: %v", err)
	}
}

func TestInspectPhotoWall(t *testing.T) {
	dir := t.TempDir()
	files := make(map[string]string)
	for i := 1; i <= 10; i++ {
		files[fmt.Sprintf("photo-%02d.jpg", i)] = "fake-jpeg-data"
	}
	writeFiles(t, dir, files)

	res, err := Inspect(dir)
	if err != nil {
		t.Fatalf("Inspect falló: %v", err)
	}
	if res.SuggestedTemplate != "photo-wall" {
		t.Errorf("SuggestedTemplate = %q, esperaba photo-wall", res.SuggestedTemplate)
	}
	if res.Confidence != "high" {
		t.Errorf("Confidence = %q, esperaba high", res.Confidence)
	}
	if res.FileCount != 10 {
		t.Errorf("FileCount = %d, esperaba 10", res.FileCount)
	}
}

func TestInspectDocs(t *testing.T) {
	dir := t.TempDir()
	files := make(map[string]string)
	for i := 1; i <= 8; i++ {
		files[fmt.Sprintf("apunte-%d.md", i)] = "# Apunte\nContenido"
	}
	writeFiles(t, dir, files)

	res, err := Inspect(dir)
	if err != nil {
		t.Fatalf("Inspect falló: %v", err)
	}
	if res.SuggestedTemplate != "docs" {
		t.Errorf("SuggestedTemplate = %q, esperaba docs", res.SuggestedTemplate)
	}
	if res.Confidence != "high" {
		t.Errorf("Confidence = %q, esperaba high", res.Confidence)
	}
	if res.FileCount != 8 {
		t.Errorf("FileCount = %d, esperaba 8", res.FileCount)
	}
}

func TestInspectFileGalleryMixed(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"informe.pdf":  "%PDF-1.4",
		"manual.pdf":   "%PDF-1.4",
		"backup.zip":   "PK\x03\x04",
		"diagrama.png": "PNG",
	})

	res, err := Inspect(dir)
	if err != nil {
		t.Fatalf("Inspect falló: %v", err)
	}
	if res.SuggestedTemplate != "file-gallery" {
		t.Errorf("SuggestedTemplate = %q, esperaba file-gallery", res.SuggestedTemplate)
	}
	if res.Confidence != "high" {
		t.Errorf("Confidence = %q, esperaba high", res.Confidence)
	}
}

func TestInspectLanding(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"hero.png":  "PNG",
		"README.md": "# Bienvenido",
	})

	res, err := Inspect(dir)
	if err != nil {
		t.Fatalf("Inspect falló: %v", err)
	}
	if res.SuggestedTemplate != "landing" {
		t.Errorf("SuggestedTemplate = %q, esperaba landing", res.SuggestedTemplate)
	}
	if res.Confidence != "medium" {
		t.Errorf("Confidence = %q, esperaba medium", res.Confidence)
	}
}

func TestInspectEmptyDir(t *testing.T) {
	dir := t.TempDir()
	_, err := Inspect(dir)
	if err == nil {
		t.Fatal("esperaba error en carpeta vacía, obtuvo nil")
	}
}

func TestInspectIgnoresGitNodeModulesAndDotfiles(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		".git/config":               "git config",
		"node_modules/pkg/index.js": "module.exports = {}",
		".env":                      "SECRET=123",
		".DS_Store":                 "junk",
		"docs/guia-1.md":            "# Guía 1",
		"docs/guia-2.md":            "# Guía 2",
	})

	res, err := Inspect(dir)
	if err != nil {
		t.Fatalf("Inspect falló: %v", err)
	}
	if res.FileCount != 2 {
		t.Fatalf("FileCount = %d, esperaba 2 (items: %+v)", res.FileCount, res.Items)
	}
	for _, it := range res.Items {
		if strings.Contains(it.RelPath, ".git") || strings.Contains(it.RelPath, "node_modules") {
			t.Errorf("archivo excluido apareció en items: %s", it.RelPath)
		}
		if strings.Contains(it.RelPath, "\\") {
			t.Errorf("RelPath contiene backslash en lugar de slash: %s", it.RelPath)
		}
	}
	if len(res.Warnings) == 0 {
		t.Errorf("esperaba warning por .env presente")
	}
}

func TestParseContentDisallowUnknownFields(t *testing.T) {
	validJSON := []byte(`{
		"version": 1,
		"template": "wasm-games",
		"title": "Mis juegos",
		"theme": "dark",
		"items": [
			{
				"id": "doom",
				"name": "Doom",
				"entry": "games/doom.wasm",
				"type": "wasm",
				"extra": {"fps": 60}
			}
		]
	}`)
	c, err := ParseContent(validJSON)
	if err != nil {
		t.Fatalf("ParseContent falló en JSON válido: %v", err)
	}
	if c.Template != "wasm-games" || len(c.Items) != 1 {
		t.Errorf("contenido inesperado: %+v", c)
	}

	unknownFieldJSON := []byte(`{
		"version": 1,
		"template": "wasm-games",
		"title": "Mis juegos",
		"unknownKey": true,
		"items": []
	}`)
	if _, err := ParseContent(unknownFieldJSON); err == nil {
		t.Error("esperaba error por clave desconocida en content.json")
	}

	// Verificar round-trip del Content generado por Inspect.
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"demo.wasm": "\x00asm"})
	res, err := Inspect(dir)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(res.Content)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseContent(raw); err != nil {
		t.Errorf("el Content generado por Inspect no pasa ParseContent: %v", err)
	}
}

// TestInspectExcludesOversizedFiles verifica MS-7: los archivos por encima del
// límite no se enlazan en content.json y generan aviso con --max-file-size.
func TestInspectExcludesOversizedFiles(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"ok.md":      "# Chico",
		"pesado.mp4": strings.Repeat("x", 2048),
	})

	res, err := InspectWithOptions(dir, Options{MaxFileSize: 1024})
	if err != nil {
		t.Fatalf("InspectWithOptions: %v", err)
	}
	if res.FileCount != 1 || len(res.Content.Items) != 1 || res.Content.Items[0].Entry != "assets/ok.md" {
		t.Fatalf("content.json enlazó un archivo excluido: %+v", res.Content.Items)
	}
	if len(res.Excluded) != 1 || !strings.Contains(res.Excluded[0], "pesado.mp4") {
		t.Fatalf("Excluded = %v, esperaba pesado.mp4", res.Excluded)
	}
	joined := strings.Join(res.Warnings, "\n")
	if !strings.Contains(joined, "pesado.mp4") || !strings.Contains(joined, "--max-file-size") {
		t.Fatalf("Warnings no informan pesado.mp4 y --max-file-size: %v", res.Warnings)
	}
}

// TestStaticDetectionAndPackageJSONWarning verifica PL-1 y PL-2 (problema #9):
// una carpeta con index.html y sin .wasm se detecta como static (no file-gallery),
// devuelve motivo, y avisa si existe package.json.
func TestStaticDetectionAndPackageJSONWarning(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"index.html":   "<!doctype html><h1>Mi web</h1>",
		"styles.css":   "body { color: black; }",
		"package.json": `{"name":"demo"}`,
	})
	res, err := Inspect(dir)
	if err != nil {
		t.Fatal(err)
	}
	if res.SuggestedTemplate != "static" || res.Confidence != "high" {
		t.Fatalf("SuggestedTemplate=%q (%s), esperaba static (high)", res.SuggestedTemplate, res.Confidence)
	}
	if res.Reason == "" {
		t.Error("inspect no devolvió Reason (motivo de detección)")
	}
	if !strings.Contains(strings.Join(res.Warnings, "\n"), "package.json") {
		t.Errorf("faltó aviso de package.json: %v", res.Warnings)
	}

	// Si hay .wasm junto a index.html, sigue siendo wasm-games (regla 1 del plan).
	dirWasm := t.TempDir()
	writeFiles(t, dirWasm, map[string]string{
		"index.html": "<html></html>",
		"game.wasm":  "\x00asm",
	})
	resWasm, err := Inspect(dirWasm)
	if err != nil {
		t.Fatal(err)
	}
	if resWasm.SuggestedTemplate != "wasm-games" {
		t.Fatalf("con .wasm esperaba wasm-games, obtuvo %q", resWasm.SuggestedTemplate)
	}
}

// TestWave1TemplatesAutoDetection verifica PL-3 a PL-8 en carpetas de ejemplo:
// cada plantilla de ola 1 se detecta automáticamente con motivo claro, sin
// romper las 5 actuales.
func TestWave1TemplatesAutoDetection(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{
			name: "link-hub",
			files: map[string]string{
				"links.json": `{"name":"Ana","links":[{"title":"Web","url":"https://example.com"}]}`,
				"avatar.png": "PNG",
			},
			want: "link-hub",
		},
		{
			name: "slides_by_file",
			files: map[string]string{
				"slides.md": "# Slide 1\n\n---\n\n# Slide 2\n",
			},
			want: "slides",
		},
		{
			name: "slides_by_frontmatter",
			files: map[string]string{
				"charla.md": "---\nslides: true\n---\n# Intro\n\n---\n\n# Cierre\n",
			},
			want: "slides",
		},
		{
			name: "kanban",
			files: map[string]string{
				"TODO.md": "## Pendiente\n- [ ] Tarea 1 #ui\n## Hecho\n- [x] Tarea 0 2026-12-01\n",
			},
			want: "kanban",
		},
		{
			name: "audio-player",
			files: map[string]string{
				"01-intro.mp3": "MP3",
				"02-tema.wav":  "WAV",
				"cover.jpg":    "JPG",
				"README.md":    "# Álbum",
			},
			want: "audio-player",
		},
		{
			name: "data-explorer_csv",
			files: map[string]string{
				"ventas.csv": "mes,monto\nenero,100\nfebrero,200\n",
				"README.md":  "# Reporte",
			},
			want: "data-explorer",
		},
		{
			name: "data-explorer_json_array",
			files: map[string]string{
				"datos.json": `[{"nombre":"A","valor":10},{"nombre":"B","valor":20}]`,
			},
			want: "data-explorer",
		},
		{
			name: "changelog",
			files: map[string]string{
				"2026-10-01-v1.md": "# Lanzamiento v1",
				"2026-11-01-v2.md": "# Novedades v2",
				"2026-12-01-v3.md": "# Mejoras v3",
			},
			want: "changelog",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFiles(t, dir, tc.files)
			res, err := Inspect(dir)
			if err != nil {
				t.Fatalf("Inspect: %v", err)
			}
			if res.SuggestedTemplate != tc.want {
				t.Fatalf("SuggestedTemplate = %q (reason: %q), esperaba %q", res.SuggestedTemplate, res.Reason, tc.want)
			}
			if res.Reason == "" {
				t.Errorf("faltó Reason para %s", tc.want)
			}
			// El content.json generado siempre cumple el contrato v1.
			raw, err := json.Marshal(res.Content)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := ParseContent(raw); err != nil {
				t.Errorf("content.json generado por %s no pasa validación v1: %v", tc.want, err)
			}
		})
	}
}
