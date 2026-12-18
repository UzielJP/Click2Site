package tunnel

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// TestQuickURLRegex verifica el patrón contra la salida real de cloudflared.
func TestQuickURLRegex(t *testing.T) {
	line := "Your quick Tunnel has been created! Visit it at (it may take some time to be reachable): https://fancy-words-123.trycloudflare.com"
	got := quickURLRe.FindString(line)
	if got != "https://fancy-words-123.trycloudflare.com" {
		t.Fatalf("FindString = %q", got)
	}
}

// TestFakeCloudflared es el cloudflared/ssh simulado: imprime una URL y
// queda vivo hasta que lo maten. Se ejecuta como proceso hijo de los tests.
func TestFakeCloudflared(t *testing.T) {
	if os.Getenv("PROMPT2SITE_FAKE_CLOUDFLARED") != "1" {
		t.Skip("helper de tests")
	}
	// Canal lateral para que los tests inspeccionen los argumentos del hijo.
	if f := os.Getenv("PROMPT2SITE_FAKE_ARGS_FILE"); f != "" {
		os.WriteFile(f, []byte(strings.Join(os.Args, "\n")), 0o644)
	}
	protocol := ""
	for i, a := range os.Args {
		if a == "--protocol" && i+1 < len(os.Args) {
			protocol = os.Args[i+1]
		}
	}
	switch os.Getenv("PROMPT2SITE_FAKE_MODE") {
	case "exit-on-quic":
		if protocol == "quic" {
			os.Exit(1)
		}
	case "exit-always":
		os.Exit(1)
	case "stuck-on-quic":
		if protocol == "quic" {
			fmt.Printf("Your quick Tunnel has been created! Visit it at: %s\n", os.Getenv("PROMPT2SITE_FAKE_BAD_URL"))
			time.Sleep(time.Hour)
		}
	case "stuck-always":
		fmt.Printf("Your quick Tunnel has been created! Visit it at: %s\n", os.Getenv("PROMPT2SITE_FAKE_BAD_URL"))
		time.Sleep(time.Hour)
	case "named":
		time.Sleep(time.Hour) // el named no imprime URL (es fija)
	case "ssh":
		fmt.Println(os.Getenv("PROMPT2SITE_FAKE_URL"))
		if u2 := os.Getenv("PROMPT2SITE_FAKE_URL2"); u2 != "" {
			time.Sleep(300 * time.Millisecond)
			fmt.Println(u2)
		}
		time.Sleep(time.Hour)
	}
	fmt.Printf("Your quick Tunnel has been created! Visit it at: %s\n", os.Getenv("PROMPT2SITE_FAKE_URL"))
	time.Sleep(time.Hour)
}

// newFakeQuick arma un Quick que usa el proceso helper con el modo dado y
// una URL que apunta a un servidor local (para el chequeo de readiness).
func newFakeQuick(t *testing.T, mode string) (*Quick, *httptest.Server, chan Event) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("PROMPT2SITE_FAKE_CLOUDFLARED", "1")
	t.Setenv("PROMPT2SITE_FAKE_MODE", mode)
	t.Setenv("PROMPT2SITE_FAKE_URL", srv.URL)
	return &Quick{
		Binary:     os.Args[0],
		PrefixArgs: []string{"-test.run=TestFakeCloudflared"},
		Client:     srv.Client(),
		URLPattern: regexp.MustCompile(`http://127\.0\.0\.1:\d+`),
	}, srv, make(chan Event, 16)
}

// recv espera un evento de un tipo dado.
func recv(t *testing.T, ch chan Event, typ EventType) Event {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case ev := <-ch:
			if ev.Type == typ {
				return ev
			}
		case <-deadline:
			t.Fatalf("timeout esperando evento %v", typ)
		}
	}
}

func TestQuickURLAndReady(t *testing.T) {
	q, srv, events := newFakeQuick(t, "")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- q.Run(ctx, 18080, events) }()

	ev := recv(t, events, EventURLReady)
	if ev.URL != srv.URL {
		t.Fatalf("URL = %q, esperaba %q", ev.URL, srv.URL)
	}
	ev = recv(t, events, EventReady)
	if ev.URL != srv.URL {
		t.Fatalf("Ready URL = %q", ev.URL)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil && err != context.Canceled {
			t.Fatalf("Run = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run no terminó al cancelar el contexto")
	}
}

func TestQuickFallbackToHTTP2(t *testing.T) {
	// El falso falla en QUIC (red bloqueada) y anda en http2.
	q, srv, events := newFakeQuick(t, "exit-on-quic")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- q.Run(ctx, 18081, events) }()

	ev := recv(t, events, EventReady)
	if ev.URL != srv.URL {
		t.Fatalf("Ready URL = %q", ev.URL)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Run no terminó al cancelar el contexto")
	}
}

func TestQuickExitWithoutURL(t *testing.T) {
	q, _, events := newFakeQuick(t, "exit-always")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	err := q.Run(ctx, 18082, events)
	if err == nil || !strings.Contains(err.Error(), "sin URL pública") {
		t.Fatalf("err = %v, esperaba error de URL", err)
	}
	// Debe emitir EventExit inmediatamente para que el supervisor no quede colgado 60 s.
	select {
	case ev := <-events:
		if ev.Type != EventExit || ev.Err == nil {
			t.Fatalf("evento inesperado: %+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Quick.Run falló sin emitir EventExit en el canal de eventos")
	}
}

func TestIsCloudflareRateLimit(t *testing.T) {
	if !isCloudflareRateLimit(fmt.Errorf("quick tunnel provisioning failed with status 429: [10000] Tunnelstore request failed")) {
		t.Fatal("debió detectar HTTP 429 de Cloudflare")
	}
	if isCloudflareRateLimit(fmt.Errorf("connection refused")) {
		t.Fatal("no debió marcar connection refused como 429")
	}
}

func TestQuickMissingBinary(t *testing.T) {
	// Un binario que no existe: error claro.
	q := &Quick{Binary: "no-existe-xyz"}
	ctx := context.Background()
	err := q.Run(ctx, 18083, nil)
	if err == nil || !strings.Contains(err.Error(), "no se pudo lanzar") {
		t.Fatalf("err = %v", err)
	}
}

// TestQuickStuckUnreachableAbortsAndRetriesHTTP2 verifica que si cloudflared
// imprime una URL que queda colgada (ej. HTTP 530 / DNS roto) y no sale solo,
// Quick corta el intento al vencer ReadyTimeout y reintenta con http2.
func TestQuickStuckUnreachableAbortsAndRetriesHTTP2(t *testing.T) {
	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(530)
	}))
	t.Cleanup(badSrv.Close)
	t.Setenv("PROMPT2SITE_FAKE_BAD_URL", badSrv.URL)

	q, goodSrv, events := newFakeQuick(t, "stuck-on-quic")
	q.ReadyTimeout = 350 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- q.Run(ctx, 18084, events) }()

	ev := recv(t, events, EventReady)
	if ev.URL != goodSrv.URL {
		t.Fatalf("Ready URL = %q, esperaba %q", ev.URL, goodSrv.URL)
	}
	cancel()
	<-done
}

// TestQuickBothStuckEmitsEventExit verifica que si tanto quic como http2
// quedan sin responder, Quick aborta ambos y emite EventExit con error claro
// para que el supervisor pueda rotar a SSH dentro de los 60 s.
func TestQuickBothStuckEmitsEventExit(t *testing.T) {
	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(530)
	}))
	t.Cleanup(badSrv.Close)
	t.Setenv("PROMPT2SITE_FAKE_BAD_URL", badSrv.URL)

	q, _, events := newFakeQuick(t, "stuck-always")
	q.ReadyTimeout = 350 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := q.Run(ctx, 18085, events)
	if err == nil || !strings.Contains(err.Error(), "HTTP 530") {
		t.Fatalf("err = %v, esperaba detalle HTTP 530", err)
	}
	ev := recv(t, events, EventExit)
	if ev.Err == nil {
		t.Fatalf("esperaba EventExit con error, obtuve %+v", ev)
	}
}
