package supervisor

import (
	"context"
	"sync"
	"testing"
	"time"

	"click2site/internal/tunnel"
)

// fakeClock: el Sleep del supervisor avanza el tiempo falso y se sincroniza
// en dos fases (avisa que durmió y espera a que el test lo libere), para
// poder avanzar el supervisor ciclo a ciclo de forma determinista.
type fakeClock struct {
	mu      sync.Mutex
	t       time.Time
	sleeps  []time.Duration
	ch      chan time.Duration
	unblock chan struct{}
}

func newFakeClock() *fakeClock {
	return &fakeClock{
		t:       time.Unix(1_700_000_000, 0),
		ch:      make(chan time.Duration),
		unblock: make(chan struct{}, 1),
	}
}

func (f *fakeClock) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.t
}

func (f *fakeClock) Sleep(d time.Duration) {
	f.mu.Lock()
	f.t = f.t.Add(d)
	f.sleeps = append(f.sleeps, d)
	f.mu.Unlock()
	f.ch <- d
	<-f.unblock
}

// blockUntilSleep espera a que el supervisor duerma y devuelve la duración.
func (f *fakeClock) blockUntilSleep() time.Duration {
	return <-f.ch
}

// release deja correr al supervisor hasta su próximo Sleep.
func (f *fakeClock) release() { f.unblock <- struct{}{} }

// step ejecuta un ciclo completo: libera y espera a que vuelva a dormir.
func (f *fakeClock) step() {
	f.release()
	f.blockUntilSleep()
}

func (f *fakeClock) jump(d time.Duration) {
	f.mu.Lock()
	f.t = f.t.Add(d)
	f.mu.Unlock()
}

func (f *fakeClock) lastSleeps() []time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]time.Duration, len(f.sleeps))
	copy(out, f.sleeps)
	return out
}

// drainUntil libera al supervisor repetidamente hasta que cond sea cierta.
func drainUntil(fc *fakeClock, cond func() bool) {
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		select {
		case <-fc.ch:
			fc.unblock <- struct{}{}
		case <-time.After(5 * time.Millisecond):
			if time.Now().After(deadline) {
				return
			}
		}
	}
}

// testCfg: valores chicos para que los tests corran rápido.
func testCfg() Config {
	cfg := DefaultConfig()
	cfg.CheckInterval = time.Second
	cfg.TunnelReadyWait = 500 * time.Millisecond
	cfg.BackoffBase = 5 * time.Millisecond
	cfg.ClockJump = time.Minute
	return cfg
}

// harness concentra los callbacks y contadores de un sitio de prueba.
type harness struct {
	mu       sync.Mutex
	starts   int
	modes    []string
	restarts int
	urls     []string
	localOK  bool
	publicOK bool
	emitURL  bool
}

func (h *harness) tunnelCh() <-chan tunnel.Event {
	ch := make(chan tunnel.Event, 4)
	if h.emitURL {
		ch <- tunnel.Event{Type: tunnel.EventURLReady, URL: "http://public.test"}
	}
	return ch
}

func newSite(h *harness, fc *fakeClock, modes []string) *Site {
	cfg := testCfg()
	return New("demo", 8080, modes, cfg, &Site{
		Clock: Clock{Now: fc.Now, Sleep: fc.Sleep},
		LocalOK: func(ctx context.Context, port int) bool {
			h.mu.Lock()
			defer h.mu.Unlock()
			return h.localOK
		},
		PublicOK: func(ctx context.Context, url string) bool {
			h.mu.Lock()
			defer h.mu.Unlock()
			return h.publicOK
		},
		RestartServer: func() error {
			h.mu.Lock()
			h.restarts++
			h.mu.Unlock()
			return nil
		},
		StartTunnel: func(ctx context.Context, mode string) (<-chan tunnel.Event, error) {
			h.mu.Lock()
			h.starts++
			h.modes = append(h.modes, mode)
			h.mu.Unlock()
			return h.tunnelCh(), nil
		},
		StopTunnel: func() {},
		OnURL: func(url string) {
			h.mu.Lock()
			h.urls = append(h.urls, url)
			h.mu.Unlock()
		},
	})
}

func TestLocalDownRestartsServer(t *testing.T) {
	h := &harness{localOK: false, publicOK: true, emitURL: true}
	fc := newFakeClock()
	site := newSite(h, fc, []string{"quick"})
	ctx, cancel := context.WithCancel(context.Background())
	go site.Run(ctx)
	defer cancel()

	// El primer chequeo ya corrió antes de que el supervisor durmiera.
	fc.blockUntilSleep()
	if h.restarts != 1 {
		t.Fatalf("primer chequeo: restarts = %d, esperaba 1", h.restarts)
	}
	// Segundo y tercer chequeo: reinicia (hasta el máximo de 3).
	for i := 2; i <= 3; i++ {
		fc.step()
		if h.restarts != i {
			t.Fatalf("ciclo %d: restarts = %d, esperaba %d", i, h.restarts, i)
		}
	}
	// Cuarto chequeo: límite alcanzado, no reinicia.
	fc.step()
	if h.restarts != 3 {
		t.Fatalf("restarts = %d, esperaba 3 (límite)", h.restarts)
	}
	// Pasada la ventana (salto de 6 min), vuelve a permitir un reinicio.
	fc.jump(6 * time.Minute)
	fc.step()
	if h.restarts != 4 {
		t.Fatalf("tras la ventana: restarts = %d, esperaba 4", h.restarts)
	}
}

func TestPublicFailRestartsTunnel(t *testing.T) {
	h := &harness{localOK: true, publicOK: true, emitURL: true}
	fc := newFakeClock()
	site := newSite(h, fc, []string{"quick"})
	ctx, cancel := context.WithCancel(context.Background())
	go site.Run(ctx)
	defer cancel()

	// El túnel queda listo en el arranque inicial.
	drainUntil(fc, func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return len(h.urls) == 1
	})
	// Ahora la URL pública cae.
	h.mu.Lock()
	h.publicOK = false
	h.mu.Unlock()
	before := h.starts
	// 3 fallos públicos -> reinicio del túnel.
	drainUntil(fc, func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.starts > before
	})
	if site.PublicURL() == "" {
		t.Fatal("la URL pública se perdió")
	}
}

func TestFallbackToNextMode(t *testing.T) {
	h := &harness{localOK: true, publicOK: false, emitURL: false}
	fc := newFakeClock()
	site := newSite(h, fc, []string{"quick", "ssh"})
	ctx, cancel := context.WithCancel(context.Background())
	go site.Run(ctx)
	defer cancel()

	// quick falla 3 veces (nunca emite URL) y rota a ssh.
	drainUntil(fc, func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		for _, m := range h.modes {
			if m == "ssh" {
				return true
			}
		}
		return false
	})
	if site.Mode() != "ssh" {
		t.Fatalf("mode = %s, esperaba ssh", site.Mode())
	}
}

func TestBackoffSequence(t *testing.T) {
	h := &harness{localOK: true, publicOK: false, emitURL: false}
	fc := newFakeClock()
	site := newSite(h, fc, []string{"quick"})
	ctx, cancel := context.WithCancel(context.Background())
	go site.Run(ctx)
	defer cancel()

	// Esperamos varios fallos: el backoff debe crecer 5ms*2^n (con jitter).
	drainUntil(fc, func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.starts >= 4
	})
	var backoffs []time.Duration
	for _, d := range fc.lastSleeps() {
		if d >= 3*time.Millisecond && d <= 400*time.Millisecond {
			backoffs = append(backoffs, d)
		}
	}
	if len(backoffs) < 3 {
		t.Fatalf("backoffs = %v, esperaba al menos 3", backoffs)
	}
	for i := 1; i < len(backoffs); i++ {
		if backoffs[i] <= backoffs[i-1] {
			t.Fatalf("backoff no creciente: %v", backoffs)
		}
	}
}

func TestClockJumpRestartsTunnel(t *testing.T) {
	h := &harness{localOK: true, publicOK: true, emitURL: true}
	fc := newFakeClock()
	site := newSite(h, fc, []string{"quick"})
	ctx, cancel := context.WithCancel(context.Background())
	go site.Run(ctx)
	defer cancel()

	drainUntil(fc, func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return len(h.urls) == 1
	})
	before := h.starts
	// Nos sincronizamos a un límite de sleep y luego simulamos la suspensión.
	fc.blockUntilSleep()
	fc.jump(10 * time.Minute)
	fc.step()
	if h.starts != before+1 {
		t.Fatalf("starts = %d, esperaba %d (reinicio por suspensión)", h.starts, before+1)
	}
}

func TestURLUpdate(t *testing.T) {
	h := &harness{localOK: true, publicOK: true, emitURL: true}
	fc := newFakeClock()
	site := newSite(h, fc, []string{"quick"})
	ctx, cancel := context.WithCancel(context.Background())
	go site.Run(ctx)
	defer cancel()

	drainUntil(fc, func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return len(h.urls) == 1
	})
	if h.urls[0] != "http://public.test" {
		t.Fatalf("urls = %v", h.urls)
	}
	if site.PublicURL() != "http://public.test" {
		t.Fatalf("PublicURL = %s", site.PublicURL())
	}
}

// TestSupervisorInitialExplicitExitFallbacksImmediately verifica que si el modo
// inicial (quick) agota sus reintentos internos y emite EventExit sin haber
// respondido nunca, el supervisor no contamina PublicURL ni desperdicia 3×60 s:
// rota de inmediato a ssh y publica la URL sana.
func TestSupervisorInitialExplicitExitFallbacksImmediately(t *testing.T) {
	fc := newFakeClock()
	var mu sync.Mutex
	var modes []string
	var urls []string
	var logs []string

	cfg := testCfg()
	cfg.FallbackAfter = 3
	site := New("demo", 8080, []string{"quick", "ssh"}, cfg, &Site{
		Clock:   Clock{Now: fc.Now, Sleep: fc.Sleep},
		LocalOK: func(ctx context.Context, port int) bool { return true },
		PublicOK: func(ctx context.Context, url string) bool {
			return url == "https://ok.app.lhr.life"
		},
		RestartServer: func() error { return nil },
		StartTunnel: func(ctx context.Context, mode string) (<-chan tunnel.Event, error) {
			mu.Lock()
			modes = append(modes, mode)
			mu.Unlock()
			ch := make(chan tunnel.Event, 4)
			if mode == "quick" {
				ch <- tunnel.Event{Type: tunnel.EventURLReady, URL: "https://broken.trycloudflare.com"}
				ch <- tunnel.Event{Type: tunnel.EventExit}
			} else {
				ch <- tunnel.Event{Type: tunnel.EventURLReady, URL: "https://ok.app.lhr.life"}
			}
			return ch, nil
		},
		StopTunnel: func() {},
		OnURL: func(url string) {
			mu.Lock()
			urls = append(urls, url)
			mu.Unlock()
		},
		Log: func(format string, args ...any) {
			mu.Lock()
			logs = append(logs, format)
			mu.Unlock()
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	go site.Run(ctx)
	defer cancel()

	drainUntil(fc, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(urls) > 0
	})

	mu.Lock()
	defer mu.Unlock()
	if len(urls) != 1 || urls[0] != "https://ok.app.lhr.life" {
		t.Fatalf("urls = %v, esperaba [https://ok.app.lhr.life]", urls)
	}
	if len(modes) != 2 || modes[0] != "quick" || modes[1] != "ssh" {
		t.Fatalf("debió rotar directo quick -> ssh sin 3 reintentos fallidos: modes=%v", modes)
	}
	if site.Mode() != "ssh" {
		t.Fatalf("Mode() = %q, esperaba ssh", site.Mode())
	}
}

// TestSupervisorLongStartTunnelNoFalseClockJump verifica que el tiempo pasado
// dentro de startTunnel (> ClockJump) no dispare un falso aviso de suspensión.
func TestSupervisorLongStartTunnelNoFalseClockJump(t *testing.T) {
	fc := newFakeClock()
	var mu sync.Mutex
	clockJumps := 0
	starts := 0

	cfg := testCfg()
	cfg.ClockJump = 60 * time.Second
	cfg.TunnelReadyWait = 65 * time.Second
	cfg.CheckInterval = 20 * time.Second
	cfg.BackoffBase = 5 * time.Second

	site := New("demo", 8080, []string{"quick"}, cfg, &Site{
		Clock:   Clock{Now: fc.Now, Sleep: fc.Sleep},
		LocalOK: func(ctx context.Context, port int) bool { return true },
		PublicOK: func(ctx context.Context, url string) bool {
			return url == "https://ready.test"
		},
		RestartServer: func() error { return nil },
		StartTunnel: func(ctx context.Context, mode string) (<-chan tunnel.Event, error) {
			mu.Lock()
			starts++
			n := starts
			mu.Unlock()
			ch := make(chan tunnel.Event, 2)
			if n == 2 {
				ch <- tunnel.Event{Type: tunnel.EventURLReady, URL: "https://ready.test"}
			}
			return ch, nil
		},
		StopTunnel: func() {},
		Log: func(format string, args ...any) {
			if format == "suspensión/reanudación detectada (salto de reloj): reiniciando túnel" {
				mu.Lock()
				clockJumps++
				mu.Unlock()
			}
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	go site.Run(ctx)
	defer cancel()

	drainUntil(fc, func() bool {
		return site.PublicURL() == "https://ready.test" && site.Healthy()
	})
	// Avanzar un ciclo más de CheckInterval tras quedar sano.
	fc.step()

	mu.Lock()
	defer mu.Unlock()
	if clockJumps != 0 {
		t.Fatalf("disparó %d falso(s) salto(s) de reloj tras un startTunnel largo", clockJumps)
	}
}
