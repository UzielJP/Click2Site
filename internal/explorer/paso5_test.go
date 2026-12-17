package explorer

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// makeObjStmAndXRefPDF construye un PDF 1.5 válido cuyo Catalog, Pages y 2 objetos Page
// viven comprimidos dentro de un /Type /ObjStm (/Filter /FlateDecode) y cuya tabla de
// referencias cruzadas es un /Type /XRef stream también comprimido con compress/zlib.
func makeObjStmAndXRefPDF(t *testing.T) []byte {
	t.Helper()
	compressZlib := func(in []byte) []byte {
		var b bytes.Buffer
		zw := zlib.NewWriter(&b)
		if _, err := zw.Write(in); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}

	// Objetos comprimidos dentro de ObjStm (objeto 10):
	// 1 = Catalog, 2 = Pages, 3 = Page 1 (ref stream 5), 4 = Page 2 (ref stream 6).
	compressedBodies := []struct {
		num  int
		body string
	}{
		{1, `<< /Type /Catalog /Pages 2 0 R >>`},
		{2, `<< /Type /Pages /Count 2 /Kids [ 3 0 R 4 0 R ] >>`},
		{3, `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 5 0 R >>`},
		{4, `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 6 0 R >>`},
	}

	var hdr strings.Builder
	var payload bytes.Buffer
	for i, obj := range compressedBodies {
		if i > 0 {
			hdr.WriteByte(' ')
		}
		fmt.Fprintf(&hdr, "%d %d", obj.num, payload.Len())
		payload.WriteString(obj.body)
		payload.WriteByte('\n')
	}
	hdr.WriteByte('\n')
	firstOff := hdr.Len()
	var fullObjStm bytes.Buffer
	fullObjStm.WriteString(hdr.String())
	fullObjStm.Write(payload.Bytes())
	zObjStm := compressZlib(fullObjStm.Bytes())

	var out bytes.Buffer
	out.WriteString("%PDF-1.5\n%\xE2\xE3\xCF\xD3\n")

	// Streams de contenido top-level 5 y 6.
	c1 := "BT /F1 12 Tf 72 720 Td (ObjStm Pagina 1) Tj ET"
	c2 := "BT /F1 12 Tf 72 720 Td (ObjStm Pagina 2) Tj ET"
	fmt.Fprintf(&out, "5 0 obj\n<< /Length %d >>\nstream\n%s\nendstream\nendobj\n", len(c1), c1)
	fmt.Fprintf(&out, "6 0 obj\n<< /Length %d >>\nstream\n%s\nendstream\nendobj\n", len(c2), c2)

	// Objeto 10: /Type /ObjStm comprimido con zlib.
	fmt.Fprintf(&out, "10 0 obj\n<< /Type /ObjStm /N %d /First %d /Filter /FlateDecode /Length %d >>\nstream\n",
		len(compressedBodies), firstOff, len(zObjStm))
	out.Write(zObjStm)
	out.WriteString("\nendstream\nendobj\n")

	// Objeto 11: /Type /XRef stream con /Root 1 0 R y /Size 12.
	xrefPos := out.Len()
	zXRef := compressZlib([]byte{0, 0, 0, 0})
	fmt.Fprintf(&out, "11 0 obj\n<< /Type /XRef /Size 12 /Root 1 0 R /W [1 2 1] /Filter /FlateDecode /Length %d >>\nstream\n", len(zXRef))
	out.Write(zXRef)
	out.WriteString("\nendstream\nendobj\n")
	fmt.Fprintf(&out, "startxref\n%d\n%%%%EOF\n", xrefPos)
	return out.Bytes()
}

func TestPDFObjStmAndXRefStreamWithZlibInspectRotateSplitAndMerge(t *testing.T) {
	st, root := newTestStore(t)
	orig := makeObjStmAndXRefPDF(t)
	classic := makeMinimalPDF(1)
	writeTestFile(t, root, "pdf15.pdf", orig)
	writeTestFile(t, root, "clasico.pdf", classic)

	// 1. InspectPDF decodifica /ObjStm con compress/zlib y encuentra las 2 páginas sin error FG-104.
	info, err := st.InspectPDF("pdf15.pdf")
	if err != nil {
		t.Fatalf("InspectPDF(pdf15.pdf): %v", err)
	}
	if !info.UsesObjectStream || !info.UsesXRefStream || info.PageCount != 2 || info.UnsupportedReason != "" {
		t.Fatalf("InspectPDF(pdf15.pdf) inesperado: %+v", info)
	}

	// 2. RotatePDF reconstruye un PDF clásico válido con página 1 rotada 90° sin tocar el original.
	rotRes, err := st.RotatePDF("pdf15.pdf", "pdf15-rot.pdf", 90, []int{1})
	if err != nil {
		t.Fatalf("RotatePDF(pdf15.pdf): %v", err)
	}
	rotInfo, err := st.InspectPDF(rotRes.Entry.RelPath)
	if err != nil || rotInfo.PageCount != 2 || rotInfo.Pages[0].Rotation != 90 || rotInfo.Pages[1].Rotation != 0 {
		t.Fatalf("PDF rotado desde ObjStm inesperado: %+v err=%v", rotInfo, err)
	}

	// 3. SplitPDF extrae página 2 del PDF 1.5 -> 1 página válida.
	spRes, err := st.SplitPDF("pdf15.pdf", []int{2}, "pdf15-p2.pdf")
	if err != nil {
		t.Fatalf("SplitPDF(pdf15.pdf): %v", err)
	}
	spInfo, err := st.InspectPDF(spRes.Entry.RelPath)
	if err != nil || spInfo.PageCount != 1 {
		t.Fatalf("PDF separado desde ObjStm inesperado: %+v err=%v", spInfo, err)
	}

	// 4. MergePDFs une PDF 1.5 (ObjStm, 2 págs) + clásico (1 pág) -> 3 páginas válidas.
	mgRes, err := st.MergePDFs([]string{"pdf15.pdf", "clasico.pdf"}, "pdf15-unido.pdf")
	if err != nil {
		t.Fatalf("MergePDFs(pdf15+clasico): %v", err)
	}
	mgInfo, err := st.InspectPDF(mgRes.Entry.RelPath)
	if err != nil || mgInfo.PageCount != 3 {
		t.Fatalf("PDF unido con ObjStm inesperado: %+v err=%v", mgInfo, err)
	}

	// 5. El archivo original permanece byte a byte intacto.
	after, _, _ := st.ReadBytes("pdf15.pdf", MaxSaveBytes)
	if !bytes.Equal(orig, after) {
		t.Fatal("el PDF 1.5 original fue modificado")
	}

	// 6. Un /ObjStm con filtro no soportado (/Crypt) debe seguir devolviendo ErrUnsupportedPDF.
	badFilter := []byte("%PDF-1.5\n1 0 obj\n<< /Type /ObjStm /N 1 /First 4 /Filter /Crypt /Length 6 >>\nstream\n123456\nendstream\nendobj\n%%EOF\n")
	writeTestFile(t, root, "crypt-filter.pdf", badFilter)
	if _, err := st.RotatePDF("crypt-filter.pdf", "no-crear.pdf", 90, nil); !errors.Is(err, ErrUnsupportedPDF) {
		t.Fatalf("ObjStm con /Filter /Crypt esperaba ErrUnsupportedPDF, obtuve %v", err)
	}
	if _, err := st.Stat("no-crear.pdf"); err == nil {
		t.Fatal("no debía crearse salida para filtro no soportado")
	}
}

func TestArchiveTarTarGzGzipLimitsAndEPUBSafety(t *testing.T) {
	st, root := newTestStore(t)

	// 1. TAR con archivo normal + symlink inseguro.
	var tarBuf bytes.Buffer
	tw := tar.NewWriter(&tarBuf)
	content := []byte("hola tar")
	_ = tw.WriteHeader(&tar.Header{Name: "docs/hola.txt", Mode: 0o644, Size: int64(len(content))})
	_, _ = tw.Write(content)
	_ = tw.WriteHeader(&tar.Header{Name: "link-malo", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"})
	_ = tw.Close()
	writeTestFile(t, root, "paquete.tar", tarBuf.Bytes())

	tarList, err := st.ListArchive("paquete.tar")
	if err != nil {
		t.Fatalf("ListArchive(.tar): %v", err)
	}
	if tarList.Format != "tar" || tarList.TotalFiles != 2 || tarList.UnsafeCount != 1 || len(tarList.Warnings) == 0 {
		t.Fatalf("ListArchive(.tar) inesperado: %+v", tarList)
	}

	// 2. TAR.GZ (.tgz).
	var tgzBuf bytes.Buffer
	gw := gzip.NewWriter(&tgzBuf)
	_, _ = gw.Write(tarBuf.Bytes())
	_ = gw.Close()
	writeTestFile(t, root, "paquete.tgz", tgzBuf.Bytes())

	tgzList, err := st.ListArchive("paquete.tgz")
	if err != nil || tgzList.Format != "tar.gz" || tgzList.UnsafeCount != 1 {
		t.Fatalf("ListArchive(.tgz) inesperado: %+v err=%v", tgzList, err)
	}

	// 3. Archivo .gz simple.
	var gzBuf bytes.Buffer
	sgw := gzip.NewWriter(&gzBuf)
	sgw.Name = "registro.log"
	_, _ = sgw.Write([]byte("linea 1\n"))
	_ = sgw.Close()
	writeTestFile(t, root, "registro.log.gz", gzBuf.Bytes())

	gzList, err := st.ListArchive("registro.log.gz")
	if err != nil || gzList.Format != "gz" || len(gzList.Entries) != 1 || gzList.Entries[0].Name != "registro.log" {
		t.Fatalf("ListArchive(.gz) inesperado: %+v err=%v", gzList, err)
	}

	// 4. ExtractZip devuelve errores tipados ErrArchiveUnsafeEntry y ErrArchiveLimitExceeded.
	var badZip bytes.Buffer
	zw := zip.NewWriter(&badZip)
	w, _ := zw.Create("../escape.txt")
	_, _ = w.Write([]byte("x"))
	_ = zw.Close()
	writeTestFile(t, root, "slip.zip", badZip.Bytes())
	if _, err := st.ExtractZip("slip.zip", "dest", ExtractOptions{}); !errors.Is(err, ErrArchiveUnsafeEntry) {
		t.Fatalf("ExtractZip Zip Slip esperaba ErrArchiveUnsafeEntry, obtuve %v", err)
	}

	var manyZip bytes.Buffer
	mzw := zip.NewWriter(&manyZip)
	for i := 0; i < 4; i++ {
		fw, _ := mzw.Create(fmt.Sprintf("f%d.txt", i))
		_, _ = fw.Write([]byte("ok"))
	}
	_ = mzw.Close()
	writeTestFile(t, root, "muchos.zip", manyZip.Bytes())
	if _, err := st.ExtractZip("muchos.zip", "dest-many", ExtractOptions{MaxFiles: 2}); !errors.Is(err, ErrArchiveLimitExceeded) {
		t.Fatalf("ExtractZip con MaxFiles=2 esperaba ErrArchiveLimitExceeded, obtuve %v", err)
	}

	// 5. APK con AndroidManifest.xml dañado da aviso honesto sin pánico.
	var badAPK bytes.Buffer
	azw := zip.NewWriter(&badAPK)
	aw, _ := azw.Create("AndroidManifest.xml")
	_, _ = aw.Write([]byte("no-es-axml"))
	_ = azw.Close()
	writeTestFile(t, root, "corrupto.apk", badAPK.Bytes())
	apkList, err := st.ListArchive("corrupto.apk")
	if err != nil || apkList.APKSummary == nil || !apkList.APKSummary.HasManifest || !strings.Contains(apkList.APKSummary.Note, "AXML") {
		t.Fatalf("APK dañado inesperado: %+v err=%v", apkList, err)
	}

	// 6. EPUB sin manifiesto OPF devuelve error claro en español.
	var emptyEpub bytes.Buffer
	ezw := zip.NewWriter(&emptyEpub)
	ew, _ := ezw.Create("mimetype")
	_, _ = ew.Write([]byte("application/epub+zip"))
	_ = ezw.Close()
	writeTestFile(t, root, "vacio.epub", emptyEpub.Bytes())
	if _, err := st.ReadEPUB("vacio.epub"); err == nil || !strings.Contains(err.Error(), "OPF") {
		t.Fatalf("EPUB sin OPF esperaba error claro, obtuve %v", err)
	}
}
