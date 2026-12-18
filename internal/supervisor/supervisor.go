// Package supervisor mantiene cada sitio sano: chequeos locales y públicos,
// reinicios con backoff exponencial, respaldo entre modos de túnel y
// detección de suspensión/reanudación por salto de reloj (PLAN.md §7).
package supervisor

import (
	"context"
	"math/rand"
	"sync"
	"time"

	"click2site/internal/tunnel"
)

// Config fija los parámetros del supervisor (valores del PLAN.md, sección 7).
type Config struct {
	CheckInterval       time.Duration // 20 s
	LocalTimeout        time.Duration // 3 s
	PublicTimeout       time.Duration // 8 s
	ServerRestartMax    int           // 3 en la ventana
	ServerRestartWindow time.Duration // 5 min
	PublicFailMax       int           // 3 fallos públicos -> reiniciar túnel
	TunnelReadyWait     time.Duration // 60 s esperando la URL
	BackoffBase         time.Duration // 5 s
	BackoffMax          time.Duration // 5 min
	FallbackAfter       int           // N fallos -> modo siguiente
	ClockJump           time.Duration // salto de reloj = suspensión
}

// DefaultConfig devuelve los valores del plan.
func DefaultConfig() Config {
	return Config{
		CheckInterval:       20 * time.Second,
		LocalTimeout:        3 * time.Second,
		PublicTimeout:       8 * time.Second,
		ServerRestartMax:    3,
		ServerRestartWindow: 5 * time.Minute,
		PublicFailMax:       3,
		TunnelReadyWait:     60 * time.Second,
		BackoffBase:         5 * time.Second,
		BackoffMax:          5 * time.Minute,
		FallbackAfter:       3,
		ClockJump:           time.Minute,
	}
}

// Clock permite inyectar un reloj falso en tests.
type Clock struct {
	Now   func() time.Time
	Sleep func(time.Duration)
}

// Site es un sitio supervisado. Los callbacks los provee el daemon.
type Site struct {
	Name  string
	Port  int
	Modes []string // orden de respaldo, p. ej. ["quick","ssh"]

	LocalOK       func(ctx context.Context, port int) bool
	PublicOK      func(ctx context.Context, url string) bool
	RestartServer func() error
	StartTunnel   func(ctx context.Context, mode string) (<-chan tunnel.Event, error)
	StopTunnel    func()
	OnURL         func(url string) // URL pública nueva (estado + log)
	OnPID         func(pid int)    // PID del proceso del túnel (estado)
	OnRecovered   func()           // marcar última recuperación (estado)
	Log           func(format string, args ...any)

	Clock Clock

	cfg Config

	mu             sync.Mutex
	mode           string
	publicURL      string
	everReady      bool
	healthy        bool
	publicFails    int
	tunnelFails    int
	backoffN       int
	serverRestarts []time.Time
	lastNow        time.Time
	haveLastNow    bool
}

// New prepara el sitio con la config (rellena DefaultConfig donde falte).
func New(name string, port int, modes []string, cfg Config, site *Site) *Site {
	if cfg.CheckInterval <= 0 {
		cfg = DefaultConfig()
	}
	site.cfg = cfg
	site.Name = name
	site.Port = port
	site.Modes = modes
	return site
}

// Mode devuelve el modo actual.
func (s *Site) Mode() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mode
}

// PublicURL devuelve la URL pública actual.
func (s *Site) PublicURL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.publicURL
}

// Healthy devuelve la última salud medida por el supervisor (local + pública)
// sin realizar nuevos sondeos de red.
func (s *Site) Healthy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.healthy
}

// Run supervisa hasta que ctx se cancela.
func (s *Site) Run(ctx context.Context) {
	if len(s.Modes) > 0 {
		s.setMode(s.Modes[0])
		s.startTunnel(ctx, false)
	}
	for {
		s.check(ctx)
		if ctx.Err() != nil {
			return
		}
		// Si todavía no conseguimos URL pública en el arranque, el siguiente
		// reintento ya aplica su propio backoff exponencial (evitamos sumar
		// además una espera innecesaria de CheckInterval de 20 s).
		if s.PublicURL() == "" && s.LocalOK(ctx, s.Port) {
			continue
		}
		if !s.sleep(ctx, s.cfg.CheckInterval) {
			return
		}
	}
}

func (s *Site) check(ctx context.Context) {
	now := s.now()
	if s.haveLastNow && (now.Before(s.lastNow) || now.Sub(s.lastNow) > s.cfg.ClockJump) {
		s.log("suspensión/reanudación detectada (salto de reloj): reiniciando túnel")
		s.startTunnel(ctx, false)
		now = s.now()
	}
	// Actualizar lastNow al finalizar check() para que el tiempo invertido
	// legítimamente en startTunnel/backoff nunca dispare un falso "salto de reloj".
	defer func() {
		s.lastNow = s.now()
		s.haveLastNow = true
	}()

	local := s.LocalOK(ctx, s.Port)
	public := false
	url := s.PublicURL()
	if url != "" {
		public = s.PublicOK(ctx, url)
	}

	switch {
	case local && public:
		s.mu.Lock()
		s.healthy = true
		s.publicFails = 0
		s.tunnelFails = 0
		s.backoffN = 0
		s.pruneServerRestartsLocked(now)
		s.mu.Unlock()
	case !local:
		s.mu.Lock()
		s.healthy = false
		s.mu.Unlock()
		s.handleLocalDown(now)
	case local && !public:
		s.mu.Lock()
		s.healthy = false
		s.mu.Unlock()
		s.handlePublicDown(ctx, url)
	}
}

// handleLocalDown reinicia el servidor con un máximo de reinicios por ventana.
func (s *Site) handleLocalDown(now time.Time) {
	s.mu.Lock()
	s.pruneServerRestartsLocked(now)
	if len(s.serverRestarts) >= s.cfg.ServerRestartMax {
		s.mu.Unlock()
		s.log("servidor caído y límite de reinicios alcanzado (%d en %s)",
			s.cfg.ServerRestartMax, s.cfg.ServerRestartWindow)
		return
	}
	s.serverRestarts = append(s.serverRestarts, now)
	n := len(s.serverRestarts)
	s.mu.Unlock()

	s.log("servidor local caído: reiniciando (%d/%d)", n, s.cfg.ServerRestartMax)
	if err := s.RestartServer(); err != nil {
		s.log("error reiniciando el servidor: %v", err)
	}
	if s.OnRecovered != nil {
		s.OnRecovered()
	}
}

func (s *Site) handlePublicDown(ctx context.Context, url string) {
	if url == "" {
		// El túnel nunca llegó a dar URL: reintentar.
		s.log("túnel sin URL pública: reintentando")
		s.startTunnel(ctx, true)
		return
	}
	s.mu.Lock()
	s.publicFails++
	n := s.publicFails
	max := s.cfg.PublicFailMax
	s.mu.Unlock()
	s.log("la URL pública no responde (%d/%d)", n, max)
	if n >= max {
		s.mu.Lock()
		s.publicFails = 0
		s.mu.Unlock()
		s.startTunnel(ctx, true)
	}
}

// startTunnel detiene el túnel actual, arranca el modo vigente y espera a
// que la URL pública responda (hasta TunnelReadyWait).
func (s *Site) startTunnel(ctx context.Context, withBackoff bool) {
	mode := s.Mode()
	if mode == "" {
		return
	}
	if withBackoff {
		d := s.backoffDelay()
		s.log("esperando %s antes de reintentar el túnel (backoff)", d.Round(time.Millisecond))
		if !s.sleep(ctx, d) {
			return
		}
	}
	if s.StopTunnel != nil {
		s.StopTunnel()
	}
	s.mu.Lock()
	s.healthy = false
	s.mu.Unlock()
	events, err := s.StartTunnel(ctx, mode)
	if err != nil {
		s.log("no se pudo arrancar el túnel %s: %v", mode, err)
		s.tunnelFailed(ctx, true)
		return
	}
	deadline := s.now().Add(s.cfg.TunnelReadyWait)
	var pendingURL string
	var lastProbeCheck time.Time
	for s.now().Before(deadline) {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-events:
			if !ok {
				if s.StopTunnel != nil {
					s.StopTunnel()
				}
				s.tunnelFailed(ctx, true)
				return
			}
			if ev.PID > 0 && s.OnPID != nil {
				s.OnPID(ev.PID)
			}
			switch ev.Type {
			case tunnel.EventURLReady, tunnel.EventReady:
				pendingURL = ev.URL
				lastProbeCheck = s.now()
				if s.PublicOK(ctx, ev.URL) {
					s.markTunnelReady(mode, ev.URL)
					return
				}
			case tunnel.EventExit:
				if s.StopTunnel != nil {
					s.StopTunnel()
				}
				s.tunnelFailed(ctx, true)
				return
			}
			continue
		default:
			if pendingURL != "" && s.now().Sub(lastProbeCheck) >= 2*time.Second {
				lastProbeCheck = s.now()
				if s.PublicOK(ctx, pendingURL) {
					s.markTunnelReady(mode, pendingURL)
					return
				}
			}
		}
		if !s.sleep(ctx, 500*time.Millisecond) {
			return
		}
	}
	if s.StopTunnel != nil {
		s.StopTunnel()
	}
	s.log("el túnel %s no respondió en %s", mode, s.cfg.TunnelReadyWait)
	s.tunnelFailed(ctx, false)
}

func (s *Site) markTunnelReady(mode, url string) {
	s.setURL(url)
	s.mu.Lock()
	s.everReady = true
	s.healthy = s.LocalOK(context.Background(), s.Port)
	s.publicFails = 0
	s.tunnelFails = 0
	s.backoffN = 0
	s.mu.Unlock()
	if s.OnURL != nil {
		s.OnURL(url)
	}
	s.log("túnel %s listo: %s", mode, url)
}

// tunnelFailed cuenta fallos y rota al modo de respaldo cuando corresponde.
// Si explicitExit es true durante el arranque inicial (el modo todavía nunca
// estuvo sano y agotó sus reintentos internos, ej. quick quic+http2) y existe
// un modo de respaldo configurado, rota de inmediato sin hacer esperar 3×60 s.
func (s *Site) tunnelFailed(ctx context.Context, explicitExit bool) {
	s.mu.Lock()
	s.tunnelFails++
	n := s.tunnelFails
	after := s.cfg.FallbackAfter
	everReady := s.everReady
	s.mu.Unlock()
	s.log("el túnel %s falló (%d/%d)", s.Mode(), n, after)

	next := s.nextMode(s.Mode())
	fastFallback := explicitExit && !everReady && next != ""
	if !fastFallback && n < after {
		s.mu.Lock()
		s.backoffN++
		s.mu.Unlock()
		return
	}
	if next == "" {
		s.mu.Lock()
		s.backoffN++
		s.mu.Unlock()
		return
	}
	s.mu.Lock()
	s.tunnelFails = 0
	s.backoffN = 0
	s.mu.Unlock()
	s.log("cambiando al modo de respaldo: %s", next)
	s.setMode(next)
	s.startTunnel(ctx, !fastFallback)
}

// backoffDelay: 5 s * 2^n, tope 5 min, con jitter de ±20 %.
func (s *Site) backoffDelay() time.Duration {
	s.mu.Lock()
	n := s.backoffN
	s.mu.Unlock()
	d := s.cfg.BackoffBase * time.Duration(1<<uint(n))
	if d > s.cfg.BackoffMax {
		d = s.cfg.BackoffMax
	}
	jitter := time.Duration(rand.Int63n(int64(d)/5*2+1)) - d/5
	return d + jitter
}

func (s *Site) nextMode(mode string) string {
	for i, m := range s.Modes {
		if m == mode && i+1 < len(s.Modes) {
			return s.Modes[i+1]
		}
	}
	return ""
}

func (s *Site) setMode(mode string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mode = mode
}

func (s *Site) setURL(url string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.publicURL = url
}

func (s *Site) pruneServerRestartsLocked(now time.Time) {
	cut := now.Add(-s.cfg.ServerRestartWindow)
	out := s.serverRestarts[:0]
	for _, t := range s.serverRestarts {
		if t.After(cut) {
			out = append(out, t)
		}
	}
	s.serverRestarts = out
}

func (s *Site) now() time.Time {
	if s.Clock.Now != nil {
		return s.Clock.Now()
	}
	return time.Now()
}

// sleep duerme d (o usa el reloj falso) y devuelve false si ctx se canceló.
func (s *Site) sleep(ctx context.Context, d time.Duration) bool {
	if s.Clock.Sleep != nil {
		s.Clock.Sleep(d)
		return ctx.Err() == nil
	}
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

func (s *Site) log(format string, args ...any) {
	if s.Log != nil {
		s.Log(format, args...)
	}
}
