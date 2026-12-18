package tunnel

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// quickURLRe captura la URL de un Quick Tunnel (PLAN.md, sección 3).
var quickURLRe = regexp.MustCompile(`https://[a-z0-9-]+\.trycloudflare\.com`)

const (
	defaultQuickReadyTimeout = 22 * time.Second
	defaultQuickURLTimeout   = 18 * time.Second
)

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
	// reintento automático en http2 si la red bloquea QUIC (UDP 7844) o si
	// el subdominio asignado queda sin resolver/responder.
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
	// ReadyTimeout limita cuánto tiempo espera cada intento de cloudflared a
	// que su URL *.trycloudflare.com resuelva y responda (por defecto 16 s).
	ReadyTimeout time.Duration
}

// Mode implementa Tunnel.
func (q *Quick) Mode() string { return "quick" }

// Run implementa Tunnel. Flags verificados con --help del binario real
// (cloudflared 2026.12.2) y con la documentación oficial:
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
	ready, err := q.runOnce(ctx, bin, localPort, events, proto)
	if err != nil && ctx.Err() == nil && !ready && q.Protocol == "" {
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
		// La red puede bloquear QUIC, sufrir 429 o haber recibido un registro
		// DNS colgado en trycloudflare.com; reintentamos con http2 y un borde nuevo.
		ready, err = q.runOnce(ctx, bin, localPort, events, "http2")
	}
	if !ready {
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

func (q *Quick) readyTimeout() time.Duration {
	if q.ReadyTimeout > 0 {
		return q.ReadyTimeout
	}
	return defaultQuickReadyTimeout
}

// runOnce lanza cloudflared con un protocolo y reporta URL y readiness.
// Si cloudflared imprime una URL *.trycloudflare.com pero nunca logra resolver
// ni responder dentro de ReadyTimeout, corta este intento para permitir
// reintentar con http2 o pasar al modo de respaldo dentro del plazo de 60 s.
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

	attemptCtx, cancelAttempt := context.WithCancel(ctx)
	defer cancelAttempt()

	// Al cancelarse el contexto (o abortarse el intento), se mata el árbol
	// completo de procesos (Windows incluido).
	stopWatch := make(chan struct{})
	go func() {
		select {
		case <-attemptCtx.Done():
			KillTree(cmd.Process)
		case <-stopWatch:
		}
	}()

	readyTimeout := q.readyTimeout()
	urlTimeout := readyTimeout
	if urlTimeout < defaultQuickURLTimeout && q.ReadyTimeout <= 0 {
		urlTimeout = defaultQuickURLTimeout
	}

	var (
		mu         sync.Mutex
		urlSeen    bool
		seenURL    string
		readyOK    bool
		readyErr   error
		stderr     strings.Builder
		registered = make(chan struct{})
		regOnce    sync.Once
		urlFoundCh = make(chan struct{})
		readyWG    sync.WaitGroup
	)

	// Si cloudflared queda colgado antes siquiera de emitir una URL, abortamos este intento.
	go func() {
		select {
		case <-urlFoundCh:
			return
		case <-attemptCtx.Done():
			return
		case <-time.After(urlTimeout):
			mu.Lock()
			if !urlSeen && readyErr == nil {
				readyErr = fmt.Errorf("cloudflared (%s) no devolvió URL en %s", proto, urlTimeout)
			}
			mu.Unlock()
			cancelAttempt()
		}
	}()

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
			if strings.Contains(line, "Registered tunnel connection") {
				regOnce.Do(func() { close(registered) })
			}
			mu.Lock()
			alreadySeen := urlSeen
			mu.Unlock()
			if m := urlRe.FindString(line); m != "" && !alreadySeen {
				mu.Lock()
				urlSeen = true
				seenURL = m
				mu.Unlock()
				close(urlFoundCh)

				isRealQuick := isTryCloudflareURL(m)
				if !isRealQuick {
					emit(events, Event{Type: EventURLReady, URL: m, PID: pid})
				}

				readyWG.Add(1)
				go func(targetURL string, deferURLReady bool) {
					defer readyWG.Done()
					overallDeadline := time.Now().Add(readyTimeout)
					if deferURLReady {
						// Esperar registro del túnel y propagación en el DNS autoritativo de
						// trycloudflare.com antes de tocar el resolver del SO para evitar
						// envenenar el caché negativo NXDOMAIN (SOA TTL = 60 s en Windows).
						if err := waitTryCloudflareAuthoritativeDNS(attemptCtx, targetURL, registered, readyTimeout); err != nil {
							if ctx.Err() == nil {
								mu.Lock()
								readyErr = fmt.Errorf("cloudflared (%s) creó %s pero %v", proto, targetURL, err)
								mu.Unlock()
								cancelAttempt()
							}
							return
						}
						emit(events, Event{Type: EventURLReady, URL: targetURL, PID: pid})
					}

					httpBudget := time.Until(overallDeadline)
					if deferURLReady && httpBudget < 6*time.Second {
						httpBudget = 6 * time.Second
					}
					if httpBudget <= 0 {
						httpBudget = readyTimeout
					}
					ok, lastErr := waitURLReadyFor(attemptCtx, targetURL, q.Client, httpBudget)
					if ok {
						mu.Lock()
						readyOK = true
						mu.Unlock()
						emit(events, Event{Type: EventReady, URL: targetURL, PID: pid})
						return
					}
					if ctx.Err() == nil {
						detail := "sin respuesta HTTP"
						if lastErr != nil {
							detail = lastErr.Error()
						}
						mu.Lock()
						readyErr = fmt.Errorf("cloudflared (%s) creó %s pero no respondió en %s (%s)", proto, targetURL, readyTimeout, detail)
						mu.Unlock()
						cancelAttempt()
					}
				}(m, isRealQuick)
			} else if !alreadySeen {
				mu.Lock()
				if stderr.Len() < 4096 {
					if stderr.Len() > 0 {
						stderr.WriteByte('\n')
					}
					stderr.WriteString(line)
				}
				mu.Unlock()
			}
		}
	}()

	waitErr := cmd.Wait()
	close(stopWatch)
	cancelAttempt()
	<-scannerDone
	readyWG.Wait()

	mu.Lock()
	gotURL := urlSeen
	gotReady := readyOK
	probeErr := readyErr
	errText := strings.TrimSpace(stderr.String())
	_ = seenURL
	mu.Unlock()

	if !gotReady {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if probeErr != nil {
			return false, probeErr
		}
		if len(errText) > 500 {
			errText = errText[len(errText)-500:]
		}
		if !gotURL {
			if errText == "" {
				return false, fmt.Errorf("cloudflared (%s) terminó sin URL pública: %v", proto, waitErr)
			}
			return false, fmt.Errorf("cloudflared (%s) terminó sin URL pública: %v (stderr: %s)", proto, waitErr, errText)
		}
		return false, fmt.Errorf("cloudflared (%s) terminó antes de que la URL respondiera: %v", proto, waitErr)
	}
	emit(events, Event{Type: EventExit, Err: waitErr, PID: pid})
	if ctx.Err() != nil {
		return true, ctx.Err()
	}
	return true, waitErr
}

func isTryCloudflareURL(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	return strings.HasSuffix(strings.ToLower(u.Hostname()), ".trycloudflare.com")
}

// waitTryCloudflareAuthoritativeDNS consulta directamente un servidor DNS
// autoritativo de trycloudflare.com (sin pasar por Dnscache de Windows ni 8.8.8.8)
// para evitar que una consulta prematura envenene el caché negativo NXDOMAIN
// durante 60 s completos. Si la red bloquea UDP/53 directo hacia afuera, vuelve
// al sondeo HTTP normal tras una breve espera.
func waitTryCloudflareAuthoritativeDNS(ctx context.Context, rawURL string, registered <-chan struct{}, timeout time.Duration) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return err
	}
	host := strings.ToLower(u.Hostname())
	deadline := time.Now().Add(timeout)

	// Esperar registro de conexión en el borde de Cloudflare (máx. 3 s).
	select {
	case <-registered:
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(3 * time.Second):
	}
	// Breve margen para que Cloudflare propague el registro recién creado.
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(1500 * time.Millisecond):
	}

	nsIP, nsErr := resolveAuthoritativeNSIP(ctx, "trycloudflare.com")
	if nsErr != nil || nsIP == "" {
		// Si no podemos ubicar el NS autoritativo, dejamos que waitURLReadyFor sondee por HTTP.
		return nil
	}
	authResolver := &net.Resolver{
		PreferGo: true,
		Dial: func(dctx context.Context, network, address string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(dctx, "udp", net.JoinHostPort(nsIP, "53"))
		},
	}

	for {
		qctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		addrs, lerr := authResolver.LookupHost(qctx, host)
		cancel()
		if lerr == nil && len(addrs) > 0 {
			return nil
		}
		var dnsErr *net.DNSError
		if lerr != nil && (!errors.As(lerr, &dnsErr) || !dnsErr.IsNotFound) {
			// Error de red/firewall en UDP 53 directo (no es NXDOMAIN): ceder al sondeo HTTP normal.
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("DNS de %s no propagó en %s (NXDOMAIN en servidor autoritativo de trycloudflare.com)", host, timeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(1500 * time.Millisecond):
		}
	}
}

func resolveAuthoritativeNSIP(ctx context.Context, zone string) (string, error) {
	qctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	nss, err := net.DefaultResolver.LookupNS(qctx, zone)
	if err != nil || len(nss) == 0 {
		return "", err
	}
	nsHost := strings.TrimSuffix(nss[0].Host, ".")
	ips, err := net.DefaultResolver.LookupIPAddr(qctx, nsHost)
	if err != nil || len(ips) == 0 {
		return "", err
	}
	// Preferir IPv4 si hay disponible para evitar problemas en redes sin ruta IPv6 a puerto 53.
	for _, ip := range ips {
		if v4 := ip.IP.To4(); v4 != nil {
			return v4.String(), nil
		}
	}
	return ips[0].IP.String(), nil
}

// waitURLReady espera a que la URL pública resuelva y responda (hasta 60 s;
// Cloudflare avisa que la URL puede tardar en ser alcanzable).
func waitURLReady(ctx context.Context, targetURL string, client *http.Client) bool {
	ok, _ := waitURLReadyFor(ctx, targetURL, client, 60*time.Second)
	return ok
}

func waitURLReadyFor(ctx context.Context, targetURL string, client *http.Client, timeout time.Duration) (bool, error) {
	if client == nil {
		client = &http.Client{Timeout: 6 * time.Second}
	}
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
		if err != nil {
			return false, err
		}
		resp, err := client.Do(req)
		if err == nil {
			io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
			resp.Body.Close()
			if resp.StatusCode < 500 {
				return true, nil
			}
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
		} else {
			lastErr = err
		}
		if time.Now().After(deadline) {
			return false, lastErr
		}
		wait := 1500 * time.Millisecond
		if rem := time.Until(deadline); rem < wait && rem > 0 {
			wait = rem
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(wait):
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
