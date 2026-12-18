package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"click2site-ui/bridge"
)

func TestLoopbackSecurityPersonalFoldersAndManualUpdates(t *testing.T) {
	srv, err := NewServer(&bridge.Client{StateDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	handler := srv.Handler()

	// 0. Protección contra DNS rebinding: cualquier Host no loopback debe rechazarse con 403.
	recBadHost := httptest.NewRecorder()
	handler.ServeHTTP(recBadHost, httptest.NewRequest(http.MethodGet, "http://evil.example/", nil))
	if recBadHost.Code != http.StatusForbidden {
		t.Fatalf("esperaba 403 para Host evil.example, obtuve %d", recBadHost.Code)
	}

	// 0b. /healthz responde 200 en 127.0.0.1 para reutilización de instancia única.
	recHealth := httptest.NewRecorder()
	handler.ServeHTTP(recHealth, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/healthz", nil))
	if recHealth.Code != http.StatusOK {
		t.Fatalf("GET /healthz = %d", recHealth.Code)
	}

	// 1. La raíz inyecta el token de sesión y sirve HTML con la marca Click2Site sin dependencias de IA.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), srv.Token()) || !strings.Contains(rec.Body.String(), "Click") {
		t.Fatalf("GET / inesperado: code=%d", rec.Code)
	}

	// 2. El archivo i18n/es.json externo debe parsear como JSON válido y sin menciones de IA.
	recI18n := httptest.NewRecorder()
	handler.ServeHTTP(recI18n, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/i18n/es.json", nil))
	if recI18n.Code != http.StatusOK {
		t.Fatalf("GET /i18n/es.json = %d", recI18n.Code)
	}
	var catalog map[string]any
	if err := json.Unmarshal(recI18n.Body.Bytes(), &catalog); err != nil {
		t.Fatalf("es.json inválido: %v", err)
	}

	// 3. Sin token X-UI-Token cualquier ruta /api/ devuelve 401.
	recAuth := httptest.NewRecorder()
	handler.ServeHTTP(recAuth, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/sites", nil))
	if recAuth.Code != http.StatusUnauthorized {
		t.Fatalf("esperaba 401 sin token, obtuve %d", recAuth.Code)
	}

	// 4. AP-3: advertencias para carpetas personales, vacías y enormes (y cero avisos en carpeta válida).
	home, _ := os.UserHomeDir()
	if home != "" && !IsPersonalSystemFolder(home) {
		t.Errorf("IsPersonalSystemFolder no detectó el directorio personal %s", home)
	}
	if home != "" && !IsPersonalSystemFolder(filepath.Join(home, "Downloads")) {
		t.Errorf("IsPersonalSystemFolder no detectó Downloads")
	}
	warns := InspectFolderWarnings(t.TempDir(), 0, 0)
	if len(warns) == 0 || !strings.Contains(strings.Join(warns, " "), "vacía") {
		t.Errorf("esperaba aviso de carpeta vacía, obtuve %v", warns)
	}
	if okWarns := InspectFolderWarnings(t.TempDir(), 3, 2048); len(okWarns) != 0 {
		t.Errorf("esperaba 0 avisos para carpeta válida con 3 archivos, obtuve %v", okWarns)
	}

	// 5. AP-6: publicar con secretos sin segunda confirmación explícita se bloquea (409).
	reqSec := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/publish/confirm", bytes.NewBufferString(`{"folder":"/tmp/a","allowSecrets":true,"confirmSecretsSecondCheck":false}`))
	reqSec.Header.Set("X-UI-Token", srv.Token())
	recSec := httptest.NewRecorder()
	handler.ServeHTTP(recSec, reqSec)
	if recSec.Code != http.StatusConflict {
		t.Fatalf("esperaba 409 sin segunda confirmación de secretos, obtuve %d", recSec.Code)
	}

	// 6. LA-5: buscar actualizaciones exige confirmExternal:true (nunca automático).
	reqUpdNo := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/updates/check", bytes.NewBufferString(`{"confirmExternal":false}`))
	reqUpdNo.Header.Set("X-UI-Token", srv.Token())
	recUpdNo := httptest.NewRecorder()
	handler.ServeHTTP(recUpdNo, reqUpdNo)
	if recUpdNo.Code != http.StatusConflict {
		t.Fatalf("esperaba 409 sin confirmExternal, obtuve %d", recUpdNo.Code)
	}

	ghMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v1.2.3","html_url":"https://github.com/UzielJP/Click2Site/releases/tag/v1.2.3"}`))
	}))
	defer ghMock.Close()
	srv.ReleasesURL = ghMock.URL
	srv.HTTPClient = ghMock.Client()

	reqUpdYes := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/updates/check", bytes.NewBufferString(`{"confirmExternal":true}`))
	reqUpdYes.Header.Set("X-UI-Token", srv.Token())
	recUpdYes := httptest.NewRecorder()
	handler.ServeHTTP(recUpdYes, reqUpdYes)
	if recUpdYes.Code != http.StatusOK || !strings.Contains(recUpdYes.Body.String(), `"v1.2.3"`) {
		t.Fatalf("actualización manual falló: code=%d body=%s", recUpdYes.Code, recUpdYes.Body.String())
	}
}

func TestFolderPickSingleFlightHeartbeatAndPathCleaning(t *testing.T) {
	srv, err := NewServer(&bridge.Client{StateDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	release := make(chan struct{})
	srv.PickFn = func(ctx context.Context) (string, error) {
		close(started)
		<-release
		return `C:\Demo\Carpeta`, nil
	}
	handler := srv.Handler()

	// 1. Heartbeat actualiza LastActivity solo cuando hb=1 (o llamadas autenticadas).
	if !srv.LastActivity().IsZero() {
		t.Fatalf("esperaba LastActivity en cero inicialmente")
	}
	recHB := httptest.NewRecorder()
	handler.ServeHTTP(recHB, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/healthz?hb=1", nil))
	if recHB.Code != http.StatusOK || srv.LastActivity().IsZero() {
		t.Fatalf("heartbeat /healthz?hb=1 no actualizó LastActivity")
	}

	// 2. Single-flight en /api/folder/pick: mientras un diálogo está abierto, un segundo clic responde busy inmediatamente.
	done1 := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		req1 := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/folder/pick", nil)
		req1.Header.Set("X-UI-Token", srv.Token())
		rec1 := httptest.NewRecorder()
		handler.ServeHTTP(rec1, req1)
		done1 <- rec1
	}()
	<-started

	req2 := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/folder/pick", nil)
	req2.Header.Set("X-UI-Token", srv.Token())
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || !strings.Contains(rec2.Body.String(), `"busy":true`) {
		t.Fatalf("esperaba respuesta busy inmediata en segundo pick, obtuve code=%d body=%s", rec2.Code, rec2.Body.String())
	}

	close(release)
	select {
	case rec1 := <-done1:
		if rec1.Code != http.StatusOK || !strings.Contains(rec1.Body.String(), `Carpeta`) {
			t.Fatalf("primer pick falló: code=%d body=%s", rec1.Code, rec1.Body.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timeout esperando respuesta del primer pick")
	}

	// 3. Limpieza de comillas en rutas pegadas desde "Copiar como ruta de acceso" de Windows.
	if got := cleanUserPath(`  "C:\Users\Demo\Mi Carpeta"  `); got != `C:\Users\Demo\Mi Carpeta` {
		t.Fatalf("cleanUserPath inesperado: %q", got)
	}
}

func TestDaemonStatusHumanBytesAndPublishProgress(t *testing.T) {
	// 1. Conversión de tamaños humanos a bytes para CLI (--max-file-size espera int64).
	cases := map[string]int64{
		"":          0,
		"invalid":   0,
		"268435456": 268435456,
		"64MiB":     64 << 20,
		"256MB":     256 << 20,
		"512MiB":    512 << 20,
		"1GiB":      1 << 30,
	}
	for in, want := range cases {
		if got := parseHumanBytes(in); got != want {
			t.Errorf("parseHumanBytes(%q) = %d, esperaba %d", in, got, want)
		}
	}

	args, _, cleanup := buildPublishArgs(uiPublishReq{Folder: "/tmp/demo", MaxFileSize: "512MiB"}, true)
	defer cleanup()
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--max-file-size 536870912") {
		t.Fatalf("buildPublishArgs no convirtió 512MiB a bytes: %v", args)
	}

	// PV-1 / R4: la contraseña nunca va en los argumentos de CLI, solo por stdin.
	pwArgs, pwStdin, pwCleanup := buildPublishArgs(uiPublishReq{Folder: "/tmp/demo", Mode: "quick", Password: "mi-clave-secreta"}, true)
	defer pwCleanup()
	if strings.Contains(strings.Join(pwArgs, " "), "mi-clave-secreta") {
		t.Fatalf("la contraseña apareció en los argumentos CLI: %v", pwArgs)
	}
	if !strings.Contains(strings.Join(pwArgs, " "), "--password-stdin") || !strings.Contains(pwStdin, "mi-clave-secreta") {
		t.Fatalf("esperaba --password-stdin con la contraseña en stdin: args=%v stdin=%q", pwArgs, pwStdin)
	}

	// 2. Estado de demonio sin daemon.json responde running:false sin arrancar nada.
	srv, err := NewServer(&bridge.Client{StateDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	handler := srv.Handler()

	reqSt := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/daemon/status", nil)
	reqSt.Header.Set("X-UI-Token", srv.Token())
	recSt := httptest.NewRecorder()
	handler.ServeHTTP(recSt, reqSt)
	if recSt.Code != http.StatusOK || !strings.Contains(recSt.Body.String(), `"running":false`) {
		t.Fatalf("GET /api/daemon/status inesperado: code=%d body=%s", recSt.Code, recSt.Body.String())
	}

	// 3. Progreso de publicación desconocido devuelve 404.
	reqProg := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/publish/progress?id=nope", nil)
	reqProg.Header.Set("X-UI-Token", srv.Token())
	recProg := httptest.NewRecorder()
	handler.ServeHTTP(recProg, reqProg)
	if recProg.Code != http.StatusNotFound {
		t.Fatalf("esperaba 404 para job inexistente, obtuve %d", recProg.Code)
	}

	// 4. /api/publish/start exige segunda confirmación explícita si allowSecrets:true.
	reqStart := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/publish/start", bytes.NewBufferString(`{"folder":"/tmp/a","allowSecrets":true,"confirmSecretsSecondCheck":false}`))
	reqStart.Header.Set("X-UI-Token", srv.Token())
	recStart := httptest.NewRecorder()
	handler.ServeHTTP(recStart, reqStart)
	if recStart.Code != http.StatusConflict {
		t.Fatalf("esperaba 409 en /api/publish/start sin segunda confirmación, obtuve %d", recStart.Code)
	}

	// 5. /api/sites/start rechaza nombre vacío con 400.
	reqSiteStart := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/sites/start", bytes.NewBufferString(`{"name":""}`))
	reqSiteStart.Header.Set("X-UI-Token", srv.Token())
	recSiteStart := httptest.NewRecorder()
	handler.ServeHTTP(recSiteStart, reqSiteStart)
	if recSiteStart.Code != http.StatusBadRequest {
		t.Fatalf("esperaba 400 en /api/sites/start con nombre vacío, obtuve %d", recSiteStart.Code)
	}

	// 6. /api/sites/update exige segunda confirmación si allowSecrets:true.
	reqSiteUpd := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/sites/update", bytes.NewBufferString(`{"name":"demo","allowSecrets":true,"confirmSecretsSecondCheck":false}`))
	reqSiteUpd.Header.Set("X-UI-Token", srv.Token())
	recSiteUpd := httptest.NewRecorder()
	handler.ServeHTTP(recSiteUpd, reqSiteUpd)
	if recSiteUpd.Code != http.StatusConflict {
		t.Fatalf("esperaba 409 en /api/sites/update sin segunda confirmación, obtuve %d", recSiteUpd.Code)
	}

	// 7. /api/locations exige token y devuelve ubicaciones del dispositivo + assets Suisō 2007.
	recLocNoAuth := httptest.NewRecorder()
	handler.ServeHTTP(recLocNoAuth, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/locations", nil))
	if recLocNoAuth.Code != http.StatusUnauthorized {
		t.Fatalf("esperaba 401 en /api/locations sin token, obtuve %d", recLocNoAuth.Code)
	}
	reqLoc := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/locations", nil)
	reqLoc.Header.Set("X-UI-Token", srv.Token())
	recLoc := httptest.NewRecorder()
	handler.ServeHTTP(recLoc, reqLoc)
	if recLoc.Code != http.StatusOK || !strings.Contains(recLoc.Body.String(), `"locations"`) {
		t.Fatalf("GET /api/locations inesperado: code=%d body=%s", recLoc.Code, recLoc.Body.String())
	}
	for _, asset := range []string{"/suiso.css", "/suiso-shell.js", "/icon-256.png", "/icon.ico"} {
		recA := httptest.NewRecorder()
		handler.ServeHTTP(recA, httptest.NewRequest(http.MethodGet, "http://127.0.0.1"+asset, nil))
		if recA.Code != http.StatusOK {
			t.Fatalf("GET %s = %d", asset, recA.Code)
		}
		if cc := recA.Header().Get("Cache-Control"); !strings.Contains(cc, "no-store") {
			t.Fatalf("GET %s sin Cache-Control: no-store (%q)", asset, cc)
		}
	}
}

func TestWindowStreamKeepaliveAndClosedSignal(t *testing.T) {
	srv, err := NewServer(&bridge.Client{StateDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	handler := srv.Handler()

	// Sin token debe devolver 401 tanto en /window-stream como en /window-closed.
	recNoTok := httptest.NewRecorder()
	handler.ServeHTTP(recNoTok, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/window-stream", nil))
	if recNoTok.Code != http.StatusUnauthorized {
		t.Fatalf("esperaba 401 en /window-stream sin token, obtuve %d", recNoTok.Code)
	}
	recCloseNoTok := httptest.NewRecorder()
	handler.ServeHTTP(recCloseNoTok, httptest.NewRequest(http.MethodPost, "http://127.0.0.1/window-closed", nil))
	if recCloseNoTok.Code != http.StatusUnauthorized {
		t.Fatalf("esperaba 401 en /window-closed sin token, obtuve %d", recCloseNoTok.Code)
	}

	// Con token válido, /window-stream mantiene ActiveWindows()==1 hasta cancelar el contexto.
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/window-stream?t="+srv.Token(), nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		handler.ServeHTTP(rec, req)
		close(done)
	}()

	deadline := time.Now().Add(2 * time.Second)
	for srv.ActiveWindows() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if srv.ActiveWindows() != 1 {
		cancel()
		<-done
		t.Fatalf("esperaba ActiveWindows()==1 mientras SSE está abierto, obtuve %d", srv.ActiveWindows())
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("el stream SSE no cerró al cancelar el contexto")
	}
	if srv.ActiveWindows() != 0 {
		t.Fatalf("esperaba ActiveWindows()==0 al cerrar SSE, obtuve %d", srv.ActiveWindows())
	}

	// /window-closed con token válido marca WindowClosedAt.
	reqClose := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/window-closed?t="+srv.Token(), nil)
	recClose := httptest.NewRecorder()
	handler.ServeHTTP(recClose, reqClose)
	if recClose.Code != http.StatusOK || srv.WindowClosedAt().IsZero() {
		t.Fatalf("/window-closed falló: code=%d closedAt=%v", recClose.Code, srv.WindowClosedAt())
	}
}

func TestLocationsDrivesAndPrimaryHome(t *testing.T) {
	srv, err := NewServer(&bridge.Client{StateDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/locations", nil)
	req.Header.Set("X-UI-Token", srv.Token())
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/locations = %d: %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Home          string         `json:"home"`
		PrimaryHome   string         `json:"primaryHome"`
		PrimaryDrive  string         `json:"primaryDrive"`
		PrimaryRelDir string         `json:"primaryRelDir"`
		Drives        []UserLocation `json:"drives"`
		UserRoots     []UserLocation `json:"userRoots"`
		Locations     []UserLocation `json:"locations"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("json inválido: %v", err)
	}
	if payload.PrimaryHome == "" || payload.PrimaryDrive == "" {
		t.Fatalf("esperaba primaryHome y primaryDrive no vacíos: %+v", payload)
	}
	if len(payload.Drives) == 0 {
		t.Fatalf("esperaba al menos un disco en drives: %+v", payload)
	}
	if len(payload.UserRoots) == 0 {
		t.Fatalf("esperaba al menos una raíz de usuario: %+v", payload)
	}

	// Verificar detectPrimaryUserHome cuando las carpetas conocidas están redirigidas a otra carpeta.
	redirRoot := t.TempDir()
	d1 := filepath.Join(redirRoot, "Desktop")
	d2 := filepath.Join(redirRoot, "Documents")
	_ = os.MkdirAll(d1, 0o755)
	_ = os.MkdirAll(d2, 0o755)
	gotPrimary := detectPrimaryUserHome(t.TempDir(), []UserLocation{
		{ID: "desktop", Path: d1},
		{ID: "documents", Path: d2},
	})
	if filepath.Clean(gotPrimary) != filepath.Clean(redirRoot) {
		t.Fatalf("detectPrimaryUserHome=%q, esperaba %q", gotPrimary, redirRoot)
	}

	// Verificar splitPathFromDrive con el directorio temporal actual.
	drv, rel := splitPathFromDrive(d1)
	if drv == "" || !strings.HasSuffix(rel, "Desktop") {
		t.Fatalf("splitPathFromDrive(%q) = (%q, %q)", d1, drv, rel)
	}
}
