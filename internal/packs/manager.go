package packs

import (
	"archive/zip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	maxIndexBytes     int64 = 2 * 1024 * 1024
	maxZipFileEntries int   = 5000

	// strictPackCSP bloquea TODOS los orígenes externos (cero CDN) y permite
	// únicamente recursos locales + WebAssembly / Workers / Blobs locales.
	strictPackCSP = "default-src 'self'; script-src 'self' 'wasm-unsafe-eval' blob:; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' blob:; worker-src 'self' blob:; connect-src 'self' blob: data:; font-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'self'"
)

// ManagerOptions configura el gestor de ciclo de vida de paquetes firmados.
type ManagerOptions struct {
	StateDir        string
	BundledDir      string
	PublicKey       ed25519.PublicKey
	EngineVersion   string
	HTTPClient      *http.Client
	RevokedVersions []RevokedPackVersion
}

type activePointer struct {
	ID              string `json:"id"`
	ActiveVersion   string `json:"activeVersion"`
	PreviousVersion string `json:"previousVersion,omitempty"`
	UpdatedAt       string `json:"updatedAt"`
}

// Manager gestiona instalación atómica side-by-side, verificación Ed25519,
// paquetes incluidos de fábrica (desactivados por defecto), rollback,
// desinstalación y entrega aislada de paquetes.
type Manager struct {
	mu            sync.Mutex
	stateDir      string
	bundledDir    string
	publicKey     ed25519.PublicKey
	engineVersion string
	httpClient    *http.Client
	revocations   []RevokedPackVersion
}

// ResolveBundledPacksDir localiza la carpeta de packs incluidos de fábrica en orden:
// (1) explicit, (2) SUISO_BUNDLED_PACKS_DIR, (3) <exeDir>/packs, (4) <cwd>/packs.
// Devuelve "" si ninguna ruta existe como directorio.
func ResolveBundledPacksDir(explicit string) string {
	candidates := make([]string, 0, 5)
	if s := strings.TrimSpace(explicit); s != "" {
		candidates = append(candidates, s)
	}
	if env := strings.TrimSpace(os.Getenv("SUISO_BUNDLED_PACKS_DIR")); env != "" {
		candidates = append(candidates, env)
	}
	if exe, err := os.Executable(); err == nil && exe != "" {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "packs"))
		if evalExe, eerr := filepath.EvalSymlinks(exe); eerr == nil && evalExe != "" && evalExe != exe {
			candidates = append(candidates, filepath.Join(filepath.Dir(evalExe), "packs"))
		}
	}
	if cwd, err := os.Getwd(); err == nil && cwd != "" {
		candidates = append(candidates, filepath.Join(cwd, "packs"))
	}
	for _, cand := range candidates {
		if isExistingDir(cand) {
			if abs, err := filepath.Abs(cand); err == nil {
				return abs
			}
			return filepath.Clean(cand)
		}
	}
	return ""
}

func isExistingDir(p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// NewManager crea un gestor de paquetes sobre stateDir y opcionalmente bundledDir.
func NewManager(opts ManagerOptions) *Manager {
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{
			Timeout: 5 * time.Minute,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return errors.New("packs: demasiadas redirecciones")
				}
				if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
					return fmt.Errorf("packs: esquema de redirección no permitido (%s)", req.URL.Scheme)
				}
				return nil
			},
		}
	}
	bundledDir := strings.TrimSpace(opts.BundledDir)
	var pub ed25519.PublicKey
	if len(opts.PublicKey) > 0 {
		pub = append(ed25519.PublicKey(nil), opts.PublicKey...)
	} else if bundledDir != "" {
		if fpub, err := LoadFactoryPublicKey(bundledDir); err == nil {
			pub = fpub
		}
	}
	revs := append([]RevokedPackVersion(nil), opts.RevokedVersions...)
	m := &Manager{
		stateDir:      opts.StateDir,
		bundledDir:    bundledDir,
		publicKey:     pub,
		engineVersion: EffectiveEngineVersion(opts.EngineVersion),
		httpClient:    client,
		revocations:   revs,
	}
	// Cargar revocaciones previamente verificadas de packs-index.json si existen.
	m.loadVerifiedRevocationsLocked()
	return m
}

// BundledDir devuelve el directorio de paquetes de fábrica configurado (vacío si no hay).
func (m *Manager) BundledDir() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.bundledDir
}

// SetRevokedVersions actualiza la lista de revocaciones en memoria (útil en tests y sync).
func (m *Manager) SetRevokedVersions(revs []RevokedPackVersion) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.revocations = append([]RevokedPackVersion(nil), revs...)
}

// ApplyVerifiedIndex verifica un packs-index.json firmado y aplica su lista de revocaciones.
func (m *Manager) ApplyVerifiedIndex(raw []byte) (PacksIndex, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	idx, err := VerifyIndexBytes(raw, m.publicKey)
	if err != nil {
		return PacksIndex{}, err
	}
	m.revocations = append([]RevokedPackVersion(nil), idx.RevokedVersions...)
	_ = m.saveVerifiedIndexLocked(raw)
	return idx, nil
}

// PublicKey devuelve una copia de la clave pública Ed25519 configurada.
func (m *Manager) PublicKey() ed25519.PublicKey {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.publicKey) == 0 {
		return nil
	}
	return append(ed25519.PublicKey(nil), m.publicKey...)
}

// EngineVersion devuelve la versión efectiva del motor usada para validar minEngine.
func (m *Manager) EngineVersion() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.engineVersion
}

func (m *Manager) packsRoot() string {
	return filepath.Join(m.stateDir, "packs")
}

func (m *Manager) pointerPath(id string) string {
	return filepath.Join(m.packsRoot(), id+".active.json")
}

func (m *Manager) verifiedIndexPath() string {
	return filepath.Join(m.packsRoot(), "verified-index.json")
}

func (m *Manager) enabledPath() string {
	return filepath.Join(m.packsRoot(), "enabled.json")
}

// readEnabledMapLocked lee <stateDir>/packs/enabled.json (fail-closed: todo false por defecto).
func (m *Manager) readEnabledMapLocked() map[string]bool {
	out := make(map[string]bool)
	if m.stateDir == "" {
		return out
	}
	p := m.enabledPath()
	fi, err := os.Lstat(p)
	if err != nil || fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() || fi.Size() > 1<<20 {
		return out
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return out
	}
	var parsed map[string]bool
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return out
	}
	for k, v := range parsed {
		clean := strings.TrimSpace(strings.ToLower(k))
		if packIDRe.MatchString(clean) {
			out[clean] = v
		}
	}
	return out
}

func (m *Manager) writeEnabledMapLocked(state map[string]bool) error {
	if m.stateDir == "" {
		return errors.New("packs: stateDir no configurado")
	}
	if err := os.MkdirAll(m.packsRoot(), 0o755); err != nil {
		return err
	}
	p := m.enabledPath()
	if fi, err := os.Lstat(p); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: enabled.json no puede ser un symlink", ErrUnsafePath)
	}
	clean := make(map[string]bool, len(state))
	for k, v := range state {
		id := strings.TrimSpace(strings.ToLower(k))
		if packIDRe.MatchString(id) {
			clean[id] = v
		}
	}
	raw, err := json.MarshalIndent(clean, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return atomicWriteFile(p, raw, 0o600)
}

type resolvedPackSource struct {
	dir             string
	version         string
	previousVersion string
	canRollback     bool
	bundled         bool
	found           bool
}

func (m *Manager) findBundledPackLocked(id, pinnedVersion string) (string, string, bool) {
	if m.bundledDir == "" {
		return "", "", false
	}
	if pinnedVersion != "" {
		cand := filepath.Join(m.bundledDir, id+"@"+pinnedVersion)
		if fi, err := os.Lstat(cand); err == nil && fi.IsDir() && fi.Mode()&os.ModeSymlink == 0 {
			return cand, pinnedVersion, true
		}
	}
	entries, err := os.ReadDir(m.bundledDir)
	if err != nil {
		return "", "", false
	}
	prefix := id + "@"
	bestVer := ""
	bestDir := ""
	for _, ent := range entries {
		name := ent.Name()
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		ver := strings.TrimPrefix(name, prefix)
		if !packVersionRe.MatchString(ver) {
			continue
		}
		full := filepath.Join(m.bundledDir, name)
		fi, serr := os.Lstat(full)
		if serr != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if bestVer == "" {
			bestVer = ver
			bestDir = full
			continue
		}
		if cmp, cerr := CompareSemVer(ver, bestVer); cerr == nil && cmp > 0 {
			bestVer = ver
			bestDir = full
		}
	}
	if bestDir == "" {
		return "", "", false
	}
	return bestDir, bestVer, true
}

func (m *Manager) resolvePackSourceLocked(id, pinnedVersion string) (resolvedPackSource, error) {
	ptr, hasPtr, ptrErr := m.readPointerLocked(id)
	if ptrErr != nil {
		return resolvedPackSource{}, ptrErr
	}
	if hasPtr {
		src := resolvedPackSource{
			dir:     PackVersionDir(m.stateDir, id, ptr.ActiveVersion),
			version: ptr.ActiveVersion,
			bundled: false,
			found:   true,
		}
		if ptr.PreviousVersion != "" {
			prevDir := PackVersionDir(m.stateDir, id, ptr.PreviousVersion)
			if fi, err := os.Stat(prevDir); err == nil && fi.IsDir() {
				src.previousVersion = ptr.PreviousVersion
				src.canRollback = true
			}
		}
		return src, nil
	}
	if bDir, bVer, ok := m.findBundledPackLocked(id, pinnedVersion); ok {
		return resolvedPackSource{
			dir:     bDir,
			version: bVer,
			bundled: true,
			found:   true,
		}, nil
	}
	return resolvedPackSource{}, nil
}

// SetEnabled activa o desactiva un paquete verificado persistiendo el estado en
// <stateDir>/packs/enabled.json (0600, escritura atómica). Por defecto todo paquete
// arranca desactivado (0 MB RAM). Antes de activar exige verificación Ed25519 + SHA-256.
func (m *Manager) SetEnabled(id string, enabled bool) (PackStatus, error) {
	id = strings.TrimSpace(strings.ToLower(id))
	if !packIDRe.MatchString(id) {
		return PackStatus{}, fmt.Errorf("packs: id inválido %q", id)
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	spec, ok := FindOfficialPack(id)
	if !ok {
		spec = OfficialPackSpec{ID: id, Optional: true}
	}

	if !enabled {
		enabledMap := m.readEnabledMapLocked()
		enabledMap[id] = false
		if err := m.writeEnabledMapLocked(enabledMap); err != nil {
			return PackStatus{}, err
		}
		return m.inspectSpecLocked(spec, enabledMap), nil
	}

	src, ptrErr := m.resolvePackSourceLocked(spec.ID, spec.PinnedVersion)
	if ptrErr != nil {
		return PackStatus{}, ptrErr
	}
	if !src.found {
		return PackStatus{}, ErrPackNotInstalled
	}
	if rv := CheckRevocation(id, src.version, m.revocations); rv != nil {
		return PackStatus{}, fmt.Errorf("%w: %s@%s (%s)", ErrPackRevoked, id, src.version, rv.Reason)
	}
	maxBytes := resolveMaxBytes(id, 0)
	manifest, err := VerifySignedPackDir(src.dir, m.publicKey, m.engineVersion, m.revocations, maxBytes)
	if err != nil {
		return PackStatus{}, err
	}
	if manifest.ID != id || manifest.Version != src.version {
		return PackStatus{}, fmt.Errorf("packs: manifiesto (%s@%s) no coincide con paquete esperado (%s@%s)", manifest.ID, manifest.Version, id, src.version)
	}

	enabledMap := m.readEnabledMapLocked()
	enabledMap[id] = true
	if err := m.writeEnabledMapLocked(enabledMap); err != nil {
		return PackStatus{}, err
	}
	return m.inspectSpecLocked(spec, enabledMap), nil
}

func (m *Manager) loadVerifiedRevocationsLocked() {
	if len(m.publicKey) != ed25519.PublicKeySize || m.stateDir == "" {
		return
	}
	raw, err := os.ReadFile(m.verifiedIndexPath())
	if err != nil {
		return
	}
	idx, err := VerifyIndexBytes(raw, m.publicKey)
	if err != nil {
		return
	}
	if len(idx.RevokedVersions) > 0 {
		m.revocations = mergeRevocations(m.revocations, idx.RevokedVersions)
	}
}

func (m *Manager) saveVerifiedIndexLocked(raw []byte) error {
	if err := os.MkdirAll(m.packsRoot(), 0o755); err != nil {
		return err
	}
	return atomicWriteFile(m.verifiedIndexPath(), raw, 0o600)
}

func mergeRevocations(base, extra []RevokedPackVersion) []RevokedPackVersion {
	out := append([]RevokedPackVersion(nil), base...)
	for _, r := range extra {
		if CheckRevocation(r.ID, r.Version, out) == nil {
			out = append(out, r)
		}
	}
	return out
}

func (m *Manager) readPointerLocked(id string) (activePointer, bool, error) {
	p := m.pointerPath(id)
	raw, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return activePointer{}, false, nil
		}
		return activePointer{}, false, err
	}
	var ptr activePointer
	if err := json.Unmarshal(raw, &ptr); err != nil {
		return activePointer{}, false, fmt.Errorf("packs: puntero active corrupto para %s: %w", id, err)
	}
	if ptr.ID != id || !packVersionRe.MatchString(ptr.ActiveVersion) {
		return activePointer{}, false, fmt.Errorf("packs: puntero active inválido para %s", id)
	}
	return ptr, true, nil
}

func (m *Manager) writePointerLocked(ptr activePointer) error {
	if err := os.MkdirAll(m.packsRoot(), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(ptr, "", "  ")
	if err != nil {
		return err
	}
	return atomicWriteFile(m.pointerPath(ptr.ID), raw, 0o600)
}

// List devuelve el catálogo completo de paquetes opcionales con su versión instalada
// (sobrescritura de usuario o paquete incluido de fábrica), estado enabled/disabled,
// versión anterior para rollback, tamaño, licencia, capacidades y banderas de aislamiento.
func (m *Manager) List() []PackStatus {
	m.mu.Lock()
	defer m.mu.Unlock()

	enabledMap := m.readEnabledMapLocked()
	specs := OfficialOptionalPacks()
	seen := make(map[string]bool, len(specs))
	out := make([]PackStatus, 0, len(specs))
	for _, spec := range specs {
		seen[spec.ID] = true
		out = append(out, m.inspectSpecLocked(spec, enabledMap))
	}

	// Incluir paquetes adicionales instalados (fuera de los 8 del catálogo, p. ej. personalizados).
	var customIDs []string
	if entries, err := os.ReadDir(m.packsRoot()); err == nil {
		for _, ent := range entries {
			if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".active.json") {
				continue
			}
			id := strings.TrimSuffix(ent.Name(), ".active.json")
			if !seen[id] && packIDRe.MatchString(id) {
				seen[id] = true
				customIDs = append(customIDs, id)
			}
		}
	}
	if m.bundledDir != "" {
		if entries, err := os.ReadDir(m.bundledDir); err == nil {
			for _, ent := range entries {
				if !ent.IsDir() {
					continue
				}
				id, ver, ok := strings.Cut(ent.Name(), "@")
				if !ok || !packIDRe.MatchString(id) || !packVersionRe.MatchString(ver) {
					continue
				}
				if !seen[id] {
					seen[id] = true
					customIDs = append(customIDs, id)
				}
			}
		}
	}
	sort.Strings(customIDs)
	for _, id := range customIDs {
		out = append(out, m.inspectSpecLocked(OfficialPackSpec{
			Order:    len(out) + 1,
			ID:       id,
			Optional: true,
		}, enabledMap))
	}
	return out
}

func (m *Manager) inspectSpecLocked(spec OfficialPackSpec, enabledMap map[string]bool) PackStatus {
	st := PackStatus{
		OfficialPackSpec: spec,
	}
	src, ptrErr := m.resolvePackSourceLocked(spec.ID, spec.PinnedVersion)
	if ptrErr != nil {
		st.Installed = true
		st.VerifyError = ptrErr.Error()
		return st
	}
	if !src.found {
		st.PackDir = PackDirPath(m.stateDir, spec)
		st.OfflineNote = fmt.Sprintf("Módulo opcional %s no instalado. Instalalo con confirmación o importá su .zip firmado offline (cero CDN).", spec.DisplayName)
		return st
	}

	st.PackDir = src.dir
	st.Installed = true
	st.Bundled = src.bundled
	st.InstalledVersion = src.version
	st.PreviousVersion = src.previousVersion
	st.CanRollback = src.canRollback

	if rv := CheckRevocation(spec.ID, src.version, m.revocations); rv != nil {
		st.Revoked = true
		st.RevokedReason = rv.Reason
	}

	maxBytes := resolveMaxBytes(spec.ID, 0)
	manifest, err := VerifySignedPackDir(src.dir, m.publicKey, m.engineVersion, m.revocations, maxBytes)
	if err != nil {
		st.VerifyError = err.Error()
		return st
	}
	if manifest.ID != spec.ID || manifest.Version != src.version {
		st.VerifyError = fmt.Sprintf("manifiesto (%s@%s) no coincide con paquete activo (%s@%s)", manifest.ID, manifest.Version, spec.ID, src.version)
		return st
	}

	var total int64
	for _, fd := range manifest.Files {
		if fi, serr := os.Stat(filepath.Join(src.dir, filepath.FromSlash(fd.Path))); serr == nil {
			total += fi.Size()
		}
	}
	if st.DisplayName == "" {
		st.DisplayName = manifest.ID
	}
	if st.License == "" {
		st.License = manifest.License
	}
	if st.Attribution == "" {
		st.Attribution = manifest.Attribution
	}
	if manifest.EntryFile != "" {
		st.EntryFile = manifest.EntryFile
	}
	if len(st.Capabilities) == 0 && len(manifest.Capabilities) > 0 {
		st.Capabilities = append([]string(nil), manifest.Capabilities...)
	}
	if manifest.NeedsCrossOriginIsolation {
		st.NeedsCrossOriginIsolation = true
	}
	st.Verified = true
	st.Enabled = enabledMap[spec.ID] && !st.Revoked
	st.TotalBytes = total
	st.FileCount = len(manifest.Files)
	if !st.Enabled {
		if st.Bundled {
			st.OfflineNote = fmt.Sprintf("Incluido de fábrica (%s v%s) y desactivado por defecto para ahorrar RAM (0 MB al iniciar). Habilitalo en el Centro de Packs sin descargas.", st.DisplayName, st.InstalledVersion)
		} else {
			st.OfflineNote = fmt.Sprintf("Módulo %s v%s instalado localmente y desactivado (0 MB al iniciar). Habilitalo en el Centro de Packs.", st.DisplayName, st.InstalledVersion)
		}
	}
	return st
}

// ImportZip valida anti-Zip-Slip, verifica firma Ed25519 + SHA-256 de cada archivo,
// instala atómicamente side-by-side en <stateDir>/packs/<id>@<version>/ y conserva
// la versión previa para rollback instantáneo.
func (m *Manager) ImportZip(zipPath string, pubKey ed25519.PublicKey) (Manifest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := pubKey
	if len(key) == 0 {
		key = m.publicKey
	}
	if len(key) != ed25519.PublicKeySize {
		return Manifest{}, ErrMissingPublicKey
	}
	return m.importZipLocked(zipPath, key, "", "", m.revocations)
}

func (m *Manager) importZipLocked(zipPath string, pubKey ed25519.PublicKey, expectedID, expectedVersion string, revocations []RevokedPackVersion) (Manifest, error) {
	if len(pubKey) != ed25519.PublicKeySize {
		return Manifest{}, ErrMissingPublicKey
	}
	if err := os.MkdirAll(m.packsRoot(), 0o755); err != nil {
		return Manifest{}, fmt.Errorf("packs: creando directorio de paquetes: %w", err)
	}

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return Manifest{}, fmt.Errorf("packs: abriendo zip: %w", err)
	}
	defer zr.Close()

	if len(zr.File) == 0 {
		return Manifest{}, errors.New("packs: archivo zip vacío")
	}
	if len(zr.File) > maxZipFileEntries {
		return Manifest{}, fmt.Errorf("packs: el zip supera el máximo de %d entradas", maxZipFileEntries)
	}

	stagingDir := filepath.Join(m.packsRoot(), ".staging-"+randomHex(8))
	if err := os.MkdirAll(stagingDir, 0o755); err != nil {
		return Manifest{}, fmt.Errorf("packs: creando staging: %w", err)
	}
	cleanupStaging := true
	defer func() {
		if cleanupStaging {
			_ = os.RemoveAll(stagingDir)
		}
	}()

	absStaging, err := filepath.Abs(stagingDir)
	if err != nil {
		return Manifest{}, err
	}

	extractedFiles := make(map[string]bool)
	var totalExtracted int64
	for _, f := range zr.File {
		if f.Mode()&os.ModeSymlink != 0 {
			return Manifest{}, fmt.Errorf("%w: symlink prohibido en zip (%q)", ErrUnsafePath, f.Name)
		}
		rawName := f.Name
		if strings.HasSuffix(rawName, "/") {
			// Directorio: validar que tampoco contenga traversal.
			trimmed := strings.TrimSuffix(rawName, "/")
			if trimmed != "" {
				if _, err := cleanPackRelPath(trimmed); err != nil {
					return Manifest{}, fmt.Errorf("%w: directorio inseguro en zip (%q)", ErrUnsafePath, rawName)
				}
			}
			continue
		}
		if !f.Mode().IsRegular() && f.Mode() != 0 {
			return Manifest{}, fmt.Errorf("%w: entrada no regular en zip (%q)", ErrUnsafePath, rawName)
		}
		cleanRel, err := cleanPackRelPath(rawName)
		if err != nil {
			return Manifest{}, fmt.Errorf("%w: zip-slip detectado en %q", ErrUnsafePath, rawName)
		}
		if extractedFiles[cleanRel] {
			return Manifest{}, fmt.Errorf("packs: archivo duplicado en zip (%q)", cleanRel)
		}
		target := filepath.Join(absStaging, filepath.FromSlash(cleanRel))
		if !isWithinRoot(absStaging, target) {
			return Manifest{}, fmt.Errorf("%w: %q escapa del staging", ErrUnsafePath, rawName)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return Manifest{}, err
		}

		rc, err := f.Open()
		if err != nil {
			return Manifest{}, fmt.Errorf("packs: leyendo %q del zip: %w", cleanRel, err)
		}
		remaining := MaxHeavyPackBytes - totalExtracted
		if remaining < 0 {
			rc.Close()
			return Manifest{}, fmt.Errorf("packs: el zip supera el tope absoluto de %d bytes", MaxHeavyPackBytes)
		}
		outFile, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			rc.Close()
			return Manifest{}, err
		}
		n, copyErr := io.Copy(outFile, io.LimitReader(rc, remaining+1))
		closeOutErr := outFile.Close()
		rc.Close()
		if copyErr != nil {
			return Manifest{}, fmt.Errorf("packs: extrayendo %q: %w", cleanRel, copyErr)
		}
		if closeOutErr != nil {
			return Manifest{}, closeOutErr
		}
		totalExtracted += n
		if totalExtracted > MaxHeavyPackBytes {
			return Manifest{}, fmt.Errorf("packs: el paquete extraído supera el tope de %d bytes", MaxHeavyPackBytes)
		}
		extractedFiles[cleanRel] = true
	}

	if !extractedFiles["manifest.json"] {
		return Manifest{}, errors.New("packs: falta manifest.json firmado en la raíz del zip")
	}

	// Verificar firma Ed25519, PL-13, minEngine, revocación y SHA-256 de todos los archivos declarados.
	manifest, err := VerifySignedPackDir(absStaging, pubKey, m.engineVersion, revocations, 0)
	if err != nil {
		return Manifest{}, err
	}
	if expectedID != "" && manifest.ID != expectedID {
		return Manifest{}, fmt.Errorf("packs: el zip corresponde a %q pero se solicitó %q", manifest.ID, expectedID)
	}
	if expectedVersion != "" && manifest.Version != expectedVersion {
		return Manifest{}, fmt.Errorf("packs: la versión del zip (%s) no coincide con el índice verificado (%s)", manifest.Version, expectedVersion)
	}

	// Rechazar cualquier archivo extra no declarado en manifest.json (cero archivos ocultos/no firmados).
	declared := make(map[string]bool, len(manifest.Files)+1)
	declared["manifest.json"] = true
	for _, fd := range manifest.Files {
		cleanRel, _ := cleanPackRelPath(fd.Path)
		declared[cleanRel] = true
	}
	for rel := range extractedFiles {
		if !declared[rel] {
			return Manifest{}, fmt.Errorf("packs: archivo no declarado ni firmado dentro del zip (%q)", rel)
		}
	}

	// Activar side-by-side de manera atómica preservando la versión anterior para rollback.
	curPtr, hasCur, _ := m.readPointerLocked(manifest.ID)
	destDir := PackVersionDir(m.stateDir, manifest.ID, manifest.Version)

	var backupDir string
	if _, err := os.Stat(destDir); err == nil {
		backupDir = filepath.Join(m.packsRoot(), ".backup-"+manifest.ID+"-"+randomHex(6))
		if err := renameWithRetry(destDir, backupDir); err != nil {
			return Manifest{}, fmt.Errorf("packs: respaldando versión existente: %w", err)
		}
	}

	if err := renameWithRetry(absStaging, destDir); err != nil {
		if backupDir != "" {
			_ = renameWithRetry(backupDir, destDir)
		}
		return Manifest{}, fmt.Errorf("packs: promoviendo versión verificada: %w", err)
	}
	cleanupStaging = false

	newPtr := activePointer{
		ID:            manifest.ID,
		ActiveVersion: manifest.Version,
		UpdatedAt:     time.Now().UTC().Format(time.RFC3339),
	}
	if hasCur {
		if curPtr.ActiveVersion != "" && curPtr.ActiveVersion != manifest.Version {
			newPtr.PreviousVersion = curPtr.ActiveVersion
		} else if curPtr.PreviousVersion != "" && curPtr.PreviousVersion != manifest.Version {
			newPtr.PreviousVersion = curPtr.PreviousVersion
		}
	}
	if err := m.writePointerLocked(newPtr); err != nil {
		// Revertir directorio si falló el puntero atómico.
		_ = os.RemoveAll(destDir)
		if backupDir != "" {
			_ = renameWithRetry(backupDir, destDir)
		}
		return Manifest{}, fmt.Errorf("packs: escribiendo puntero active: %w", err)
	}
	if backupDir != "" {
		_ = os.RemoveAll(backupDir)
	}
	return manifest, nil
}

// DownloadAndInstall descarga e instala un paquete SOLO si confirm == true,
// verificando firma Ed25519 del índice, SHA-256 del archivo descargado,
// firma Ed25519 del manifest.json y SHA-256 de cada archivo antes de activar.
// Una descarga interrumpida deja la versión previa 100% intacta.
func (m *Manager) DownloadAndInstall(ctx context.Context, id, indexURL string, confirm bool) (Manifest, error) {
	if !confirm {
		return Manifest{}, ErrConfirmRequired
	}
	id = strings.TrimSpace(strings.ToLower(id))
	if !packIDRe.MatchString(id) {
		return Manifest{}, fmt.Errorf("packs: id inválido %q", id)
	}
	parsedIndex, err := url.Parse(strings.TrimSpace(indexURL))
	if err != nil || (parsedIndex.Scheme != "http" && parsedIndex.Scheme != "https") || parsedIndex.Host == "" {
		return Manifest{}, fmt.Errorf("packs: indexURL inválida %q", indexURL)
	}

	m.mu.Lock()
	pubKey := append(ed25519.PublicKey(nil), m.publicKey...)
	engineVersion := m.engineVersion
	client := m.httpClient
	m.mu.Unlock()

	if len(pubKey) != ed25519.PublicKeySize {
		return Manifest{}, ErrMissingPublicKey
	}

	// 1. Descargar y verificar packs-index.json firmado por Ed25519.
	idxRaw, err := fetchBounded(ctx, client, parsedIndex.String(), maxIndexBytes)
	if err != nil {
		return Manifest{}, fmt.Errorf("packs: descargando índice: %w", err)
	}
	idx, err := VerifyIndexBytes(idxRaw, pubKey)
	if err != nil {
		return Manifest{}, err
	}

	m.mu.Lock()
	m.revocations = mergeRevocations(m.revocations, idx.RevokedVersions)
	revs := append([]RevokedPackVersion(nil), m.revocations...)
	_ = m.saveVerifiedIndexLocked(idxRaw)
	m.mu.Unlock()

	var entry *PackIndexEntry
	for i := range idx.Packs {
		if strings.EqualFold(idx.Packs[i].ID, id) {
			e := idx.Packs[i]
			entry = &e
			break
		}
	}
	if entry == nil {
		return Manifest{}, fmt.Errorf("packs: paquete %q no encontrado en packs-index.json", id)
	}
	if err := CheckEngineCompatibility(entry.MinEngine, engineVersion); err != nil {
		return Manifest{}, err
	}
	if rv := CheckRevocation(entry.ID, entry.Version, revs); rv != nil {
		return Manifest{}, fmt.Errorf("%w: %s@%s (%s)", ErrPackRevoked, entry.ID, entry.Version, rv.Reason)
	}

	archiveURL, err := resolveArchiveURL(parsedIndex, entry.ArchiveURL)
	if err != nil {
		return Manifest{}, err
	}
	maxBytes := resolveMaxBytes(entry.ID, 0)
	if entry.ArchiveSize > maxBytes {
		return Manifest{}, fmt.Errorf("packs: archivo remoto (%d bytes) supera el tope permitido (%d bytes)", entry.ArchiveSize, maxBytes)
	}

	// 2. Descargar archivo zip a temporal acotado, validando SHA-256 en streaming.
	if err := os.MkdirAll(m.packsRoot(), 0o755); err != nil {
		return Manifest{}, err
	}
	tmpZip := filepath.Join(m.packsRoot(), ".download-"+entry.ID+"-"+randomHex(8)+".zip")
	defer os.Remove(tmpZip)

	gotHash, gotSize, err := downloadFileWithSHA256(ctx, client, archiveURL, tmpZip, maxBytes)
	if err != nil {
		return Manifest{}, fmt.Errorf("packs: descarga interrumpida (versión anterior intacta): %w", err)
	}
	if entry.ArchiveSize > 0 && gotSize != entry.ArchiveSize {
		return Manifest{}, fmt.Errorf("%w: tamaño descargado (%d) distinto del índice (%d)", ErrTamperedFile, gotSize, entry.ArchiveSize)
	}
	wantHash := strings.ToLower(strings.TrimSpace(entry.ArchiveSHA256))
	if gotHash != wantHash {
		return Manifest{}, fmt.Errorf("%w: SHA-256 del zip no coincide (esperado %s, real %s)", ErrTamperedFile, wantHash, gotHash)
	}

	// 3. Importar y activar atómicamente tras verificar Ed25519 del manifest.json y cada archivo.
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.importZipLocked(tmpZip, pubKey, entry.ID, entry.Version, revs)
}

// Rollback cambia el puntero active a la versión anterior verificada criptográficamente.
func (m *Manager) Rollback(id string) (Manifest, error) {
	id = strings.TrimSpace(strings.ToLower(id))
	if !packIDRe.MatchString(id) {
		return Manifest{}, fmt.Errorf("packs: id inválido %q", id)
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	ptr, ok, err := m.readPointerLocked(id)
	if err != nil {
		return Manifest{}, err
	}
	if !ok {
		return Manifest{}, ErrPackNotInstalled
	}
	if ptr.PreviousVersion == "" {
		return Manifest{}, ErrNoRollbackVersion
	}

	prevDir := PackVersionDir(m.stateDir, id, ptr.PreviousVersion)
	manifest, err := VerifySignedPackDir(prevDir, m.publicKey, m.engineVersion, m.revocations, 0)
	if err != nil {
		return Manifest{}, fmt.Errorf("packs: la versión anterior %s@%s no superó verificación: %w", id, ptr.PreviousVersion, err)
	}
	if manifest.ID != id || manifest.Version != ptr.PreviousVersion {
		return Manifest{}, fmt.Errorf("packs: manifiesto anterior inesperado (%s@%s)", manifest.ID, manifest.Version)
	}

	newPtr := activePointer{
		ID:            id,
		ActiveVersion: ptr.PreviousVersion,
		UpdatedAt:     time.Now().UTC().Format(time.RFC3339),
	}
	if err := m.writePointerLocked(newPtr); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

// Uninstall elimina limpiamente el puntero activo y todas las versiones instaladas de id.
func (m *Manager) Uninstall(id string) error {
	id = strings.TrimSpace(strings.ToLower(id))
	if !packIDRe.MatchString(id) {
		return fmt.Errorf("packs: id inválido %q", id)
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	removedAny := false
	ptrPath := m.pointerPath(id)
	if err := os.Remove(ptrPath); err == nil {
		removedAny = true
	} else if !os.IsNotExist(err) {
		return err
	}

	prefix := id + "@"
	entries, err := os.ReadDir(m.packsRoot())
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, ent := range entries {
		if strings.HasPrefix(ent.Name(), prefix) {
			if err := os.RemoveAll(filepath.Join(m.packsRoot(), ent.Name())); err != nil {
				return err
			}
			removedAny = true
		}
	}
	if !removedAny {
		return ErrPackNotInstalled
	}
	enabledMap := m.readEnabledMapLocked()
	if enabledMap[id] {
		enabledMap[id] = false
		_ = m.writeEnabledMapLocked(enabledMap)
	}
	return nil
}

// ServePackFile sirve un archivo verificado de un paquete instalado y HABILITADO aplicando:
// - bloqueo estricto 403 pack_disabled cuando el paquete está desactivado (0 MB RAM)
// - jaula estricta de rutas (anti traversal y anti symlink)
// - verificación criptográfica Ed25519 + SHA-256 + no revocación
// - X-Content-Type-Options: nosniff
// - Content-Security-Policy estricta (cero CDN / orígenes externos)
// - COOP + COEP cuando el paquete declara needsCrossOriginIsolation: true.
func (m *Manager) ServePackFile(w http.ResponseWriter, r *http.Request, id, relPath string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	id = strings.TrimSpace(strings.ToLower(id))
	if !packIDRe.MatchString(id) {
		writePackJSON(w, http.StatusBadRequest, map[string]any{"error": "id de paquete inválido", "code": "invalid_pack_id"})
		return
	}
	cleanRel, err := cleanPackRelPath(relPath)
	if err != nil {
		writePackJSON(w, http.StatusForbidden, map[string]any{"error": err.Error(), "code": "unsafe_path"})
		return
	}

	pinnedVer := ""
	if spec, found := FindOfficialPack(id); found {
		pinnedVer = spec.PinnedVersion
	}

	m.mu.Lock()
	src, ptrErr := m.resolvePackSourceLocked(id, pinnedVer)
	enabled := m.readEnabledMapLocked()[id]
	pubKey := append(ed25519.PublicKey(nil), m.publicKey...)
	engineVersion := m.engineVersion
	revs := append([]RevokedPackVersion(nil), m.revocations...)
	m.mu.Unlock()

	if ptrErr != nil {
		writePackJSON(w, http.StatusForbidden, map[string]any{"error": ptrErr.Error(), "code": "pack_unverified"})
		return
	}
	if !src.found {
		writePackJSON(w, http.StatusNotFound, map[string]any{"error": ErrPackNotInstalled.Error(), "code": "pack_not_installed"})
		return
	}
	if !enabled {
		writePackJSON(w, http.StatusForbidden, map[string]any{
			"error": ErrPackDisabled.Error(),
			"code":  "pack_disabled",
			"id":    id,
		})
		return
	}
	if rv := CheckRevocation(id, src.version, revs); rv != nil {
		writePackJSON(w, http.StatusForbidden, map[string]any{
			"error":  fmt.Sprintf("%s@%s revocado: %s", id, src.version, rv.Reason),
			"code":   "pack_revoked",
			"reason": rv.Reason,
		})
		return
	}

	packDir := src.dir
	manifest, err := VerifySignedPackDir(packDir, pubKey, engineVersion, revs, 0)
	if err != nil {
		writePackJSON(w, http.StatusForbidden, map[string]any{"error": err.Error(), "code": "pack_unverified"})
		return
	}
	if manifest.ID != id || manifest.Version != src.version {
		writePackJSON(w, http.StatusForbidden, map[string]any{"error": "manifiesto no coincide con versión activa", "code": "pack_unverified"})
		return
	}

	serveRel := ""
	contentEncoding := ""
	hasBrotli := false
	brCandidate := cleanRel + ".br"
	for _, fd := range manifest.Files {
		c, cerr := cleanPackRelPath(fd.Path)
		if cerr != nil {
			continue
		}
		if c == cleanRel {
			serveRel = cleanRel
			break
		}
		if !strings.HasSuffix(cleanRel, ".br") && c == brCandidate {
			hasBrotli = true
		}
	}
	if serveRel == "" && hasBrotli {
		serveRel = brCandidate
		contentEncoding = "br"
	}
	if serveRel == "" {
		writePackJSON(w, http.StatusNotFound, map[string]any{"error": "archivo no declarado en manifest.json", "code": "file_not_declared"})
		return
	}

	absDir, err := filepath.Abs(packDir)
	if err != nil {
		writePackJSON(w, http.StatusInternalServerError, map[string]any{"error": "error resolviendo paquete"})
		return
	}
	evalDir, err := filepath.EvalSymlinks(absDir)
	if err != nil {
		writePackJSON(w, http.StatusForbidden, map[string]any{"error": ErrUnsafePath.Error(), "code": "unsafe_path"})
		return
	}
	fullPath := filepath.Join(absDir, filepath.FromSlash(serveRel))
	if !isWithinRoot(absDir, fullPath) {
		writePackJSON(w, http.StatusForbidden, map[string]any{"error": ErrUnsafePath.Error(), "code": "unsafe_path"})
		return
	}
	if err := ensureNoSymlinkSegments(absDir, serveRel); err != nil {
		writePackJSON(w, http.StatusForbidden, map[string]any{"error": err.Error(), "code": "unsafe_path"})
		return
	}
	fi, err := os.Lstat(fullPath)
	if err != nil || fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
		writePackJSON(w, http.StatusForbidden, map[string]any{"error": "archivo inválido o symlink prohibido", "code": "unsafe_path"})
		return
	}
	evalFull, err := filepath.EvalSymlinks(fullPath)
	if err != nil || !isWithinRoot(evalDir, evalFull) {
		writePackJSON(w, http.StatusForbidden, map[string]any{"error": ErrUnsafePath.Error(), "code": "unsafe_path"})
		return
	}

	f, err := os.Open(evalFull)
	if err != nil {
		writePackJSON(w, http.StatusInternalServerError, map[string]any{"error": "error abriendo archivo"})
		return
	}
	defer f.Close()

	needsCOI := manifest.NeedsCrossOriginIsolation
	if spec, found := FindOfficialPack(id); found && spec.NeedsCrossOriginIsolation {
		needsCOI = true
	}

	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", strictPackCSP)
	if needsCOI {
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("Cross-Origin-Embedder-Policy", "require-corp")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	}
	if contentEncoding != "" {
		w.Header().Set("Content-Encoding", contentEncoding)
		w.Header().Add("Vary", "Accept-Encoding")
	}
	if ct := packContentType(cleanRel); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	http.ServeContent(w, r, filepath.Base(cleanRel), fi.ModTime(), f)
}

func packContentType(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".js", ".mjs":
		return "application/javascript; charset=utf-8"
	case ".wasm":
		return "application/wasm"
	case ".css":
		return "text/css; charset=utf-8"
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".woff2":
		return "font/woff2"
	case ".woff":
		return "font/woff"
	case ".ttf":
		return "font/ttf"
	case ".traineddata", ".gz", ".data", ".bin", ".mem":
		return "application/octet-stream"
	default:
		return ""
	}
}

func writePackJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fetchBounded(ctx context.Context, client *http.Client, targetURL string, maxBytes int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d al consultar %s", resp.StatusCode, targetURL)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("respuesta supera el límite de %d bytes", maxBytes)
	}
	return data, nil
}

func downloadFileWithSHA256(ctx context.Context, client *http.Client, targetURL, dstPath string, maxBytes int64) (string, int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", 0, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("HTTP %d descargando paquete", resp.StatusCode)
	}
	f, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", 0, err
	}
	h := sha256.New()
	mw := io.MultiWriter(f, h)
	n, copyErr := io.Copy(mw, io.LimitReader(resp.Body, maxBytes+1))
	closeErr := f.Close()
	if copyErr != nil {
		return "", 0, copyErr
	}
	if closeErr != nil {
		return "", 0, closeErr
	}
	if n > maxBytes {
		return "", 0, fmt.Errorf("paquete descargado supera el límite de %d bytes", maxBytes)
	}
	if resp.ContentLength > 0 && n != resp.ContentLength {
		return "", 0, fmt.Errorf("descarga truncada (%d de %d bytes)", n, resp.ContentLength)
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func resolveArchiveURL(base *url.URL, rawArchive string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(rawArchive))
	if err != nil {
		return "", fmt.Errorf("packs: archiveUrl inválida %q: %w", rawArchive, err)
	}
	resolved := base.ResolveReference(u)
	if resolved.Scheme != "http" && resolved.Scheme != "https" || resolved.Host == "" {
		return "", fmt.Errorf("packs: esquema no permitido en archiveUrl %q", resolved.String())
	}
	return resolved.String(), nil
}

func atomicWriteFile(dst string, data []byte, perm os.FileMode) error {
	tmp := dst + ".tmp." + randomHex(6)
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := renameWithRetry(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func renameWithRetry(src, dst string) error {
	var err error
	for i := 0; i < 6; i++ {
		err = os.Rename(src, dst)
		if err == nil {
			return nil
		}
		time.Sleep(25 * time.Millisecond)
	}
	return err
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}
