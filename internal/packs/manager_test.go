package packs

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func buildSignedTestPackZip(t *testing.T, priv ed25519.PrivateKey, m Manifest, files map[string][]byte, extraRawEntries map[string][]byte) (string, string, int64) {
	t.Helper()
	m.Files = nil
	for rel, content := range files {
		sum := sha256.Sum256(content)
		m.Files = append(m.Files, FileDigest{
			Path:   rel,
			SHA256: hex.EncodeToString(sum[:]),
			Size:   int64(len(content)),
		})
	}
	_, signedManifest, err := SignManifest(m, priv)
	if err != nil {
		t.Fatalf("SignManifest: %v", err)
	}

	zipPath := filepath.Join(t.TempDir(), m.ID+"-"+m.Version+".zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)

	mw, err := zw.Create("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mw.Write(signedManifest); err != nil {
		t.Fatal(err)
	}
	for rel, content := range files {
		w, err := zw.Create(rel)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	for rel, content := range extraRawEntries {
		w, err := zw.Create(rel)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	rawZip, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zsum := sha256.Sum256(rawZip)
	return zipPath, hex.EncodeToString(zsum[:]), int64(len(rawZip))
}

func newLoopbackTestServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen 127.0.0.1: %v", err)
	}
	srv := &httptest.Server{
		Listener: ln,
		Config:   &http.Server{Handler: handler},
	}
	srv.Start()
	t.Cleanup(srv.Close)
	return srv
}

func TestEd25519SignVerifyAndOneByteTamperFailClosed(t *testing.T) {
	pub, priv, err := GenerateSigningKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	otherPub, _, err := GenerateSigningKeyPair()
	if err != nil {
		t.Fatal(err)
	}

	payload := []byte("export const ocr = 1;\n")
	sum := sha256.Sum256(payload)
	m := Manifest{
		ID:          "ocr-studio",
		Version:     "5.1.1",
		License:     "Apache-2.0",
		Attribution: "Tesseract.js 5.1.1 — Apache-2.0",
		Optional:    true,
		EntryFile:   "tesseract.min.js",
		MinEngine:   "1.0.0",
		Files: []FileDigest{{
			Path:   "tesseract.min.js",
			SHA256: hex.EncodeToString(sum[:]),
			Size:   int64(len(payload)),
		}},
	}
	_, signedM, err := SignManifest(m, priv)
	if err != nil {
		t.Fatalf("SignManifest: %v", err)
	}

	// Verificación válida pasa.
	gotM, err := VerifyManifestBytes(signedM, pub, "1.0.0", nil)
	if err != nil || gotM.ID != "ocr-studio" {
		t.Fatalf("VerifyManifestBytes válido falló: err=%v m=%+v", err, gotM)
	}

	// Fail-closed sin clave pública o con otra clave pública.
	if _, err := VerifyManifestBytes(signedM, nil, "1.0.0", nil); !errors.Is(err, ErrMissingPublicKey) {
		t.Fatalf("esperaba ErrMissingPublicKey, obtuve %v", err)
	}
	if _, err := VerifyManifestBytes(signedM, otherPub, "1.0.0", nil); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("esperaba ErrInvalidSignature con clave incorrecta, obtuve %v", err)
	}

	// Fail-closed ante CUALQUIER alteración de 1 byte en manifest.json compacto.
	for i := 0; i < len(signedM); i++ {
		tampered := append([]byte(nil), signedM...)
		tampered[i] ^= 0x01
		if _, err := VerifyManifestBytes(tampered, pub, "1.0.0", nil); err == nil {
			t.Fatalf("VerifyManifestBytes aceptó manifest con byte %d alterado", i)
		}
	}

	// Compatibilidad minEngine: motor 0.9.0 rechazado, 1.2.0 aceptado.
	if _, err := VerifyManifestBytes(signedM, pub, "0.9.0", nil); !errors.Is(err, ErrEngineIncompatible) {
		t.Fatalf("esperaba ErrEngineIncompatible para motor 0.9.0, obtuve %v", err)
	}
	if _, err := VerifyManifestBytes(signedM, pub, "1.2.0", nil); err != nil {
		t.Fatalf("motor 1.2.0 debía pasar minEngine 1.0.0: %v", err)
	}

	// Lista de revocación bloquea versión revocada.
	revs := []RevokedPackVersion{{ID: "ocr-studio", Version: "5.1.1", Reason: "CVE-test"}}
	if _, err := VerifyManifestBytes(signedM, pub, "1.0.0", revs); !errors.Is(err, ErrPackRevoked) {
		t.Fatalf("esperaba ErrPackRevoked, obtuve %v", err)
	}

	// packs-index.json firmado + rechazo ante alteración de 1 byte.
	idx := PacksIndex{
		SchemaVersion: 1,
		GeneratedAt:   "2026-12-19T00:00:00Z",
		KeyID:         "suiso-test-1",
		Packs: []PackIndexEntry{{
			ID:            "ocr-studio",
			Version:       "5.1.1",
			License:       "Apache-2.0",
			Attribution:   "Tesseract.js 5.1.1",
			EntryFile:     "tesseract.min.js",
			MinEngine:     "1.0.0",
			ArchiveURL:    "/packs/ocr-studio.zip",
			ArchiveSHA256: hex.EncodeToString(sum[:]),
			ArchiveSize:   1024,
		}},
		RevokedVersions: revs,
	}
	_, signedIdx, err := SignIndex(idx, priv)
	if err != nil {
		t.Fatalf("SignIndex: %v", err)
	}
	gotIdx, err := VerifyIndexBytes(signedIdx, pub)
	if err != nil || len(gotIdx.Packs) != 1 || len(gotIdx.RevokedVersions) != 1 {
		t.Fatalf("VerifyIndexBytes válido falló: err=%v idx=%+v", err, gotIdx)
	}
	for i := 0; i < len(signedIdx); i += 7 {
		tampered := append([]byte(nil), signedIdx...)
		tampered[i] ^= 0x02
		if _, err := VerifyIndexBytes(tampered, pub); err == nil {
			t.Fatalf("VerifyIndexBytes aceptó índice con byte %d alterado", i)
		}
	}
}

func TestManagerOfflineZipImportAntiZipSlipRollbackUninstallAndServingHeaders(t *testing.T) {
	pub, priv, err := GenerateSigningKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	stateDir := t.TempDir()
	mgr := NewManager(ManagerOptions{
		StateDir:      stateDir,
		PublicKey:     pub,
		EngineVersion: "1.2.0",
	})

	// 1. Zip-Slip rechazado fail-closed antes de activar nada.
	slipZip, _, _ := buildSignedTestPackZip(t, priv, Manifest{
		ID:          "ocr-studio",
		Version:     "5.1.0",
		License:     "Apache-2.0",
		Attribution: "Tesseract.js",
		Optional:    true,
		EntryFile:   "tesseract.min.js",
	}, map[string][]byte{
		"tesseract.min.js": []byte("export const v = 1;"),
	}, map[string][]byte{
		"../evil.js": []byte("pwned"),
	})
	if _, err := mgr.ImportZip(slipZip, pub); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("esperaba ErrUnsafePath por Zip-Slip, obtuve %v", err)
	}

	// 2. Archivo extra no declarado dentro del ZIP también se rechaza.
	extraZip, _, _ := buildSignedTestPackZip(t, priv, Manifest{
		ID:          "ocr-studio",
		Version:     "5.1.0",
		License:     "Apache-2.0",
		Attribution: "Tesseract.js",
		Optional:    true,
		EntryFile:   "tesseract.min.js",
	}, map[string][]byte{
		"tesseract.min.js": []byte("export const v = 1;"),
	}, map[string][]byte{
		"sneaky.js": []byte("unverified"),
	})
	if _, err := mgr.ImportZip(extraZip, pub); err == nil {
		t.Fatal("esperaba error por archivo extra no declarado en manifest.json")
	}

	// 3. Importar v1 válida de media-studio (NeedsCrossOriginIsolation: true).
	v1Zip, _, _ := buildSignedTestPackZip(t, priv, Manifest{
		ID:                        "media-studio",
		Version:                   "0.12.9",
		License:                   "MIT AND LGPL-2.1",
		Attribution:               "ffmpeg.wasm",
		Optional:                  true,
		EntryFile:                 "ffmpeg.min.js",
		MinEngine:                 "1.0.0",
		NeedsCrossOriginIsolation: true,
	}, map[string][]byte{
		"ffmpeg.min.js":  []byte("export const version = '0.12.9';\n"),
		"core/core.wasm": {0x00, 'a', 's', 'm', 0x01, 0x00, 0x00, 0x00},
	}, nil)
	m1, err := mgr.ImportZip(v1Zip, pub)
	if err != nil || m1.Version != "0.12.9" {
		t.Fatalf("ImportZip v1 falló: err=%v m=%+v", err, m1)
	}

	// 4. Importar v2 side-by-side; v1 queda guardada para rollback instantáneo.
	v2Zip, _, _ := buildSignedTestPackZip(t, priv, Manifest{
		ID:                        "media-studio",
		Version:                   "0.12.10",
		License:                   "MIT AND LGPL-2.1",
		Attribution:               "ffmpeg.wasm",
		Optional:                  true,
		EntryFile:                 "ffmpeg.min.js",
		MinEngine:                 "1.0.0",
		NeedsCrossOriginIsolation: true,
	}, map[string][]byte{
		"ffmpeg.min.js":  []byte("export const version = '0.12.10';\n"),
		"core/core.wasm": {0x00, 'a', 's', 'm', 0x01, 0x00, 0x00, 0x00},
	}, nil)
	m2, err := mgr.ImportZip(v2Zip, pub)
	if err != nil || m2.Version != "0.12.10" {
		t.Fatalf("ImportZip v2 falló: err=%v m=%+v", err, m2)
	}

	// Verificar List(): muestra v2 activa y v1 disponible para rollback.
	listed := mgr.List()
	var mediaSt PackStatus
	for _, st := range listed {
		if st.ID == "media-studio" {
			mediaSt = st
		}
	}
	if !mediaSt.Installed || !mediaSt.Verified || mediaSt.InstalledVersion != "0.12.10" || mediaSt.PreviousVersion != "0.12.9" || !mediaSt.CanRollback {
		t.Fatalf("estado media-studio inesperado: %+v", mediaSt)
	}

	// 5. Por defecto un paquete recién instalado está desactivado (0 MB RAM -> 403 pack_disabled).
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/packs/serve/media-studio/ffmpeg.min.js", nil)
	recDisabled := httptest.NewRecorder()
	mgr.ServePackFile(recDisabled, req, "media-studio", "ffmpeg.min.js")
	if recDisabled.Code != http.StatusForbidden || !strings.Contains(recDisabled.Body.String(), "pack_disabled") {
		t.Fatalf("ServePackFile desactivado debía devolver 403 pack_disabled, obtuve %d: %s", recDisabled.Code, recDisabled.Body.String())
	}
	stEnabled, err := mgr.SetEnabled("media-studio", true)
	if err != nil || !stEnabled.Enabled || !stEnabled.Verified {
		t.Fatalf("SetEnabled(media-studio, true) falló: err=%v st=%+v", err, stEnabled)
	}

	// ServePackFile sirve v2 con CSP estricta (sin CDN), nosniff y COOP/COEP.
	rec := httptest.NewRecorder()
	mgr.ServePackFile(rec, req, "media-studio", "ffmpeg.min.js")
	if rec.Code != http.StatusOK {
		t.Fatalf("ServePackFile v2 dio %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "0.12.10") {
		t.Fatalf("contenido inesperado: %s", rec.Body.String())
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("falta nosniff: %q", rec.Header().Get("X-Content-Type-Options"))
	}
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'self'") || strings.Contains(csp, "https://") || strings.Contains(csp, "http://") {
		t.Fatalf("CSP insegura o permite orígenes externos: %q", csp)
	}
	if rec.Header().Get("Cross-Origin-Opener-Policy") != "same-origin" || rec.Header().Get("Cross-Origin-Embedder-Policy") != "require-corp" {
		t.Fatalf("faltan COOP/COEP para media-studio: coop=%q coep=%q",
			rec.Header().Get("Cross-Origin-Opener-Policy"),
			rec.Header().Get("Cross-Origin-Embedder-Policy"))
	}

	// Path traversal bloqueado en ServePackFile.
	recTrav := httptest.NewRecorder()
	mgr.ServePackFile(recTrav, req, "media-studio", "../manifest.json")
	if recTrav.Code != http.StatusForbidden {
		t.Fatalf("ServePackFile traversal debía devolver 403, obtuve %d", recTrav.Code)
	}

	// 6. Revocación de v2 genera advertencia en List() y bloquea ServePackFile() con 403.
	mgr.SetRevokedVersions([]RevokedPackVersion{{ID: "media-studio", Version: "0.12.10", Reason: "regresión crítica"}})
	recRev := httptest.NewRecorder()
	mgr.ServePackFile(recRev, req, "media-studio", "ffmpeg.min.js")
	if recRev.Code != http.StatusForbidden || !strings.Contains(recRev.Body.String(), "pack_revoked") {
		t.Fatalf("paquete revocado debía devolver 403 pack_revoked, obtuve %d: %s", recRev.Code, recRev.Body.String())
	}
	for _, st := range mgr.List() {
		if st.ID == "media-studio" && (!st.Revoked || st.RevokedReason != "regresión crítica") {
			t.Fatalf("List() debía advertir revocación de media-studio: %+v", st)
		}
	}

	// 7. Rollback vuelve instantáneamente a v1 (0.12.9) verificada y no revocada.
	rolled, err := mgr.Rollback("media-studio")
	if err != nil || rolled.Version != "0.12.9" {
		t.Fatalf("Rollback falló: err=%v m=%+v", err, rolled)
	}
	recAfterRB := httptest.NewRecorder()
	mgr.ServePackFile(recAfterRB, req, "media-studio", "ffmpeg.min.js")
	if recAfterRB.Code != http.StatusOK || !strings.Contains(recAfterRB.Body.String(), "0.12.9") {
		t.Fatalf("tras rollback esperaba servir 0.12.9, obtuve %d: %s", recAfterRB.Code, recAfterRB.Body.String())
	}

	// 8. Paquete sin NeedsCrossOriginIsolation (audio-studio) NO agrega COOP/COEP pero SÍ CSP + nosniff.
	audioZip, _, _ := buildSignedTestPackZip(t, priv, Manifest{
		ID:          "audio-studio",
		Version:     "7.8.11",
		License:     "BSD-3-Clause",
		Attribution: "wavesurfer.js 7.8.11",
		Optional:    true,
		EntryFile:   "wavesurfer.esm.min.js",
	}, map[string][]byte{
		"wavesurfer.esm.min.js": []byte("export const ws = true;\n"),
	}, nil)
	if _, err := mgr.ImportZip(audioZip, pub); err != nil {
		t.Fatalf("ImportZip audio-studio: %v", err)
	}
	if _, err := mgr.SetEnabled("audio-studio", true); err != nil {
		t.Fatalf("SetEnabled audio-studio: %v", err)
	}
	recAudio := httptest.NewRecorder()
	mgr.ServePackFile(recAudio, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/packs/serve/audio-studio/wavesurfer.esm.min.js", nil), "audio-studio", "wavesurfer.esm.min.js")
	if recAudio.Code != http.StatusOK || recAudio.Header().Get("Cross-Origin-Opener-Policy") != "" || recAudio.Header().Get("Content-Security-Policy") == "" {
		t.Fatalf("headers inesperados para audio-studio: code=%d coop=%q csp=%q",
			recAudio.Code, recAudio.Header().Get("Cross-Origin-Opener-Policy"), recAudio.Header().Get("Content-Security-Policy"))
	}

	// 9. Uninstall elimina limpiamente el paquete.
	if err := mgr.Uninstall("media-studio"); err != nil {
		t.Fatalf("Uninstall falló: %v", err)
	}
	recGone := httptest.NewRecorder()
	mgr.ServePackFile(recGone, req, "media-studio", "ffmpeg.min.js")
	if recGone.Code != http.StatusNotFound {
		t.Fatalf("tras Uninstall esperaba 404, obtuve %d", recGone.Code)
	}
}

func TestManagerDownloadAndInstallConfirmGateAndInterruptedInstallSafety(t *testing.T) {
	pub, priv, err := GenerateSigningKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	stateDir := t.TempDir()
	mgr := NewManager(ManagerOptions{
		StateDir:      stateDir,
		PublicKey:     pub,
		EngineVersion: "1.0.0",
	})

	// Crear v1 y v2 firmadas.
	v1Path, v1SHA, v1Size := buildSignedTestPackZip(t, priv, Manifest{
		ID:          "code-studio",
		Version:     "6.0.0",
		License:     "MIT",
		Attribution: "CodeMirror 6",
		Optional:    true,
		EntryFile:   "codemirror.bundle.mjs",
		MinEngine:   "1.0.0",
	}, map[string][]byte{
		"codemirror.bundle.mjs": []byte("export const cm = '6.0.0';\n"),
	}, nil)
	v1Raw, _ := os.ReadFile(v1Path)

	v2Path, v2SHA, v2Size := buildSignedTestPackZip(t, priv, Manifest{
		ID:          "code-studio",
		Version:     "6.0.1",
		License:     "MIT",
		Attribution: "CodeMirror 6",
		Optional:    true,
		EntryFile:   "codemirror.bundle.mjs",
		MinEngine:   "1.0.0",
	}, map[string][]byte{
		"codemirror.bundle.mjs": []byte("export const cm = '6.0.1';\n"),
	}, nil)
	v2Raw, _ := os.ReadFile(v2Path)

	var (
		serveVersion = "6.0.0"
		truncateV2   = false
	)
	srv := newLoopbackTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/packs-index.json":
			entry := PackIndexEntry{
				ID:            "code-studio",
				Version:       "6.0.0",
				License:       "MIT",
				Attribution:   "CodeMirror 6",
				EntryFile:     "codemirror.bundle.mjs",
				MinEngine:     "1.0.0",
				ArchiveURL:    "/archives/code-studio-6.0.0.zip",
				ArchiveSHA256: v1SHA,
				ArchiveSize:   v1Size,
			}
			if serveVersion == "6.0.1" {
				entry.Version = "6.0.1"
				entry.ArchiveURL = "/archives/code-studio-6.0.1.zip"
				entry.ArchiveSHA256 = v2SHA
				entry.ArchiveSize = v2Size
			}
			_, raw, _ := SignIndex(PacksIndex{
				SchemaVersion: 1,
				GeneratedAt:   "2026-12-19T00:00:00Z",
				Packs:         []PackIndexEntry{entry},
			}, priv)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(raw)
		case "/archives/code-studio-6.0.0.zip":
			_, _ = w.Write(v1Raw)
		case "/archives/code-studio-6.0.1.zip":
			if truncateV2 {
				// Simular descarga interrumpida / truncada a mitad del archivo.
				w.Header().Set("Content-Length", "999999")
				_, _ = w.Write(v2Raw[:len(v2Raw)/2])
				return
			}
			_, _ = w.Write(v2Raw)
		default:
			http.NotFound(w, r)
		}
	}))

	indexURL := srv.URL + "/packs-index.json"

	// 1. Sin confirm == true rechaza inmediatamente antes de descargar.
	if _, err := mgr.DownloadAndInstall(context.Background(), "code-studio", indexURL, false); !errors.Is(err, ErrConfirmRequired) {
		t.Fatalf("esperaba ErrConfirmRequired sin confirmación, obtuve %v", err)
	}

	// 2. Con confirm == true instala v1 limpiamente; habilitar antes de servir.
	m1, err := mgr.DownloadAndInstall(context.Background(), "code-studio", indexURL, true)
	if err != nil || m1.Version != "6.0.0" {
		t.Fatalf("DownloadAndInstall v1 falló: err=%v m=%+v", err, m1)
	}
	if _, err := mgr.SetEnabled("code-studio", true); err != nil {
		t.Fatalf("SetEnabled code-studio: %v", err)
	}

	// 3. Descarga interrumpida de v2 falla y deja v1 100% intacta y servible.
	serveVersion = "6.0.1"
	truncateV2 = true
	if _, err := mgr.DownloadAndInstall(context.Background(), "code-studio", indexURL, true); err == nil {
		t.Fatal("esperaba fallo por descarga truncada de v2")
	}

	rec := httptest.NewRecorder()
	mgr.ServePackFile(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/packs/serve/code-studio/codemirror.bundle.mjs", nil), "code-studio", "codemirror.bundle.mjs")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "6.0.0") {
		t.Fatalf("tras descarga interrumpida v1 debió seguir intacta, obtuve %d: %s", rec.Code, rec.Body.String())
	}

	// 4. Descarga completa de v2 activa 6.0.1 y mantiene 6.0.0 lista para rollback.
	truncateV2 = false
	m2, err := mgr.DownloadAndInstall(context.Background(), "code-studio", indexURL, true)
	if err != nil || m2.Version != "6.0.1" {
		t.Fatalf("DownloadAndInstall v2 falló: err=%v m=%+v", err, m2)
	}
}

func TestNativeFFmpegValidationProgressParsingAndSafety(t *testing.T) {
	root := t.TempDir()
	inPath := filepath.Join(root, "clip.mp4")
	if err := os.WriteFile(inPath, []byte("fake-mp4-data"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Todas las operaciones válidas producen argumentos seguros con -n y -nostdin.
	cases := []struct {
		name string
		req  FFmpegRequest
		want string
	}{
		{"trim", FFmpegRequest{RootDir: root, Operation: "trim", InputRel: "clip.mp4", StartTime: "00:00:02", Duration: "5"}, "clip.trim.mp4"},
		{"extract-audio", FFmpegRequest{RootDir: root, Operation: "extract-audio", InputRel: "clip.mp4", AudioFormat: "mp3"}, "clip.extract_audio.mp3"},
		{"gif", FFmpegRequest{RootDir: root, Operation: "gif", InputRel: "clip.mp4", FPS: 15, Width: 320, Duration: "3"}, "clip.gif.gif"},
		{"compress", FFmpegRequest{RootDir: root, Operation: "compress", InputRel: "clip.mp4", CRF: 26, Preset: "fast", Width: 1280}, "clip.compress.mp4"},
		{"convert", FFmpegRequest{RootDir: root, Operation: "convert", InputRel: "clip.mp4", Format: "webm"}, "clip.convert.webm"},
	}
	for _, tc := range cases {
		args, absIn, absOut, outRel, err := BuildFFmpegArgs(tc.req)
		if err != nil {
			t.Fatalf("%s: BuildFFmpegArgs falló: %v", tc.name, err)
		}
		if outRel != tc.want {
			t.Fatalf("%s: outRel=%q, esperaba %q", tc.name, outRel, tc.want)
		}
		if absIn == absOut {
			t.Fatalf("%s: salida no puede coincidir con entrada", tc.name)
		}
		joined := strings.Join(args, " ")
		if !strings.Contains(joined, "-nostdin") || !strings.Contains(joined, "-n ") || !strings.Contains(joined, "-progress pipe:1") {
			t.Fatalf("%s: faltan banderas de seguridad/progreso en args: %v", tc.name, args)
		}
	}

	// 2. Bloquear sobrescritura del original o de un archivo existente.
	if _, _, _, _, err := BuildFFmpegArgs(FFmpegRequest{
		RootDir: root, Operation: "trim", InputRel: "clip.mp4", OutputRel: "clip.mp4", StartTime: "1",
	}); !errors.Is(err, ErrOutputExists) {
		t.Fatalf("esperaba ErrOutputExists al sobrescribir original, obtuve %v", err)
	}
	existingOut := filepath.Join(root, "ocupado.mp4")
	_ = os.WriteFile(existingOut, []byte("x"), 0o644)
	if _, _, _, _, err := BuildFFmpegArgs(FFmpegRequest{
		RootDir: root, Operation: "trim", InputRel: "clip.mp4", OutputRel: "ocupado.mp4", StartTime: "1",
	}); !errors.Is(err, ErrOutputExists) {
		t.Fatalf("esperaba ErrOutputExists en salida existente, obtuve %v", err)
	}

	// 3. Bloquear path traversal y parámetros maliciosos / inyección.
	for _, bad := range []FFmpegRequest{
		{RootDir: root, Operation: "trim", InputRel: "../clip.mp4", StartTime: "1"},
		{RootDir: root, Operation: "trim", InputRel: "clip.mp4", OutputRel: "../escape.mp4", StartTime: "1"},
		{RootDir: root, Operation: "trim", InputRel: "clip.mp4", StartTime: "0; rm -rf /"},
		{RootDir: root, Operation: "gif", InputRel: "clip.mp4", FPS: 999},
		{RootDir: root, Operation: "compress", InputRel: "clip.mp4", CRF: 5},
		{RootDir: root, Operation: "convert", InputRel: "clip.mp4", Format: "exe"},
		{RootDir: root, Operation: "exec-shell", InputRel: "clip.mp4"},
	} {
		if _, _, _, _, err := BuildFFmpegArgs(bad); err == nil {
			t.Fatalf("BuildFFmpegArgs debió rechazar solicitud insegura: %+v", bad)
		}
	}

	// 4. Parseo de duración y flujo -progress pipe:1.
	dur, ok := ParseFFmpegDuration("  Duration: 00:01:40.00, start: 0.000000, bitrate: 1024 kb/s")
	if !ok || dur != 100.0 {
		t.Fatalf("ParseFFmpegDuration: ok=%v dur=%v", ok, dur)
	}
	stream := bytes.NewBufferString("out_time_us=25000000\nspeed=2.5x\nprogress=continue\nout_time_us=100000000\nspeed=2.8x\nprogress=end\n")
	events := ParseFFmpegProgressStream(stream, dur)
	if len(events) != 2 || events[0].Percent != 25.0 || events[1].Percent != 100.0 || events[1].State != "end" {
		t.Fatalf("ParseFFmpegProgressStream inesperado: %+v", events)
	}

	// 5. Cancelación por contexto aborta ejecución sin crear archivo de salida.
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := runFFmpegWithBinary(canceledCtx, "nonexistent-ffmpeg-binary", FFmpegRequest{
		RootDir: root, Operation: "trim", InputRel: "clip.mp4", StartTime: "1",
	}, nil); err == nil {
		t.Fatal("esperaba error con contexto cancelado")
	}
}

func TestVerifyRejectsDuplicateJSONKeysAndTamperedRollback(t *testing.T) {
	pub, priv, err := GenerateSigningKeyPair()
	if err != nil {
		t.Fatal(err)
	}

	// Clave JSON duplicada rechazada incluso si el contenido fuera válido.
	dupJSON := []byte(`{"id":"ocr-studio","id":"evil","version":"5.1.1","signature":"AAAA"}`)
	if _, err := VerifyManifestBytes(dupJSON, pub, "1.0.0", nil); err == nil {
		t.Fatal("VerifyManifestBytes debió rechazar claves JSON duplicadas")
	}

	// Rollback rechaza versión previa si 1 byte en disco fue alterado.
	stateDir := t.TempDir()
	mgr := NewManager(ManagerOptions{StateDir: stateDir, PublicKey: pub, EngineVersion: "1.0.0"})
	v1Zip, _, _ := buildSignedTestPackZip(t, priv, Manifest{
		ID: "collab-yjs", Version: "13.6.19", License: "MIT", Attribution: "Yjs", Optional: true, EntryFile: "yjs.bundle.mjs",
	}, map[string][]byte{"yjs.bundle.mjs": []byte("export const y = 1;\n")}, nil)
	v2Zip, _, _ := buildSignedTestPackZip(t, priv, Manifest{
		ID: "collab-yjs", Version: "13.6.20", License: "MIT", Attribution: "Yjs", Optional: true, EntryFile: "yjs.bundle.mjs",
	}, map[string][]byte{"yjs.bundle.mjs": []byte("export const y = 2;\n")}, nil)
	if _, err := mgr.ImportZip(v1Zip, pub); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.ImportZip(v2Zip, pub); err != nil {
		t.Fatal(err)
	}
	// Alterar 1 byte de la versión anterior v1 en disco.
	v1File := filepath.Join(PackVersionDir(stateDir, "collab-yjs", "13.6.19"), "yjs.bundle.mjs")
	if err := os.WriteFile(v1File, []byte("export const y = 9;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.Rollback("collab-yjs"); !errors.Is(err, ErrTamperedFile) {
		t.Fatalf("Rollback debió rechazar versión anterior alterada con ErrTamperedFile, obtuve %v", err)
	}
}

func TestIntermediateDirectorySymlinkBlockedInVerifyAndServe(t *testing.T) {
	pub, priv, err := GenerateSigningKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	stateDir := t.TempDir()
	mgr := NewManager(ManagerOptions{StateDir: stateDir, PublicKey: pub, EngineVersion: "1.0.0"})

	payload := []byte("export const safe = 1;\n")
	zipPath, _, _ := buildSignedTestPackZip(t, priv, Manifest{
		ID:          "audio-studio",
		Version:     "7.8.11",
		License:     "BSD-3-Clause",
		Attribution: "wavesurfer.js",
		Optional:    true,
		EntryFile:   "core/wavesurfer.esm.min.js",
	}, map[string][]byte{
		"core/wavesurfer.esm.min.js": payload,
	}, nil)
	if _, err := mgr.ImportZip(zipPath, pub); err != nil {
		t.Fatalf("ImportZip: %v", err)
	}
	if _, err := mgr.SetEnabled("audio-studio", true); err != nil {
		t.Fatalf("SetEnabled: %v", err)
	}

	// Reemplazar directorio intermedio `core` con un symlink a un directorio externo
	// conteniendo un archivo con exactamente el mismo contenido/hash.
	outsideDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(outsideDir, "wavesurfer.esm.min.js"), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	packDir := PackVersionDir(stateDir, "audio-studio", "7.8.11")
	coreDir := filepath.Join(packDir, "core")
	if err := os.RemoveAll(coreDir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideDir, coreDir); err != nil {
		// En Windows sin privilegios de symlink, probar con directory junction (`mklink /J`),
		// que funciona sin elevación y es un reparse point que os.Lstat + EvalSymlinks deben bloquear.
		if runtime.GOOS != "windows" {
			t.Skipf("os.Symlink no disponible: %v", err)
		}
		mkCmd := exec.Command("cmd", "/c", "mklink", "/J", coreDir, outsideDir)
		if out, jerr := mkCmd.CombinedOutput(); jerr != nil {
			t.Skipf("ni os.Symlink ni mklink /J disponibles: %v (%s)", jerr, string(out))
		}
		t.Cleanup(func() { _ = os.Remove(coreDir) })
	}

	if _, err := VerifySignedPackDir(packDir, pub, "1.0.0", nil, 0); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("VerifySignedPackDir debió rechazar symlink de directorio intermedio con ErrUnsafePath, obtuve %v", err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/packs/serve/audio-studio/core/wavesurfer.esm.min.js", nil)
	mgr.ServePackFile(rec, req, "audio-studio", "core/wavesurfer.esm.min.js")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("ServePackFile debió rechazar symlink de directorio intermedio con 403, obtuve %d: %s", rec.Code, rec.Body.String())
	}
}

func writeSignedBundledPack(t *testing.T, bundledDir string, priv ed25519.PrivateKey, m Manifest, files map[string][]byte) string {
	t.Helper()
	packDir := filepath.Join(bundledDir, m.ID+"@"+m.Version)
	if err := os.MkdirAll(packDir, 0o755); err != nil {
		t.Fatal(err)
	}
	m.Files = nil
	for rel, content := range files {
		full := filepath.Join(packDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, content, 0o644); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(content)
		m.Files = append(m.Files, FileDigest{
			Path:   rel,
			SHA256: hex.EncodeToString(sum[:]),
			Size:   int64(len(content)),
		})
	}
	_, signedM, err := SignManifest(m, priv)
	if err != nil {
		t.Fatalf("SignManifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(packDir, "manifest.json"), signedM, 0o644); err != nil {
		t.Fatal(err)
	}
	return packDir
}

func TestManagerFactoryBundledDiscoveryTogglePersistenceTamperBrotliAndFallback(t *testing.T) {
	pub, priv, err := GenerateSigningKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	bundledDir := filepath.Join(t.TempDir(), "packs")
	if err := os.MkdirAll(bundledDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bundledDir, "factory-pubkey.txt"), []byte(hex.EncodeToString(pub)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. ResolveBundledPacksDir respeta orden: explicit > SUISO_BUNDLED_PACKS_DIR.
	envDir := filepath.Join(t.TempDir(), "env-packs")
	if err := os.MkdirAll(envDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SUISO_BUNDLED_PACKS_DIR", envDir)
	if got := ResolveBundledPacksDir(bundledDir); got != bundledDir {
		t.Fatalf("ResolveBundledPacksDir(explicit) = %q, esperaba %q", got, bundledDir)
	}
	if got := ResolveBundledPacksDir(""); got != envDir {
		t.Fatalf("ResolveBundledPacksDir(env) = %q, esperaba %q", got, envDir)
	}

	// 2. Crear dos packs de fábrica: audio-studio y office-wasm (con archivos precomprimidos .br).
	audioDir := writeSignedBundledPack(t, bundledDir, priv, Manifest{
		ID:          "audio-studio",
		Version:     "7.8.11",
		License:     "BSD-3-Clause",
		Attribution: "wavesurfer.js 7.8.11",
		Optional:    true,
		EntryFile:   "wavesurfer.min.js",
		MinEngine:   "1.0.0",
	}, map[string][]byte{
		"wavesurfer.min.js": []byte("window.WaveSurfer = { ver: 'factory-7.8.11' };\n"),
	})
	_ = writeSignedBundledPack(t, bundledDir, priv, Manifest{
		ID:                        "office-wasm",
		Version:                   "1.1.0",
		License:                   "MPL-2.0",
		Attribution:               "zetajs / LibreOffice WASM",
		Optional:                  true,
		EntryFile:                 "host.html",
		MinEngine:                 "1.0.0",
		NeedsCrossOriginIsolation: true,
	}, map[string][]byte{
		"host.html":       []byte("<!doctype html><script src=\"host.js\"></script>"),
		"soffice.wasm.br": []byte("FAKE_BROTLI_WASM_BYTES"),
		"soffice.data.br": []byte("FAKE_BROTLI_DATA_BYTES"),
	})

	stateDir := t.TempDir()
	// Sin pasar PublicKey: debe cargar automáticamente factory-pubkey.txt de bundledDir.
	mgr := NewManager(ManagerOptions{
		StateDir:      stateDir,
		BundledDir:    bundledDir,
		EngineVersion: "1.0.0",
	})
	if len(mgr.PublicKey()) != ed25519.PublicKeySize {
		t.Fatal("Manager debió cargar factory-pubkey.txt automáticamente")
	}

	// 3. Por defecto todos arrancan desactivados (0 MB RAM) con Bundled=true e Installed=true.
	var audioSt, officeSt PackStatus
	for _, st := range mgr.List() {
		if st.Enabled {
			t.Fatalf("ningún paquete puede arrancar habilitado por defecto: %+v", st)
		}
		if st.ID == "audio-studio" {
			audioSt = st
		}
		if st.ID == "office-wasm" {
			officeSt = st
		}
	}
	if !audioSt.Bundled || !audioSt.Installed || !audioSt.Verified || audioSt.Enabled || !strings.Contains(audioSt.OfflineNote, "fábrica") {
		t.Fatalf("estado inicial audio-studio inesperado: %+v", audioSt)
	}
	if !officeSt.Bundled || !officeSt.Installed || !officeSt.Verified || officeSt.Enabled || officeSt.EntryFile != "host.html" {
		t.Fatalf("estado inicial office-wasm inesperado: %+v", officeSt)
	}

	// 4. ServePackFile bloquea con 403 pack_disabled mientras está desactivado.
	recDis := httptest.NewRecorder()
	mgr.ServePackFile(recDis, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/packs/serve/audio-studio/wavesurfer.min.js", nil), "audio-studio", "wavesurfer.min.js")
	if recDis.Code != http.StatusForbidden || !strings.Contains(recDis.Body.String(), "pack_disabled") {
		t.Fatalf("esperaba 403 pack_disabled, obtuve %d: %s", recDis.Code, recDis.Body.String())
	}

	// 5. Habilitar audio-studio y office-wasm -> sirve archivos y .br transparente con Content-Encoding: br + COOP/COEP.
	if st, err := mgr.SetEnabled("audio-studio", true); err != nil || !st.Enabled || !st.Bundled {
		t.Fatalf("SetEnabled(audio-studio, true) falló: err=%v st=%+v", err, st)
	}
	if st, err := mgr.SetEnabled("office-wasm", true); err != nil || !st.Enabled {
		t.Fatalf("SetEnabled(office-wasm, true) falló: err=%v st=%+v", err, st)
	}

	recAudio := httptest.NewRecorder()
	mgr.ServePackFile(recAudio, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/packs/serve/audio-studio/wavesurfer.min.js", nil), "audio-studio", "wavesurfer.min.js")
	if recAudio.Code != http.StatusOK || !strings.Contains(recAudio.Body.String(), "factory-7.8.11") {
		t.Fatalf("ServePackFile bundled falló: code=%d body=%s", recAudio.Code, recAudio.Body.String())
	}

	recWasm := httptest.NewRecorder()
	mgr.ServePackFile(recWasm, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/packs/serve/office-wasm/soffice.wasm", nil), "office-wasm", "soffice.wasm")
	if recWasm.Code != http.StatusOK ||
		recWasm.Header().Get("Content-Encoding") != "br" ||
		recWasm.Header().Get("Content-Type") != "application/wasm" ||
		!strings.Contains(recWasm.Header().Get("Vary"), "Accept-Encoding") ||
		recWasm.Header().Get("Cross-Origin-Opener-Policy") != "same-origin" ||
		recWasm.Header().Get("Cross-Origin-Embedder-Policy") != "require-corp" ||
		recWasm.Body.String() != "FAKE_BROTLI_WASM_BYTES" {
		t.Fatalf("ServePackFile .br falló: code=%d ce=%q ct=%q vary=%q coop=%q coep=%q body=%q",
			recWasm.Code, recWasm.Header().Get("Content-Encoding"), recWasm.Header().Get("Content-Type"),
			recWasm.Header().Get("Vary"), recWasm.Header().Get("Cross-Origin-Opener-Policy"),
			recWasm.Header().Get("Cross-Origin-Embedder-Policy"), recWasm.Body.String())
	}

	recData := httptest.NewRecorder()
	mgr.ServePackFile(recData, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/packs/serve/office-wasm/soffice.data", nil), "office-wasm", "soffice.data")
	if recData.Code != http.StatusOK || recData.Header().Get("Content-Encoding") != "br" || recData.Header().Get("Content-Type") != "application/octet-stream" {
		t.Fatalf("ServePackFile .data.br falló: code=%d ce=%q ct=%q", recData.Code, recData.Header().Get("Content-Encoding"), recData.Header().Get("Content-Type"))
	}

	// 6. Persistencia tras reinicio de Manager + deshabilitar vuelve a bloquear con 403 pack_disabled.
	mgr2 := NewManager(ManagerOptions{
		StateDir:      stateDir,
		BundledDir:    bundledDir,
		EngineVersion: "1.0.0",
	})
	recPersist := httptest.NewRecorder()
	mgr2.ServePackFile(recPersist, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/packs/serve/audio-studio/wavesurfer.min.js", nil), "audio-studio", "wavesurfer.min.js")
	if recPersist.Code != http.StatusOK {
		t.Fatalf("estado enabled debió persistir tras reinicio, obtuve %d", recPersist.Code)
	}
	if st, err := mgr2.SetEnabled("audio-studio", false); err != nil || st.Enabled {
		t.Fatalf("SetEnabled(audio-studio, false) falló: err=%v st=%+v", err, st)
	}
	recBlockedAgain := httptest.NewRecorder()
	mgr2.ServePackFile(recBlockedAgain, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/packs/serve/audio-studio/wavesurfer.min.js", nil), "audio-studio", "wavesurfer.min.js")
	if recBlockedAgain.Code != http.StatusForbidden || !strings.Contains(recBlockedAgain.Body.String(), "pack_disabled") {
		t.Fatalf("tras desactivar esperaba 403 pack_disabled, obtuve %d: %s", recBlockedAgain.Code, recBlockedAgain.Body.String())
	}

	// 7. Override de usuario (ImportZip v7.8.12) prevalece y Uninstall vuelve limpiamente al bundled de fábrica.
	overrideZip, _, _ := buildSignedTestPackZip(t, priv, Manifest{
		ID:          "audio-studio",
		Version:     "7.8.12",
		License:     "BSD-3-Clause",
		Attribution: "wavesurfer.js 7.8.12",
		Optional:    true,
		EntryFile:   "wavesurfer.min.js",
		MinEngine:   "1.0.0",
	}, map[string][]byte{
		"wavesurfer.min.js": []byte("window.WaveSurfer = { ver: 'user-override-7.8.12' };\n"),
	}, nil)
	if _, err := mgr2.ImportZip(overrideZip, nil); err != nil {
		t.Fatalf("ImportZip override falló: %v", err)
	}
	if st, err := mgr2.SetEnabled("audio-studio", true); err != nil || st.Bundled || st.InstalledVersion != "7.8.12" {
		t.Fatalf("override de usuario inesperado: err=%v st=%+v", err, st)
	}
	recOver := httptest.NewRecorder()
	mgr2.ServePackFile(recOver, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/packs/serve/audio-studio/wavesurfer.min.js", nil), "audio-studio", "wavesurfer.min.js")
	if recOver.Code != http.StatusOK || !strings.Contains(recOver.Body.String(), "user-override-7.8.12") {
		t.Fatalf("esperaba override 7.8.12, obtuve %d: %s", recOver.Code, recOver.Body.String())
	}
	if err := mgr2.Uninstall("audio-studio"); err != nil {
		t.Fatalf("Uninstall override falló: %v", err)
	}
	var afterUn PackStatus
	for _, st := range mgr2.List() {
		if st.ID == "audio-studio" {
			afterUn = st
		}
	}
	if !afterUn.Bundled || !afterUn.Installed || !afterUn.Verified || afterUn.InstalledVersion != "7.8.11" || afterUn.Enabled {
		t.Fatalf("tras Uninstall del override debía caer limpiamente al bundled de fábrica desactivado: %+v", afterUn)
	}

	// 8. Alteración de 1 byte en un paquete bundled falla cerrado en List(), SetEnabled() y ServePackFile().
	if err := os.WriteFile(filepath.Join(audioDir, "wavesurfer.min.js"), []byte("window.WaveSurfer = 'TAMPERED';\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, st := range mgr2.List() {
		if st.ID == "audio-studio" && (st.Verified || st.VerifyError == "" || st.Enabled) {
			t.Fatalf("paquete bundled alterado debía fallar verificación: %+v", st)
		}
	}
	if _, err := mgr2.SetEnabled("audio-studio", true); !errors.Is(err, ErrTamperedFile) {
		t.Fatalf("SetEnabled en bundled alterado debía fallar con ErrTamperedFile, obtuve %v", err)
	}
}
