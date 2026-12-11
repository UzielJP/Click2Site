package tunnel

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
)

// Named expone el puerto con un túnel nombrado de Cloudflare (URL estable,
// requiere cuenta gratuita y dominio en Cloudflare; ver docs/NAMED-TUNNEL.md).
type Named struct {
	// Binary es la ruta de cloudflared ("" = buscar en PATH/cache).
	Binary string
	// Token del túnel (remotely-managed). Se pasa con --token-file y NUNCA
	// aparece en la línea de comandos ni en los logs.
	Token string
	// PublicURL es el hostname configurado en el panel (https://...).
	PublicURL string
	// PrefixArgs/ExtraArgs para tests.
	PrefixArgs []string
	ExtraArgs  []string
	// Client para la verificación de readiness (tests).
	Client *http.Client
}

// Mode implementa Tunnel.
func (n *Named) Mode() string { return "named" }

// Run implementa Tunnel. Flags verificados con --help del binario real
// cloudflared 2026.10.7 (`--token-file`) y la documentación oficial de
// Cloudflare One (run parameters).
func (n *Named) Run(ctx context.Context, localPort int, events chan<- Event) error {
	bin, err := n.binary()
	if err != nil {
		emit(events, Event{Type: EventExit, Err: err})
		return err
	}
	if n.Token == "" {
		err := errors.New("named: falta el token (usá --token-file o --token-stdin)")
		emit(events, Event{Type: EventExit, Err: err})
		return err
	}
	if n.PublicURL == "" {
		err := errors.New("named: falta la URL pública (usá --public-url)")
		emit(events, Event{Type: EventExit, Err: err})
		return err
	}

	tokenFile, err := writeTokenFile(n.Token)
	if err != nil {
		emit(events, Event{Type: EventExit, Err: err})
		return err
	}
	defer os.Remove(tokenFile)

	args := append([]string{}, n.PrefixArgs...)
	args = append(args, "tunnel", "run", "--token-file", tokenFile, "--no-autoupdate")
	args = append(args, n.ExtraArgs...)

	cmd := newTunnelCmd(bin, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("no se pudo lanzar cloudflared: %w", err)
	}
	pid := cmd.Process.Pid

	// Drenar stdout y stderr de inmediato (antes de esperar readiness) usando
	// un buffer acotado de últimas líneas para evitar fugas de memoria y
	// exponer diagnósticos seguros (sin el token) si cloudflared falla.
	var (
		stderrMu    sync.Mutex
		stderrLines []string
	)
	const maxStderrLines = 16
	drainDone := make(chan struct{})
	go func() {
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			sc := bufio.NewScanner(stdout)
			sc.Buffer(make([]byte, 16*1024), 256*1024)
			for sc.Scan() {
			}
		}()
		go func() {
			defer wg.Done()
			sc := bufio.NewScanner(stderrPipe)
			sc.Buffer(make([]byte, 16*1024), 256*1024)
			for sc.Scan() {
				line := strings.TrimSpace(sc.Text())
				if line == "" {
					continue
				}
				if n.Token != "" {
					line = strings.ReplaceAll(line, n.Token, "[OCULTO]")
				}
				stderrMu.Lock()
				if len(stderrLines) >= maxStderrLines {
					stderrLines = append(stderrLines[1:], line)
				} else {
					stderrLines = append(stderrLines, line)
				}
				stderrMu.Unlock()
			}
		}()
		wg.Wait()
		close(drainDone)
	}()

	stopWatch := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			KillTree(cmd.Process)
		case <-stopWatch:
		}
	}()

	// La URL es fija (mapeo hostname -> http://127.0.0.1:PUERTO configurado
	// en el panel): se emite apenas arranca el proceso.
	emit(events, Event{Type: EventURLReady, URL: n.PublicURL, PID: pid})
	if waitURLReady(ctx, n.PublicURL, n.Client) {
		emit(events, Event{Type: EventReady, URL: n.PublicURL, PID: pid})
	}

	waitErr := cmd.Wait()
	close(stopWatch)
	<-drainDone

	if waitErr != nil && ctx.Err() == nil {
		stderrMu.Lock()
		tail := strings.Join(stderrLines, " | ")
		stderrMu.Unlock()
		if tail != "" {
			waitErr = fmt.Errorf("%w (%s)", waitErr, tail)
		}
	}
	emit(events, Event{Type: EventExit, Err: waitErr, PID: pid})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return waitErr
}

func (n *Named) binary() (string, error) {
	if n.Binary != "" {
		return n.Binary, nil
	}
	bin, err := EnsureBinary()
	if err != nil {
		return "", fmt.Errorf("cloudflared no disponible (%v; probá `prompt2site doctor --fix`)", err)
	}
	return bin, nil
}

// writeTokenFile escribe el token en un archivo temporal 0600 (el token
// nunca va en argv ni en logs).
func writeTokenFile(token string) (string, error) {
	f, err := os.CreateTemp("", "prompt2site-token-*.txt")
	if err != nil {
		return "", fmt.Errorf("no se pudo crear el archivo de token: %w", err)
	}
	name := f.Name()
	if err := f.Chmod(0o600); err != nil && runtime.GOOS != "windows" {
		f.Close()
		os.Remove(name)
		return "", fmt.Errorf("no se pudo restringir el archivo de token: %w", err)
	}
	if _, err := f.WriteString(token); err != nil {
		f.Close()
		os.Remove(name)
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(name)
		return "", err
	}
	return name, nil
}
