package tunnel

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// TestLHRURLRegex verifica el patrón contra los formatos reales de localhost.run
// (tanto el histórico *.lhr.life como el actual *.app.lhr.life).
func TestLHRURLRegex(t *testing.T) {
	cases := []struct {
		line string
		want string
	}{
		{
			line: "https://ab12-cd34.lhr.life tunneled with tls termination, https://ab12-cd34.lhr.life",
			want: "https://ab12-cd34.lhr.life",
		},
		{
			line: "246d4573828302.app.lhr.life tunneled with tls termination, https://246d4573828302.app.lhr.life",
			want: "https://246d4573828302.app.lhr.life",
		},
	}
	for _, tc := range cases {
		if got := lhrURLRe.FindString(tc.line); got != tc.want {
			t.Fatalf("FindString(%q) = %q, esperaba %q", tc.line, got, tc.want)
		}
	}
}

// TestSSHURLAndDomainChange: el túnel ssh emite la URL y, cuando
// localhost.run cambia el dominio, emite la URL nueva (reconexión).
func TestSSHURLAndDomainChange(t *testing.T) {
	srv1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("uno"))
	}))
	t.Cleanup(srv1.Close)
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("dos"))
	}))
	t.Cleanup(srv2.Close)

	t.Setenv("PROMPT2SITE_FAKE_CLOUDFLARED", "1")
	t.Setenv("PROMPT2SITE_FAKE_MODE", "ssh")
	t.Setenv("PROMPT2SITE_FAKE_URL", srv1.URL)
	t.Setenv("PROMPT2SITE_FAKE_URL2", srv2.URL)

	s := &SSH{
		Binary:     os.Args[0],
		PrefixArgs: []string{"-test.run=TestFakeCloudflared", "--"},
		Client:     srv1.Client(),
		URLPattern: regexp.MustCompile(`http://127\.0\.0\.1:\d+`),
	}
	events := make(chan Event, 16)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx, 18090, events) }()

	ev := recv(t, events, EventURLReady)
	if ev.URL != srv1.URL {
		t.Fatalf("URL1 = %q", ev.URL)
	}
	recv(t, events, EventReady)
	// El dominio cambia: debe llegar un EventURLReady nuevo con la URL 2.
	ev = recv(t, events, EventURLReady)
	if ev.URL != srv2.URL {
		t.Fatalf("URL2 = %q", ev.URL)
	}
	recv(t, events, EventReady)

	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Run no terminó al cancelar")
	}
}

func TestSSHMissingBinary(t *testing.T) {
	s := &SSH{Binary: "no-existe-ssh-xyz"}
	if err := s.Run(context.Background(), 18091, nil); err == nil || !strings.Contains(err.Error(), "no se pudo lanzar") {
		t.Fatalf("err = %v", err)
	}
}

// TestSSHForwardsIPv4Loopback verifica que ssh reenvíe a 127.0.0.1:<puerto>
// (nunca a "localhost", que en Windows resuelve a [::1] y devuelve HTTP 502).
func TestSSHForwardsIPv4Loopback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	}))
	t.Cleanup(srv.Close)

	argsFile := t.TempDir() + "/ssh-args.txt"
	t.Setenv("PROMPT2SITE_FAKE_CLOUDFLARED", "1")
	t.Setenv("PROMPT2SITE_FAKE_MODE", "ssh")
	t.Setenv("PROMPT2SITE_FAKE_URL", srv.URL)
	t.Setenv("PROMPT2SITE_FAKE_ARGS_FILE", argsFile)

	s := &SSH{
		Binary:     os.Args[0],
		PrefixArgs: []string{"-test.run=TestFakeCloudflared", "--"},
		Client:     srv.Client(),
		URLPattern: regexp.MustCompile(`http://127\.0\.0\.1:\d+`),
	}
	events := make(chan Event, 8)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx, 58332, events) }()

	recv(t, events, EventReady)
	cancel()
	<-done

	raw, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("ReadFile args: %v", err)
	}
	argsStr := string(raw)
	if !strings.Contains(argsStr, "80:127.0.0.1:58332") {
		t.Fatalf("ssh no reenvió a 127.0.0.1: args=\n%s", argsStr)
	}
	if strings.Contains(argsStr, "80:localhost:") {
		t.Fatalf("ssh no debe usar localhost (rompe en Windows IPv6): args=\n%s", argsStr)
	}
	if !strings.Contains(argsStr, "\n-T\n") {
		t.Fatalf("ssh debe pasar -T para modo no interactivo: args=\n%s", argsStr)
	}
}
