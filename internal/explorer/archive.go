package explorer

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	DefaultMaxArchiveFiles      = 2000
	DefaultMaxArchiveTotalBytes = 256 << 20 // 256 MiB
	DefaultMaxArchiveFileBytes  = 64 << 20  // 64 MiB
	maxZipCompressionRatio      = 100
	maxArchiveListEntries       = 5000
)

var (
	// ErrArchiveLimitExceeded indica que un ZIP/TAR/GZ/EPUB/APK supera los límites seguros.
	ErrArchiveLimitExceeded = errors.New("explorer: el archivo comprimido excede los límites de seguridad")
	// ErrArchiveUnsafeEntry indica que un comprimido contiene rutas peligrosas o symlinks.
	ErrArchiveUnsafeEntry = errors.New("explorer: el archivo comprimido contiene entradas inseguras")
)

// ArchiveItem describe una entrada dentro de un ZIP/APK/TAR/GZ.
type ArchiveItem struct {
	Name           string `json:"name"`
	Size           int64  `json:"size"`
	CompressedSize int64  `json:"compressedSize,omitempty"`
	IsDir          bool   `json:"isDir"`
	ModTime        string `json:"modTime,omitempty"`
	Safe           bool   `json:"safe"`
	Warning        string `json:"warning,omitempty"`
}

// ArchiveListing representa la inspección de un archivo comprimido (H2-06, H7-06).
type ArchiveListing struct {
	RelPath     string        `json:"relPath"`
	Format      string        `json:"format"` // zip, apk, tar, tar.gz, gz
	Entries     []ArchiveItem `json:"entries"`
	TotalFiles  int           `json:"totalFiles"`
	TotalBytes  int64         `json:"totalBytes"`
	UnsafeCount int           `json:"unsafeCount"`
	Warnings    []string      `json:"warnings,omitempty"`
	APKSummary  *APKInfo      `json:"apkSummary,omitempty"`
}

// APKInfo resume el contenido visible y permisos AXML de un archivo .apk (H7-06).
type APKInfo struct {
	HasManifest  bool     `json:"hasManifest"`
	PackageName  string   `json:"packageName,omitempty"`
	VersionName  string   `json:"versionName,omitempty"`
	Permissions  []string `json:"permissions,omitempty"`
	HasDex       bool     `json:"hasDex"`
	DexCount     int      `json:"dexCount"`
	NativeABIs   []string `json:"nativeAbis,omitempty"`
	SignatureIDs []string `json:"signatureFiles,omitempty"`
	Note         string   `json:"note"`
}

// ExtractOptions define los topes de seguridad al extraer un ZIP (H2-06).
type ExtractOptions struct {
	Overwrite     bool
	MaxFiles      int
	MaxTotalBytes int64
	MaxFileBytes  int64
}

// ExtractResult resume el resultado de ExtractZip.
type ExtractResult struct {
	DestRelDir string   `json:"destRelDir"`
	Extracted  []string `json:"extracted"`
	TotalBytes int64    `json:"totalBytes"`
}

// ListArchive inspecciona ZIP, APK, CBZ, TAR, TAR.GZ o GZ sin extraer nada.
func (s *Store) ListArchive(relPath string) (ArchiveListing, error) {
	abs, cleanRel, err := s.Resolve(relPath)
	if err != nil {
		return ArchiveListing{}, err
	}
	lower := strings.ToLower(cleanRel)
	switch {
	case strings.HasSuffix(lower, ".zip"), strings.HasSuffix(lower, ".cbz"), strings.HasSuffix(lower, ".apk"):
		format := "zip"
		if strings.HasSuffix(lower, ".apk") {
			format = "apk"
		}
		return listZipFile(abs, cleanRel, format)
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		return listTarFile(abs, cleanRel, true)
	case strings.HasSuffix(lower, ".tar"):
		return listTarFile(abs, cleanRel, false)
	case strings.HasSuffix(lower, ".gz"):
		return listSingleGzip(abs, cleanRel)
	default:
		return ArchiveListing{}, fmt.Errorf("formato comprimido no soportado: %s", filepath.Ext(cleanRel))
	}
}

func listZipFile(abs, cleanRel, format string) (ArchiveListing, error) {
	zr, err := zip.OpenReader(abs)
	if err != nil {
		return ArchiveListing{}, fmt.Errorf("archivo ZIP inválido: %w", err)
	}
	defer zr.Close()

	res := ArchiveListing{
		RelPath: cleanRel,
		Format:  format,
		Entries: make([]ArchiveItem, 0, len(zr.File)),
	}
	var apk *APKInfo
	abiSet := map[string]bool{}
	if format == "apk" {
		apk = &APKInfo{Note: "Manifiesto binario AXML ausente o no decodificable (solo listado de entradas)."}
	}

	listedCount := 0
	for _, f := range zr.File {
		safe, warn := validateArchiveEntryName(f.Name, int64(f.UncompressedSize64), int64(f.CompressedSize64), DefaultMaxArchiveFileBytes)
		if !safe {
			res.UnsafeCount++
		}
		isDir := f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/")
		if !isDir {
			res.TotalFiles++
			res.TotalBytes += int64(f.UncompressedSize64)
		}
		if listedCount < maxArchiveListEntries {
			res.Entries = append(res.Entries, ArchiveItem{
				Name:           f.Name,
				Size:           int64(f.UncompressedSize64),
				CompressedSize: int64(f.CompressedSize64),
				IsDir:          isDir,
				ModTime:        f.Modified.UTC().Format(time.RFC3339),
				Safe:           safe,
				Warning:        warn,
			})
			listedCount++
		}
		if apk != nil {
			switch {
			case f.Name == "AndroidManifest.xml":
				apk.HasManifest = true
				if safe {
					if raw, rerr := readZipFileBytes(f, 4<<20); rerr == nil {
						if axml, ok := ParseAndroidBinaryManifest(raw); ok {
							apk.PackageName = axml.PackageName
							apk.VersionName = axml.VersionName
							apk.Permissions = axml.Permissions
							apk.Note = "Manifiesto binario AXML decodificado con Go stdlib."
						}
					}
				} else {
					apk.Note = "AndroidManifest.xml omitido por límite de seguridad: " + warn
				}
			case strings.HasPrefix(f.Name, "classes") && strings.HasSuffix(f.Name, ".dex"):
				apk.HasDex = true
				apk.DexCount++
			case strings.HasPrefix(f.Name, "lib/"):
				parts := strings.Split(f.Name, "/")
				if len(parts) >= 3 && parts[1] != "" && !abiSet[parts[1]] {
					abiSet[parts[1]] = true
					apk.NativeABIs = append(apk.NativeABIs, parts[1])
				}
			case strings.HasPrefix(f.Name, "META-INF/") && (strings.HasSuffix(f.Name, ".RSA") || strings.HasSuffix(f.Name, ".DSA") || strings.HasSuffix(f.Name, ".EC") || strings.HasSuffix(f.Name, ".SF")):
				apk.SignatureIDs = append(apk.SignatureIDs, f.Name)
			}
		}
	}
	if res.TotalFiles > DefaultMaxArchiveFiles {
		res.Warnings = append(res.Warnings, fmt.Sprintf("supera el tope de %d archivos", DefaultMaxArchiveFiles))
	}
	if res.TotalBytes > DefaultMaxArchiveTotalBytes {
		res.Warnings = append(res.Warnings, fmt.Sprintf("supera el tope total de %d MiB", DefaultMaxArchiveTotalBytes>>20))
	}
	if res.UnsafeCount > 0 {
		res.Warnings = append(res.Warnings, fmt.Sprintf("contiene %d entrada(s) con rutas peligrosas o fuera de tope", res.UnsafeCount))
	}
	res.APKSummary = apk
	return res, nil
}

func listTarFile(abs, cleanRel string, gzipped bool) (ArchiveListing, error) {
	f, err := os.Open(abs)
	if err != nil {
		return ArchiveListing{}, err
	}
	defer f.Close()

	var r io.Reader = f
	format := "tar"
	if gzipped {
		gz, err := gzip.NewReader(f)
		if err != nil {
			return ArchiveListing{}, fmt.Errorf("gzip inválido: %w", err)
		}
		defer gz.Close()
		r = io.LimitReader(gz, DefaultMaxArchiveTotalBytes+1)
		format = "tar.gz"
	}
	tr := tar.NewReader(r)
	res := ArchiveListing{RelPath: cleanRel, Format: format, Entries: []ArchiveItem{}}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return ArchiveListing{}, fmt.Errorf("tar inválido: %w", err)
		}
		if len(res.Entries) >= maxArchiveListEntries {
			res.Warnings = append(res.Warnings, fmt.Sprintf("listado truncado al tope de seguridad (%d entradas)", maxArchiveListEntries))
			break
		}
		safe, warn := validateArchiveEntryName(hdr.Name, hdr.Size, 0, DefaultMaxArchiveFileBytes)
		if hdr.Typeflag == tar.TypeSymlink || hdr.Typeflag == tar.TypeLink {
			safe = false
			warn = "enlace simbólico/duro rechazado por seguridad"
		}
		if !safe {
			res.UnsafeCount++
		}
		isDir := hdr.Typeflag == tar.TypeDir
		if !isDir {
			res.TotalFiles++
			res.TotalBytes += hdr.Size
		}
		res.Entries = append(res.Entries, ArchiveItem{
			Name:    hdr.Name,
			Size:    hdr.Size,
			IsDir:   isDir,
			ModTime: hdr.ModTime.UTC().Format(time.RFC3339),
			Safe:    safe,
			Warning: warn,
		})
	}
	if res.TotalFiles > DefaultMaxArchiveFiles {
		res.Warnings = append(res.Warnings, fmt.Sprintf("supera el tope de %d archivos", DefaultMaxArchiveFiles))
	}
	if res.TotalBytes > DefaultMaxArchiveTotalBytes {
		res.Warnings = append(res.Warnings, fmt.Sprintf("supera el tope total de %d MiB", DefaultMaxArchiveTotalBytes>>20))
	}
	if res.UnsafeCount > 0 {
		res.Warnings = append(res.Warnings, fmt.Sprintf("contiene %d entrada(s) con rutas peligrosas o enlaces rechazados", res.UnsafeCount))
	}
	return res, nil
}

func listSingleGzip(abs, cleanRel string) (ArchiveListing, error) {
	f, err := os.Open(abs)
	if err != nil {
		return ArchiveListing{}, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return ArchiveListing{}, fmt.Errorf("gzip inválido: %w", err)
	}
	defer gz.Close()
	name := gz.Name
	if name == "" {
		name = strings.TrimSuffix(path.Base(cleanRel), path.Ext(cleanRel))
	}
	return ArchiveListing{
		RelPath:    cleanRel,
		Format:     "gz",
		TotalFiles: 1,
		Entries: []ArchiveItem{{
			Name:    name,
			ModTime: gz.ModTime.UTC().Format(time.RFC3339),
			Safe:    true,
		}},
	}, nil
}

func validateArchiveEntryName(name string, uncompressed, compressed, maxFile int64) (bool, string) {
	if strings.ContainsRune(name, 0) {
		return false, "carácter nulo en nombre"
	}
	norm := strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(norm, "/") || (len(norm) >= 2 && norm[1] == ':') {
		return false, "ruta absoluta rechazada"
	}
	for _, seg := range strings.Split(norm, "/") {
		if seg == ".." {
			return false, "ruta fuera de la carpeta destino (..)"
		}
	}
	if maxFile > 0 && uncompressed > maxFile {
		return false, fmt.Sprintf("archivo excede tope (%d MiB)", maxFile>>20)
	}
	if compressed > 0 && uncompressed > 10<<20 && uncompressed/compressed > maxZipCompressionRatio {
		return false, "relación de compresión sospechosa (posible zip bomb)"
	}
	return true, ""
}

// ExtractZip extrae un ZIP dentro de destRelDir rechazando Zip Slip, symlinks y
// archivos que excedan los topes (H2-06).
func (s *Store) ExtractZip(zipRelPath, destRelDir string, opts ExtractOptions) (ExtractResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	zipAbs, _, err := s.Resolve(zipRelPath)
	if err != nil {
		return ExtractResult{}, err
	}
	destAbs, cleanDest, err := s.ResolveNew(destRelDir)
	if err != nil {
		return ExtractResult{}, err
	}
	if opts.MaxFiles <= 0 {
		opts.MaxFiles = DefaultMaxArchiveFiles
	}
	if opts.MaxTotalBytes <= 0 {
		opts.MaxTotalBytes = DefaultMaxArchiveTotalBytes
	}
	if opts.MaxFileBytes <= 0 {
		opts.MaxFileBytes = DefaultMaxArchiveFileBytes
	}

	zr, err := zip.OpenReader(zipAbs)
	if err != nil {
		return ExtractResult{}, fmt.Errorf("ZIP inválido: %w", err)
	}
	defer zr.Close()

	// Pre-validar TODO el archivo antes de escribir un solo byte.
	var fileCount int
	var totalBytes int64
	for _, f := range zr.File {
		if f.Mode()&os.ModeSymlink != 0 {
			return ExtractResult{}, fmt.Errorf("%w: el ZIP contiene symlink rechazado (%s)", ErrArchiveUnsafeEntry, f.Name)
		}
		safe, warn := validateArchiveEntryName(f.Name, int64(f.UncompressedSize64), int64(f.CompressedSize64), opts.MaxFileBytes)
		if !safe {
			return ExtractResult{}, fmt.Errorf("%w: entrada rechazada %q (%s)", ErrArchiveUnsafeEntry, f.Name, warn)
		}
		if f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/") {
			continue
		}
		fileCount++
		if fileCount > opts.MaxFiles {
			return ExtractResult{}, fmt.Errorf("%w: el ZIP supera el tope de %d archivos", ErrArchiveLimitExceeded, opts.MaxFiles)
		}
		totalBytes += int64(f.UncompressedSize64)
		if totalBytes > opts.MaxTotalBytes {
			return ExtractResult{}, fmt.Errorf("%w: el ZIP supera el tope total de %d bytes", ErrArchiveLimitExceeded, opts.MaxTotalBytes)
		}
	}

	if err := os.MkdirAll(destAbs, 0o755); err != nil {
		return ExtractResult{}, err
	}

	res := ExtractResult{DestRelDir: cleanDest}
	var writtenTotal int64
	for _, f := range zr.File {
		norm := strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(f.Name, "\\", "/")), "/")
		if norm == "" || norm == "." {
			continue
		}
		targetRel := cleanDest + "/" + norm
		targetAbs, _, err := s.ResolveNew(targetRel)
		if err != nil {
			return ExtractResult{}, err
		}
		if !isWithinRoot(destAbs, targetAbs) {
			return ExtractResult{}, ErrOutsideRoot
		}
		if f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/") {
			if err := os.MkdirAll(targetAbs, 0o755); err != nil {
				return ExtractResult{}, err
			}
			continue
		}
		if _, serr := os.Stat(targetAbs); serr == nil {
			if !opts.Overwrite {
				return ExtractResult{}, fmt.Errorf("%w: %s", ErrConflict, targetRel)
			}
			_, _ = s.backupFileLocked(targetAbs, targetRel, "local", "respaldo antes de extraer ZIP")
		}
		if err := os.MkdirAll(filepath.Dir(targetAbs), 0o755); err != nil {
			return ExtractResult{}, err
		}
		rc, err := f.Open()
		if err != nil {
			return ExtractResult{}, err
		}
		limited := io.LimitReader(rc, opts.MaxFileBytes+1)
		data, rerr := io.ReadAll(limited)
		_ = rc.Close()
		if rerr != nil {
			return ExtractResult{}, rerr
		}
		if int64(len(data)) > opts.MaxFileBytes {
			return ExtractResult{}, fmt.Errorf("entrada %q superó el tamaño real máximo", f.Name)
		}
		writtenTotal += int64(len(data))
		if writtenTotal > opts.MaxTotalBytes {
			return ExtractResult{}, errors.New("extracción abortada: superó el límite real total")
		}
		if err := writeAtomicValidated(targetAbs, data, nil); err != nil {
			return ExtractResult{}, err
		}
		res.Extracted = append(res.Extracted, targetRel)
	}
	res.TotalBytes = writtenTotal
	return res, nil
}

// CreateZip crea un archivo ZIP con las rutas seleccionadas, valida el archivo
// resultante reabriéndolo y lo guarda de forma atómica (H2-06).
func (s *Store) CreateZip(relPaths []string, destRelZip string, overwrite bool) (Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(relPaths) == 0 {
		return Entry{}, errors.New("elegí al menos un archivo o carpeta para comprimir")
	}
	if !strings.HasSuffix(strings.ToLower(destRelZip), ".zip") {
		destRelZip += ".zip"
	}
	dstAbs, cleanDst, err := s.ResolveNew(destRelZip)
	if err != nil {
		return Entry{}, err
	}
	if _, serr := os.Stat(dstAbs); serr == nil {
		if !overwrite {
			return Entry{}, ErrConflict
		}
		_, _ = s.backupFileLocked(dstAbs, cleanDst, "local", "respaldo antes de sobrescribir ZIP")
	}
	if err := os.MkdirAll(filepath.Dir(dstAbs), 0o755); err != nil {
		return Entry{}, err
	}

	tmp, err := os.CreateTemp(filepath.Dir(dstAbs), ".fischglas-zip-*.zip")
	if err != nil {
		return Entry{}, err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	zw := zip.NewWriter(tmp)
	added := 0
	var addItem func(abs, zipName string) error
	addItem = func(abs, zipName string) error {
		info, ierr := os.Lstat(abs)
		if ierr != nil {
			return ierr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil
		}
		if info.IsDir() {
			entries, rerr := os.ReadDir(abs)
			if rerr != nil {
				return rerr
			}
			for _, de := range entries {
				if err := addItem(filepath.Join(abs, de.Name()), zipName+"/"+de.Name()); err != nil {
					return err
				}
			}
			return nil
		}
		added++
		if added > DefaultMaxArchiveFiles {
			return fmt.Errorf("supera el tope de %d archivos en ZIP", DefaultMaxArchiveFiles)
		}
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		hdr.Name = strings.TrimPrefix(zipName, "/")
		hdr.Method = zip.Deflate
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		f, err := os.Open(abs)
		if err != nil {
			return err
		}
		_, cerr := io.Copy(w, f)
		_ = f.Close()
		return cerr
	}

	for _, rp := range relPaths {
		srcAbs, cleanSrc, rerr := s.Resolve(rp)
		if rerr != nil {
			_ = zw.Close()
			_ = tmp.Close()
			return Entry{}, rerr
		}
		if cleanSrc == "" {
			_ = zw.Close()
			_ = tmp.Close()
			return Entry{}, ErrInvalidName
		}
		if err := addItem(srcAbs, path.Base(cleanSrc)); err != nil {
			_ = zw.Close()
			_ = tmp.Close()
			return Entry{}, err
		}
	}
	if err := zw.Close(); err != nil {
		_ = tmp.Close()
		return Entry{}, err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return Entry{}, err
	}
	if err := tmp.Close(); err != nil {
		return Entry{}, err
	}

	// Verificar abriendo el ZIP temporal antes de reemplazar destino.
	if vr, err := zip.OpenReader(tmpName); err != nil {
		return Entry{}, fmt.Errorf("validación del ZIP falló: %w", err)
	} else {
		_ = vr.Close()
	}

	if err := os.Rename(tmpName, dstAbs); err != nil {
		if _, serr := os.Stat(dstAbs); serr == nil {
			_ = os.Remove(dstAbs)
			if err2 := os.Rename(tmpName, dstAbs); err2 != nil {
				return Entry{}, err2
			}
		} else {
			return Entry{}, err
		}
	}
	cleanup = false
	info, err := os.Stat(dstAbs)
	if err != nil {
		return Entry{}, err
	}
	return buildEntry(info.Name(), cleanDst, info), nil
}
