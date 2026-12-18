package tunnel

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"regexp"
	"strings"
	"sync"
)

// ansiEscapeRe limpia códigos de color/terminal antes de buscar URLs en salida SSH.
var ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`)

// lhrURLRe captura la URL de localhost.run. Formato real de la salida de ssh:
//
//	246d4573828302.app.lhr.life tunneled with tls termination, https://246d4573828302.app.lhr.life
//	https://xxxx-xxxx.lhr.life tunneled with tls termination
//
// (https://localhost.run/docs/)
var lhrURLRe = regexp.MustCompile(`https://[a-z0-9-]+(?:\.[a-z0-9-]+)*\.lhr\.life`)

type sshTunnelSpec struct {
	providerName string
	binary       string
	args         []string
	urlPattern   *regexp.Regexp
	client       *http.Client
}

func runSSHTunnel(ctx context.Context, spec sshTunnelSpec, events chan<- Event) error {
	bin, err := resolveSSHBinary(spec.binary, spec.providerName)
	if err != nil {
		emit(events, Event{Type: EventExit, Err: err})
		return err
	}

	cmd := newTunnelCmd(bin, spec.args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		emit(events, Event{Type: EventExit, Err: err})
		return err
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		emit(events, Event{Type: EventExit, Err: err})
		return err
	}
	if err := cmd.Start(); err != nil {
		startErr := fmt.Errorf("no se pudo lanzar ssh: %w", err)
		emit(events, Event{Type: EventExit, Err: startErr})
		return startErr
	}
	pid := cmd.Process.Pid

	stopWatch := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			KillTree(cmd.Process)
		case <-stopWatch:
		}
	}()

	readyCtx, cancelReady := context.WithCancel(ctx)
	var (
		readyWG  sync.WaitGroup
		urlMu    sync.Mutex
		lastURL  string
		stderrMu sync.Mutex
		stderr   strings.Builder
	)

	handleLine := func(raw string, isStderr bool) {
		if isStderr {
			stderrMu.Lock()
			if stderr.Len() < 4096 {
				if stderr.Len() > 0 {
					stderr.WriteByte('\n')
				}
				stderr.WriteString(raw)
			}
			stderrMu.Unlock()
		}
		clean := ansiEscapeRe.ReplaceAllString(raw, "")
		m := spec.urlPattern.FindString(clean)
		if m == "" {
			return
		}
		urlMu.Lock()
		if m == lastURL {
			urlMu.Unlock()
			return
		}
		lastURL = m
		urlMu.Unlock()

		emit(events, Event{Type: EventURLReady, URL: m, PID: pid})
		readyWG.Add(1)
		go func(targetURL string) {
			defer readyWG.Done()
			if waitURLReady(readyCtx, targetURL, spec.client) {
				emit(events, Event{Type: EventReady, URL: targetURL, PID: pid})
			}
		}(m)
	}

	var scanWG sync.WaitGroup
	scanWG.Add(2)
	go func() {
		defer scanWG.Done()
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 16*1024), 256*1024)
		for sc.Scan() {
			handleLine(sc.Text(), false)
		}
	}()
	go func() {
		defer scanWG.Done()
		sc := bufio.NewScanner(stderrPipe)
		sc.Buffer(make([]byte, 16*1024), 256*1024)
		for sc.Scan() {
			handleLine(sc.Text(), true)
		}
	}()

	waitErr := cmd.Wait()
	close(stopWatch)
	cancelReady()
	scanWG.Wait()
	readyWG.Wait()

	urlMu.Lock()
	gotURL := lastURL
	urlMu.Unlock()

	if gotURL == "" {
		stderrMu.Lock()
		errText := strings.TrimSpace(stderr.String())
		stderrMu.Unlock()
		if len(errText) > 500 {
			errText = errText[len(errText)-500:]
		}
		if ctx.Err() != nil {
			emit(events, Event{Type: EventExit, Err: ctx.Err(), PID: pid})
			return ctx.Err()
		}
		var outErr error
		if errText == "" {
			outErr = fmt.Errorf("ssh terminó sin URL de %s: %v", spec.providerName, waitErr)
		} else {
			outErr = fmt.Errorf("ssh terminó sin URL de %s: %v (stderr: %s)", spec.providerName, waitErr, errText)
		}
		emit(events, Event{Type: EventExit, Err: outErr, PID: pid})
		return outErr
	}
	emit(events, Event{Type: EventExit, Err: waitErr, PID: pid})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return waitErr
}

func resolveSSHBinary(override, providerName string) (string, error) {
	if override != "" {
		return override, nil
	}
	p, err := exec.LookPath("ssh")
	if err != nil {
		return "", fmt.Errorf("ssh no encontrado en el PATH (el respaldo %s no está disponible)", providerName)
	}
	return p, nil
}

// SSH expone el puerto vía localhost.run usando el cliente ssh del sistema.
// Es solo respaldo: el dominio cambia tras unas horas (PLAN.md, sección 3).
type SSH struct {
	Binary     string // "" = buscar ssh en el PATH
	PrefixArgs []string
	ExtraArgs  []string
	Client     *http.Client
	URLPattern *regexp.Regexp // tests
}

// Mode implementa Tunnel.
func (s *SSH) Mode() string { return "ssh" }

// Run implementa Tunnel. Comando documentado por localhost.run:
//
//	ssh -R 80:127.0.0.1:PUERTO nokey@localhost.run
func (s *SSH) Run(ctx context.Context, localPort int, events chan<- Event) error {
	args := append([]string{}, s.PrefixArgs...)
	args = append(args,
		"-T",
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=15",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "StrictHostKeyChecking=accept-new",
		"-o", "ServerAliveInterval=30",
		"-R", fmt.Sprintf("80:127.0.0.1:%d", localPort),
		"nokey@localhost.run",
	)
	args = append(args, s.ExtraArgs...)

	urlRe := s.URLPattern
	if urlRe == nil {
		urlRe = lhrURLRe
	}
	return runSSHTunnel(ctx, sshTunnelSpec{
		providerName: "localhost.run",
		binary:       s.Binary,
		args:         args,
		urlPattern:   urlRe,
		client:       s.Client,
	}, events)
}
