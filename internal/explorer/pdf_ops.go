package explorer

import (
	"bytes"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// ErrUnsupportedPDF indica que el PDF usa cifrado o estructuras comprimidas
// no soportadas para edición segura (FG-104); nunca se genera salida corrupta.
var ErrUnsupportedPDF = errors.New("explorer: PDF no soportado para edición")

// PDFInfo resume la estructura básica de un archivo PDF (H5-05).
type PDFInfo struct {
	RelPath           string `json:"relPath"`
	Version           string `json:"version"`
	PageCount         int    `json:"pageCount"`
	Encrypted         bool   `json:"encrypted,omitempty"`
	UsesObjectStream  bool   `json:"usesObjectStream,omitempty"`
	UsesXRefStream    bool   `json:"usesXRefStream,omitempty"`
	UnsupportedReason string `json:"unsupportedReason,omitempty"`
	Pages             []struct {
		Number   int `json:"number"`
		ObjNum   int `json:"objNum"`
		Rotation int `json:"rotation"`
	} `json:"pages"`
}

type pdfObject struct {
	num  int
	gen  int
	body []byte // contenido entre "N G obj" y "endobj"
}

var (
	pdfObjStartRe  = regexp.MustCompile(`(?m)(?:^|[\r\n])(\d+)\s+(\d+)\s+obj\b`)
	pdfRefRe       = regexp.MustCompile(`\b(\d+)\s+(\d+)\s+R\b`)
	pdfTypePageRe  = regexp.MustCompile(`/Type\s*/Page\b`)
	pdfTypePagesRe = regexp.MustCompile(`/Type\s*/Pages\b`)
	pdfKidsRe      = regexp.MustCompile(`(?s)/Kids\s*\[([^\]]*)\]`)
	pdfRotateRe    = regexp.MustCompile(`/Rotate\s+(-?\d+)`)
	pdfStartXRefRe = regexp.MustCompile(`startxref\s+(\d+)`)
	pdfSizeRe      = regexp.MustCompile(`/Size\s+(\d+)`)
	pdfRootRefRe   = regexp.MustCompile(`/Root\s+(\d+)\s+(\d+)\s+R`)
	pdfPagesRefRe  = regexp.MustCompile(`/Pages\s+(\d+)\s+(\d+)\s+R`)
	pdfXRefStmRe   = regexp.MustCompile(`/Type\s*/XRef\b`)
	pdfObjStmRe    = regexp.MustCompile(`/ObjStm\b`)
	pdfEncryptRe   = regexp.MustCompile(`/Encrypt\b`)
)

func checkSupportedPDFForEdit(data []byte) error {
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return errors.New("el archivo no tiene encabezado %PDF- válido")
	}
	if pdfEncryptRe.Match(data) {
		return fmt.Errorf("%w: el PDF está cifrado con contraseña (FG-104: podés verlo si el visor lo permite, pero no modificarlo sin descifrarlo)", ErrUnsupportedPDF)
	}
	if pdfObjStmRe.Match(data) || pdfXRefStmRe.Match(data) {
		return fmt.Errorf("%w: el PDF usa flujos comprimidos (/ObjStm o /XRef stream) no soportados para edición directa sin riesgo de corrupción (FG-104)", ErrUnsupportedPDF)
	}
	return nil
}

// InspectPDF analiza un PDF local usando Go stdlib puro (H5-05).
func (s *Store) InspectPDF(relPath string) (PDFInfo, error) {
	data, entry, err := s.ReadBytes(relPath, MaxSaveBytes)
	if err != nil {
		return PDFInfo{}, err
	}
	return inspectPDFBytes(entry.RelPath, data)
}

func inspectPDFBytes(relPath string, data []byte) (PDFInfo, error) {
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return PDFInfo{}, errors.New("el archivo no tiene encabezado %PDF- válido")
	}
	ver := "1.4"
	if nl := bytes.IndexAny(data[:min(32, len(data))], "\r\n"); nl > 5 {
		ver = strings.TrimSpace(string(data[5:nl]))
	}
	info := PDFInfo{
		RelPath:          relPath,
		Version:          ver,
		Encrypted:        pdfEncryptRe.Match(data),
		UsesObjectStream: pdfObjStmRe.Match(data),
		UsesXRefStream:   pdfXRefStmRe.Match(data),
	}
	if err := checkSupportedPDFForEdit(data); errors.Is(err, ErrUnsupportedPDF) {
		info.UnsupportedReason = err.Error()
	}
	objs := parsePDFObjects(data)
	pageNums := collectOrderedPageObjNums(objs, data)
	info.PageCount = len(pageNums)
	for i, num := range pageNums {
		rot := 0
		if o, ok := objs[num]; ok {
			if m := pdfRotateRe.FindSubmatch(o.body); len(m) == 2 {
				rot, _ = strconv.Atoi(string(m[1]))
			}
		}
		info.Pages = append(info.Pages, struct {
			Number   int `json:"number"`
			ObjNum   int `json:"objNum"`
			Rotation int `json:"rotation"`
		}{Number: i + 1, ObjNum: num, Rotation: ((rot % 360) + 360) % 360})
	}
	return info, nil
}

// RotatePDF rota las páginas indicadas (1-based; vacío = todas) un múltiplo de
// 90° mediante una actualización incremental ISO 32000 §7.5.6 guardando SIEMPRE
// en un archivo nuevo sin pisar el original (H5-05).
func (s *Store) RotatePDF(relPath, destRelPath string, degrees int, pages []int) (SaveResult, error) {
	deg := ((degrees % 360) + 360) % 360
	if deg != 90 && deg != 180 && deg != 270 {
		return SaveResult{}, errors.New("la rotación debe ser 90, 180 o 270 grados")
	}
	data, entry, err := s.ReadBytes(relPath, MaxSaveBytes)
	if err != nil {
		return SaveResult{}, err
	}
	if err := checkSupportedPDFForEdit(data); err != nil {
		return SaveResult{}, err
	}

	objs := parsePDFObjects(data)
	pageNums := collectOrderedPageObjNums(objs, data)
	if len(pageNums) == 0 {
		return SaveResult{}, errors.New("no se encontraron objetos de página descomprimidos (el PDF puede usar /ObjStm)")
	}
	selected := map[int]bool{}
	if len(pages) == 0 {
		for i := range pageNums {
			selected[i+1] = true
		}
	} else {
		for _, p := range pages {
			if p >= 1 && p <= len(pageNums) {
				selected[p] = true
			}
		}
	}
	if len(selected) == 0 {
		return SaveResult{}, errors.New("ninguna página válida seleccionada para rotar")
	}

	// Construir actualización incremental ISO 32000 §7.5.6: conserva intactos
	// todos los streams, imágenes y fuentes del PDF original.
	var out bytes.Buffer
	out.Write(data)
	if len(data) == 0 || data[len(data)-1] != '\n' {
		out.WriteByte('\n')
	}

	updatedOffsets := map[int]int{}
	var updatedNums []int
	maxObj := 0
	for n := range objs {
		if n > maxObj {
			maxObj = n
		}
	}

	for i, objNum := range pageNums {
		if !selected[i+1] {
			continue
		}
		o := objs[objNum]
		newBody := setPageRotation(o.body, deg)
		updatedOffsets[objNum] = out.Len()
		updatedNums = append(updatedNums, objNum)
		fmt.Fprintf(&out, "%d %d obj\n", o.num, o.gen)
		out.Write(bytes.TrimSpace(newBody))
		out.WriteString("\nendobj\n")
	}
	sort.Ints(updatedNums)

	prevXRef := findLastStartXRef(data)
	rootRef := findLastRootRef(data)
	sizeVal := maxObj + 1
	if m := pdfSizeRe.FindAllSubmatch(data, -1); len(m) > 0 {
		if sv, err := strconv.Atoi(string(m[len(m)-1][1])); err == nil && sv > sizeVal {
			sizeVal = sv
		}
	}

	xrefPos := out.Len()
	out.WriteString("xref\n")
	for _, n := range updatedNums {
		fmt.Fprintf(&out, "%d 1\n", n)
		fmt.Fprintf(&out, "%010d 00000 n \n", updatedOffsets[n])
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d", sizeVal)
	if rootRef != "" {
		fmt.Fprintf(&out, " /Root %s", rootRef)
	}
	if prevXRef > 0 {
		fmt.Fprintf(&out, " /Prev %d", prevXRef)
	}
	fmt.Fprintf(&out, " >>\nstartxref\n%d\n%%%%EOF\n", xrefPos)

	destRelPath = defaultDerivedPDFPath(entry.RelPath, destRelPath, fmt.Sprintf("-rotado-%d", deg))
	if destRelPath == entry.RelPath {
		return SaveResult{}, errors.New("el PDF rotado debe guardarse en un archivo distinto al original")
	}
	return s.SaveFile(destRelPath, out.Bytes(), SaveOptions{
		Author:    "dueño",
		Note:      fmt.Sprintf("PDF rotado %d° desde %s", deg, entry.RelPath),
		Validator: validatePDFBytes,
	})
}

// SplitPDF extrae un subconjunto de páginas (1-based) en un nuevo PDF sin pisar
// jamás el original (H5-05).
func (s *Store) SplitPDF(relPath string, pages []int, destRelPath string) (SaveResult, error) {
	if len(pages) == 0 {
		return SaveResult{}, errors.New("indicá al menos una página para extraer")
	}
	data, entry, err := s.ReadBytes(relPath, MaxSaveBytes)
	if err != nil {
		return SaveResult{}, err
	}
	if err := checkSupportedPDFForEdit(data); err != nil {
		return SaveResult{}, err
	}
	outBytes, err := buildCombinedPDF([]pdfSource{{data: data, pages: pages}})
	if err != nil {
		return SaveResult{}, err
	}
	destRelPath = defaultDerivedPDFPath(entry.RelPath, destRelPath, "-separado")
	if destRelPath == entry.RelPath {
		return SaveResult{}, errors.New("el PDF separado debe guardarse en un archivo distinto al original")
	}
	return s.SaveFile(destRelPath, outBytes, SaveOptions{
		Author:    "dueño",
		Note:      fmt.Sprintf("PDF separado (%d páginas) desde %s", len(pages), entry.RelPath),
		Validator: validatePDFBytes,
	})
}

// MergePDFs une dos o más PDFs en un nuevo archivo PDF sin modificar los
// originales (H5-05).
func (s *Store) MergePDFs(relPaths []string, destRelPath string) (SaveResult, error) {
	if len(relPaths) < 2 {
		return SaveResult{}, errors.New("elegí al menos 2 archivos PDF para unir")
	}
	sources := make([]pdfSource, 0, len(relPaths))
	origSet := map[string]bool{}
	var firstRel string
	for _, rp := range relPaths {
		data, entry, err := s.ReadBytes(rp, MaxSaveBytes)
		if err != nil {
			return SaveResult{}, err
		}
		if err := checkSupportedPDFForEdit(data); err != nil {
			return SaveResult{}, fmt.Errorf("%s: %w", entry.RelPath, err)
		}
		if firstRel == "" {
			firstRel = entry.RelPath
		}
		origSet[entry.RelPath] = true
		sources = append(sources, pdfSource{data: data})
	}
	outBytes, err := buildCombinedPDF(sources)
	if err != nil {
		return SaveResult{}, err
	}
	destRelPath = defaultDerivedPDFPath(firstRel, destRelPath, "-unido")
	if origSet[destRelPath] {
		return SaveResult{}, errors.New("el PDF unido no puede pisar ninguno de los originales")
	}
	return s.SaveFile(destRelPath, outBytes, SaveOptions{
		Author:    "dueño",
		Note:      fmt.Sprintf("PDF unido (%d archivos)", len(relPaths)),
		Validator: validatePDFBytes,
	})
}

type pdfSource struct {
	data  []byte
	pages []int // vacío = todas las páginas
}

func buildCombinedPDF(sources []pdfSource) ([]byte, error) {
	// Objeto 1 = Catalog, Objeto 2 = Pages raíz; el resto empieza en 3.
	nextNum := 3
	type outObj struct {
		num  int
		body []byte
	}
	var allOut []outObj
	var finalPageRefs []int

	for _, src := range sources {
		if !bytes.HasPrefix(src.data, []byte("%PDF-")) {
			return nil, errors.New("uno de los archivos no es un PDF válido")
		}
		if bytes.Contains(src.data, []byte("/Encrypt")) {
			return nil, errors.New("no se pueden combinar PDFs cifrados")
		}
		objs := parsePDFObjects(src.data)
		orderedPages := collectOrderedPageObjNums(objs, src.data)
		if len(orderedPages) == 0 {
			return nil, errors.New("no se pudieron extraer páginas (el PDF puede usar flujos de objetos comprimidos /ObjStm)")
		}

		var chosenPages []int
		if len(src.pages) == 0 {
			chosenPages = orderedPages
		} else {
			for _, p := range src.pages {
				if p < 1 || p > len(orderedPages) {
					return nil, fmt.Errorf("página fuera de rango: %d (total %d)", p, len(orderedPages))
				}
				chosenPages = append(chosenPages, orderedPages[p-1])
			}
		}

		// Recolectar transitivamente los objetos referenciados por las páginas elegidas
		// (excluyendo nodos /Parent /Pages antiguos, que serán reemplazados por 2 0 R).
		needed := map[int]bool{}
		var queue []int
		for _, pn := range chosenPages {
			if !needed[pn] {
				needed[pn] = true
				queue = append(queue, pn)
			}
		}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			o, ok := objs[cur]
			if !ok {
				continue
			}
			// Solo escanear referencias fuera del binario del stream.
			dictPart := splitStreamDict(o.body)
			// Quitar /Parent N 0 R antes de seguir dependencias para no arrastrar otras páginas.
			dictNoParent := regexp.MustCompile(`/Parent\s+\d+\s+\d+\s+R`).ReplaceAll(dictPart, nil)
			for _, m := range pdfRefRe.FindAllSubmatch(dictNoParent, -1) {
				refNum, _ := strconv.Atoi(string(m[1]))
				if refNum > 0 && !needed[refNum] {
					if ro, exists := objs[refNum]; exists {
						// No arrastrar /Catalog ni /Pages antiguos.
						if pdfTypePagesRe.Match(splitStreamDict(ro.body)) {
							continue
						}
						needed[refNum] = true
						queue = append(queue, refNum)
					}
				}
			}
		}

		// Asignar nuevos números de objeto deterministas.
		var sortedOld []int
		for k := range needed {
			sortedOld = append(sortedOld, k)
		}
		sort.Ints(sortedOld)
		remap := map[int]int{}
		for _, oldN := range sortedOld {
			remap[oldN] = nextNum
			nextNum++
		}

		for _, pn := range chosenPages {
			finalPageRefs = append(finalPageRefs, remap[pn])
		}

		parentRe := regexp.MustCompile(`/Parent\s+\d+\s+\d+\s+R`)
		for _, oldN := range sortedOld {
			o := objs[oldN]
			newBody := remapPDFBodyRefs(o.body, remap)
			if isPageDict(splitStreamDict(o.body)) {
				if parentRe.Match(newBody) {
					newBody = parentRe.ReplaceAll(newBody, []byte("/Parent 2 0 R"))
				} else {
					newBody = injectIntoDict(newBody, "/Parent 2 0 R")
				}
			}
			allOut = append(allOut, outObj{num: remap[oldN], body: newBody})
		}
	}

	var kids strings.Builder
	for i, pn := range finalPageRefs {
		if i > 0 {
			kids.WriteByte(' ')
		}
		fmt.Fprintf(&kids, "%d 0 R", pn)
	}

	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n%\xE2\xE3\xCF\xD3\n")
	offsets := make([]int, nextNum)

	offsets[1] = out.Len()
	out.WriteString("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")

	offsets[2] = out.Len()
	fmt.Fprintf(&out, "2 0 obj\n<< /Type /Pages /Count %d /Kids [ %s ] >>\nendobj\n", len(finalPageRefs), kids.String())

	for _, o := range allOut {
		offsets[o.num] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n", o.num)
		out.Write(bytes.TrimSpace(o.body))
		out.WriteString("\nendobj\n")
	}

	xrefPos := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", nextNum)
	for i := 1; i < nextNum; i++ {
		fmt.Fprintf(&out, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", nextNum, xrefPos)
	return out.Bytes(), nil
}

func parsePDFObjects(data []byte) map[int]pdfObject {
	objs := map[int]pdfObject{}
	matches := pdfObjStartRe.FindAllSubmatchIndex(data, -1)
	for _, loc := range matches {
		num, _ := strconv.Atoi(string(data[loc[2]:loc[3]]))
		gen, _ := strconv.Atoi(string(data[loc[4]:loc[5]]))
		bodyStart := loc[1]
		endRel := bytes.Index(data[bodyStart:], []byte("endobj"))
		if endRel < 0 {
			continue
		}
		body := append([]byte(nil), data[bodyStart:bodyStart+endRel]...)
		// La última definición gana (soporta actualizaciones incrementales previas).
		objs[num] = pdfObject{num: num, gen: gen, body: body}
	}
	return objs
}

func collectOrderedPageObjNums(objs map[int]pdfObject, data []byte) []int {
	// Intentar seguir /Catalog -> /Pages -> /Kids en orden real.
	var rootNum int
	if m := pdfRootRefRe.FindAllSubmatch(data, -1); len(m) > 0 {
		rootNum, _ = strconv.Atoi(string(m[len(m)-1][1]))
	}
	var pagesRoot int
	if rootObj, ok := objs[rootNum]; ok {
		if m := pdfPagesRefRe.FindSubmatch(splitStreamDict(rootObj.body)); len(m) >= 2 {
			pagesRoot, _ = strconv.Atoi(string(m[1]))
		}
	}
	var ordered []int
	seen := map[int]bool{}
	var walkPages func(n int)
	walkPages = func(n int) {
		if n <= 0 || seen[n] {
			return
		}
		seen[n] = true
		o, ok := objs[n]
		if !ok {
			return
		}
		dict := splitStreamDict(o.body)
		if isPageDict(dict) {
			ordered = append(ordered, n)
			return
		}
		if km := pdfKidsRe.FindSubmatch(dict); len(km) == 2 {
			for _, rm := range pdfRefRe.FindAllSubmatch(km[1], -1) {
				child, _ := strconv.Atoi(string(rm[1]))
				walkPages(child)
			}
		}
	}
	if pagesRoot > 0 {
		walkPages(pagesRoot)
	}
	if len(ordered) > 0 {
		return ordered
	}
	// Respaldo: todos los objetos /Type /Page ordenados por número de objeto.
	for n, o := range objs {
		if isPageDict(splitStreamDict(o.body)) {
			ordered = append(ordered, n)
		}
	}
	sort.Ints(ordered)
	return ordered
}

func isPageDict(dict []byte) bool {
	return pdfTypePageRe.Match(dict) && !pdfTypePagesRe.Match(dict)
}

func splitStreamDict(body []byte) []byte {
	if idx := bytes.Index(body, []byte("stream")); idx >= 0 {
		return body[:idx]
	}
	return body
}

func remapPDFBodyRefs(body []byte, remap map[int]int) []byte {
	streamIdx := bytes.Index(body, []byte("stream"))
	var dict, rest []byte
	if streamIdx >= 0 {
		dict = body[:streamIdx]
		rest = body[streamIdx:]
	} else {
		dict = body
	}
	newDict := pdfRefRe.ReplaceAllFunc(dict, func(tok []byte) []byte {
		m := pdfRefRe.FindSubmatch(tok)
		oldN, _ := strconv.Atoi(string(m[1]))
		if newN, ok := remap[oldN]; ok {
			return []byte(fmt.Sprintf("%d 0 R", newN))
		}
		return tok
	})
	if len(rest) == 0 {
		return newDict
	}
	var buf bytes.Buffer
	buf.Write(newDict)
	buf.Write(rest)
	return buf.Bytes()
}

func setPageRotation(body []byte, addDeg int) []byte {
	if m := pdfRotateRe.FindSubmatchIndex(body); m != nil {
		cur, _ := strconv.Atoi(string(body[m[2]:m[3]]))
		next := (((cur + addDeg) % 360) + 360) % 360
		var b bytes.Buffer
		b.Write(body[:m[0]])
		fmt.Fprintf(&b, "/Rotate %d", next)
		b.Write(body[m[1]:])
		return b.Bytes()
	}
	return injectIntoDict(body, fmt.Sprintf("/Rotate %d", addDeg))
}

func injectIntoDict(body []byte, entry string) []byte {
	idx := bytes.LastIndex(body, []byte(">>"))
	if idx < 0 {
		return body
	}
	var b bytes.Buffer
	b.Write(body[:idx])
	b.WriteByte(' ')
	b.WriteString(entry)
	b.WriteByte(' ')
	b.Write(body[idx:])
	return b.Bytes()
}

func findLastStartXRef(data []byte) int {
	ms := pdfStartXRefRe.FindAllSubmatch(data, -1)
	if len(ms) == 0 {
		return 0
	}
	v, _ := strconv.Atoi(string(ms[len(ms)-1][1]))
	return v
}

func findLastRootRef(data []byte) string {
	ms := pdfRootRefRe.FindAllSubmatch(data, -1)
	if len(ms) == 0 {
		return ""
	}
	last := ms[len(ms)-1]
	return fmt.Sprintf("%s %s R", string(last[1]), string(last[2]))
}

func defaultDerivedPDFPath(origRel, destRel, suffix string) string {
	if strings.TrimSpace(destRel) != "" {
		if !strings.HasSuffix(strings.ToLower(destRel), ".pdf") {
			destRel += ".pdf"
		}
		return destRel
	}
	dir := path.Dir(origRel)
	base := path.Base(origRel)
	stem := strings.TrimSuffix(base, path.Ext(base))
	name := stem + suffix + ".pdf"
	if dir == "." || dir == "/" || dir == "" {
		return name
	}
	return dir + "/" + name
}

func validatePDFBytes(data []byte) error {
	if !bytes.HasPrefix(data, []byte("%PDF-")) || !bytes.Contains(data, []byte("%%EOF")) {
		return errors.New("PDF resultante inválido")
	}
	return nil
}
