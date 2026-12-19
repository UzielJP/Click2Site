package explorer

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
)

// ---- Lector EPUB enriquecido puro Go stdlib (H9-05) ----

type EPUBBlock struct {
	Kind    string `json:"kind"` // "h1", "h2", "h3", "p", "quote", "li", "img"
	Text    string `json:"text,omitempty"`
	DataURI string `json:"dataUri,omitempty"`
	Alt     string `json:"alt,omitempty"`
}

type EPUBChapter struct {
	Index  int         `json:"index"`
	Title  string      `json:"title"`
	Href   string      `json:"href"`
	Text   string      `json:"text"`
	Blocks []EPUBBlock `json:"blocks,omitempty"`
}

type EPUBBook struct {
	RelPath      string        `json:"relPath"`
	Title        string        `json:"title"`
	Author       string        `json:"author,omitempty"`
	CoverDataURI string        `json:"coverDataUri,omitempty"`
	Chapters     []EPUBChapter `json:"chapters"`
}

var (
	htmlScriptStyleRe = regexp.MustCompile(`(?is)<(script|style)\b[^>]*>.*?</(script|style)>`)
	htmlBlockEndRe    = regexp.MustCompile(`(?i)</(p|div|h1|h2|h3|h4|h5|h6|li|br|tr)>`)
	htmlAnyTagRe      = regexp.MustCompile(`(?s)<[^>]+>`)
	htmlTitleTagRe    = regexp.MustCompile(`(?is)<(?:title|h1|h2)\b[^>]*>(.*?)</(?:title|h1|h2)>`)
	htmlRichTokenRe   = regexp.MustCompile(`(?is)<(h1|h2|h3|p|blockquote|li)\b[^>]*>(.*?)</(?:h1|h2|h3|p|blockquote|li)>|<(?:img|image)\b([^>]*)/?>`)
	htmlSrcAttrRe     = regexp.MustCompile(`(?i)\b(?:src|xlink:href|href)=["']([^"']+)["']`)
	htmlAltAttrRe     = regexp.MustCompile(`(?i)\balt=["']([^"']*)["']`)
)

const (
	maxEPUBChapters     = 500
	maxEPUBTotalBytes   = 32 << 20 // 32 MiB total de capítulos leídos
	maxEPUBImagesInBook = 80
	maxCBZPages         = 2000
)

// ReadEPUB extrae metadatos, portada, capítulos en texto seguro y bloques enriquecidos
// con imágenes incrustadas de un .epub (H9-05).
func (s *Store) ReadEPUB(relPath string) (EPUBBook, error) {
	abs, cleanRel, err := s.Resolve(relPath)
	if err != nil {
		return EPUBBook{}, err
	}
	zr, err := zip.OpenReader(abs)
	if err != nil {
		return EPUBBook{}, fmt.Errorf("EPUB inválido o dañado: %w", err)
	}
	defer zr.Close()

	if len(zr.File) > maxArchiveListEntries {
		return EPUBBook{}, fmt.Errorf("%w: el EPUB supera el tope de %d entradas", ErrArchiveLimitExceeded, maxArchiveListEntries)
	}
	files := indexZipFiles(zr.File)
	opfPath := findEPUBOpfPath(files)
	if opfPath == "" || files[opfPath] == nil {
		return EPUBBook{}, errors.New("EPUB inválido: no se encontró el manifiesto OPF dentro del archivo")
	}
	if safe, warn := validateArchiveEntryName(opfPath, int64(files[opfPath].UncompressedSize64), int64(files[opfPath].CompressedSize64), 4<<20); !safe {
		return EPUBBook{}, fmt.Errorf("%w: manifiesto OPF rechazado (%s)", ErrArchiveUnsafeEntry, warn)
	}
	opfRaw, err := readZipFileBytes(files[opfPath], 4<<20)
	if err != nil {
		return EPUBBook{}, fmt.Errorf("no se pudo leer el manifiesto OPF del EPUB: %w", err)
	}
	title, author, coverHref, spineHrefs := parseEPUBOpf(opfRaw, path.Dir(opfPath))
	if title == "" {
		title = strings.TrimSuffix(path.Base(cleanRel), path.Ext(cleanRel))
	}

	book := EPUBBook{RelPath: cleanRel, Title: title, Author: author}
	if coverHref != "" {
		if cf := files[coverHref]; cf != nil {
			if img, ok := zipFileToDataURI(cf); ok {
				book.CoverDataURI = img.DataURI
			}
		}
	}

	var totalBytes int64
	imgBudget := maxEPUBImagesInBook
	for i, href := range spineHrefs {
		if len(book.Chapters) >= maxEPUBChapters {
			break
		}
		zf := files[href]
		if zf == nil {
			continue
		}
		if safe, _ := validateArchiveEntryName(zf.Name, int64(zf.UncompressedSize64), int64(zf.CompressedSize64), 4<<20); !safe {
			continue
		}
		raw, rerr := readZipFileBytes(zf, 4<<20)
		if rerr != nil {
			continue
		}
		totalBytes += int64(len(raw))
		if totalBytes > maxEPUBTotalBytes {
			return EPUBBook{}, fmt.Errorf("%w: el EPUB supera el límite seguro de %d MiB descomprimidos", ErrArchiveLimitExceeded, maxEPUBTotalBytes>>20)
		}
		chTitle := fmt.Sprintf("Capítulo %d", i+1)
		if m := htmlTitleTagRe.FindSubmatch(raw); len(m) == 2 {
			t := strings.TrimSpace(unescapeXMLText(htmlAnyTagRe.ReplaceAllString(string(m[1]), "")))
			if t != "" {
				chTitle = t
			}
		}
		clean := stripHTMLToReadableText(string(raw))
		blocks := parseHTMLToRichBlocks(string(raw), path.Dir(href), files, &imgBudget)
		book.Chapters = append(book.Chapters, EPUBChapter{
			Index:  len(book.Chapters),
			Title:  chTitle,
			Href:   href,
			Text:   clean,
			Blocks: blocks,
		})
	}
	return book, nil
}

func findEPUBOpfPath(files map[string]*zip.File) string {
	if c := files["META-INF/container.xml"]; c != nil {
		raw, err := readZipFileBytes(c, 512<<10)
		if err == nil {
			dec := xml.NewDecoder(bytes.NewReader(raw))
			for {
				tok, err := dec.Token()
				if err != nil {
					break
				}
				if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "rootfile" {
					for _, a := range se.Attr {
						if a.Name.Local == "full-path" && a.Value != "" {
							return strings.TrimPrefix(path.Clean("/"+a.Value), "/")
						}
					}
				}
			}
		}
	}
	for name := range files {
		if strings.HasSuffix(strings.ToLower(name), ".opf") {
			return name
		}
	}
	return ""
}

func parseEPUBOpf(raw []byte, opfDir string) (title, author, coverHref string, spine []string) {
	manifest := map[string]string{}
	var coverID string
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var tag string
	for {
		tok, err := dec.Token()
		if err == io.EOF || err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			tag = t.Name.Local
			switch tag {
			case "meta":
				var mName, mContent string
				for _, a := range t.Attr {
					if a.Name.Local == "name" {
						mName = strings.ToLower(a.Value)
					} else if a.Name.Local == "content" {
						mContent = a.Value
					}
				}
				if mName == "cover" && mContent != "" {
					coverID = mContent
				}
			case "item":
				var id, href, props string
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "id":
						id = a.Value
					case "href":
						href = a.Value
					case "properties":
						props = a.Value
					}
				}
				if id != "" && href != "" {
					full := href
					if opfDir != "" && opfDir != "." {
						full = path.Clean(opfDir + "/" + href)
					}
					full = strings.TrimPrefix(full, "/")
					manifest[id] = full
					if strings.Contains(props, "cover-image") && coverHref == "" {
						coverHref = full
					}
				}
			case "itemref":
				for _, a := range t.Attr {
					if a.Name.Local == "idref" {
						if h := manifest[a.Value]; h != "" {
							spine = append(spine, h)
						}
					}
				}
			}
		case xml.CharData:
			if tag == "title" && title == "" {
				title = strings.TrimSpace(string(t))
			} else if tag == "creator" && author == "" {
				author = strings.TrimSpace(string(t))
			}
		case xml.EndElement:
			tag = ""
		}
	}
	if coverHref == "" && coverID != "" {
		coverHref = manifest[coverID]
	}
	return title, author, coverHref, spine
}

func parseHTMLToRichBlocks(raw, chapterDir string, files map[string]*zip.File, imgBudget *int) []EPUBBlock {
	cleaned := htmlScriptStyleRe.ReplaceAllString(raw, "")
	matches := htmlRichTokenRe.FindAllStringSubmatch(cleaned, 1200)
	var out []EPUBBlock
	for _, m := range matches {
		if m[1] != "" {
			tag := strings.ToLower(m[1])
			inner := m[2]
			// Capturar imágenes embebidas dentro de <p> antes de limpiar el texto.
			if imgBudget != nil && *imgBudget > 0 && (strings.Contains(strings.ToLower(inner), "<img") || strings.Contains(strings.ToLower(inner), "<image")) {
				for _, im := range htmlSrcAttrRe.FindAllStringSubmatch(inner, 4) {
					if *imgBudget <= 0 {
						break
					}
					if blk, ok := resolveEPUBImageBlock(im[1], "", chapterDir, files); ok {
						*imgBudget--
						out = append(out, blk)
					}
				}
			}
			txt := strings.TrimSpace(unescapeXMLText(htmlAnyTagRe.ReplaceAllString(inner, " ")))
			txt = strings.Join(strings.Fields(txt), " ")
			if txt == "" {
				continue
			}
			kind := tag
			if kind == "blockquote" {
				kind = "quote"
			}
			out = append(out, EPUBBlock{Kind: kind, Text: txt})
		} else if m[3] != "" && imgBudget != nil && *imgBudget > 0 {
			attrs := m[3]
			srcM := htmlSrcAttrRe.FindStringSubmatch(attrs)
			if len(srcM) == 2 {
				alt := ""
				if altM := htmlAltAttrRe.FindStringSubmatch(attrs); len(altM) == 2 {
					alt = unescapeXMLText(altM[1])
				}
				if blk, ok := resolveEPUBImageBlock(srcM[1], alt, chapterDir, files); ok {
					*imgBudget--
					out = append(out, blk)
				}
			}
		}
	}
	return out
}

func resolveEPUBImageBlock(src, alt, chapterDir string, files map[string]*zip.File) (EPUBBlock, bool) {
	s := strings.TrimSpace(src)
	if s == "" || strings.HasPrefix(strings.ToLower(s), "http://") || strings.HasPrefix(strings.ToLower(s), "https://") {
		return EPUBBlock{}, false
	}
	if idx := strings.IndexAny(s, "#?"); idx >= 0 {
		s = s[:idx]
	}
	full := s
	if chapterDir != "" && chapterDir != "." && !strings.HasPrefix(s, "/") {
		full = path.Clean(chapterDir + "/" + s)
	}
	full = strings.TrimPrefix(path.Clean("/"+full), "/")
	zf := files[full]
	if zf == nil {
		return EPUBBlock{}, false
	}
	img, ok := zipFileToDataURI(zf)
	if !ok {
		return EPUBBlock{}, false
	}
	return EPUBBlock{Kind: "img", DataURI: img.DataURI, Alt: alt}, true
}

func stripHTMLToReadableText(raw string) string {
	s := htmlScriptStyleRe.ReplaceAllString(raw, "")
	s = htmlBlockEndRe.ReplaceAllString(s, "\n")
	s = htmlAnyTagRe.ReplaceAllString(s, "")
	s = unescapeXMLText(s)
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	var out []string
	for _, ln := range lines {
		t := strings.TrimSpace(ln)
		if t != "" {
			out = append(out, t)
		}
	}
	return strings.Join(out, "\n\n")
}

// ---- Lector de cómics .cbz y .cbr (H9-05) ----

type ComicBook struct {
	RelPath   string   `json:"relPath"`
	Title     string   `json:"title"`
	Format    string   `json:"format,omitempty"` // "cbz" | "cbr"
	PageCount int      `json:"pageCount"`
	Pages     []string `json:"pages"`
}

func isComicImageExt(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	return ext == ".jpg" || ext == ".jpeg" || ext == ".png" || ext == ".webp" || ext == ".gif"
}

func comicImageMIME(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	default:
		return "image/jpeg"
	}
}

func isZipFileMagic(absPath string) bool {
	f, err := openFileReadOnly(absPath)
	if err != nil {
		return false
	}
	defer f.Close()
	var head [4]byte
	n, _ := f.Read(head[:])
	return n >= 4 && head[0] == 'P' && head[1] == 'K' && head[2] == 0x03 && head[3] == 0x04
}

// ListComic lista las páginas de imagen ordenadas de un cómic .cbz (ZIP en Go puro)
// o .cbr (ZIP renombrado o RAR vía bsdtar/unrar/7z del sistema) (H9-05).
func (s *Store) ListComic(relPath string) (ComicBook, error) {
	abs, cleanRel, err := s.Resolve(relPath)
	if err != nil {
		return ComicBook{}, err
	}
	isCBR := strings.EqualFold(path.Ext(cleanRel), ".cbr")
	if !isCBR || isZipFileMagic(abs) {
		return listZipComic(abs, cleanRel, isCBR)
	}
	return listRARComic(abs, cleanRel)
}

func listZipComic(abs, cleanRel string, isCBR bool) (ComicBook, error) {
	zr, err := zip.OpenReader(abs)
	if err != nil {
		return ComicBook{}, fmt.Errorf("CBZ inválido: %w", err)
	}
	defer zr.Close()

	var pages []string
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if safe, _ := validateArchiveEntryName(f.Name, int64(f.UncompressedSize64), int64(f.CompressedSize64), 16<<20); !safe {
			continue
		}
		if isComicImageExt(f.Name) {
			pages = append(pages, f.Name)
			if len(pages) >= maxCBZPages {
				break
			}
		}
	}
	sort.Strings(pages)
	format := "cbz"
	if isCBR {
		format = "cbr"
	}
	return ComicBook{
		RelPath:   cleanRel,
		Title:     strings.TrimSuffix(path.Base(cleanRel), path.Ext(cleanRel)),
		Format:    format,
		PageCount: len(pages),
		Pages:     pages,
	}, nil
}

// ReadComicPage devuelve los bytes y MIME de una página individual del .cbz o .cbr.
func (s *Store) ReadComicPage(relPath string, pageIdx int) ([]byte, string, error) {
	abs, cleanRel, err := s.Resolve(relPath)
	if err != nil {
		return nil, "", err
	}
	book, err := s.ListComic(relPath)
	if err != nil {
		return nil, "", err
	}
	if pageIdx < 0 || pageIdx >= len(book.Pages) {
		return nil, "", ErrNotFound
	}
	target := book.Pages[pageIdx]
	isCBR := strings.EqualFold(path.Ext(cleanRel), ".cbr")
	if !isCBR || isZipFileMagic(abs) {
		zr, err := zip.OpenReader(abs)
		if err != nil {
			return nil, "", err
		}
		defer zr.Close()
		for _, f := range zr.File {
			if f.Name == target {
				data, err := readZipFileBytes(f, 16<<20)
				if err != nil {
					return nil, "", err
				}
				return data, comicImageMIME(f.Name), nil
			}
		}
		return nil, "", ErrNotFound
	}
	return readRARComicPage(abs, target)
}

func findRARExtractor() (tool string, kind string) {
	for _, cand := range []struct{ bin, kind string }{
		{"bsdtar", "tar"},
		{"tar", "tar"},
		{"unrar", "unrar"},
		{"7z", "7z"},
	} {
		if p, err := exec.LookPath(cand.bin); err == nil {
			return p, cand.kind
		}
	}
	return "", ""
}

func listRARComic(abs, cleanRel string) (ComicBook, error) {
	bin, kind := findRARExtractor()
	if bin == "" {
		return ComicBook{}, errors.New("este archivo .cbr usa compresión RAR propietaria y este dispositivo no incluye un extractor RAR (en PC Windows/macOS funciona con bsdtar/unrar/7z; en Android podés convertirlo a .cbz)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var args []string
	switch kind {
	case "tar":
		args = []string{"-tf", abs}
	case "unrar":
		args = []string{"lb", abs}
	case "7z":
		args = []string{"l", "-ba", "-slt", abs}
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	hideCmdWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ComicBook{}, fmt.Errorf("no se pudo leer el cómic .cbr RAR (%s): %w", kind, err)
	}
	var pages []string
	for _, rawLine := range strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
		ln := strings.TrimSpace(rawLine)
		if kind == "7z" {
			if !strings.HasPrefix(ln, "Path = ") {
				continue
			}
			ln = strings.TrimSpace(strings.TrimPrefix(ln, "Path = "))
		}
		if ln == "" || strings.HasSuffix(ln, "/") || strings.Contains(ln, "..") || strings.HasPrefix(ln, "/") || strings.HasPrefix(ln, `\`) {
			continue
		}
		if isComicImageExt(ln) {
			pages = append(pages, ln)
			if len(pages) >= maxCBZPages {
				break
			}
		}
	}
	sort.Strings(pages)
	return ComicBook{
		RelPath:   cleanRel,
		Title:     strings.TrimSuffix(path.Base(cleanRel), path.Ext(cleanRel)),
		Format:    "cbr",
		PageCount: len(pages),
		Pages:     pages,
	}, nil
}

func readRARComicPage(abs, entryName string) ([]byte, string, error) {
	if strings.Contains(entryName, "..") || strings.HasPrefix(entryName, "/") || strings.HasPrefix(entryName, `\`) {
		return nil, "", ErrOutsideRoot
	}
	bin, kind := findRARExtractor()
	if bin == "" {
		return nil, "", errors.New("extractor RAR no disponible en este dispositivo")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var args []string
	switch kind {
	case "tar":
		args = []string{"-xOf", abs, entryName}
	case "unrar":
		args = []string{"p", "-inul", abs, entryName}
	case "7z":
		args = []string{"e", "-so", abs, entryName}
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	hideCmdWindow(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, "", err
	}
	if err := cmd.Start(); err != nil {
		return nil, "", err
	}
	data, readErr := io.ReadAll(io.LimitReader(stdout, 16<<20))
	waitErr := cmd.Wait()
	if readErr != nil {
		return nil, "", readErr
	}
	if waitErr != nil && len(data) == 0 {
		return nil, "", fmt.Errorf("no se pudo extraer la página del .cbr: %w", waitErr)
	}
	return data, comicImageMIME(entryName), nil
}
