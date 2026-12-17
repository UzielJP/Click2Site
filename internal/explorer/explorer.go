// Package explorer implementa la capa de archivos segura en Go stdlib para el
// explorador universal (H1, H2, H5 y H7): cárcel de rutas anti-traversal y
// anti-symlinks, listado paginado y ordenado, búsqueda recursiva, copiar/mover/
// renombrar con aviso de conflicto, papelera recuperable fuera de la carpeta
// elegida y guardado atómico con historial de versiones.
package explorer

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrOutsideRoot     = errors.New("ruta fuera de la carpeta abierta")
	ErrNotFound        = errors.New("archivo o carpeta no encontrado")
	ErrConflict        = errors.New("ya existe un archivo o carpeta en el destino")
	ErrVersionConflict = errors.New("el archivo cambió desde que se abrió")
	ErrInvalidName     = errors.New("nombre de archivo inválido")
	ErrIsDir           = errors.New("la ruta corresponde a una carpeta")
)

const (
	DefaultListLimit = 200
	MaxListLimit     = 2000
	MaxSaveBytes     = 64 << 20 // 64 MiB
)

// Options configura el almacén del explorador.
type Options struct {
	Root    string // carpeta elegida por el usuario (obligatoria)
	MetaDir string // carpeta externa para papelera e historial (opcional)
}

// Store opera exclusivamente dentro de una carpeta raíz elegida por el usuario.
// Abrir, listar o buscar jamás modifica ni crea archivos dentro de Root.
type Store struct {
	root    string
	metaDir string
	mu      sync.Mutex
}

// Entry describe un archivo o carpeta dentro de Root.
type Entry struct {
	Name     string `json:"name"`
	RelPath  string `json:"relPath"`
	IsDir    bool   `json:"isDir"`
	Size     int64  `json:"size"`
	ModTime  string `json:"modTime"`
	Ext      string `json:"ext,omitempty"`
	Category string `json:"category"` // dir, image, text, markdown, data, audio, video, pdf, archive, office, web, extra, binary
	Mime     string `json:"mime,omitempty"`
	ViewerID string `json:"viewerId"`
	Viewable bool   `json:"viewable"`
	Editable bool   `json:"editable"`
	Isolated bool   `json:"isolated,omitempty"` // true para html/svg (H2-07)
	Version  string `json:"version,omitempty"`  // huella determinista para control de conflictos
}

// Breadcrumb representa un segmento navegable desde la raíz.
type Breadcrumb struct {
	Name    string `json:"name"`
	RelPath string `json:"relPath"`
}

// ListOptions controla paginación y ordenamiento de List.
type ListOptions struct {
	SortBy string // name, date, size, type
	Desc   bool
	Offset int
	Limit  int
}

// ListResult es la respuesta paginada de List.
type ListResult struct {
	RootName    string       `json:"rootName"`
	RelDir      string       `json:"relDir"`
	Breadcrumbs []Breadcrumb `json:"breadcrumbs"`
	Entries     []Entry      `json:"entries"`
	Total       int          `json:"total"`
	Offset      int          `json:"offset"`
	Limit       int          `json:"limit"`
	HasMore     bool         `json:"hasMore"`
}

// SearchOptions controla la búsqueda recursiva (FG-103 / H1-03).
type SearchOptions struct {
	Query      string
	Ext        string // ej. ".pdf" o "pdf"
	Category   string
	RelDir     string // subcarpeta inicial opcional
	SortBy     string
	Desc       bool
	Offset     int
	Limit      int
	MaxScanned int // 0 => sin límite duro razonable (200000)
}

// SearchResult devuelve coincidencias paginadas.
type SearchResult struct {
	Query   string  `json:"query"`
	Ext     string  `json:"ext,omitempty"`
	Entries []Entry `json:"entries"`
	Total   int     `json:"total"`
	Offset  int     `json:"offset"`
	Limit   int     `json:"limit"`
	HasMore bool    `json:"hasMore"`
}

// ConflictInfo informa al usuario cuando una operación pisaría algo existente.
type ConflictInfo struct {
	TargetRelPath string `json:"targetRelPath"`
	Exists        bool   `json:"exists"`
	IsDir         bool   `json:"isDir"`
	Size          int64  `json:"size"`
	ModTime       string `json:"modTime"`
}

// TrashItem representa un elemento enviado a la papelera recuperable (H1-05).
type TrashItem struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	OriginalRelPath string `json:"originalRelPath"`
	IsDir           bool   `json:"isDir"`
	Size            int64  `json:"size"`
	DeletedAt       string `json:"deletedAt"`
}

// HistoryEntry registra una copia previa guardada antes de modificar un archivo.
type HistoryEntry struct {
	VersionID   string `json:"versionId"`
	RelPath     string `json:"relPath"`
	SavedAt     string `json:"savedAt"`
	Author      string `json:"author,omitempty"`
	Note        string `json:"note,omitempty"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
	ContentHash string `json:"contentHash,omitempty"`
}

// SaveOptions controla el guardado seguro (Guía G / H2-04 / H4-03).
type SaveOptions struct {
	ExpectedVersion  string             // si no coincide con el archivo actual => conflicto
	KeepConflictCopy bool               // si hay conflicto, guardar copia paralela y avisar
	Author           string             // autor registrado en historial
	Note             string             // motivo breve en historial
	Validator        func([]byte) error // validación sobre el temporal re-leído antes de reemplazar
	Overwrite        bool               // permitir crear o sobrescribir
}

// SaveResult describe el resultado de SaveFile.
type SaveResult struct {
	Entry            Entry  `json:"entry"`
	BackupVersionID  string `json:"backupVersionId,omitempty"`
	Conflict         bool   `json:"conflict,omitempty"`
	ConflictCopyPath string `json:"conflictCopyPath,omitempty"`
}

// Open valida la carpeta raíz y prepara un Store sin escribir nada dentro de Root.
func Open(opts Options) (*Store, error) {
	if strings.TrimSpace(opts.Root) == "" {
		return nil, errors.New("explorer: carpeta raíz obligatoria")
	}
	abs, err := filepath.Abs(opts.Root)
	if err != nil {
		return nil, fmt.Errorf("explorer: ruta raíz inválida: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, fmt.Errorf("explorer: no se puede abrir la carpeta raíz: %w", err)
	}
	fi, err := os.Stat(resolved)
	if err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("explorer: %q no es una carpeta válida", resolved)
	}

	metaDir := strings.TrimSpace(opts.MetaDir)
	if metaDir == "" {
		sum := sha256.Sum256([]byte(resolved))
		metaDir = filepath.Join(os.TempDir(), "click2site-explorer-meta", hex.EncodeToString(sum[:8]))
	} else {
		metaDir, err = filepath.Abs(metaDir)
		if err != nil {
			return nil, fmt.Errorf("explorer: metaDir inválido: %w", err)
		}
	}
	return &Store{root: resolved, metaDir: metaDir}, nil
}

// Root devuelve la ruta absoluta resuelta de la carpeta abierta.
func (s *Store) Root() string { return s.root }

// MetaDir devuelve la carpeta externa donde viven papelera e historial.
func (s *Store) MetaDir() string { return s.metaDir }

// CleanRelPath valida y normaliza una ruta relativa usando barras '/'.
// Rechaza NUL, '..' y rutas absolutas (incluidas letras de unidad en Windows).
func CleanRelPath(raw string) (string, error) {
	if strings.ContainsRune(raw, 0) {
		return "", ErrOutsideRoot
	}
	p := strings.TrimSpace(raw)
	if p == "" || p == "." || p == "/" {
		return "", nil
	}
	// Rechazar separadores invertidos con intento de unidad o UNC (ej. C:\ o \\srv).
	if strings.HasPrefix(p, "\\\\") || strings.HasPrefix(p, "//") {
		return "", ErrOutsideRoot
	}
	p = strings.ReplaceAll(p, "\\", "/")
	if len(p) >= 2 && p[1] == ':' {
		return "", ErrOutsideRoot
	}
	if strings.HasPrefix(p, "/") {
		p = strings.TrimPrefix(p, "/")
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return "", ErrOutsideRoot
		}
	}
	cleaned := path.Clean("/" + p)
	cleaned = strings.TrimPrefix(cleaned, "/")
	if cleaned == "." {
		return "", nil
	}
	for _, seg := range strings.Split(cleaned, "/") {
		if seg == ".." {
			return "", ErrOutsideRoot
		}
	}
	return cleaned, nil
}

// Resolve resuelve una ruta relativa existente y verifica con EvalSymlinks que
// el destino final permanezca estrictamente dentro de s.root (H1-07).
func (s *Store) Resolve(relPath string) (absPath string, cleanRel string, err error) {
	cleanRel, err = CleanRelPath(relPath)
	if err != nil {
		return "", "", err
	}
	candidate := s.root
	if cleanRel != "" {
		candidate = filepath.Join(s.root, filepath.FromSlash(cleanRel))
	}
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		if os.IsNotExist(err) {
			return "", cleanRel, ErrNotFound
		}
		return "", cleanRel, err
	}
	if !isWithinRoot(s.root, resolved) {
		return "", "", ErrOutsideRoot
	}
	return resolved, cleanRel, nil
}

// ResolveNew valida una ruta destino que puede no existir todavía, asegurando
// que el ancestro existente más cercano no escape de s.root vía symlinks.
func (s *Store) ResolveNew(relPath string) (absPath string, cleanRel string, err error) {
	cleanRel, err = CleanRelPath(relPath)
	if err != nil {
		return "", "", err
	}
	if cleanRel == "" {
		return "", "", ErrInvalidName
	}
	parts := strings.Split(cleanRel, "/")
	for _, seg := range parts {
		if seg == "" || seg == "." || seg == ".." {
			return "", "", ErrInvalidName
		}
	}
	candidate := filepath.Join(s.root, filepath.FromSlash(cleanRel))

	// Si el objetivo ya existe, verificar que no sea un symlink hacia afuera.
	if _, lerr := os.Lstat(candidate); lerr == nil {
		resolved, rerr := filepath.EvalSymlinks(candidate)
		if rerr != nil {
			return "", "", ErrOutsideRoot
		}
		if !isWithinRoot(s.root, resolved) {
			return "", "", ErrOutsideRoot
		}
		return resolved, cleanRel, nil
	}

	// Subir hasta el primer ancestro existente y resolver sus symlinks.
	cur := filepath.Dir(candidate)
	var suffix []string
	suffix = append(suffix, filepath.Base(candidate))
	for {
		resolved, rerr := filepath.EvalSymlinks(cur)
		if rerr == nil {
			if !isWithinRoot(s.root, resolved) {
				return "", "", ErrOutsideRoot
			}
			finalPath := resolved
			for i := len(suffix) - 1; i >= 0; i-- {
				finalPath = filepath.Join(finalPath, suffix[i])
			}
			if !isWithinRoot(s.root, finalPath) {
				return "", "", ErrOutsideRoot
			}
			return finalPath, cleanRel, nil
		}
		if !os.IsNotExist(rerr) {
			return "", "", rerr
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", "", ErrOutsideRoot
		}
		suffix = append(suffix, filepath.Base(cur))
		cur = parent
	}
}

func isWithinRoot(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return false
	}
	return !filepath.IsAbs(rel)
}

// List lista el contenido de relDir de forma segura, ordenada y paginada sin
// modificar ningún archivo (FG-101, H1-01, H1-03, H1-06).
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

	return ListResult{
		RootName:    filepath.Base(s.root),
		RelDir:      cleanDir,
		Breadcrumbs: buildBreadcrumbs(filepath.Base(s.root), cleanDir),
		Entries:     all[offset:end],
		Total:       total,
		Offset:      offset,
		Limit:       limit,
		HasMore:     end < total,
	}, nil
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
		name = filepath.Base(s.root)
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

func buildEntry(name, relPath string, info os.FileInfo) Entry {
	if info.IsDir() {
		return Entry{
			Name:     name,
			RelPath:  relPath,
			IsDir:    true,
			Size:     0,
			ModTime:  info.ModTime().UTC().Format(time.RFC3339),
			Category: "dir",
			ViewerID: "folder",
			Viewable: true,
		}
	}
	ext := strings.ToLower(filepath.Ext(name))
	cat, viewerID, viewable, editable, isolated, mimeType := classifyFile(ext, name)
	return Entry{
		Name:     name,
		RelPath:  relPath,
		IsDir:    false,
		Size:     info.Size(),
		ModTime:  info.ModTime().UTC().Format(time.RFC3339),
		Ext:      ext,
		Category: cat,
		Mime:     mimeType,
		ViewerID: viewerID,
		Viewable: viewable,
		Editable: editable,
		Isolated: isolated,
		Version:  fileVersion(info),
	}
}

func fileVersion(info os.FileInfo) string {
	return fmt.Sprintf("%x-%x", info.ModTime().UnixNano(), info.Size())
}

func classifyFile(ext, name string) (cat, viewerID string, viewable, editable, isolated bool, mimeType string) {
	mimeType = mime.TypeByExtension(ext)
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".ico", ".avif":
		if mimeType == "" {
			mimeType = "image/" + strings.TrimPrefix(ext, ".")
		}
		return "image", "image", true, true, false, mimeType
	case ".svg":
		return "web", "isolated-web", true, true, true, "image/svg+xml"
	case ".html", ".htm":
		return "web", "isolated-web", true, true, true, "text/html; charset=utf-8"
	case ".pdf":
		return "pdf", "pdf", true, false, false, "application/pdf"
	case ".md", ".markdown":
		return "markdown", "markdown", true, true, false, "text/markdown; charset=utf-8"
	case ".json", ".jsonl":
		return "data", "json", true, true, false, "application/json; charset=utf-8"
	case ".csv", ".tsv":
		return "data", "csv", true, true, false, "text/csv; charset=utf-8"
	case ".txt", ".log", ".ini", ".cfg", ".conf", ".env", ".toml", ".yaml", ".yml",
		".xml", ".css", ".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx", ".go", ".py",
		".rs", ".java", ".c", ".h", ".cpp", ".hpp", ".cs", ".rb", ".php", ".sh", ".ps1",
		".bat", ".sql", ".srt", ".vtt", ".diff", ".patch", ".m3u", ".m3u8":
		if mimeType == "" {
			mimeType = "text/plain; charset=utf-8"
		}
		return "text", "text", true, true, false, mimeType
	case ".mp3", ".wav", ".ogg", ".oga", ".m4a", ".flac", ".aac", ".opus":
		if mimeType == "" {
			mimeType = "audio/mpeg"
		}
		return "audio", "audio", true, false, false, mimeType
	case ".mp4", ".webm", ".ogv", ".mov", ".mkv":
		if mimeType == "" {
			mimeType = "video/mp4"
		}
		return "video", "video", true, false, false, mimeType
	case ".zip", ".tar", ".gz", ".tgz":
		if mimeType == "" {
			mimeType = "application/zip"
		}
		return "archive", "archive", true, false, false, mimeType
	case ".cbz":
		return "ebook", "cbz", true, false, false, "application/vnd.comicbook+zip"
	case ".epub":
		return "ebook", "epub", true, false, false, "application/epub+zip"
	case ".apk":
		return "extra", "apk", true, false, false, "application/vnd.android.package-archive"
	case ".xlsx":
		return "office", "xlsx", true, true, false, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case ".docx":
		return "office", "docx", true, true, false, "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case ".pptx":
		return "office", "pptx", true, true, false, "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	case ".vcf", ".ics":
		return "extra", "contact-cal", true, false, false, "text/plain; charset=utf-8"
	case ".eml":
		return "extra", "eml", true, false, true, "message/rfc822"
	case ".ttf", ".otf", ".woff", ".woff2":
		return "extra", "font", true, false, false, "font/" + strings.TrimPrefix(ext, ".")
	case ".gpx":
		return "extra", "gpx", true, false, false, "application/gpx+xml"
	}
	lowerName := strings.ToLower(name)
	if lowerName == "readme" || lowerName == "license" || lowerName == "notice" || lowerName == "makefile" || lowerName == "dockerfile" {
		return "text", "text", true, true, false, "text/plain; charset=utf-8"
	}
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	return "binary", "unsupported", false, false, false, mimeType
}

func sortEntries(entries []Entry, sortBy string, desc bool) {
	by := strings.ToLower(strings.TrimSpace(sortBy))
	if by == "" {
		by = "name"
	}
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.IsDir != b.IsDir {
			return a.IsDir
		}
		var less bool
		switch by {
		case "date":
			if a.ModTime != b.ModTime {
				less = a.ModTime < b.ModTime
			} else {
				less = strings.ToLower(a.Name) < strings.ToLower(b.Name)
			}
		case "size":
			if a.Size != b.Size {
				less = a.Size < b.Size
			} else {
				less = strings.ToLower(a.Name) < strings.ToLower(b.Name)
			}
		case "type":
			if a.Ext != b.Ext {
				less = a.Ext < b.Ext
			} else {
				less = strings.ToLower(a.Name) < strings.ToLower(b.Name)
			}
		default:
			less = strings.ToLower(a.Name) < strings.ToLower(b.Name)
		}
		if desc {
			return !less
		}
		return less
	})
}

func normalizePagination(offset, limit int) (int, int) {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = DefaultListLimit
	}
	if limit > MaxListLimit {
		limit = MaxListLimit
	}
	return offset, limit
}

func buildBreadcrumbs(rootName, cleanDir string) []Breadcrumb {
	crumbs := []Breadcrumb{{Name: rootName, RelPath: ""}}
	if cleanDir == "" {
		return crumbs
	}
	parts := strings.Split(cleanDir, "/")
	acc := ""
	for _, p := range parts {
		if acc == "" {
			acc = p
		} else {
			acc += "/" + p
		}
		crumbs = append(crumbs, Breadcrumb{Name: p, RelPath: acc})
	}
	return crumbs
}

func historyKeyFor(cleanRel string) string {
	sum := sha256.Sum256([]byte(cleanRel))
	return hex.EncodeToString(sum[:12])
}

func makeConflictCopyRel(cleanRel string) string {
	dir := path.Dir(cleanRel)
	base := path.Base(cleanRel)
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	stamp := time.Now().UTC().Format("20060102-150405")
	name := fmt.Sprintf("%s.conflicto-%s%s", stem, stamp, ext)
	if dir == "." || dir == "/" || dir == "" {
		return name
	}
	return dir + "/" + name
}

func newRandomID(prefix string) string {
	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	return fmt.Sprintf("%s-%s-%s", prefix, time.Now().UTC().Format("20060102T150405"), hex.EncodeToString(buf[:4]))
}

func isSafeID(id string) bool {
	if id == "" || len(id) > 80 {
		return false
	}
	for _, r := range id {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_') {
			return false
		}
	}
	return true
}
