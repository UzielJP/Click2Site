package tunnel

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"regexp"
	"strings"
	"sync"
)

// lhrURLRe captura la URL de localhost.run. Formato real de la salida de ssh:
//
//	246d4573828302.app.lhr.life tunneled with tls termination, https://246d4573828302.app.lhr.life
//	https://xxxx-xxxx.lhr.life tunneled with tls termination
//
// (https://localhost.run/docs/)
var lhrURLRe = regexp.MustCompile(`https://[a-z0-9-]+(?:\.[a-z0-9-]+)*\.lhr\.life`)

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
//	ssh -R 80:localhost:PUERTO nokey@localhost.run
func (s *SSH) Run(ctx context.Context, localPort int, events chan<- Event) error {
	bin, err := s.sshBinary()
	if err != nil {
		emit(events, Event{Type: EventExit, Err: err})
		return err
	}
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

	cmd := newTunnelCmd(bin, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		emit(events, Event{Type: EventExit, Err: err})
		return err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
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
	var readyWG sync.WaitGroup
	urlRe := s.URLPattern
	if urlRe == nil {
		urlRe = lhrURLRe
	}
	lastURL := ""
	scannerDone := make(chan struct{})
	go func() {
		defer close(scannerDone)
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 16*1024), 256*1024)
		for scanner.Scan() {
			line := scanner.Text()
			m := urlRe.FindString(line)
			if m == "" || m == lastURL {
				continue
			}
			// localhost.run cambia el dominio: un dominio nuevo cuenta como
			// reconexión (EventURLReady nuevo; el supervisor actualiza el
			// estado y `status` muestra la URL nueva).
			lastURL = m
			emit(events, Event{Type: EventURLReady, URL: m, PID: pid})
			readyWG.Add(1)
			go func(targetURL string) {
				defer readyWG.Done()
				if waitURLReady(readyCtx, targetURL, s.Client) {
					emit(events, Event{Type: EventReady, URL: targetURL, PID: pid})
				}
			}(m)
		}
	}()

	waitErr := cmd.Wait()
	close(stopWatch)
	cancelReady()
	<-scannerDone
	readyWG.Wait()

	if lastURL == "" {
		errText := strings.TrimSpace(stderr.String())
		if len(errText) > 500 {
			errText = errText[len(errText)-500:]
		}
		if ctx.Err() != nil {
			emit(events, Event{Type: EventExit, Err: ctx.Err(), PID: pid})
			return ctx.Err()
		}
		var outErr error
		if errText == "" {
			outErr = fmt.Errorf("ssh terminó sin URL de localhost.run: %v", waitErr)
		} else {
			outErr = fmt.Errorf("ssh terminó sin URL de localhost.run: %v (stderr: %s)", waitErr, errText)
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

func (s *SSH) sshBinary() (string, error) {
	if s.Binary != "" {
		return s.Binary, nil
	}
	p, err := exec.LookPath("ssh")
	if err != nil {
		return "", errors.New("ssh no encontrado en el PATH (el respaldo localhost.run no está disponible)")
	}
	return p, nil
}
