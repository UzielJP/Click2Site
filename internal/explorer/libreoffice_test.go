package explorer

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestLibreOfficeProfileURIFormatting(t *testing.T) {
	gotWin := libreOfficeProfileURI(`C:\Users\Demo User\AppData\Local\lo profile`)
	if gotWin != "file:///C:/Users/Demo%20User/AppData/Local/lo%20profile" {
		t.Fatalf("URI Windows inesperada: %q", gotWin)
	}
	gotUnix := libreOfficeProfileURI("/tmp/suiso cache/profile")
	if gotUnix != "file:///tmp/suiso%20cache/profile" {
		t.Fatalf("URI Unix inesperada: %q", gotUnix)
	}
}

func TestConvertOfficeToPDFUnavailableAndUnsupported(t *testing.T) {
	root := t.TempDir()
	cacheDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "folleto.pub"), []byte("dummy-pub"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notas.txt"), []byte("hola"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := Open(Options{Root: root, MetaDir: filepath.Join(t.TempDir(), "meta")})
	if err != nil {
		t.Fatal(err)
	}

	restore := SetLibreOfficeHooksForTest(func() string { return "" }, nil)
	defer restore()

	caps := DetectLibreOffice()
	if caps.Available {
		t.Fatalf("esperaba Available=false cuando no hay soffice")
	}

	if _, _, err := st.ConvertOfficeToPDF(context.Background(), "folleto.pub", cacheDir); !errors.Is(err, ErrLibreOfficeUnavailable) {
		t.Fatalf("esperaba ErrLibreOfficeUnavailable, obtuve %v", err)
	}

	if _, _, err := st.ConvertOfficeToPDF(context.Background(), "notas.txt", cacheDir); !errors.Is(err, ErrLibreOfficeUnsupported) {
		t.Fatalf("esperaba ErrLibreOfficeUnsupported para .txt, obtuve %v", err)
	}
}

func TestConvertOfficeToPDFPathJailCacheAndImmutability(t *testing.T) {
	root := t.TempDir()
	cacheDir := t.TempDir()
	origBytes := []byte("contenido-binario-original-doc")
	docPath := filepath.Join(root, "-tricky name.doc")
	if err := os.WriteFile(docPath, origBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := Open(Options{Root: root, MetaDir: filepath.Join(t.TempDir(), "meta")})
	if err != nil {
		t.Fatal(err)
	}

	var calls atomic.Int32
	fakePDF := []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\n%%EOF\n")
	restore := SetLibreOfficeHooksForTest(
		func() string { return "/fake/soffice" },
		func(ctx context.Context, binPath, profileDir, inputFile, outDir string) error {
			calls.Add(1)
			// Confirmar que inputFile usa un nombre neutro fuera de root (anti flag-injection y sin tocar original).
			if filepath.Base(inputFile) != "input.doc" {
				t.Errorf("inputFile debía ser neutro (input.doc), obtuve %q", inputFile)
			}
			if isWithinRoot(root, inputFile) || isWithinRoot(root, outDir) || isWithinRoot(root, profileDir) {
				t.Errorf("LibreOffice jamás debe escribir dentro de root")
			}
			return os.WriteFile(filepath.Join(outDir, "input.pdf"), fakePDF, 0o600)
		},
	)
	defer restore()

	// 1. Bloquear traversal fuera de root.
	for _, bad := range []string{"../secreto.doc", `C:\Windows\win.ini`, "/etc/passwd"} {
		if _, _, err := st.ConvertOfficeToPDF(context.Background(), bad, cacheDir); !errors.Is(err, ErrOutsideRoot) {
			t.Fatalf("ruta %q debía dar ErrOutsideRoot, obtuve %v", bad, err)
		}
	}

	// 2. Primera conversión: cache miss -> invoca LibreOffice una vez.
	pdf1, cached1, err := st.ConvertOfficeToPDF(context.Background(), "-tricky name.doc", cacheDir)
	if err != nil {
		t.Fatalf("ConvertOfficeToPDF miss falló: %v", err)
	}
	if cached1 {
		t.Fatal("primera conversión no debería ser hit de caché")
	}
	if calls.Load() != 1 {
		t.Fatalf("esperaba 1 llamada a LibreOffice, hubo %d", calls.Load())
	}
	gotBytes, err := os.ReadFile(pdf1)
	if err != nil || !bytes.Equal(gotBytes, fakePDF) {
		t.Fatalf("PDF cacheado inesperado: err=%v len=%d", err, len(gotBytes))
	}

	// 3. Segunda conversión sin cambios: cache hit -> NO invoca LibreOffice.
	pdf2, cached2, err := st.ConvertOfficeToPDF(context.Background(), "-tricky name.doc", cacheDir)
	if err != nil {
		t.Fatalf("ConvertOfficeToPDF hit falló: %v", err)
	}
	if !cached2 || pdf2 != pdf1 || calls.Load() != 1 {
		t.Fatalf("esperaba hit en %s con calls=1, obtuve cached=%v path=%s calls=%d", pdf1, cached2, pdf2, calls.Load())
	}

	// 4. Si el archivo cambia de tamaño/mtime, invalida caché y reconvierte.
	future := time.Now().Add(5 * time.Second)
	updated := append(append([]byte(nil), origBytes...), []byte("-v2")...)
	if err := os.WriteFile(docPath, updated, 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(docPath, future, future)

	pdf3, cached3, err := st.ConvertOfficeToPDF(context.Background(), "-tricky name.doc", cacheDir)
	if err != nil {
		t.Fatalf("ConvertOfficeToPDF tras cambio falló: %v", err)
	}
	if cached3 || pdf3 == pdf1 || calls.Load() != 2 {
		t.Fatalf("cambio de archivo debía invalidar caché: cached=%v same=%v calls=%d", cached3, pdf3 == pdf1, calls.Load())
	}

	// 5. El archivo original en root jamás fue modificado ni se crearon archivos .~lock.*.
	rootEntries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(rootEntries) != 1 || rootEntries[0].Name() != "-tricky name.doc" {
		t.Fatalf("root fue ensuciado por conversión LibreOffice: %+v", rootEntries)
	}
	curOrig, _ := os.ReadFile(docPath)
	if !bytes.Equal(curOrig, updated) {
		t.Fatal("el archivo original fue alterado")
	}
}

func TestConvertOfficeToPDFRejectsInvalidOutputAndEnforcesTimeout(t *testing.T) {
	root := t.TempDir()
	cacheDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "presentacion.odp"), []byte("dummy-odp"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := Open(Options{Root: root, MetaDir: filepath.Join(t.TempDir(), "meta")})
	if err != nil {
		t.Fatal(err)
	}

	// Salida corrupta (sin cabecera %PDF-) debe rechazarse.
	restore := SetLibreOfficeHooksForTest(
		func() string { return "/fake/soffice" },
		func(ctx context.Context, binPath, profileDir, inputFile, outDir string) error {
			return os.WriteFile(filepath.Join(outDir, "input.pdf"), []byte("NOT A PDF"), 0o600)
		},
	)
	if _, _, err := st.ConvertOfficeToPDF(context.Background(), "presentacion.odp", cacheDir); err == nil || !strings.Contains(err.Error(), "PDF válido") {
		restore()
		t.Fatalf("esperaba rechazo por salida PDF inválida, obtuve %v", err)
	}
	restore()

	// Cancelación / timeout propagada al runner.
	restore2 := SetLibreOfficeHooksForTest(
		func() string { return "/fake/soffice" },
		func(ctx context.Context, binPath, profileDir, inputFile, outDir string) error {
			<-ctx.Done()
			return ctx.Err()
		},
	)
	defer restore2()

	tCtx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, _, err := st.ConvertOfficeToPDF(tCtx, "presentacion.odp", cacheDir); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("esperaba DeadlineExceeded, obtuve %v", err)
	}
}
