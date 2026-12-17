package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIExploreListSearchHashAndQR(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "hola.txt"), []byte("datos en lote"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "docs"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "docs", "manual.pdf"), []byte("%PDF-1.4"), 0o644)

	run := func(args ...string) (int, string, string) {
		var out, errBuf bytes.Buffer
		code := RunWithInput(args, strings.NewReader(""), &out, &errBuf)
		return code, out.String(), errBuf.String()
	}

	code, out, errOut := run("explore", "list", dir, "--json")
	if code != ExitOK || !strings.Contains(out, "hola.txt") {
		t.Fatalf("explore list code=%d out=%s err=%s", code, out, errOut)
	}

	code, out, errOut = run("explore", "search", dir, "--ext", "pdf", "--json")
	if code != ExitOK || !strings.Contains(out, "docs/manual.pdf") {
		t.Fatalf("explore search code=%d out=%s err=%s", code, out, errOut)
	}

	code, out, errOut = run("explore", "hash", dir, "hola.txt", "--json")
	if code != ExitOK {
		t.Fatalf("explore hash code=%d out=%s err=%s", code, out, errOut)
	}
	var hRes struct {
		SHA256 string `json:"sha256"`
	}
	if err := json.Unmarshal([]byte(out), &hRes); err != nil || len(hRes.SHA256) != 64 {
		t.Fatalf("hash JSON inválido: %s", out)
	}

	qrFile := filepath.Join(t.TempDir(), "enlace.svg")
	code, _, errOut = run("explore", "qr", "https://example.test/ok", "--out", qrFile, "--json")
	if code != ExitOK {
		t.Fatalf("explore qr code=%d err=%s", code, errOut)
	}
	// No debe pisar si ya existe (PEC-809).
	code, _, _ = run("explore", "qr", "https://example.test/ok", "--out", qrFile, "--json")
	if code == ExitOK {
		t.Fatal("explore qr debía negarse a pisar un archivo existente")
	}
}

func TestCLIExplorePDFOps(t *testing.T) {
	dir := t.TempDir()
	// PDF mínimo de 2 páginas.
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	off1 := pdf.Len()
	pdf.WriteString("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	off2 := pdf.Len()
	pdf.WriteString("2 0 obj\n<< /Type /Pages /Count 2 /Kids [ 3 0 R 4 0 R ] >>\nendobj\n")
	off3 := pdf.Len()
	pdf.WriteString("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>\nendobj\n")
	off4 := pdf.Len()
	pdf.WriteString("4 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>\nendobj\n")
	xref := pdf.Len()
	pdf.WriteString("xref\n0 5\n0000000000 65535 f \n")
	for _, off := range []int{off1, off2, off3, off4} {
		pdf.WriteString(strings.Repeat("0", 10-len(strconvItoa(off))) + strconvItoa(off) + " 00000 n \n")
	}
	pdf.WriteString("trailer\n<< /Size 5 /Root 1 0 R >>\nstartxref\n" + strconvItoa(xref) + "\n%%EOF\n")

	if err := os.WriteFile(filepath.Join(dir, "a.pdf"), pdf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.pdf"), pdf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	run := func(args ...string) (int, string, string) {
		var out, errBuf bytes.Buffer
		code := RunWithInput(args, strings.NewReader(""), &out, &errBuf)
		return code, out.String(), errBuf.String()
	}

	code, out, errOut := run("explore", "pdf-rotate", dir, "a.pdf", "--deg", "90", "--pages", "1", "--dest", "a-rot.pdf", "--json")
	if code != ExitOK || !strings.Contains(out, "a-rot.pdf") {
		t.Fatalf("pdf-rotate code=%d out=%s err=%s", code, out, errOut)
	}
	code, out, errOut = run("explore", "pdf-split", dir, "a.pdf", "--pages", "2", "--dest", "a-p2.pdf", "--json")
	if code != ExitOK || !strings.Contains(out, "a-p2.pdf") {
		t.Fatalf("pdf-split code=%d out=%s err=%s", code, out, errOut)
	}
	code, out, errOut = run("explore", "pdf-merge", dir, "--dest", "ab.pdf", "a-p2.pdf", "b.pdf", "--json")
	if code != ExitOK || !strings.Contains(out, "ab.pdf") {
		t.Fatalf("pdf-merge code=%d out=%s err=%s", code, out, errOut)
	}
}

func strconvItoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// TestCLIExploreAll12SubcommandsAndJSONExitCodeContract verifica el contrato JSON
// (schemaVersion: 1, errores estructurados) y los códigos de salida 0/1/2 (Paso 1).
func TestCLIExploreAll12SubcommandsAndJSONExitCodeContract(t *testing.T) {
	dir := t.TempDir()
	payload := bytes.Repeat([]byte("ABCDEF0123456789"), 160) // 2560 bytes
	_ = os.WriteFile(filepath.Join(dir, "datos.bin"), payload, 0o644)
	// JPEG mínimo con segmento APP1 EXIF para probar strip-meta.
	jpegWithExif := []byte{
		0xFF, 0xD8,
		0xFF, 0xE1, 0x00, 0x08, 'E', 'x', 'i', 'f', 0x00, 0x00,
		0xFF, 0xDA, 0x00, 0x02, 0x00,
		0xFF, 0xD9,
	}
	_ = os.WriteFile(filepath.Join(dir, "foto.jpg"), jpegWithExif, 0o644)

	run := func(args ...string) (int, string, string) {
		var out, errBuf bytes.Buffer
		code := RunWithInput(args, strings.NewReader(""), &out, &errBuf)
		return code, out.String(), errBuf.String()
	}

	// Ayuda (código 0).
	if code, out, _ := run("explore", "--help"); code != ExitOK || !strings.Contains(out, "pdf-merge") {
		t.Fatalf("explore --help code=%d out=%s", code, out)
	}

	// Subcomando desconocido en --json devuelve ExitError (1) y JSON estructurado {"error":{"code","message"}}.
	code, out, _ := run("explore", "desconocido", "--json")
	if code != ExitError {
		t.Fatalf("subcomando desconocido code=%d, esperaba %d", code, ExitError)
	}
	var errPayload struct {
		SchemaVersion int `json:"schemaVersion"`
		Error         struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(out), &errPayload); err != nil || errPayload.Error.Code != "invalid_args" || errPayload.SchemaVersion != 1 {
		t.Fatalf("JSON de error inválido: %s (err=%v)", out, err)
	}

	// split + join con verificación SHA-256.
	code, out, errOut := run("explore", "split", dir, "datos.bin", "--part-bytes", "1024", "--dest", "partes", "--json")
	if code != ExitOK {
		t.Fatalf("explore split code=%d out=%s err=%s", code, out, errOut)
	}
	var splitRes struct {
		Manifest struct {
			SHA256 string   `json:"sha256"`
			Parts  []string `json:"parts"`
		} `json:"manifest"`
	}
	if err := json.Unmarshal([]byte(out), &splitRes); err != nil || len(splitRes.Manifest.Parts) < 3 {
		t.Fatalf("split JSON inesperado: %s", out)
	}
	joinArgs := append([]string{"explore", "join", dir, "--dest", "reconstruido.bin", "--sha256", splitRes.Manifest.SHA256, "--json"}, splitRes.Manifest.Parts...)
	if code, out, errOut = run(joinArgs...); code != ExitOK || !strings.Contains(out, splitRes.Manifest.SHA256) {
		t.Fatalf("explore join code=%d out=%s err=%s", code, out, errOut)
	}

	// zip + unzip.
	if code, out, errOut = run("explore", "zip", dir, "--dest", "paquete.zip", "datos.bin", "--json"); code != ExitOK || !strings.Contains(out, "paquete.zip") {
		t.Fatalf("explore zip code=%d out=%s err=%s", code, out, errOut)
	}
	if code, out, errOut = run("explore", "unzip", dir, "paquete.zip", "--dest", "extraido", "--json"); code != ExitOK || !strings.Contains(out, "extraido") {
		t.Fatalf("explore unzip code=%d out=%s err=%s", code, out, errOut)
	}

	// strip-meta crea copia sin tocar original.
	if code, out, errOut = run("explore", "strip-meta", dir, "foto.jpg", "--dest", "foto-limpia.jpg", "--json"); code != ExitOK || !strings.Contains(out, "foto-limpia.jpg") {
		t.Fatalf("explore strip-meta code=%d out=%s err=%s", code, out, errOut)
	}

	// Confirmación pendiente en publish devuelve ExitUserAction (2) con JSON schemaVersion=1.
	siteDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<h1>ok</h1>"), 0o644)
	t.Setenv("CLICK2SITE_DIR", t.TempDir())
	code, out, _ = run("publish", siteDir, "--json")
	if code != ExitNeedConfirm {
		t.Fatalf("publish sin --yes esperaba código %d, obtuve %d (out=%s)", ExitNeedConfirm, code, out)
	}
	var pubSummary map[string]any
	if err := json.Unmarshal([]byte(out), &pubSummary); err != nil || pubSummary["schemaVersion"] != float64(1) {
		t.Fatalf("publish --json contrato inválido: %s", out)
	}
}
