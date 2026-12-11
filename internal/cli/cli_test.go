package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"prompt2site/internal/autostart"
	"prompt2site/internal/daemon"
	"prompt2site/internal/doctor"
	"prompt2site/internal/inspect"
	"prompt2site/internal/release"
	"prompt2site/internal/state"
	"prompt2site/internal/tunnel"
)

// newProject crea <dir>/proyecto/site con un index.html.
func newProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	site := filepath.Join(dir, "proyecto", "site")
	if err := os.MkdirAll(site, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(site, "index.html"), []byte("<h1>hola</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "proyecto")
}

func runCLI(t *testing.T, stateDir string, args ...string) (int, string, string) {
	t.Helper()
	t.Setenv("PROMPT2SITE_DIR", stateDir)
	var out, errB bytes.Buffer
	code := Run(args, &out, &errB)
	return code, out.String(), errB.String()
}

func TestPublishNeedsConfirmation(t *testing.T) {
	proj := newProject(t)
	code, out, _ := runCLI(t, t.TempDir(), "publish", proj)
	if code != ExitNeedConfirm {
		t.Fatalf("code = %d, esperaba %d", code, ExitNeedConfirm)
	}
	if !strings.Contains(out, "Archivos: 1") {
		t.Errorf("el resumen no muestra los archivos: %q", out)
	}
}

func TestPublishBlockedBySecrets(t *testing.T) {
	proj := newProject(t)
	if err := os.WriteFile(filepath.Join(proj, "site", "app.js"), []byte(`const key = "sk-abcdefghijklmnopqrstuvwx"`), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := runCLI(t, t.TempDir(), "publish", proj, "--yes")
	if code != ExitError {
		t.Fatalf("code = %d, esperaba %d", code, ExitError)
	}
	if !strings.Contains(errOut, "secretos") {
		t.Errorf("stderr no menciona el escáner: %q", errOut)
	}
	// Con --allow-secrets pero sin --yes => código 2.
	code, _, _ = runCLI(t, t.TempDir(), "publish", proj, "--allow-secrets")
	if code != ExitNeedConfirm {
		t.Fatalf("code = %d, esperaba %d", code, ExitNeedConfirm)
	}
}

func TestPublishMissingSite(t *testing.T) {
	dir := t.TempDir()
	code, _, errOut := runCLI(t, t.TempDir(), "publish", dir, "--yes")
	if code != ExitError {
		t.Fatalf("code = %d, esperaba %d", code, ExitError)
	}
	if !strings.Contains(errOut, "site") {
		t.Errorf("stderr no explica el problema: %q", errOut)
	}
}

func TestPublishJSONSummary(t *testing.T) {
	proj := newProject(t)
	code, out, _ := runCLI(t, t.TempDir(), "publish", proj, "--json")
	if code != ExitNeedConfirm {
		t.Fatalf("code = %d, esperaba %d", code, ExitNeedConfirm)
	}
	if !strings.Contains(out, `"site"`) || !strings.Contains(out, `"files"`) {
		t.Errorf("el resumen JSON no tiene los campos esperados: %q", out)
	}
}

func TestUnknownCommand(t *testing.T) {
	code, _, _ := runCLI(t, t.TempDir(), "noexiste")
	if code != ExitError {
		t.Fatalf("code = %d, esperaba %d", code, ExitError)
	}
}

func TestInspectCommand(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "doom.wasm"), []byte("\x00asm\x01\x00\x00\x00"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runCLI(t, t.TempDir(), "inspect", dir, "--json")
	if code != ExitOK {
		t.Fatalf("inspect = %d (stderr: %s)", code, errOut)
	}
	if !strings.Contains(out, `"suggestedTemplate": "wasm-games"`) {
		t.Errorf("salida JSON inesperada: %s", out)
	}
}

func TestScaffoldAndPublishFlow(t *testing.T) {
	stateDir := startCLITestDaemon(t)
	dir := t.TempDir()
	for _, name := range []string{"g1.wasm", "g2.wasm", "g3.wasm", "g4.wasm", "g5.wasm"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("\x00asm\x01\x00\x00\x00"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	code, out, errOut := runCLI(t, stateDir, "scaffold", dir, "--json")
	if code != ExitOK {
		t.Fatalf("scaffold = %d (stderr: %s)", code, errOut)
	}
	if !strings.Contains(out, `"template": "wasm-games"`) {
		t.Errorf("scaffold no usó wasm-games: %s", out)
	}

	// publish sin --yes => código 2
	code, _, _ = runCLI(t, stateDir, "publish", dir, "--name", "test-wasm")
	if code != ExitNeedConfirm {
		t.Fatalf("publish sin --yes = %d, esperaba %d", code, ExitNeedConfirm)
	}

	// publish con --yes => código 0
	code, out, errOut = runCLI(t, stateDir, "publish", dir, "--name", "test-wasm", "--yes", "--json")
	if code != ExitOK {
		t.Fatalf("publish con --yes = %d (stderr: %s)", code, errOut)
	}
	if !strings.Contains(out, "http://public.test") {
		t.Errorf("publish no devolvió URL pública: %s", out)
	}
}

// cliFakeTunnel es el túnel simulado para los tests de integración de la CLI.
type cliFakeTunnel struct {
	mode string
}

func (f *cliFakeTunnel) Mode() string { return f.mode }
func (f *cliFakeTunnel) Run(ctx context.Context, port int, events chan<- tunnel.Event) error {
	select {
	case events <- tunnel.Event{Type: tunnel.EventURLReady, URL: "http://public.test", PID: 4242}:
	case <-ctx.Done():
		return ctx.Err()
	}
	<-ctx.Done()
	return ctx.Err()
}

// startCLITestDaemon levanta un demonio en proceso con túnel falso y deja
// daemon.json listo para que la CLI lo encuentre.
func startCLITestDaemon(t *testing.T) string {
	t.Helper()
	stateDir := t.TempDir()
	t.Setenv("PROMPT2SITE_DIR", stateDir)
	d, err := daemon.New(daemon.Options{
		TunnelFactory: func(mode string) (tunnel.Tunnel, error) { return &cliFakeTunnel{mode: mode}, nil },
		ProbePublic:   func(ctx context.Context, url string) bool { return url == "http://public.test" },
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = d.Run(ctx); close(done) }()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	deadline := time.Now().Add(10 * time.Second)
	for {
		if info, err := loadDaemonInfo(); err == nil && info.alive() {
			return stateDir
		}
		if time.Now().After(deadline) {
			t.Fatal("el demonio no arrancó")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// TestPublishStatusLogsStopViaCLI: flujo completo a través de la CLI.
func TestPublishStatusLogsStopViaCLI(t *testing.T) {
	stateDir := startCLITestDaemon(t)
	proj := newProject(t)

	code, out, _ := runCLI(t, stateDir, "publish", proj)
	if code != ExitNeedConfirm {
		t.Fatalf("publish sin --yes = %d, esperaba %d", code, ExitNeedConfirm)
	}

	code, out, errOut := runCLI(t, stateDir, "publish", proj, "--yes", "--json")
	if code != ExitOK {
		t.Fatalf("publish --yes = %d (stderr: %s)", code, errOut)
	}
	if !strings.Contains(out, "http://public.test") {
		t.Errorf("publish no muestra la URL pública: %q", out)
	}

	code, out, _ = runCLI(t, stateDir, "status")
	if code != ExitOK || !strings.Contains(out, "proyecto") || !strings.Contains(out, "online") {
		t.Errorf("status = %d: %q", code, out)
	}

	code, out, _ = runCLI(t, stateDir, "logs", "proyecto")
	if code != ExitOK || !strings.Contains(out, "publicado") {
		t.Errorf("logs = %d: %q", code, out)
	}

	code, out, _ = runCLI(t, stateDir, "stop", "proyecto")
	if code != ExitOK || !strings.Contains(out, "Detenido") {
		t.Errorf("stop = %d: %q", code, out)
	}

	code, out, _ = runCLI(t, stateDir, "status")
	if code != ExitOK || !strings.Contains(out, "stopped") {
		t.Errorf("status tras stop = %d: %q", code, out)
	}
}

// TestPublishReviewDoesNotTouchCurrent reproduce el problema #1 (MS-1):
// publicar v1, editar a v2, revisar sin --yes y comprobar que se sigue
// sirviendo v1; luego editar a v3 y publicar --yes --release <id> y comprobar
// que se sirve exactamente v2, dejando una sola release archivada.
func TestPublishReviewDoesNotTouchCurrent(t *testing.T) {
	stateDir := startCLITestDaemon(t)
	proj := newProject(t)
	indexPath := filepath.Join(proj, "site", "index.html")
	if err := os.WriteFile(indexPath, []byte("<h1>v1</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Publicar v1 con --yes (sin --release, compatibilidad con scripts).
	code, out, errOut := runCLI(t, stateDir, "publish", proj, "--name", "demo", "--yes", "--json")
	if code != ExitOK {
		t.Fatalf("publish v1 = %d (stderr: %s)", code, errOut)
	}
	var pub1 struct {
		LocalURL string `json:"localUrl"`
	}
	if err := json.Unmarshal([]byte(out), &pub1); err != nil {
		t.Fatalf("json publish v1: %v (%s)", err, out)
	}

	fetchBody := func(url string) string {
		t.Helper()
		resp, err := http.Get(url + "/")
		if err != nil {
			t.Fatalf("GET %s: %v", url, err)
		}
		defer resp.Body.Close()
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(resp.Body)
		return buf.String()
	}

	if got := fetchBody(pub1.LocalURL); got != "<h1>v1</h1>" {
		t.Fatalf("tras publish v1 se sirve %q, esperaba <h1>v1</h1>", got)
	}

	// Tras la primera publicación confirmada no debería haber releases archivadas (r-*).
	releasesDir := filepath.Join(stateDir, "releases", "demo")
	countArchives := func() int {
		return len((&release.Store{Dir: releasesDir}).ArchivedDirs())
	}
	if n := countArchives(); n != 0 {
		t.Fatalf("tras 1ra publicación había %d archivos r-*, esperaba 0 (no duplicar release)", n)
	}

	// 2. Editar a v2 y revisar SIN --yes.
	if err := os.WriteFile(indexPath, []byte("<h1>v2</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runCLI(t, stateDir, "publish", proj, "--name", "demo", "--json")
	if code != ExitNeedConfirm {
		t.Fatalf("publish revisión = %d (stderr: %s), esperaba %d", code, errOut, ExitNeedConfirm)
	}

	// Comprobar que el sitio en línea sigue sirviendo v1 y el historial no cambió.
	if got := fetchBody(pub1.LocalURL); got != "<h1>v1</h1>" {
		t.Fatalf("revisar sin --yes cambió lo publicado: ahora sirve %q, esperaba <h1>v1</h1>", got)
	}
	if n := countArchives(); n != 0 {
		t.Fatalf("revisar sin --yes consumió historial: %d archivos r-*, esperaba 0", n)
	}

	var review struct {
		ReleaseID string `json:"releaseId"`
		FileList  []struct {
			Path   string `json:"path"`
			Size   int64  `json:"size"`
			SHA256 string `json:"sha256"`
		} `json:"fileList"`
	}
	if err := json.Unmarshal([]byte(out), &review); err != nil {
		t.Fatalf("json revisión: %v (%s)", err, out)
	}
	if review.ReleaseID == "" {
		t.Fatalf("el resumen no devolvió releaseId: %s", out)
	}
	if len(review.FileList) != 1 || review.FileList[0].Path != "index.html" || len(review.FileList[0].SHA256) != 64 {
		t.Fatalf("el resumen no devolvió fileList con hashes SHA-256: %+v", review.FileList)
	}

	// 3. Editar la carpeta a v3 DESPUÉS de la revisión, y publicar exactamente el releaseId de v2.
	if err := os.WriteFile(indexPath, []byte("<h1>v3</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runCLI(t, stateDir, "publish", proj, "--name", "demo", "--yes", "--release", review.ReleaseID, "--json")
	if code != ExitOK {
		t.Fatalf("publish --yes --release = %d (stderr: %s)", code, errOut)
	}
	var pub2 struct {
		LocalURL string `json:"localUrl"`
	}
	if err := json.Unmarshal([]byte(out), &pub2); err != nil {
		t.Fatalf("json publish v2: %v (%s)", err, out)
	}
	if got := fetchBody(pub2.LocalURL); got != "<h1>v2</h1>" {
		t.Fatalf("publish --release publicó %q, esperaba <h1>v2</h1> (no v3)", got)
	}
	if n := countArchives(); n != 1 {
		t.Fatalf("tras 2da publicación confirmada hay %d archivos r-*, esperaba exactamente 1", n)
	}
}

// TestPublishSecretsRedactedAndUnreviewedInSummary verifica MS-2 en CLI:
// 1. Los hallazgos muestran archivo, línea y tipo pero ocultan el valor en texto y JSON.
// 2. Los binarios aparecen como "sin revisar" en el resumen texto y en "unreviewed" en JSON.
func TestPublishSecretsRedactedAndUnreviewedInSummary(t *testing.T) {
	proj := newProject(t)
	secretVal := "my_ultra_secret_password_2026"
	if err := os.WriteFile(filepath.Join(proj, "site", "cfg.env.txt"), []byte("DB_PASSWORD="+secretVal+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Texto: bloquea y oculta el valor.
	code, out, errOut := runCLI(t, t.TempDir(), "publish", proj)
	if code != ExitError {
		t.Fatalf("publish con secreto (texto) = %d, esperaba %d", code, ExitError)
	}
	if strings.Contains(out, secretVal) || strings.Contains(errOut, secretVal) {
		t.Fatalf("la salida de texto expuso el secreto:\nout=%s\nerr=%s", out, errOut)
	}
	if !strings.Contains(errOut, "cfg.env.txt:1") {
		t.Errorf("stderr no muestra archivo y línea: %s", errOut)
	}

	// JSON: bloquea y oculta el valor.
	code, out, errOut = runCLI(t, t.TempDir(), "publish", proj, "--json")
	if code != ExitError {
		t.Fatalf("publish con secreto (JSON) = %d, esperaba %d", code, ExitError)
	}
	if strings.Contains(out, secretVal) || strings.Contains(errOut, secretVal) {
		t.Fatalf("la salida JSON expuso el secreto:\nout=%s\nerr=%s", out, errOut)
	}

	// Binarios: aparecen como "sin revisar" en el resumen.
	projBin := newProject(t)
	if err := os.WriteFile(filepath.Join(projBin, "site", "demo.wasm"), []byte{0x00, 'a', 's', 'm', 0x01, 0x00, 0x00, 0x00}, 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ = runCLI(t, t.TempDir(), "publish", projBin)
	if code != ExitNeedConfirm {
		t.Fatalf("publish binario = %d, esperaba %d", code, ExitNeedConfirm)
	}
	if !strings.Contains(strings.ToLower(out), "sin revisar") || !strings.Contains(out, "demo.wasm") {
		t.Errorf("el resumen de texto no marca demo.wasm como sin revisar: %s", out)
	}
	code, out, _ = runCLI(t, t.TempDir(), "publish", projBin, "--json")
	if code != ExitNeedConfirm {
		t.Fatalf("publish binario JSON = %d, esperaba %d", code, ExitNeedConfirm)
	}
	if !strings.Contains(out, `"unreviewed"`) || !strings.Contains(out, `"demo.wasm"`) {
		t.Errorf("el resumen JSON no incluye unreviewed con demo.wasm: %s", out)
	}
}

func freeTestPort(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return strconv.Itoa(port)
}

// TestPublishNamedTokenSources verifica MS-4:
// --token-file y --token-stdin funcionan sin exponer el token en salidas ni
// argumentos; --tunnel-token sigue funcionando con aviso de obsolescencia;
// fuentes duplicadas o vacías devuelven error.
func TestPublishNamedTokenSources(t *testing.T) {
	stateDir := startCLITestDaemon(t)
	proj := newProject(t)
	secretTok := "cf_named_secret_token_987654321"
	pFile := freeTestPort(t)
	pStdin := freeTestPort(t)
	pLegacy := freeTestPort(t)

	// 1. --token-file (revisión sin --yes => código 2, y con --yes => código 0).
	tokFile := filepath.Join(t.TempDir(), "cf.token")
	if err := os.WriteFile(tokFile, []byte("  "+secretTok+"\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runCLI(t, stateDir, "publish", proj,
		"--name", "named-file", "--mode", "named", "--port", pFile,
		"--public-url", "https://file.example.com", "--token-file", tokFile)
	if code != ExitNeedConfirm {
		t.Fatalf("--token-file sin --yes = %d (stderr: %s), esperaba %d", code, errOut, ExitNeedConfirm)
	}
	if strings.Contains(out, secretTok) || strings.Contains(errOut, secretTok) {
		t.Fatalf("el token apareció en la salida de revisión")
	}

	code, out, errOut = runCLI(t, stateDir, "publish", proj,
		"--name", "named-file", "--mode", "named", "--port", pFile,
		"--public-url", "https://file.example.com", "--token-file", tokFile, "--yes", "--json")
	if code != ExitOK {
		t.Fatalf("--token-file --yes = %d (stderr: %s)", code, errOut)
	}
	if strings.Contains(out, secretTok) || strings.Contains(errOut, secretTok) {
		t.Fatalf("el token apareció en la salida de publish")
	}

	// 2. --token-stdin usando RunWithInput.
	t.Setenv("PROMPT2SITE_DIR", stateDir)
	var outB, errB bytes.Buffer
	code = RunWithInput([]string{
		"publish", proj,
		"--name", "named-stdin", "--mode", "named", "--port", pStdin,
		"--public-url", "https://stdin.example.com", "--token-stdin", "--yes", "--json",
	}, strings.NewReader(secretTok+"\n"), &outB, &errB)
	if code != ExitOK {
		t.Fatalf("--token-stdin --yes = %d (stderr: %s)", code, errB.String())
	}
	if strings.Contains(outB.String(), secretTok) || strings.Contains(errB.String(), secretTok) {
		t.Fatalf("el token por stdin apareció en stdout/stderr")
	}

	// Verificar que state.json NO guarda el token en texto plano (CS-1) y sí guarda la referencia.
	stFile, err := state.Load()
	if err != nil {
		t.Fatal(err)
	}
	rawState, err := os.ReadFile(filepath.Join(stateDir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawState), secretTok) {
		t.Fatalf("state.json todavía contiene el token en texto plano")
	}
	for _, siteName := range []string{"named-file", "named-stdin"} {
		s, ok := stFile.Get(siteName)
		if !ok || s.TunnelToken != "" || s.TunnelTokenRef != "named:"+siteName {
			t.Fatalf("sitio %s estado de secreto inesperado: ok=%v token=%q ref=%q", siteName, ok, s.TunnelToken, s.TunnelTokenRef)
		}
	}

	// 3. --tunnel-token obsoleto: advierte en stderr pero sigue funcionando.
	code, out, errOut = runCLI(t, stateDir, "publish", proj,
		"--name", "named-legacy", "--mode", "named", "--port", pLegacy,
		"--public-url", "https://legacy.example.com", "--tunnel-token", secretTok)
	if code != ExitNeedConfirm {
		t.Fatalf("--tunnel-token obsoleto = %d (stderr: %s), esperaba %d", code, errOut, ExitNeedConfirm)
	}
	if !strings.Contains(strings.ToLower(errOut), "obsoleto") || !strings.Contains(errOut, "--token-file") {
		t.Errorf("faltó aviso de obsolescencia para --tunnel-token: %q", errOut)
	}
	if strings.Contains(out, secretTok) || strings.Contains(errOut, secretTok) {
		t.Fatalf("--tunnel-token filtró el valor del token en la salida")
	}

	// 4. Fuentes duplicadas => error.
	code, _, _ = runCLI(t, stateDir, "publish", proj,
		"--name", "named-dup", "--mode", "named", "--port", pLegacy,
		"--public-url", "https://dup.example.com", "--token-file", tokFile, "--token-stdin")
	if code != ExitError {
		t.Fatalf("fuentes duplicadas = %d, esperaba %d", code, ExitError)
	}

	// 5. Archivo de token vacío => error.
	emptyTok := filepath.Join(t.TempDir(), "empty.token")
	if err := os.WriteFile(emptyTok, []byte("   \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, _ = runCLI(t, stateDir, "publish", proj,
		"--name", "named-empty", "--mode", "named", "--port", pLegacy,
		"--public-url", "https://empty.example.com", "--token-file", emptyTok)
	if code != ExitError {
		t.Fatalf("archivo vacío = %d, esperaba %d", code, ExitError)
	}

	// 6. Stdin vacío => error.
	var emptyOut, emptyErr bytes.Buffer
	code = RunWithInput([]string{
		"publish", proj,
		"--name", "named-empty-stdin", "--mode", "named", "--port", pLegacy,
		"--public-url", "https://empty.example.com", "--token-stdin",
	}, strings.NewReader("   \n"), &emptyOut, &emptyErr)
	if code != ExitError {
		t.Fatalf("stdin vacío = %d, esperaba %d", code, ExitError)
	}

	// 7. Verificar que los logs del demonio tampoco contengan el token.
	_, logsOut, _ := runCLI(t, stateDir, "logs", "named-file")
	if strings.Contains(logsOut, secretTok) {
		t.Fatalf("los logs contienen el token: %s", logsOut)
	}
}

type fakeAutostart struct {
	enabled      bool
	installCalls int
}

func (f *fakeAutostart) Install(string) error {
	f.installCalls++
	f.enabled = true
	return nil
}
func (f *fakeAutostart) Remove() error {
	f.enabled = false
	return nil
}
func (f *fakeAutostart) Status() (bool, error) {
	return f.enabled, nil
}

// TestPublishNeverEnablesAutostartAndStatusReportsIt verifica MS-5:
// publish --yes nunca activa el arranque automático por su cuenta, y status
// informa si está activo y cómo desactivarlo.
func TestPublishNeverEnablesAutostartAndStatusReportsIt(t *testing.T) {
	stateDir := startCLITestDaemon(t)
	proj := newProject(t)

	fake := &fakeAutostart{enabled: false}
	prev := newAutostartManager
	newAutostartManager = func() autostart.Manager { return fake }
	t.Cleanup(func() { newAutostartManager = prev })

	code, _, errOut := runCLI(t, stateDir, "publish", proj, "--yes")
	if code != ExitOK {
		t.Fatalf("publish --yes = %d (stderr: %s)", code, errOut)
	}
	if fake.installCalls != 0 {
		t.Fatalf("publish activó autostart %d veces, esperaba 0", fake.installCalls)
	}

	// Con autostart desactivado.
	code, out, _ := runCLI(t, stateDir, "status")
	if code != ExitOK || !strings.Contains(out, "Inicio automático: desactivado") {
		t.Fatalf("status (off) = %d: %q", code, out)
	}
	code, out, _ = runCLI(t, stateDir, "status", "--json")
	if code != ExitOK || !strings.Contains(out, `"autostart": false`) {
		t.Fatalf("status --json (off) = %d: %q", code, out)
	}

	// Con autostart activo: debe informar cómo desactivarlo.
	fake.enabled = true
	code, out, _ = runCLI(t, stateDir, "status")
	if code != ExitOK || !strings.Contains(out, "Inicio automático: activo") || !strings.Contains(out, "prompt2site autostart off") {
		t.Fatalf("status (on) = %d: %q", code, out)
	}
	code, out, _ = runCLI(t, stateDir, "status", "--json")
	if code != ExitOK || !strings.Contains(out, `"autostart": true`) {
		t.Fatalf("status --json (on) = %d: %q", code, out)
	}
}

// TestInstallersPromptBeforeOptionalSteps verifica MS-5 en install.sh e install.ps1:
// ambos preguntan antes de activar autostart, instalar skills o descargar cloudflared.
func TestInstallersPromptBeforeOptionalSteps(t *testing.T) {
	root := filepath.Join("..", "..")
	for _, tc := range []struct {
		file   string
		helper string
	}{
		{"install.sh", "ask_yes_no"},
		{"install.ps1", "Ask-YesNo"},
	} {
		data, err := os.ReadFile(filepath.Join(root, tc.file))
		if err != nil {
			t.Fatalf("leyendo %s: %v", tc.file, err)
		}
		text := string(data)
		if !strings.Contains(text, tc.helper) {
			t.Errorf("%s no define ni usa el prompt interactivo %s", tc.file, tc.helper)
		}
		for _, cmd := range []string{"install-skill", "doctor --fix", "autostart on"} {
			if !strings.Contains(text, cmd) {
				t.Errorf("%s no contempla el paso opcional %q", tc.file, cmd)
			}
		}
	}
}

// TestScaffoldUpdateAndPublishUnsyncedWarning verifica MS-6 por CLI:
// 1. publish avisa cuando hay archivos en la carpeta origen que faltan en site/.
// 2. scaffold --update muestra diferencias y sale con código 2 sin --yes.
// 3. scaffold --update --yes sincroniza y elimina el aviso en publish.
func TestScaffoldUpdateAndPublishUnsyncedWarning(t *testing.T) {
	stateDir := t.TempDir()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "foto1.jpg"), []byte("JPG1"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := runCLI(t, stateDir, "scaffold", dir, "--template", "photo-wall")
	if code != ExitOK {
		t.Fatalf("scaffold inicial = %d (stderr: %s)", code, errOut)
	}

	// Agregar archivo nuevo a la carpeta origen sin actualizar site/.
	if err := os.WriteFile(filepath.Join(dir, "foto2.jpg"), []byte("JPG2"), 0o644); err != nil {
		t.Fatal(err)
	}

	// publish debe avisar que foto2.jpg no está en site/.
	code, out, _ := runCLI(t, stateDir, "publish", dir)
	if code != ExitNeedConfirm {
		t.Fatalf("publish = %d, esperaba %d", code, ExitNeedConfirm)
	}
	if !strings.Contains(out, "foto2.jpg") || !strings.Contains(out, "no están en site/") {
		t.Errorf("publish no avisó del archivo sin sincronizar: %s", out)
	}

	// scaffold --update sin --yes => muestra diff y código 2.
	code, out, _ = runCLI(t, stateDir, "scaffold", dir, "--update")
	if code != ExitNeedConfirm {
		t.Fatalf("scaffold --update = %d, esperaba %d", code, ExitNeedConfirm)
	}
	if !strings.Contains(out, "agregado: foto2.jpg") {
		t.Errorf("scaffold --update no mostró diff esperado: %s", out)
	}

	// scaffold --update --yes => aplica cambios (código 0).
	code, _, errOut = runCLI(t, stateDir, "scaffold", dir, "--update", "--yes")
	if code != ExitOK {
		t.Fatalf("scaffold --update --yes = %d (stderr: %s)", code, errOut)
	}

	// Ahora publish ya no debe emitir el aviso de archivos faltantes.
	code, out, _ = runCLI(t, stateDir, "publish", dir)
	if code != ExitNeedConfirm {
		t.Fatalf("publish tras update = %d, esperaba %d", code, ExitNeedConfirm)
	}
	if strings.Contains(out, "no están en site/") {
		t.Errorf("publish siguió avisando tras sincronizar: %s", out)
	}
}

// TestPublishSummaryHintsMaxFileSizeForOversized verifica MS-7 en el resumen de publish.
func TestPublishSummaryHintsMaxFileSizeForOversized(t *testing.T) {
	proj := newProject(t)
	if err := os.WriteFile(filepath.Join(proj, "site", "video.mp4"), []byte(strings.Repeat("v", 2048)), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := runCLI(t, t.TempDir(), "publish", proj, "--max-file-size", "1024")
	if code != ExitNeedConfirm {
		t.Fatalf("code = %d, esperaba %d", code, ExitNeedConfirm)
	}
	if !strings.Contains(out, "video.mp4") || !strings.Contains(out, "--max-file-size") {
		t.Errorf("el resumen no indica cómo subir el límite con --max-file-size: %s", out)
	}
}

// TestLegalAndReleaseArtifactsConsistency verifica BA-1 y BA-4:
//  1. LICENSE, NOTICE, README, README.es.md y CITATION.cff coinciden en Apache-2.0.
//  2. Existen ACCEPTABLE_USE.md, PRIVACY.md y SECURITY.md.
//  3. .goreleaser.yaml, release.yml, install.sh e install.ps1 usan el mismo
//     esquema de nombres y verifican checksums SHA-256.
func TestLegalAndReleaseArtifactsConsistency(t *testing.T) {
	root := filepath.Join("..", "..")
	read := func(rel string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("leyendo %s: %v", rel, err)
		}
		return string(b)
	}

	if lic := read("LICENSE"); !strings.Contains(lic, "Apache License") || !strings.Contains(lic, "Version 2.0") {
		t.Error("LICENSE no contiene Apache License 2.0")
	}
	if notice := read("NOTICE"); !strings.Contains(notice, "Apache License") {
		t.Error("NOTICE no coincide con Apache-2.0")
	}
	if cit := read("CITATION.cff"); !strings.Contains(cit, "license: Apache-2.0") {
		t.Error("CITATION.cff no coincide con Apache-2.0")
	}
	for _, doc := range []string{"ACCEPTABLE_USE.md", "PRIVACY.md", "SECURITY.md"} {
		if strings.TrimSpace(read(doc)) == "" {
			t.Errorf("%s está vacío", doc)
		}
	}
	if aup := strings.ToLower(read("ACCEPTABLE_USE.md")); !strings.Contains(aup, "phishing") || !strings.Contains(aup, "malware") {
		t.Error("ACCEPTABLE_USE.md debe prohibir explícitamente phishing y malware")
	}

	gorel := read(".goreleaser.yaml")
	if !strings.Contains(gorel, `name_template: "{{ .ProjectName }}_{{ .Os }}_{{ .Arch }}"`) {
		t.Error(".goreleaser.yaml no coincide con el nombre de paquete usado por los instaladores")
	}
	relWF := read(".github/workflows/release.yml")
	if !strings.Contains(relWF, "goreleaser") || !strings.Contains(relWF, "'v*'") {
		t.Error(".github/workflows/release.yml no dispara goreleaser con etiquetas v*")
	}
	if sh := read("install.sh"); !strings.Contains(sh, "checksums.txt") || !strings.Contains(sh, "verify_sha256") {
		t.Error("install.sh no verifica checksum SHA-256")
	}
	if ps := read("install.ps1"); !strings.Contains(ps, "checksums.txt") || !strings.Contains(ps, "Get-FileHash") {
		t.Error("install.ps1 no verifica checksum SHA-256")
	}
}

// TestCLIJSONSchemaAndStructuredErrors verifica MC-1:
// 1. Todos los comandos incluyen schemaVersion=1 con --json.
// 2. Los errores con --json devuelven {"schemaVersion":1,"error":{"code","message"}}.
// 3. scaffold acepta --title, --description y --theme.
func TestCLIJSONSchemaAndStructuredErrors(t *testing.T) {
	stateDir := startCLITestDaemon(t)

	// Stubs seguros para autostart y doctor (sin tocar registro ni red).
	fakeAuto := &fakeAutostart{}
	prevAuto := newAutostartManager
	newAutostartManager = func() autostart.Manager { return fakeAuto }
	t.Cleanup(func() { newAutostartManager = prevAuto })

	prevRun := doctorRunFunc
	doctorRunFunc = func() []doctor.Check {
		return []doctor.Check{{Name: "cloudflared", Status: "ok", Detail: "/bin/cloudflared"}}
	}
	t.Cleanup(func() { doctorRunFunc = prevRun })

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "nota.md"), []byte("# Hola"), 0o644); err != nil {
		t.Fatal(err)
	}

	assertSchema := func(label, out string) map[string]any {
		t.Helper()
		var m map[string]any
		if err := json.Unmarshal([]byte(out), &m); err != nil {
			t.Fatalf("%s: JSON inválido: %v\nraw=%s", label, err, out)
		}
		if v, ok := m["schemaVersion"].(float64); !ok || int(v) != 1 {
			t.Fatalf("%s: falta schemaVersion=1 en %s", label, out)
		}
		return m
	}

	// inspect --json (código 0)
	code, out, _ := runCLI(t, stateDir, "inspect", dir, "--json")
	if code != ExitOK {
		t.Fatalf("inspect = %d", code)
	}
	assertSchema("inspect", out)

	// scaffold --title --description --theme --json (código 0)
	code, out, _ = runCLI(t, stateDir, "scaffold", dir,
		"--title", "Mi Blog", "--description", "Notas personales", "--theme", "dark", "--json")
	if code != ExitOK {
		t.Fatalf("scaffold = %d: %s", code, out)
	}
	assertSchema("scaffold", out)
	c, err := inspect.LoadContent(filepath.Join(dir, "site", "content.json"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Title != "Mi Blog" || c.Description != "Notas personales" || c.Theme != "dark" {
		t.Fatalf("scaffold no aplicó --title/--description/--theme: %+v", c)
	}

	// publish sin --yes --json (código 2) y con --yes --json (código 0)
	code, out, _ = runCLI(t, stateDir, "publish", dir, "--name", "mc1-demo", "--json")
	if code != ExitNeedConfirm {
		t.Fatalf("publish sin --yes = %d", code)
	}
	assertSchema("publish review", out)

	code, out, _ = runCLI(t, stateDir, "publish", dir, "--name", "mc1-demo", "--yes", "--json")
	if code != ExitOK {
		t.Fatalf("publish --yes = %d: %s", code, out)
	}
	assertSchema("publish confirmed", out)

	// status, logs, stop, autostart, doctor --json (código 0)
	for _, tc := range []struct {
		label string
		args  []string
	}{
		{"status", []string{"status", "--json"}},
		{"logs", []string{"logs", "mc1-demo", "--json"}},
		{"stop", []string{"stop", "mc1-demo", "--json"}},
		{"autostart", []string{"autostart", "on", "--json"}},
		{"doctor", []string{"doctor", "--json"}},
	} {
		code, out, _ := runCLI(t, stateDir, tc.args...)
		if code != ExitOK {
			t.Fatalf("%s = %d: %s", tc.label, code, out)
		}
		assertSchema(tc.label, out)
	}

	// Errores con --json devuelven {"schemaVersion":1,"error":{"code","message"}} (código 1).
	for _, tc := range []struct {
		label    string
		args     []string
		wantCode string
	}{
		{"unknown_cmd", []string{"--json", "comando-falso"}, "unknown_command"},
		{"inspect_missing_arg", []string{"inspect", "--json"}, "invalid_args"},
		{"scaffold_bad_theme", []string{"scaffold", dir, "--force", "--theme", "violeta", "--json"}, "scaffold_error"},
		{"publish_bad_mode", []string{"publish", dir, "--mode", "ftp", "--json"}, "invalid_args"},
		{"logs_missing_arg", []string{"logs", "--json"}, "invalid_args"},
		{"stop_missing_arg", []string{"stop", "--json"}, "invalid_args"},
		{"autostart_bad_arg", []string{"autostart", "maybe", "--json"}, "invalid_args"},
	} {
		code, out, _ := runCLI(t, stateDir, tc.args...)
		if code != ExitError {
			t.Fatalf("%s: code = %d, esperaba %d (out=%s)", tc.label, code, ExitError, out)
		}
		m := assertSchema(tc.label, out)
		errObj, ok := m["error"].(map[string]any)
		if !ok || errObj["code"] != tc.wantCode || errObj["message"] == "" {
			t.Fatalf("%s: error JSON inesperado: %s", tc.label, out)
		}
	}
}

// TestCLIPreviewCommand verifica MC-3: preview sirve en 127.0.0.1 con las
// cabeceras de .prompt2site.json, devuelve JSON con URL y se detiene al cancelar ctx.
func TestCLIPreviewCommand(t *testing.T) {
	proj := newProject(t)
	if err := os.WriteFile(filepath.Join(proj, "site", ".prompt2site.json"), []byte(`{"version":1,"headers":{"X-Preview-Test":"si"}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Pipe para leer el JSON de inicio de preview tan pronto esté listo.
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	var errB bytes.Buffer
	done := make(chan int, 1)
	go func() {
		code := RunWithContext(ctx, []string{"preview", proj, "--json"}, strings.NewReader(""), pw, &errB)
		pw.Close()
		done <- code
	}()

	var prev struct {
		SchemaVersion int    `json:"schemaVersion"`
		URL           string `json:"url"`
		Files         int    `json:"files"`
	}
	dec := json.NewDecoder(pr)
	if err := dec.Decode(&prev); err != nil {
		cancel()
		t.Fatalf("decodificando JSON de preview: %v (stderr: %s)", err, errB.String())
	}
	if prev.SchemaVersion != 1 || !strings.HasPrefix(prev.URL, "http://127.0.0.1:") || prev.Files != 1 {
		cancel()
		t.Fatalf("preview JSON inesperado: %+v", prev)
	}

	resp, err := http.Get(prev.URL + "/")
	if err != nil {
		cancel()
		t.Fatalf("GET preview URL: %v", err)
	}
	hdr := resp.Header.Get("X-Preview-Test")
	resp.Body.Close()
	if resp.StatusCode != 200 || hdr != "si" {
		cancel()
		t.Fatalf("GET preview = %d (X-Preview-Test=%q)", resp.StatusCode, hdr)
	}

	cancel()
	code := <-done
	pr.Close()
	if code != ExitOK {
		t.Fatalf("preview tras cancel = %d (stderr: %s), esperaba %d", code, errB.String(), ExitOK)
	}
}

type silentTunnel struct{}

func (silentTunnel) Mode() string { return "quick" }
func (silentTunnel) Run(ctx context.Context, port int, events chan<- tunnel.Event) error {
	<-ctx.Done()
	return ctx.Err()
}

// TestJSONStreamAndTunnelTimeout verifica MC-4:
//  1. publish --json-stream emite eventos step/status/message NDJSON.
//  2. doctor --fix --json-stream emite eventos step/status/message NDJSON.
//  3. Si el túnel no devuelve URL pública dentro del plazo, publish no informa
//     éxito completo (devuelve código 1 y tunnel_timeout).
func TestJSONStreamAndTunnelTimeout(t *testing.T) {
	// 1. publish --yes --json-stream con túnel normal.
	stateDir := startCLITestDaemon(t)
	proj := newProject(t)
	code, out, _ := runCLI(t, stateDir, "publish", proj, "--name", "stream-ok", "--yes", "--json-stream")
	if code != ExitOK {
		t.Fatalf("publish --json-stream = %d: %s", code, out)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) < 4 {
		t.Fatalf("esperaba múltiples eventos NDJSON, obtuvo %d:\n%s", len(lines), out)
	}
	for i, line := range lines {
		var ev streamEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatalf("línea %d no es JSON válido: %v (%q)", i, err, line)
		}
		if ev.Step == "" || ev.Status == "" || ev.Message == "" {
			t.Fatalf("evento %d incompleto: %+v", i, ev)
		}
	}

	// 2. doctor --fix --json-stream (con stubs sin red).
	prevRun, prevFix := doctorRunFunc, doctorFixFunc
	doctorRunFunc = func() []doctor.Check {
		return []doctor.Check{{Name: "cloudflared", Status: "ok", Detail: "/bin/cloudflared"}}
	}
	doctorFixFunc = func() (doctor.Check, error) {
		return doctor.Check{Name: "cloudflared", Status: "ok", Detail: "/bin/cloudflared"}, nil
	}
	t.Cleanup(func() {
		doctorRunFunc = prevRun
		doctorFixFunc = prevFix
	})
	code, out, _ = runCLI(t, stateDir, "doctor", "--fix", "--json-stream")
	if code != ExitOK {
		t.Fatalf("doctor --fix --json-stream = %d: %s", code, out)
	}
	docLines := strings.Split(strings.TrimSpace(out), "\n")
	if len(docLines) < 4 {
		t.Fatalf("esperaba eventos de check/fix/verify, obtuvo:\n%s", out)
	}

	// 3. Timeout de URL pública: NO se informa como éxito completo.
	silentDir := t.TempDir()
	t.Setenv("PROMPT2SITE_DIR", silentDir)
	d, err := daemon.New(daemon.Options{
		TunnelFactory: func(mode string) (tunnel.Tunnel, error) { return silentTunnel{}, nil },
		ProbePublic:   func(ctx context.Context, url string) bool { return false },
	})
	if err != nil {
		t.Fatal(err)
	}
	dCtx, dCancel := context.WithCancel(context.Background())
	dDone := make(chan struct{})
	go func() { _ = d.Run(dCtx); close(dDone) }()
	t.Cleanup(func() {
		dCancel()
		<-dDone
	})
	deadline := time.Now().Add(5 * time.Second)
	for {
		if info, err := loadDaemonInfo(); err == nil && info.alive() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("demonio silencioso no arrancó")
		}
		time.Sleep(30 * time.Millisecond)
	}

	prevTimeout := publishWaitTimeout
	publishWaitTimeout = 120 * time.Millisecond
	t.Cleanup(func() { publishWaitTimeout = prevTimeout })

	code, out, _ = runCLI(t, silentDir, "publish", proj, "--name", "timeout-demo", "--yes", "--json")
	if code != ExitError {
		t.Fatalf("publish sin URL pública = %d, esperaba %d (no éxito completo): %s", code, ExitError, out)
	}
	if !strings.Contains(out, `"tunnel_timeout"`) || !strings.Contains(out, `"timedOut": true`) {
		t.Fatalf("respuesta de timeout inesperada: %s", out)
	}
}
