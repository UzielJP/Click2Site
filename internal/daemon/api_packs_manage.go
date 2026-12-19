package daemon

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"click2site/internal/packs"
)

// registerPacksManageRoutes monta los endpoints de Etapa 3 para el gestor de paquetes
// firmados con Ed25519 y el puente híbrido FFmpeg nativo de PC.
// Todas las rutas quedan protegidas por d.auth(mux) (Host/Origin loopback + token).
func (d *Daemon) registerPacksManageRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/packs/catalog", d.handlePacksCatalog)
	mux.HandleFunc("/packs/toggle", d.handlePacksToggle)
	mux.HandleFunc("/packs/import-zip", d.handlePacksImportZip)
	mux.HandleFunc("/packs/install", d.handlePacksInstall)
	mux.HandleFunc("/packs/rollback", d.handlePacksRollback)
	mux.HandleFunc("/packs/uninstall", d.handlePacksUninstall)
	mux.HandleFunc("/packs/serve/", d.handlePacksServe)
	mux.HandleFunc("/packs/ffmpeg/status", d.handlePacksFFmpegStatus)
	mux.HandleFunc("/packs/ffmpeg/run", d.handlePacksFFmpegRun)
}

func (d *Daemon) packsManager() *packs.Manager {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.packsMgr != nil {
		return d.packsMgr
	}
	bundledDir := strings.TrimSpace(d.opts.PacksBundledDir)
	if bundledDir == "" {
		bundledDir = packs.ResolveBundledPacksDir("")
	}
	pub := d.loadTrustedPacksPublicKeyLocked(bundledDir)
	d.packsMgr = packs.NewManager(packs.ManagerOptions{
		StateDir:      d.stateDir,
		BundledDir:    bundledDir,
		PublicKey:     pub,
		EngineVersion: Version,
	})
	return d.packsMgr
}

// loadTrustedPacksPublicKeyLocked resuelve la clave pública Ed25519 de confianza:
// 1) opts.PacksPublicKey, 2) <stateDir>/packs/trusted-pubkey.txt, 3) SUISO_PACKS_PUBKEY,
// 4) <bundledDir>/factory-pubkey.txt (para packs firmados incluidos de fábrica).
// Si no hay ninguna configurada devuelve nil (el gestor falla cerrado: fail-closed).
func (d *Daemon) loadTrustedPacksPublicKeyLocked(bundledDir string) ed25519.PublicKey {
	if len(d.opts.PacksPublicKey) == ed25519.PublicKeySize {
		return append(ed25519.PublicKey(nil), d.opts.PacksPublicKey...)
	}
	if d.stateDir != "" {
		keyPath := filepath.Join(d.stateDir, "packs", "trusted-pubkey.txt")
		if pub, err := packs.LoadPublicKeyFile(keyPath); err == nil {
			return pub
		}
	}
	if envKey := strings.TrimSpace(os.Getenv("SUISO_PACKS_PUBKEY")); envKey != "" {
		if pub, err := packs.ParsePublicKey(envKey); err == nil {
			return pub
		}
	}
	if bundledDir != "" {
		if pub, err := packs.LoadFactoryPublicKey(bundledDir); err == nil {
			return pub
		}
	}
	return nil
}

func writePackManageError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, packs.ErrConfirmRequired):
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "code": "confirm_required"})
	case errors.Is(err, packs.ErrPackDisabled):
		writeJSON(w, http.StatusForbidden, map[string]any{"error": err.Error(), "code": "pack_disabled"})
	case errors.Is(err, packs.ErrMissingPublicKey):
		writeJSON(w, http.StatusForbidden, map[string]any{"error": err.Error(), "code": "missing_public_key"})
	case errors.Is(err, packs.ErrInvalidSignature):
		writeJSON(w, http.StatusForbidden, map[string]any{"error": err.Error(), "code": "invalid_signature"})
	case errors.Is(err, packs.ErrTamperedFile):
		writeJSON(w, http.StatusForbidden, map[string]any{"error": err.Error(), "code": "tampered_file"})
	case errors.Is(err, packs.ErrPackRevoked):
		writeJSON(w, http.StatusForbidden, map[string]any{"error": err.Error(), "code": "pack_revoked"})
	case errors.Is(err, packs.ErrEngineIncompatible):
		writeJSON(w, http.StatusForbidden, map[string]any{"error": err.Error(), "code": "engine_incompatible"})
	case errors.Is(err, packs.ErrUnsafePath):
		writeJSON(w, http.StatusForbidden, map[string]any{"error": err.Error(), "code": "unsafe_path"})
	case errors.Is(err, packs.ErrPackNotInstalled):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error(), "code": "pack_not_installed"})
	case errors.Is(err, packs.ErrNoRollbackVersion):
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "code": "no_rollback_version"})
	case errors.Is(err, packs.ErrOutputExists):
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "code": "output_exists"})
	case errors.Is(err, packs.ErrFFmpegUnavailable):
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": err.Error(), "code": "ffmpeg_unavailable"})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "code": "bad_request"})
	}
}

func (d *Daemon) handlePacksCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	mgr := d.packsManager()
	writeJSON(w, http.StatusOK, map[string]any{
		"packs":         mgr.List(),
		"ffmpeg":        packs.DetectNativeFFmpeg(r.Context()),
		"engineVersion": mgr.EngineVersion(),
		"hasPublicKey":  len(mgr.PublicKey()) == ed25519.PublicKeySize,
	})
}

func (d *Daemon) handlePacksToggle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID      string `json:"id"`
		Enabled bool   `json:"enabled"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	mgr := d.packsManager()
	packSt, err := mgr.SetEnabled(req.ID, req.Enabled)
	if err != nil {
		writePackManageError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"pack":  packSt,
		"packs": mgr.List(),
	})
}

func (d *Daemon) handlePacksImportZip(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	mgr := d.packsManager()
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))

	var (
		zipPath     string
		cleanupPath string
	)
	defer func() {
		if cleanupPath != "" {
			_ = os.Remove(cleanupPath)
		}
	}()

	switch {
	case strings.HasPrefix(ct, "application/zip"), strings.HasPrefix(ct, "application/octet-stream"):
		tmp, err := d.saveUploadedPackZip(w, r.Body)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "code": "upload_failed"})
			return
		}
		zipPath = tmp
		cleanupPath = tmp

	case strings.HasPrefix(ct, "multipart/form-data"):
		r.Body = http.MaxBytesReader(w, r.Body, packs.MaxHeavyPackBytes+1<<20)
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "formulario multipart inválido", "code": "bad_multipart"})
			return
		}
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "falta el campo 'file' con el .zip", "code": "missing_file"})
			return
		}
		defer file.Close()
		tmp, err := d.saveUploadedPackZip(w, file)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "code": "upload_failed"})
			return
		}
		zipPath = tmp
		cleanupPath = tmp

	default:
		var req struct {
			ZipPath string `json:"zipPath"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
			return
		}
		zipPath = strings.TrimSpace(req.ZipPath)
		if zipPath == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "zipPath es obligatorio"})
			return
		}
		fi, err := os.Lstat(zipPath)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "archivo .zip no encontrado"})
			return
		}
		if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "zipPath debe ser un archivo regular (sin symlinks)", "code": "unsafe_path"})
			return
		}
		if fi.Size() > packs.MaxHeavyPackBytes {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "el archivo .zip supera el tamaño máximo permitido"})
			return
		}
	}

	manifest, err := mgr.ImportZip(zipPath, nil)
	if err != nil {
		writePackManageError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"manifest": manifest,
		"packs":    mgr.List(),
	})
}

func (d *Daemon) saveUploadedPackZip(w http.ResponseWriter, src io.Reader) (string, error) {
	packsDir := filepath.Join(d.stateDir, "packs")
	if err := os.MkdirAll(packsDir, 0o755); err != nil {
		return "", err
	}
	var rnd [8]byte
	_, _ = rand.Read(rnd[:])
	tmpPath := filepath.Join(packsDir, ".upload-"+hex.EncodeToString(rnd[:])+".zip")
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	limited := http.MaxBytesReader(w, io.NopCloser(src), packs.MaxHeavyPackBytes+1)
	n, copyErr := io.Copy(f, io.LimitReader(limited, packs.MaxHeavyPackBytes+1))
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("error leyendo .zip: %w", copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return "", closeErr
	}
	if n == 0 {
		_ = os.Remove(tmpPath)
		return "", errors.New("archivo .zip vacío")
	}
	if n > packs.MaxHeavyPackBytes {
		_ = os.Remove(tmpPath)
		return "", errors.New("archivo .zip supera el límite máximo permitido")
	}
	return tmpPath, nil
}

func (d *Daemon) handlePacksInstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID       string `json:"id"`
		IndexURL string `json:"indexUrl"`
		Confirm  bool   `json:"confirm"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	if !req.Confirm {
		writePackManageError(w, packs.ErrConfirmRequired)
		return
	}
	mgr := d.packsManager()
	manifest, err := mgr.DownloadAndInstall(r.Context(), req.ID, req.IndexURL, req.Confirm)
	if err != nil {
		writePackManageError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"manifest": manifest,
		"packs":    mgr.List(),
	})
}

func (d *Daemon) handlePacksRollback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	mgr := d.packsManager()
	manifest, err := mgr.Rollback(req.ID)
	if err != nil {
		writePackManageError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"manifest": manifest,
		"packs":    mgr.List(),
	})
}

func (d *Daemon) handlePacksUninstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	mgr := d.packsManager()
	if err := mgr.Uninstall(req.ID); err != nil {
		writePackManageError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"packs": mgr.List(),
	})
}

func (d *Daemon) handlePacksServe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	// Bloquear secuencias codificadas de traversal antes de ServeMux / limpieza de rutas.
	rawLower := strings.ToLower(r.URL.EscapedPath())
	if strings.Contains(rawLower, "%2e%2e") || strings.Contains(rawLower, "..") || strings.Contains(rawLower, "%5c") || strings.Contains(rawLower, "\\") {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": packs.ErrUnsafePath.Error(), "code": "unsafe_path"})
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/packs/serve/")
	id, relPath, ok := strings.Cut(rest, "/")
	if !ok || strings.TrimSpace(id) == "" || strings.TrimSpace(relPath) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "ruta esperada: /packs/serve/{id}/{path}", "code": "invalid_route"})
		return
	}
	d.packsManager().ServePackFile(w, r, id, relPath)
}

func (d *Daemon) handlePacksFFmpegStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, packs.DetectNativeFFmpeg(r.Context()))
}

func (d *Daemon) handlePacksFFmpegRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req packs.FFmpegRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	if strings.TrimSpace(req.RootDir) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "root es obligatorio"})
		return
	}
	if _, err := d.openExplorer(req.RootDir); err != nil {
		writeExplorerStatus(w, err)
		return
	}
	res, err := packs.RunNativeFFmpeg(r.Context(), req, nil)
	if err != nil {
		writePackManageError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"result": res,
	})
}
