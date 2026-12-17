package explorer

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strings"
)

// ---- Lector EPUB puro Go stdlib (H9-05) ----

type EPUBChapter struct {
	Index int    `json:"index"`
	Title string `json:"title"`
	Href  string `json:"href"`
	Text  string `json:"text"`
}

type EPUBBook struct {
	RelPath  string        `json:"relPath"`
	Title    string        `json:"title"`
	Author   string        `json:"author,omitempty"`
	Chapters []EPUBChapter `json:"chapters"`
}

var (
	htmlScriptStyleRe = regexp.MustCompile(`(?is)<(script|style)\b[^>]*>.*?</(script|style)>`)
	htmlBlockEndRe    = regexp.MustCompile(`(?i)</(p|div|h1|h2|h3|h4|h5|h6|li|br|tr)>`)
	htmlAnyTagRe      = regexp.MustCompile(`(?s)<[^>]+>`)
	htmlTitleTagRe    = regexp.MustCompile(`(?is)<(?:title|h1|h2)\b[^>]*>(.*?)</(?:title|h1|h2)>`)
)

const (
	maxEPUBChapters   = 500
	maxEPUBTotalBytes = 32 << 20 // 32 MiB total de capítulos leídos
	maxCBZPages       = 2000
)

// ReadEPUB extrae metadatos y capítulos legibles en texto seguro de un .epub (H9-05).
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
	title, author, spineHrefs := parseEPUBOpf(opfRaw, path.Dir(opfPath))
	if title == "" {
		title = strings.TrimSuffix(path.Base(cleanRel), path.Ext(cleanRel))
	}

	book := EPUBBook{RelPath: cleanRel, Title: title, Author: author}
	var totalBytes int64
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
		book.Chapters = append(book.Chapters, EPUBChapter{
			Index: len(book.Chapters),
			Title: chTitle,
			Href:  href,
			Text:  clean,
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

func parseEPUBOpf(raw []byte, opfDir string) (title, author string, spine []string) {
	manifest := map[string]string{}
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
			if tag == "item" {
				var id, href string
				for _, a := range t.Attr {
					if a.Name.Local == "id" {
						id = a.Value
					} else if a.Name.Local == "href" {
						href = a.Value
					}
				}
				if id != "" && href != "" {
					full := href
					if opfDir != "" && opfDir != "." {
						full = path.Clean(opfDir + "/" + href)
					}
					manifest[id] = strings.TrimPrefix(full, "/")
				}
			} else if tag == "itemref" {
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
	return title, author, spine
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

// ---- Lector de cómics .cbz (H9-05) ----

type ComicBook struct {
	RelPath   string   `json:"relPath"`
	Title     string   `json:"title"`
	PageCount int      `json:"pageCount"`
	Pages     []string `json:"pages"`
}

// ListComic lista las páginas de imagen ordenadas de un cómic .cbz (H9-05).
func (s *Store) ListComic(relPath string) (ComicBook, error) {
	abs, cleanRel, err := s.Resolve(relPath)
	if err != nil {
		return ComicBook{}, err
	}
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
		ext := strings.ToLower(path.Ext(f.Name))
		if ext == ".jpg" || ext == ".jpeg" || ext == ".png" || ext == ".webp" || ext == ".gif" {
			pages = append(pages, f.Name)
			if len(pages) >= maxCBZPages {
				break
			}
		}
	}
	sort.Strings(pages)
	return ComicBook{
		RelPath:   cleanRel,
		Title:     strings.TrimSuffix(path.Base(cleanRel), path.Ext(cleanRel)),
		PageCount: len(pages),
		Pages:     pages,
	}, nil
}

// ReadComicPage devuelve los bytes y MIME de una página individual del .cbz.
func (s *Store) ReadComicPage(relPath string, pageIdx int) ([]byte, string, error) {
	abs, _, err := s.Resolve(relPath)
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
			ext := strings.ToLower(path.Ext(f.Name))
			mimeType := "image/jpeg"
			switch ext {
			case ".png":
				mimeType = "image/png"
			case ".webp":
				mimeType = "image/webp"
			case ".gif":
				mimeType = "image/gif"
			}
			return data, mimeType, nil
		}
	}
	return nil, "", ErrNotFound
}
