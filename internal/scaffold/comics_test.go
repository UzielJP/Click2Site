package scaffold

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"prompt2site/internal/inspect"
)

func createTestCBZ(t *testing.T, dst string, entries map[string]string) {
	t.Helper()
	f, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestComicExtractionNaturalOrderAndIncompleteSiteRecovery(t *testing.T) {
	srcDir := t.TempDir()
	cbzPath := filepath.Join(srcDir, "Aventura-01.cbz")
	createTestCBZ(t, cbzPath, map[string]string{
		"page10.jpg":           "IMG-TEN",
		"page2.jpg":            "IMG-TWO",
		"page1.jpg":            "IMG-ONE",
		"__MACOSX/._page1.jpg": "JUNK",
	})
	if err := os.WriteFile(filepath.Join(srcDir, "notas.txt"), []byte("hola comic"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Inspect clasifica el .cbz como "comic" y sugiere file-gallery con alta confianza.
	ins, err := inspect.Inspect(srcDir)
	if err != nil {
		t.Fatalf("inspect falló: %v", err)
	}
	if ins.SuggestedTemplate != "file-gallery" || ins.Confidence != "high" {
		t.Fatalf("esperaba file-gallery/high, obtuve %s/%s (%s)", ins.SuggestedTemplate, ins.Confidence, ins.Reason)
	}

	// 2. Recuperación de site/ incompleto (sin index.html): no debe fallar con "site/ ya existe".
	brokenSite := filepath.Join(srcDir, "site")
	if err := os.MkdirAll(filepath.Join(brokenSite, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(brokenSite, "parcial.tmp"), []byte("incompleto"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Run(Options{SourceDir: srcDir})
	if err != nil {
		t.Fatalf("scaffold.Run sobre site/ incompleto falló: %v", err)
	}
	if res.Template != "file-gallery" {
		t.Fatalf("template inesperado: %s", res.Template)
	}

	// 3. Validar content.json generado: portada real, páginas en orden natural y original descargable.
	raw, err := os.ReadFile(res.ContentPath)
	if err != nil {
		t.Fatal(err)
	}
	var content inspect.Content
	if err := json.Unmarshal(raw, &content); err != nil {
		t.Fatal(err)
	}
	var comicItem *inspect.ContentItem
	for i := range content.Items {
		if content.Items[i].Type == "comic" {
			comicItem = &content.Items[i]
			break
		}
	}
	if comicItem == nil {
		t.Fatalf("no se encontró item comic en content.json")
	}
	if !strings.HasSuffix(comicItem.Thumb, "/p001.jpg") {
		t.Fatalf("portada inesperada: %q", comicItem.Thumb)
	}
	pagesAny, ok := comicItem.Extra["pages"].([]any)
	if !ok || len(pagesAny) != 3 {
		t.Fatalf("esperaba 3 páginas extraídas, obtuve %#v", comicItem.Extra["pages"])
	}

	// Verificar orden natural (page1 -> p001, page2 -> p002, page10 -> p003).
	expected := []string{"IMG-ONE", "IMG-TWO", "IMG-TEN"}
	for i, want := range expected {
		rel, _ := pagesAny[i].(string)
		gotBytes, err := os.ReadFile(filepath.Join(res.OutputDir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("leyendo página %s: %v", rel, err)
		}
		if string(gotBytes) != want {
			t.Errorf("página %d (%s): esperaba %q, obtuve %q", i+1, rel, want, string(gotBytes))
		}
	}

	// Verificar que el archivo original .cbz también esté disponible para descargar.
	if _, err := os.Stat(filepath.Join(res.OutputDir, filepath.FromSlash(comicItem.Entry))); err != nil {
		t.Fatalf("archivo descargable original faltante (%s): %v", comicItem.Entry, err)
	}
}
