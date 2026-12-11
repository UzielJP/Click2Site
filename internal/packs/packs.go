// Package packs implementa la verificación y política de paquetes opcionales
// JS/WASM de terceros definida en Hito 7 · PL-13 (docs/THIRD-PARTY-PACKS.md).
// Nunca descarga ni permite código desde un CDN: exige versión fija, licencia
// permitida, atribución, tope de tamaño y verificación exacta SHA-256.
package packs

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// MaxPackBytes fija el límite máximo por paquete opcional (15 MiB, PL-13).
const MaxPackBytes int64 = 15 * 1024 * 1024

var (
	packIDRe      = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,63}$`)
	packVersionRe = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:-[A-Za-z0-9.-]+)?$`)
	sha256HexRe   = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// FileDigest declara un archivo local esperado dentro de un paquete opcional.
type FileDigest struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size,omitempty"`
}

// Manifest describe un paquete opcional de terceros conforme a PL-13.
type Manifest struct {
	ID          string       `json:"id"`
	Version     string       `json:"version"`
	License     string       `json:"license"`
	Attribution string       `json:"attribution"`
	Optional    bool         `json:"optional"` // true si está fuera del binario principal
	Files       []FileDigest `json:"files"`
}

var allowedEmbeddedLicenses = map[string]bool{
	"Apache-2.0":   true,
	"MIT":          true,
	"BSD-2-Clause": true,
	"BSD-3-Clause": true,
	"ISC":          true,
	"0BSD":         true,
}

var allowedOptionalLicenses = map[string]bool{
	"Apache-2.0":   true,
	"MIT":          true,
	"BSD-2-Clause": true,
	"BSD-3-Clause": true,
	"ISC":          true,
	"0BSD":         true,
	"MPL-2.0":      true,
	"GPL-2.0-only": true,
	"GPL-3.0-only": true,
	"LGPL-2.1":     true,
	"LGPL-3.0":     true,
}

// ValidateManifest verifica que un manifiesto cumpla la política PL-13 antes de
// confiar o cargar cualquier archivo de terceros.
func ValidateManifest(m Manifest) error {
	if !packIDRe.MatchString(m.ID) {
		return fmt.Errorf("packs: id de paquete inválido %q", m.ID)
	}
	if !packVersionRe.MatchString(m.Version) {
		return fmt.Errorf("packs: versión fija inválida %q (usá SemVer como 1.2.3)", m.Version)
	}
	if strings.TrimSpace(m.Attribution) == "" {
		return errors.New("packs: falta la atribución obligatoria para NOTICE")
	}
	lic := strings.TrimSpace(m.License)
	lowLic := strings.ToLower(lic)
	if strings.Contains(lowLic, "non-commercial") || strings.Contains(lowLic, "noncommercial") || strings.Contains(lowLic, "nc") && strings.Contains(lowLic, "cc-") {
		return fmt.Errorf("packs: licencia no comercial rechazada (%s)", lic)
	}
	if m.Optional {
		if !allowedOptionalLicenses[lic] {
			return fmt.Errorf("packs: licencia %q no autorizada para paquetes opcionales", lic)
		}
	} else {
		if !allowedEmbeddedLicenses[lic] {
			return fmt.Errorf("packs: licencia %q no compatible para incrustar en el binario Apache-2.0 (distribuilo como paquete opcional)", lic)
		}
	}
	if len(m.Files) == 0 {
		return errors.New("packs: el manifiesto debe listar al menos un archivo con checksum SHA-256")
	}
	var total int64
	for _, f := range m.Files {
		clean := filepath.ToSlash(strings.TrimSpace(f.Path))
		if clean == "" || strings.HasPrefix(clean, "/") || strings.Contains(clean, "..") {
			return fmt.Errorf("packs: ruta inválida %q", f.Path)
		}
		if strings.Contains(clean, "://") {
			return fmt.Errorf("packs: prohibido cargar recursos desde CDN o URLs remotas (%q)", f.Path)
		}
		if !sha256HexRe.MatchString(strings.ToLower(strings.TrimSpace(f.SHA256))) {
			return fmt.Errorf("packs: checksum SHA-256 inválido para %q", f.Path)
		}
		if f.Size < 0 {
			return fmt.Errorf("packs: tamaño inválido para %q", f.Path)
		}
		total += f.Size
	}
	if total > MaxPackBytes {
		return fmt.Errorf("packs: tamaño total (%d bytes) supera el tope de %d bytes (15 MiB)", total, MaxPackBytes)
	}
	return nil
}

// VerifyPackDir lee pack.json dentro de packDir, valida la política PL-13 y
// comprueba el tamaño real y SHA-256 de cada archivo en disco.
func VerifyPackDir(packDir string) (Manifest, error) {
	raw, err := os.ReadFile(filepath.Join(packDir, "pack.json"))
	if err != nil {
		return Manifest{}, fmt.Errorf("packs: leyendo pack.json: %w", err)
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return Manifest{}, fmt.Errorf("packs: pack.json inválido: %w", err)
	}
	if err := ValidateManifest(m); err != nil {
		return Manifest{}, err
	}
	var totalBytes int64
	for _, fd := range m.Files {
		full := filepath.Join(packDir, filepath.FromSlash(fd.Path))
		fi, err := os.Lstat(full)
		if err != nil {
			return Manifest{}, fmt.Errorf("packs: archivo faltante %q: %w", fd.Path, err)
		}
		if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
			return Manifest{}, fmt.Errorf("packs: %q debe ser un archivo regular (sin symlinks)", fd.Path)
		}
		totalBytes += fi.Size()
		if totalBytes > MaxPackBytes {
			return Manifest{}, fmt.Errorf("packs: el paquete supera el tope real de %d bytes (15 MiB)", MaxPackBytes)
		}
		got, err := sha256File(full)
		if err != nil {
			return Manifest{}, err
		}
		want := strings.ToLower(strings.TrimSpace(fd.SHA256))
		if got != want {
			return Manifest{}, fmt.Errorf("packs: checksum SHA-256 no coincide para %q (esperado %s, real %s)", fd.Path, want, got)
		}
	}
	return m, nil
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
