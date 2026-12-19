package explorer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	// ErrLibreOfficeUnavailable indica que LibreOffice (soffice) no está instalado localmente.
	ErrLibreOfficeUnavailable = errors.New("libreoffice no está instalado en este equipo")
	// ErrLibreOfficeUnsupported indica que la extensión no está habilitada para puente LibreOffice.
	ErrLibreOfficeUnsupported = errors.New("formato no compatible con conversión local de LibreOffice")
)

const (
	defaultLibreOfficeTimeout = 45 * time.Second
	maxLibreOfficeInputBytes  = 100 << 20 // 100 MiB
	maxLibreOfficeOutputBytes = 128 << 20 // 128 MiB
	maxLibreOfficeCacheFiles  = 64
)

// LibreOfficeSupportedFormats enumera las extensiones convertibles a PDF en caché local.
var LibreOfficeSupportedFormats = []string{".pub", ".doc", ".ppt", ".odt", ".odp", ".pptx"}

var libreOfficeAllowedExts = map[string]bool{
	".pub":  true,
	".doc":  true,
	".ppt":  true,
	".odt":  true,
	".odp":  true,
	".pptx": true,
}

// LibreOfficeCapabilities describe si LibreOffice está disponible localmente en este equipo.
type LibreOfficeCapabilities struct {
	Available  bool     `json:"available"`
	Engine     string   `json:"engine"`
	Platform   string   `json:"platform"`
	BinaryName string   `json:"binaryName,omitempty"`
	BinaryPath string   `json:"-"`
	Formats    []string `json:"formats"`
}

// Hooks internos reemplazables únicamente en pruebas unitarias.
var (
	libreOfficeHookMu   sync.RWMutex
	libreOfficeDetectFn = detectLibreOfficeBinary
	libreOfficeRunFn    = runLibreOfficeConvert
)

// SetLibreOfficeHooksForTest permite inyectar detección y conversión deterministas en tests.
// Devuelve una función restore para dejar el comportamiento real restaurado.
func SetLibreOfficeHooksForTest(
	detect func() string,
	run func(ctx context.Context, binPath, profileDir, inputFile, outDir string) error,
) func() {
	libreOfficeHookMu.Lock()
	prevDetect := libreOfficeDetectFn
	prevRun := libreOfficeRunFn
	if detect != nil {
		libreOfficeDetectFn = detect
	}
	if run != nil {
		libreOfficeRunFn = run
	}
	libreOfficeHookMu.Unlock()
	return func() {
		libreOfficeHookMu.Lock()
		libreOfficeDetectFn = prevDetect
		libreOfficeRunFn = prevRun
		libreOfficeHookMu.Unlock()
	}
}

// DetectLibreOffice detecta si soffice/libreoffice está instalado en este equipo.
// En Android siempre devuelve Available=false (puente solo de escritorio, 0 MB extra).
func DetectLibreOffice() LibreOfficeCapabilities {
	formats := append([]string(nil), LibreOfficeSupportedFormats...)
	caps := LibreOfficeCapabilities{
		Available: false,
		Engine:    "libreoffice",
		Platform:  runtime.GOOS,
		Formats:   formats,
	}
	if runtime.GOOS == "android" {
		return caps
	}
	libreOfficeHookMu.RLock()
	fn := libreOfficeDetectFn
	libreOfficeHookMu.RUnlock()
	bin := strings.TrimSpace(fn())
	if bin == "" {
		return caps
	}
	caps.Available = true
	caps.BinaryPath = bin
	caps.BinaryName = filepath.Base(bin)
	return caps
}

func detectLibreOfficeBinary() string {
	if runtime.GOOS == "android" {
		return ""
	}
	names := []string{"soffice", "libreoffice"}
	if runtime.GOOS == "windows" {
		names = []string{"soffice.exe", "soffice", "libreoffice.exe"}
	}
	for _, n := range names {
		if p, err := exec.LookPath(n); err == nil && isRegularExecutableFile(p) {
			return p
		}
	}
	for _, cand := range standardLibreOfficeCandidates(runtime.GOOS) {
		if cand != "" && isRegularExecutableFile(cand) {
			return cand
		}
	}
	return ""
}

func standardLibreOfficeCandidates(goos string) []string {
	switch goos {
	case "windows":
		var out []string
		pf := os.Getenv("ProgramFiles")
		if pf == "" {
			pf = `C:\Program Files`
		}
		pf86 := os.Getenv("ProgramFiles(x86)")
		if pf86 == "" {
			pf86 = `C:\Program Files (x86)`
		}
		out = append(out,
			filepath.Join(pf, "LibreOffice", "program", "soffice.exe"),
			filepath.Join(pf86, "LibreOffice", "program", "soffice.exe"),
		)
		if localApp := os.Getenv("LOCALAPPDATA"); localApp != "" {
			out = append(out, filepath.Join(localApp, "Programs", "LibreOffice", "program", "soffice.exe"))
		}
		return out
	case "darwin":
		return []string{
			"/Applications/LibreOffice.app/Contents/MacOS/soffice",
			"/opt/homebrew/bin/soffice",
			"/usr/local/bin/soffice",
		}
	default:
		return []string{
			"/usr/bin/soffice",
			"/usr/bin/libreoffice",
			"/usr/local/bin/soffice",
			"/snap/bin/libreoffice",
		}
	}
}

func isRegularExecutableFile(path string) bool {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return fi.Mode()&0o111 != 0
}

// Per-key lock para evitar conversiones simultáneas duplicadas del mismo archivo.
var (
	loKeyMu    sync.Mutex
	loKeyLocks = map[string]*sync.Mutex{}
)

func lockLibreOfficeKey(key string) func() {
	loKeyMu.Lock()
	m, ok := loKeyLocks[key]
	if !ok {
		m = &sync.Mutex{}
		loKeyLocks[key] = m
	}
	loKeyMu.Unlock()
	m.Lock()
	return m.Unlock
}

// IsLibreOfficeConvertible indica si la extensión es elegible para el puente LibreOffice.
func IsLibreOfficeConvertible(ext string) bool {
	return libreOfficeAllowedExts[strings.ToLower(strings.TrimSpace(ext))]
}

// ConvertOfficeToPDF convierte de forma segura e inmutable un documento de oficina
// (.pub, .doc, .ppt, .odt, .odp, .pptx) a un PDF temporal cacheado dentro de cacheDir
// usando una copia aislada (nunca modifica el archivo original ni escribe en Root).
func (s *Store) ConvertOfficeToPDF(ctx context.Context, relPath string, cacheDir string) (pdfPath string, cached bool, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	abs, cleanRel, err := s.Resolve(relPath)
	if err != nil {
		return "", false, err
	}
	fi, err := os.Stat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, ErrNotFound
		}
		return "", false, err
	}
	if fi.IsDir() {
		return "", false, ErrIsDir
	}
	ext := strings.ToLower(filepath.Ext(cleanRel))
	if !libreOfficeAllowedExts[ext] {
		return "", false, fmt.Errorf("%w: %s", ErrLibreOfficeUnsupported, ext)
	}
	if fi.Size() <= 0 || fi.Size() > maxLibreOfficeInputBytes {
		return "", false, fmt.Errorf("el documento supera el límite seguro de conversión (%d MiB)", maxLibreOfficeInputBytes>>20)
	}

	caps := DetectLibreOffice()
	if !caps.Available || caps.BinaryPath == "" {
		return "", false, ErrLibreOfficeUnavailable
	}

	if strings.TrimSpace(cacheDir) == "" {
		cacheDir = filepath.Join(filepath.Dir(s.MetaDir()), "office-cache")
	}
	cacheDir, err = filepath.Abs(cacheDir)
	if err != nil {
		return "", false, fmt.Errorf("directorio de caché LibreOffice inválido: %w", err)
	}
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return "", false, fmt.Errorf("no se pudo crear caché de LibreOffice: %w", err)
	}
	resolvedCache, err := filepath.EvalSymlinks(cacheDir)
	if err != nil {
		return "", false, fmt.Errorf("no se pudo resolver caché de LibreOffice: %w", err)
	}

	key := libreOfficeCacheKey(abs, fi.ModTime(), fi.Size())
	cachedPDF := filepath.Join(resolvedCache, key+".pdf")
	if !isWithinRoot(resolvedCache, cachedPDF) {
		return "", false, ErrOutsideRoot
	}

	unlock := lockLibreOfficeKey(key)
	defer unlock()

	if isValidCachedPDF(cachedPDF) {
		return cachedPDF, true, nil
	}

	workDir, err := os.MkdirTemp(resolvedCache, "lo-work-*")
	if err != nil {
		return "", false, fmt.Errorf("no se pudo preparar directorio temporal de conversión: %w", err)
	}
	defer os.RemoveAll(workDir)

	profileDir := filepath.Join(workDir, "profile")
	outDir := filepath.Join(workDir, "out")
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		return "", false, err
	}
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		return "", false, err
	}

	// Copiar solo lectura a un nombre neutro ("input"+ext) dentro de workDir para:
	// 1) jamás modificar ni crear archivos .~lock.* en la carpeta del usuario,
	// 2) evitar cualquier inyección de banderas si el nombre original empieza con "-".
	inputCopy := filepath.Join(workDir, "input"+ext)
	if err := copyFileLimited(abs, inputCopy, maxLibreOfficeInputBytes); err != nil {
		return "", false, fmt.Errorf("no se pudo preparar copia temporal del documento: %w", err)
	}

	runCtx := ctx
	var cancel context.CancelFunc
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		runCtx, cancel = context.WithTimeout(ctx, defaultLibreOfficeTimeout)
		defer cancel()
	}

	libreOfficeHookMu.RLock()
	runFn := libreOfficeRunFn
	libreOfficeHookMu.RUnlock()

	if err := runFn(runCtx, caps.BinaryPath, profileDir, inputCopy, outDir); err != nil {
		return "", false, fmt.Errorf("LibreOffice no pudo convertir el documento a PDF: %w", err)
	}

	produced := filepath.Join(outDir, "input.pdf")
	if !isValidCachedPDF(produced) {
		return "", false, errors.New("LibreOffice finalizó sin generar un PDF válido")
	}

	// Publicar atómicamente en cachedPDF sin tocar archivos existentes fuera de resolvedCache.
	tmpDest, err := os.CreateTemp(resolvedCache, "lo-pdf-*.tmp")
	if err != nil {
		return "", false, err
	}
	tmpDestName := tmpDest.Name()
	copyErr := copyIntoOpenFile(produced, tmpDest, maxLibreOfficeOutputBytes)
	closeErr := tmpDest.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmpDestName)
		if copyErr != nil {
			return "", false, copyErr
		}
		return "", false, closeErr
	}
	if err := os.Rename(tmpDestName, cachedPDF); err != nil {
		// En Windows os.Rename falla si el destino ya existe por una carrera previa.
		if isValidCachedPDF(cachedPDF) {
			_ = os.Remove(tmpDestName)
			return cachedPDF, true, nil
		}
		_ = os.Remove(tmpDestName)
		return "", false, err
	}

	pruneLibreOfficeCache(resolvedCache, maxLibreOfficeCacheFiles)
	return cachedPDF, false, nil
}

func libreOfficeCacheKey(absPath string, modTime time.Time, size int64) string {
	payload := absPath + "\x00" + strconv.FormatInt(modTime.UnixNano(), 10) + "\x00" + strconv.FormatInt(size, 10)
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:16])
}

func isValidCachedPDF(path string) bool {
	li, err := os.Lstat(path)
	if err != nil || li.IsDir() || li.Mode()&os.ModeSymlink != 0 {
		return false
	}
	if li.Size() < 8 || li.Size() > maxLibreOfficeOutputBytes {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var hdr [5]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil {
		return false
	}
	return bytes.Equal(hdr[:], []byte("%PDF-"))
}

func copyFileLimited(src, dst string, maxBytes int64) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(in, maxBytes+1))
	cerr := out.Close()
	if err != nil {
		return err
	}
	if cerr != nil {
		return cerr
	}
	if n > maxBytes {
		return fmt.Errorf("archivo excede el tope de %d bytes", maxBytes)
	}
	return nil
}

func copyIntoOpenFile(src string, dst *os.File, maxBytes int64) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	n, err := io.Copy(dst, io.LimitReader(in, maxBytes+1))
	if err != nil {
		return err
	}
	if n > maxBytes {
		return fmt.Errorf("PDF generado excede el tope de %d bytes", maxBytes)
	}
	return nil
}

func libreOfficeProfileURI(dir string) string {
	slashed := filepath.ToSlash(dir)
	parts := strings.Split(slashed, "/")
	for i, seg := range parts {
		if i == 0 && len(seg) == 2 && seg[1] == ':' {
			// Unidad Windows (ej. C:): conservar ':' sin escapar.
			continue
		}
		parts[i] = url.PathEscape(seg)
	}
	joined := strings.Join(parts, "/")
	if !strings.HasPrefix(joined, "/") {
		joined = "/" + joined
	}
	return "file://" + joined
}

func runLibreOfficeConvert(ctx context.Context, binPath, profileDir, inputFile, outDir string) error {
	profileURI := libreOfficeProfileURI(profileDir)
	args := []string{
		"-env:UserInstallation=" + profileURI,
		"--headless",
		"--nologo",
		"--nodefault",
		"--nofirststartwizard",
		"--norestore",
		"--convert-to", "pdf",
		"--outdir", outDir,
		inputFile,
	}
	cmd := exec.CommandContext(ctx, binPath, args...)
	hideCmdWindow(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 240 {
			msg = msg[:240]
		}
		if msg != "" {
			return fmt.Errorf("%w (%s)", err, msg)
		}
		return err
	}
	return nil
}

func pruneLibreOfficeCache(cacheDir string, maxFiles int) {
	if maxFiles <= 0 {
		return
	}
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		return
	}
	type pdfItem struct {
		path    string
		modTime time.Time
	}
	var pdfs []pdfItem
	for _, de := range entries {
		if de.IsDir() || !strings.HasSuffix(strings.ToLower(de.Name()), ".pdf") {
			continue
		}
		info, err := de.Info()
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		pdfs = append(pdfs, pdfItem{
			path:    filepath.Join(cacheDir, de.Name()),
			modTime: info.ModTime(),
		})
	}
	if len(pdfs) <= maxFiles {
		return
	}
	sort.Slice(pdfs, func(i, j int) bool {
		return pdfs[i].modTime.Before(pdfs[j].modTime)
	})
	for i := 0; i < len(pdfs)-maxFiles; i++ {
		_ = os.Remove(pdfs[i].path)
	}
}
