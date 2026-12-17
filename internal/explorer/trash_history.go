package explorer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Trash mueve un archivo o carpeta a la papelera externa recuperable (H1-05).
func (s *Store) Trash(relPath string) (TrashItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	srcAbs, cleanRel, err := s.Resolve(relPath)
	if err != nil {
		return TrashItem{}, err
	}
	if cleanRel == "" {
		return TrashItem{}, errors.New("no se puede enviar la carpeta raíz a la papelera")
	}
	info, err := os.Stat(srcAbs)
	if err != nil {
		return TrashItem{}, err
	}
	id := newRandomID("tr")
	itemDir := filepath.Join(s.metaDir, "trash", id)
	if err := os.MkdirAll(itemDir, 0o700); err != nil {
		return TrashItem{}, err
	}
	payloadPath := filepath.Join(itemDir, "payload")
	if err := moveCrossVolume(srcAbs, payloadPath, info.IsDir()); err != nil {
		_ = os.RemoveAll(itemDir)
		return TrashItem{}, err
	}

	item := TrashItem{
		ID:              id,
		Name:            info.Name(),
		OriginalRelPath: cleanRel,
		IsDir:           info.IsDir(),
		Size:            info.Size(),
		DeletedAt:       time.Now().UTC().Format(time.RFC3339),
	}
	metaBytes, _ := json.MarshalIndent(item, "", "  ")
	if err := os.WriteFile(filepath.Join(itemDir, "manifest.json"), metaBytes, 0o600); err != nil {
		return TrashItem{}, err
	}
	return item, nil
}

// ListTrash devuelve los elementos en la papelera ordenados del más reciente al más antiguo.
func (s *Store) ListTrash() ([]TrashItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	trashRoot := filepath.Join(s.metaDir, "trash")
	entries, err := os.ReadDir(trashRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return []TrashItem{}, nil
		}
		return nil, err
	}
	out := make([]TrashItem, 0, len(entries))
	for _, de := range entries {
		if !de.IsDir() {
			continue
		}
		raw, rerr := os.ReadFile(filepath.Join(trashRoot, de.Name(), "manifest.json"))
		if rerr != nil {
			continue
		}
		var it TrashItem
		if json.Unmarshal(raw, &it) == nil && it.ID != "" {
			out = append(out, it)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DeletedAt > out[j].DeletedAt })
	return out, nil
}

// RestoreTrash restaura un elemento de la papelera a su ruta original (H1-05).
func (s *Store) RestoreTrash(id string, overwrite bool) (TrashItem, ConflictInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !isSafeID(id) {
		return TrashItem{}, ConflictInfo{}, ErrInvalidName
	}
	itemDir := filepath.Join(s.metaDir, "trash", id)
	raw, err := os.ReadFile(filepath.Join(itemDir, "manifest.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return TrashItem{}, ConflictInfo{}, ErrNotFound
		}
		return TrashItem{}, ConflictInfo{}, err
	}
	var item TrashItem
	if err := json.Unmarshal(raw, &item); err != nil {
		return TrashItem{}, ConflictInfo{}, err
	}
	dstAbs, cleanDst, err := s.ResolveNew(item.OriginalRelPath)
	if err != nil {
		return TrashItem{}, ConflictInfo{}, err
	}
	if ci, exists := statConflict(dstAbs, cleanDst); exists {
		if !overwrite {
			return item, ci, ErrConflict
		}
		if !ci.IsDir {
			_, _ = s.backupFileLocked(dstAbs, cleanDst, "local", "respaldo antes de restaurar papelera")
		}
		if err := os.RemoveAll(dstAbs); err != nil {
			return item, ConflictInfo{}, err
		}
	}
	if err := os.MkdirAll(filepath.Dir(dstAbs), 0o755); err != nil {
		return item, ConflictInfo{}, err
	}
	payloadPath := filepath.Join(itemDir, "payload")
	if err := moveCrossVolume(payloadPath, dstAbs, item.IsDir); err != nil {
		return item, ConflictInfo{}, err
	}
	_ = os.RemoveAll(itemDir)
	return item, ConflictInfo{}, nil
}

// PurgeTrash elimina definitivamente un elemento ya enviado a la papelera.
func (s *Store) PurgeTrash(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !isSafeID(id) {
		return ErrInvalidName
	}
	itemDir := filepath.Join(s.metaDir, "trash", id)
	if _, err := os.Stat(itemDir); err != nil {
		if os.IsNotExist(err) {
			return ErrNotFound
		}
		return err
	}
	return os.RemoveAll(itemDir)
}

// SaveFile guarda un archivo siguiendo la Guía G (verificar ruta → comprobar
// versión → copiar original al historial → escribir temporal en la misma carpeta
// → releer y validar → reemplazar atómicamente).
func (s *Store) SaveFile(relPath string, data []byte, opts SaveOptions) (SaveResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if int64(len(data)) > MaxSaveBytes {
		return SaveResult{}, fmt.Errorf("el archivo supera el límite de guardado (%d MiB)", MaxSaveBytes>>20)
	}
	dstAbs, cleanRel, err := s.ResolveNew(relPath)
	if err != nil {
		return SaveResult{}, err
	}

	var existingInfo os.FileInfo
	if fi, serr := os.Stat(dstAbs); serr == nil {
		if fi.IsDir() {
			return SaveResult{}, ErrIsDir
		}
		existingInfo = fi
	}

	if existingInfo != nil && opts.ExpectedVersion != "" {
		curVer := fileVersion(existingInfo)
		if curVer != opts.ExpectedVersion {
			if !opts.KeepConflictCopy {
				return SaveResult{}, ErrVersionConflict
			}
			conflictRel := makeConflictCopyRel(cleanRel)
			cAbs, cClean, cerr := s.ResolveNew(conflictRel)
			if cerr != nil {
				return SaveResult{}, cerr
			}
			if err := writeAtomicValidated(cAbs, data, opts.Validator); err != nil {
				return SaveResult{}, err
			}
			cInfo, err := os.Stat(cAbs)
			if err != nil {
				return SaveResult{}, err
			}
			return SaveResult{
				Entry:            buildEntry(cInfo.Name(), cClean, cInfo),
				Conflict:         true,
				ConflictCopyPath: cClean,
			}, nil
		}
	}

	var backupID string
	if existingInfo != nil {
		hEntry, berr := s.backupFileLocked(dstAbs, cleanRel, opts.Author, opts.Note)
		if berr != nil {
			return SaveResult{}, fmt.Errorf("no se pudo respaldar versión anterior: %w", berr)
		}
		backupID = hEntry.VersionID
	}

	if err := os.MkdirAll(filepath.Dir(dstAbs), 0o755); err != nil {
		return SaveResult{}, err
	}
	if err := writeAtomicValidated(dstAbs, data, opts.Validator); err != nil {
		return SaveResult{}, err
	}
	newInfo, err := os.Stat(dstAbs)
	if err != nil {
		return SaveResult{}, err
	}
	return SaveResult{
		Entry:           buildEntry(newInfo.Name(), cleanRel, newInfo),
		BackupVersionID: backupID,
	}, nil
}

// ListHistory devuelve el historial de copias guardadas para relPath (o todo el
// historial de la carpeta si relPath está vacío).
func (s *Store) ListHistory(relPath string) ([]HistoryEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var cleanRel string
	if strings.TrimSpace(relPath) != "" {
		var err error
		cleanRel, err = CleanRelPath(relPath)
		if err != nil {
			return nil, err
		}
	}
	histRoot := filepath.Join(s.metaDir, "history")
	keyDirs, err := os.ReadDir(histRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return []HistoryEntry{}, nil
		}
		return nil, err
	}
	out := make([]HistoryEntry, 0)
	for _, kd := range keyDirs {
		if !kd.IsDir() {
			continue
		}
		if cleanRel != "" && kd.Name() != historyKeyFor(cleanRel) {
			continue
		}
		versions, rerr := os.ReadDir(filepath.Join(histRoot, kd.Name()))
		if rerr != nil {
			continue
		}
		for _, vd := range versions {
			if !vd.IsDir() {
				continue
			}
			raw, merr := os.ReadFile(filepath.Join(histRoot, kd.Name(), vd.Name(), "meta.json"))
			if merr != nil {
				continue
			}
			var he HistoryEntry
			if json.Unmarshal(raw, &he) == nil && he.VersionID != "" {
				out = append(out, he)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SavedAt > out[j].SavedAt })
	return out, nil
}

// RestoreHistory restaura una versión archivada del historial creando antes un
// respaldo del estado actual para nunca perder datos (H4-04).
func (s *Store) RestoreHistory(relPath, versionID string, author string) (SaveResult, error) {
	if !isSafeID(versionID) {
		return SaveResult{}, ErrInvalidName
	}
	cleanRel, err := CleanRelPath(relPath)
	if err != nil || cleanRel == "" {
		return SaveResult{}, ErrInvalidName
	}
	payloadPath := filepath.Join(s.metaDir, "history", historyKeyFor(cleanRel), versionID, "payload")
	data, err := os.ReadFile(payloadPath)
	if err != nil {
		if os.IsNotExist(err) {
			return SaveResult{}, ErrNotFound
		}
		return SaveResult{}, err
	}
	return s.SaveFile(cleanRel, data, SaveOptions{
		Author: author,
		Note:   "restaurado desde " + versionID,
	})
}

func (s *Store) backupFileLocked(absPath, cleanRel, author, note string) (HistoryEntry, error) {
	data, err := os.ReadFile(absPath)
	if err != nil {
		return HistoryEntry{}, err
	}
	sum := sha256.Sum256(data)
	versionID := newRandomID("v")
	dir := filepath.Join(s.metaDir, "history", historyKeyFor(cleanRel), versionID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return HistoryEntry{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, "payload"), data, 0o600); err != nil {
		return HistoryEntry{}, err
	}
	he := HistoryEntry{
		VersionID: versionID,
		RelPath:   cleanRel,
		SavedAt:   time.Now().UTC().Format(time.RFC3339Nano),
		Author:    author,
		Note:      note,
		Size:      int64(len(data)),
		SHA256:    hex.EncodeToString(sum[:]),
	}
	raw, _ := json.MarshalIndent(he, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), raw, 0o600); err != nil {
		return HistoryEntry{}, err
	}
	return he, nil
}

func writeAtomicValidated(dstAbs string, data []byte, validator func([]byte) error) error {
	dir := filepath.Dir(dstAbs)
	tmp, err := os.CreateTemp(dir, ".fischglas-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	// Reabrir el temporal para comprobar que es legible y válido (Guía G paso 5).
	verifyData, err := os.ReadFile(tmpName)
	if err != nil {
		return err
	}
	if len(verifyData) != len(data) {
		return errors.New("verificación de archivo temporal incompleta")
	}
	if validator != nil {
		if err := validator(verifyData); err != nil {
			return fmt.Errorf("validación fallida antes de guardar: %w", err)
		}
	}

	// En Windows os.Rename puede fallar si el destino existe; reemplazar con respaldo corto.
	if err := os.Rename(tmpName, dstAbs); err != nil {
		if _, serr := os.Stat(dstAbs); serr == nil {
			if rerr := os.Remove(dstAbs); rerr != nil {
				return rerr
			}
			if err2 := os.Rename(tmpName, dstAbs); err2 != nil {
				return err2
			}
		} else {
			return err
		}
	}
	cleanup = false
	return nil
}

func copyFileAtomic(srcAbs, dstAbs string) error {
	src, err := os.Open(srcAbs)
	if err != nil {
		return err
	}
	defer src.Close()

	dir := filepath.Dir(dstAbs)
	tmp, err := os.CreateTemp(dir, ".fischglas-cp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := io.Copy(tmp, src); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, dstAbs); err != nil {
		if _, serr := os.Stat(dstAbs); serr == nil {
			if rerr := os.Remove(dstAbs); rerr != nil {
				return rerr
			}
			if err2 := os.Rename(tmpName, dstAbs); err2 != nil {
				return err2
			}
		} else {
			return err
		}
	}
	cleanup = false
	return nil
}

func copyDirSafe(srcDir, dstDir string) error {
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return err
	}
	for _, de := range entries {
		// No copiar symlinks para evitar escapes o ciclos.
		if de.Type()&os.ModeSymlink != 0 {
			continue
		}
		sPath := filepath.Join(srcDir, de.Name())
		dPath := filepath.Join(dstDir, de.Name())
		if de.IsDir() {
			if err := copyDirSafe(sPath, dPath); err != nil {
				return err
			}
		} else {
			if err := copyFileAtomic(sPath, dPath); err != nil {
				return err
			}
		}
	}
	return nil
}

func moveCrossVolume(srcAbs, dstAbs string, isDir bool) error {
	if err := os.Rename(srcAbs, dstAbs); err == nil {
		return nil
	}
	if isDir {
		if err := copyDirSafe(srcAbs, dstAbs); err != nil {
			return err
		}
		return os.RemoveAll(srcAbs)
	}
	if err := copyFileAtomic(srcAbs, dstAbs); err != nil {
		return err
	}
	return os.Remove(srcAbs)
}

func statConflict(absPath, cleanRel string) (ConflictInfo, bool) {
	fi, err := os.Stat(absPath)
	if err != nil {
		return ConflictInfo{}, false
	}
	return ConflictInfo{
		TargetRelPath: cleanRel,
		Exists:        true,
		IsDir:         fi.IsDir(),
		Size:          fi.Size(),
		ModTime:       fi.ModTime().UTC().Format(time.RFC3339),
	}, true
}
