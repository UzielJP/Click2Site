package explorer

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func makeMinimalPDF(pages int) []byte {
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	// 1 = Catalog, 2 = Pages, 3..3+pages-1 = Page objects, next = Content streams
	offsets := make([]int, 3+pages*2)
	offsets[1] = out.Len()
	out.WriteString("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")

	var kids strings.Builder
	for i := 0; i < pages; i++ {
		if i > 0 {
			kids.WriteByte(' ')
		}
		fmt.Fprintf(&kids, "%d 0 R", 3+i)
	}
	offsets[2] = out.Len()
	fmt.Fprintf(&out, "2 0 obj\n<< /Type /Pages /Count %d /Kids [ %s ] >>\nendobj\n", pages, kids.String())

	for i := 0; i < pages; i++ {
		pageObj := 3 + i
		streamObj := 3 + pages + i
		offsets[pageObj] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents %d 0 R >>\nendobj\n", pageObj, streamObj)
	}
	for i := 0; i < pages; i++ {
		streamObj := 3 + pages + i
		body := fmt.Sprintf("BT /F1 12 Tf 72 720 Td (Pagina %d) Tj ET", i+1)
		offsets[streamObj] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n<< /Length %d >>\nstream\n%s\nendstream\nendobj\n", streamObj, len(body), body)
	}
	xrefPos := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets))
	for i := 1; i < len(offsets); i++ {
		fmt.Fprintf(&out, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), xrefPos)
	return out.Bytes()
}

func TestPDFInspectRotateSplitAndMergeNeverOverwritesOriginal(t *testing.T) {
	st, root := newTestStore(t)
	orig1 := makeMinimalPDF(2)
	orig2 := makeMinimalPDF(1)
	writeTestFile(t, root, "doc1.pdf", orig1)
	writeTestFile(t, root, "doc2.pdf", orig2)

	info, err := st.InspectPDF("doc1.pdf")
	if err != nil || info.PageCount != 2 {
		t.Fatalf("InspectPDF: %+v err=%v", info, err)
	}

	// Rotar página 1 de doc1.pdf -> nuevo archivo sin tocar original.
	rotRes, err := st.RotatePDF("doc1.pdf", "", 90, []int{1})
	if err != nil {
		t.Fatalf("RotatePDF: %v", err)
	}
	rotInfo, err := st.InspectPDF(rotRes.Entry.RelPath)
	if err != nil || rotInfo.PageCount != 2 || rotInfo.Pages[0].Rotation != 90 || rotInfo.Pages[1].Rotation != 0 {
		t.Fatalf("InspectPDF tras rotar inesperado: %+v err=%v", rotInfo, err)
	}
	// Original intacto.
	afterOrig, _, _ := st.ReadBytes("doc1.pdf", MaxSaveBytes)
	if !bytes.Equal(orig1, afterOrig) {
		t.Fatal("RotatePDF modificó el archivo original")
	}

	// Separar página 2 de doc1.pdf -> 1 página.
	spRes, err := st.SplitPDF("doc1.pdf", []int{2}, "solo-pag2.pdf")
	if err != nil {
		t.Fatalf("SplitPDF: %v", err)
	}
	spInfo, err := st.InspectPDF(spRes.Entry.RelPath)
	if err != nil || spInfo.PageCount != 1 {
		t.Fatalf("SplitPDF resultado inesperado: %+v err=%v", spInfo, err)
	}

	// Unir doc1.pdf (2 págs) + doc2.pdf (1 pág) -> 3 páginas.
	mgRes, err := st.MergePDFs([]string{"doc1.pdf", "doc2.pdf"}, "unido.pdf")
	if err != nil {
		t.Fatalf("MergePDFs: %v", err)
	}
	mgInfo, err := st.InspectPDF(mgRes.Entry.RelPath)
	if err != nil || mgInfo.PageCount != 3 {
		t.Fatalf("MergePDFs resultado inesperado: %+v err=%v", mgInfo, err)
	}
}

func buildTestAXML(pkg, ver string, perms []string) []byte {
	pool := []string{"manifest", "package", "versionName", "uses-permission", "name", pkg, ver}
	pool = append(pool, perms...)

	// Construir chunk RES_STRING_POOL_TYPE en UTF-8.
	var strData bytes.Buffer
	offsets := make([]uint32, len(pool))
	for i, s := range pool {
		offsets[i] = uint32(strData.Len())
		b := []byte(s)
		strData.WriteByte(byte(len(b)))
		strData.WriteByte(byte(len(b)))
		strData.Write(b)
		strData.WriteByte(0)
	}
	for strData.Len()%4 != 0 {
		strData.WriteByte(0)
	}
	spHdrSize := uint16(28)
	stringsStart := uint32(spHdrSize) + uint32(len(pool)*4)
	spSize := stringsStart + uint32(strData.Len())

	var sp bytes.Buffer
	_ = binary.Write(&sp, binary.LittleEndian, uint16(resStringPoolType))
	_ = binary.Write(&sp, binary.LittleEndian, spHdrSize)
	_ = binary.Write(&sp, binary.LittleEndian, spSize)
	_ = binary.Write(&sp, binary.LittleEndian, uint32(len(pool)))
	_ = binary.Write(&sp, binary.LittleEndian, uint32(0)) // styleCount
	_ = binary.Write(&sp, binary.LittleEndian, uint32(resStringFlagUTF8))
	_ = binary.Write(&sp, binary.LittleEndian, stringsStart)
	_ = binary.Write(&sp, binary.LittleEndian, uint32(0)) // stylesStart
	for _, off := range offsets {
		_ = binary.Write(&sp, binary.LittleEndian, off)
	}
	sp.Write(strData.Bytes())

	writeStartElem := func(nameIdx int32, attrs [][2]int32) []byte {
		var el bytes.Buffer
		hdrSz := uint16(16)
		extSz := uint16(20)
		attrSz := uint16(20)
		total := uint32(hdrSz) + uint32(extSz) + uint32(len(attrs))*uint32(attrSz)
		_ = binary.Write(&el, binary.LittleEndian, uint16(resXMLStartElementType))
		_ = binary.Write(&el, binary.LittleEndian, hdrSz)
		_ = binary.Write(&el, binary.LittleEndian, total)
		_ = binary.Write(&el, binary.LittleEndian, uint32(1)) // lineNumber
		_ = binary.Write(&el, binary.LittleEndian, int32(-1)) // comment
		_ = binary.Write(&el, binary.LittleEndian, int32(-1)) // ns
		_ = binary.Write(&el, binary.LittleEndian, nameIdx)   // name
		_ = binary.Write(&el, binary.LittleEndian, extSz)     // attrStart
		_ = binary.Write(&el, binary.LittleEndian, attrSz)    // attrSize
		_ = binary.Write(&el, binary.LittleEndian, uint16(len(attrs)))
		_ = binary.Write(&el, binary.LittleEndian, uint16(0)) // idIndex
		_ = binary.Write(&el, binary.LittleEndian, uint16(0)) // classIndex
		_ = binary.Write(&el, binary.LittleEndian, uint16(0)) // styleIndex
		for _, a := range attrs {
			_ = binary.Write(&el, binary.LittleEndian, int32(-1)) // ns
			_ = binary.Write(&el, binary.LittleEndian, a[0])      // name
			_ = binary.Write(&el, binary.LittleEndian, a[1])      // rawValue
			_ = binary.Write(&el, binary.LittleEndian, uint16(8)) // typedValue size
			_ = binary.Write(&el, binary.LittleEndian, uint8(0))  // res0
			_ = binary.Write(&el, binary.LittleEndian, uint8(axmlAttrTypeString))
			_ = binary.Write(&el, binary.LittleEndian, a[1]) // data
		}
		return el.Bytes()
	}

	var body bytes.Buffer
	body.Write(sp.Bytes())
	body.Write(writeStartElem(0, [][2]int32{{1, 5}, {2, 6}}))
	for i := range perms {
		body.Write(writeStartElem(3, [][2]int32{{4, int32(7 + i)}}))
	}

	var root bytes.Buffer
	_ = binary.Write(&root, binary.LittleEndian, uint16(resXMLType))
	_ = binary.Write(&root, binary.LittleEndian, uint16(8))
	_ = binary.Write(&root, binary.LittleEndian, uint32(8+body.Len()))
	root.Write(body.Bytes())
	return root.Bytes()
}

func TestAPKBinaryAXMLDecoder(t *testing.T) {
	st, root := newTestStore(t)
	axml := buildTestAXML("app.fischglas.demo", "1.2.3", []string{
		"android.permission.INTERNET",
		"android.permission.READ_MEDIA_IMAGES",
	})
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("AndroidManifest.xml")
	_, _ = w.Write(axml)
	_ = zw.Close()
	writeTestFile(t, root, "demo.apk", buf.Bytes())

	listing, err := st.ListArchive("demo.apk")
	if err != nil || listing.APKSummary == nil {
		t.Fatalf("ListArchive apk: %+v err=%v", listing, err)
	}
	if listing.APKSummary.PackageName != "app.fischglas.demo" || listing.APKSummary.VersionName != "1.2.3" || len(listing.APKSummary.Permissions) != 2 {
		t.Fatalf("AXML decodificado inesperado: %+v", listing.APKSummary)
	}
}

func TestAudioID3AndCoverReader(t *testing.T) {
	st, root := newTestStore(t)
	buildFrame := func(id string, payload []byte) []byte {
		var b bytes.Buffer
		b.WriteString(id)
		_ = binary.Write(&b, binary.BigEndian, uint32(len(payload)))
		b.Write([]byte{0, 0})
		b.Write(payload)
		return b.Bytes()
	}
	var frames bytes.Buffer
	frames.Write(buildFrame("TIT2", append([]byte{3}, []byte("Canción Aero")...)))
	frames.Write(buildFrame("TPE1", append([]byte{3}, []byte("Banda Local")...)))
	frames.Write(buildFrame("TALB", append([]byte{3}, []byte("Demos 2026")...)))
	apic := append([]byte{0}, []byte("image/png\x00\x03\x00\x89PNG\r\n\x1a\n")...)
	frames.Write(buildFrame("APIC", apic))

	sz := frames.Len()
	var mp3 bytes.Buffer
	mp3.Write([]byte{'I', 'D', '3', 3, 0, 0, byte((sz >> 21) & 0x7F), byte((sz >> 14) & 0x7F), byte((sz >> 7) & 0x7F), byte(sz & 0x7F)})
	mp3.Write(frames.Bytes())
	mp3.Write([]byte{0xFF, 0xFB, 0x90, 0x00})
	writeTestFile(t, root, "tema.mp3", mp3.Bytes())

	meta, err := st.ReadAudioMeta("tema.mp3")
	if err != nil {
		t.Fatalf("ReadAudioMeta: %v", err)
	}
	if meta.Title != "Canción Aero" || meta.Artist != "Banda Local" || meta.Album != "Demos 2026" || !strings.HasPrefix(meta.CoverDataURI, "data:image/png;base64,") {
		t.Fatalf("AudioMeta inesperado: %+v", meta)
	}
}

func TestEPUBCBZAndModularBuilder(t *testing.T) {
	st, root := newTestStore(t)

	// 1. EPUB
	var epBuf bytes.Buffer
	ezw := zip.NewWriter(&epBuf)
	addZ := func(zw *zip.Writer, n, c string) { w, _ := zw.Create(n); _, _ = w.Write([]byte(c)) }
	addZ(ezw, "META-INF/container.xml", `<?xml version="1.0"?><container><rootfiles><rootfile full-path="OEBPS/content.opf"/></rootfiles></container>`)
	addZ(ezw, "OEBPS/content.opf", `<?xml version="1.0"?><package><metadata><dc:title>Mi Libro</dc:title><dc:creator>Autor</dc:creator></metadata><manifest><item id="c1" href="ch1.xhtml"/></manifest><spine><itemref idref="c1"/></spine></package>`)
	addZ(ezw, "OEBPS/ch1.xhtml", `<html><head><title>Inicio</title></head><body><h1>Capítulo Uno</h1><p>Texto limpio sin scripts.<script>alert(1)</script></p></body></html>`)
	_ = ezw.Close()
	writeTestFile(t, root, "libro.epub", epBuf.Bytes())

	book, err := st.ReadEPUB("libro.epub")
	if err != nil || book.Title != "Mi Libro" || len(book.Chapters) != 1 || strings.Contains(book.Chapters[0].Text, "alert") {
		t.Fatalf("ReadEPUB inesperado: %+v err=%v", book, err)
	}

	// 2. CBZ
	var cbzBuf bytes.Buffer
	czw := zip.NewWriter(&cbzBuf)
	addZ(czw, "01.png", "\x89PNG\r\n\x1a\n")
	addZ(czw, "02.jpg", "\xFF\xD8\xFF\xD9")
	_ = czw.Close()
	writeTestFile(t, root, "comic.cbz", cbzBuf.Bytes())

	cb, err := st.ListComic("comic.cbz")
	if err != nil || cb.PageCount != 2 {
		t.Fatalf("ListComic: %+v err=%v", cb, err)
	}
	pgBytes, mimeType, err := st.ReadComicPage("comic.cbz", 0)
	if err != nil || mimeType != "image/png" || len(pgBytes) == 0 {
		t.Fatalf("ReadComicPage: mime=%s len=%d err=%v", mimeType, len(pgBytes), err)
	}

	// 3. Constructor modular (H10-04)
	tpl, exported, err := st.SaveModularTemplate(ModularTemplate{
		Name:        "Mi Portal",
		Description: "Combina galería, PDF y pizarra",
		Theme:       "aero",
		Layout:      "stacked",
		Modules:     []string{"files", "gallery", "pdf", "board"},
	}, "mi-portal")
	if err != nil || exported != "mi-portal.fg-template.json" {
		t.Fatalf("SaveModularTemplate: tpl=%+v exp=%q err=%v", tpl, exported, err)
	}
	list, err := st.ListModularTemplates()
	if err != nil || len(list) != 1 {
		t.Fatalf("ListModularTemplates: %+v err=%v", list, err)
	}
	expRes, err := st.ExportModularPageHTML(tpl, "portal.html")
	if err != nil {
		t.Fatalf("ExportModularPageHTML: %v", err)
	}
	htmlData, _, _ := st.ReadBytes(expRes.Entry.RelPath, 1<<20)
	if !strings.Contains(string(htmlData), "Mi Portal") || !strings.Contains(string(htmlData), "mod-board") {
		t.Fatalf("HTML modular inesperado: %s", string(htmlData))
	}
}

func TestDiffTextsAndPngStripMetadata(t *testing.T) {
	st, root := newTestStore(t)
	diff := DiffTexts("uno\ndos\ntres\n", "uno\ndos-edit\ntres\ncuatro\n")
	if len(diff) == 0 {
		t.Fatalf("DiffTexts vacío")
	}
	if _, err := st.HashFile("inexistente.txt"); err == nil {
		t.Fatal("HashFile en inexistente debía fallar")
	}
	pngOrig := []byte{
		0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A,
		0x00, 0x00, 0x00, 0x0D, 'I', 'H', 'D', 'R', 0, 0, 0, 1, 0, 0, 0, 1, 8, 2, 0, 0, 0, 0x90, 0x77, 0x53, 0xDE,
		0x00, 0x00, 0x00, 0x05, 't', 'E', 'X', 't', 'a', 0, 'b', 'c', 'd', 0, 0, 0, 0,
		0x00, 0x00, 0x00, 0x00, 'I', 'E', 'N', 'D', 0xAE, 0x42, 0x60, 0x82,
	}
	writeTestFile(t, root, "img.png", pngOrig)
	meta, err := st.InspectImageMetadata("img.png")
	if err != nil || len(meta.MetadataBlocks) == 0 {
		t.Fatalf("InspectImageMetadata PNG: %+v err=%v", meta, err)
	}
	stripped, err := st.StripImageMetadata("img.png", "img-clean.png")
	if err != nil || stripped.StrippedRelPath != "img-clean.png" || len(stripped.RemainingBlocks) != 0 {
		t.Fatalf("StripImageMetadata PNG: %+v err=%v", stripped, err)
	}
}

func TestPDFUnsupportedEncryptedAndObjStmNeverCorruptOrOverwrite(t *testing.T) {
	st, root := newTestStore(t)
	encPDF := []byte("%PDF-1.7\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n2 0 obj\n<< /Type /Pages /Count 1 /Kids [3 0 R] >>\nendobj\n3 0 obj\n<< /Type /Page /Parent 2 0 R >>\nendobj\ntrailer\n<< /Root 1 0 R /Encrypt 4 0 R >>\n%%EOF\n")
	objStmPDF := []byte("%PDF-1.5\n1 0 obj\n<< /Type /ObjStm /N 1 /First 5 /Length 10 >>\nstream\n1234567890\nendstream\nendobj\n2 0 obj\n<< /Type /XRef /Size 3 >>\nendobj\n%%EOF\n")
	writeTestFile(t, root, "cifrado.pdf", encPDF)
	writeTestFile(t, root, "comprimido.pdf", objStmPDF)
	writeTestFile(t, root, "valido.pdf", makeMinimalPDF(1))

	for _, name := range []string{"cifrado.pdf", "comprimido.pdf"} {
		info, err := st.InspectPDF(name)
		if err != nil {
			t.Fatalf("InspectPDF(%s): %v", name, err)
		}
		if info.UnsupportedReason == "" {
			t.Fatalf("InspectPDF(%s) debía incluir UnsupportedReason FG-104: %+v", name, info)
		}
		if _, err := st.RotatePDF(name, "out-rot.pdf", 90, nil); !errors.Is(err, ErrUnsupportedPDF) {
			t.Fatalf("RotatePDF(%s) esperaba ErrUnsupportedPDF, obtuve %v", name, err)
		}
		if _, err := st.SplitPDF(name, []int{1}, "out-split.pdf"); !errors.Is(err, ErrUnsupportedPDF) {
			t.Fatalf("SplitPDF(%s) esperaba ErrUnsupportedPDF, obtuve %v", name, err)
		}
		if _, err := st.MergePDFs([]string{"valido.pdf", name}, "out-merge.pdf"); !errors.Is(err, ErrUnsupportedPDF) {
			t.Fatalf("MergePDFs(%s) esperaba ErrUnsupportedPDF, obtuve %v", name, err)
		}
	}
	// Ningún archivo roto debe haberse creado y los originales deben seguir byte a byte idénticos.
	for _, out := range []string{"out-rot.pdf", "out-split.pdf", "out-merge.pdf"} {
		if _, err := st.Stat(out); err == nil {
			t.Fatalf("se creó un archivo de salida roto %s pese al error", out)
		}
	}
	gotEnc, _, _ := st.ReadBytes("cifrado.pdf", 1<<20)
	if !bytes.Equal(gotEnc, encPDF) {
		t.Fatal("el PDF cifrado original fue modificado")
	}
	gotObj, _, _ := st.ReadBytes("comprimido.pdf", 1<<20)
	if !bytes.Equal(gotObj, objStmPDF) {
		t.Fatal("el PDF con ObjStm original fue modificado")
	}
}

func TestXLSXFormulasShowCachedValuesAndPreserveFormulasOnEdit(t *testing.T) {
	st, root := newTestStore(t)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, content string) {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(content))
	}
	add("xl/workbook.xml", `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Hoja1" sheetId="1" r:id="rId1"/></sheets></workbook>`)
	add("xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`)
	add("xl/worksheets/sheet1.xml", `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData><row r="1"><c r="A1"><v>10</v></c><c r="A2"><v>20</v></c><c r="A3"><f>SUM(A1:A2)</f><v>30</v></c></row></sheetData></worksheet>`)
	_ = zw.Close()
	writeTestFile(t, root, "planilla.xlsx", buf.Bytes())

	wb, err := st.ReadXLSX("planilla.xlsx")
	if err != nil {
		t.Fatalf("ReadXLSX: %v", err)
	}
	if !wb.HasFormulas || wb.FormulaNote == "" {
		t.Fatalf("ReadXLSX debía detectar fórmulas y emitir FormulaNote: %+v", wb)
	}
	a3 := wb.Sheets[0].Rows[0][2]
	if !a3.HasFormula || a3.Formula != "SUM(A1:A2)" || a3.Value != "30" {
		t.Fatalf("celda fórmula inesperada: %+v", a3)
	}

	// Editar celda normal A1 conserva intacta la fórmula en A3 y su valor cacheado.
	if _, err := st.EditXLSXCells("planilla.xlsx", []XLSXCellEdit{{SheetIndex: 0, CellRef: "A1", Value: "15"}}, wb.Version, "test"); err != nil {
		t.Fatalf("EditXLSXCells A1: %v", err)
	}
	wb2, err := st.ReadXLSX("planilla.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	if wb2.Sheets[0].Rows[0][0].Value != "15" || wb2.Sheets[0].Rows[0][2].Formula != "SUM(A1:A2)" || wb2.Sheets[0].Rows[0][2].Value != "30" {
		t.Fatalf("fórmula no conservada tras editar A1: %+v", wb2.Sheets[0].Rows[0])
	}

	// Intentar sobrescribir la celda fórmula A3 devuelve ErrFormulaProtected y no la pisa.
	if _, err := st.EditXLSXCells("planilla.xlsx", []XLSXCellEdit{{SheetIndex: 0, CellRef: "A3", Value: "999"}}, wb2.Version, "test"); !errors.Is(err, ErrFormulaProtected) {
		t.Fatalf("editar celda con fórmula esperaba ErrFormulaProtected, obtuve %v", err)
	}
	wb3, _ := st.ReadXLSX("planilla.xlsx")
	if wb3.Sheets[0].Rows[0][2].Formula != "SUM(A1:A2)" {
		t.Fatalf("la fórmula de A3 fue destruida: %+v", wb3.Sheets[0].Rows[0][2])
	}
}
