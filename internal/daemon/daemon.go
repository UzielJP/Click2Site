// Package daemon implementa el proceso de larga vida de prompt2site: una API
// HTTP local solo en 127.0.0.1 con token aleatorio, el ciclo de vida de los
// sitios (servidor + túnel + supervisor), la reconciliación al arrancar y el
// cierre limpio de los árboles de procesos.
package daemon

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"click2site/internal/packs"
	"click2site/internal/provider"
	"click2site/internal/release"
	"click2site/internal/secrets"
	"click2site/internal/server"
	"click2site/internal/share"
	"click2site/internal/state"
	"click2site/internal/supervisor"
	"click2site/internal/tunnel"
)

// Version y APIVersion permiten a la CLI y la app detectar incompatibilidades.
var Version = "dev"

const APIVersion = 1

// Options configura el demonio (tests inyectan fábricas falsas).
type Options struct {
	TunnelFactory   func(mode string) (tunnel.Tunnel, error) // nil => túneles reales
	ProbePublic     func(ctx context.Context, url string) bool
	SupervisorCfg   supervisor.Config                            // cero => DefaultConfig
	Secrets         *secrets.Store                               // nil => llavero del SO (o aislado en SUISO_DIR)
	ProviderLookup  func(name string) (provider.Provider, error) // nil => provider.Lookup
	PacksPublicKey  ed25519.PublicKey                            // nil => carga trusted-pubkey.txt / env / factory-pubkey.txt (fail-closed)
	PacksBundledDir string                                       // vacío => packs.ResolveBundledPacksDir("")
}

// Daemon es el proceso de larga vida.
type Daemon struct {
	opts     Options
	stateDir string
	token    string
	port     int
	pid      int
	http     *http.Server

	mu           sync.Mutex
	st           *state.File
	sites        map[string]*site
	previews     map[string]*previewInstance
	shares       *share.Manager
	shareTunnels map[string]*shareTunnel
	siteAuth     map[string]*server.MultiUserStore
	yjs          *share.YjsRelay
	secrets      *secrets.Store
	logs         *logStore
	packsMgr     *packs.Manager

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// previewInstance representa una vista previa local sin túnel (MC-3).
type previewInstance struct {
	id      string
	folder  string
	siteDir string
	tempDir string
	url     string
	srv     *server.Server
}

// site es un sitio en ejecución dentro del demonio.
type site struct {
	mu               sync.Mutex
	cfg              state.Site
	releaseDir       string
	serverCfg        server.SiteConfig
	activeTunnelMode string
	onPasswordRehash func(string)
	multiUser        *server.MultiUserStore
	srv              *server.Server
	sup              *supervisor.Site
	supCancel        context.CancelFunc
	supDone          chan struct{}
	tunCancel        context.CancelFunc
}

func isCloudflareTunnelMode(mode string) bool {
	return mode == "quick" || mode == "named"
}

// daemonInfo se persiste en <estado>/daemon.json para que la CLI conecte.
type daemonInfo struct {
	PID   int    `json:"pid"`
	Port  int    `json:"port"`
	Token string `json:"token"`
}

// New prepara el demonio. Si ya hay uno vivo (daemon.json responde), falla.
func New(opts Options) (*Daemon, error) {
	stateDir, err := state.Dir()
	if err != nil {
		return nil, err
	}
	if err := state.Ensure(stateDir); err != nil {
		return nil, err
	}
	if info, err := loadDaemonInfo(stateDir); err == nil && info.alive() {
		return nil, fmt.Errorf("ya hay un demonio corriendo (pid %d, puerto %d)", info.PID, info.Port)
	}

	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	cfg := opts.SupervisorCfg
	if cfg.CheckInterval <= 0 {
		cfg = supervisor.DefaultConfig()
	}
	secStore := opts.Secrets
	if secStore == nil {
		secStore = secrets.OpenForStateDir(stateDir)
	}
	d := &Daemon{
		opts:         opts,
		stateDir:     stateDir,
		token:        hex.EncodeToString(buf),
		pid:          os.Getpid(),
		sites:        make(map[string]*site),
		previews:     make(map[string]*previewInstance),
		shares:       share.NewManager(),
		shareTunnels: make(map[string]*shareTunnel),
		siteAuth:     make(map[string]*server.MultiUserStore),
		secrets:      secStore,
		logs:         newLogStore(filepath.Join(stateDir, "logs"), 500),
	}
	d.opts.SupervisorCfg = cfg
	return d, nil
}

// Run escucha, reconcilia el estado y sirve la API hasta que ctx se cancele.
func (d *Daemon) Run(ctx context.Context) error {
	d.ctx, d.cancel = context.WithCancel(ctx)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("daemon: listen: %w", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	d.mu.Lock()
	d.port = port
	d.mu.Unlock()

	st, err := state.Load()
	if err != nil {
		ln.Close()
		return err
	}
	d.st = st

	d.reconcile()
	d.logs.add("", "demonio iniciado (pid "+strconv.Itoa(d.pid)+")")

	d.http = &http.Server{
		Handler:           d.api(),
		ReadHeaderTimeout: 5 * time.Second,
		// Sin ReadTimeout global fijo para no cortar subidas binarias de hasta 64 MiB
		// en /explorer/save-binary sobre dispositivos lentos; cada handler acota el cuerpo
		// con http.MaxBytesReader/io.LimitReader.
		IdleTimeout: 60 * time.Second,
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- d.http.Serve(ln) }()

	// Publicar daemon.json solo cuando el servidor HTTP ya está aceptando
	// peticiones y reconcile() terminó (evita bloqueos en /health al arrancar).
	if err := d.writeDaemonInfo(); err != nil {
		ln.Close()
		return err
	}
	defer d.removeDaemonInfo()
	d.logf("daemon escuchando en 127.0.0.1:%d", d.Port())

	select {
	case <-d.ctx.Done():
	case err := <-serveErr:
		return fmt.Errorf("daemon: servidor HTTP: %w", err)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	d.http.Shutdown(shutdownCtx)
	d.stopAll()
	d.wg.Wait()
	if err := d.st.Save(); err != nil {
		d.logf("error guardando state.json: %v", err)
	}
	d.logs.add("", "demonio detenido")
	return nil
}

// reconcile migra tokens heredados de state.json al llavero, mata huérfanos
// (túneles por PID, árbol completo) y relanza los sitios que estaban corriendo.
func (d *Daemon) reconcile() {
	if migrated, err := secrets.MigrateStateTokens(d.st, d.secrets); err != nil {
		d.logs.add("", "migración de secretos: "+err.Error())
	} else if migrated > 0 {
		d.logs.add("", fmt.Sprintf("migrados %d token(s) desde state.json al almacén seguro (%s)", migrated, d.secrets.BackendName()))
	}

	for i := range d.st.Sites {
		s := &d.st.Sites[i]
		if s.TunnelPID > 0 {
			if p, err := os.FindProcess(s.TunnelPID); err == nil {
				tunnel.KillTree(p)
			}
			s.TunnelPID = 0
		}
		if s.Provider != "" || s.Status == "published" {
			continue
		}
		if s.Status != "running" && s.Status != "waiting_keychain" {
			continue
		}
		if s.Mode == "named" {
			ref := s.TunnelTokenRef
			if ref == "" {
				ref = secrets.NamedTokenKey(s.Name)
			}
			if _, err := d.secrets.Get(ref); errors.Is(err, secrets.ErrLocked) {
				s.Status = "waiting_keychain"
				s.StatusReason = "el llavero del sistema está bloqueado; desbloquealo para reanudar este sitio"
				d.logs.add(s.Name, "en espera: "+s.StatusReason)
				continue
			}
		}
		s.Status = "running"
		s.StatusReason = ""
		d.logs.add(s.Name, "reconciliación: relanzando sitio")
		if err := d.startSite(*s); err != nil {
			d.logs.add(s.Name, "reconciliación: "+err.Error())
			s.Status = "stopped"
			s.PublicURL = ""
		}
	}
	if err := d.st.Save(); err != nil {
		d.logf("error guardando state.json: %v", err)
	}
}

// startSite levanta servidor + túnel + supervisor para un sitio.
func (d *Daemon) startSite(cfg state.Site) error {
	serverCfg, err := loadSiteConfig(cfg.SiteDir)
	if err != nil {
		return err
	}
	return d.startSiteWithConfig(cfg, serverCfg)
}

func (d *Daemon) startSiteWithConfig(cfg state.Site, serverCfg server.SiteConfig) error {
	d.mu.Lock()
	if _, exists := d.sites[cfg.Name]; exists {
		d.mu.Unlock()
		return nil
	}
	d.mu.Unlock()

	releaseDir := (&release.Store{Dir: filepath.Join(d.stateDir, "releases", cfg.Name)}).ActiveDir()
	if fi, err := os.Stat(releaseDir); err != nil || !fi.IsDir() {
		return fmt.Errorf("no hay release para %q (volvé a publicar)", cfg.Name)
	}
	if cfg.Port == 0 {
		p, err := freePort()
		if err != nil {
			return err
		}
		cfg.Port = p
		d.mu.Lock()
		d.st.Upsert(cfg)
		_ = d.st.Save()
		d.mu.Unlock()
	}

	existingAuth, _ := d.openSiteMultiUser(cfg.Name, false)
	st := &site{
		cfg:        cfg,
		releaseDir: releaseDir,
		serverCfg:  serverCfg,
		multiUser:  existingAuth,
		supDone:    make(chan struct{}),
	}
	st.onPasswordRehash = func(newHash string) {
		st.mu.Lock()
		st.cfg.PasswordHash = newHash
		st.mu.Unlock()
		d.mu.Lock()
		updated := d.currentSite(cfg.Name)
		if updated.PasswordHash != "" {
			updated.PasswordHash = newHash
			d.st.Upsert(updated)
			_ = d.st.Save()
		}
		d.mu.Unlock()
	}
	if err := st.restartServer(); err != nil {
		// En modos con puerto dinámico (quick/ssh), si el puerto anterior quedó
		// ocupado o en TIME_WAIT al encender de nuevo, asignamos un puerto libre.
		if cfg.Mode != "named" && !cfg.FixedURL {
			if newPort, pErr := freePort(); pErr == nil {
				cfg.Port = newPort
				st.cfg.Port = newPort
				d.mu.Lock()
				d.st.Upsert(cfg)
				_ = d.st.Save()
				d.mu.Unlock()
				if err2 := st.restartServer(); err2 == nil {
					err = nil
				}
			}
		}
		if err != nil {
			return err
		}
	}
	if len(cfg.Modes) == 0 {
		cfg.Modes = defaultModes(cfg.Mode)
	}
	st.cfg.Modes = cfg.Modes

	st.sup = supervisor.New(cfg.Name, cfg.Port, cfg.Modes, d.opts.SupervisorCfg, &supervisor.Site{
		LocalOK:       probeLocal(cfg.Port),
		PublicOK:      d.probePublic(),
		RestartServer: st.restartServer,
		StartTunnel:   d.makeStartTunnel(st),
		StopTunnel:    st.stopTunnel,
		OnURL: func(url string) {
			d.mu.Lock()
			updated := d.updateSite(st, url)
			d.st.Upsert(updated)
			d.st.Save()
			d.mu.Unlock()
			d.logs.add(cfg.Name, "URL pública: "+url)
			if st.sup != nil && st.sup.Mode() == "ssh" {
				d.logs.add(cfg.Name, "aviso: el respaldo gratuito localhost.run limita descargas grandes (APK/ZIP/video) a pocos KB/s; si querés velocidad completa reintentá con Cloudflare (quick/named)")
			}
		},
		OnPID: func(pid int) {
			d.mu.Lock()
			updated := d.currentSite(cfg.Name)
			if updated.TunnelPID != pid {
				updated.TunnelPID = pid
				d.st.Upsert(updated)
				d.st.Save()
			}
			d.mu.Unlock()
		},
		OnRecovered: func() {
			d.mu.Lock()
			updated := d.currentSite(cfg.Name)
			updated.LastRecovery = time.Now().Format(time.RFC3339)
			d.st.Upsert(updated)
			d.st.Save()
			d.mu.Unlock()
		},
		Log: func(format string, args ...any) {
			d.logs.add(cfg.Name, fmt.Sprintf(format, args...))
		},
	})

	d.mu.Lock()
	d.sites[cfg.Name] = st
	d.mu.Unlock()

	supCtx, supCancel := context.WithCancel(d.ctx)
	st.supCancel = supCancel
	d.wg.Add(1)
	go func() {
		defer close(st.supDone)
		defer d.wg.Done()
		st.sup.Run(supCtx)
	}()
	return nil
}

func (d *Daemon) makeStartTunnel(st *site) func(ctx context.Context, mode string) (<-chan tunnel.Event, error) {
	return func(ctx context.Context, mode string) (<-chan tunnel.Event, error) {
		t, err := d.tunnelFor(st, mode)
		if err != nil {
			return nil, err
		}
		events := make(chan tunnel.Event, 16)
		tunCtx, tunCancel := context.WithCancel(ctx)
		st.mu.Lock()
		if st.tunCancel != nil {
			st.tunCancel()
		}
		st.tunCancel = tunCancel
		st.activeTunnelMode = mode
		srv := st.srv
		st.mu.Unlock()
		if srv != nil {
			srv.SetTrustCloudflareHeaders(isCloudflareTunnelMode(mode))
		}

		d.wg.Add(1)
		go func() {
			defer d.wg.Done()
			defer close(events)
			err := t.Run(tunCtx, st.cfg.Port, events)
			if err != nil && tunCtx.Err() == nil {
				d.logs.add(st.cfg.Name, "túnel "+mode+": "+err.Error())
			}
		}()
		return events, nil
	}
}

// tunnelFor construye el túnel del modo pedido (named lee token y URL del
// estado del sitio; el token nunca se loguea).
func (d *Daemon) tunnelFor(st *site, mode string) (tunnel.Tunnel, error) {
	if d.opts.TunnelFactory != nil {
		return d.opts.TunnelFactory(mode)
	}
	switch mode {
	case "quick":
		return &tunnel.Quick{}, nil
	case "named":
		ref := st.cfg.TunnelTokenRef
		if ref == "" {
			ref = secrets.NamedTokenKey(st.cfg.Name)
		}
		tok, err := d.secrets.Get(ref)
		if err != nil {
			if errors.Is(err, secrets.ErrLocked) {
				return nil, err
			}
			if st.cfg.TunnelToken != "" {
				tok = st.cfg.TunnelToken
			} else {
				return nil, fmt.Errorf("named: falta el token en el almacén seguro (publicá con --token-file o --token-stdin)")
			}
		}
		if st.cfg.PublicURL == "" {
			return nil, fmt.Errorf("named: falta la URL pública (--public-url)")
		}
		return &tunnel.Named{Token: tok, PublicURL: st.cfg.PublicURL}, nil
	case "pinggy":
		return &tunnel.Pinggy{}, nil
	case "tunnl":
		return &tunnel.Tunnl{}, nil
	case "ssh":
		return &tunnel.SSH{}, nil
	}
	return nil, fmt.Errorf("modo de túnel desconocido: %s", mode)
}

func (d *Daemon) probePublic() func(ctx context.Context, url string) bool {
	if d.opts.ProbePublic != nil {
		return d.opts.ProbePublic
	}
	client := &http.Client{Timeout: 8 * time.Second}
	return func(ctx context.Context, url string) bool {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return false
		}
		resp, err := client.Do(req)
		if err != nil {
			return false
		}
		resp.Body.Close()
		return resp.StatusCode < 500
	}
}

func probeLocal(port int) func(ctx context.Context, p int) bool {
	client := &http.Client{Timeout: 3 * time.Second}
	base := fmt.Sprintf("http://127.0.0.1:%d/", port)
	return func(ctx context.Context, p int) bool {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base, nil)
		if err != nil {
			return false
		}
		resp, err := client.Do(req)
		if err != nil {
			return false
		}
		resp.Body.Close()
		return resp.StatusCode < 500
	}
}

// stopSite detiene un sitio y lo marca como stopped en el estado.
func (d *Daemon) stopSite(name string) error {
	d.stopRuntime(name)
	d.mu.Lock()
	defer d.mu.Unlock()
	updated := d.currentSite(name)
	updated.Status = "stopped"
	if updated.Mode != "named" && !updated.FixedURL {
		updated.PublicURL = ""
	}
	updated.TunnelPID = 0
	d.st.Upsert(updated)
	return d.st.Save()
}

// stopRuntime detiene el sitio en memoria sin cambiar su estado persistido
// (para el cierre del demonio: así los sitios vuelven en la reconciliación).
func (d *Daemon) stopRuntime(name string) {
	d.mu.Lock()
	st, exists := d.sites[name]
	delete(d.sites, name)
	d.mu.Unlock()
	if exists {
		st.stop()
	}
}

// stopAll detiene todos los sitios en ejecución (sin marcarlos stopped).
func (d *Daemon) stopAll() {
	d.mu.Lock()
	names := make([]string, 0, len(d.sites))
	for name := range d.sites {
		names = append(names, name)
	}
	d.mu.Unlock()
	for _, name := range names {
		d.stopRuntime(name)
	}
	d.stopAllPreviews()
	d.stopAllShareTunnels()
	if d.shares != nil {
		d.shares.CloseAll()
	}
	d.mu.Lock()
	yjsRelay := d.yjs
	d.yjs = nil
	d.mu.Unlock()
	if yjsRelay != nil {
		yjsRelay.Close()
	}
}

func (d *Daemon) stopAllPreviews() {
	d.mu.Lock()
	list := make([]*previewInstance, 0, len(d.previews))
	for id, p := range d.previews {
		list = append(list, p)
		delete(d.previews, id)
	}
	d.mu.Unlock()
	for _, p := range list {
		p.stop()
	}
}

func (p *previewInstance) stop() {
	if p.srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = p.srv.Shutdown(ctx)
		cancel()
	}
	if p.tempDir != "" {
		_ = os.RemoveAll(p.tempDir)
	}
}

// stop detiene túnel, supervisor y servidor del sitio.
func (st *site) stop() {
	if st.supCancel != nil {
		st.supCancel()
	}
	st.stopTunnel()
	if st.supDone != nil {
		select {
		case <-st.supDone:
		case <-time.After(2 * time.Second):
		}
	}
	st.mu.Lock()
	srv := st.srv
	st.srv = nil
	st.mu.Unlock()
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		srv.Shutdown(ctx)
		cancel()
	}
}

func (st *site) stopTunnel() {
	st.mu.Lock()
	cancel := st.tunCancel
	st.tunCancel = nil
	st.activeTunnelMode = ""
	srv := st.srv
	st.mu.Unlock()
	if srv != nil {
		srv.SetTrustCloudflareHeaders(false)
	}
	if cancel != nil {
		cancel()
	}
}

// restartServer reinicia el servidor local (mismo puerto, misma release)
// esperando a que el puerto esté escuchando antes de retornar.
func (st *site) restartServer() error {
	st.mu.Lock()
	old := st.srv
	releaseDir := st.releaseDir
	serverCfg := st.serverCfg
	pwHash := st.cfg.PasswordHash
	muStore := st.multiUser
	trustCF := isCloudflareTunnelMode(st.activeTunnelMode)
	addr := fmt.Sprintf("127.0.0.1:%d", st.cfg.Port)
	st.srv = nil
	st.mu.Unlock()

	if old != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = old.Shutdown(ctx)
		cancel()
	}

	srv, err := server.New(server.Options{
		Root:                   releaseDir,
		Addr:                   addr,
		SiteConfig:             serverCfg,
		PasswordHash:           pwHash,
		MultiUser:              muStore,
		TrustCloudflareHeaders: trustCF,
		OnPasswordRehash:       st.onPasswordRehash,
	})
	if err != nil {
		return err
	}
	if err := srv.Listen(); err != nil {
		return err
	}

	st.mu.Lock()
	srv.SetTrustCloudflareHeaders(isCloudflareTunnelMode(st.activeTunnelMode))
	st.srv = srv
	st.mu.Unlock()

	go func() {
		if err := srv.Serve(); err != nil && err != http.ErrServerClosed {
			// El supervisor reintentará vía LocalOK.
		}
	}()
	return nil
}

// setPasswordHash actualiza el hash de protección básica en caliente sin
// reiniciar servidor ni túnel (PV-1 + MS-3 + EX-2).
func (st *site) setPasswordHash(hash string) {
	st.mu.Lock()
	st.cfg.PasswordHash = hash
	st.cfg.PasswordProtected = hash != ""
	srv := st.srv
	st.mu.Unlock()
	if srv != nil {
		srv.SetPasswordHash(hash)
	}
}

// setMultiUser adjunta o actualiza en caliente el almacén multiusuario (PEC-404).
func (st *site) setMultiUser(store *server.MultiUserStore) {
	st.mu.Lock()
	st.multiUser = store
	srv := st.srv
	st.mu.Unlock()
	if srv != nil {
		srv.SetMultiUser(store)
	}
}

// updateRelease aplica una nueva release sin reiniciar el túnel. Si la
// configuración del servidor (cabeceras, SPA, cleanUrls) no cambió, cambia el
// root en caliente sin reiniciar siquiera el servidor HTTP; si cambió, reinicia
// solo el servidor local en el mismo puerto.
func (st *site) updateRelease(releaseDir string, serverCfg server.SiteConfig) (bool, error) {
	st.mu.Lock()
	sameCfg := siteConfigsEqual(st.serverCfg, serverCfg)
	srv := st.srv
	if sameCfg && srv != nil {
		if err := srv.SetRoot(releaseDir); err != nil {
			st.mu.Unlock()
			return false, err
		}
		st.releaseDir = releaseDir
		st.mu.Unlock()
		return false, nil
	}
	st.releaseDir = releaseDir
	st.serverCfg = serverCfg
	st.mu.Unlock()

	if err := st.restartServer(); err != nil {
		return false, err
	}
	return true, nil
}

func siteConfigsEqual(a, b server.SiteConfig) bool {
	if a.SPA != b.SPA || a.CleanURLs != b.CleanURLs || len(a.Headers) != len(b.Headers) {
		return false
	}
	for k, v := range a.Headers {
		if bv, ok := b.Headers[k]; !ok || bv != v {
			return false
		}
	}
	return true
}

// updateSite copia la URL pública nueva al estado (el llamador tiene d.mu).
func (d *Daemon) updateSite(st *site, url string) state.Site {
	updated := d.currentSite(st.cfg.Name)
	updated.PublicURL = url
	st.mu.Lock()
	st.cfg.PublicURL = url
	st.mu.Unlock()
	return updated
}

func (d *Daemon) currentSite(name string) state.Site {
	s, ok := d.st.Get(name)
	if !ok {
		return state.Site{Name: name}
	}
	return s
}

func loadSiteConfig(siteDir string) (server.SiteConfig, error) {
	p := filepath.Join(siteDir, ".prompt2site.json")
	if _, err := os.Stat(p); err != nil {
		if os.IsNotExist(err) {
			return server.SiteConfig{}, nil
		}
		return server.SiteConfig{}, err
	}
	return server.LoadSiteConfig(p)
}

// defaultModes deriva el orden de respaldo según el modo principal.
func defaultModes(mode string) []string {
	switch mode {
	case "named":
		return []string{"named", "pinggy", "ssh"}
	case "pinggy":
		return []string{"pinggy", "tunnl", "ssh"}
	case "tunnl":
		return []string{"tunnl", "pinggy", "ssh"}
	case "ssh":
		return []string{"ssh"}
	default:
		return []string{"quick", "pinggy", "tunnl", "ssh"}
	}
}

func freePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

// Port devuelve el puerto loopback en el que escucha la API del demonio de
// forma segura para acceso concurrente (H0-03 · B4).
func (d *Daemon) Port() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.port
}

// ---- daemon.json ----

func (d *Daemon) daemonFilePath() string {
	return filepath.Join(d.stateDir, "daemon.json")
}

func (d *Daemon) writeDaemonInfo() error {
	info := daemonInfo{PID: d.pid, Port: d.Port(), Token: d.token}
	data, err := json.Marshal(info)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(d.stateDir, "daemon-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	tmp.Chmod(0o600)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	tmp.Close()
	var lastErr error
	for i := 0; i < 8; i++ {
		if err := os.Remove(d.daemonFilePath()); err != nil && !os.IsNotExist(err) {
			lastErr = err
			time.Sleep(100 * time.Millisecond)
			continue
		}
		if err := os.Rename(tmpName, d.daemonFilePath()); err != nil {
			lastErr = err
			time.Sleep(100 * time.Millisecond)
			continue
		}
		return nil
	}
	return lastErr
}

func (d *Daemon) removeDaemonInfo() {
	os.Remove(d.daemonFilePath())
}

func loadDaemonInfo(stateDir string) (*daemonInfo, error) {
	data, err := os.ReadFile(filepath.Join(stateDir, "daemon.json"))
	if err != nil {
		return nil, err
	}
	var info daemonInfo
	if err := json.Unmarshal(data, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

// alive verifica que el demonio registrado responda con el token.
func (info *daemonInfo) alive() bool {
	client := &http.Client{Timeout: 2 * time.Second}
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/health", info.Port), nil)
	if err != nil {
		return false
	}
	req.Header.Set("X-Prompt2site-Token", info.Token)
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func (d *Daemon) logf(format string, args ...any) {
	d.logs.add("", fmt.Sprintf(format, args...))
}
