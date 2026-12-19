package explorer

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"unicode/utf16"
)

// ---- Lectores OpenDocument (.odt, .odp), RTF (.rtf) y binarios legados OLE2 (.pub, .doc, .ppt) ----

type RichDocBlock struct {
	Kind string `json:"kind"` // "h1", "h2", "h3", "p", "li"
	Text string `json:"text"`
}

type RichDocument struct {
	RelPath string         `json:"relPath"`
	Format  string         `json:"format"` // "odt", "rtf", "pub", "doc", "ppt"
	Notice  string         `json:"notice,omitempty"`
	Blocks  []RichDocBlock `json:"blocks"`
	Tables  []DOCXTable    `json:"tables,omitempty"`
	Images  []DOCXImage    `json:"images,omitempty"`
}

// ReadODT lee encabezados, párrafos, tablas e imágenes incrustadas de LibreOffice Writer (.odt).
func (s *Store) ReadODT(relPath string) (RichDocument, error) {
	abs, cleanRel, err := s.Resolve(relPath)
	if err != nil {
		return RichDocument{}, err
	}
	zr, err := zip.OpenReader(abs)
	if err != nil {
		return RichDocument{}, fmt.Errorf("archivo .odt inválido: %w", err)
	}
	defer zr.Close()

	files := indexZipFiles(zr.File)
	cf := files["content.xml"]
	if cf == nil {
		return RichDocument{}, errors.New("falta content.xml dentro del .odt")
	}
	raw, err := readZipFileBytes(cf, 16<<20)
	if err != nil {
		return RichDocument{}, err
	}

	blocks, tables := parseODTContentXML(raw)
	images := extractEmbeddedMedia(zr.File, "Pictures/", 40)
	return RichDocument{
		RelPath: cleanRel,
		Format:  "odt",
		Blocks:  blocks,
		Tables:  tables,
		Images:  images,
	}, nil
}

func parseODTContentXML(raw []byte) ([]RichDocBlock, []DOCXTable) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var blocks []RichDocBlock
	var tables []DOCXTable

	inTable := 0
	var curTable *DOCXTable
	var curRow []string
	var curCell strings.Builder
	inCell := false

	curKind := ""
	var curText strings.Builder
	inList := 0

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "table":
				inTable++
				if inTable == 1 {
					curTable = &DOCXTable{}
				}
			case "table-row":
				if inTable == 1 {
					curRow = nil
				}
			case "table-cell":
				if inTable == 1 {
					inCell = true
					curCell.Reset()
				}
			case "list":
				inList++
			case "h":
				if inTable == 0 {
					lvl := 1
					for _, a := range t.Attr {
						if a.Name.Local == "outline-level" {
							if n, err := strconv.Atoi(a.Value); err == nil && n >= 1 && n <= 3 {
								lvl = n
							}
						}
					}
					curKind = fmt.Sprintf("h%d", lvl)
					curText.Reset()
				}
			case "p":
				if inTable == 0 {
					if inList > 0 {
						curKind = "li"
					} else {
						curKind = "p"
					}
					curText.Reset()
				}
			case "tab":
				if curKind != "" {
					curText.WriteByte('\t')
				}
			case "line-break":
				if curKind != "" {
					curText.WriteByte('\n')
				}
			case "s":
				if curKind != "" {
					curText.WriteByte(' ')
				}
			}
		case xml.CharData:
			if inCell {
				curCell.Write(t)
			} else if curKind != "" {
				curText.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "list":
				if inList > 0 {
					inList--
				}
			case "h", "p":
				if inTable == 0 && curKind != "" {
					txt := strings.TrimSpace(curText.String())
					if txt != "" {
						blocks = append(blocks, RichDocBlock{Kind: curKind, Text: txt})
					}
					curKind = ""
				} else if inCell && curCell.Len() > 0 {
					curCell.WriteByte('\n')
				}
			case "table-cell":
				if inTable == 1 && inCell {
					curRow = append(curRow, strings.TrimSpace(curCell.String()))
					inCell = false
				}
			case "table-row":
				if inTable == 1 && curTable != nil && len(curRow) > 0 {
					curTable.Rows = append(curTable.Rows, curRow)
				}
			case "table":
				if inTable == 1 && curTable != nil && len(curTable.Rows) > 0 {
					tables = append(tables, *curTable)
					curTable = nil
				}
				if inTable > 0 {
					inTable--
				}
			}
		}
	}
	return blocks, tables
}

// ReadODP lee presentaciones de LibreOffice Impress (.odp) en el mismo formato
// de diapositivas que PowerPoint para reutilizar el visor de presentaciones.
func (s *Store) ReadODP(relPath string) (PPTXPresentation, error) {
	abs, cleanRel, err := s.Resolve(relPath)
	if err != nil {
		return PPTXPresentation{}, err
	}
	entry, err := s.Stat(cleanRel)
	if err != nil {
		return PPTXPresentation{}, err
	}
	zr, err := zip.OpenReader(abs)
	if err != nil {
		return PPTXPresentation{}, fmt.Errorf("archivo .odp inválido: %w", err)
	}
	defer zr.Close()

	files := indexZipFiles(zr.File)
	cf := files["content.xml"]
	if cf == nil {
		return PPTXPresentation{}, errors.New("falta content.xml dentro del .odp")
	}
	raw, err := readZipFileBytes(cf, 16<<20)
	if err != nil {
		return PPTXPresentation{}, err
	}

	slides := parseODPContentXML(raw, files)
	if len(slides) == 0 {
		return PPTXPresentation{}, errors.New("el archivo .odp no contiene diapositivas legibles")
	}
	return PPTXPresentation{
		RelPath:     cleanRel,
		Version:     entry.Version,
		AspectRatio: 16.0 / 9.0,
		Slides:      slides,
	}, nil
}

func parseODPContentXML(raw []byte, files map[string]*zip.File) []PPTXSlide {
	// Medidas estándar en cm para Impress 16:9 (28 cm x 15.75 cm)
	const slideW = 28.0
	const slideH = 15.75

	dec := xml.NewDecoder(bytes.NewReader(raw))
	var slides []PPTXSlide
	var curSlide *PPTXSlide
	inFrame := false
	var fx, fy, fw, fh float64
	var frameLines []string
	var curP strings.Builder
	inP := false

	parseLenCm := func(v string) float64 {
		v = strings.TrimSpace(v)
		switch {
		case strings.HasSuffix(v, "cm"):
			n, _ := strconv.ParseFloat(strings.TrimSuffix(v, "cm"), 64)
			return n
		case strings.HasSuffix(v, "mm"):
			n, _ := strconv.ParseFloat(strings.TrimSuffix(v, "mm"), 64)
			return n / 10.0
		case strings.HasSuffix(v, "in"):
			n, _ := strconv.ParseFloat(strings.TrimSuffix(v, "in"), 64)
			return n * 2.54
		case strings.HasSuffix(v, "pt"):
			n, _ := strconv.ParseFloat(strings.TrimSuffix(v, "pt"), 64)
			return n * 2.54 / 72.0
		default:
			n, _ := strconv.ParseFloat(v, 64)
			return n
		}
	}

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "page":
				curSlide = &PPTXSlide{
					Index:      len(slides),
					TargetPath: fmt.Sprintf("slide-%d", len(slides)+1),
					BgColorHex: "#FFFFFF",
				}
			case "frame":
				if curSlide != nil {
					inFrame = true
					fx, fy, fw, fh = 0, 0, 0, 0
					frameLines = nil
					for _, a := range t.Attr {
						switch a.Name.Local {
						case "x":
							fx = parseLenCm(a.Value)
						case "y":
							fy = parseLenCm(a.Value)
						case "width":
							fw = parseLenCm(a.Value)
						case "height":
							fh = parseLenCm(a.Value)
						}
					}
				}
			case "image":
				if curSlide != nil && inFrame {
					for _, a := range t.Attr {
						if a.Name.Local == "href" {
							cleanHref := strings.TrimPrefix(path.Clean("/"+a.Value), "/")
							if mf := files[cleanHref]; mf != nil {
								if img, ok := zipFileToDataURI(mf); ok {
									curSlide.PlacedImages = append(curSlide.PlacedImages, PPTXPlacedImage{
										Name:     img.Name,
										Mime:     img.Mime,
										DataURI:  img.DataURI,
										XPercent: clampPercent(fx / slideW * 100),
										YPercent: clampPercent(fy / slideH * 100),
										WPercent: clampPercent(fw / slideW * 100),
										HPercent: clampPercent(fh / slideH * 100),
									})
								}
							}
						}
					}
				}
			case "p":
				if inFrame {
					inP = true
					curP.Reset()
				}
			}
		case xml.CharData:
			if inFrame && inP {
				curP.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "p":
				if inFrame && inP {
					txt := strings.TrimSpace(curP.String())
					if txt != "" {
						frameLines = append(frameLines, txt)
					}
					inP = false
				}
			case "frame":
				if curSlide != nil && inFrame {
					if len(frameLines) > 0 {
						curSlide.Boxes = append(curSlide.Boxes, PPTXTextBox{
							Index:    len(curSlide.Boxes),
							Text:     strings.Join(frameLines, "\n"),
							XPercent: clampPercent(fx / slideW * 100),
							YPercent: clampPercent(fy / slideH * 100),
							WPercent: clampPercent(fw / slideW * 100),
							HPercent: clampPercent(fh / slideH * 100),
							FontPt:   18,
						})
					}
					inFrame = false
				}
			case "page":
				if curSlide != nil {
					slides = append(slides, *curSlide)
					curSlide = nil
				}
			}
		}
	}
	return slides
}

// ReadRTF convierte un archivo Rich Text Format (.rtf) a párrafos legibles con
// decodificación de escapes Unicode (\uN) y Windows-1252 (\'hh), puro Go stdlib.
func (s *Store) ReadRTF(relPath string) (RichDocument, error) {
	abs, cleanRel, err := s.Resolve(relPath)
	if err != nil {
		return RichDocument{}, err
	}
	f, err := openFileReadOnly(abs)
	if err != nil {
		return RichDocument{}, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 16<<20))
	if err != nil {
		return RichDocument{}, err
	}
	trimmed := bytes.TrimSpace(raw)
	if !bytes.HasPrefix(trimmed, []byte(`{\rtf`)) {
		return RichDocument{}, errors.New("archivo .rtf inválido: falta encabezado {\\rtf")
	}
	text := parseRTFToPlainText(string(raw))
	var blocks []RichDocBlock
	for _, para := range strings.Split(text, "\n") {
		p := strings.TrimSpace(para)
		if p != "" {
			blocks = append(blocks, RichDocBlock{Kind: "p", Text: p})
		}
	}
	return RichDocument{
		RelPath: cleanRel,
		Format:  "rtf",
		Blocks:  blocks,
	}, nil
}

func parseRTFToPlainText(src string) string {
	skipGroups := map[string]bool{
		"fonttbl": true, "colortbl": true, "stylesheet": true, "info": true,
		"pict": true, "object": true, "header": true, "footer": true,
		"headerl": true, "headerr": true, "footerl": true, "footerr": true,
		"listtable": true, "listoverridetable": true, "themedata": true,
		"colorschememapping": true, "datastore": true, "latentstyles": true,
	}
	type frame struct {
		uc   int
		skip bool
	}
	stack := []frame{{uc: 1, skip: false}}
	var out strings.Builder
	n := len(src)
	i := 0
	for i < n {
		cur := &stack[len(stack)-1]
		ch := src[i]
		switch ch {
		case '{':
			stack = append(stack, frame{uc: cur.uc, skip: cur.skip})
			i++
		case '}':
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
			i++
		case '\r', '\n':
			i++
		case '\\':
			i++
			if i >= n {
				break
			}
			c := src[i]
			if c == '\\' || c == '{' || c == '}' {
				if !cur.skip {
					out.WriteByte(c)
				}
				i++
			} else if c == '~' {
				if !cur.skip {
					out.WriteByte(' ')
				}
				i++
			} else if c == '-' || c == '_' {
				if !cur.skip {
					out.WriteByte('-')
				}
				i++
			} else if c == '*' {
				cur.skip = true
				i++
			} else if c == '\'' && i+2 < n {
				hexStr := src[i+1 : i+3]
				if b, err := strconv.ParseUint(hexStr, 16, 8); err == nil && !cur.skip {
					out.WriteRune(win1252ToRune(byte(b)))
				}
				i += 3
			} else if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
				start := i
				for i < n && ((src[i] >= 'a' && src[i] <= 'z') || (src[i] >= 'A' && src[i] <= 'Z')) {
					i++
				}
				word := src[start:i]
				hasParam := false
				neg := false
				param := 0
				if i < n && src[i] == '-' {
					neg = true
					i++
				}
				pStart := i
				for i < n && src[i] >= '0' && src[i] <= '9' {
					hasParam = true
					i++
				}
				if hasParam {
					param, _ = strconv.Atoi(src[pStart:i])
					if neg {
						param = -param
					}
				}
				if i < n && src[i] == ' ' {
					i++
				}
				if skipGroups[word] {
					cur.skip = true
				} else if !cur.skip {
					switch word {
					case "par", "line":
						out.WriteByte('\n')
					case "tab":
						out.WriteByte('\t')
					case "uc":
						if hasParam && param >= 0 {
							cur.uc = param
						}
					case "u":
						if hasParam {
							code := param
							if code < 0 {
								code += 65536
							}
							out.WriteRune(rune(code))
							// Saltar uc caracteres de respaldo tras \uN
							for k := 0; k < cur.uc && i < n; k++ {
								if src[i] == '\\' && i+3 < n && src[i+1] == '\'' {
									i += 4
								} else if src[i] == '{' || src[i] == '}' {
									break
								} else {
									i++
								}
							}
						}
					}
				}
			} else {
				i++
			}
		default:
			if !cur.skip {
				out.WriteByte(ch)
			}
			i++
		}
	}
	return out.String()
}

func win1252ToRune(b byte) rune {
	// Tabla parcial para caracteres frecuentes de Windows-1252 (0x80..0x9F).
	table := map[byte]rune{
		0x80: '€', 0x85: '…', 0x91: '‘', 0x92: '’', 0x93: '“', 0x94: '”', 0x95: '•', 0x96: '–', 0x97: '—',
	}
	if r, ok := table[b]; ok {
		return r
	}
	return rune(b)
}

// ReadLegacyOLE2 realiza una vista previa segura y de mejor esfuerzo de archivos
// binarios legados OLE2 (.pub de Microsoft Publisher, .doc y .ppt clásicos),
// extrayendo texto legible UTF-16LE/ASCII e imágenes JPEG/PNG incrustadas sin
// depender de Office ni LibreOffice.
func (s *Store) ReadLegacyOLE2(relPath string) (RichDocument, error) {
	abs, cleanRel, err := s.Resolve(relPath)
	if err != nil {
		return RichDocument{}, err
	}
	f, err := openFileReadOnly(abs)
	if err != nil {
		return RichDocument{}, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 24<<20))
	if err != nil {
		return RichDocument{}, err
	}

	oleMagic := []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}
	ext := strings.TrimPrefix(strings.ToLower(path.Ext(cleanRel)), ".")
	if ext == "" {
		ext = "ole2"
	}
	if !bytes.HasPrefix(raw, oleMagic) {
		return RichDocument{}, fmt.Errorf("el archivo .%s no tiene firma binaria OLE2 válida", ext)
	}

	images := carveEmbeddedImages(raw, 24)
	lines := extractReadableOLEText(raw, 400)
	var blocks []RichDocBlock
	for _, ln := range lines {
		blocks = append(blocks, RichDocBlock{Kind: "p", Text: ln})
	}
	return RichDocument{
		RelPath: cleanRel,
		Format:  ext,
		Notice:  fmt.Sprintf("Vista previa de texto e imágenes extraídas del formato binario legado (.%s). Para maquetación completa abrí el archivo en Microsoft Office o LibreOffice.", ext),
		Blocks:  blocks,
		Images:  images,
	}, nil
}

func carveEmbeddedImages(raw []byte, maxCount int) []DOCXImage {
	var out []DOCXImage
	pngHead := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}
	pngEnd := []byte{0x00, 0x00, 0x00, 0x00, 'I', 'E', 'N', 'D', 0xAE, 0x42, 0x60, 0x82}
	jpgHead := []byte{0xFF, 0xD8, 0xFF}
	jpgEnd := []byte{0xFF, 0xD9}

	// Extraer PNGs embebidos.
	pos := 0
	for len(out) < maxCount && pos < len(raw) {
		idx := bytes.Index(raw[pos:], pngHead)
		if idx < 0 {
			break
		}
		start := pos + idx
		endIdx := bytes.Index(raw[start+8:], pngEnd)
		if endIdx < 0 {
			break
		}
		end := start + 8 + endIdx + len(pngEnd)
		if sz := end - start; sz >= 256 && sz <= 4<<20 {
			out = append(out, DOCXImage{
				Name:    fmt.Sprintf("imagen-%d.png", len(out)+1),
				Mime:    "image/png",
				DataURI: "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw[start:end]),
			})
		}
		pos = end
	}

	// Extraer JPEGs embebidos.
	pos = 0
	for len(out) < maxCount && pos < len(raw) {
		idx := bytes.Index(raw[pos:], jpgHead)
		if idx < 0 {
			break
		}
		start := pos + idx
		if start+4 >= len(raw) || (raw[start+3] != 0xE0 && raw[start+3] != 0xE1 && raw[start+3] != 0xDB && raw[start+3] != 0xEE) {
			pos = start + 3
			continue
		}
		searchLimit := start + (4 << 20)
		if searchLimit > len(raw) {
			searchLimit = len(raw)
		}
		endIdx := bytes.Index(raw[start+4:searchLimit], jpgEnd)
		if endIdx < 0 {
			pos = start + 3
			continue
		}
		end := start + 4 + endIdx + len(jpgEnd)
		if sz := end - start; sz >= 1024 && sz <= 4<<20 {
			out = append(out, DOCXImage{
				Name:    fmt.Sprintf("imagen-%d.jpg", len(out)+1),
				Mime:    "image/jpeg",
				DataURI: "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(raw[start:end]),
			})
		}
		pos = end
	}
	return out
}

func extractReadableOLEText(raw []byte, maxLines int) []string {
	var lines []string
	seen := map[string]bool{}
	noisePrefix := []string{
		"Root Entry", "WordDocument", "CompObj", "SummaryInformation", "DocumentSummaryInformation",
		"1Table", "0Table", "Quill", "Escher", "CONTENTS", "PowerPoint Document", "Current User",
		"Microsoft ", "Times New Roman", "Calibri", "Arial", "Cambria", "Normal", "Default Paragraph",
	}
	isNoise := func(s string) bool {
		for _, np := range noisePrefix {
			if strings.EqualFold(s, np) || strings.HasPrefix(s, np+"\x00") {
				return true
			}
		}
		letters := 0
		for _, r := range s {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= 0xC0 && r <= 0x024F) {
				letters++
			}
		}
		return letters < 4 || float64(letters)/float64(len([]rune(s))) < 0.45
	}
	addLine := func(s string) {
		if len(lines) >= maxLines {
			return
		}
		t := strings.Join(strings.Fields(s), " ")
		if len([]rune(t)) < 6 || isNoise(t) || seen[t] {
			return
		}
		seen[t] = true
		lines = append(lines, t)
	}

	// 1. Escaneo UTF-16LE (Publisher Quill, Word 97-2003, PowerPoint 97-2003).
	var u16 []uint16
	flushU16 := func() {
		if len(u16) >= 6 {
			s := string(utf16.Decode(u16))
			for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == '\r' || r == '\n' || r == '\v' }) {
				addLine(part)
			}
		}
		u16 = u16[:0]
	}
	for i := 0; i+1 < len(raw) && len(lines) < maxLines; i += 2 {
		v := uint16(raw[i]) | (uint16(raw[i+1]) << 8)
		if (v >= 0x20 && v <= 0x7E) || (v >= 0xA0 && v <= 0x024F) || v == '\r' || v == '\n' || v == '\t' {
			u16 = append(u16, v)
		} else {
			flushU16()
		}
	}
	flushU16()

	// 2. Fallback Latin/ASCII si UTF-16LE no devolvió suficiente texto.
	if len(lines) < 5 {
		var ascii bytes.Buffer
		flushASCII := func() {
			if ascii.Len() >= 8 {
				for _, part := range strings.FieldsFunc(ascii.String(), func(r rune) bool { return r == '\r' || r == '\n' }) {
					addLine(part)
				}
			}
			ascii.Reset()
		}
		for _, b := range raw {
			if len(lines) >= maxLines {
				break
			}
			if (b >= 0x20 && b <= 0x7E) || b == '\r' || b == '\n' || b == '\t' {
				ascii.WriteByte(b)
			} else {
				flushASCII()
			}
		}
		flushASCII()
	}
	return lines
}
