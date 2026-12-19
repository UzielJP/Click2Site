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
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// ---- Excel (.xlsx) ----

// ErrFormulaProtected impide sobrescribir silenciosamente una celda Excel con fórmula.
var ErrFormulaProtected = errors.New("explorer: la celda contiene una fórmula protegida (Excel no recalcula fórmulas y las fórmulas originales se conservan intactas)")

type XLSXCell struct {
	Ref        string `json:"ref"`
	Value      string `json:"value"`
	Type       string `json:"type"` // s, n, b, inlineStr, str
	HasFormula bool   `json:"hasFormula,omitempty"`
	Formula    string `json:"formula,omitempty"`
}

type XLSXSheet struct {
	Index      int          `json:"index"`
	Name       string       `json:"name"`
	TargetPath string       `json:"targetPath"`
	Rows       [][]XLSXCell `json:"rows"`
	HasFormula bool         `json:"hasFormula,omitempty"`
}

type XLSXWorkbook struct {
	RelPath     string      `json:"relPath"`
	Version     string      `json:"version"`
	Sheets      []XLSXSheet `json:"sheets"`
	HasFormulas bool        `json:"hasFormulas,omitempty"`
	FormulaNote string      `json:"formulaNote,omitempty"`
}

type XLSXCellEdit struct {
	SheetIndex int    `json:"sheetIndex"`
	CellRef    string `json:"cellRef"` // ej. "B2"
	Value      string `json:"value"`
}

// ReadXLSX lee hojas, celdas y fórmulas de un .xlsx usando únicamente Go stdlib (H5-01).
func (s *Store) ReadXLSX(relPath string) (XLSXWorkbook, error) {
	abs, cleanRel, err := s.Resolve(relPath)
	if err != nil {
		return XLSXWorkbook{}, err
	}
	entry, err := s.Stat(cleanRel)
	if err != nil {
		return XLSXWorkbook{}, err
	}
	zr, err := zip.OpenReader(abs)
	if err != nil {
		return XLSXWorkbook{}, fmt.Errorf("archivo .xlsx inválido: %w", err)
	}
	defer zr.Close()

	files := indexZipFiles(zr.File)
	sharedStrings := parseXLSXSharedStrings(files["xl/sharedStrings.xml"])
	sheetDefs, err := parseXLSXWorkbookSheets(files)
	if err != nil {
		return XLSXWorkbook{}, err
	}

	wb := XLSXWorkbook{
		RelPath: cleanRel,
		Version: entry.Version,
		Sheets:  make([]XLSXSheet, 0, len(sheetDefs)),
	}
	for idx, def := range sheetDefs {
		zf := files[def.target]
		if zf == nil {
			continue
		}
		raw, err := readZipFileBytes(zf, 16<<20)
		if err != nil {
			return XLSXWorkbook{}, err
		}
		rows, hasF, err := parseXLSXSheetXML(raw, sharedStrings)
		if err != nil {
			return XLSXWorkbook{}, err
		}
		if hasF {
			wb.HasFormulas = true
		}
		wb.Sheets = append(wb.Sheets, XLSXSheet{
			Index:      idx,
			Name:       def.name,
			TargetPath: def.target,
			Rows:       rows,
			HasFormula: hasF,
		})
	}
	if wb.HasFormulas {
		wb.FormulaNote = "Excel no recalcula fórmulas: se muestran los valores cacheados y las fórmulas originales se conservan intactas al guardar."
	}
	return wb, nil
}

// EditXLSXCells modifica únicamente las celdas indicadas dentro del XML de la hoja
// y copia el resto del ZIP (estilos, gráficos, imágenes, temas) tal como estaba (H5-02, Guía G).
func (s *Store) EditXLSXCells(relPath string, edits []XLSXCellEdit, expectedVersion, author string) (SaveResult, error) {
	if len(edits) == 0 {
		return SaveResult{}, errors.New("no hay cambios de celdas para guardar")
	}
	abs, cleanRel, err := s.Resolve(relPath)
	if err != nil {
		return SaveResult{}, err
	}
	origBytes, err := readFileAll(abs)
	if err != nil {
		return SaveResult{}, err
	}
	zr, err := zip.NewReader(bytes.NewReader(origBytes), int64(len(origBytes)))
	if err != nil {
		return SaveResult{}, fmt.Errorf(".xlsx inválido: %w", err)
	}
	files := indexZipFiles(zr.File)
	sheetDefs, err := parseXLSXWorkbookSheets(files)
	if err != nil {
		return SaveResult{}, err
	}

	editsByTarget := map[string]map[string]string{}
	for _, ed := range edits {
		if ed.SheetIndex < 0 || ed.SheetIndex >= len(sheetDefs) {
			return SaveResult{}, fmt.Errorf("índice de hoja fuera de rango: %d", ed.SheetIndex)
		}
		ref := strings.ToUpper(strings.TrimSpace(ed.CellRef))
		if !validCellRefRe.MatchString(ref) {
			return SaveResult{}, fmt.Errorf("referencia de celda inválida: %q", ed.CellRef)
		}
		target := sheetDefs[ed.SheetIndex].target
		if editsByTarget[target] == nil {
			editsByTarget[target] = map[string]string{}
		}
		editsByTarget[target][ref] = ed.Value
	}

	replacements := map[string][]byte{}
	for target, cellMap := range editsByTarget {
		zf := files[target]
		if zf == nil {
			return SaveResult{}, fmt.Errorf("hoja no encontrada en el archivo: %s", target)
		}
		raw, err := readZipFileBytes(zf, 16<<20)
		if err != nil {
			return SaveResult{}, err
		}
		patched, err := patchXLSXSheetXML(raw, cellMap)
		if err != nil {
			return SaveResult{}, err
		}
		replacements[target] = patched
	}

	outBytes, err := rebuildZipWithReplacements(zr.File, replacements)
	if err != nil {
		return SaveResult{}, err
	}
	return s.SaveFile(cleanRel, outBytes, SaveOptions{
		ExpectedVersion: expectedVersion,
		Author:          author,
		Note:            fmt.Sprintf("edición de %d celda(s) en .xlsx", len(edits)),
		Validator:       validateOOXMLZip,
	})
}

type sheetDef struct {
	name   string
	target string
}

func parseXLSXWorkbookSheets(files map[string]*zip.File) ([]sheetDef, error) {
	wbFile := files["xl/workbook.xml"]
	if wbFile == nil {
		return nil, errors.New("falta xl/workbook.xml")
	}
	wbRaw, err := readZipFileBytes(wbFile, 4<<20)
	if err != nil {
		return nil, err
	}
	rels := parseOOXMLRels(files["xl/_rels/workbook.xml.rels"], "xl")

	dec := xml.NewDecoder(bytes.NewReader(wbRaw))
	var defs []sheetDef
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "sheet" {
			var name, rid string
			for _, a := range se.Attr {
				switch a.Name.Local {
				case "name":
					name = a.Value
				case "id":
					rid = a.Value
				}
			}
			target := rels[rid]
			if target == "" {
				target = fmt.Sprintf("xl/worksheets/sheet%d.xml", len(defs)+1)
			}
			defs = append(defs, sheetDef{name: name, target: target})
		}
	}
	return defs, nil
}

func parseXLSXSharedStrings(zf *zip.File) []string {
	if zf == nil {
		return nil
	}
	raw, err := readZipFileBytes(zf, 16<<20)
	if err != nil {
		return nil
	}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var out []string
	inSI := false
	inT := false
	var cur strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "si" {
				inSI = true
				cur.Reset()
			} else if inSI && t.Name.Local == "t" {
				inT = true
			}
		case xml.EndElement:
			if t.Name.Local == "t" {
				inT = false
			} else if t.Name.Local == "si" {
				out = append(out, cur.String())
				inSI = false
			}
		case xml.CharData:
			if inSI && inT {
				cur.Write(t)
			}
		}
	}
	return out
}

func parseXLSXSheetXML(raw []byte, sharedStrings []string) ([][]XLSXCell, bool, error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var rows [][]XLSXCell
	var curRow []XLSXCell
	var curCell *XLSXCell
	var tag string
	hasAnyFormula := false
	var buf strings.Builder

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, false, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				curRow = nil
			case "c":
				c := XLSXCell{Type: "n"}
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "r":
						c.Ref = a.Value
					case "t":
						c.Type = a.Value
					}
				}
				curCell = &c
			case "v", "t", "f":
				if curCell != nil {
					tag = t.Name.Local
					buf.Reset()
				}
			}
		case xml.CharData:
			if curCell != nil && tag != "" {
				buf.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "v":
				if curCell != nil {
					val := buf.String()
					if curCell.Type == "s" {
						if idx, err := strconv.Atoi(strings.TrimSpace(val)); err == nil && idx >= 0 && idx < len(sharedStrings) {
							curCell.Value = sharedStrings[idx]
						} else {
							curCell.Value = val
						}
					} else {
						curCell.Value = val
					}
					tag = ""
				}
			case "t":
				if curCell != nil && curCell.Type == "inlineStr" {
					curCell.Value += buf.String()
					tag = ""
				}
			case "f":
				if curCell != nil {
					curCell.HasFormula = true
					curCell.Formula = buf.String()
					hasAnyFormula = true
					tag = ""
				}
			case "c":
				if curCell != nil {
					curRow = append(curRow, *curCell)
					curCell = nil
				}
			case "row":
				if len(curRow) > 0 {
					rows = append(rows, curRow)
				}
			}
		}
	}
	return rows, hasAnyFormula, nil
}

var validCellRefRe = regexp.MustCompile(`^[A-Z]{1,3}[1-9][0-9]{0,6}$`)

// patchXLSXSheetXML reemplaza quirúrgicamente el contenido de las celdas editadas
// conservando el atributo s="..." (estilo) y el resto del XML intacto.
func patchXLSXSheetXML(raw []byte, edits map[string]string) ([]byte, error) {
	xmlStr := string(raw)
	for ref, newVal := range edits {
		// Buscar <c ... r="REF" ...>...</c> o autocerrada <c ... r="REF" .../>
		pat := regexp.MustCompile(`(?s)<c\b([^>]*\br="` + regexp.QuoteMeta(ref) + `"[^>]*)>(.*?)</c>|<c\b([^>]*\br="` + regexp.QuoteMeta(ref) + `"[^>]*)/>`)
		loc := pat.FindStringSubmatchIndex(xmlStr)
		if loc == nil {
			// Si la celda no existía aún en la hoja, avisar o omitir sin corromper.
			continue
		}
		if loc[4] >= 0 && loc[5] >= 0 {
			inner := xmlStr[loc[4]:loc[5]]
			if strings.Contains(inner, "<f>") || strings.Contains(inner, "<f ") || strings.Contains(inner, "<f/") {
				return nil, fmt.Errorf("%w (%s)", ErrFormulaProtected, ref)
			}
		}
		attrs := ""
		if loc[2] >= 0 {
			attrs = xmlStr[loc[2]:loc[3]]
		} else if loc[6] >= 0 {
			attrs = xmlStr[loc[6]:loc[7]]
		}
		// Eliminar atributo t="..." previo para escribir el tipo exacto (n o inlineStr).
		cleanAttrs := regexp.MustCompile(`\s+t="[^"]*"`).ReplaceAllString(attrs, "")
		var replacement string
		if _, err := strconv.ParseFloat(strings.TrimSpace(newVal), 64); err == nil && strings.TrimSpace(newVal) != "" {
			replacement = fmt.Sprintf(`<c%s><v>%s</v></c>`, cleanAttrs, escapeXMLText(strings.TrimSpace(newVal)))
		} else {
			replacement = fmt.Sprintf(`<c%s t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, cleanAttrs, escapeXMLText(newVal))
		}
		xmlStr = xmlStr[:loc[0]] + replacement + xmlStr[loc[1]:]
	}
	// Verificar que el XML resultante sigue siendo bien formado.
	dec := xml.NewDecoder(strings.NewReader(xmlStr))
	for {
		if _, err := dec.Token(); err != nil {
			if err == io.EOF {
				break
			}
			return nil, fmt.Errorf("XML resultante inválido en hoja xlsx: %w", err)
		}
	}
	return []byte(xmlStr), nil
}

// ---- Word (.docx) ----

type DOCXParagraph struct {
	Index int    `json:"index"`
	Text  string `json:"text"`
	Style string `json:"style,omitempty"`
}

type DOCXTable struct {
	Rows [][]string `json:"rows"`
}

type DOCXImage struct {
	Name    string `json:"name"`
	Mime    string `json:"mime"`
	DataURI string `json:"dataUri"`
}

type DOCXDocument struct {
	RelPath    string          `json:"relPath"`
	Version    string          `json:"version"`
	Paragraphs []DOCXParagraph `json:"paragraphs"`
	Tables     []DOCXTable     `json:"tables,omitempty"`
	Images     []DOCXImage     `json:"images,omitempty"`
}

type DOCXParagraphEdit struct {
	Index int    `json:"index"`
	Text  string `json:"text"`
}

// ReadDOCX lee párrafos, tablas e imágenes incrustadas de un .docx con stdlib (H5-03).
func (s *Store) ReadDOCX(relPath string) (DOCXDocument, error) {
	abs, cleanRel, err := s.Resolve(relPath)
	if err != nil {
		return DOCXDocument{}, err
	}
	entry, err := s.Stat(cleanRel)
	if err != nil {
		return DOCXDocument{}, err
	}
	zr, err := zip.OpenReader(abs)
	if err != nil {
		return DOCXDocument{}, fmt.Errorf("archivo .docx inválido: %w", err)
	}
	defer zr.Close()

	files := indexZipFiles(zr.File)
	docFile := files["word/document.xml"]
	if docFile == nil {
		return DOCXDocument{}, errors.New("falta word/document.xml")
	}
	raw, err := readZipFileBytes(docFile, 16<<20)
	if err != nil {
		return DOCXDocument{}, err
	}

	paragraphs, tables, err := parseDOCXDocumentXML(raw)
	if err != nil {
		return DOCXDocument{}, err
	}
	images := extractEmbeddedMedia(zr.File, "word/media/", 24)
	return DOCXDocument{
		RelPath:    cleanRel,
		Version:    entry.Version,
		Paragraphs: paragraphs,
		Tables:     tables,
		Images:     images,
	}, nil
}

// EditDOCXParagraphs actualiza solo el texto de los párrafos editados en
// word/document.xml preservando estilos, tablas e imágenes intactos (H5-04, Guía G).
func (s *Store) EditDOCXParagraphs(relPath string, edits []DOCXParagraphEdit, expectedVersion, author string) (SaveResult, error) {
	if len(edits) == 0 {
		return SaveResult{}, errors.New("no hay cambios de párrafos para guardar")
	}
	abs, cleanRel, err := s.Resolve(relPath)
	if err != nil {
		return SaveResult{}, err
	}
	origBytes, err := readFileAll(abs)
	if err != nil {
		return SaveResult{}, err
	}
	zr, err := zip.NewReader(bytes.NewReader(origBytes), int64(len(origBytes)))
	if err != nil {
		return SaveResult{}, fmt.Errorf(".docx inválido: %w", err)
	}
	files := indexZipFiles(zr.File)
	docFile := files["word/document.xml"]
	if docFile == nil {
		return SaveResult{}, errors.New("falta word/document.xml")
	}
	raw, err := readZipFileBytes(docFile, 16<<20)
	if err != nil {
		return SaveResult{}, err
	}

	editMap := map[int]string{}
	for _, ed := range edits {
		editMap[ed.Index] = ed.Text
	}
	patched, err := patchDOCXParagraphsXML(raw, editMap)
	if err != nil {
		return SaveResult{}, err
	}
	outBytes, err := rebuildZipWithReplacements(zr.File, map[string][]byte{"word/document.xml": patched})
	if err != nil {
		return SaveResult{}, err
	}
	return s.SaveFile(cleanRel, outBytes, SaveOptions{
		ExpectedVersion: expectedVersion,
		Author:          author,
		Note:            fmt.Sprintf("edición de %d párrafo(s) en .docx", len(edits)),
		Validator:       validateOOXMLZip,
	})
}

func parseDOCXDocumentXML(raw []byte) ([]DOCXParagraph, []DOCXTable, error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var paragraphs []DOCXParagraph
	var tables []DOCXTable

	inTable := 0
	var curTable *DOCXTable
	var curRow []string
	var curCell strings.Builder
	inCell := false

	inP := false
	inT := false
	var curP strings.Builder
	var curStyle string

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "tbl":
				inTable++
				if inTable == 1 {
					curTable = &DOCXTable{}
				}
			case "tr":
				if inTable == 1 {
					curRow = nil
				}
			case "tc":
				if inTable == 1 {
					inCell = true
					curCell.Reset()
				}
			case "p":
				if inTable == 0 {
					inP = true
					curP.Reset()
					curStyle = ""
				}
			case "pStyle":
				if inP {
					for _, a := range t.Attr {
						if a.Name.Local == "val" {
							curStyle = a.Value
						}
					}
				}
			case "t":
				if inP || inCell {
					inT = true
				}
			}
		case xml.CharData:
			if inT {
				if inCell {
					curCell.Write(t)
				} else if inP {
					curP.Write(t)
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inT = false
			case "p":
				if inTable == 0 && inP {
					paragraphs = append(paragraphs, DOCXParagraph{
						Index: len(paragraphs),
						Text:  curP.String(),
						Style: curStyle,
					})
					inP = false
				} else if inCell && curCell.Len() > 0 {
					curCell.WriteString("\n")
				}
			case "tc":
				if inTable == 1 && inCell {
					curRow = append(curRow, strings.TrimSpace(curCell.String()))
					inCell = false
				}
			case "tr":
				if inTable == 1 && curTable != nil {
					curTable.Rows = append(curTable.Rows, curRow)
				}
			case "tbl":
				if inTable == 1 && curTable != nil {
					tables = append(tables, *curTable)
					curTable = nil
				}
				if inTable > 0 {
					inTable--
				}
			}
		}
	}
	return paragraphs, tables, nil
}

// patchDOCXParagraphsXML edita el texto de párrafos fuera de tablas manteniendo
// intacto <w:pPr> y el formato del documento.
func patchDOCXParagraphsXML(raw []byte, edits map[int]string) ([]byte, error) {
	xmlStr := string(raw)
	// Recorremos <w:p ...>...</w:p> de nivel superior (fuera de <w:tbl>).
	var out strings.Builder
	pos := 0
	pIdx := 0
	tableDepth := 0
	tagRe := regexp.MustCompile(`<(/?)w:(tbl|p)(\b[^>]*?)>`)

	for pos < len(xmlStr) {
		loc := tagRe.FindStringSubmatchIndex(xmlStr[pos:])
		if loc == nil {
			out.WriteString(xmlStr[pos:])
			break
		}
		absEnd := pos + loc[1]
		closing := xmlStr[pos+loc[2]:pos+loc[3]] == "/"
		name := xmlStr[pos+loc[4] : pos+loc[5]]
		attrs := xmlStr[pos+loc[6] : pos+loc[7]]
		selfClosing := strings.HasSuffix(attrs, "/")

		if name == "tbl" {
			out.WriteString(xmlStr[pos:absEnd])
			if !selfClosing {
				if closing {
					if tableDepth > 0 {
						tableDepth--
					}
				} else {
					tableDepth++
				}
			}
			pos = absEnd
			continue
		}

		if name == "p" && !closing && tableDepth == 0 {
			if selfClosing {
				out.WriteString(xmlStr[pos:absEnd])
				pIdx++
				pos = absEnd
				continue
			}
			endIdx := strings.Index(xmlStr[absEnd:], "</w:p>")
			if endIdx < 0 {
				out.WriteString(xmlStr[pos:])
				break
			}
			inner := xmlStr[absEnd : absEnd+endIdx]
			fullEnd := absEnd + endIdx + len("</w:p>")

			out.WriteString(xmlStr[pos:absEnd])
			if newText, ok := edits[pIdx]; ok {
				// Conservar <w:pPr>...</w:pPr> si existe.
				pPrRe := regexp.MustCompile(`(?s)<w:pPr\b[^>]*>.*?</w:pPr>`)
				pPr := pPrRe.FindString(inner)
				// Conservar <w:rPr> del primer run si existe.
				rPrRe := regexp.MustCompile(`(?s)<w:rPr\b[^>]*>.*?</w:rPr>`)
				rPr := rPrRe.FindString(inner)
				out.WriteString(pPr)
				out.WriteString(`<w:r>`)
				out.WriteString(rPr)
				out.WriteString(`<w:t xml:space="preserve">`)
				out.WriteString(escapeXMLText(newText))
				out.WriteString(`</w:t></w:r>`)
			} else {
				out.WriteString(inner)
			}
			out.WriteString("</w:p>")
			pIdx++
			pos = fullEnd
			continue
		}

		out.WriteString(xmlStr[pos:absEnd])
		pos = absEnd
	}

	res := []byte(out.String())
	dec := xml.NewDecoder(bytes.NewReader(res))
	for {
		if _, err := dec.Token(); err != nil {
			if err == io.EOF {
				break
			}
			return nil, fmt.Errorf("XML resultante inválido en docx: %w", err)
		}
	}
	return res, nil
}

// ---- PowerPoint (.pptx) ----

type PPTXTextBox struct {
	Index    int     `json:"index"`
	Text     string  `json:"text"`
	XPercent float64 `json:"xPercent,omitempty"`
	YPercent float64 `json:"yPercent,omitempty"`
	WPercent float64 `json:"wPercent,omitempty"`
	HPercent float64 `json:"hPercent,omitempty"`
	ColorHex string  `json:"colorHex,omitempty"`
	FillHex  string  `json:"fillHex,omitempty"`
	FontPt   int     `json:"fontPt,omitempty"`
	Bold     bool    `json:"bold,omitempty"`
	Align    string  `json:"align,omitempty"`
}

type PPTXPlacedImage struct {
	Name     string  `json:"name"`
	Mime     string  `json:"mime"`
	DataURI  string  `json:"dataUri"`
	XPercent float64 `json:"xPercent,omitempty"`
	YPercent float64 `json:"yPercent,omitempty"`
	WPercent float64 `json:"wPercent,omitempty"`
	HPercent float64 `json:"hPercent,omitempty"`
}

type PPTXSlide struct {
	Index        int               `json:"index"`
	TargetPath   string            `json:"targetPath"`
	BgColorHex   string            `json:"bgColorHex,omitempty"`
	Boxes        []PPTXTextBox     `json:"boxes"`
	Images       []DOCXImage       `json:"images,omitempty"`
	PlacedImages []PPTXPlacedImage `json:"placedImages,omitempty"`
	Tables       []DOCXTable       `json:"tables,omitempty"`
}

type PPTXPresentation struct {
	RelPath     string      `json:"relPath"`
	Version     string      `json:"version"`
	AspectRatio float64     `json:"aspectRatio,omitempty"`
	Slides      []PPTXSlide `json:"slides"`
}

type PPTXTextEdit struct {
	SlideIndex int    `json:"slideIndex"`
	BoxIndex   int    `json:"boxIndex"`
	Text       string `json:"text"`
}

// ReadPPTX lee diapositivas, textos, posiciones/colores/fuentes e imágenes de .pptx (H5-06, H5-07).
func (s *Store) ReadPPTX(relPath string) (PPTXPresentation, error) {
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
		return PPTXPresentation{}, fmt.Errorf("archivo .pptx inválido: %w", err)
	}
	defer zr.Close()

	files := indexZipFiles(zr.File)
	slidePaths := listPPTXSlidePaths(files)
	if len(slidePaths) == 0 {
		return PPTXPresentation{}, errors.New("el archivo .pptx no contiene diapositivas")
	}

	slideW, slideH := parsePPTXSlideSize(files["ppt/presentation.xml"])
	aspect := slideW / slideH
	if aspect < 0.5 || aspect > 3.0 {
		aspect = 16.0 / 9.0
	}

	pres := PPTXPresentation{
		RelPath:     cleanRel,
		Version:     entry.Version,
		AspectRatio: aspect,
		Slides:      make([]PPTXSlide, 0, len(slidePaths)),
	}
	for idx, sp := range slidePaths {
		zf := files[sp]
		if zf == nil {
			continue
		}
		raw, err := readZipFileBytes(zf, 8<<20)
		if err != nil {
			return PPTXPresentation{}, err
		}
		relsPath := path.Dir(sp) + "/_rels/" + path.Base(sp) + ".rels"
		rels := parseOOXMLRels(files[relsPath], path.Dir(sp))
		boxes, bgHex, placedImgs, tables := parsePPTXSlideRichXML(raw, slideW, slideH, rels, files)
		var imgs []DOCXImage
		seenImg := map[string]bool{}
		for _, pi := range placedImgs {
			seenImg[pi.Name] = true
		}
		for _, target := range rels {
			if strings.Contains(target, "/media/") {
				if mf := files[target]; mf != nil {
					if img, ok := zipFileToDataURI(mf); ok {
						imgs = append(imgs, img)
					}
				}
			}
		}
		pres.Slides = append(pres.Slides, PPTXSlide{
			Index:        idx,
			TargetPath:   sp,
			BgColorHex:   bgHex,
			Boxes:        boxes,
			Images:       imgs,
			PlacedImages: placedImgs,
			Tables:       tables,
		})
	}
	return pres, nil
}

// EditPPTXTexts actualiza textos de cuadros de texto en diapositivas preservando
// el resto del archivo .pptx intacto (H5-08, Guía G).
func (s *Store) EditPPTXTexts(relPath string, edits []PPTXTextEdit, expectedVersion, author string) (SaveResult, error) {
	if len(edits) == 0 {
		return SaveResult{}, errors.New("no hay cambios de texto para guardar")
	}
	abs, cleanRel, err := s.Resolve(relPath)
	if err != nil {
		return SaveResult{}, err
	}
	origBytes, err := readFileAll(abs)
	if err != nil {
		return SaveResult{}, err
	}
	zr, err := zip.NewReader(bytes.NewReader(origBytes), int64(len(origBytes)))
	if err != nil {
		return SaveResult{}, fmt.Errorf(".pptx inválido: %w", err)
	}
	files := indexZipFiles(zr.File)
	slidePaths := listPPTXSlidePaths(files)

	bySlide := map[string]map[int]string{}
	for _, ed := range edits {
		if ed.SlideIndex < 0 || ed.SlideIndex >= len(slidePaths) {
			return SaveResult{}, fmt.Errorf("diapositiva fuera de rango: %d", ed.SlideIndex)
		}
		sp := slidePaths[ed.SlideIndex]
		if bySlide[sp] == nil {
			bySlide[sp] = map[int]string{}
		}
		bySlide[sp][ed.BoxIndex] = ed.Text
	}

	replacements := map[string][]byte{}
	for sp, boxEdits := range bySlide {
		raw, err := readZipFileBytes(files[sp], 8<<20)
		if err != nil {
			return SaveResult{}, err
		}
		patched, err := patchPPTXSlideXML(raw, boxEdits)
		if err != nil {
			return SaveResult{}, err
		}
		replacements[sp] = patched
	}

	outBytes, err := rebuildZipWithReplacements(zr.File, replacements)
	if err != nil {
		return SaveResult{}, err
	}
	return s.SaveFile(cleanRel, outBytes, SaveOptions{
		ExpectedVersion: expectedVersion,
		Author:          author,
		Note:            fmt.Sprintf("edición de %d texto(s) en .pptx", len(edits)),
		Validator:       validateOOXMLZip,
	})
}

func listPPTXSlidePaths(files map[string]*zip.File) []string {
	var paths []string
	slideNumRe := regexp.MustCompile(`^ppt/slides/slide(\d+)\.xml$`)
	for name := range files {
		if slideNumRe.MatchString(name) {
			paths = append(paths, name)
		}
	}
	sort.Slice(paths, func(i, j int) bool {
		mi := slideNumRe.FindStringSubmatch(paths[i])
		mj := slideNumRe.FindStringSubmatch(paths[j])
		ni, _ := strconv.Atoi(mi[1])
		nj, _ := strconv.Atoi(mj[1])
		return ni < nj
	})
	return paths
}

func parsePPTXSlideSize(zf *zip.File) (float64, float64) {
	// Estándar moderno 16:9 (12192000 x 6858000 EMU); 4:3 clásico es 9144000 x 6858000.
	const defW = 12192000.0
	const defH = 6858000.0
	if zf == nil {
		return defW, defH
	}
	raw, err := readZipFileBytes(zf, 2<<20)
	if err != nil {
		return defW, defH
	}
	re := regexp.MustCompile(`<p:sldSz\b[^>]*cx="(\d+)"[^>]*cy="(\d+)"`)
	if m := re.FindSubmatch(raw); len(m) == 3 {
		w, _ := strconv.ParseFloat(string(m[1]), 64)
		h, _ := strconv.ParseFloat(string(m[2]), 64)
		if w > 0 && h > 0 {
			return w, h
		}
	}
	return defW, defH
}

func parsePPTXSlideXML(raw []byte) []PPTXTextBox {
	boxes, _, _, _ := parsePPTXSlideRichXML(raw, 12192000.0, 6858000.0, nil, nil)
	return boxes
}

func parsePPTXSlideRichXML(raw []byte, slideW, slideH float64, rels map[string]string, files map[string]*zip.File) ([]PPTXTextBox, string, []PPTXPlacedImage, []DOCXTable) {
	if slideW <= 0 {
		slideW = 12192000.0
	}
	if slideH <= 0 {
		slideH = 6858000.0
	}
	src := string(raw)

	// Fondo de diapositiva (<p:bg>...<a:srgbClr val="..."/>...</p:bg>)
	bgHex := ""
	bgRe := regexp.MustCompile(`(?s)<p:bg\b[^>]*>.*?</p:bg>`)
	colorRe := regexp.MustCompile(`<a:srgbClr\b[^>]*val="([0-9A-Fa-f]{6})"`)
	if bgBlock := bgRe.FindString(src); bgBlock != "" {
		if m := colorRe.FindStringSubmatch(bgBlock); len(m) == 2 {
			bgHex = "#" + strings.ToUpper(m[1])
		}
	}

	spRe := regexp.MustCompile(`(?s)<p:sp\b[^>]*>.*?</p:sp>`)
	spPrRe := regexp.MustCompile(`(?s)<p:spPr\b[^>]*>.*?</p:spPr>`)
	txBodyRe := regexp.MustCompile(`(?s)<p:txBody\b[^>]*>.*?</p:txBody>`)
	paraRe := regexp.MustCompile(`(?s)<a:p\b[^>]*>.*?</a:p>`)
	tRe := regexp.MustCompile(`(?s)<a:t\b[^>]*>(.*?)</a:t>`)
	offRe := regexp.MustCompile(`<a:off\b[^>]*x="(-?\d+)"[^>]*y="(-?\d+)"`)
	extRe := regexp.MustCompile(`<a:ext\b[^>]*cx="(\d+)"[^>]*cy="(\d+)"`)
	szRe := regexp.MustCompile(`<a:rPr\b[^>]*sz="(\d+)"`)
	boldRe := regexp.MustCompile(`<a:rPr\b[^>]*\bb="1"`)
	algnRe := regexp.MustCompile(`<a:pPr\b[^>]*\balgn="([a-z]+)"`)

	shapes := spRe.FindAllString(src, -1)
	var boxes []PPTXTextBox
	for _, sh := range shapes {
		if !tRe.MatchString(sh) {
			continue
		}
		txBody := txBodyRe.FindString(sh)
		if txBody == "" {
			txBody = sh
		}
		var paraLines []string
		for _, pBlock := range paraRe.FindAllString(txBody, -1) {
			tm := tRe.FindAllStringSubmatch(pBlock, -1)
			if len(tm) == 0 {
				continue
			}
			var line strings.Builder
			for _, m := range tm {
				line.WriteString(unescapeXMLText(m[1]))
			}
			paraLines = append(paraLines, line.String())
		}
		if len(paraLines) == 0 {
			for _, m := range tRe.FindAllStringSubmatch(sh, -1) {
				paraLines = append(paraLines, unescapeXMLText(m[1]))
			}
		}
		box := PPTXTextBox{
			Index: len(boxes),
			Text:  strings.Join(paraLines, "\n"),
		}
		spPr := spPrRe.FindString(sh)
		geomSrc := spPr
		if geomSrc == "" {
			geomSrc = sh
		}
		if m := offRe.FindStringSubmatch(geomSrc); len(m) == 3 {
			x, _ := strconv.ParseFloat(m[1], 64)
			y, _ := strconv.ParseFloat(m[2], 64)
			box.XPercent = clampPercent(x / slideW * 100)
			box.YPercent = clampPercent(y / slideH * 100)
		}
		if m := extRe.FindStringSubmatch(geomSrc); len(m) == 3 {
			w, _ := strconv.ParseFloat(m[1], 64)
			h, _ := strconv.ParseFloat(m[2], 64)
			box.WPercent = clampPercent(w / slideW * 100)
			box.HPercent = clampPercent(h / slideH * 100)
		}
		if spPr != "" {
			if m := colorRe.FindStringSubmatch(spPr); len(m) == 2 {
				box.FillHex = "#" + strings.ToUpper(m[1])
			}
		}
		if m := colorRe.FindStringSubmatch(txBody); len(m) == 2 {
			box.ColorHex = "#" + strings.ToUpper(m[1])
		}
		if m := szRe.FindStringSubmatch(txBody); len(m) == 2 {
			sz, _ := strconv.Atoi(m[1])
			if sz > 0 {
				box.FontPt = sz / 100
			}
		}
		box.Bold = boldRe.MatchString(txBody)
		if m := algnRe.FindStringSubmatch(txBody); len(m) == 2 {
			switch m[1] {
			case "ctr":
				box.Align = "center"
			case "r":
				box.Align = "right"
			case "just":
				box.Align = "justify"
			default:
				box.Align = "left"
			}
		}
		boxes = append(boxes, box)
	}

	// Imágenes posicionadas (<p:pic> con r:embed + <a:off>/<a:ext>).
	picRe := regexp.MustCompile(`(?s)<p:pic\b[^>]*>.*?</p:pic>`)
	embedRe := regexp.MustCompile(`\br:embed="([^"]+)"`)
	var placedImgs []PPTXPlacedImage
	for _, pic := range picRe.FindAllString(src, -1) {
		em := embedRe.FindStringSubmatch(pic)
		if len(em) != 2 {
			continue
		}
		target := rels[em[1]]
		mf := files[target]
		if mf == nil {
			continue
		}
		img, ok := zipFileToDataURI(mf)
		if !ok {
			continue
		}
		pi := PPTXPlacedImage{
			Name:    img.Name,
			Mime:    img.Mime,
			DataURI: img.DataURI,
		}
		if m := offRe.FindStringSubmatch(pic); len(m) == 3 {
			x, _ := strconv.ParseFloat(m[1], 64)
			y, _ := strconv.ParseFloat(m[2], 64)
			pi.XPercent = clampPercent(x / slideW * 100)
			pi.YPercent = clampPercent(y / slideH * 100)
		}
		if m := extRe.FindStringSubmatch(pic); len(m) == 3 {
			w, _ := strconv.ParseFloat(m[1], 64)
			h, _ := strconv.ParseFloat(m[2], 64)
			pi.WPercent = clampPercent(w / slideW * 100)
			pi.HPercent = clampPercent(h / slideH * 100)
		}
		placedImgs = append(placedImgs, pi)
	}

	// Tablas dentro de la diapositiva (<a:tbl>).
	tblRe := regexp.MustCompile(`(?s)<a:tbl\b[^>]*>.*?</a:tbl>`)
	trRe := regexp.MustCompile(`(?s)<a:tr\b[^>]*>.*?</a:tr>`)
	tcRe := regexp.MustCompile(`(?s)<a:tc\b[^>]*>.*?</a:tc>`)
	var tables []DOCXTable
	for _, tbBlock := range tblRe.FindAllString(src, -1) {
		var tbl DOCXTable
		for _, rowBlock := range trRe.FindAllString(tbBlock, -1) {
			var cells []string
			for _, cellBlock := range tcRe.FindAllString(rowBlock, -1) {
				var parts []string
				for _, tm := range tRe.FindAllStringSubmatch(cellBlock, -1) {
					parts = append(parts, unescapeXMLText(tm[1]))
				}
				cells = append(cells, strings.TrimSpace(strings.Join(parts, " ")))
			}
			if len(cells) > 0 {
				tbl.Rows = append(tbl.Rows, cells)
			}
		}
		if len(tbl.Rows) > 0 {
			tables = append(tables, tbl)
		}
	}

	return boxes, bgHex, placedImgs, tables
}

func patchPPTXSlideXML(raw []byte, boxEdits map[int]string) ([]byte, error) {
	spRe := regexp.MustCompile(`(?s)<p:sp\b[^>]*>.*?</p:sp>`)
	tRe := regexp.MustCompile(`(?s)<a:t\b[^>]*>.*?</a:t>`)
	boxIdx := 0
	patched := spRe.ReplaceAllStringFunc(string(raw), func(sh string) string {
		if !tRe.MatchString(sh) {
			return sh
		}
		curIdx := boxIdx
		boxIdx++
		newText, ok := boxEdits[curIdx]
		if !ok {
			return sh
		}
		first := true
		return tRe.ReplaceAllStringFunc(sh, func(tok string) string {
			if first {
				first = false
				return "<a:t>" + escapeXMLText(newText) + "</a:t>"
			}
			return "<a:t></a:t>"
		})
	})
	dec := xml.NewDecoder(strings.NewReader(patched))
	for {
		if _, err := dec.Token(); err != nil {
			if err == io.EOF {
				break
			}
			return nil, fmt.Errorf("XML resultante inválido en pptx: %w", err)
		}
	}
	return []byte(patched), nil
}

// ---- Helpers OOXML comunes ----

func indexZipFiles(files []*zip.File) map[string]*zip.File {
	m := make(map[string]*zip.File, len(files))
	for _, f := range files {
		m[f.Name] = f
	}
	return m
}

func readZipFileBytes(zf *zip.File, maxBytes int64) ([]byte, error) {
	rc, err := zf.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, maxBytes))
}

func parseOOXMLRels(zf *zip.File, baseDir string) map[string]string {
	out := map[string]string{}
	if zf == nil {
		return out
	}
	raw, err := readZipFileBytes(zf, 2<<20)
	if err != nil {
		return out
	}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "Relationship" {
			var id, target string
			for _, a := range se.Attr {
				switch a.Name.Local {
				case "Id":
					id = a.Value
				case "Target":
					target = a.Value
				}
			}
			if id != "" && target != "" {
				if strings.HasPrefix(target, "/") {
					out[id] = strings.TrimPrefix(target, "/")
				} else {
					out[id] = path.Clean(baseDir + "/" + target)
				}
			}
		}
	}
	return out
}

func rebuildZipWithReplacements(orig []*zip.File, replacements map[string][]byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range orig {
		if rep, ok := replacements[f.Name]; ok {
			hdr := f.FileHeader
			hdr.CompressedSize64 = 0
			hdr.UncompressedSize64 = 0
			hdr.CRC32 = 0
			hdr.Method = zip.Deflate
			w, err := zw.CreateHeader(&hdr)
			if err != nil {
				return nil, err
			}
			if _, err := w.Write(rep); err != nil {
				return nil, err
			}
			continue
		}
		// Copiar todas las entradas no modificadas intactas.
		if err := zw.Copy(f); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func validateOOXMLZip(data []byte) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	if len(zr.File) == 0 {
		return errors.New("archivo OOXML vacío")
	}
	return nil
}

func extractEmbeddedMedia(files []*zip.File, prefix string, maxCount int) []DOCXImage {
	var out []DOCXImage
	for _, f := range files {
		if len(out) >= maxCount {
			break
		}
		if !strings.HasPrefix(f.Name, prefix) {
			continue
		}
		if img, ok := zipFileToDataURI(f); ok {
			out = append(out, img)
		}
	}
	return out
}

func zipFileToDataURI(f *zip.File) (DOCXImage, bool) {
	ext := strings.ToLower(path.Ext(f.Name))
	var mimeType string
	switch ext {
	case ".png":
		mimeType = "image/png"
	case ".jpg", ".jpeg":
		mimeType = "image/jpeg"
	case ".gif":
		mimeType = "image/gif"
	case ".webp":
		mimeType = "image/webp"
	default:
		return DOCXImage{}, false
	}
	if f.UncompressedSize64 > 4<<20 {
		return DOCXImage{}, false
	}
	data, err := readZipFileBytes(f, 4<<20)
	if err != nil {
		return DOCXImage{}, false
	}
	return DOCXImage{
		Name:    path.Base(f.Name),
		Mime:    mimeType,
		DataURI: "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data),
	}, true
}

func escapeXMLText(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func unescapeXMLText(s string) string {
	r := strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&apos;", "'")
	return r.Replace(s)
}

func clampPercent(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func readFileAll(absPath string) ([]byte, error) {
	f, err := openFileReadOnly(absPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, MaxSaveBytes))
}
