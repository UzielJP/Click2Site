package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"prompt2site/internal/secrets"
	"prompt2site/internal/state"
	"prompt2site/internal/tunnel"
)

// fakeTunnel emite la URL y queda vivo hasta que se cancele el contexto.
type fakeTunnel struct {
	mode string
}

func (f *fakeTunnel) Mode() string { return f.mode }
func (f *fakeTunnel) Run(ctx context.Context, port int, events chan<- tunnel.Event) error {
	for _, typ := range []tunnel.EventType{tunnel.EventURLReady, tunnel.EventReady} {
		select {
		case events <- tunnel.Event{Type: typ, URL: "http://public.test", PID: 4242}:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	<-ctx.Done()
	return ctx.Err()
}

func startTestDaemon(t *testing.T, stateDir string) *Daemon {
	t.Helper()
	t.Setenv("PROMPT2SITE_DIR", stateDir)
	d, err := New(Options{
		TunnelFactory: func(mode string) (tunnel.Tunnel, error) { return &fakeTunnel{mode: mode}, nil },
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
		<-done // esperar el cierre completo antes de limpiar el TempDir
	})
	deadline := time.Now().Add(10 * time.Second)
	for {
		info, err := loadDaemonInfo(stateDir)
		if err == nil && info.alive() {
			return d
		}
		if time.Now().After(deadline) {
			t.Fatal("el demonio no arrancó")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// doAPI llama a la API del demonio con su token.
func doAPI(t *testing.T, d *Daemon, method, path string, body, out any) (int, []byte) {
	t.Helper()
	info, err := loadDaemonInfo(d.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, fmt.Sprintf("http://127.0.0.1:%d%s", info.Port, path), rd)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Prompt2site-Token", info.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if out != nil && len(data) > 0 {
		json.Unmarshal(data, out)
	}
	return res.StatusCode, data
}

func makeSiteDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	site := filepath.Join(dir, "site")
	if err := os.MkdirAll(site, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(site, "index.html"), []byte("<h1>hola</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	return site
}

type publishResp struct {
	Site     string `json:"site"`
	Mode     string `json:"mode"`
	LocalURL string `json:"localUrl"`
}

type statusResp struct {
	Sites []siteStatus `json:"sites"`
}

// waitStatus consulta /status hasta que cond se cumpla para algún sitio.
func waitStatus(t *testing.T, d *Daemon, cond func(siteStatus) bool) siteStatus {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var st statusResp
		doAPI(t, d, "GET", "/status", nil, &st)
		for _, s := range st.Sites {
			if cond(s) {
				return s
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("condición no alcanzada: %+v", st.Sites)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestPublishStatusStop(t *testing.T) {
	stateDir := t.TempDir()
	d := startTestDaemon(t, stateDir)
	siteDir := makeSiteDir(t)

	code, data := doAPI(t, d, "POST", "/publish", publishRequest{
		Name:    "demo",
		Folder:  filepath.Dir(siteDir),
		SiteDir: siteDir,
		Mode:    "quick",
	}, &publishResp{})
	if code != 200 {
		t.Fatalf("publish = %d: %s", code, data)
	}

	// El sitio responde en local y el túnel queda listo.
	s := waitStatus(t, d, func(s siteStatus) bool {
		return s.Name == "demo" && s.Status == "running" && s.PublicURL == "http://public.test" && s.Healthy
	})
	res, err := http.Get(s.LocalURL + "/")
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("GET local = %v %v", res, err)
	}
	res.Body.Close()

	// Los logs registran la publicación.
	var logs struct {
		Events []logEntry `json:"events"`
	}
	doAPI(t, d, "GET", "/logs?name=demo", nil, &logs)
	if len(logs.Events) == 0 {
		t.Fatal("sin eventos en los logs")
	}

	// Stop: el sitio queda detenido.
	code, _ = doAPI(t, d, "POST", "/stop", map[string]any{"name": "demo"}, nil)
	if code != 200 {
		t.Fatalf("stop = %d", code)
	}
	var st statusResp
	doAPI(t, d, "GET", "/status", nil, &st)
	if len(st.Sites) != 1 || st.Sites[0].Status != "stopped" {
		t.Fatalf("status tras stop = %+v", st.Sites)
	}
}

func TestPublishSecretsBlocked(t *testing.T) {
	stateDir := t.TempDir()
	d := startTestDaemon(t, stateDir)
	siteDir := makeSiteDir(t)
	if err := os.WriteFile(filepath.Join(siteDir, "app.js"), []byte(`const k = "sk-abcdefghijklmnopqrstuvwx"`), 0o644); err != nil {
		t.Fatal(err)
	}
	code, data := doAPI(t, d, "POST", "/publish", publishRequest{
		Name:    "demo",
		SiteDir: siteDir,
		Mode:    "quick",
	}, nil)
	if code != 400 {
		t.Fatalf("publish = %d: %s", code, data)
	}
	var errBody struct {
		Error    string           `json:"error"`
		Findings []releaseFinding `json:"findings"`
	}
	if err := json.Unmarshal(data, &errBody); err != nil {
		t.Fatal(err)
	}
	if errBody.Error != "secretos encontrados" || len(errBody.Findings) == 0 {
		t.Fatalf("respuesta = %s", data)
	}
	if bytes.Contains(data, []byte("sk-abcdefghijklmnopqrstuvwx")) {
		t.Fatalf("la API del demonio expuso el valor del secreto: %s", data)
	}
}

type releaseFinding struct {
	File    string `json:"file"`
	Pattern string `json:"pattern"`
}

func TestReconcileRelaunches(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("PROMPT2SITE_DIR", stateDir)
	siteDir := makeSiteDir(t)

	// Preparamos el estado como si un demonio anterior hubiera muerto con el
	// sitio corriendo y un túnel huérfano.
	if err := os.MkdirAll(filepath.Join(stateDir, "releases", "demo", "current"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "releases", "demo", "current", "index.html"), []byte("<h1>viejo</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := state.Load()
	if err != nil {
		t.Fatal(err)
	}
	port, err := freePort()
	if err != nil {
		t.Fatal(err)
	}
	f.Upsert(state.Site{
		Name: "demo", SiteDir: siteDir, Mode: "quick", Port: port,
		Status: "running", TunnelPID: 999999,
	})
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}

	d := startTestDaemon(t, stateDir)
	s := waitStatus(t, d, func(s siteStatus) bool {
		return s.Name == "demo" && s.Status == "running" && s.PublicURL == "http://public.test"
	})
	if s.Name == "" {
		t.Fatal("sitio no relanzado")
	}
}

func TestSecondDaemonRefused(t *testing.T) {
	stateDir := t.TempDir()
	startTestDaemon(t, stateDir)
	if _, err := New(Options{}); err == nil {
		t.Fatal("un segundo demonio debería ser rechazado")
	}
}

func TestUnauthorized(t *testing.T) {
	stateDir := t.TempDir()
	d := startTestDaemon(t, stateDir)
	info, err := loadDaemonInfo(d.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/status", info.Port), nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 401 {
		t.Fatalf("sin token = %d, esperaba 401", res.StatusCode)
	}
}

func TestPublishInvalidReleaseIDKeepsRunningSite(t *testing.T) {
	stateDir := t.TempDir()
	d := startTestDaemon(t, stateDir)
	siteDir := makeSiteDir(t)

	code, data := doAPI(t, d, "POST", "/publish", publishRequest{
		Name:    "demo",
		Folder:  filepath.Dir(siteDir),
		SiteDir: siteDir,
		Mode:    "quick",
	}, &publishResp{})
	if code != 200 {
		t.Fatalf("publish = %d: %s", code, data)
	}
	s := waitStatus(t, d, func(s siteStatus) bool {
		return s.Name == "demo" && s.Status == "running" && s.Healthy
	})

	// Intentar activar un releaseId inexistente debe devolver 400 sin tumbar el sitio activo.
	code, _ = doAPI(t, d, "POST", "/publish", publishRequest{
		Name:      "demo",
		Folder:    filepath.Dir(siteDir),
		SiteDir:   siteDir,
		ReleaseID: "rel-inexistente",
		Mode:      "quick",
	}, nil)
	if code != 400 {
		t.Fatalf("releaseId inexistente = %d, esperaba 400", code)
	}
	res, err := http.Get(s.LocalURL + "/")
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("el sitio activo se vio afectado: %v %v", res, err)
	}
	res.Body.Close()
}

// dynamicQuickTunnel simula un túnel quick que entrega una URL nueva en cada arranque.
type dynamicQuickTunnel struct {
	starts *atomic.Int32
}

func (f *dynamicQuickTunnel) Mode() string { return "quick" }
func (f *dynamicQuickTunnel) Run(ctx context.Context, port int, events chan<- tunnel.Event) error {
	n := f.starts.Add(1)
	url := fmt.Sprintf("http://quick-%d.test", n)
	for _, typ := range []tunnel.EventType{tunnel.EventURLReady, tunnel.EventReady} {
		select {
		case events <- tunnel.Event{Type: typ, URL: url, PID: int(4000 + n)}:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	<-ctx.Done()
	return ctx.Err()
}

func startDynamicDaemon(t *testing.T, stateDir string, starts *atomic.Int32) *Daemon {
	t.Helper()
	t.Setenv("PROMPT2SITE_DIR", stateDir)
	d, err := New(Options{
		TunnelFactory: func(mode string) (tunnel.Tunnel, error) {
			return &dynamicQuickTunnel{starts: starts}, nil
		},
		ProbePublic: func(ctx context.Context, url string) bool {
			return strings.HasPrefix(url, "http://quick-")
		},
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
		info, err := loadDaemonInfo(stateDir)
		if err == nil && info.alive() {
			return d
		}
		if time.Now().After(deadline) {
			t.Fatal("el demonio no arrancó")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// TestRepublishKeepsTunnelAndURL reproduce el problema #4 (MS-3):
// 1. Republicar contenido no reinicia el túnel ni cambia la URL quick.
// 2. Cambiar cabeceras reinicia solo el servidor local en el mismo puerto y conserva el túnel.
// 3. Una republicación fallida deja la versión anterior intacta en línea.
func TestRepublishKeepsTunnelAndURL(t *testing.T) {
	stateDir := t.TempDir()
	var tunnelStarts atomic.Int32
	d := startDynamicDaemon(t, stateDir, &tunnelStarts)
	siteDir := makeSiteDir(t)
	if err := os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<h1>v1</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Publicar v1.
	code, data := doAPI(t, d, "POST", "/publish", publishRequest{
		Name:    "demo",
		Folder:  filepath.Dir(siteDir),
		SiteDir: siteDir,
		Mode:    "quick",
	}, &publishResp{})
	if code != 200 {
		t.Fatalf("publish v1 = %d: %s", code, data)
	}
	s1 := waitStatus(t, d, func(s siteStatus) bool {
		return s.Name == "demo" && s.Status == "running" && s.PublicURL == "http://quick-1.test" && s.Healthy
	})

	// 2. Republicar v2 (mismas cabeceras): no debe reiniciar el túnel.
	if err := os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<h1>v2</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, data = doAPI(t, d, "POST", "/publish", publishRequest{
		Name:    "demo",
		Folder:  filepath.Dir(siteDir),
		SiteDir: siteDir,
		Mode:    "quick",
	}, &publishResp{})
	if code != 200 {
		t.Fatalf("publish v2 = %d: %s", code, data)
	}
	if got := tunnelStarts.Load(); got != 1 {
		t.Fatalf("republicar reinició el túnel: arranques = %d, esperaba 1", got)
	}
	var st statusResp
	doAPI(t, d, "GET", "/status", nil, &st)
	if len(st.Sites) != 1 || st.Sites[0].PublicURL != "http://quick-1.test" || st.Sites[0].Port != s1.Port {
		t.Fatalf("status tras v2 cambió URL o puerto: %+v (esperaba URL %s y puerto %d)", st.Sites, s1.PublicURL, s1.Port)
	}
	res, err := http.Get(s1.LocalURL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(body) != "<h1>v2</h1>" {
		t.Fatalf("GET tras v2 = %q, esperaba <h1>v2</h1>", string(body))
	}

	// 3. Republicar v3 cambiando cabeceras en .prompt2site.json: solo reinicia servidor local en el mismo puerto.
	if err := os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<h1>v3</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siteDir, ".prompt2site.json"), []byte(`{"version":1,"headers":{"X-Release":"v3"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	code, data = doAPI(t, d, "POST", "/publish", publishRequest{
		Name:    "demo",
		Folder:  filepath.Dir(siteDir),
		SiteDir: siteDir,
		Mode:    "quick",
	}, &publishResp{})
	if code != 200 {
		t.Fatalf("publish v3 = %d: %s", code, data)
	}
	if got := tunnelStarts.Load(); got != 1 {
		t.Fatalf("cambiar cabeceras reinició el túnel: arranques = %d, esperaba 1", got)
	}
	res, err = http.Get(s1.LocalURL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(res.Body)
	hdr := res.Header.Get("X-Release")
	res.Body.Close()
	if string(body) != "<h1>v3</h1>" || hdr != "v3" {
		t.Fatalf("GET tras v3 = %q (X-Release=%q), esperaba <h1>v3</h1> y v3", string(body), hdr)
	}

	// 4. Republicar con fallo (secreto bloqueado): v3 sigue en línea sin cortar el túnel.
	if err := os.WriteFile(filepath.Join(siteDir, "leak.js"), []byte("DB_PASSWORD=super_secret_pw_999\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _ = doAPI(t, d, "POST", "/publish", publishRequest{
		Name:    "demo",
		Folder:  filepath.Dir(siteDir),
		SiteDir: siteDir,
		Mode:    "quick",
	}, nil)
	if code != 400 {
		t.Fatalf("publish fallido = %d, esperaba 400", code)
	}
	if got := tunnelStarts.Load(); got != 1 {
		t.Fatalf("fallo al republicar reinició el túnel: arranques = %d", got)
	}
	res, err = http.Get(s1.LocalURL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(res.Body)
	res.Body.Close()
	if string(body) != "<h1>v3</h1>" {
		t.Fatalf("tras fallo al republicar se sirvió %q, esperaba <h1>v3</h1>", string(body))
	}
}

// TestRepublishDuringActiveDownload verifica MS-3 en Windows: una descarga en
// curso mantiene un handle abierto sobre la release v1 mientras se republica v2;
// la republicación debe completarse sin error de renombrado y la descarga v1
// debe terminar íntegra.
func TestRepublishDuringActiveDownload(t *testing.T) {
	stateDir := t.TempDir()
	var tunnelStarts atomic.Int32
	d := startDynamicDaemon(t, stateDir, &tunnelStarts)
	siteDir := makeSiteDir(t)

	// Archivo suficientemente grande (4 MiB) para que el servidor mantenga el
	// archivo abierto mientras el cliente pausa la lectura a mitad de la descarga.
	const payloadSize = 4 << 20
	v1Payload := bytes.Repeat([]byte("A"), payloadSize)
	if err := os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<h1>v1</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siteDir, "big.bin"), v1Payload, 0o644); err != nil {
		t.Fatal(err)
	}

	code, data := doAPI(t, d, "POST", "/publish", publishRequest{
		Name:    "demo",
		Folder:  filepath.Dir(siteDir),
		SiteDir: siteDir,
		Mode:    "quick",
	}, &publishResp{})
	if code != 200 {
		t.Fatalf("publish v1 = %d: %s", code, data)
	}
	s1 := waitStatus(t, d, func(s siteStatus) bool {
		return s.Name == "demo" && s.Status == "running" && s.Healthy
	})

	// Iniciar descarga de big.bin y leer solo los primeros 1024 bytes (manteniendo
	// el body y el descriptor de archivo del servidor abiertos en Windows).
	dlClient := &http.Client{Transport: &http.Transport{DisableCompression: true}}
	dlResp, err := dlClient.Get(s1.LocalURL + "/big.bin")
	if err != nil {
		t.Fatalf("GET /big.bin: %v", err)
	}
	defer dlResp.Body.Close()
	head := make([]byte, 1024)
	if _, err := io.ReadFull(dlResp.Body, head); err != nil {
		t.Fatalf("ReadFull inicio: %v", err)
	}

	// Mientras la descarga de v1 sigue abierta, republicar v2.
	if err := os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<h1>v2</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siteDir, "big.bin"), bytes.Repeat([]byte("B"), 1024), 0o644); err != nil {
		t.Fatal(err)
	}
	code, data = doAPI(t, d, "POST", "/publish", publishRequest{
		Name:    "demo",
		Folder:  filepath.Dir(siteDir),
		SiteDir: siteDir,
		Mode:    "quick",
	}, &publishResp{})
	if code != 200 {
		t.Fatalf("republicar con descarga en curso falló (%d): %s", code, data)
	}

	// Una nueva petición sirve v2 de inmediato.
	res2, err := http.Get(s1.LocalURL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body2, _ := io.ReadAll(res2.Body)
	res2.Body.Close()
	if string(body2) != "<h1>v2</h1>" {
		t.Fatalf("nueva petición devolvió %q, esperaba <h1>v2</h1>", string(body2))
	}

	// La descarga v1 en curso termina completa e íntegra.
	rest, err := io.ReadAll(dlResp.Body)
	if err != nil {
		t.Fatalf("descarga en curso se cortó: %v", err)
	}
	if len(head)+len(rest) != payloadSize {
		t.Fatalf("tamaño descargado = %d, esperaba %d", len(head)+len(rest), payloadSize)
	}
	if got := tunnelStarts.Load(); got != 1 {
		t.Fatalf("arranques de túnel = %d, esperaba 1", got)
	}
}

// TestDaemonVersionAndCachedStatusHealth verifica MC-2:
//  1. GET /version devuelve version, apiVersion y schemaVersion.
//  2. GET /status usa la salud medida por el supervisor sin sondear la URL
//     pública en cada consulta.
func TestDaemonVersionAndCachedStatusHealth(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("PROMPT2SITE_DIR", stateDir)

	var probeCalls atomic.Int32
	d, err := New(Options{
		TunnelFactory: func(mode string) (tunnel.Tunnel, error) { return &fakeTunnel{mode: mode}, nil },
		ProbePublic: func(ctx context.Context, url string) bool {
			probeCalls.Add(1)
			return url == "http://public.test"
		},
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
		if info, err := loadDaemonInfo(stateDir); err == nil && info.alive() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("el demonio no arrancó")
		}
		time.Sleep(50 * time.Millisecond)
	}

	// 1. GET /version
	var ver struct {
		Version       string `json:"version"`
		APIVersion    int    `json:"apiVersion"`
		SchemaVersion int    `json:"schemaVersion"`
	}
	code, data := doAPI(t, d, "GET", "/version", nil, &ver)
	if code != 200 || ver.APIVersion != APIVersion || ver.SchemaVersion != 1 || ver.Version == "" {
		t.Fatalf("GET /version = %d %s", code, data)
	}

	// 2. Publicar y esperar a que el supervisor marque healthy=true.
	siteDir := makeSiteDir(t)
	code, data = doAPI(t, d, "POST", "/publish", publishRequest{
		Name:    "demo",
		Folder:  filepath.Dir(siteDir),
		SiteDir: siteDir,
		Mode:    "quick",
	}, &publishResp{})
	if code != 200 {
		t.Fatalf("publish = %d: %s", code, data)
	}
	waitStatus(t, d, func(s siteStatus) bool {
		return s.Name == "demo" && s.Healthy && s.PublicURL == "http://public.test"
	})

	// Dejar completar el primer ciclo check() del supervisor tras startTunnel.
	time.Sleep(100 * time.Millisecond)
	// 3. Consultar /status 5 veces seguidas: no debe disparar nuevos ProbePublic.
	before := probeCalls.Load()
	for i := 0; i < 5; i++ {
		var st statusResp
		code, _ = doAPI(t, d, "GET", "/status", nil, &st)
		if code != 200 || len(st.Sites) != 1 || !st.Sites[0].Healthy {
			t.Fatalf("status #%d inesperado: %d %+v", i, code, st.Sites)
		}
	}
	after := probeCalls.Load()
	if after != before {
		t.Fatalf("GET /status disparó %d sondeos públicos nuevos (antes=%d, después=%d)", after-before, before, after)
	}
}

// TestDaemonPreviewAPI verifica MC-3 vía API del demonio:
// sirve la release con sus cabeceras en 127.0.0.1, no abre túnel ni modifica
// sitios publicados, y se detiene limpiamente con POST /preview/stop.
func TestDaemonPreviewAPI(t *testing.T) {
	stateDir := t.TempDir()
	d := startTestDaemon(t, stateDir)
	siteDir := makeSiteDir(t)
	if err := os.WriteFile(filepath.Join(siteDir, ".prompt2site.json"), []byte(`{"version":1,"headers":{"X-Prev":"ok"}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	var prev struct {
		ID    string `json:"id"`
		URL   string `json:"url"`
		Files int    `json:"files"`
	}
	code, data := doAPI(t, d, "POST", "/preview", map[string]any{
		"folder":  filepath.Dir(siteDir),
		"siteDir": siteDir,
	}, &prev)
	if code != 200 || prev.ID == "" || !strings.HasPrefix(prev.URL, "http://127.0.0.1:") {
		t.Fatalf("POST /preview = %d: %s", code, data)
	}

	// Verificar que sirve con las cabeceras configuradas.
	resp, err := http.Get(prev.URL + "/")
	if err != nil {
		t.Fatalf("GET preview: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	hdr := resp.Header.Get("X-Prev")
	resp.Body.Close()
	if string(body) != "<h1>hola</h1>" || hdr != "ok" {
		t.Fatalf("preview devolvió %q (X-Prev=%q)", string(body), hdr)
	}

	// No debe aparecer como sitio publicado en /status.
	var st statusResp
	doAPI(t, d, "GET", "/status", nil, &st)
	if len(st.Sites) != 0 {
		t.Fatalf("preview tocó sitios publicados: %+v", st.Sites)
	}

	// Detener vista previa vía API.
	code, data = doAPI(t, d, "POST", "/preview/stop", map[string]any{"id": prev.ID}, nil)
	if code != 200 {
		t.Fatalf("POST /preview/stop = %d: %s", code, data)
	}
	if _, err := http.Get(prev.URL + "/"); err == nil {
		t.Fatal("preview siguió respondiendo tras /preview/stop")
	}
}

// TestReconcileLockedKeychainWaitsAndExplains verifica CS-1 en el demonio:
// si el llavero está bloqueado al arrancar, el sitio named queda en espera
// ("waiting_keychain") explicando el motivo.
func TestReconcileLockedKeychainWaitsAndExplains(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("PROMPT2SITE_DIR", stateDir)
	siteDir := makeSiteDir(t)

	if err := os.MkdirAll(filepath.Join(stateDir, "releases", "dominio", "current"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "releases", "dominio", "current", "index.html"), []byte("<h1>ok</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := state.Load()
	if err != nil {
		t.Fatal(err)
	}
	port, err := freePort()
	if err != nil {
		t.Fatal(err)
	}
	f.Upsert(state.Site{
		Name:           "dominio",
		SiteDir:        siteDir,
		Mode:           "named",
		Port:           port,
		PublicURL:      "https://app.example.com",
		TunnelTokenRef: "named:dominio",
		Status:         "running",
	})
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}

	locked := secrets.NewMemoryBackend()
	locked.Locked = true
	store := secrets.New(secrets.Options{StateDir: stateDir, Backend: locked})

	d, err := New(Options{
		TunnelFactory: func(mode string) (tunnel.Tunnel, error) { return &fakeTunnel{mode: mode}, nil },
		ProbePublic:   func(ctx context.Context, url string) bool { return true },
		Secrets:       store,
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
		if info, err := loadDaemonInfo(stateDir); err == nil && info.alive() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("demonio no arrancó")
		}
		time.Sleep(50 * time.Millisecond)
	}

	var st statusResp
	code, data := doAPI(t, d, "GET", "/status", nil, &st)
	if code != 200 || len(st.Sites) != 1 {
		t.Fatalf("status = %d: %s", code, data)
	}
	if st.Sites[0].Status != "waiting_keychain" || !strings.Contains(strings.ToLower(st.Sites[0].StatusReason), "llavero") {
		t.Fatalf("esperaba sitio en espera por llavero bloqueado, obtuvo: %+v", st.Sites[0])
	}
}

func TestDaemonStopAndRestartExistingSite(t *testing.T) {
	stateDir := t.TempDir()
	d := startTestDaemon(t, stateDir)
	siteDir := makeSiteDir(t)

	// 1. Publicar sitio inicial.
	var pub publishResp
	code, data := doAPI(t, d, "POST", "/publish", publishRequest{
		Name:    "mi-web",
		Folder:  filepath.Dir(siteDir),
		SiteDir: siteDir,
		Mode:    "quick",
	}, &pub)
	if code != 200 {
		t.Fatalf("POST /publish = %d: %s", code, data)
	}
	waitStatus(t, d, func(s siteStatus) bool {
		return s.Name == "mi-web" && s.Status == "running" && s.Healthy && s.PublicURL != ""
	})

	// 2. Apagar el sitio y verificar que queda detenido sin perderse.
	code, data = doAPI(t, d, "POST", "/stop", map[string]any{"name": "mi-web"}, nil)
	if code != 200 {
		t.Fatalf("POST /stop = %d: %s", code, data)
	}
	waitStatus(t, d, func(s siteStatus) bool {
		return s.Name == "mi-web" && s.Status == "stopped"
	})

	// 3. Encender nuevamente ese mismo sitio vía POST /start (sin republicar uno nuevo).
	var startResp map[string]any
	code, data = doAPI(t, d, "POST", "/start", map[string]any{"name": "mi-web"}, &startResp)
	if code != 200 || startResp["status"] != "running" {
		t.Fatalf("POST /start = %d: %s", code, data)
	}
	waitStatus(t, d, func(s siteStatus) bool {
		return s.Name == "mi-web" && s.Status == "running" && s.Healthy && s.PublicURL != ""
	})

	var st statusResp
	code, _ = doAPI(t, d, "GET", "/status", nil, &st)
	if code != 200 || len(st.Sites) != 1 {
		t.Fatalf("esperaba exactamente 1 sitio (sin duplicar), obtuve: %+v", st.Sites)
	}

	// 4. Encender un sitio inexistente debe responder 404.
	code, _ = doAPI(t, d, "POST", "/start", map[string]any{"name": "no-existe"}, nil)
	if code != 404 {
		t.Fatalf("esperaba 404 para sitio inexistente, obtuve %d", code)
	}
}

func TestDaemonDetectChangesAndHotUpdate(t *testing.T) {
	stateDir := t.TempDir()
	d := startTestDaemon(t, stateDir)

	// 1. Crear carpeta fuente real y generar site/ inicial.
	srcDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(srcDir, "hola.txt"), []byte("version 1"), 0o644); err != nil {
		t.Fatal(err)
	}
	siteDir := filepath.Join(srcDir, "site")
	if err := os.MkdirAll(filepath.Join(siteDir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<!doctype html><html><body>ok</body></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siteDir, "content.json"), []byte(`{"version":1,"template":"file-gallery","title":"Demo","items":[{"id":"hola","name":"Hola","entry":"assets/hola.txt","type":"doc"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siteDir, ".prompt2site.json"), []byte(`{"version":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siteDir, "assets", "hola.txt"), []byte("version 1"), 0o644); err != nil {
		t.Fatal(err)
	}

	var pub publishResp
	code, data := doAPI(t, d, "POST", "/publish", publishRequest{
		Name:    "mi-carpeta",
		Folder:  srcDir,
		SiteDir: siteDir,
		Mode:    "quick",
	}, &pub)
	if code != 200 {
		t.Fatalf("POST /publish = %d: %s", code, data)
	}
	waitStatus(t, d, func(s siteStatus) bool {
		return s.Name == "mi-carpeta" && s.Healthy && s.PublicURL != ""
	})

	// 2. Agregar un archivo nuevo a la carpeta fuente: GET /status debe reportarlo en pendingChanges.
	if err := os.WriteFile(filepath.Join(srcDir, "nuevo.txt"), []byte("archivo recien agregado"), 0o644); err != nil {
		t.Fatal(err)
	}
	var st statusResp
	code, data = doAPI(t, d, "GET", "/status", nil, &st)
	if code != 200 || len(st.Sites) != 1 || st.Sites[0].PendingChanges == nil || st.Sites[0].PendingChanges.Count != 1 {
		t.Fatalf("esperaba 1 cambio pendiente en GET /status, obtuve code=%d data=%s", code, data)
	}
	origURL := st.Sites[0].PublicURL

	// 3. Llamar POST /update: sincroniza, actualiza en caliente conservando la URL y limpia pendingChanges.
	var upd struct {
		HotUpdated bool     `json:"hotUpdated"`
		Added      []string `json:"added"`
		PublicURL  string   `json:"publicUrl"`
		LocalURL   string   `json:"localUrl"`
	}
	code, data = doAPI(t, d, "POST", "/update", map[string]any{"name": "mi-carpeta"}, &upd)
	if code != 200 || !upd.HotUpdated || len(upd.Added) != 1 || upd.Added[0] != "nuevo.txt" {
		t.Fatalf("POST /update inesperado: code=%d data=%s", code, data)
	}
	if upd.PublicURL != origURL {
		t.Fatalf("URL pública cambió tras actualizar en caliente: antes=%q después=%q", origURL, upd.PublicURL)
	}

	// Verificar que el archivo nuevo ya se sirve desde el servidor local vivo.
	resp, err := http.Get(upd.LocalURL + "/assets/nuevo.txt")
	if err != nil {
		t.Fatalf("GET nuevo.txt falló: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || string(body) != "archivo recien agregado" {
		t.Fatalf("nuevo.txt servido = %d %q", resp.StatusCode, string(body))
	}

	// Verificar que GET /status ya no muestra cambios pendientes.
	var stAfter statusResp
	code, data = doAPI(t, d, "GET", "/status", nil, &stAfter)
	if code != 200 || stAfter.Sites[0].PendingChanges != nil {
		t.Fatalf("esperaba 0 cambios pendientes tras /update, obtuve: %s", data)
	}
}
