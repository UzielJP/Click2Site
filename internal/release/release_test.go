package release

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"click2site/internal/server"
)

// makeSource crea una carpeta site/ de prueba con archivos permitidos y
// archivos que deben quedar excluidos.
func makeSource(t *testing.T) string {
	t.Helper()
	src := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(src, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("index.html", "<h1>hola</h1>")
	write("app.js", "console.log(1)")
	write("node_modules/pkg/index.js", "secreto-node")
	write(".git/config", "[core]")
	write(".env", "TOKEN=abc12345678")
	write(".hidden.txt", "oculto")
	write(".prompt2site.json", `{"spa":true}`)
	write("big.bin", strings.Repeat("x", 4096))
	return src
}

func newStore(t *testing.T) *Store {
	t.Helper()
	return &Store{Dir: filepath.Join(t.TempDir(), "releases", "demo")}
}

func TestPublishExclusions(t *testing.T) {
	src := makeSource(t)
	st := newStore(t)
	sum, err := st.Publish(src, Options{MaxFileSize: 1024})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Files != 2 {
		t.Fatalf("Files = %d, esperaba 2 (index.html y app.js)", sum.Files)
	}
	got := map[string]bool{}
	filepath.Walk(sum.ReleaseDir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(sum.ReleaseDir, p)
		got[filepath.ToSlash(rel)] = true
		return nil
	})
	for _, want := range []string{"index.html", "app.js"} {
		if !got[want] {
			t.Errorf("falta %s en la release", want)
		}
	}
	for _, bad := range []string{"node_modules/pkg/index.js", ".git/config", ".env", ".hidden.txt", ".prompt2site.json", "big.bin"} {
		if got[bad] {
			t.Errorf("%s no debería estar en la release", bad)
		}
	}
	if len(sum.Excluded) < 4 {
		t.Errorf("Excluded = %v, esperaba al menos node_modules, .git, .env y big.bin", sum.Excluded)
	}
	if len(sum.Warnings) != 1 || sum.Warnings[0] != ".env" {
		t.Errorf("Warnings = %v, esperaba [.env]", sum.Warnings)
	}
	if sum.ReleaseDir != st.ActiveDir() {
		t.Errorf("ReleaseDir = %s, ActiveDir = %s", sum.ReleaseDir, st.ActiveDir())
	}
}

func TestPublishSymlinkSkipped(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "index.html"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secreto.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(src, "link")); err != nil {
		t.Skipf("symlinks no disponibles: %v", err)
	}
	st := newStore(t)
	sum, err := st.Publish(src, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Files != 1 {
		t.Fatalf("Files = %d, esperaba 1 (el symlink no se copia)", sum.Files)
	}
}

func TestPublishSecretBlocks(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "index.html"), []byte("clave: sk-abcdefghijklmnopqrstuvwx"), 0o644); err != nil {
		t.Fatal(err)
	}
	st := newStore(t)
	_, err := st.Publish(src, Options{})
	se, ok := err.(*SecretsError)
	if !ok {
		t.Fatalf("err = %v, esperaba SecretsError", err)
	}
	if len(se.Findings) == 0 {
		t.Fatal("sin hallazgos")
	}
	entries, _ := os.ReadDir(st.Dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".staging-") {
			t.Errorf("staging abandonado: %s", e.Name())
		}
	}
	// Con la bandera explícita pasa.
	if _, err := st.Publish(src, Options{AllowSecrets: true}); err != nil {
		t.Fatalf("AllowSecrets: %v", err)
	}
}

func TestPublishPrivateKeyBlocks(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "index.html"), []byte("-----BEGIN PRIVATE KEY-----\nMIIE\n-----END PRIVATE KEY-----"), 0o644); err != nil {
		t.Fatal(err)
	}
	st := newStore(t)
	if _, err := st.Publish(src, Options{}); err == nil {
		t.Fatal("BEGIN PRIVATE KEY debería bloquear")
	} else if _, ok := err.(*SecretsError); !ok {
		t.Fatalf("err = %v, esperaba SecretsError", err)
	}
}

func TestSwapAndRetention(t *testing.T) {
	st := newStore(t)
	for i := 1; i <= 5; i++ {
		src := t.TempDir()
		content := "versión " + string(rune('0'+i))
		if err := os.WriteFile(filepath.Join(src, "index.html"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := st.Publish(src, Options{}); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(filepath.Join(st.ActiveDir(), "index.html"))
	if err != nil || string(data) != "versión 5" {
		t.Fatalf("active = %q (err %v), esperaba \"versión 5\"", data, err)
	}
	if archives := len(st.ArchivedDirs()); archives != 3 {
		t.Fatalf("archivos r-* archivados = %d, esperaba 3 (retención)", archives)
	}
}

// TestSwapKeepsServing verifica que actualizar un sitio no corta la versión
// online: el servidor cambia el root en caliente a la nueva release inmutable
// sin reiniciarse (criterio de aceptación 10 y MS-3).
func TestSwapKeepsServing(t *testing.T) {
	st := newStore(t)
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "index.html"), []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	sum1, err := st.Publish(src, Options{})
	if err != nil {
		t.Fatal(err)
	}
	srv, err := server.New(server.Options{Root: sum1.ReleaseDir, Addr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		req := httptest.NewRequest("GET", "/", nil)
		rr := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rr, req)
		if rr.Code != 200 || !strings.Contains(rr.Body.String(), want) {
			t.Fatalf("GET / = %d %q, esperaba %q", rr.Code, rr.Body.String(), want)
		}
	}
	check("v1")
	src2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(src2, "index.html"), []byte("v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	sum2, err := st.Publish(src2, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.SetRoot(sum2.ReleaseDir); err != nil {
		t.Fatal(err)
	}
	check("v2")
}

// TestPrepareDoesNotTouchCurrentAndActivateFreezesContent verifica MS-1 a nivel
// de Store: Prepare no toca la release activa ni r-*, devuelve hashes SHA-256, y
// Activate publica exactamente la foto preparada aunque la fuente cambie.
func TestPrepareDoesNotTouchCurrentAndActivateFreezesContent(t *testing.T) {
	st := newStore(t)

	// 1. Publicar v1.
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "index.html"), []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	v1Sum, err := st.Publish(src, Options{})
	if err != nil {
		t.Fatal(err)
	}

	// 2. Editar fuente a v2 y solo preparar (múltiples revisiones no consumen historial).
	if err := os.WriteFile(filepath.Join(src, "index.html"), []byte("v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	sum, err := st.Prepare(src, Options{})
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if sum.ReleaseID == "" || !strings.HasPrefix(sum.ReleaseID, "rel-") {
		t.Fatalf("ReleaseID inválido: %q", sum.ReleaseID)
	}
	if len(sum.FileList) != 1 || sum.FileList[0].Path != "index.html" || len(sum.FileList[0].SHA256) != 64 {
		t.Fatalf("FileList = %+v", sum.FileList)
	}
	// Hacer otra revisión más para confirmar que no consume r-*.
	if _, err := st.Prepare(src, Options{}); err != nil {
		t.Fatalf("Prepare 2: %v", err)
	}

	// La release activa debe seguir siendo v1 y no debe haber archivadas.
	if st.ActiveDir() != v1Sum.ReleaseDir {
		t.Fatalf("Prepare cambió ActiveDir: %q != %q", st.ActiveDir(), v1Sum.ReleaseDir)
	}
	got, err := os.ReadFile(filepath.Join(st.ActiveDir(), "index.html"))
	if err != nil || string(got) != "v1" {
		t.Fatalf("active = %q (err %v), esperaba v1", got, err)
	}
	if archives := len(st.ArchivedDirs()); archives != 0 {
		t.Fatalf("Prepare no debía crear archivos de historial: %d", archives)
	}

	// 3. Cambiar la fuente a v3 y activar el releaseId de v2.
	if err := os.WriteFile(filepath.Join(src, "index.html"), []byte("v3"), 0o644); err != nil {
		t.Fatal(err)
	}
	act, err := st.Activate(sum.ReleaseID)
	if err != nil {
		t.Fatalf("Activate: %v", err)
	}
	if act.ReleaseDir != st.ActiveDir() {
		t.Fatalf("ReleaseDir = %q, ActiveDir = %q", act.ReleaseDir, st.ActiveDir())
	}
	got, err = os.ReadFile(filepath.Join(st.ActiveDir(), "index.html"))
	if err != nil || string(got) != "v2" {
		t.Fatalf("active tras Activate = %q (err %v), esperaba v2", got, err)
	}

	// Debe quedar exactamente una release archivada (v1).
	if archives := len(st.ArchivedDirs()); archives != 1 {
		t.Fatalf("archivos r-* archivados = %d, esperaba 1", archives)
	}
}

func TestActivateRejectsInvalidIDAndTampering(t *testing.T) {
	st := newStore(t)
	if _, err := st.Activate("../escape"); err == nil {
		t.Fatal("esperaba rechazo para releaseId con traversal")
	}

	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "index.html"), []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	sum, err := st.Prepare(src, Options{})
	if err != nil {
		t.Fatal(err)
	}
	// Alterar el archivo en pending/ debe hacer fallar la verificación SHA-256.
	tampered := filepath.Join(st.Dir, "pending", sum.ReleaseID, "index.html")
	if err := os.WriteFile(tampered, []byte("modificado"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Activate(sum.ReleaseID); err == nil {
		t.Fatal("esperaba error de integridad al alterar pending/")
	}
}

func TestListReleasesActivateExistingStagePreviewAndScanFilePath(t *testing.T) {
	st := newStore(t)
	src := t.TempDir()
	_ = os.WriteFile(filepath.Join(src, "index.html"), []byte("<h1>v1</h1>"), 0o644)
	_ = os.WriteFile(filepath.Join(src, "foto.png"), []byte("png"), 0o644)
	_ = os.WriteFile(filepath.Join(src, "app.js"), []byte("console.log(1)"), 0o644)
	_ = os.WriteFile(filepath.Join(src, "doc.pdf"), []byte("%PDF-1.4"), 0o644)
	_ = os.WriteFile(filepath.Join(src, "audio.mp3"), []byte("ID3"), 0o644)

	if _, err := st.Publish(src, Options{}); err != nil {
		t.Fatalf("Publish v1: %v", err)
	}
	_ = os.WriteFile(filepath.Join(src, "index.html"), []byte("<h1>v2</h1>"), 0o644)
	if _, err := st.Publish(src, Options{}); err != nil {
		t.Fatalf("Publish v2: %v", err)
	}

	list, err := st.ListReleases()
	if err != nil || len(list) != 2 {
		t.Fatalf("ListReleases: %+v err=%v", list, err)
	}
	var prevID string
	for _, r := range list {
		if !r.Active {
			prevID = r.ID
		}
	}
	if prevID == "" {
		t.Fatal("no se encontró release anterior inactiva")
	}
	if _, err := st.ActivateExisting(prevID); err != nil {
		t.Fatalf("ActivateExisting(%q): %v", prevID, err)
	}
	if _, err := st.ActivateExisting("../bad"); err == nil {
		t.Fatal("ActivateExisting debía rechazar ID inválido")
	}

	previewDir := filepath.Join(t.TempDir(), "preview")
	prevSum, err := StagePreview(src, previewDir, Options{})
	if err != nil || prevSum.Files == 0 {
		t.Fatalf("StagePreview: %+v err=%v", prevSum, err)
	}

	secretFile := filepath.Join(t.TempDir(), "cfg.env")
	fakeStripe := "sk" + "_live_" + strings.Repeat("0", 24)
	fakeJWT := "eyJhbGciOiJIUzI1NiJ9." + "abcdef123456." + "sig1234567890"
	_ = os.WriteFile(secretFile, []byte("STRIPE_KEY="+fakeStripe+"\nAuthorization: Bearer "+fakeJWT+"\n"), 0o644)
	findings, _, err := ScanFilePath(secretFile, "cfg.env")
	if err != nil || len(findings) == 0 {
		t.Fatalf("ScanFilePath: findings=%+v err=%v", findings, err)
	}
	if msg := (&SecretsError{Findings: findings}).Error(); !strings.Contains(msg, "secreto") {
		t.Fatalf("SecretsError.Error() inesperado: %q", msg)
	}
}
