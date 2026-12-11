package packs

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPL13PolicyValidationAndChecksumVerification(t *testing.T) {
	dir := t.TempDir()
	wasmBytes := []byte{0x00, 'a', 's', 'm', 0x01, 0x00, 0x00, 0x00}
	if err := os.WriteFile(filepath.Join(dir, "runtime.wasm"), wasmBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(wasmBytes)
	validHash := hex.EncodeToString(sum[:])

	// 1. Paquete opcional válido con GPL-3.0 y checksum exacto pasa.
	m := Manifest{
		ID:          "retro-nes-core",
		Version:     "1.0.0",
		License:     "GPL-3.0-only",
		Attribution: "Core libre de ejemplo (GPL-3.0)",
		Optional:    true,
		Files:       []FileDigest{{Path: "runtime.wasm", SHA256: validHash, Size: int64(len(wasmBytes))}},
	}
	b, _ := json.Marshal(m)
	_ = os.WriteFile(filepath.Join(dir, "pack.json"), b, 0o644)
	if _, err := VerifyPackDir(dir); err != nil {
		t.Fatalf("VerifyPackDir válido falló: %v", err)
	}

	// 2. Copyleft NO puede incrustarse en el binario (Optional=false).
	mBadEmbed := m
	mBadEmbed.Optional = false
	if err := ValidateManifest(mBadEmbed); err == nil {
		t.Errorf("ValidateManifest permitió GPL-3.0 incrustado en el binario")
	}

	// 3. Licencia no comercial (ej. SNES/Mega Drive) debe rechazarse siempre.
	mNC := m
	mNC.License = "Non-Commercial"
	if err := ValidateManifest(mNC); err == nil {
		t.Errorf("ValidateManifest aceptó licencia no comercial")
	}

	// 4. URL de CDN debe rechazarse siempre.
	mCDN := m
	mCDN.Files = []FileDigest{{Path: "https://cdn.example.com/sql.wasm", SHA256: validHash}}
	if err := ValidateManifest(mCDN); err == nil {
		t.Errorf("ValidateManifest permitió carga desde CDN")
	}

	// 5. Tamaño mayor a 15 MiB debe rechazarse.
	mBig := m
	mBig.Files = []FileDigest{{Path: "runtime.wasm", SHA256: validHash, Size: MaxPackBytes + 1}}
	if err := ValidateManifest(mBig); err == nil {
		t.Errorf("ValidateManifest aceptó paquete mayor a 15 MiB")
	}

	// 6. Checksum alterado en disco debe bloquearse.
	_ = os.WriteFile(filepath.Join(dir, "runtime.wasm"), []byte("tampered"), 0o644)
	if _, err := VerifyPackDir(dir); err == nil {
		t.Errorf("VerifyPackDir no detectó alteración del archivo respecto a SHA-256")
	}
}
