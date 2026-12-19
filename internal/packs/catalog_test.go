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

func TestOfficialHeavyPacksCatalogOrderBudgetsAndOfflineSmokeVerification(t *testing.T) {
	specs := OfficialOptionalPacks()
	if len(specs) != 8 {
		t.Fatalf("esperaba 8 paquetes pesados oficiales, obtuve %d", len(specs))
	}
	wantOrder := []string{
		"ocr-studio",
		"media-studio",
		"audio-studio",
		"code-studio",
		"web-studio",
		"diagram-studio",
		"collab-yjs",
		"office-wasm",
	}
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
		if specs[i].EstimatedSizeMB <= 0 || specs[i].MaxInstallerBudgetMB <= 0 || specs[i].MaxAndroidRAMMB <= 0 {
			t.Fatalf("faltan presupuestos de tamaño/RAM en %q", wantID)
		}
		if len(specs[i].Capabilities) == 0 {
			t.Fatalf("faltan capabilities en %q", wantID)
		}
		if strings.Contains(strings.ToLower(specs[i].License), "agpl") {
			t.Fatalf("licencia AGPL prohibida en %q", wantID)
		}
	}

	// Verificar flags COOP/COEP y advertencias honestas de tamaño/RAM en media-studio y office-wasm.
	mediaSpec, ok := FindOfficialPack("media-studio")
	if !ok || !mediaSpec.NeedsCrossOriginIsolation || mediaSpec.NativeBridge != "ffmpeg" {
		t.Fatalf("media-studio debe requerir COOP/COEP y puente nativo ffmpeg: %+v", mediaSpec)
	}
	officeSpec, ok := FindOfficialPack("office-wasm")
	if !ok || !officeSpec.NeedsCrossOriginIsolation || officeSpec.EstimatedSizeMB < 65 || len(officeSpec.Warnings) == 0 {
		t.Fatalf("office-wasm debe advertir sobre ~70 MB / RAM alta y COOP/COEP: %+v", officeSpec)
	}

	stateDir := t.TempDir()

	// 1. Sin instalar ningún paquete, InspectInstalledPacks informa claramente sin fallar.
	initial := InspectInstalledPacks(stateDir)
	if len(initial) != 8 {
		t.Fatalf("esperaba 8 estados iniciales, obtuve %d", len(initial))
	}
	for _, st := range initial {
		if st.Installed || st.Verified || st.OfflineNote == "" {
			t.Fatalf("estado inicial inesperado para %s: %+v", st.ID, st)
		}
	}

	// 2. Test de humo de instalación local verificada por SHA-256 para los 8 paquetes en orden.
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
			ID:                        spec.ID,
			Version:                   spec.PinnedVersion,
			License:                   spec.License,
			Attribution:               spec.Attribution,
			Optional:                  true,
			EntryFile:                 spec.EntryFile,
			NeedsCrossOriginIsolation: spec.NeedsCrossOriginIsolation,
			Files: []FileDigest{{
				Path:   spec.EntryFile,
				SHA256: hex.EncodeToString(sum[:]),
				Size:   int64(len(payload)),
			}},
		}
		rawM, _ := json.MarshalIndent(m, "", "  ")
		if err := os.WriteFile(filepath.Join(packDir, "manifest.json"), rawM, 0o644); err != nil {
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
			t.Fatalf("ResolveVerifiedPackFile(%s) sirvió archivo no listado en manifiesto", spec.ID)
		}
	}

	after := InspectInstalledPacks(stateDir)
	for _, st := range after {
		if !st.Installed || !st.Verified || st.VerifyError != "" || st.FileCount != 1 {
			t.Fatalf("paquete %s no quedó verificado: %+v", st.ID, st)
		}
	}

	// 3. Alterar 1 byte de ocr-studio invalida inmediatamente la verificación SHA-256.
	ocrDir := PackDirPath(stateDir, specs[0])
	_ = os.WriteFile(filepath.Join(ocrDir, specs[0].EntryFile), []byte("corrupto"), 0o644)
	if _, err := ResolveVerifiedPackFile(stateDir, "ocr-studio", specs[0].EntryFile); err == nil {
		t.Fatal("ResolveVerifiedPackFile debió rechazar ocr-studio alterado respecto a SHA-256")
	}
}
