package tunnel

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

// quickURLRe captura la URL de un Quick Tunnel (PLAN.md, sección 3).
var quickURLRe = regexp.MustCompile(`https://[a-z0-9-]+\.trycloudflare\.com`)

// isCloudflareRateLimit detecta cuando Cloudflare rechaza temporalmente la
// creación de un Quick Tunnel con HTTP 429 (demasiadas solicitudes recientes).
func isCloudflareRateLimit(err error) bool {
	if err == nil {
		return false
	}
	low := strings.ToLower(err.Error())
	return strings.Contains(low, "status 429") ||
		strings.Contains(low, "too many requests") ||
		strings.Contains(low, "tunnelstore request failed")
}

// Quick expone el puerto con un Quick Tunnel de Cloudflare. La URL es
// temporal y Cloudflare lo ofrece solo para pruebas y desarrollo.
type Quick struct {
	// Binary es la ruta de cloudflared ("" = buscar en PATH/cache).
	Binary string
	// Protocol fuerza el protocolo ("quic" o "http2"); "" = QUIC con
	// reintento automático en http2 si la red bloquea QUIC (UDP 7844).
	Protocol string
	// PrefixArgs van antes del subcomando; ExtraArgs después (tests).
	PrefixArgs []string
	ExtraArgs  []string
	// Client se usa para la verificación de readiness (tests).
	Client *http.Client
	// URLPattern reemplaza el patrón de URL pública (tests).
	URLPattern *regexp.Regexp
	// RateLimitDelay controla la pausa antes de reintentar tras un HTTP 429 (por defecto 3 s).
	RateLimitDelay time.Duration
}

// Mode implementa Tunnel.
func (q *Quick) Mode() string { return "quick" }

// Run implementa Tunnel. Flags verificados con --help del binario real
// (cloudflared 2026.10.7) y con la documentación oficial:
// https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/configure-tunnels/tunnel-run-parameters/
func (q *Quick) Run(ctx context.Context, localPort int, events chan<- Event) error {
	bin, err := q.binary()
	if err != nil {
		emit(events, Event{Type: EventExit, Err: err})
		return err
	}
	proto := q.Protocol
	if proto == "" {
		proto = "quic"
	}
	urlSeen, err := q.runOnce(ctx, bin, localPort, events, proto)
	if err != nil && ctx.Err() == nil && !urlSeen && q.Protocol == "" {
		if isCloudflareRateLimit(err) {
			// Cloudflare devolvió 429: esperar brevemente antes de reintentar para no
			// agravar el límite de solicitudes en lugar de reintentar al instante.
			delay := q.RateLimitDelay
			if delay <= 0 {
				delay = 3 * time.Second
			}
			select {
			case <-ctx.Done():
				emit(events, Event{Type: EventExit, Err: ctx.Err()})
				return ctx.Err()
			case <-time.After(delay):
			}
		}
		// La red puede bloquear QUIC o haber sufrido un límite temporal; reintentamos con http2.
		urlSeen, err = q.runOnce(ctx, bin, localPort, events, "http2")
	}
	if !urlSeen {
		emit(events, Event{Type: EventExit, Err: err})
	}
	return err
}

func (q *Quick) binary() (string, error) {
	if q.Binary != "" {
		return q.Binary, nil
	}
	bin, err := EnsureBinary()
	if err != nil {
		return "", fmt.Errorf("cloudflared no disponible (%v; probá `click2site doctor --fix`)", err)
	}
	return bin, nil
}

// runOnce lanza cloudflared con un protocolo y reporta URL y readiness.
func (q *Quick) runOnce(ctx context.Context, bin string, localPort int, events chan<- Event, proto string) (bool, error) {
	args := append([]string{}, q.PrefixArgs...)
	args = append(args,
		"tunnel",
		"--url", fmt.Sprintf("http://127.0.0.1:%d", localPort),
		"--protocol", proto,
		"--no-autoupdate",
	)
	args = append(args, q.ExtraArgs...)

	cmd := newTunnelCmd(bin, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return false, err
	}
	// cloudflared emite sus logs (incluida la URL *.trycloudflare.com) por stderr.
	// Unificamos stderr en el mismo pipe de stdout para escanear ambos en vivo.
	cmd.Stderr = cmd.Stdout

	if err := cmd.Start(); err != nil {
		return false, fmt.Errorf("no se pudo lanzar cloudflared: %w", err)
	}
	pid := cmd.Process.Pid

	// Al cancelarse el contexto, se mata el árbol completo de procesos
	// (Windows incluido).
	stopWatch := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			KillTree(cmd.Process)
		case <-stopWatch:
		}
	}()

	readyCtx, cancelReady := context.WithCancel(ctx)
	var readyWG sync.WaitGroup
	urlSeen := false
	var stderr strings.Builder
	urlRe := q.URLPattern
	if urlRe == nil {
		urlRe = quickURLRe
	}
	scannerDone := make(chan struct{})
	go func() {
		defer close(scannerDone)
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 16*1024), 256*1024)
		for scanner.Scan() {
			line := scanner.Text()
			if m := urlRe.FindString(line); m != "" && !urlSeen {
				urlSeen = true
				emit(events, Event{Type: EventURLReady, URL: m, PID: pid})
				readyWG.Add(1)
				go func(targetURL string) {
					defer readyWG.Done()
					if waitURLReady(readyCtx, targetURL, q.Client) {
						emit(events, Event{Type: EventReady, URL: targetURL, PID: pid})
					}
				}(m)
			} else if !urlSeen {
				if stderr.Len() < 4096 {
					if stderr.Len() > 0 {
						stderr.WriteByte('\n')
					}
					stderr.WriteString(line)
				}
			}
		}
	}()

	waitErr := cmd.Wait()
	close(stopWatch)
	cancelReady()
	<-scannerDone
	readyWG.Wait()

	if !urlSeen {
		errText := strings.TrimSpace(stderr.String())
		if len(errText) > 500 {
			errText = errText[len(errText)-500:]
		}
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if errText == "" {
			return false, fmt.Errorf("cloudflared (%s) terminó sin URL pública: %v", proto, waitErr)
		}
		return false, fmt.Errorf("cloudflared (%s) terminó sin URL pública: %v (stderr: %s)", proto, waitErr, errText)
	}
	emit(events, Event{Type: EventExit, Err: waitErr, PID: pid})
	if ctx.Err() != nil {
		return urlSeen, ctx.Err()
	}
	return urlSeen, waitErr
}

// waitURLReady espera a que la URL pública resuelva y responda (hasta 60 s;
// Cloudflare avisa que la URL puede tardar en ser alcanzable).
func waitURLReady(ctx context.Context, url string, client *http.Client) bool {
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	deadline := time.Now().Add(60 * time.Second)
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return false
		}
		if resp, err := client.Do(req); err == nil {
			io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
			resp.Body.Close()
			if resp.StatusCode < 500 {
				return true
			}
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(2 * time.Second):
		}
		if time.Now().After(deadline) {
			return false
		}
	}
}

// emit envía el evento esperando a lo sumo un segundo (no bloquea para
// siempre si el supervisor está ocupado).
func emit(ch chan<- Event, ev Event) {
	if ch == nil {
		return
	}
	select {
	case ch <- ev:
	case <-time.After(time.Second):
	}
}
