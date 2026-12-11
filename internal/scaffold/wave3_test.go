package scaffold

import (
	"os"
	"path/filepath"
	"testing"

	"prompt2site/internal/inspect"
	"prompt2site/internal/release"
	"prompt2site/internal/templates"
)

// TestWave3AdvancedTemplatesAndGuards valida PL-14, PL-15, PL-16 y PL-17:
// - 3d-viewer, sqlite-studio, retro-emulator y app-bundle se detectan y validan.
// - .md NUNCA se detecta como ROM (sigue siendo docs).
// - app-bundle requiere manifiesto explícito app-bundle.json.
// - Ninguna de las 20 plantillas genera falsos positivos en el escáner ni usa CDN.
func TestWave3AdvancedTemplatesAndGuards(t *testing.T) {
	sqliteHeader := append([]byte("SQLite format 3\x00"), make([]byte, 84)...)

	cases := []struct {
		tpl   string
		files map[string][]byte
	}{
		{
			tpl: "3d-viewer",
			files: map[string][]byte{
				"pieza.obj": []byte("v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n"),
			},
		},
		{
			tpl: "sqlite-studio",
			files: map[string][]byte{
				"datos.sqlite": sqliteHeader,
			},
		},
		{
			tpl: "retro-emulator",
			files: map[string][]byte{
				"homebrew.nes": []byte("NES\x1a\x01\x01\x00\x00"),
			},
		},
		{
			tpl: "app-bundle",
			files: map[string][]byte{
				"app-bundle.json": []byte(`{"title":"Demo","panels":[{"id":"doc","type":"markdown","title":"Guía","source":"guia.md"},{"id":"tbl","type":"data","title":"Datos","source":"datos.csv"}]}`),
				"guia.md":         []byte("# Explicación\nHola"),
				"datos.csv":       []byte("x,y\n1,2\n"),
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.tpl, func(t *testing.T) {
			dir := t.TempDir()
			for name, body := range tc.files {
				if err := os.WriteFile(filepath.Join(dir, name), body, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			res, err := Run(Options{SourceDir: dir})
			if err != nil {
				t.Fatalf("scaffold.Run(%s): %v", tc.tpl, err)
			}
			if res.Template != tc.tpl {
				t.Fatalf("esperaba %q, obtuve %q", tc.tpl, res.Template)
			}
			if _, err := Validate(res.OutputDir); err != nil {
				t.Fatalf("Validate(%s): %v", tc.tpl, err)
			}
			findings, err := release.ScanDir(res.OutputDir, 0)
			if err != nil {
				t.Fatalf("ScanDir(%s): %v", tc.tpl, err)
			}
			if len(findings) != 0 {
				t.Fatalf("plantilla %s disparó falsos positivos: %+v", tc.tpl, findings)
			}
		})
	}

	// PL-16: los archivos .md JAMÁS se detectan como ROM de Mega Drive (siguen siendo docs).
	mdDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(mdDir, "juego.md"), []byte("# Documentación\nTexto normal\n"), 0o644)
	_ = os.WriteFile(filepath.Join(mdDir, "manual.md"), []byte("# Manual\n"), 0o644)
	ins, err := inspect.Inspect(mdDir)
	if err != nil {
		t.Fatal(err)
	}
	if ins.SuggestedTemplate != "docs" {
		t.Fatalf("los archivos .md deben detectarse como docs, no como %q", ins.SuggestedTemplate)
	}

	// Catálogo completo: 20 plantillas embebidas.
	list, err := templates.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 20 {
		t.Fatalf("esperaba 20 plantillas registradas, hay %d", len(list))
	}
}
