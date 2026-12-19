package installer

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func buildTestPayload(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	for name, content := range files {
		hdr := &tar.Header{
			Name: name,
			Mode: 0o755,
			Size: int64(len(content)),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestExtractPayloadBlocksTraversalAndInstallsCleanly(t *testing.T) {
	bad := buildTestPayload(t, map[string]string{"../escape.txt": "nope"})
	if _, _, err := ExtractPayload(bad, t.TempDir()); err == nil {
		t.Fatal("ExtractPayload aceptó path traversal")
	}

	good := buildTestPayload(t, map[string]string{
		"prompt2site.exe":    "engine-bin",
		"prompt2site-ui.exe": "ui-bin",
		"icon.ico":           "ico-bytes",
	})
	dest := filepath.Join(t.TempDir(), "install-here")
	var steps []string
	err := RunInstall(good, Options{TargetDir: dest, SkipOSRegister: true, Version: "1.0.0"}, func(ev ProgressEvent) {
		steps = append(steps, ev.Step)
	})
	if err != nil {
		t.Fatalf("RunInstall falló: %v", err)
	}
	for _, f := range []string{"prompt2site.exe", "prompt2site-ui.exe", "icon.ico"} {
		if _, err := os.Stat(filepath.Join(dest, f)); err != nil {
			t.Errorf("falta archivo instalado %s: %v", f, err)
		}
	}
	if len(steps) < 3 || steps[len(steps)-1] != "done" {
		t.Errorf("eventos de progreso inesperados: %v", steps)
	}
}

func TestExtractPayloadNestedBundledPacksAndSecurityHardening(t *testing.T) {
	// 1. Extraer estructura anidada packs/<id>@<ver>/... junto a los ejecutables.
	nested := buildTestPayload(t, map[string]string{
		"suiso.exe":                                           "bin",
		"packs/factory-pubkey.txt":                            "pubkey-hex\n",
		"packs/ocr-studio@5.1.1/manifest.json":                `{"id":"ocr-studio"}`,
		"packs/ocr-studio@5.1.1/lang-data/spa.traineddata.gz": "GZIP_BYTES",
		"packs/office-wasm@1.1.0/soffice.wasm.br":             "BROTLI_BYTES",
	})
	dest := filepath.Join(t.TempDir(), "suiso-install")
	total, files, err := ExtractPayload(nested, dest)
	if err != nil {
		t.Fatalf("ExtractPayload anidado falló: %v", err)
	}
	if total == 0 || len(files) != 5 {
		t.Fatalf("esperaba 5 archivos extraídos, obtuve %d (bytes=%d)", len(files), total)
	}
	gotLang, err := os.ReadFile(filepath.Join(dest, "packs", "ocr-studio@5.1.1", "lang-data", "spa.traineddata.gz"))
	if err != nil || string(gotLang) != "GZIP_BYTES" {
		t.Fatalf("archivo anidado de pack faltante o corrupto: err=%v body=%q", err, string(gotLang))
	}

	// 2. Bloquear path traversal anidado, backslashes, rutas absolutas y drive-relative.
	for _, badName := range []string{
		"packs/../../escape.txt",
		"packs/ocr-studio@5.1.1/../../../escape.txt",
		`packs\..\escape.txt`,
		"/etc/passwd",
		"C:evil.exe",
	} {
		bad := buildTestPayload(t, map[string]string{badName: "nope"})
		if _, _, err := ExtractPayload(bad, t.TempDir()); err == nil {
			t.Fatalf("ExtractPayload debió rechazar ruta insegura %q", badName)
		}
	}

	// 3. Bloquear entradas tar.TypeSymlink y tar.TypeLink.
	for _, tf := range []byte{tar.TypeSymlink, tar.TypeLink} {
		var buf bytes.Buffer
		gw := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gw)
		_ = tw.WriteHeader(&tar.Header{
			Name:     "packs/evil-link",
			Typeflag: tf,
			Linkname: "/etc/passwd",
			Mode:     0o777,
		})
		_ = tw.Close()
		_ = gw.Close()
		if _, _, err := ExtractPayload(buf.Bytes(), t.TempDir()); err == nil {
			t.Fatalf("ExtractPayload debió rechazar Typeflag=%d", tf)
		}
	}
}

func TestWizardServerSecurityAndInstallFlow(t *testing.T) {
	payload := buildTestPayload(t, map[string]string{"prompt2site.exe": "ok"})
	srv, err := NewWizardServer("install", "1.0.0", payload)
	if err != nil {
		t.Fatal(err)
	}
	srv.SkipOSRegister = true
	h := srv.Handler()

	// Host no loopback debe dar 403.
	recHost := httptest.NewRecorder()
	h.ServeHTTP(recHost, httptest.NewRequest(http.MethodGet, "http://evil.example/", nil))
	if recHost.Code != http.StatusForbidden {
		t.Fatalf("esperaba 403 para evil.example, obtuve %d", recHost.Code)
	}

	// API sin token debe dar 401.
	recAuth := httptest.NewRecorder()
	h.ServeHTTP(recAuth, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/progress", nil))
	if recAuth.Code != http.StatusUnauthorized {
		t.Fatalf("esperaba 401 sin token, obtuve %d", recAuth.Code)
	}

	// GET / renderiza la interfaz visual Click2Site con la configuración embebida.
	recRoot := httptest.NewRecorder()
	h.ServeHTTP(recRoot, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/", nil))
	if recRoot.Code != http.StatusOK || !strings.Contains(recRoot.Body.String(), srv.Token()) || !strings.Contains(recRoot.Body.String(), "Click2Site") {
		t.Fatalf("GET / inesperado: code=%d", recRoot.Code)
	}

	// Flujo de instalación aislada vía API.
	dest := filepath.Join(t.TempDir(), "p2s-gui-test")
	body, _ := json.Marshal(map[string]any{"targetDir": dest})
	reqInst := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/install", bytes.NewReader(body))
	reqInst.Header.Set("X-UI-Token", srv.Token())
	recInst := httptest.NewRecorder()
	h.ServeHTTP(recInst, reqInst)
	if recInst.Code != http.StatusOK {
		t.Fatalf("POST /api/install = %d (%s)", recInst.Code, recInst.Body.String())
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		reqP := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/progress", nil)
		reqP.Header.Set("X-UI-Token", srv.Token())
		recP := httptest.NewRecorder()
		h.ServeHTTP(recP, reqP)
		var st struct {
			Done  bool   `json:"done"`
			Error string `json:"error"`
		}
		_ = json.Unmarshal(recP.Body.Bytes(), &st)
		if st.Error != "" {
			t.Fatalf("instalación reportó error: %s", st.Error)
		}
		if st.Done {
			if _, err := os.Stat(filepath.Join(dest, "prompt2site.exe")); err != nil {
				t.Fatalf("no se extrajo prompt2site.exe: %v", err)
			}
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatal("timeout esperando fin de instalación")
}
