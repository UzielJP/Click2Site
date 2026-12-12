package scaffold

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"click2site/internal/release"
)

func TestSearchIndexDocsRespectsExclusionsAndSecretScannerAG2(t *testing.T) {
	src := t.TempDir()
	// Documento normal con texto buscable.
	if err := os.WriteFile(filepath.Join(src, "guia.md"), []byte("# Guía Rápida\nEsta guía explica arquitectura hexagonal y backups locales.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Documento que contiene un secreto -> su texto NUNCA debe copiarse a search-index.json.
	leakedToken := "ghp_" + strings.Repeat("Z9y8X7w6", 5)
	if err := os.WriteFile(filepath.Join(src, "credenciales.md"), []byte("# Notas\ntoken = "+leakedToken+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Archivo excluido (.env) -> jamás debe aparecer en search-index.json.
	if err := os.WriteFile(filepath.Join(src, ".env"), []byte("API_SECRET=supersecretvalue12345\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Run(Options{SourceDir: src, Template: "docs"})
	if err != nil {
		t.Fatalf("scaffold.Run docs: %v", err)
	}

	idxPath := filepath.Join(res.OutputDir, "search-index.json")
	raw, err := os.ReadFile(idxPath)
	if err != nil {
		t.Fatalf("faltó search-index.json: %v", err)
	}
	text := string(raw)
	if strings.Contains(text, leakedToken) {
		t.Fatal("search-index.json copió un secreto detectado por el escáner")
	}
	if strings.Contains(text, ".env") || strings.Contains(text, "supersecretvalue12345") {
		t.Fatal("search-index.json incluyó un archivo excluido (.env)")
	}
	// El propio search-index.json debe pasar limpio por el escáner de secretos.
	findings, _, err := release.ScanFilePath(idxPath, "search-index.json")
	if err != nil || len(findings) > 0 {
		t.Fatalf("search-index.json disparó hallazgos del escáner: %+v err=%v", findings, err)
	}

	var idx SearchIndex
	if err := json.Unmarshal(raw, &idx); err != nil {
		t.Fatal(err)
	}
	foundGuia := false
	for _, e := range idx.Entries {
		if e.Filename == "guia.md" {
			foundGuia = true
			if !strings.Contains(e.Text, "arquitectura hexagonal") {
				t.Fatalf("falta texto indexado de guia.md: %+v", e)
			}
			if e.ModTime == "" || e.Size == 0 {
				t.Fatalf("faltan metadatos deterministas MD-1: %+v", e)
			}
		}
		if e.Filename == "credenciales.md" && e.Text != "" {
			t.Fatalf("credenciales.md contenía secreto y debía quedar sin texto indexado: %+v", e)
		}
	}
	if !foundGuia {
		t.Fatalf("guia.md no apareció en el índice: %+v", idx.Entries)
	}

	// Verificar que Sync(Apply: true) regenera search-index.json al sumar un nuevo documento.
	if err := os.WriteFile(filepath.Join(src, "nuevo.md"), []byte("# Novedades\nPalabra clave sincronizada omega.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Sync(SyncOptions{SourceDir: src, Apply: true}); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	raw2, err := os.ReadFile(idxPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw2), "sincronizada omega") {
		t.Fatalf("Sync no actualizó search-index.json con el nuevo archivo: %s", string(raw2))
	}
}
