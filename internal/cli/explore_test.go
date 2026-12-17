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
