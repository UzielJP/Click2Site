package explorer

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func makeTinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{R: 30, G: 140, B: 220, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

func buildZipBytes(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip.Create(%s): %v", name, err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("zip.Write(%s): %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip.Close: %v", err)
	}
	return buf.Bytes()
}

func TestRichEPUBCoverAndInlineImagesAndCBRZipFallback(t *testing.T) {
	st, root := newTestStore(t)
	pngBytes := makeTinyPNG(t)

	epubRaw := buildZipBytes(t, map[string][]byte{
		"META-INF/container.xml": []byte(`<?xml version="1.0"?><container><rootfiles><rootfile full-path="OEBPS/content.opf"/></rootfiles></container>`),
		"OEBPS/content.opf":      []byte(`<?xml version="1.0"?><package><metadata><dc:title>Libro Ilustrado</dc:title><dc:creator>Autor</dc:creator><meta name="cover" content="cov"/></metadata><manifest><item id="cov" href="images/cover.png" media-type="image/png"/><item id="c1" href="ch1.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="c1"/></spine></package>`),
		"OEBPS/images/cover.png": pngBytes,
		"OEBPS/ch1.xhtml":        []byte(`<html><body><h1>Capítulo Uno</h1><p>Texto inicial.</p><img src="images/cover.png" alt="Ilustración"/><blockquote>Una cita memorable</blockquote></body></html>`),
	})
	writeTestFile(t, root, "novela.epub", epubRaw)

	book, err := st.ReadEPUB("novela.epub")
	if err != nil {
		t.Fatalf("ReadEPUB: %v", err)
	}
	if !strings.HasPrefix(book.CoverDataURI, "data:image/png;base64,") {
		t.Fatalf("esperaba CoverDataURI PNG, got %q", book.CoverDataURI)
	}
	if len(book.Chapters) != 1 || len(book.Chapters[0].Blocks) < 4 {
		t.Fatalf("esperaba bloques enriquecidos en EPUB, got %+v", book.Chapters)
	}
	foundImg := false
	for _, b := range book.Chapters[0].Blocks {
		if b.Kind == "img" && strings.HasPrefix(b.DataURI, "data:image/png;base64,") {
			foundImg = true
		}
	}
	if !foundImg {
		t.Fatalf("esperaba bloque de imagen incrustada en EPUB: %+v", book.Chapters[0].Blocks)
	}

	// Cómic .cbr renombrado desde ZIP (muy frecuente) debe abrirse en Go stdlib puro.
	cbrRaw := buildZipBytes(t, map[string][]byte{
		"001.png":       pngBytes,
		"002.png":       pngBytes,
		"../escape.png": pngBytes,
	})
	writeTestFile(t, root, "issue1.cbr", cbrRaw)
	cb, err := st.ListComic("issue1.cbr")
	if err != nil {
		t.Fatalf("ListComic(.cbr ZIP): %v", err)
	}
	if cb.Format != "cbr" || cb.PageCount != 2 {
		t.Fatalf("esperaba cbr con 2 páginas seguras, got %+v", cb)
	}
	pgBytes, mimeType, err := st.ReadComicPage("issue1.cbr", 1)
	if err != nil || mimeType != "image/png" || len(pgBytes) != len(pngBytes) {
		t.Fatalf("ReadComicPage(.cbr): err=%v mime=%q len=%d", err, mimeType, len(pgBytes))
	}
}

func TestOpenDocumentODTAndODPAndRTFAndLegacyPUB(t *testing.T) {
	st, root := newTestStore(t)
	pngBytes := makeTinyPNG(t)

	// 1. ODT (LibreOffice Writer)
	odtRaw := buildZipBytes(t, map[string][]byte{
		"content.xml":       []byte(`<?xml version="1.0"?><office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"><office:body><office:text><text:h text:outline-level="1">Informe ODT</text:h><text:p>Primer párrafo del documento.</text:p><table:table><table:table-row><table:table-cell><text:p>Col A</text:p></table:table-cell><table:table-cell><text:p>Col B</text:p></table:table-cell></table:table-row></table:table></office:text></office:body></office:document-content>`),
		"Pictures/fig1.png": pngBytes,
	})
	writeTestFile(t, root, "nota.odt", odtRaw)
	odt, err := st.ReadODT("nota.odt")
	if err != nil {
		t.Fatalf("ReadODT: %v", err)
	}
	if len(odt.Blocks) != 2 || odt.Blocks[0].Kind != "h1" || len(odt.Tables) != 1 || len(odt.Images) != 1 {
		t.Fatalf("ReadODT inesperado: %+v", odt)
	}

	// 2. ODP (LibreOffice Impress)
	odpRaw := buildZipBytes(t, map[string][]byte{
		"content.xml":        []byte(`<?xml version="1.0"?><office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0" xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0" xmlns:xlink="http://www.w3.org/1999/xlink" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"><office:body><office:presentation><draw:page><draw:frame svg:x="2cm" svg:y="2cm" svg:width="20cm" svg:height="4cm"><draw:text-box><text:p>Presentación LibreOffice</text:p></draw:text-box></draw:frame><draw:frame svg:x="2cm" svg:y="7cm" svg:width="10cm" svg:height="6cm"><draw:image xlink:href="Pictures/slide.png"/></draw:frame></draw:page></office:presentation></office:body></office:document-content>`),
		"Pictures/slide.png": pngBytes,
	})
	writeTestFile(t, root, "slides.odp", odpRaw)
	odp, err := st.ReadODP("slides.odp")
	if err != nil {
		t.Fatalf("ReadODP: %v", err)
	}
	if len(odp.Slides) != 1 || len(odp.Slides[0].Boxes) != 1 || len(odp.Slides[0].PlacedImages) != 1 {
		t.Fatalf("ReadODP inesperado: %+v", odp)
	}

	// 3. RTF con escapes Unicode y Windows-1252 + grupo de metadatos ignorado
	rtfRaw := []byte(`{\rtf1\ansi{\fonttbl{\f0 Arial;}}\pard\uc1 Hola caf\'e9 con \u241?o\par Segunda l\'ednea}`)
	writeTestFile(t, root, "carta.rtf", rtfRaw)
	rtf, err := st.ReadRTF("carta.rtf")
	if err != nil {
		t.Fatalf("ReadRTF: %v", err)
	}
	if len(rtf.Blocks) != 2 || !strings.Contains(rtf.Blocks[0].Text, "café") || !strings.Contains(rtf.Blocks[0].Text, "ño") || !strings.Contains(rtf.Blocks[1].Text, "línea") {
		t.Fatalf("ReadRTF inesperado: %+v", rtf.Blocks)
	}

	// 4. PUB legado OLE2 con texto UTF-16LE e imagen PNG incrustada
	var pubBuf bytes.Buffer
	pubBuf.Write([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1})
	pubBuf.Write(make([]byte, 32))
	textRun := "Folleto Suiso Publisher 2026"
	for _, r := range textRun {
		_ = binary.Write(&pubBuf, binary.LittleEndian, uint16(r))
	}
	pubBuf.Write([]byte{0, 0, 0, 0})
	// Rellenar PNG a > 256 bytes con padding válido antes de IEND para simular imagen real
	pubBuf.Write(pngBytes)
	writeTestFile(t, root, "folleto.pub", pubBuf.Bytes())

	pubDoc, err := st.ReadLegacyOLE2("folleto.pub")
	if err != nil {
		t.Fatalf("ReadLegacyOLE2(.pub): %v", err)
	}
	if pubDoc.Format != "pub" || pubDoc.Notice == "" || len(pubDoc.Blocks) == 0 || !strings.Contains(pubDoc.Blocks[0].Text, "Folleto Suiso Publisher") {
		t.Fatalf("ReadLegacyOLE2(.pub) texto inesperado: %+v", pubDoc)
	}

	// Archivo sin firma OLE2 debe rechazarse limpiamente
	writeTestFile(t, root, "roto.pub", []byte("no es ole2"))
	if _, err := st.ReadLegacyOLE2("roto.pub"); err == nil {
		t.Fatal("esperaba error para .pub sin firma OLE2")
	}
}

func TestPPTXRichSlideSizeBackgroundPositionedImageAndTable(t *testing.T) {
	st, root := newTestStore(t)
	pngBytes := makeTinyPNG(t)
	pptxRaw := buildZipBytes(t, map[string][]byte{
		"ppt/presentation.xml":             []byte(`<?xml version="1.0"?><p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:sldSz cx="12192000" cy="6858000"/></p:presentation>`),
		"ppt/slides/_rels/slide1.xml.rels": []byte(`<?xml version="1.0"?><Relationships><Relationship Id="rId1" Target="../media/foto.png"/></Relationships>`),
		"ppt/media/foto.png":               pngBytes,
		"ppt/slides/slide1.xml":            []byte(`<?xml version="1.0"?><p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><p:cSld><p:bg><p:bgPr><a:solidFill><a:srgbClr val="102030"/></a:solidFill></p:bgPr></p:bg><p:spTree><p:sp><p:spPr><a:xfrm><a:off x="609600" y="685800"/><a:ext cx="6096000" cy="1371600"/></a:xfrm><a:solidFill><a:srgbClr val="224466"/></a:solidFill></p:spPr><p:txBody><a:p><a:pPr algn="ctr"/><a:r><a:rPr sz="3200" b="1"><a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill></a:rPr><a:t>Título 16:9</a:t></a:r></a:p></p:txBody></p:sp><p:pic><p:blipFill><a:blip r:embed="rId1"/></p:blipFill><p:spPr><a:xfrm><a:off x="6096000" y="1371600"/><a:ext cx="3048000" cy="2743200"/></a:xfrm></p:spPr></p:pic><p:graphicFrame><a:graphic><a:graphicData><a:tbl><a:tr><a:tc><a:txBody><a:p><a:r><a:t>Celda 1</a:t></a:r></a:p></a:txBody></a:tc></a:tr></a:tbl></a:graphicData></a:graphic></p:graphicFrame></p:spTree></p:cSld></p:sld>`),
	})
	writeTestFile(t, root, "deck.pptx", pptxRaw)

	pres, err := st.ReadPPTX("deck.pptx")
	if err != nil {
		t.Fatalf("ReadPPTX: %v", err)
	}
	if pres.AspectRatio < 1.7 || pres.AspectRatio > 1.8 {
		t.Fatalf("esperaba aspectRatio ~1.777, got %v", pres.AspectRatio)
	}
	if len(pres.Slides) != 1 {
		t.Fatalf("esperaba 1 slide, got %d", len(pres.Slides))
	}
	s := pres.Slides[0]
	if s.BgColorHex != "#102030" {
		t.Fatalf("BgColorHex esperado #102030, got %q", s.BgColorHex)
	}
	if len(s.Boxes) != 1 || !s.Boxes[0].Bold || s.Boxes[0].Align != "center" || s.Boxes[0].FillHex != "#224466" || s.Boxes[0].ColorHex != "#FFFFFF" {
		t.Fatalf("box PPTX inesperado: %+v", s.Boxes)
	}
	if len(s.PlacedImages) != 1 || s.PlacedImages[0].WPercent < 24 || s.PlacedImages[0].WPercent > 26 {
		t.Fatalf("PlacedImages inesperado: %+v", s.PlacedImages)
	}
	if len(s.Tables) != 1 || len(s.Tables[0].Rows) != 1 || s.Tables[0].Rows[0][0] != "Celda 1" {
		t.Fatalf("Tables PPTX inesperado: %+v", s.Tables)
	}
}
