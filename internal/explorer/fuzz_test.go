package explorer

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func FuzzPDFParser(f *testing.F) {
	f.Add(makeMinimalPDF(1))
	f.Add(makeMinimalPDF(2))
	f.Add([]byte("%PDF-1.4\n%%EOF\n"))
	f.Add([]byte("%PDF-1.7\n1 0 obj << /Encrypt 2 0 R >> endobj\n"))
	f.Add([]byte("not a pdf"))

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 256*1024 {
			return
		}
		info, err := inspectPDFBytes("fuzz.pdf", data)
		if err == nil {
			if info.PageCount < 0 {
				t.Fatalf("PageCount negativo: %d", info.PageCount)
			}
			_ = validatePDFBytes(data)
		}
		objs := parsePDFObjects(data)
		_ = collectOrderedPageObjNums(objs, data)
		_ = findLastStartXRef(data)
		_ = findLastRootRef(data)
	})
}

func FuzzOOXMLParsers(f *testing.F) {
	f.Add([]byte(`<worksheet><sheetData><row r="1"><c r="A1"><v>42</v></c></row></sheetData></worksheet>`))
	f.Add([]byte(`<w:document><w:body><w:p><w:r><w:t>Hola</w:t></w:r></w:p></w:body></w:document>`))
	f.Add([]byte(`<p:sld><p:cSld><p:spTree><p:sp><p:txBody><a:p><a:r><a:t>Slide</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:sld>`))
	f.Add([]byte("PK\x03\x04broken"))

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 128*1024 {
			return
		}
		_, _, _ = parseXLSXSheetXML(data, []string{"s0", "s1"})
		_, _, _ = parseDOCXDocumentXML(data)
		_ = parsePPTXSlideXML(data)
		_ = validateOOXMLZip(data)
		if zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err == nil {
			files := indexZipFiles(zr.File)
			_, _ = parseXLSXWorkbookSheets(files)
			_ = listPPTXSlidePaths(files)
		}
	})
}

func FuzzZipArchiveParser(f *testing.F) {
	var valid bytes.Buffer
	zw := zip.NewWriter(&valid)
	w, _ := zw.Create("hola.txt")
	_, _ = w.Write([]byte("contenido"))
	_ = zw.Close()
	f.Add(valid.Bytes(), "hola.txt")
	f.Add([]byte("PK\x03\x04"), "../evil.txt")
	f.Add([]byte{}, "C:\\Windows\\win.ini")

	f.Fuzz(func(t *testing.T, data []byte, name string) {
		if len(data) > 64*1024 {
			return
		}
		_, _ = validateArchiveEntryName(name, int64(len(data)), int64(len(data)), 1<<20)

		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return
		}
		for _, zf := range zr.File {
			_, _ = validateArchiveEntryName(zf.Name, int64(zf.UncompressedSize64), int64(zf.CompressedSize64), 1<<20)
		}
		tmp := t.TempDir()
		zipPath := filepath.Join(tmp, "in.zip")
		if err := os.WriteFile(zipPath, data, 0o644); err != nil {
			return
		}
		st, err := Open(Options{Root: tmp, MetaDir: t.TempDir()})
		if err != nil {
			return
		}
		_, _ = st.ListArchive("in.zip")
		_, _ = st.ExtractZip("in.zip", "out", ExtractOptions{
			MaxFiles:      32,
			MaxTotalBytes: 256 * 1024,
			MaxFileBytes:  64 * 1024,
		})
	})
}

func FuzzAPKBinaryManifestAXML(f *testing.F) {
	f.Add(buildTestAXML("com.test.app", "1.0", []string{"android.permission.INTERNET"}))
	f.Add([]byte{0x03, 0x00, 0x08, 0x00, 0x08, 0x00, 0x00, 0x00})
	f.Add([]byte{0x03, 0x00, 0x08, 0x00, 0xFF, 0xFF, 0xFF, 0x7F})
	f.Add([]byte("not axml"))

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 128*1024 {
			return
		}
		_, _ = ParseAndroidBinaryManifest(data)
	})
}

func FuzzAudioID3Parser(f *testing.F) {
	f.Add([]byte("TIT2\x00\x00\x00\x05\x00\x00\x03Hola"))
	f.Add([]byte("APIC\x00\x00\x00\x12\x00\x00\x00image/png\x00\x03\x00\x89PNG\r\n"))
	f.Add([]byte("TAGTitulo                        Artista                       Album                         2026"))
	f.Add([]byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF})

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 128*1024 {
			return
		}
		var m3, m4 AudioMeta
		parseID3v2Frames(data, 3, &m3)
		parseID3v2Frames(data, 4, &m4)
		_ = decodeID3Text(data)
		_ = decodeID3APIC(data)
	})
}

func FuzzEPUBAndCBZParsers(f *testing.F) {
	f.Add([]byte(`<package><metadata><dc:title>Libro</dc:title></metadata><manifest><item id="c1" href="c1.xhtml"/></manifest><spine><itemref idref="c1"/></spine></package>`))
	f.Add([]byte(`<html><body><h1>Capítulo</h1><p>Texto &amp; más</p></body></html>`))
	f.Add([]byte("PK\x03\x04invalid"))

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 64*1024 {
			return
		}
		_, _, _, _ = parseEPUBOpf(data, "OEBPS")
		_ = stripHTMLToReadableText(string(data))
		_ = parseRTFToPlainText(string(data))
		_, _ = parseODTContentXML(data)
		_ = extractReadableOLEText(data, 20)

		if zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err == nil {
			files := indexZipFiles(zr.File)
			_ = findEPUBOpfPath(files)
		}
	})
}
