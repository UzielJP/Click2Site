package release

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// DefaultMaxFileSize es el límite de tamaño por archivo (64 MiB).
const DefaultMaxFileSize = 64 << 20

// maxPendingReleases limita la cantidad de revisiones pendientes retenidas en
// el área aparte pending/ sin tocar el historial r-*.
const maxPendingReleases = 10

const activePointerFile = "active"

var (
	releaseIDRe   = regexp.MustCompile(`^rel-[a-zA-Z0-9_-]+$`)
	releaseNameRe = regexp.MustCompile(`^r-[0-9]{8}-[0-9]{6}(?:\.[0-9]{6})?(?:-[0-9]+)?$`)
)

// ErrReleaseNotFound indica que el releaseId pedido no existe en pending/.
var ErrReleaseNotFound = errors.New("release preparada no encontrada")

// Options configura una publicación o revisión.
type Options struct {
	MaxFileSize  int64 // 0 => DefaultMaxFileSize
	AllowSecrets bool  // bandera explícita para saltear el escáner
}

// FileEntry describe un archivo incluido en la release con su hash SHA-256 y
// metadatos deterministas (MD-1: tipo, tamaño, fecha RFC3339).
type FileEntry struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	Type    string `json:"type,omitempty"`
	ModTime string `json:"modTime,omitempty"`
	SHA256  string `json:"sha256"`
}

// Summary describe el resultado de preparar o activar una release.
type Summary struct {
	ReleaseID     string          `json:"releaseId,omitempty"`
	Site          string          `json:"site"`
	Folder        string          `json:"folder"`
	Files         int             `json:"files"`
	Bytes         int64           `json:"bytes"`
	FileList      []FileEntry     `json:"fileList,omitempty"`
	Excluded      []string        `json:"excluded,omitempty"`
	Unreviewed    []string        `json:"unreviewed,omitempty"`
	Warnings      []string        `json:"warnings,omitempty"`
	Findings      []Finding       `json:"findings,omitempty"`
	ReleaseDir    string          `json:"releaseDir,omitempty"`
	RawSiteConfig json.RawMessage `json:"-"`
}

type pendingMeta struct {
	Summary       Summary         `json:"summary"`
	RawSiteConfig json.RawMessage `json:"rawSiteConfig,omitempty"`
	CreatedAt     string          `json:"createdAt"`
}

// SecretsError es el error del escáner: bloquea la publicación.
type SecretsError struct {
	Findings []Finding
}

func (e *SecretsError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "el escáner de secretos encontró %d hallazgos", len(e.Findings))
	for _, f := range e.Findings {
		if f.Line > 0 {
			fmt.Fprintf(&b, "\n  - %s:%d (%s): %s", f.File, f.Line, f.Pattern, f.Snippet)
		} else {
			fmt.Fprintf(&b, "\n  - %s (%s)", f.File, f.Pattern)
		}
	}
	return b.String()
}

// Store administra las releases de un sitio bajo Dir.
type Store struct {
	Dir string
}

// Prepare construye y escanea la release en un área aparte (pending/<id>) sin
// modificar current ni consumir el historial de releases archivadas (r-*).
func (s *Store) Prepare(folder string, opts Options) (Summary, error) {
	sum := Summary{Site: filepath.Base(s.Dir), Folder: folder}
	if opts.MaxFileSize <= 0 {
		opts.MaxFileSize = DefaultMaxFileSize
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return sum, fmt.Errorf("release: %w", err)
	}
	s.cleanStaging()

	// El source se inspecciona para avisar de .env* presentes (nunca se
	// copian: quedan excluidos por la regla de dotfiles).
	sum.Warnings = findEnvFiles(folder)

	// Capturar .prompt2site.json si existe para que Activate use la misma
	// configuración aunque la carpeta origen cambie después.
	var rawCfg json.RawMessage
	if cfgBytes, err := os.ReadFile(filepath.Join(folder, ".prompt2site.json")); err == nil {
		rawCfg = json.RawMessage(cfgBytes)
	} else if !errors.Is(err, os.ErrNotExist) {
		return sum, fmt.Errorf("release: leyendo .prompt2site.json: %w", err)
	}

	staging := filepath.Join(s.Dir, ".staging-"+time.Now().Format("20060102-150405.000000"))
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return sum, fmt.Errorf("release: %w", err)
	}
	if err := s.stage(folder, staging, opts.MaxFileSize, &sum); err != nil {
		os.RemoveAll(staging)
		return sum, fmt.Errorf("release: %w", err)
	}

	sort.Slice(sum.FileList, func(i, j int) bool {
		return sum.FileList[i].Path < sum.FileList[j].Path
	})

	scanRes, err := ScanDirDetailed(staging, opts.MaxFileSize)
	if err != nil {
		os.RemoveAll(staging)
		return sum, fmt.Errorf("release: escáner: %w", err)
	}
	sum.Findings = scanRes.Findings
	sum.Unreviewed = scanRes.Unreviewed
	if len(scanRes.Findings) > 0 && !opts.AllowSecrets {
		os.RemoveAll(staging)
		return sum, &SecretsError{Findings: scanRes.Findings}
	}

	id, err := newReleaseID()
	if err != nil {
		os.RemoveAll(staging)
		return sum, fmt.Errorf("release: generando id: %w", err)
	}
	pendingRoot := filepath.Join(s.Dir, "pending")
	if err := os.MkdirAll(pendingRoot, 0o755); err != nil {
		os.RemoveAll(staging)
		return sum, fmt.Errorf("release: %w", err)
	}

	pendingDir := filepath.Join(pendingRoot, id)
	if err := os.Rename(staging, pendingDir); err != nil {
		os.RemoveAll(staging)
		return sum, fmt.Errorf("release: moviendo a pending: %w", err)
	}

	sum.ReleaseID = id
	sum.RawSiteConfig = rawCfg
	meta := pendingMeta{
		Summary:       sum,
		RawSiteConfig: rawCfg,
		CreatedAt:     time.Now().UTC().Format(time.RFC3339Nano),
	}
	if err := writePendingMeta(filepath.Join(pendingRoot, id+".json"), meta); err != nil {
		os.RemoveAll(pendingDir)
		return sum, fmt.Errorf("release: guardando metadatos: %w", err)
	}
	s.prunePending()
	return sum, nil
}

// LoadPrepared devuelve el resumen de una release preparada en pending/ sin
// activarla ni modificar current.
func (s *Store) LoadPrepared(releaseID string) (Summary, error) {
	if !releaseIDRe.MatchString(releaseID) {
		return Summary{}, fmt.Errorf("%w: identificador inválido %q", ErrReleaseNotFound, releaseID)
	}
	pendingRoot := filepath.Join(s.Dir, "pending")
	pendingDir := filepath.Join(pendingRoot, releaseID)
	metaPath := filepath.Join(pendingRoot, releaseID+".json")

	fi, err := os.Stat(pendingDir)
	if err != nil || !fi.IsDir() {
		return Summary{}, fmt.Errorf("%w: %s", ErrReleaseNotFound, releaseID)
	}
	data, err := os.ReadFile(metaPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Summary{}, fmt.Errorf("%w: %s", ErrReleaseNotFound, releaseID)
		}
		return Summary{}, fmt.Errorf("release: leyendo metadatos: %w", err)
	}
	var meta pendingMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return Summary{}, fmt.Errorf("release: metadatos inválidos: %w", err)
	}
	meta.Summary.ReleaseID = releaseID
	meta.Summary.RawSiteConfig = meta.RawSiteConfig
	return meta.Summary, nil
}

// Activate verifica y promueve una release preparada (pending/<id>) a un
// directorio inmutable r-<timestamp>, actualizando el puntero `active` sin
// renombrar nunca directorios en uso (seguro en Windows con descargas activas).
func (s *Store) Activate(releaseID string) (Summary, error) {
	sum, err := s.LoadPrepared(releaseID)
	if err != nil {
		return Summary{}, err
	}
	pendingRoot := filepath.Join(s.Dir, "pending")
	pendingDir := filepath.Join(pendingRoot, releaseID)
	metaPath := filepath.Join(pendingRoot, releaseID+".json")

	if err := verifyDirManifest(pendingDir, sum.FileList); err != nil {
		return Summary{}, fmt.Errorf("release: verificación de integridad falló para %s: %w", releaseID, err)
	}
	activeDir, err := s.swap(pendingDir)
	if err != nil {
		return Summary{}, err
	}
	_ = os.Remove(metaPath)
	sum.ReleaseDir = activeDir
	return sum, nil
}

// ActiveDir devuelve la ruta del directorio de la release activa. Lee el
// archivo puntero `active` y, si no existe, cae al directorio heredado
// `current` para compatibilidad con instalaciones previas.
func (s *Store) ActiveDir() string {
	if name := s.activeName(); name != "" {
		return filepath.Join(s.Dir, name)
	}
	return filepath.Join(s.Dir, "current")
}

// ArchivedDirs devuelve los nombres de las releases archivadas (r-* distintas
// de la activa), ordenadas de más reciente a más antigua.
func (s *Store) ArchivedDirs() []string {
	active := s.activeName()
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		return nil
	}
	var archives []string
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), "r-") && e.Name() != active {
			archives = append(archives, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(archives)))
	return archives
}

// ReleaseRecord describe una release local (activa o archivada) disponible para rollback (EX-2).
type ReleaseRecord struct {
	ID        string `json:"id"`
	CreatedAt string `json:"createdAt"`
	Files     int    `json:"files"`
	Bytes     int64  `json:"bytes"`
	Active    bool   `json:"active"`
	Path      string `json:"-"`
}

// ListReleases lista todas las releases locales (r-*) ordenadas de más reciente a
// más antigua, con fecha, cantidad de archivos, tamaño total y marca de activa.
func (s *Store) ListReleases() ([]ReleaseRecord, error) {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("release: listando releases: %w", err)
	}
	active := s.activeName()
	var names []string
	for _, e := range entries {
		if e.IsDir() && releaseNameRe.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))

	out := make([]ReleaseRecord, 0, len(names))
	for _, name := range names {
		dir := filepath.Join(s.Dir, name)
		files, totalBytes := countDirStats(dir)
		createdAt := parseReleaseTimestamp(name, dir)
		out = append(out, ReleaseRecord{
			ID:        name,
			CreatedAt: createdAt,
			Files:     files,
			Bytes:     totalBytes,
			Active:    name == active,
			Path:      dir,
		})
	}
	return out, nil
}

// ActivateExisting activa una release ya archivada (r-*) actualizando el puntero
// `active` de forma atómica sin eliminar la release previa (EX-2).
func (s *Store) ActivateExisting(id string) (ReleaseRecord, error) {
	if !releaseNameRe.MatchString(id) {
		return ReleaseRecord{}, fmt.Errorf("%w: identificador inválido %q", ErrReleaseNotFound, id)
	}
	dir := filepath.Join(s.Dir, id)
	fi, err := os.Stat(dir)
	if err != nil || !fi.IsDir() {
		return ReleaseRecord{}, fmt.Errorf("%w: %s", ErrReleaseNotFound, id)
	}
	if err := s.writeActivePointer(id); err != nil {
		return ReleaseRecord{}, fmt.Errorf("release: actualizando puntero activo: %w", err)
	}
	files, totalBytes := countDirStats(dir)
	return ReleaseRecord{
		ID:        id,
		CreatedAt: parseReleaseTimestamp(id, dir),
		Files:     files,
		Bytes:     totalBytes,
		Active:    true,
		Path:      dir,
	}, nil
}

func countDirStats(root string) (int, int64) {
	var files int
	var total int64
	_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		files++
		if info, iErr := d.Info(); iErr == nil {
			total += info.Size()
		}
		return nil
	})
	return files, total
}

func parseReleaseTimestamp(name, dir string) string {
	// Formato esperado: r-20060102-150405.000000[-N]
	trimmed := strings.TrimPrefix(name, "r-")
	if len(trimmed) >= 15 {
		if ts, err := time.Parse("20060102-150405", trimmed[:15]); err == nil {
			return ts.UTC().Format(time.RFC3339)
		}
	}
	if fi, err := os.Stat(dir); err == nil {
		return fi.ModTime().UTC().Format(time.RFC3339)
	}
	return ""
}

func (s *Store) activeName() string {
	data, err := os.ReadFile(filepath.Join(s.Dir, activePointerFile))
	if err != nil {
		return ""
	}
	name := strings.TrimSpace(string(data))
	if !releaseNameRe.MatchString(name) {
		return ""
	}
	if fi, err := os.Stat(filepath.Join(s.Dir, name)); err == nil && fi.IsDir() {
		return name
	}
	return ""
}

// Publish construye la release congelada y la activa en current de una sola vez.
func (s *Store) Publish(folder string, opts Options) (Summary, error) {
	sum, err := s.Prepare(folder, opts)
	if err != nil {
		return sum, err
	}
	return s.Activate(sum.ReleaseID)
}

// StagePreview construye una copia temporal de la release exacta que se
// publicaría (aplicando las mismas exclusiones y escáner de secretos) dentro
// de dstDir, sin tocar ningún sitio publicado ni el directorio de estado.
func StagePreview(folder, dstDir string, opts Options) (Summary, error) {
	sum := Summary{Site: filepath.Base(filepath.Dir(folder)), Folder: folder}
	if opts.MaxFileSize <= 0 {
		opts.MaxFileSize = DefaultMaxFileSize
	}
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return sum, fmt.Errorf("release: %w", err)
	}
	sum.Warnings = findEnvFiles(folder)
	if cfgBytes, err := os.ReadFile(filepath.Join(folder, ".prompt2site.json")); err == nil {
		sum.RawSiteConfig = json.RawMessage(cfgBytes)
	} else if !errors.Is(err, os.ErrNotExist) {
		return sum, fmt.Errorf("release: leyendo .prompt2site.json: %w", err)
	}

	s := &Store{}
	if err := s.stage(folder, dstDir, opts.MaxFileSize, &sum); err != nil {
		return sum, fmt.Errorf("release: %w", err)
	}
	sort.Slice(sum.FileList, func(i, j int) bool {
		return sum.FileList[i].Path < sum.FileList[j].Path
	})

	scanRes, err := ScanDirDetailed(dstDir, opts.MaxFileSize)
	if err != nil {
		return sum, fmt.Errorf("release: escáner: %w", err)
	}
	sum.Findings = scanRes.Findings
	sum.Unreviewed = scanRes.Unreviewed
	if len(scanRes.Findings) > 0 && !opts.AllowSecrets {
		return sum, &SecretsError{Findings: scanRes.Findings}
	}
	sum.ReleaseDir = dstDir
	return sum, nil
}

func newReleaseID() (string, error) {
	buf := make([]byte, 4)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return fmt.Sprintf("rel-%s-%s", time.Now().UTC().Format("20060102-150405"), hex.EncodeToString(buf)), nil
}

func writePendingMeta(path string, meta pendingMeta) error {
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "meta-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func verifyDirManifest(dir string, files []FileEntry) error {
	expected := make(map[string]FileEntry, len(files))
	for _, f := range files {
		expected[f.Path] = f
	}
	seen := 0
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		want, ok := expected[relSlash]
		if !ok {
			return fmt.Errorf("archivo inesperado %q", relSlash)
		}
		gotHash, gotSize, err := hashFile(p)
		if err != nil {
			return err
		}
		if gotSize != want.Size || gotHash != want.SHA256 {
			return fmt.Errorf("el contenido de %q no coincide con el resumen revisado", relSlash)
		}
		seen++
		return nil
	})
	if err != nil {
		return err
	}
	if seen != len(expected) {
		return fmt.Errorf("faltan archivos en la release preparada (%d de %d)", seen, len(expected))
	}
	return nil
}

func hashFile(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// cleanStaging elimina stagings abandonados de ejecuciones anteriores.
func (s *Store) cleanStaging() {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), ".staging-") {
			os.RemoveAll(filepath.Join(s.Dir, e.Name()))
		}
	}
}

// prunePending mantiene como máximo maxPendingReleases revisiones pendientes
// sin afectar current ni el historial r-*.
func (s *Store) prunePending() {
	pendingRoot := filepath.Join(s.Dir, "pending")
	entries, err := os.ReadDir(pendingRoot)
	if err != nil {
		return
	}
	var ids []string
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), "rel-") {
			ids = append(ids, e.Name())
		}
	}
	if len(ids) <= maxPendingReleases {
		return
	}
	sort.Sort(sort.Reverse(sort.StringSlice(ids)))
	for _, id := range ids[maxPendingReleases:] {
		os.RemoveAll(filepath.Join(pendingRoot, id))
		os.Remove(filepath.Join(pendingRoot, id+".json"))
	}
}

// findEnvFiles lista los .env* del source (aviso; nunca se copian).
func findEnvFiles(folder string) []string {
	var out []string
	_ = filepath.WalkDir(folder, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == "node_modules" || d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(strings.ToLower(d.Name()), ".env") {
			if rel, err := filepath.Rel(folder, p); err == nil {
				out = append(out, rel)
			}
		}
		return nil
	})
	return out
}

// stage copia el source al staging aplicando todas las exclusiones y calcula
// el hash SHA-256 de cada archivo incluido.
func (s *Store) stage(src, dst string, maxSize int64, sum *Summary) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			switch {
			case name == "node_modules" || name == ".git":
				sum.Excluded = append(sum.Excluded, rel+" (excluido)")
				return filepath.SkipDir
			case strings.HasPrefix(name, "."):
				sum.Excluded = append(sum.Excluded, rel+" (dotfile)")
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if d.Type()&fs.ModeSymlink != 0 {
			sum.Excluded = append(sum.Excluded, rel+" (symlink)")
			return nil
		}
		if !d.Type().IsRegular() {
			sum.Excluded = append(sum.Excluded, rel+" (archivo especial)")
			return nil
		}
		if strings.HasPrefix(name, ".") {
			sum.Excluded = append(sum.Excluded, rel+" (dotfile)")
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Size() > maxSize {
			sum.Excluded = append(sum.Excluded, fmt.Sprintf("%s (%d bytes, límite %d)", rel, info.Size(), maxSize))
			return nil
		}
		n, sumHex, err := copyFileAndHash(p, filepath.Join(dst, rel))
		if err != nil {
			return fmt.Errorf("copiando %s: %w", rel, err)
		}
		sum.Files++
		sum.Bytes += n
		sum.FileList = append(sum.FileList, FileEntry{
			Path:    filepath.ToSlash(rel),
			Size:    n,
			Type:    classifyReleaseExt(filepath.Ext(name)),
			ModTime: info.ModTime().UTC().Format(time.RFC3339),
			SHA256:  sumHex,
		})
		return nil
	})
}

func classifyReleaseExt(ext string) string {
	switch strings.ToLower(ext) {
	case ".html", ".htm", ".css", ".js", ".mjs":
		return "web"
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif", ".svg", ".ico", ".bmp":
		return "image"
	case ".pdf":
		return "pdf"
	case ".cbz", ".cbr":
		return "comic"
	case ".md", ".markdown":
		return "markdown"
	case ".txt", ".doc", ".docx", ".odt", ".rtf", ".epub":
		return "doc"
	case ".mp3", ".wav", ".ogg", ".flac", ".aac", ".m4a", ".opus":
		return "audio"
	case ".mp4", ".webm", ".mkv", ".mov", ".avi":
		return "video"
	case ".wasm":
		return "wasm"
	case ".json", ".csv", ".tsv", ".xml", ".yaml", ".yml", ".toml", ".sql", ".db", ".sqlite", ".sqlite3":
		return "data"
	default:
		return "other"
	}
}

func copyFileAndHash(src, dst string) (int64, string, error) {
	in, err := os.Open(src)
	if err != nil {
		return 0, "", err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, "", err
	}
	defer out.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), in)
	if err != nil {
		return 0, "", err
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

// swap promueve staging a un directorio inmutable r-<fecha> y actualiza el
// archivo puntero `active`. Nunca renombra el directorio activo previo, evitando
// fallos por archivos en uso en Windows durante descargas concurrentes.
func (s *Store) swap(staging string) (string, error) {
	target := s.nextReleasePath()
	name := filepath.Base(target)

	if err := os.Rename(staging, target); err != nil {
		return "", fmt.Errorf("release: no se pudo activar la release nueva: %w", err)
	}
	if err := s.writeActivePointer(name); err != nil {
		_ = os.RemoveAll(target)
		return "", fmt.Errorf("release: no se pudo actualizar el puntero activo: %w", err)
	}
	s.prune(name)
	return target, nil
}

func (s *Store) writeActivePointer(name string) error {
	ptrPath := filepath.Join(s.Dir, activePointerFile)
	tmp, err := os.CreateTemp(s.Dir, "active-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.WriteString(name + "\n"); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Remove(ptrPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Rename(tmpName, ptrPath)
}

// nextReleasePath devuelve una ruta única y ordenable cronológicamente para
// una nueva release inmutable r-<fecha>.
func (s *Store) nextReleasePath() string {
	base := "r-" + time.Now().UTC().Format("20060102-150405.000000")
	p := filepath.Join(s.Dir, base)
	for i := 2; ; i++ {
		if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
			return p
		}
		p = filepath.Join(s.Dir, fmt.Sprintf("%s-%04d", base, i))
	}
}

// prune mantiene la release activa más las últimas 3 releases archivadas (r-*).
// Si una release vieja sigue abierta por una descarga en Windows, se omite sin
// error y se limpiará en una publicación posterior.
func (s *Store) prune(activeName string) {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		return
	}
	var archives []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if e.Name() == "current" {
			// Limpiar directorio heredado `current` si ya no es el activo.
			_ = os.RemoveAll(filepath.Join(s.Dir, e.Name()))
			continue
		}
		if strings.HasPrefix(e.Name(), "r-") && e.Name() != activeName {
			archives = append(archives, e.Name())
		}
	}
	if len(archives) <= 3 {
		return
	}
	sort.Sort(sort.Reverse(sort.StringSlice(archives)))
	for _, a := range archives[3:] {
		_ = os.RemoveAll(filepath.Join(s.Dir, a))
	}
}
