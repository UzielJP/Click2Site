package scaffold

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	maxComicPages       = 300
	maxComicPageBytes   = 25 << 20 // 25 MiB por página individual
	maxComicTotalBytes  = 256 << 20
	comicExtractTimeout = 60 * time.Second
)

func isComicImageExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif":
		return true
	default:
		return false
	}
}

// extractComicPages extrae las páginas de imagen de un cómic .cbz (ZIP en Go puro)
// o .cbr (ZIP renombrado o RAR vía bsdtar/unrar/7z del sistema) dentro de
// <outDir>/comics/<itemID>/ en orden natural de lectura, devolviendo las rutas
// relativas web (p. ej. "comics/mi-comic/p001.jpg") y los bytes escritos.
func extractComicPages(srcFile, outDir, itemID string) ([]string, int64, error) {
	head := make([]byte, 8)
	f, err := os.Open(srcFile)
	if err != nil {
		return nil, 0, err
	}
	n, _ := f.Read(head)
	_ = f.Close()
	head = head[:n]

	destDir := filepath.Join(outDir, "comics", itemID)
	if bytes.HasPrefix(head, []byte{'P', 'K', 0x03, 0x04}) || strings.EqualFold(filepath.Ext(srcFile), ".cbz") {
		if pages, written, err := extractComicZIP(srcFile, destDir, itemID); err == nil && len(pages) > 0 {
			return pages, written, nil
		}
	}
	return extractComicArchiveCLI(srcFile, destDir, itemID)
}

func extractComicZIP(srcFile, destDir, itemID string) ([]string, int64, error) {
	zr, err := zip.OpenReader(srcFile)
	if err != nil {
		return nil, 0, err
	}
	defer zr.Close()

	var imgFiles []*zip.File
	for _, zf := range zr.File {
		if zf.FileInfo().IsDir() {
			continue
		}
		clean := path.Clean(strings.ReplaceAll(zf.Name, "\\", "/"))
		if strings.HasPrefix(clean, "__MACOSX/") || strings.Contains(clean, "/.") || strings.HasPrefix(path.Base(clean), ".") {
			continue
		}
		if isComicImageExt(path.Ext(clean)) {
			imgFiles = append(imgFiles, zf)
		}
	}
	if len(imgFiles) == 0 {
		return nil, 0, fmt.Errorf("el archivo no contiene páginas de imagen")
	}
	sort.Slice(imgFiles, func(i, j int) bool {
		return naturalLess(imgFiles[i].Name, imgFiles[j].Name)
	})
	if len(imgFiles) > maxComicPages {
		imgFiles = imgFiles[:maxComicPages]
	}

	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return nil, 0, err
	}

	var (
		pages   []string
		written int64
	)
	for i, zf := range imgFiles {
		if written >= maxComicTotalBytes {
			break
		}
		rc, err := zf.Open()
		if err != nil {
			continue
		}
		ext := strings.ToLower(path.Ext(zf.Name))
		if ext == ".jpeg" {
			ext = ".jpg"
		}
		fname := fmt.Sprintf("p%03d%s", i+1, ext)
		dst := filepath.Join(destDir, fname)
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			_ = rc.Close()
			continue
		}
		copied, copyErr := io.Copy(out, io.LimitReader(rc, maxComicPageBytes))
		_ = out.Close()
		_ = rc.Close()
		if copyErr != nil || copied == 0 {
			_ = os.Remove(dst)
			continue
		}
		written += copied
		pages = append(pages, path.Join("comics", itemID, fname))
	}
	return pages, written, nil
}

func extractComicArchiveCLI(srcFile, destDir, itemID string) ([]string, int64, error) {
	tmpDir, err := os.MkdirTemp("", "p2s-comic-*")
	if err != nil {
		return nil, 0, err
	}
	defer os.RemoveAll(tmpDir)

	ctx, cancel := context.WithTimeout(context.Background(), comicExtractTimeout)
	defer cancel()

	var cmd *exec.Cmd
	if tarBin, err := exec.LookPath("tar"); err == nil {
		// Windows 10/11 y macOS incluyen bsdtar (libarchive), que lee .cbr (RAR) y .cbz nativamente.
		cmd = exec.CommandContext(ctx, tarBin, "-xf", srcFile, "-C", tmpDir)
	} else if unrarBin, err := exec.LookPath("unrar"); err == nil {
		cmd = exec.CommandContext(ctx, unrarBin, "x", "-o+", "-inul", srcFile, tmpDir+string(os.PathSeparator))
	} else if szBin, err := exec.LookPath("7z"); err == nil {
		cmd = exec.CommandContext(ctx, szBin, "x", "-y", "-o"+tmpDir, srcFile)
	} else {
		return nil, 0, fmt.Errorf("no hay extractor RAR disponible en este sistema")
	}
	hideCmdWindow(cmd)
	if err := cmd.Run(); err != nil {
		// bsdtar a veces extrae casi todas las páginas aunque retorne aviso en algún entry;
		// verificamos si igualmente extrajo imágenes válidas antes de descartar.
	}

	var found []string
	_ = filepath.WalkDir(tmpDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") || strings.Contains(filepath.ToSlash(p), "/__MACOSX/") {
			return nil
		}
		if isComicImageExt(filepath.Ext(name)) {
			found = append(found, p)
		}
		return nil
	})
	if len(found) == 0 {
		return nil, 0, fmt.Errorf("no se pudieron extraer páginas de imagen del archivo .cbr")
	}
	sort.Slice(found, func(i, j int) bool {
		ri, _ := filepath.Rel(tmpDir, found[i])
		rj, _ := filepath.Rel(tmpDir, found[j])
		return naturalLess(ri, rj)
	})
	if len(found) > maxComicPages {
		found = found[:maxComicPages]
	}

	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return nil, 0, err
	}
	var (
		pages   []string
		written int64
	)
	for i, src := range found {
		if written >= maxComicTotalBytes {
			break
		}
		ext := strings.ToLower(filepath.Ext(src))
		if ext == ".jpeg" {
			ext = ".jpg"
		}
		fname := fmt.Sprintf("p%03d%s", i+1, ext)
		dst := filepath.Join(destDir, fname)
		n, err := copyFile(src, dst)
		if err != nil || n == 0 {
			_ = os.Remove(dst)
			continue
		}
		written += n
		pages = append(pages, path.Join("comics", itemID, fname))
	}
	return pages, written, nil
}

// naturalLess compara nombres de páginas ordenando números por valor (page2 < page10).
func naturalLess(a, b string) bool {
	a = strings.ToLower(a)
	b = strings.ToLower(b)
	ia, ib := 0, 0
	for ia < len(a) && ib < len(b) {
		da := a[ia] >= '0' && a[ia] <= '9'
		db := b[ib] >= '0' && b[ib] <= '9'
		if da && db {
			ja := ia
			for ja < len(a) && a[ja] >= '0' && a[ja] <= '9' {
				ja++
			}
			jb := ib
			for jb < len(b) && b[jb] >= '0' && b[jb] <= '9' {
				jb++
			}
			na, _ := strconv.Atoi(a[ia:ja])
			nb, _ := strconv.Atoi(b[ib:jb])
			if na != nb {
				return na < nb
			}
			if ja-ia != jb-ib {
				return (ja - ia) < (jb - ib)
			}
			ia, ib = ja, jb
			continue
		}
		if a[ia] != b[ib] {
			return a[ia] < b[ib]
		}
		ia++
		ib++
	}
	return len(a) < len(b)
}
