package explorer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func (s *Store) List(relDir string, opts ListOptions) (ListResult, error) {
	absDir, cleanDir, err := s.Resolve(relDir)
	if err != nil {
		return ListResult{}, err
	}
	fi, err := os.Stat(absDir)
	if err != nil {
		return ListResult{}, err
	}
	if !fi.IsDir() {
		return ListResult{}, errors.New("explorer: la ruta no es una carpeta")
	}

	dirEntries, err := os.ReadDir(absDir)
	if err != nil {
		return ListResult{}, err
	}

	all := make([]Entry, 0, len(dirEntries))
	for _, de := range dirEntries {
		name := de.Name()
		childRel := name
		if cleanDir != "" {
			childRel = cleanDir + "/" + name
		}
		// Si es symlink, verificar que el destino no escape de la carpeta raíz (H1-07).
		if de.Type()&os.ModeSymlink != 0 {
			if _, _, rerr := s.Resolve(childRel); rerr != nil {
				continue
			}
		}
		info, ierr := os.Stat(filepath.Join(absDir, name))
		if ierr != nil {
			continue
		}
		all = append(all, buildEntry(name, childRel, info))
	}

	sortEntries(all, opts.SortBy, opts.Desc)
	offset, limit := normalizePagination(opts.Offset, opts.Limit)
	total := len(all)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}

	rootLabel := rootDisplayName(s.root)
	return ListResult{
		RootName:    rootLabel,
		RelDir:      cleanDir,
		Breadcrumbs: buildBreadcrumbs(rootLabel, cleanDir),
		Entries:     all[offset:end],
		Total:       total,
		Offset:      offset,
		Limit:       limit,
		HasMore:     end < total,
	}, nil
}

func rootDisplayName(root string) string {
	if strings.TrimSpace(root) == "/" {
		return "/"
	}
	clean := filepath.Clean(root)
	base := filepath.Base(clean)
	if base == "" || base == "." || base == "/" || base == "\\" || base == string(filepath.Separator) {
		if vol := filepath.VolumeName(clean); vol != "" {
			return vol
		}
		return clean
	}
	return base
}

// Search busca archivos y carpetas recursivamente dentro de Root (FG-103 / H1-03).
func (s *Store) Search(ctx context.Context, opts SearchOptions) (SearchResult, error) {
	startAbs, startRel, err := s.Resolve(opts.RelDir)
	if err != nil {
		return SearchResult{}, err
	}
	q := strings.ToLower(strings.TrimSpace(opts.Query))
	extFilter := strings.ToLower(strings.TrimSpace(opts.Ext))
	if extFilter != "" && !strings.HasPrefix(extFilter, ".") {
		extFilter = "." + extFilter
	}
	catFilter := strings.ToLower(strings.TrimSpace(opts.Category))
	maxScanned := opts.MaxScanned
	if maxScanned <= 0 {
		maxScanned = 200000
	}

	matches := make([]Entry, 0, 64)
	scanned := 0

	var walk func(curAbs, curRel string) error
	walk = func(curAbs, curRel string) error {
		if ctx != nil && ctx.Err() != nil {
			return ctx.Err()
		}
		items, rerr := os.ReadDir(curAbs)
		if rerr != nil {
			return nil
		}
		for _, de := range items {
			if ctx != nil && ctx.Err() != nil {
				return ctx.Err()
			}
			scanned++
			if scanned > maxScanned {
				return nil
			}
			name := de.Name()
			childRel := name
			if curRel != "" {
				childRel = curRel + "/" + name
			}
			childAbs := filepath.Join(curAbs, name)
			// Nunca seguir symlinks que escapen de Root ni caer en ciclos de symlinks.
			if de.Type()&os.ModeSymlink != 0 {
				if _, _, serr := s.Resolve(childRel); serr != nil {
					continue
				}
				// No descender recursivamente en directorios symlink para evitar ciclos.
				info, ierr := os.Stat(childAbs)
				if ierr != nil || info.IsDir() {
					continue
				}
				e := buildEntry(name, childRel, info)
				if entryMatchesSearch(e, q, extFilter, catFilter) {
					matches = append(matches, e)
				}
				continue
			}

			info, ierr := de.Info()
			if ierr != nil {
				continue
			}
			e := buildEntry(name, childRel, info)
			if entryMatchesSearch(e, q, extFilter, catFilter) {
				matches = append(matches, e)
			}
			if info.IsDir() {
				if err := walk(childAbs, childRel); err != nil {
					return err
				}
			}
		}
		return nil
	}

	if err := walk(startAbs, startRel); err != nil {
		return SearchResult{}, err
	}

	sortEntries(matches, opts.SortBy, opts.Desc)
	offset, limit := normalizePagination(opts.Offset, opts.Limit)
	total := len(matches)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}

	return SearchResult{
		Query:   opts.Query,
		Ext:     extFilter,
		Entries: matches[offset:end],
		Total:   total,
		Offset:  offset,
		Limit:   limit,
		HasMore: end < total,
	}, nil
}

func entryMatchesSearch(e Entry, q, extFilter, catFilter string) bool {
	if extFilter != "" && (e.IsDir || strings.ToLower(e.Ext) != extFilter) {
		return false
	}
	if catFilter != "" && strings.ToLower(e.Category) != catFilter {
		return false
	}
	if q != "" {
		if !strings.Contains(strings.ToLower(e.Name), q) && !strings.Contains(strings.ToLower(e.RelPath), q) {
			return false
		}
	}
	return true
}

// Stat devuelve los metadatos exactos de un archivo o carpeta (FG-104 / H2-08).
func (s *Store) Stat(relPath string) (Entry, error) {
	abs, cleanRel, err := s.Resolve(relPath)
	if err != nil {
		return Entry{}, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return Entry{}, err
	}
	name := info.Name()
	if cleanRel == "" {
		name = rootDisplayName(s.root)
	}
	return buildEntry(name, cleanRel, info), nil
}

// OpenRead abre un archivo regular en modo solo lectura verificando la cárcel de rutas.
func (s *Store) OpenRead(relPath string) (*os.File, Entry, error) {
	abs, cleanRel, err := s.Resolve(relPath)
	if err != nil {
		return nil, Entry{}, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, Entry{}, err
	}
	if info.IsDir() {
		return nil, Entry{}, ErrIsDir
	}
	f, err := os.Open(abs)
	if err != nil {
		return nil, Entry{}, err
	}
	return f, buildEntry(info.Name(), cleanRel, info), nil
}

// ReadBytes lee hasta maxBytes de un archivo regular de forma segura.
func (s *Store) ReadBytes(relPath string, maxBytes int64) ([]byte, Entry, error) {
	f, entry, err := s.OpenRead(relPath)
	if err != nil {
		return nil, Entry{}, err
	}
	defer f.Close()
	if maxBytes > 0 && entry.Size > maxBytes {
		return nil, entry, fmt.Errorf("el archivo supera el límite de lectura (%d bytes)", maxBytes)
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, entry, err
	}
	return data, entry, nil
}

// Mkdir crea una carpeta nueva dentro de Root.
func (s *Store) Mkdir(relPath string) (Entry, error) {
	abs, cleanRel, err := s.ResolveNew(relPath)
	if err != nil {
		return Entry{}, err
	}
	if _, serr := os.Stat(abs); serr == nil {
		return Entry{}, ErrConflict
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return Entry{}, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return Entry{}, err
	}
	return buildEntry(info.Name(), cleanRel, info), nil
}

// Copy copia un archivo o carpeta dentro de Root avisando antes de pisar (H1-04).
func (s *Store) Copy(srcRel, dstRel string, overwrite bool) (ConflictInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	srcAbs, cleanSrc, err := s.Resolve(srcRel)
	if err != nil {
		return ConflictInfo{}, err
	}
	if cleanSrc == "" {
		return ConflictInfo{}, ErrInvalidName
	}
	dstAbs, cleanDst, err := s.ResolveNew(dstRel)
	if err != nil {
		return ConflictInfo{}, err
	}
	if cleanSrc == cleanDst {
		return ConflictInfo{TargetRelPath: cleanDst, Exists: true}, ErrConflict
	}
	srcInfo, err := os.Stat(srcAbs)
	if err != nil {
		return ConflictInfo{}, err
	}
	if srcInfo.IsDir() && strings.HasPrefix(cleanDst+"/", cleanSrc+"/") {
		return ConflictInfo{}, errors.New("no se puede copiar una carpeta dentro de sí misma")
	}

	if ci, exists := statConflict(dstAbs, cleanDst); exists {
		if !overwrite {
			return ci, ErrConflict
		}
		if !ci.IsDir {
			_, _ = s.backupFileLocked(dstAbs, cleanDst, "local", "respaldo antes de copiar")
		}
	}

	if err := os.MkdirAll(filepath.Dir(dstAbs), 0o755); err != nil {
		return ConflictInfo{}, err
	}
	if srcInfo.IsDir() {
		if err := copyDirSafe(srcAbs, dstAbs); err != nil {
			return ConflictInfo{}, err
		}
		return ConflictInfo{}, nil
	}
	if err := copyFileAtomic(srcAbs, dstAbs); err != nil {
		return ConflictInfo{}, err
	}
	return ConflictInfo{}, nil
}

// Move mueve o renombra un archivo/carpeta dentro de Root avisando conflictos (H1-04).
func (s *Store) Move(srcRel, dstRel string, overwrite bool) (ConflictInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	srcAbs, cleanSrc, err := s.Resolve(srcRel)
	if err != nil {
		return ConflictInfo{}, err
	}
	if cleanSrc == "" {
		return ConflictInfo{}, ErrInvalidName
	}
	dstAbs, cleanDst, err := s.ResolveNew(dstRel)
	if err != nil {
		return ConflictInfo{}, err
	}
	if cleanSrc == cleanDst {
		return ConflictInfo{}, nil
	}
	srcInfo, err := os.Stat(srcAbs)
	if err != nil {
		return ConflictInfo{}, err
	}
	if srcInfo.IsDir() && strings.HasPrefix(cleanDst+"/", cleanSrc+"/") {
		return ConflictInfo{}, errors.New("no se puede mover una carpeta dentro de sí misma")
	}

	if ci, exists := statConflict(dstAbs, cleanDst); exists {
		if !overwrite {
			return ci, ErrConflict
		}
		if !ci.IsDir {
			_, _ = s.backupFileLocked(dstAbs, cleanDst, "local", "respaldo antes de mover/renombrar")
		}
		if err := os.RemoveAll(dstAbs); err != nil {
			return ConflictInfo{}, err
		}
	}

	if err := os.MkdirAll(filepath.Dir(dstAbs), 0o755); err != nil {
		return ConflictInfo{}, err
	}
	if err := moveCrossVolume(srcAbs, dstAbs, srcInfo.IsDir()); err != nil {
		return ConflictInfo{}, err
	}
	return ConflictInfo{}, nil
}

// Rename renombra un elemento dentro de su misma carpeta avisando conflictos (H1-04).
func (s *Store) Rename(srcRel, newName string, overwrite bool) (ConflictInfo, error) {
	newName = strings.TrimSpace(newName)
	if newName == "" || newName == "." || newName == ".." || strings.ContainsAny(newName, `/\:`+"\x00") {
		return ConflictInfo{}, ErrInvalidName
	}
	cleanSrc, err := CleanRelPath(srcRel)
	if err != nil || cleanSrc == "" {
		return ConflictInfo{}, ErrInvalidName
	}
	parent := path.Dir(cleanSrc)
	dstRel := newName
	if parent != "." && parent != "/" && parent != "" {
		dstRel = parent + "/" + newName
	}
	return s.Move(cleanSrc, dstRel, overwrite)
}
