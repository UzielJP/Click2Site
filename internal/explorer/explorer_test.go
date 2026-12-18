package explorer

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	root := t.TempDir()
	meta := t.TempDir()
	st, err := Open(Options{Root: root, MetaDir: meta})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return st, root
}

func writeTestFile(t *testing.T, root, rel string, data []byte) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestExplorerListDoesNotModifyFolder(t *testing.T) {
	st, root := newTestStore(t)
	writeTestFile(t, root, "nota.txt", []byte("hola mundo"))
	writeTestFile(t, root, "sub/foto.png", []byte("png"))

	beforeEntries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}

	res, err := st.List("", ListOptions{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if res.Total != 2 || len(res.Entries) != 2 {
		t.Fatalf("esperaba 2 entradas, obtuve total=%d len=%d", res.Total, len(res.Entries))
	}
	if !res.Entries[0].IsDir || res.Entries[0].Name != "sub" {
		t.Fatalf("las carpetas deben listarse primero: %+v", res.Entries)
	}
	if res.Entries[1].Name != "nota.txt" || res.Entries[1].ViewerID != "text" {
		t.Fatalf("entrada inesperada: %+v", res.Entries[1])
	}

	subRes, err := st.List("sub", ListOptions{})
	if err != nil {
		t.Fatalf("List sub: %v", err)
	}
	if len(subRes.Entries) != 1 || subRes.Entries[0].RelPath != "sub/foto.png" {
		t.Fatalf("subcarpeta inesperada: %+v", subRes.Entries)
	}

	afterEntries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(beforeEntries) != len(afterEntries) {
		t.Fatalf("abrir y navegar modificó la carpeta: antes=%d después=%d", len(beforeEntries), len(afterEntries))
	}
}

func TestExplorerViewerClassificationAndUnsupportedFormat(t *testing.T) {
	st, root := newTestStore(t)
	writeTestFile(t, root, "foto.jpg", []byte{0xFF, 0xD8, 0xFF, 0xD9})
	writeTestFile(t, root, "doc.pdf", []byte("%PDF-1.4"))
	writeTestFile(t, root, "pagina.html", []byte("<h1>x</h1>"))
	writeTestFile(t, root, "vector.svg", []byte("<svg></svg>"))
	writeTestFile(t, root, "raro.xyzbin", []byte{0x00, 0x01, 0x02, 0x03})

	for rel, want := range map[string]struct {
		viewer   string
		viewable bool
		isolated bool
	}{
		"foto.jpg":    {"image", true, false},
		"doc.pdf":     {"pdf", true, false},
		"pagina.html": {"isolated-web", true, true},
		"vector.svg":  {"isolated-web", true, true},
		"raro.xyzbin": {"unsupported", false, false},
	} {
		e, err := st.Stat(rel)
		if err != nil {
			t.Fatalf("Stat(%s): %v", rel, err)
		}
		if e.ViewerID != want.viewer || e.Viewable != want.viewable || e.Isolated != want.isolated {
			t.Errorf("%s => got (viewer=%s viewable=%v isolated=%v), want %+v", rel, e.ViewerID, e.Viewable, e.Isolated, want)
		}
		if rel == "raro.xyzbin" && (e.Size != 4 || e.ModTime == "" || e.Name != "raro.xyzbin") {
			t.Errorf("FG-104 metadatos incompletos para formato no visible: %+v", e)
		}
	}
}

func TestExplorerSearchAndSort(t *testing.T) {
	st, root := newTestStore(t)
	writeTestFile(t, root, "a.txt", []byte("123456"))
	writeTestFile(t, root, "profundo/nivel2/informe-final.pdf", []byte("%PDF-1.4"))
	writeTestFile(t, root, "profundo/otro.md", []byte("# hola"))
	writeTestFile(t, root, "z.bin", []byte("1"))

	// Ajustar fechas para probar orden por fecha.
	now := time.Now()
	_ = os.Chtimes(filepath.Join(root, "a.txt"), now.Add(-2*time.Hour), now.Add(-2*time.Hour))
	_ = os.Chtimes(filepath.Join(root, "z.bin"), now.Add(-1*time.Minute), now.Add(-1*time.Minute))

	// Buscar por nombre en subcarpetas (FG-103).
	res, err := st.Search(context.Background(), SearchOptions{Query: "informe"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if res.Total != 1 || res.Entries[0].RelPath != "profundo/nivel2/informe-final.pdf" {
		t.Fatalf("Search nombre: %+v", res.Entries)
	}

	// Buscar por extensión en subcarpetas.
	resExt, err := st.Search(context.Background(), SearchOptions{Ext: "pdf"})
	if err != nil {
		t.Fatalf("Search ext: %v", err)
	}
	if resExt.Total != 1 || resExt.Entries[0].Ext != ".pdf" {
		t.Fatalf("Search ext pdf: %+v", resExt.Entries)
	}

	// Orden por tamaño descendente en raíz (carpetas primero, luego archivos de mayor a menor).
	sortedSize, err := st.List("", ListOptions{SortBy: "size", Desc: true})
	if err != nil {
		t.Fatal(err)
	}
	if sortedSize.Entries[1].Name != "a.txt" || sortedSize.Entries[2].Name != "z.bin" {
		t.Fatalf("orden tamaño desc inesperado: %+v", sortedSize.Entries)
	}

	// Orden por fecha descendente.
	sortedDate, err := st.List("", ListOptions{SortBy: "date", Desc: true})
	if err != nil {
		t.Fatal(err)
	}
	if sortedDate.Entries[1].Name != "z.bin" || sortedDate.Entries[2].Name != "a.txt" {
		t.Fatalf("orden fecha desc inesperado: %+v", sortedDate.Entries)
	}
}

func TestExplorerCopyMoveRenameConflicts(t *testing.T) {
	st, root := newTestStore(t)
	writeTestFile(t, root, "uno.txt", []byte("version uno"))
	writeTestFile(t, root, "dos.txt", []byte("version dos"))

	// Copiar sobre existente sin overwrite devuelve ErrConflict.
	ci, err := st.Copy("uno.txt", "dos.txt", false)
	if !errors.Is(err, ErrConflict) || !ci.Exists || ci.TargetRelPath != "dos.txt" {
		t.Fatalf("esperaba ErrConflict, obtuve err=%v ci=%+v", err, ci)
	}
	// Con overwrite respalda dos.txt en historial y copia.
	if _, err := st.Copy("uno.txt", "dos.txt", true); err != nil {
		t.Fatalf("Copy overwrite: %v", err)
	}
	data, _, err := st.ReadBytes("dos.txt", 1024)
	if err != nil || string(data) != "version uno" {
		t.Fatalf("contenido tras copy: %q %v", string(data), err)
	}
	hist, err := st.ListHistory("dos.txt")
	if err != nil || len(hist) != 1 {
		t.Fatalf("esperaba respaldo previo en historial al pisar: %+v err=%v", hist, err)
	}

	// Renombrar.
	if _, err := st.Rename("uno.txt", "renombrado.txt", false); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if _, err := st.Stat("uno.txt"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("uno.txt debía dejar de existir tras rename: %v", err)
	}
	if _, err := st.Stat("renombrado.txt"); err != nil {
		t.Fatalf("renombrado.txt debía existir: %v", err)
	}
}

func TestExplorerTrashAndRestore(t *testing.T) {
	st, root := newTestStore(t)
	writeTestFile(t, root, "docs/importante.txt", []byte("no perder"))

	item, err := st.Trash("docs/importante.txt")
	if err != nil {
		t.Fatalf("Trash: %v", err)
	}
	if _, err := st.Stat("docs/importante.txt"); !errors.Is(err, ErrNotFound) {
		t.Fatal("el archivo debía salir de la carpeta al ir a papelera")
	}
	trashList, err := st.ListTrash()
	if err != nil || len(trashList) != 1 || trashList[0].ID != item.ID {
		t.Fatalf("ListTrash inesperado: %+v err=%v", trashList, err)
	}

	// Restaurar y comprobar contenido intacto.
	if _, _, err := st.RestoreTrash(item.ID, false); err != nil {
		t.Fatalf("RestoreTrash: %v", err)
	}
	data, _, err := st.ReadBytes("docs/importante.txt", 1024)
	if err != nil || string(data) != "no perder" {
		t.Fatalf("restaurado inválido: %q %v", string(data), err)
	}
}

func TestExplorerLargeFolder10000Files(t *testing.T) {
	st, root := newTestStore(t)
	bigDir := filepath.Join(root, "diezmil")
	if err := os.MkdirAll(bigDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10000; i++ {
		f, err := os.Create(filepath.Join(bigDir, fmt.Sprintf("f-%05d.txt", i)))
		if err != nil {
			t.Fatal(err)
		}
		_ = f.Close()
	}

	page1, err := st.List("diezmil", ListOptions{Offset: 0, Limit: 100})
	if err != nil {
		t.Fatalf("List 10000: %v", err)
	}
	if page1.Total != 10000 || len(page1.Entries) != 100 || !page1.HasMore {
		t.Fatalf("paginación 10k inválida: total=%d len=%d hasMore=%v", page1.Total, len(page1.Entries), page1.HasMore)
	}
	lastPage, err := st.List("diezmil", ListOptions{Offset: 9950, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(lastPage.Entries) != 50 || lastPage.HasMore {
		t.Fatalf("última página inválida: len=%d hasMore=%v", len(lastPage.Entries), lastPage.HasMore)
	}
}

func TestExplorerPathTraversalAndSymlinkEscape(t *testing.T) {
	st, root := newTestStore(t)
	outside := t.TempDir()
	secret := filepath.Join(outside, "secreto.txt")
	if err := os.WriteFile(secret, []byte("top-secret"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []string{
		"..",
		"../secreto.txt",
		"a/../../secreto.txt",
		"a\\..\\..\\secreto.txt",
		"/etc/passwd",
		"/",
		"\\Windows\\win.ini",
		"C:\\Windows\\win.ini",
		"c:rel.txt",
		"\\\\?\\C:\\Windows\\win.ini",
		"\\\\.\\PhysicalDrive0",
		"\\\\server\\share\\file.txt",
		"//server/share",
		"//?/C:/Windows/win.ini",
		"a\x00b.txt",
		"\x00",
		"nota.txt:Zone.Identifier",
	} {
		if _, _, err := st.Resolve(bad); !errors.Is(err, ErrOutsideRoot) {
			t.Errorf("Resolve(%q) debía devolver ErrOutsideRoot, obtuve %v", bad, err)
		}
		if _, _, err := st.ResolveNew(bad); !errors.Is(err, ErrOutsideRoot) {
			t.Errorf("ResolveNew(%q) debía devolver ErrOutsideRoot, obtuve %v", bad, err)
		}
	}

	// Probar symlink hacia afuera (si el SO permite crear symlinks sin privilegios).
	linkPath := filepath.Join(root, "escape")
	if err := os.Symlink(outside, linkPath); err == nil {
		if _, _, err := st.Resolve("escape/secreto.txt"); !errors.Is(err, ErrOutsideRoot) {
			t.Fatalf("symlink externo debía rechazarse, obtuve %v", err)
		}
		res, err := st.List("", ListOptions{})
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range res.Entries {
			if e.Name == "escape" {
				t.Fatal("List no debe exponer symlinks que apunten fuera de la carpeta raíz")
			}
		}
	}
}

func TestExplorerAtomicSaveConflictAndHistory(t *testing.T) {
	st, root := newTestStore(t)
	writeTestFile(t, root, "nota.md", []byte("v1"))
	e1, err := st.Stat("nota.md")
	if err != nil {
		t.Fatal(err)
	}

	// Guardar v2 con versión esperada correcta -> crea respaldo v1.
	res2, err := st.SaveFile("nota.md", []byte("v2"), SaveOptions{ExpectedVersion: e1.Version, Author: "alice", Note: "edición"})
	if err != nil {
		t.Fatalf("SaveFile v2: %v", err)
	}
	if res2.BackupVersionID == "" || res2.Conflict {
		t.Fatalf("resultado inesperado v2: %+v", res2)
	}

	// Otro editor intenta guardar usando la versión vieja e1.Version con KeepConflictCopy -> conserva ambas.
	resConf, err := st.SaveFile("nota.md", []byte("v2-bob"), SaveOptions{ExpectedVersion: e1.Version, KeepConflictCopy: true, Author: "bob"})
	if err != nil {
		t.Fatalf("SaveFile conflict copy: %v", err)
	}
	if !resConf.Conflict || resConf.ConflictCopyPath == "" {
		t.Fatalf("esperaba Conflict=true con copia paralela: %+v", resConf)
	}
	origNow, _, _ := st.ReadBytes("nota.md", 1024)
	copyNow, _, _ := st.ReadBytes(resConf.ConflictCopyPath, 1024)
	if string(origNow) != "v2" || string(copyNow) != "v2-bob" {
		t.Fatalf("conflicto perdió datos: orig=%q copy=%q", string(origNow), string(copyNow))
	}

	// Restaurar v1 desde historial.
	if _, err := st.RestoreHistory("nota.md", res2.BackupVersionID, "owner"); err != nil {
		t.Fatalf("RestoreHistory: %v", err)
	}
	restored, _, _ := st.ReadBytes("nota.md", 1024)
	if string(restored) != "v1" {
		t.Fatalf("esperaba v1 restaurado, obtuve %q", string(restored))
	}
}

func TestExplorerZipSafeExtractAndZipSlipBlocked(t *testing.T) {
	st, root := newTestStore(t)
	writeTestFile(t, root, "hola.txt", []byte("contenido seguro"))

	// Crear ZIP seguro y extraerlo.
	zipEntry, err := st.CreateZip([]string{"hola.txt"}, "paquete.zip", false)
	if err != nil {
		t.Fatalf("CreateZip: %v", err)
	}
	listing, err := st.ListArchive(zipEntry.RelPath)
	if err != nil || listing.TotalFiles != 1 || listing.UnsafeCount != 0 {
		t.Fatalf("ListArchive inesperado: %+v err=%v", listing, err)
	}
	extRes, err := st.ExtractZip("paquete.zip", "extraido", ExtractOptions{})
	if err != nil || len(extRes.Extracted) != 1 {
		t.Fatalf("ExtractZip: %+v err=%v", extRes, err)
	}

	// Construir ZIP malicioso con Zip Slip (../pwned.txt) y verificar rechazo total.
	var badBuf bytes.Buffer
	zw := zip.NewWriter(&badBuf)
	w, _ := zw.Create("../pwned.txt")
	_, _ = w.Write([]byte("malicioso"))
	_ = zw.Close()
	writeTestFile(t, root, "malo.zip", badBuf.Bytes())

	badList, err := st.ListArchive("malo.zip")
	if err != nil || badList.UnsafeCount != 1 {
		t.Fatalf("ListArchive debió marcar 1 entrada insegura: %+v err=%v", badList, err)
	}
	if _, err := st.ExtractZip("malo.zip", "dest", ExtractOptions{}); err == nil {
		t.Fatal("ExtractZip debía rechazar Zip Slip")
	}

	// Inspección de APK (H7-06).
	var apkBuf bytes.Buffer
	azw := zip.NewWriter(&apkBuf)
	w1, _ := azw.Create("AndroidManifest.xml")
	_, _ = w1.Write([]byte("binary-axml"))
	w2, _ := azw.Create("classes.dex")
	_, _ = w2.Write([]byte("dex"))
	w3, _ := azw.Create("lib/arm64-v8a/libnative.so")
	_, _ = w3.Write([]byte("elf"))
	_ = azw.Close()
	writeTestFile(t, root, "app.apk", apkBuf.Bytes())

	apkList, err := st.ListArchive("app.apk")
	if err != nil || apkList.APKSummary == nil || !apkList.APKSummary.HasManifest || apkList.APKSummary.DexCount != 1 || len(apkList.APKSummary.NativeABIs) != 1 {
		t.Fatalf("ListArchive APK inesperado: %+v err=%v", apkList, err)
	}
}

func TestExplorerOOXMLReadAndSurgicalEditPreservesStylesAndMedia(t *testing.T) {
	st, root := newTestStore(t)

	// 1. XLSX con estilo, fórmula y recurso extra (chart/media) que debe quedar intacto.
	var xBuf bytes.Buffer
	xzw := zip.NewWriter(&xBuf)
	addZip := func(zw *zip.Writer, name, content string) {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(content))
	}
	addZip(xzw, "xl/workbook.xml", `<?xml version="1.0"?><workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Ventas" sheetId="1" r:id="rId1"/></sheets></workbook>`)
	addZip(xzw, "xl/_rels/workbook.xml.rels", `<?xml version="1.0"?><Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`)
	addZip(xzw, "xl/sharedStrings.xml", `<?xml version="1.0"?><sst><si><t>Producto</t></si></sst>`)
	addZip(xzw, "xl/styles.xml", `<styleSheet marker="KEEP-STYLES"/>`)
	addZip(xzw, "xl/worksheets/sheet1.xml", `<?xml version="1.0"?><worksheet><sheetData><row r="1"><c r="A1" s="7" t="s"><v>0</v></c><c r="B1" s="3"><v>100</v></c><c r="C1"><f>B1*2</f><v>200</v></c></row></sheetData></worksheet>`)
	_ = xzw.Close()
	writeTestFile(t, root, "libro.xlsx", xBuf.Bytes())

	wb, err := st.ReadXLSX("libro.xlsx")
	if err != nil {
		t.Fatalf("ReadXLSX: %v", err)
	}
	if len(wb.Sheets) != 1 || wb.Sheets[0].Name != "Ventas" || !wb.HasFormulas || wb.Sheets[0].Rows[0][0].Value != "Producto" {
		t.Fatalf("ReadXLSX inesperado: %+v", wb)
	}
	if _, err := st.EditXLSXCells("libro.xlsx", []XLSXCellEdit{{SheetIndex: 0, CellRef: "A1", Value: "Artículo"}, {SheetIndex: 0, CellRef: "B1", Value: "250"}}, wb.Version, "tester"); err != nil {
		t.Fatalf("EditXLSXCells: %v", err)
	}
	wb2, err := st.ReadXLSX("libro.xlsx")
	if err != nil {
		t.Fatalf("ReadXLSX tras editar: %v", err)
	}
	if wb2.Sheets[0].Rows[0][0].Value != "Artículo" || wb2.Sheets[0].Rows[0][1].Value != "250" {
		t.Fatalf("celdas editadas no coinciden: %+v", wb2.Sheets[0].Rows[0])
	}
	// Verificar que xl/styles.xml y el atributo s="7" se conservaron intactos.
	rawX, _, _ := st.ReadBytes("libro.xlsx", 1<<20)
	zrX, _ := zip.NewReader(bytes.NewReader(rawX), int64(len(rawX)))
	filesX := indexZipFiles(zrX.File)
	stylesBytes, _ := readZipFileBytes(filesX["xl/styles.xml"], 1024)
	sheetBytes, _ := readZipFileBytes(filesX["xl/worksheets/sheet1.xml"], 4096)
	if !strings.Contains(string(stylesBytes), "KEEP-STYLES") || !strings.Contains(string(sheetBytes), `s="7"`) {
		t.Fatalf("EditXLSXCells no preservó estilos: styles=%q sheet=%q", string(stylesBytes), string(sheetBytes))
	}

	// 2. DOCX con párrafo, tabla y estilo.
	var dBuf bytes.Buffer
	dzw := zip.NewWriter(&dBuf)
	addZip(dzw, "word/document.xml", `<?xml version="1.0"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>Título viejo</w:t></w:r></w:p><w:tbl><w:tr><w:tc><w:p><w:r><w:t>C1</w:t></w:r></w:p></w:tc></w:tr></w:tbl></w:body></w:document>`)
	_ = dzw.Close()
	writeTestFile(t, root, "carta.docx", dBuf.Bytes())

	doc, err := st.ReadDOCX("carta.docx")
	if err != nil || len(doc.Paragraphs) != 1 || doc.Paragraphs[0].Text != "Título viejo" || len(doc.Tables) != 1 {
		t.Fatalf("ReadDOCX inesperado: %+v err=%v", doc, err)
	}
	if _, err := st.EditDOCXParagraphs("carta.docx", []DOCXParagraphEdit{{Index: 0, Text: "Título nuevo"}}, doc.Version, "tester"); err != nil {
		t.Fatalf("EditDOCXParagraphs: %v", err)
	}
	doc2, err := st.ReadDOCX("carta.docx")
	if err != nil || doc2.Paragraphs[0].Text != "Título nuevo" || doc2.Paragraphs[0].Style != "Heading1" || len(doc2.Tables) != 1 {
		t.Fatalf("ReadDOCX tras editar inesperado: %+v err=%v", doc2, err)
	}

	// 3. PPTX con diapositiva, coordenadas, color y texto editable.
	var pBuf bytes.Buffer
	pzw := zip.NewWriter(&pBuf)
	addZip(pzw, "ppt/slides/slide1.xml", `<?xml version="1.0"?><p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree><p:sp><p:spPr><a:xfrm><a:off x="914400" y="685800"/><a:ext cx="4572000" cy="1371600"/></a:xfrm></p:spPr><p:txBody><a:p><a:r><a:rPr sz="2400"><a:solidFill><a:srgbClr val="112233"/></a:solidFill></a:rPr><a:t>Diapositiva 1</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:sld>`)
	_ = pzw.Close()
	writeTestFile(t, root, "charla.pptx", pBuf.Bytes())

	pres, err := st.ReadPPTX("charla.pptx")
	if err != nil || len(pres.Slides) != 1 || pres.Slides[0].Boxes[0].Text != "Diapositiva 1" || pres.Slides[0].Boxes[0].ColorHex != "#112233" || pres.Slides[0].Boxes[0].FontPt != 24 {
		t.Fatalf("ReadPPTX inesperado: %+v err=%v", pres, err)
	}
	if _, err := st.EditPPTXTexts("charla.pptx", []PPTXTextEdit{{SlideIndex: 0, BoxIndex: 0, Text: "Diapositiva editada"}}, pres.Version, "tester"); err != nil {
		t.Fatalf("EditPPTXTexts: %v", err)
	}
	pres2, err := st.ReadPPTX("charla.pptx")
	if err != nil || pres2.Slides[0].Boxes[0].Text != "Diapositiva editada" {
		t.Fatalf("ReadPPTX tras editar inesperado: %+v err=%v", pres2, err)
	}
}

func TestExplorerSplitJoinEMLHashesAndStripMetadata(t *testing.T) {
	st, root := newTestStore(t)

	// 1. Partir y unir con SHA-256 (H7-05, H7-07).
	orig := bytes.Repeat([]byte("fischglas-0123456789"), 200) // 4000 bytes
	writeTestFile(t, root, "archivo.bin", orig)
	hashes, err := st.HashFile("archivo.bin")
	if err != nil || len(hashes.SHA256) != 64 {
		t.Fatalf("HashFile: %+v err=%v", hashes, err)
	}
	splitRes, err := st.SplitFile("archivo.bin", 1500, "partes")
	if err != nil || len(splitRes.Manifest.Parts) != 3 || splitRes.Manifest.SHA256 != hashes.SHA256 {
		t.Fatalf("SplitFile inesperado: %+v err=%v", splitRes, err)
	}
	_, joinedSHA, err := st.JoinFiles(splitRes.Manifest.Parts, "reconstruido.bin", hashes.SHA256, false)
	if err != nil || joinedSHA != hashes.SHA256 {
		t.Fatalf("JoinFiles: sha=%s err=%v", joinedSHA, err)
	}

	// 2. EML con adjunto (H7-02).
	eml := strings.Join([]string{
		"From: Ana <ana@example.test>",
		"To: Luis <luis@example.test>",
		"Subject: Hola mundo",
		"MIME-Version: 1.0",
		`Content-Type: multipart/mixed; boundary="BOUND123"`,
		"",
		"--BOUND123",
		"Content-Type: text/plain; charset=utf-8",
		"",
		"Cuerpo del mensaje.",
		"--BOUND123",
		`Content-Type: text/plain; name="adjunto.txt"`,
		`Content-Disposition: attachment; filename="adjunto.txt"`,
		"",
		"texto adjunto",
		"--BOUND123--",
	}, "\r\n")
	writeTestFile(t, root, "correo.eml", []byte(eml))
	msg, _, err := st.ParseEML("correo.eml")
	if err != nil || msg.Subject != "Hola mundo" || len(msg.Attachments) != 1 || msg.Attachments[0].Filename != "adjunto.txt" {
		t.Fatalf("ParseEML inesperado: %+v err=%v", msg, err)
	}
	if _, err := st.SaveEMLAttachment("correo.eml", 0, "adjuntos"); err != nil {
		t.Fatalf("SaveEMLAttachment: %v", err)
	}
	attData, _, err := st.ReadBytes("adjuntos/adjunto.txt", 1024)
	if err != nil || !strings.Contains(string(attData), "texto adjunto") {
		t.Fatalf("adjunto guardado inválido: %q %v", string(attData), err)
	}

	// 3. Limpiar metadatos PNG sin tocar original (PEC-807).
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, img)
	// Inyectar un chunk tEXt antes de IEND.
	rawPNG := pngBuf.Bytes()
	iendPos := len(rawPNG) - 12
	var withMeta bytes.Buffer
	withMeta.Write(rawPNG[:iendPos])
	textPayload := []byte("Location\x00Buenos Aires")
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(textPayload)))
	withMeta.Write(lenBuf[:])
	withMeta.Write([]byte("tEXt"))
	withMeta.Write(textPayload)
	withMeta.Write([]byte{0, 0, 0, 0}) // CRC dummy para detección por tipo de chunk
	withMeta.Write(rawPNG[iendPos:])
	writeTestFile(t, root, "foto.png", withMeta.Bytes())

	rep, err := st.StripImageMetadata("foto.png", "")
	if err != nil {
		t.Fatalf("StripImageMetadata: %v", err)
	}
	if len(rep.MetadataBlocks) == 0 || len(rep.RemainingBlocks) != 0 || rep.StrippedRelPath == "" {
		t.Fatalf("reporte limpieza metadatos inesperado: %+v", rep)
	}
	// Verificar que el original no cambió.
	origMeta, _ := st.InspectImageMetadata("foto.png")
	if len(origMeta.MetadataBlocks) == 0 {
		t.Fatal("el archivo original nunca debe modificarse al limpiar metadatos")
	}
}

func TestRootDisplayNameAndDriveRootListing(t *testing.T) {
	if got := rootDisplayName("/"); got != "/" {
		t.Fatalf("rootDisplayName('/') = %q, esperaba '/'", got)
	}
	sub := filepath.Join(t.TempDir(), "mi-carpeta")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := rootDisplayName(sub); got != "mi-carpeta" {
		t.Fatalf("rootDisplayName(%q) = %q, esperaba 'mi-carpeta'", sub, got)
	}
	if vol := filepath.VolumeName(sub); vol != "" {
		driveRoot := vol + string(filepath.Separator)
		if got := rootDisplayName(driveRoot); got != vol {
			t.Fatalf("rootDisplayName(%q) = %q, esperaba %q", driveRoot, got, vol)
		}
		st, err := Open(Options{Root: driveRoot, MetaDir: t.TempDir()})
		if err != nil {
			t.Fatalf("Open(%q) falló: %v", driveRoot, err)
		}
		res, err := st.List("", ListOptions{Limit: 50})
		if err != nil {
			t.Fatalf("List(%q) falló: %v", driveRoot, err)
		}
		if res.RootName != vol || len(res.Breadcrumbs) != 1 || res.Breadcrumbs[0].Name != vol {
			t.Fatalf("breadcrumbs de disco inesperados: rootName=%q crumbs=%+v", res.RootName, res.Breadcrumbs)
		}
	}
}
