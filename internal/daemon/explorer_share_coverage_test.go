package daemon

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func buildMinimalTestPDF(pages int) []byte {
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	offsets := make([]int, 3+pages)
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
		offsets[3+i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>\nendobj\n", 3+i)
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets))
	for i := 1; i < len(offsets); i++ {
		fmt.Fprintf(&out, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), xref)
	return out.Bytes()
}

func TestDaemonExplorerAndShareFullEndpointsCoverage(t *testing.T) {
	d := startTestDaemon(t, t.TempDir())
	folder := t.TempDir()
	qRoot := url.QueryEscape(folder)

	_ = os.WriteFile(filepath.Join(folder, "a.txt"), []byte("linea1\nlinea2\n"), 0o644)
	_ = os.WriteFile(filepath.Join(folder, "big.bin"), bytes.Repeat([]byte("0123456789ABCDEF"), 160), 0o644)
	_ = os.WriteFile(filepath.Join(folder, "b.txt"), []byte("linea1\nlinea3\n"), 0o644)
	_ = os.WriteFile(filepath.Join(folder, "page.html"), []byte("<h1>hola</h1>"), 0o644)
	_ = os.WriteFile(filepath.Join(folder, "doc.pdf"), buildMinimalTestPDF(2), 0o644)
	_ = os.WriteFile(filepath.Join(folder, "song.mp3"), append([]byte("ID3\x03\x00\x00\x00\x00\x00\x00"), make([]byte, 16)...), 0o644)
	jpegWithExif := []byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x08, 'E', 'x', 'i', 'f', 0x00, 0x00, 0xFF, 0xDA, 0x00, 0x02, 0x00, 0xFF, 0xD9}
	_ = os.WriteFile(filepath.Join(folder, "foto.jpg"), jpegWithExif, 0o644)
	_ = os.WriteFile(filepath.Join(folder, "mail.eml"), []byte("From: a@test\r\nTo: b@test\r\nSubject: Hola\r\n\r\nCuerpo"), 0o644)
	// CBZ mínimo con 1 página PNG falsa.
	var cbz bytes.Buffer
	zw := zip.NewWriter(&cbz)
	pw, _ := zw.Create("01.png")
	_, _ = pw.Write([]byte("\x89PNG\r\n\x1a\n"))
	_ = zw.Close()
	_ = os.WriteFile(filepath.Join(folder, "comic.cbz"), cbz.Bytes(), 0o644)

	// stat & file (verificando CSP sandbox en HTML).
	if st, _ := doAPI(t, d, http.MethodGet, "/explorer/stat?root="+qRoot+"&path=a.txt", nil, nil); st != http.StatusOK {
		t.Fatalf("/explorer/stat status=%d", st)
	}
	reqHTML, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/explorer/file?root=%s&path=page.html", d.Port(), qRoot), nil)
	reqHTML.Header.Set("X-Click2Site-Token", d.token)
	respHTML, err := http.DefaultClient.Do(reqHTML)
	if err != nil {
		t.Fatal(err)
	}
	respHTML.Body.Close()
	if respHTML.StatusCode != http.StatusOK || respHTML.Header.Get("Content-Security-Policy") != "sandbox" {
		t.Fatalf("/explorer/file HTML debía incluir CSP sandbox: status=%d csp=%q", respHTML.StatusCode, respHTML.Header.Get("Content-Security-Policy"))
	}

	// mkdir, copy (+ conflicto 409), move, rename.
	if st, _ := doAPI(t, d, http.MethodPost, "/explorer/mkdir", map[string]any{"root": folder, "relPath": "nueva"}, nil); st != http.StatusOK {
		t.Fatalf("/explorer/mkdir status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/explorer/copy", map[string]any{"root": folder, "src": "a.txt", "dst": "nueva/a-copia.txt"}, nil); st != http.StatusOK {
		t.Fatalf("/explorer/copy status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/explorer/copy", map[string]any{"root": folder, "src": "a.txt", "dst": "nueva/a-copia.txt"}, nil); st != http.StatusConflict {
		t.Fatalf("/explorer/copy conflicto esperaba 409, obtuve %d", st)
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/explorer/rename", map[string]any{"root": folder, "src": "nueva/a-copia.txt", "newName": "a-ren.txt"}, nil); st != http.StatusOK {
		t.Fatalf("/explorer/rename status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/explorer/move", map[string]any{"root": folder, "src": "nueva/a-ren.txt", "dst": "a-mov.txt"}, nil); st != http.StatusOK {
		t.Fatalf("/explorer/move status=%d", st)
	}

	// trash, list trash, restore, trash again, purge.
	var trashItem struct {
		ID string `json:"id"`
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/explorer/trash", map[string]any{"root": folder, "relPath": "a-mov.txt"}, &trashItem); st != http.StatusOK || trashItem.ID == "" {
		t.Fatalf("/explorer/trash status=%d id=%q", st, trashItem.ID)
	}
	if st, _ := doAPI(t, d, http.MethodGet, "/explorer/trash?root="+qRoot, nil, nil); st != http.StatusOK {
		t.Fatalf("GET /explorer/trash status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/explorer/trash/restore", map[string]any{"root": folder, "id": trashItem.ID}, nil); st != http.StatusOK {
		t.Fatalf("/explorer/trash/restore status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/explorer/trash", map[string]any{"root": folder, "relPath": "a-mov.txt"}, &trashItem); st != http.StatusOK {
		t.Fatalf("/explorer/trash 2 status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/explorer/trash/purge", map[string]any{"root": folder, "id": trashItem.ID}, nil); st != http.StatusOK {
		t.Fatalf("/explorer/trash/purge status=%d", st)
	}

	// save-binary, history, history/restore.
	var saveBin struct {
		BackupVersionID string `json:"backupVersionId"`
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/explorer/save-binary", map[string]any{
		"root":       folder,
		"relPath":    "a.txt",
		"dataBase64": "data:text/plain;base64," + base64.StdEncoding.EncodeToString([]byte("nuevo-bin")),
	}, &saveBin); st != http.StatusOK || saveBin.BackupVersionID == "" {
		t.Fatalf("/explorer/save-binary status=%d res=%+v", st, saveBin)
	}
	if st, _ := doAPI(t, d, http.MethodGet, "/explorer/history?root="+qRoot+"&path=a.txt", nil, nil); st != http.StatusOK {
		t.Fatalf("/explorer/history status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/explorer/history/restore", map[string]any{
		"root": folder, "relPath": "a.txt", "versionId": saveBin.BackupVersionID,
	}, nil); st != http.StatusOK {
		t.Fatalf("/explorer/history/restore status=%d", st)
	}

	// archive create/list/extract.
	if st, _ := doAPI(t, d, http.MethodPost, "/explorer/archive/create", map[string]any{
		"root": folder, "paths": []string{"a.txt"}, "destZip": "pack.zip",
	}, nil); st != http.StatusOK {
		t.Fatalf("/explorer/archive/create status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodGet, "/explorer/archive/list?root="+qRoot+"&path=pack.zip", nil, nil); st != http.StatusOK {
		t.Fatalf("/explorer/archive/list status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/explorer/archive/extract", map[string]any{
		"root": folder, "zipPath": "pack.zip", "destDir": "unpacked",
	}, nil); st != http.StatusOK {
		t.Fatalf("/explorer/archive/extract status=%d", st)
	}

	// tools: hash, split, join, eml, image-meta, strip-meta, diff.
	if st, _ := doAPI(t, d, http.MethodGet, "/explorer/tools/hash?root="+qRoot+"&path=a.txt", nil, nil); st != http.StatusOK {
		t.Fatalf("/explorer/tools/hash status=%d", st)
	}
	var splitOut struct {
		Manifest struct {
			SHA256 string   `json:"sha256"`
			Parts  []string `json:"parts"`
		} `json:"manifest"`
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/explorer/tools/split", map[string]any{
		"root": folder, "relPath": "big.bin", "partSize": 1024, "destDir": "parts",
	}, &splitOut); st != http.StatusOK || len(splitOut.Manifest.Parts) < 2 {
		t.Fatalf("/explorer/tools/split status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/explorer/tools/join", map[string]any{
		"root": folder, "parts": splitOut.Manifest.Parts, "destPath": "joined.txt", "expectedSha256": splitOut.Manifest.SHA256,
	}, nil); st != http.StatusOK {
		t.Fatalf("/explorer/tools/join status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodGet, "/explorer/tools/eml?root="+qRoot+"&path=mail.eml", nil, nil); st != http.StatusOK {
		t.Fatalf("/explorer/tools/eml status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodGet, "/explorer/tools/image-meta?root="+qRoot+"&path=foto.jpg", nil, nil); st != http.StatusOK {
		t.Fatalf("/explorer/tools/image-meta status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/explorer/tools/strip-meta", map[string]any{
		"root": folder, "relPath": "foto.jpg", "destPath": "foto-clean.jpg",
	}, nil); st != http.StatusOK {
		t.Fatalf("/explorer/tools/strip-meta status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/explorer/tools/diff", map[string]any{
		"root": folder, "pathA": "a.txt", "pathB": "b.txt",
	}, nil); st != http.StatusOK {
		t.Fatalf("/explorer/tools/diff status=%d", st)
	}

	// PDF inspect/rotate/split/merge, audio meta, cbz list/page, builder save/list/export-html.
	if st, _ := doAPI(t, d, http.MethodGet, "/explorer/pdf/inspect?root="+qRoot+"&path=doc.pdf", nil, nil); st != http.StatusOK {
		t.Fatalf("/explorer/pdf/inspect status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/explorer/pdf/rotate", map[string]any{
		"root": folder, "relPath": "doc.pdf", "destPath": "doc-rot.pdf", "degrees": 90, "pages": []int{1},
	}, nil); st != http.StatusOK {
		t.Fatalf("/explorer/pdf/rotate status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/explorer/pdf/split", map[string]any{
		"root": folder, "relPath": "doc.pdf", "destPath": "doc-p1.pdf", "pages": []int{1},
	}, nil); st != http.StatusOK {
		t.Fatalf("/explorer/pdf/split status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/explorer/pdf/merge", map[string]any{
		"root": folder, "paths": []string{"doc-p1.pdf", "doc-rot.pdf"}, "destPath": "doc-merged.pdf",
	}, nil); st != http.StatusOK {
		t.Fatalf("/explorer/pdf/merge status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodGet, "/explorer/audio/meta?root="+qRoot+"&path=song.mp3", nil, nil); st != http.StatusOK {
		t.Fatalf("/explorer/audio/meta status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodGet, "/explorer/ebook/cbz?root="+qRoot+"&path=comic.cbz", nil, nil); st != http.StatusOK {
		t.Fatalf("/explorer/ebook/cbz status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodGet, "/explorer/ebook/cbz/page?root="+qRoot+"&path=comic.cbz&page=0", nil, nil); st != http.StatusOK {
		t.Fatalf("/explorer/ebook/cbz/page status=%d", st)
	}
	tmpl := map[string]any{
		"name":        "Mi Plantilla",
		"description": "Prueba modular",
		"theme":       "aero",
		"layout":      "stacked",
		"modules":     []string{"files", "gallery", "pdf"},
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/explorer/builder/save", map[string]any{"root": folder, "template": tmpl}, nil); st != http.StatusOK {
		t.Fatalf("/explorer/builder/save status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodGet, "/explorer/builder/list?root="+qRoot, nil, nil); st != http.StatusOK {
		t.Fatalf("/explorer/builder/list status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/explorer/builder/export-html", map[string]any{
		"root": folder, "template": tmpl, "destRelHtml": "exported.html",
	}, nil); st != http.StatusOK {
		t.Fatalf("/explorer/builder/export-html status=%d", st)
	}

	// share/scan, create, presenter, history, tunnel/start+stop, close.
	if st, _ := doAPI(t, d, http.MethodPost, "/share/scan", map[string]any{"root": folder}, nil); st != http.StatusOK {
		t.Fatalf("/share/scan status=%d", st)
	}
	var created struct {
		Summary struct {
			ID string `json:"id"`
		} `json:"summary"`
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/share/create", map[string]any{"root": folder, "allowDownload": true}, &created); st != http.StatusOK {
		t.Fatalf("/share/create status=%d", st)
	}
	ff := true
	if st, _ := doAPI(t, d, http.MethodPost, "/share/presenter", map[string]any{
		"roomId": created.Summary.ID, "relPath": "a.txt", "forceFollow": &ff,
	}, nil); st != http.StatusOK {
		t.Fatalf("/share/presenter status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodGet, "/share/history?roomId="+url.QueryEscape(created.Summary.ID)+"&path=a.txt", nil, nil); st != http.StatusOK {
		t.Fatalf("/share/history status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/share/tunnel/start", map[string]any{
		"roomId": created.Summary.ID, "mode": "quick", "confirm": true,
	}, nil); st != http.StatusOK {
		t.Fatalf("/share/tunnel/start status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/share/tunnel/stop", map[string]any{"roomId": created.Summary.ID}, nil); st != http.StatusOK {
		t.Fatalf("/share/tunnel/stop status=%d", st)
	}
	if st, _ := doAPI(t, d, http.MethodPost, "/share/close", map[string]any{"roomId": created.Summary.ID}, nil); st != http.StatusOK {
		t.Fatalf("/share/close status=%d", st)
	}
}
