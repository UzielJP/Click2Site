package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"click2site/internal/daemon"
	"click2site/internal/state"
	"click2site/internal/tunnel"
)

// daemonInfo replica el contenido de <estado>/daemon.json.
type daemonInfo struct {
	PID   int    `json:"pid"`
	Port  int    `json:"port"`
	Token string `json:"token"`
}

// daemonClient habla con la API local del demonio.
type daemonClient struct {
	base  string
	token string
	http  *http.Client
}

func newDaemonClient(info *daemonInfo) *daemonClient {
	return &daemonClient{
		base:  fmt.Sprintf("http://127.0.0.1:%d", info.Port),
		token: info.Token,
		http:  &http.Client{Timeout: 30 * time.Second},
	}
}

// do ejecuta una llamada a la API y decodifica resp. En error HTTP, err
// lleva el mensaje del demonio.
func (c *daemonClient) do(method, path string, req, resp any) (int, error) {
	var body io.Reader
	if req != nil {
		data, err := json.Marshal(req)
		if err != nil {
			return 0, err
		}
		body = bytes.NewReader(data)
	}
	hr, err := http.NewRequest(method, c.base+path, body)
	if err != nil {
		return 0, err
	}
	hr.Header.Set("X-Fischglas-Token", c.token)
	hr.Header.Set("X-Click2Site-Token", c.token)
	hr.Header.Set("X-Prompt2site-Token", c.token)
	if req != nil {
		hr.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(hr)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return 0, err
	}
	if res.StatusCode >= 300 {
		return res.StatusCode, fmt.Errorf("demonio: %s", errMsg(data))
	}
	if resp != nil && len(data) > 0 {
		if err := json.Unmarshal(data, resp); err != nil {
			return res.StatusCode, err
		}
	}
	return res.StatusCode, nil
}

func errMsg(data []byte) string {
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(data, &e) == nil && e.Error != "" {
		return e.Error
	}
	return strings.TrimSpace(string(data))
}

func loadDaemonInfo() (*daemonInfo, error) {
	dir, err := state.Dir()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, "daemon.json"))
	if err != nil {
		return nil, err
	}
	var info daemonInfo
	if err := json.Unmarshal(data, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

func (info *daemonInfo) alive() bool {
	client := newDaemonClient(info)
	client.http.Timeout = 2 * time.Second
	var out map[string]any
	status, err := client.do(http.MethodGet, "/health", nil, &out)
	return err == nil && status == http.StatusOK
}

// compatible comprueba que el demonio en ejecución exponga /version con el
// APIVersion esperado (detecta demonios viejos sin /version o incompatibles).
func (info *daemonInfo) compatible() bool {
	client := newDaemonClient(info)
	client.http.Timeout = 2 * time.Second
	var ver struct {
		APIVersion int `json:"apiVersion"`
	}
	status, err := client.do(http.MethodGet, "/version", nil, &ver)
	return err == nil && status == http.StatusOK && ver.APIVersion == daemon.APIVersion
}

// stopOutdatedDaemon detiene un demonio previo incompatible (por ejemplo una
// versión anterior sin /version) para poder arrancar la versión actual sin
// bloquear la actualización.
func stopOutdatedDaemon(info *daemonInfo) {
	if info == nil {
		return
	}
	client := newDaemonClient(info)
	client.http.Timeout = 2 * time.Second
	_, _ = client.do(http.MethodPost, "/shutdown", nil, nil)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !info.alive() {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if info.alive() && info.PID > 0 && info.PID != os.Getpid() {
		if p, err := os.FindProcess(info.PID); err == nil {
			tunnel.KillTree(p)
			_ = p.Kill()
		}
		time.Sleep(300 * time.Millisecond)
	}
	if dir, err := state.Dir(); err == nil {
		_ = os.Remove(filepath.Join(dir, "daemon.json"))
	}
}

// ensureDaemon devuelve un cliente al demonio; si no hay uno vivo (o el que
// corre es de una versión antigua incompatible), lo reemplaza/lanza despegado
// y espera a que responda.
func (c *ctx) ensureDaemon() (*daemonClient, error) {
	if info, err := loadDaemonInfo(); err == nil {
		if info.alive() {
			if info.compatible() {
				return newDaemonClient(info), nil
			}
			// Demonio de versión antigua (p. ej. sin /version): reemplazarlo limpiamente.
			stopOutdatedDaemon(info)
		} else if dir, dErr := state.Dir(); dErr == nil {
			// Limpiar daemon.json huérfano para no confundir la espera del nuevo proceso.
			_ = os.Remove(filepath.Join(dir, "daemon.json"))
		}
	}
	exe, err := resolveDaemonBinary()
	if err != nil {
		return nil, err
	}
	stderrLog := ""
	if dir, dErr := state.Dir(); dErr == nil {
		_ = state.Ensure(dir)
		stderrLog = filepath.Join(dir, "daemon-stderr.log")
	}
	if err := startDetachedWithLog(exe, stderrLog, "daemon"); err != nil {
		return nil, fmt.Errorf("no se pudo lanzar el demonio: %w", err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		info, err := loadDaemonInfo()
		if err == nil && info.alive() && info.compatible() {
			return newDaemonClient(info), nil
		}
		if time.Now().After(deadline) {
			detail := readLastLogLine(stderrLog)
			if detail != "" {
				return nil, fmt.Errorf("el demonio no arrancó (%s)", detail)
			}
			return nil, fmt.Errorf("el demonio no arrancó (probá `click2site daemon` en una terminal)")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func readLastLogLine(path string) string {
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) == 0 {
		return ""
	}
	return strings.TrimSpace(lines[len(lines)-1])
}

// resolveDaemonBinary devuelve el ejecutable con el que se debe lanzar el
// demonio. Si el usuario o agente invocó `go run ./cmd/prompt2site`, el binario
// vive en un directorio temporal `go-build*` que Go elimina al salir: en ese
// caso lo copiamos a <stateDir>/bin/ para que el demonio persista en disco.
func resolveDaemonBinary() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	base := filepath.Base(exe)
	if strings.HasSuffix(base, ".test") || strings.HasSuffix(base, ".test.exe") {
		return exe, nil
	}
	if strings.Contains(exe, "go-build") {
		if dir, err := state.Dir(); err == nil {
			binDir := filepath.Join(dir, "bin")
			if os.MkdirAll(binDir, 0o755) == nil {
				dstName := "click2site"
				if strings.HasSuffix(strings.ToLower(base), ".exe") {
					dstName = "click2site.exe"
				}
				dst := filepath.Join(binDir, dstName)
				if copyFileExec(exe, dst) == nil {
					return dst, nil
				}
			}
		}
	}
	return exe, nil
}

func copyFileExec(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}
