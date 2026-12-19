// Package explorer implementa la capa de archivos segura en Go stdlib para el
// explorador universal (H1, H2, H5 y H7): cárcel de rutas anti-traversal y
// anti-symlinks, clasificación de formatos y utilidades base.
package explorer

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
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
// Rechaza NUL, '..', rutas absolutas POSIX/Windows, letras de unidad y rutas UNC/dispositivo (\\?\).
func CleanRelPath(raw string) (string, error) {
	if strings.ContainsRune(raw, 0) {
		return "", ErrOutsideRoot
	}
	p := strings.TrimSpace(raw)
	if p == "" || p == "." {
		return "", nil
	}
	// Rechazar cualquier ruta absoluta, UNC o de dispositivo Windows (/, \, \\?\, \\.\, //server).
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, "\\") {
		return "", ErrOutsideRoot
	}
	p = strings.ReplaceAll(p, "\\", "/")
	if len(p) >= 2 && p[1] == ':' {
		return "", ErrOutsideRoot
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." || strings.ContainsRune(seg, ':') {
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
	case ".heic":
		return "image", "image", true, true, false, "image/heic"
	case ".heif":
		return "image", "image", true, true, false, "image/heif"
	case ".tif", ".tiff":
		return "image", "image", true, true, false, "image/tiff"
	case ".psd":
		return "image", "image", true, true, false, "image/vnd.adobe.photoshop"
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
	case ".diff", ".patch":
		return "text", "diff", true, true, false, "text/plain; charset=utf-8"
	case ".ipynb":
		return "data", "notebook", true, false, false, "application/x-ipynb+json"
	case ".txt", ".log", ".ini", ".cfg", ".conf", ".env", ".toml", ".yaml", ".yml",
		".xml", ".css", ".scss", ".less", ".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx",
		".vue", ".svelte", ".go", ".py", ".rs", ".java", ".kt", ".kts", ".gradle",
		".c", ".h", ".cpp", ".hpp", ".cc", ".cs", ".rb", ".php", ".swift", ".dart", ".lua",
		".sh", ".ps1", ".bat", ".cmd", ".sql", ".srt", ".vtt", ".m3u", ".m3u8",
		".graphql", ".proto", ".properties":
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
	case ".rar":
		return "archive", "archive", true, false, false, "application/vnd.rar"
	case ".7z":
		return "archive", "archive", true, false, false, "application/x-7z-compressed"
	case ".xz":
		return "archive", "archive", true, false, false, "application/x-xz"
	case ".cbz":
		return "ebook", "cbz", true, false, false, "application/vnd.comicbook+zip"
	case ".cbr":
		return "ebook", "cbz", true, false, false, "application/vnd.comicbook-rar"
	case ".cb7":
		return "ebook", "cbz", true, false, false, "application/x-cb7"
	case ".epub":
		return "ebook", "epub", true, false, false, "application/epub+zip"
	case ".apk":
		return "extra", "apk", true, false, false, "application/vnd.android.package-archive"
	case ".xlsx":
		return "office", "xlsx", true, true, false, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case ".xls", ".xlsm", ".xlsb", ".ods", ".fods":
		return "office", "xlsx", true, false, false, "application/vnd.ms-excel"
	case ".docx":
		return "office", "docx", true, true, false, "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case ".pptx":
		return "office", "pptx", true, true, false, "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	case ".odt":
		return "office", "odt", true, false, false, "application/vnd.oasis.opendocument.text"
	case ".odp":
		return "office", "odp", true, false, false, "application/vnd.oasis.opendocument.presentation"
	case ".rtf":
		return "office", "rtf", true, false, false, "application/rtf"
	case ".pub", ".doc", ".ppt":
		return "office", "legacy-office", true, false, false, "application/octet-stream"
	case ".glb", ".gltf", ".stl", ".obj":
		return "extra", "model3d", true, false, false, "model/gltf-binary"
	case ".sqlite", ".sqlite3", ".db":
		return "data", "sqlite", true, false, false, "application/vnd.sqlite3"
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
