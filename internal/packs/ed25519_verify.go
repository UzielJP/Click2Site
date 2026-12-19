package packs

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	indexSignDomain    = "suiso-packs-index-v1\n"
	manifestSignDomain = "suiso-pack-manifest-v1\n"
)

var (
	ErrMissingPublicKey   = errors.New("packs: falta clave pública Ed25519 de confianza (fail-closed)")
	ErrInvalidSignature   = errors.New("packs: firma Ed25519 inválida o archivo alterado")
	ErrEngineIncompatible = errors.New("packs: versión del motor Suiso incompatible con minEngine")
	ErrPackRevoked        = errors.New("packs: versión del paquete revocada por seguridad")
	ErrConfirmRequired    = errors.New("packs: la descarga requiere confirmación explícita del usuario (confirm=true)")
	ErrNoRollbackVersion  = errors.New("packs: no hay versión anterior verificada para restaurar")
	ErrPackNotInstalled   = errors.New("packs: paquete no instalado")
	ErrPackDisabled       = errors.New("packs: paquete desactivado; habilitalo en el Centro de Packs")
	ErrUnsafePath         = errors.New("packs: ruta insegura fuera del límite permitido")
	ErrTamperedFile       = errors.New("packs: archivo alterado o checksum SHA-256 no coincide")
	ErrOutputExists       = errors.New("packs: el archivo de salida ya existe (nunca sobrescribimos archivos existentes)")
	ErrFFmpegUnavailable  = errors.New("packs: ffmpeg nativo no detectado en este equipo")
)

// PackIndexEntry describe un paquete descargable publicado en packs-index.json.
type PackIndexEntry struct {
	ID                        string   `json:"id"`
	Version                   string   `json:"version"`
	DisplayName               string   `json:"displayName,omitempty"`
	License                   string   `json:"license"`
	Attribution               string   `json:"attribution"`
	EntryFile                 string   `json:"entryFile"`
	MinEngine                 string   `json:"minEngine,omitempty"`
	NeedsCrossOriginIsolation bool     `json:"needsCrossOriginIsolation,omitempty"`
	ArchiveURL                string   `json:"archiveUrl"`
	ArchiveSHA256             string   `json:"archiveSha256"`
	ArchiveSize               int64    `json:"archiveSize"`
	Capabilities              []string `json:"capabilities,omitempty"`
}

// RevokedPackVersion declara una versión específica (o "*" para todas) revocada.
type RevokedPackVersion struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Reason  string `json:"reason"`
}

// PacksIndex representa el archivo firmado packs-index.json.
type PacksIndex struct {
	SchemaVersion   int                  `json:"schemaVersion"`
	GeneratedAt     string               `json:"generatedAt"`
	KeyID           string               `json:"keyId,omitempty"`
	Packs           []PackIndexEntry     `json:"packs"`
	RevokedVersions []RevokedPackVersion `json:"revokedVersions,omitempty"`
	Signature       string               `json:"signature"`
}

// GenerateSigningKeyPair genera un par Ed25519 nuevo para pruebas o herramientas offline.
func GenerateSigningKeyPair() (ed25519.PublicKey, ed25519.PrivateKey, error) {
	return ed25519.GenerateKey(rand.Reader)
}

// ParsePublicKey decodifica una clave pública Ed25519 de 32 bytes desde hex o base64.
func ParsePublicKey(encoded string) (ed25519.PublicKey, error) {
	b, err := decodeKeyBytes(encoded)
	if err != nil {
		return nil, fmt.Errorf("packs: clave pública inválida: %w", err)
	}
	if len(b) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("packs: longitud de clave pública inválida (%d bytes, se requieren %d)", len(b), ed25519.PublicKeySize)
	}
	return ed25519.PublicKey(b), nil
}

// LoadPublicKeyFile lee y valida una clave pública Ed25519 desde un archivo regular (sin symlinks).
func LoadPublicKeyFile(path string) (ed25519.PublicKey, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: archivo de clave pública debe ser regular (sin symlinks)", ErrUnsafePath)
	}
	if fi.Size() > 4096 {
		return nil, errors.New("packs: archivo de clave pública demasiado grande")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParsePublicKey(string(raw))
}

// LoadFactoryPublicKey carga <bundledDir>/factory-pubkey.txt si existe.
func LoadFactoryPublicKey(bundledDir string) (ed25519.PublicKey, error) {
	bundledDir = strings.TrimSpace(bundledDir)
	if bundledDir == "" {
		return nil, os.ErrNotExist
	}
	return LoadPublicKeyFile(filepath.Join(bundledDir, "factory-pubkey.txt"))
}

// ParsePrivateKey decodifica una clave privada Ed25519 (64 bytes) o semilla (32 bytes) desde hex o base64.
func ParsePrivateKey(encoded string) (ed25519.PrivateKey, error) {
	b, err := decodeKeyBytes(encoded)
	if err != nil {
		return nil, fmt.Errorf("packs: clave privada inválida: %w", err)
	}
	switch len(b) {
	case ed25519.PrivateKeySize:
		return ed25519.PrivateKey(b), nil
	case ed25519.SeedSize:
		return ed25519.NewKeyFromSeed(b), nil
	default:
		return nil, fmt.Errorf("packs: longitud de clave privada inválida (%d bytes, se requieren 32 o 64)", len(b))
	}
}

func decodeKeyBytes(encoded string) ([]byte, error) {
	s := strings.TrimSpace(encoded)
	if s == "" {
		return nil, errors.New("cadena vacía")
	}
	if b, err := hex.DecodeString(s); err == nil && (len(b) == 32 || len(b) == 64) {
		return b, nil
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil && (len(b) == 32 || len(b) == 64) {
		return b, nil
	}
	if b, err := base64.RawStdEncoding.DecodeString(s); err == nil && (len(b) == 32 || len(b) == 64) {
		return b, nil
	}
	return nil, errors.New("formato no reconocido (se espera hex o base64)")
}

// EffectiveEngineVersion traduce "dev" o vacío a CurrentEngineVersion para runtime del demonio.
func EffectiveEngineVersion(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" || strings.EqualFold(v, "dev") {
		return CurrentEngineVersion
	}
	return v
}

// SignIndex firma un PacksIndex con Ed25519 y devuelve la estructura firmada y su JSON compacto.
func SignIndex(idx PacksIndex, privKey ed25519.PrivateKey) (PacksIndex, []byte, error) {
	if len(privKey) != ed25519.PrivateKeySize {
		return PacksIndex{}, nil, errors.New("packs: clave privada Ed25519 inválida")
	}
	if idx.SchemaVersion <= 0 {
		idx.SchemaVersion = 1
	}
	if err := validateIndexFields(idx); err != nil {
		return PacksIndex{}, nil, err
	}
	payload, err := canonicalIndexPayload(idx)
	if err != nil {
		return PacksIndex{}, nil, err
	}
	sig := ed25519.Sign(privKey, payload)
	idx.Signature = base64.StdEncoding.EncodeToString(sig)
	raw, err := json.Marshal(idx)
	if err != nil {
		return PacksIndex{}, nil, err
	}
	return idx, raw, nil
}

// VerifyIndexBytes verifica criptográficamente un packs-index.json (fail-closed ante 1 byte alterado).
func VerifyIndexBytes(raw []byte, pubKey ed25519.PublicKey) (PacksIndex, error) {
	if len(pubKey) != ed25519.PublicKeySize {
		return PacksIndex{}, ErrMissingPublicKey
	}
	var idx PacksIndex
	if err := decodeStrictJSON(raw, &idx); err != nil {
		return PacksIndex{}, fmt.Errorf("%w: %v", ErrInvalidSignature, err)
	}
	if idx.SchemaVersion != 1 {
		return PacksIndex{}, fmt.Errorf("packs: schemaVersion de índice no soportado (%d)", idx.SchemaVersion)
	}
	sig, err := decodeSignature(idx.Signature)
	if err != nil {
		return PacksIndex{}, fmt.Errorf("%w: %v", ErrInvalidSignature, err)
	}
	payload, err := canonicalIndexPayload(idx)
	if err != nil {
		return PacksIndex{}, err
	}
	if !ed25519.Verify(pubKey, payload, sig) {
		return PacksIndex{}, ErrInvalidSignature
	}
	if err := validateIndexFields(idx); err != nil {
		return PacksIndex{}, err
	}
	return idx, nil
}

// SignManifest firma un Manifest individual con Ed25519 y devuelve el manifiesto firmado y su JSON compacto.
func SignManifest(m Manifest, privKey ed25519.PrivateKey) (Manifest, []byte, error) {
	if len(privKey) != ed25519.PrivateKeySize {
		return Manifest{}, nil, errors.New("packs: clave privada Ed25519 inválida")
	}
	limit := resolveMaxBytes(m.ID, 0)
	if err := ValidateManifestWithMaxBytes(m, limit); err != nil {
		return Manifest{}, nil, err
	}
	payload, err := canonicalManifestPayload(m)
	if err != nil {
		return Manifest{}, nil, err
	}
	sig := ed25519.Sign(privKey, payload)
	m.Signature = base64.StdEncoding.EncodeToString(sig)
	raw, err := json.Marshal(m)
	if err != nil {
		return Manifest{}, nil, err
	}
	return m, raw, nil
}

// VerifyManifestBytes verifica la firma Ed25519 de un manifest.json, su política PL-13,
// la compatibilidad con minEngine y la lista de revocación (fail-closed).
func VerifyManifestBytes(raw []byte, pubKey ed25519.PublicKey, engineVersion string, revoked []RevokedPackVersion) (Manifest, error) {
	if len(pubKey) != ed25519.PublicKeySize {
		return Manifest{}, ErrMissingPublicKey
	}
	var m Manifest
	if err := decodeStrictJSON(raw, &m); err != nil {
		return Manifest{}, fmt.Errorf("%w: %v", ErrInvalidSignature, err)
	}
	sig, err := decodeSignature(m.Signature)
	if err != nil {
		return Manifest{}, fmt.Errorf("%w: %v", ErrInvalidSignature, err)
	}
	payload, err := canonicalManifestPayload(m)
	if err != nil {
		return Manifest{}, err
	}
	if !ed25519.Verify(pubKey, payload, sig) {
		return Manifest{}, ErrInvalidSignature
	}
	limit := resolveMaxBytes(m.ID, 0)
	if err := ValidateManifestWithMaxBytes(m, limit); err != nil {
		return Manifest{}, err
	}
	if err := CheckEngineCompatibility(m.MinEngine, engineVersion); err != nil {
		return Manifest{}, err
	}
	if rv := CheckRevocation(m.ID, m.Version, revoked); rv != nil {
		return Manifest{}, fmt.Errorf("%w: %s@%s (%s)", ErrPackRevoked, m.ID, m.Version, rv.Reason)
	}
	return m, nil
}

// VerifySignedPackDir verifica un directorio packs/<id>@<version> exigiendo manifest.json
// firmado por Ed25519, compatibilidad minEngine, no revocación y SHA-256 exacto de cada archivo.
func VerifySignedPackDir(packDir string, pubKey ed25519.PublicKey, engineVersion string, revoked []RevokedPackVersion, maxBytes int64) (Manifest, error) {
	if len(pubKey) != ed25519.PublicKeySize {
		return Manifest{}, ErrMissingPublicKey
	}
	manifestPath := filepath.Join(packDir, "manifest.json")
	fi, err := os.Lstat(manifestPath)
	if err != nil {
		return Manifest{}, fmt.Errorf("packs: manifest.json faltante: %w", err)
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
		return Manifest{}, errors.New("packs: manifest.json debe ser un archivo regular")
	}
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return Manifest{}, fmt.Errorf("packs: leyendo manifest.json: %w", err)
	}
	m, err := VerifyManifestBytes(raw, pubKey, engineVersion, revoked)
	if err != nil {
		return Manifest{}, err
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

// CheckRevocation indica si un id@version está revocado en la lista provista.
func CheckRevocation(id, version string, revoked []RevokedPackVersion) *RevokedPackVersion {
	lowID := strings.TrimSpace(strings.ToLower(id))
	ver := strings.TrimSpace(version)
	for i := range revoked {
		rv := revoked[i]
		if strings.TrimSpace(strings.ToLower(rv.ID)) != lowID {
			continue
		}
		rvVer := strings.TrimSpace(rv.Version)
		if rvVer == "*" || rvVer == ver {
			out := rv
			return &out
		}
	}
	return nil
}

// CheckEngineCompatibility exige que currentEngine >= minEngine (fail-closed).
func CheckEngineCompatibility(minEngine, currentEngine string) error {
	minEngine = strings.TrimSpace(minEngine)
	if minEngine == "" {
		return nil
	}
	cmp, err := CompareSemVer(currentEngine, minEngine)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrEngineIncompatible, err)
	}
	if cmp < 0 {
		return fmt.Errorf("%w: motor %s < requerido %s", ErrEngineIncompatible, currentEngine, minEngine)
	}
	return nil
}

type semVer struct {
	major int
	minor int
	patch int
	pre   string
}

func parseSemVer(raw string) (semVer, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	if s == "" {
		return semVer{}, errors.New("versión vacía")
	}
	var pre string
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		pre = s[idx+1:]
		s = s[:idx]
	}
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return semVer{}, fmt.Errorf("SemVer inválido %q", raw)
	}
	maj, err := strconv.Atoi(parts[0])
	if err != nil || maj < 0 {
		return semVer{}, fmt.Errorf("major inválido en %q", raw)
	}
	min, err := strconv.Atoi(parts[1])
	if err != nil || min < 0 {
		return semVer{}, fmt.Errorf("minor inválido en %q", raw)
	}
	pat, err := strconv.Atoi(parts[2])
	if err != nil || pat < 0 {
		return semVer{}, fmt.Errorf("patch inválido en %q", raw)
	}
	return semVer{major: maj, minor: min, patch: pat, pre: pre}, nil
}

// CompareSemVer devuelve -1 si a < b, 0 si a == b, +1 si a > b.
func CompareSemVer(a, b string) (int, error) {
	va, err := parseSemVer(a)
	if err != nil {
		return 0, err
	}
	vb, err := parseSemVer(b)
	if err != nil {
		return 0, err
	}
	if va.major != vb.major {
		if va.major < vb.major {
			return -1, nil
		}
		return 1, nil
	}
	if va.minor != vb.minor {
		if va.minor < vb.minor {
			return -1, nil
		}
		return 1, nil
	}
	if va.patch != vb.patch {
		if va.patch < vb.patch {
			return -1, nil
		}
		return 1, nil
	}
	// Pre-release tiene menor precedencia que release estable.
	if va.pre == vb.pre {
		return 0, nil
	}
	if va.pre == "" {
		return 1, nil
	}
	if vb.pre == "" {
		return -1, nil
	}
	if va.pre < vb.pre {
		return -1, nil
	}
	return 1, nil
}

func canonicalIndexPayload(idx PacksIndex) ([]byte, error) {
	unsigned := idx
	unsigned.Signature = ""
	b, err := json.Marshal(unsigned)
	if err != nil {
		return nil, err
	}
	return append([]byte(indexSignDomain), b...), nil
}

func canonicalManifestPayload(m Manifest) ([]byte, error) {
	unsigned := m
	unsigned.Signature = ""
	b, err := json.Marshal(unsigned)
	if err != nil {
		return nil, err
	}
	return append([]byte(manifestSignDomain), b...), nil
}

func decodeSignature(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, errors.New("firma vacía")
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil && len(b) == ed25519.SignatureSize {
		return b, nil
	}
	if b, err := hex.DecodeString(s); err == nil && len(b) == ed25519.SignatureSize {
		return b, nil
	}
	return nil, errors.New("firma Ed25519 malformada")
}

func validateIndexFields(idx PacksIndex) error {
	for _, p := range idx.Packs {
		if !packIDRe.MatchString(p.ID) {
			return fmt.Errorf("packs: id inválido en índice %q", p.ID)
		}
		if !packVersionRe.MatchString(p.Version) {
			return fmt.Errorf("packs: versión inválida en índice %q", p.Version)
		}
		if !sha256HexRe.MatchString(strings.ToLower(strings.TrimSpace(p.ArchiveSHA256))) {
			return fmt.Errorf("packs: archiveSha256 inválido para %s", p.ID)
		}
		if p.ArchiveSize < 0 {
			return fmt.Errorf("packs: archiveSize inválido para %s", p.ID)
		}
		if strings.TrimSpace(p.ArchiveURL) == "" {
			return fmt.Errorf("packs: archiveUrl vacío para %s", p.ID)
		}
	}
	return nil
}

func decodeStrictJSON(raw []byte, dst any) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		return errors.New("JSON vacío")
	}
	if err := rejectDuplicateJSONKeys(raw); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return errors.New("datos extra detrás del JSON")
	}
	return nil
}

func rejectDuplicateJSONKeys(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	return checkJSONValue(dec)
}

func checkJSONValue(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := make(map[string]bool)
		for dec.More() {
			kTok, err := dec.Token()
			if err != nil {
				return err
			}
			key, ok := kTok.(string)
			if !ok {
				return errors.New("clave JSON no string")
			}
			if seen[key] {
				return fmt.Errorf("clave JSON duplicada %q", key)
			}
			seen[key] = true
			if err := checkJSONValue(dec); err != nil {
				return err
			}
		}
		_, err := dec.Token() // '}'
		return err
	case '[':
		for dec.More() {
			if err := checkJSONValue(dec); err != nil {
				return err
			}
		}
		_, err := dec.Token() // ']'
		return err
	}
	return nil
}
