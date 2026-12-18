package packs

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPaso9OfficialPacksOrderBudgetsAndOfflineSmokeVerification(t *testing.T) {
	specs := OfficialOptionalPacks()
	if len(specs) != 4 {
		t.Fatalf("esperaba 4 paquetes oficiales del Paso 9, obtuve %d", len(specs))
	}
	wantOrder := []string{"pdfjs", "sheetjs", "tesseractjs", "ffmpegwasm"}
	for i, wantID := range wantOrder {
		if specs[i].ID != wantID || specs[i].Order != i+1 {
			t.Fatalf("orden inesperado en índice %d: obtuve %+v, esperaba %q", i, specs[i], wantID)
		}
		if !specs[i].Optional {
			t.Fatalf("el paquete %q debe ser opcional (fuera del binario principal)", wantID)
		}
		if strings.Contains(specs[i].EntryFile, "://") {
			t.Fatalf("prohibido CDN en %q", wantID)
		}
		if specs[i].MaxInstallerBudgetMB <= 0 || specs[i].MaxAndroidRAMMB <= 0 {
			t.Fatalf("faltan presupuestos de tamaño/RAM en %q", wantID)
		}
	}

	stateDir := t.TempDir()

	// 1. Sin instalar ningún paquete, InspectInstalledPacks informa claramente sin fallar.
	initial := InspectInstalledPacks(stateDir)
	for _, st := range initial {
		if st.Installed || st.Verified || st.OfflineNote == "" {
			t.Fatalf("estado inicial inesperado para %s: %+v", st.ID, st)
		}
	}

	// 2. Test de humo de instalación local verificada por SHA-256 para los 4 paquetes en orden.
	for _, spec := range specs {
		packDir := PackDirPath(stateDir, spec)
		if err := os.MkdirAll(packDir, 0o755); err != nil {
			t.Fatal(err)
		}
		payload := []byte("/* offline smoke stub " + spec.ID + "@" + spec.PinnedVersion + " */\nexport const ok = true;\n")
		if err := os.WriteFile(filepath.Join(packDir, spec.EntryFile), payload, 0o644); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(payload)
		m := Manifest{
			ID:          spec.ID,
			Version:     spec.PinnedVersion,
			License:     spec.License,
			Attribution: spec.Attribution,
			Optional:    true,
			Files: []FileDigest{{
				Path:   spec.EntryFile,
				SHA256: hex.EncodeToString(sum[:]),
				Size:   int64(len(payload)),
			}},
		}
		rawM, _ := json.MarshalIndent(m, "", "  ")
		if err := os.WriteFile(filepath.Join(packDir, "pack.json"), rawM, 0o644); err != nil {
			t.Fatal(err)
		}

		// Resolver archivo verificado funciona; traversal y archivo no declarado se bloquean.
		resolved, err := ResolveVerifiedPackFile(stateDir, spec.ID, spec.EntryFile)
		if err != nil {
			t.Fatalf("ResolveVerifiedPackFile(%s): %v", spec.ID, err)
		}
		if got, err := os.ReadFile(resolved); err != nil || string(got) != string(payload) {
			t.Fatalf("contenido resuelto inesperado para %s: err=%v", spec.ID, err)
		}
		if _, err := ResolveVerifiedPackFile(stateDir, spec.ID, "../escape.js"); err == nil {
			t.Fatalf("ResolveVerifiedPackFile(%s) aceptó traversal", spec.ID)
		}
		if _, err := ResolveVerifiedPackFile(stateDir, spec.ID, "no-declarado.js"); err == nil {
			t.Fatalf("ResolveVerifiedPackFile(%s) sirvió archivo no listado en pack.json", spec.ID)
		}
	}

	after := InspectInstalledPacks(stateDir)
	for _, st := range after {
		if !st.Installed || !st.Verified || st.VerifyError != "" || st.FileCount != 1 {
			t.Fatalf("paquete %s no quedó verificado: %+v", st.ID, st)
		}
	}

	// 3. Alterar 1 byte de pdfjs invalida inmediatamente la verificación SHA-256.
	pdfDir := PackDirPath(stateDir, specs[0])
	_ = os.WriteFile(filepath.Join(pdfDir, specs[0].EntryFile), []byte("corrupto"), 0o644)
	if _, err := ResolveVerifiedPackFile(stateDir, "pdfjs", specs[0].EntryFile); err == nil {
		t.Fatal("ResolveVerifiedPackFile debió rechazar pdfjs alterado respecto a SHA-256")
	}
}
