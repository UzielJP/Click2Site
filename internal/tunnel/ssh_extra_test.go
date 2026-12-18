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

func TestPinggyAndTunnlBuildArgsAndRegex(t *testing.T) {
	p := &Pinggy{}
	if p.Mode() != "pinggy" {
		t.Fatalf("Mode=%q", p.Mode())
	}
	pArgs := strings.Join(p.BuildArgs(54321), " ")
	if !strings.Contains(pArgs, "-p 443") || !strings.Contains(pArgs, "-R 0:127.0.0.1:54321") || !strings.Contains(pArgs, "free@a.pinggy.io") {
		t.Fatalf("Pinggy args inesperados: %s", pArgs)
	}

	tu := &Tunnl{}
	if tu.Mode() != "tunnl" {
		t.Fatalf("Mode=%q", tu.Mode())
	}
	tArgs := strings.Join(tu.BuildArgs(54321), " ")
	if !strings.Contains(tArgs, "-R 80:127.0.0.1:54321") || !strings.Contains(tArgs, "proxy.tunnl.gg") {
		t.Fatalf("Tunnl args inesperados: %s", tArgs)
	}
	tuStable := &Tunnl{IdentityFile: "/tmp/suiso-tunnl-id"}
	tsArgs := strings.Join(tuStable.BuildArgs(54321), " ")
	if !strings.Contains(tsArgs, "stable@proxy.tunnl.gg") || !strings.Contains(tsArgs, "-i /tmp/suiso-tunnl-id") {
		t.Fatalf("Tunnl stable args inesperados: %s", tsArgs)
	}

	// Validar regex con secuencias ANSI de terminal.
	pinggyLine := "\x1b[32mhttps://yqycl-98-162-69-48.a.free.pinggy.link\x1b[0m"
	cleanP := ansiEscapeRe.ReplaceAllString(pinggyLine, "")
	if got := pinggyURLRe.FindString(cleanP); got != "https://yqycl-98-162-69-48.a.free.pinggy.link" {
		t.Fatalf("pinggyURLRe=%q", got)
	}
	tunnlLine := "\x1b[1mURL: https://happy-tiger-a1b2c3d4.tunnl.gg\x1b[0m"
	cleanT := ansiEscapeRe.ReplaceAllString(tunnlLine, "")
	if got := tunnlURLRe.FindString(cleanT); got != "https://happy-tiger-a1b2c3d4.tunnl.gg" {
		t.Fatalf("tunnlURLRe=%q", got)
	}
}

func TestHelperSSHEmitURL(t *testing.T) {
	urlOut := os.Getenv("TEST_SSH_EMIT_URL")
	if urlOut == "" {
		return
	}
	_, _ = os.Stdout.WriteString("\x1b[36mTunnel ready: " + urlOut + "\x1b[0m\n")
	time.Sleep(2 * time.Second)
}

func TestPinggyAndTunnlRunWithHelperProcess(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	t.Setenv("TEST_SSH_EMIT_URL", ts.URL)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	events := make(chan Event, 8)
	done := make(chan error, 1)
	go func() {
		done <- runSSHTunnel(ctx, sshTunnelSpec{
			providerName: "pinggy.io",
			binary:       exe,
			args:         []string{"-test.run=TestHelperSSHEmitURL"},
			urlPattern:   tsURLPattern(),
			client:       ts.Client(),
		}, events)
	}()

	sawURL := false
	sawReady := false
	for !sawReady {
		select {
		case ev := <-events:
			if ev.Type == EventURLReady && ev.URL == ts.URL {
				sawURL = true
			}
			if ev.Type == EventReady && ev.URL == ts.URL {
				sawReady = true
				cancel()
			}
		case <-ctx.Done():
			t.Fatalf("timeout esperando EventReady (sawURL=%v)", sawURL)
		}
	}
	<-done
}

func tsURLPattern() *regexp.Regexp {
	return regexp.MustCompile(`http://127\.0\.0\.1:[0-9]+`)
}
