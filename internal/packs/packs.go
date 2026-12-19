// Package packs implementa la verificación, firma Ed25519, ciclo de vida atómico
// y política de paquetes opcionales JS/WASM de terceros definida en Hito 7 · PL-13
// (docs/THIRD-PARTY-PACKS.md) y Etapa 3.
// Nunca descarga ni permite código desde un CDN: exige versión fija, licencia
// permitida, atribución, tope de tamaño, firma Ed25519 y verificación exacta SHA-256.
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

// MaxPackBytes fija el límite máximo por paquete opcional estándar (15 MiB, PL-13).
const MaxPackBytes int64 = 15 * 1024 * 1024

// MaxHeavyPackBytes fija el techo absoluto de seguridad para paquetes pesados
// opcionales (como office-wasm / LibreOffice WASM ~70 MiB).
const MaxHeavyPackBytes int64 = 100 * 1024 * 1024

// CurrentEngineVersion es la versión SemVer efectiva del motor cuando Version == "dev".
const CurrentEngineVersion = "1.0.0"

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

// Manifest describe un paquete opcional de terceros conforme a PL-13 y Etapa 3.
type Manifest struct {
	ID                        string       `json:"id"`
	Version                   string       `json:"version"`
	License                   string       `json:"license"`
	Attribution               string       `json:"attribution"`
	Optional                  bool         `json:"optional"` // true si está fuera del binario principal
	EntryFile                 string       `json:"entryFile,omitempty"`
	MinEngine                 string       `json:"minEngine,omitempty"`
	NeedsCrossOriginIsolation bool         `json:"needsCrossOriginIsolation,omitempty"`
	Capabilities              []string     `json:"capabilities,omitempty"`
	Files                     []FileDigest `json:"files"`
	KeyID                     string       `json:"keyId,omitempty"`
	Signature                 string       `json:"signature,omitempty"`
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
	"Apache-2.0":       true,
	"MIT":              true,
	"BSD-2-Clause":     true,
	"BSD-3-Clause":     true,
	"ISC":              true,
	"0BSD":             true,
	"MPL-2.0":          true,
	"GPL-2.0-only":     true,
	"GPL-3.0-only":     true,
	"LGPL-2.1":         true,
	"LGPL-3.0":         true,
	"MIT AND LGPL-2.1": true,
}

// ValidateManifest verifica que un manifiesto cumpla la política PL-13 antes de
// confiar o cargar cualquier archivo de terceros (tope por defecto MaxPackBytes).
func ValidateManifest(m Manifest) error {
	return ValidateManifestWithMaxBytes(m, MaxPackBytes)
}

// ValidateManifestWithMaxBytes valida un manifiesto PL-13 aplicando un tope explícito
// en bytes (acotado por MaxHeavyPackBytes).
func ValidateManifestWithMaxBytes(m Manifest, maxBytes int64) error {
	if maxBytes <= 0 {
		maxBytes = MaxPackBytes
	}
	if maxBytes > MaxHeavyPackBytes {
		maxBytes = MaxHeavyPackBytes
	}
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
	if strings.Contains(lowLic, "non-commercial") || strings.Contains(lowLic, "noncommercial") || (strings.Contains(lowLic, "nc") && strings.Contains(lowLic, "cc-")) {
		return fmt.Errorf("packs: licencia no comercial rechazada (%s)", lic)
	}
	if strings.Contains(lowLic, "agpl") {
		return fmt.Errorf("packs: licencia AGPL rechazada (%s)", lic)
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
	if m.MinEngine != "" {
		if _, err := parseSemVer(m.MinEngine); err != nil {
			return fmt.Errorf("packs: minEngine inválido %q: %w", m.MinEngine, err)
		}
	}
	if m.EntryFile != "" {
		if _, err := cleanPackRelPath(m.EntryFile); err != nil {
			return fmt.Errorf("packs: entryFile inválido %q: %w", m.EntryFile, err)
		}
	}
	if len(m.Files) == 0 {
		return errors.New("packs: el manifiesto debe listar al menos un archivo con checksum SHA-256")
	}
	seen := make(map[string]bool, len(m.Files))
	var total int64
	for _, f := range m.Files {
		rawPath := strings.TrimSpace(f.Path)
		if strings.Contains(rawPath, "://") {
			return fmt.Errorf("packs: prohibido cargar recursos desde CDN o URLs remotas (%q)", f.Path)
		}
		clean, err := cleanPackRelPath(rawPath)
		if err != nil {
			return fmt.Errorf("packs: ruta inválida %q", f.Path)
		}
		if seen[clean] {
			return fmt.Errorf("packs: ruta duplicada en manifiesto %q", clean)
		}
		seen[clean] = true
		if !sha256HexRe.MatchString(strings.ToLower(strings.TrimSpace(f.SHA256))) {
			return fmt.Errorf("packs: checksum SHA-256 inválido para %q", f.Path)
		}
		if f.Size < 0 {
			return fmt.Errorf("packs: tamaño inválido para %q", f.Path)
		}
		total += f.Size
		if total > maxBytes {
			return fmt.Errorf("packs: tamaño total (%d bytes) supera el tope de %d bytes", total, maxBytes)
		}
	}
	if m.EntryFile != "" {
		entryClean, _ := cleanPackRelPath(m.EntryFile)
		if !seen[entryClean] {
			return fmt.Errorf("packs: entryFile %q no figura en la lista de archivos verificados", entryClean)
		}
	}
	return nil
}

// VerifyPackDir lee manifest.json (o pack.json heredado) dentro de packDir,
// valida la política PL-13 y comprueba el tamaño real y SHA-256 de cada archivo en disco.
func VerifyPackDir(packDir string) (Manifest, error) {
	return VerifyPackDirWithMaxBytes(packDir, 0)
}

// VerifyPackDirWithMaxBytes verifica packDir con un límite de tamaño explícito.
// Si maxBytes <= 0, usa el presupuesto del catálogo oficial para el ID del manifiesto
// (o MaxPackBytes si el ID no está en el catálogo).
func VerifyPackDirWithMaxBytes(packDir string, maxBytes int64) (Manifest, error) {
	raw, _, err := readPackManifestFile(packDir)
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return Manifest{}, fmt.Errorf("packs: manifiesto inválido: %w", err)
	}
	limit := resolveMaxBytes(m.ID, maxBytes)
	if err := ValidateManifestWithMaxBytes(m, limit); err != nil {
		return Manifest{}, err
	}
	if err := verifyPackFilesOnDisk(packDir, m, limit); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

func readPackManifestFile(packDir string) ([]byte, string, error) {
	for _, name := range []string{"manifest.json", "pack.json"} {
		p := filepath.Join(packDir, name)
		fi, err := os.Lstat(p)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, "", fmt.Errorf("packs: leyendo %s: %w", name, err)
		}
		if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
			return nil, "", fmt.Errorf("packs: %s debe ser un archivo regular (sin symlinks)", name)
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, "", fmt.Errorf("packs: leyendo %s: %w", name, err)
		}
		return raw, name, nil
	}
	return nil, "", fmt.Errorf("packs: no se encontró manifest.json ni pack.json en %s", packDir)
}

func resolveMaxBytes(packID string, explicitMax int64) int64 {
	if explicitMax > 0 {
		if explicitMax > MaxHeavyPackBytes {
			return MaxHeavyPackBytes
		}
		return explicitMax
	}
	if spec, ok := FindOfficialPack(packID); ok && spec.MaxInstallerBudgetMB > 0 {
		b := int64(spec.MaxInstallerBudgetMB) * 1024 * 1024
		if b > MaxHeavyPackBytes {
			return MaxHeavyPackBytes
		}
		return b
	}
	return MaxPackBytes
}

func verifyPackFilesOnDisk(packDir string, m Manifest, maxBytes int64) error {
	absRoot, err := filepath.Abs(packDir)
	if err != nil {
		return fmt.Errorf("packs: resolviendo directorio: %w", err)
	}
	evalRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return fmt.Errorf("packs: resolviendo directorio real: %w", err)
	}
	var totalBytes int64
	for _, fd := range m.Files {
		cleanRel, err := cleanPackRelPath(fd.Path)
		if err != nil {
			return err
		}
		full := filepath.Join(absRoot, filepath.FromSlash(cleanRel))
		if !isWithinRoot(absRoot, full) {
			return fmt.Errorf("%w: %q escapa del directorio del paquete", ErrUnsafePath, fd.Path)
		}
		if err := ensureNoSymlinkSegments(absRoot, cleanRel); err != nil {
			return err
		}
		fi, err := os.Lstat(full)
		if err != nil {
			return fmt.Errorf("packs: archivo faltante %q: %w", fd.Path, err)
		}
		if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
			return fmt.Errorf("packs: %q debe ser un archivo regular (sin symlinks)", fd.Path)
		}
		evalFull, err := filepath.EvalSymlinks(full)
		if err != nil || !isWithinRoot(evalRoot, evalFull) {
			return fmt.Errorf("%w: %q escapa del directorio del paquete vía symlink", ErrUnsafePath, fd.Path)
		}
		if fd.Size > 0 && fi.Size() != fd.Size {
			return fmt.Errorf("%w: tamaño real (%d) distinto del declarado (%d) para %q", ErrTamperedFile, fi.Size(), fd.Size, fd.Path)
		}
		totalBytes += fi.Size()
		if totalBytes > maxBytes {
			return fmt.Errorf("packs: el paquete supera el tope real de %d bytes", maxBytes)
		}
		got, err := sha256File(evalFull)
		if err != nil {
			return err
		}
		want := strings.ToLower(strings.TrimSpace(fd.SHA256))
		if got != want {
			return fmt.Errorf("%w: checksum SHA-256 no coincide para %q (esperado %s, real %s)", ErrTamperedFile, fd.Path, want, got)
		}
	}
	return nil
}

// ensureNoSymlinkSegments verifica que ningún directorio intermedio ni el archivo
// final en absRoot/cleanRel sea un symlink.
func ensureNoSymlinkSegments(absRoot, cleanRel string) error {
	cur := absRoot
	for _, seg := range strings.Split(cleanRel, "/") {
		cur = filepath.Join(cur, seg)
		fi, err := os.Lstat(cur)
		if err != nil {
			return fmt.Errorf("packs: archivo o directorio faltante %q: %w", cleanRel, err)
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: symlink prohibido en %q", ErrUnsafePath, cleanRel)
		}
	}
	return nil
}

// cleanPackRelPath valida estrictamente una ruta relativa dentro de un paquete.
func cleanPackRelPath(rel string) (string, error) {
	raw := strings.TrimSpace(rel)
	if raw == "" {
		return "", fmt.Errorf("%w: ruta vacía", ErrUnsafePath)
	}
	if strings.ContainsRune(raw, 0) || strings.Contains(raw, "\\") || strings.Contains(raw, ":") || strings.Contains(raw, "://") {
		return "", fmt.Errorf("%w: caracteres no permitidos en %q", ErrUnsafePath, rel)
	}
	if strings.HasPrefix(raw, "/") {
		return "", fmt.Errorf("%w: ruta absoluta prohibida %q", ErrUnsafePath, rel)
	}
	parts := strings.Split(raw, "/")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" || p == "." || p == ".." {
			return "", fmt.Errorf("%w: segmento de ruta inválido en %q", ErrUnsafePath, rel)
		}
		out = append(out, p)
	}
	return strings.Join(out, "/"), nil
}

func isWithinRoot(absRoot, absTarget string) bool {
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil {
		return false
	}
	if rel == "." || rel == "" {
		return false
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return !filepath.IsAbs(rel)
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
