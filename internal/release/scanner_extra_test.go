package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScannerDetectsModernProviderTokensJWTAndUTF16Env(t *testing.T) {
	dir := t.TempDir()
	// Construir muestras sintéticas en runtime para evitar falsos positivos de push protection.
	sample := strings.Join([]string{
		"const a = '" + "sbp_" + strings.Repeat("a1b2", 10) + "';",
		"const b = '" + "nfp_" + strings.Repeat("Ab12Cd34", 4) + "';",
		"const c = '" + "vcp_" + strings.Repeat("Xy98Zw76", 4) + "';",
		"const d = '" + "eyJhbGciOiJIUzI1NiJ9" + "." + "eyJzdWIiOiIxMjM0NTY3In0" + "." + "SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c" + "';",
	}, "\n")
	if err := os.WriteFile(filepath.Join(dir, "config.js"), []byte(sample), 0o644); err != nil {
		t.Fatal(err)
	}
	// .env guardado en UTF-16LE (contiene bytes NUL): nunca debe omitirse como binario.
	utf16Env := []byte{0xFF, 0xFE, 'F', 0x00, 'O', 0x00, 'O', 0x00, '=', 0x00, '1', 0x00}
	if err := os.WriteFile(filepath.Join(dir, ".env.local"), utf16Env, 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := ScanDirDetailed(dir, DefaultMaxFileSize)
	if err != nil {
		t.Fatal(err)
	}
	patterns := map[string]bool{}
	for _, f := range res.Findings {
		patterns[f.Pattern] = true
	}
	for _, want := range []string{"token de Supabase", "token de Netlify", "token de Vercel", "token JWT", "archivo .env"} {
		if !patterns[want] {
			t.Fatalf("faltó detectar patrón %q (detectados: %+v)", want, res.Findings)
		}
	}
}
