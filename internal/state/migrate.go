package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const migrationMarker = ".migrated-legacy-state"
const legacyMigrationMarker = ".migrated-from-prompt2site"

// MigrateLegacyDir copia de forma segura e idempotente el estado heredado de
// `prompt2site` (sitios, releases, conexiones, logs, binarios, backups y
// perfiles VPS) al nuevo directorio de estado `click2site` sin borrar el
// origen ni perder datos. Reescribe rutas ReleaseDir dentro de state.json que
// apuntaban al directorio antiguo.
func MigrateLegacyDir(legacyDir, targetDir string) (bool, error) {
	if legacyDir == "" || targetDir == "" {
		return false, nil
	}
	absLegacy, err := filepath.Abs(legacyDir)
	if err != nil {
		return false, err
	}
	absTarget, err := filepath.Abs(targetDir)
	if err != nil {
		return false, err
	}
	if samePath(absLegacy, absTarget) {
		return false, nil
	}

	fi, err := os.Stat(absLegacy)
	if err != nil || !fi.IsDir() {
		return false, nil
	}

	// Si el destino ya tiene datos migrados o activos, no sobrescribir nada.
	for _, sentinel := range []string{
		migrationMarker,
		legacyMigrationMarker,
		"state.json",
		"secrets.json",
		"secrets-index.json",
		"releases",
	} {
		if _, err := os.Stat(filepath.Join(absTarget, sentinel)); err == nil {
			return false, nil
		}
	}

	if err := Ensure(absTarget); err != nil {
		return false, fmt.Errorf("state: creando %s: %w", absTarget, err)
	}

	err = filepath.WalkDir(absLegacy, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if p == absLegacy {
			return nil
		}
		rel, err := filepath.Rel(absLegacy, p)
		if err != nil {
			return err
		}
		base := d.Name()
		if shouldSkipMigrationEntry(rel, base) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		// Nunca seguir ni copiar symlinks durante la migración.
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}

		dst := filepath.Join(absTarget, rel)
		if d.IsDir() {
			if err := os.MkdirAll(dst, 0o700); err != nil {
				return err
			}
			return nil
		}

		mode := fileModeForMigrated(rel, d)
		return copyFileAtomic(p, dst, mode)
	})
	if err != nil {
		return false, fmt.Errorf("state: migrando estado desde %s: %w", absLegacy, err)
	}

	if err := rewriteMigratedStateJSON(absLegacy, absTarget); err != nil {
		return false, fmt.Errorf("state: actualizando rutas en state.json migrado: %w", err)
	}

	markerBody := fmt.Sprintf("migratedAt=%s\nsource=%s\n", time.Now().UTC().Format(time.RFC3339), absLegacy)
	_ = os.WriteFile(filepath.Join(absTarget, migrationMarker), []byte(markerBody), 0o600)
	return true, nil
}

func shouldSkipMigrationEntry(rel, base string) bool {
	top := strings.Split(filepath.ToSlash(rel), "/")[0]
	switch top {
	case "daemon.json", "ui.json", "window-profile", "daemon-stderr.log", migrationMarker, legacyMigrationMarker:
		return true
	}
	if strings.HasPrefix(base, ".staging-") || strings.HasSuffix(base, ".tmp") {
		return true
	}
	return false
}

func fileModeForMigrated(rel string, d fs.DirEntry) os.FileMode {
	slash := filepath.ToSlash(rel)
	base := filepath.Base(slash)
	switch base {
	case "state.json", "secrets.json", "secrets-index.json", "secrets-file-consent", "vps_known_hosts":
		return 0o600
	}
	if strings.HasPrefix(slash, "bin/") {
		return 0o755
	}
	if info, err := d.Info(); err == nil {
		if info.Mode()&0o111 != 0 {
			return 0o755
		}
	}
	return 0o644
}

func copyFileAtomic(src, dst string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp, err := os.CreateTemp(filepath.Dir(dst), "mig-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if runtime.GOOS != "windows" {
		_ = tmp.Chmod(mode)
	}
	if _, err := io.Copy(tmp, in); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		_ = os.Remove(dst)
	}
	return os.Rename(tmpName, dst)
}

func rewriteMigratedStateJSON(absLegacy, absTarget string) error {
	statePath := filepath.Join(absTarget, "state.json")
	data, err := os.ReadFile(statePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		data = data[3:]
	}
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		return err
	}
	f.path = statePath
	changed := false
	for i := range f.Sites {
		if f.Sites[i].ReleaseDir != "" {
			if updated, ok := replaceDirPrefix(f.Sites[i].ReleaseDir, absLegacy, absTarget); ok {
				f.Sites[i].ReleaseDir = updated
				changed = true
			}
		}
	}
	if !changed {
		return nil
	}
	return f.Save()
}

func replaceDirPrefix(fullPath, oldPrefix, newPrefix string) (string, bool) {
	cleanFull := filepath.Clean(fullPath)
	cleanOld := filepath.Clean(oldPrefix)
	if samePath(cleanFull, cleanOld) {
		return filepath.Clean(newPrefix), true
	}
	sep := string(os.PathSeparator)
	withSep := cleanOld + sep
	if runtime.GOOS == "windows" {
		if len(cleanFull) >= len(withSep) && strings.EqualFold(cleanFull[:len(withSep)], withSep) {
			return filepath.Join(newPrefix, cleanFull[len(withSep):]), true
		}
		return fullPath, false
	}
	if strings.HasPrefix(cleanFull, withSep) {
		return filepath.Join(newPrefix, cleanFull[len(withSep):]), true
	}
	return fullPath, false
}

func samePath(a, b string) bool {
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}
