// Package bridge conecta la futura app de escritorio (ui/) con el motor
// prompt2site exclusivamente mediante CLI (--json) y la API HTTP local del
// demonio en 127.0.0.1, sin importar ningún paquete de internal/.
package bridge

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Client invoca el binario del motor (--json) y la API local del demonio.
type Client struct {
	EngineBinary string
	StateDir     string
	HTTPClient   *http.Client
}

// DaemonInfo describe el archivo daemon.json generado por el motor.
type DaemonInfo struct {
	PID   int    `json:"pid"`
	Port  int    `json:"port"`
	Token string `json:"token"`
}

// RunCLI ejecuta un subcomando del motor con --json y devuelve stdout crudo.
func (c *Client) RunCLI(ctx context.Context, args ...string) ([]byte, int, error) {
	return c.RunCLIWithStdin(ctx, "", args...)
}

// cliEnv construye el entorno para el motor preservando SUISO_DIR y propagando
// SUISO_BUNDLED_PACKS_DIR cuando existe packs/ junto al ejecutable de la UI.
func (c *Client) cliEnv() []string {
	var extra []string
	if c.StateDir != "" {
		extra = append(extra, "SUISO_DIR="+c.StateDir, "FISCHGLAS_DIR="+c.StateDir, "CLICK2SITE_DIR="+c.StateDir, "PROMPT2SITE_DIR="+c.StateDir)
	}
	if strings.TrimSpace(os.Getenv("SUISO_BUNDLED_PACKS_DIR")) == "" {
		if exe, err := os.Executable(); err == nil && exe != "" {
			cand := filepath.Join(filepath.Dir(exe), "packs")
			if fi, serr := os.Stat(cand); serr == nil && fi.IsDir() {
				extra = append(extra, "SUISO_BUNDLED_PACKS_DIR="+cand)
			}
		}
	}
	if len(extra) == 0 {
		return nil
	}
	return append(os.Environ(), extra...)
}

// RunCLIWithStdin ejecuta un subcomando del motor entregando datos sensibles
// únicamente por stdin (nunca por argumentos, R4).
func (c *Client) RunCLIWithStdin(ctx context.Context, stdin string, args ...string) ([]byte, int, error) {
	bin := c.resolveBinary()
	fullArgs := append([]string{"--json"}, args...)
	cmd := exec.CommandContext(ctx, bin, fullArgs...)
	hideWindow(cmd)
	if env := c.cliEnv(); len(env) > 0 {
		cmd.Env = env
	}
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	exitCode := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			exitCode = ee.ExitCode()
		} else {
			return nil, 1, fmt.Errorf("bridge: ejecutando %s: %w", bin, err)
		}
	}
	if exitCode != 0 && stdout.Len() == 0 && stderr.Len() > 0 {
		return nil, exitCode, fmt.Errorf("bridge: %s", strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), exitCode, nil
}

// RunCLIStream ejecuta un comando con --json-stream y entrega cada línea NDJSON.
func (c *Client) RunCLIStream(ctx context.Context, onEvent func(json.RawMessage), args ...string) (int, error) {
	return c.RunCLIStreamWithStdin(ctx, "", onEvent, args...)
}

// RunCLIStreamWithStdin ejecuta un comando con --json-stream entregando datos sensibles solo por stdin.
func (c *Client) RunCLIStreamWithStdin(ctx context.Context, stdin string, onEvent func(json.RawMessage), args ...string) (int, error) {
	bin := c.resolveBinary()
	cmd := exec.CommandContext(ctx, bin, args...)
	hideWindow(cmd)
	if env := c.cliEnv(); len(env) > 0 {
		cmd.Env = env
	}
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return 1, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return 1, err
	}
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line != "" && onEvent != nil {
			onEvent(json.RawMessage(line))
		}
	}
	err = cmd.Wait()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), nil
		}
		return 1, err
	}
	return 0, nil
}

// StableEnginePath devuelve la ruta estable donde la app instala el motor para
// que el arranque automático no se rompa al actualizar la app (AP-1).
func (c *Client) StableEnginePath() (string, error) {
	dir := c.StateDir
	if dir == "" {
		var err error
		dir, err = defaultStateDir()
		if err != nil {
			return "", err
		}
	}
	name := "click2site"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(dir, "bin", name), nil
}

// InstallStableEngine copia el binario del motor a la ruta estable si no existe
// o difiere en tamaño, sin tocar sitios ni configuraciones (AP-1).
func (c *Client) InstallStableEngine(sourceBinary string) (string, error) {
	dst, err := c.StableEnginePath()
	if err != nil {
		return "", err
	}
	if sourceBinary == "" {
		return dst, nil
	}
	srcAbs, _ := filepath.Abs(sourceBinary)
	dstAbs, _ := filepath.Abs(dst)
	if strings.EqualFold(srcAbs, dstAbs) {
		return dst, nil
	}
	srcInfo, err := os.Stat(sourceBinary)
	if err != nil {
		return "", err
	}
	if dstInfo, err := os.Stat(dst); err == nil && dstInfo.Size() == srcInfo.Size() {
		if sameFileSHA256(sourceBinary, dst) {
			return dst, nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	in, err := os.Open(sourceBinary)
	if err != nil {
		return "", err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(tmp)
		return "", err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if runtime.GOOS == "windows" {
		_ = os.Remove(dst)
	}
	if err := os.Rename(tmp, dst); err != nil {
		return "", err
	}
	return dst, nil
}

func sameFileSHA256(a, b string) bool {
	ha, err := fileSHA256(a)
	if err != nil {
		return false
	}
	hb, err := fileSHA256(b)
	if err != nil {
		return false
	}
	return bytes.Equal(ha, hb)
}

func fileSHA256(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

// EngineVersionInfo resume la comprobación de compatibilidad con el demonio (AP-1).
type EngineVersionInfo struct {
	OK            bool   `json:"ok"`
	EngineBinary  string `json:"engineBinary"`
	DaemonRunning bool   `json:"daemonRunning"`
	Version       string `json:"version,omitempty"`
	APIVersion    int    `json:"apiVersion,omitempty"`
	SchemaVersion int    `json:"schemaVersion,omitempty"`
	Error         string `json:"error,omitempty"`
}

const ExpectedAPIVersion = 1

// StateDirPath devuelve el directorio de estado efectivo de prompt2site.
func (c *Client) StateDirPath() (string, error) {
	if c.StateDir != "" {
		return c.StateDir, nil
	}
	return defaultStateDir()
}

// CheckAndEnsureDaemon comprueba la versión del motor, inicia o actualiza el
// demonio si falta o es de una versión antigua incompatible y explica cualquier
// incompatibilidad de API (AP-1).
func (c *Client) CheckAndEnsureDaemon(ctx context.Context) EngineVersionInfo {
	bin := c.resolveBinary()
	info := EngineVersionInfo{EngineBinary: bin}

	var ver struct {
		Version       string `json:"version"`
		APIVersion    int    `json:"apiVersion"`
		SchemaVersion int    `json:"schemaVersion"`
	}
	if _, err := c.CallDaemon(ctx, http.MethodGet, "/version", nil, &ver); err != nil || ver.APIVersion != ExpectedAPIVersion {
		// Invocar `status --json` hace que el motor arranque el demonio o
		// reemplace limpiamente un demonio antiguo sin /version.
		out, code, cliErr := c.RunCLI(ctx, "status")
		if cliErr != nil {
			info.Error = "No se pudo iniciar el motor Click2Site: " + cliErr.Error()
			return info
		}
		if code != 0 {
			var errObj struct {
				Error struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			if json.Unmarshal(out, &errObj) == nil && errObj.Error.Message != "" {
				info.Error = errObj.Error.Message
				return info
			}
		}
		if _, err2 := c.CallDaemon(ctx, http.MethodGet, "/version", nil, &ver); err2 != nil {
			info.Error = "El demonio local no respondió en 127.0.0.1: " + err2.Error()
			return info
		}
	}
	info.DaemonRunning = true
	info.Version = ver.Version
	info.APIVersion = ver.APIVersion
	info.SchemaVersion = ver.SchemaVersion
	if ver.APIVersion != ExpectedAPIVersion {
		info.Error = fmt.Sprintf("Versión de motor incompatible (API %d; esta app espera API %d). Actualizá Click2Site para que ambos coincidan.", ver.APIVersion, ExpectedAPIVersion)
		return info
	}
	info.OK = true
	return info
}

func (c *Client) resolveBinary() string {
	if c.EngineBinary != "" {
		return c.EngineBinary
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	if stable, err := c.StableEnginePath(); err == nil {
		binDir := filepath.Dir(stable)
		for _, base := range []string{"fischglas", "click2site", "prompt2site"} {
			cand := filepath.Join(binDir, base+suffix)
			if _, err := os.Stat(cand); err == nil {
				return cand
			}
		}
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		for _, base := range []string{"fischglas", "click2site", "prompt2site"} {
			cand := filepath.Join(exeDir, base+suffix)
			if _, err := os.Stat(cand); err == nil {
				return cand
			}
		}
	}
	if p, err := exec.LookPath("fischglas" + suffix); err == nil {
		return p
	}
	return "click2site" + suffix
}

// proxyHTTPClient mantiene conexiones pooled en 127.0.0.1 sin cortar streaming
// ni descargas grandes a los 60 s (solo acota la espera inicial de cabeceras).
var proxyHTTPClient = &http.Client{
	Timeout: 0,
	Transport: &http.Transport{
		MaxIdleConns:          32,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       60 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	},
}

// CallDaemon invoca un endpoint HTTP del demonio en 127.0.0.1 usando el token
// de daemon.json. Si el demonio no está activo o rotó de puerto/token, lo
// asegura y reintenta automáticamente una vez.
func (c *Client) CallDaemon(ctx context.Context, method, path string, reqBody, respBody any) (int, error) {
	return c.callDaemonOnce(ctx, method, path, reqBody, respBody, true)
}

func (c *Client) callDaemonOnce(ctx context.Context, method, path string, reqBody, respBody any, allowRecover bool) (int, error) {
	info, err := c.loadDaemonInfo()
	if err != nil {
		return 0, err
	}
	var rawBody []byte
	if reqBody != nil {
		rawBody, err = json.Marshal(reqBody)
		if err != nil {
			return 0, err
		}
	}
	var body io.Reader
	if rawBody != nil {
		body = bytes.NewReader(rawBody)
	}
	url := fmt.Sprintf("http://127.0.0.1:%d%s", info.Port, path)
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("X-Suiso-Token", info.Token)
	req.Header.Set("X-Fischglas-Token", info.Token)
	req.Header.Set("X-Click2Site-Token", info.Token)
	req.Header.Set("X-Prompt2site-Token", info.Token)
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	hc := c.HTTPClient
	if hc == nil {
		timeout := 60 * time.Second
		if _, hasDeadline := ctx.Deadline(); hasDeadline {
			timeout = 0
		}
		hc = &http.Client{Timeout: timeout}
	}
	res, err := hc.Do(req)
	if err != nil {
		if allowRecover && path != "/version" {
			if ver := c.CheckAndEnsureDaemon(ctx); ver.OK {
				return c.callDaemonOnce(ctx, method, path, reqBody, respBody, false)
			}
		}
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized && allowRecover && path != "/version" {
		if ver := c.CheckAndEnsureDaemon(ctx); ver.OK {
			return c.callDaemonOnce(ctx, method, path, reqBody, respBody, false)
		}
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return res.StatusCode, err
	}
	if res.StatusCode >= 300 {
		if respBody != nil && len(data) > 0 {
			_ = json.Unmarshal(data, respBody)
		}
		return res.StatusCode, fmt.Errorf("demonio HTTP %d: %s", res.StatusCode, strings.TrimSpace(string(data)))
	}
	if respBody != nil && len(data) > 0 {
		if err := json.Unmarshal(data, respBody); err != nil {
			return res.StatusCode, err
		}
	}
	return res.StatusCode, nil
}

// ProxyDaemon reenvía una petición HTTP (incluyendo streaming binario y Range)
// hacia el demonio local en 127.0.0.1 sin exponer el token del demonio al
// navegador y manteniendo el aislamiento BA-3 (ui/ sin importar internal/).
// Si daemon.json falta, apunta a un puerto muerto o el demonio cambió de token,
// arranca/actualiza el demonio bajo demanda y reintenta automáticamente una vez.
func (c *Client) ProxyDaemon(ctx context.Context, w http.ResponseWriter, r *http.Request, daemonPath string) error {
	info, err := c.loadDaemonInfo()
	if err != nil {
		ver := c.CheckAndEnsureDaemon(ctx)
		if !ver.OK {
			return fmt.Errorf("%s", ver.Error)
		}
		info, err = c.loadDaemonInfo()
		if err != nil {
			return err
		}
	}

	var bufferedBody []byte
	canRetryBody := r.Body == nil || r.Method == http.MethodGet || r.Method == http.MethodHead
	if !canRetryBody && r.ContentLength >= 0 && r.ContentLength <= (4<<20) {
		if raw, rerr := io.ReadAll(io.LimitReader(r.Body, 4<<20)); rerr == nil {
			bufferedBody = raw
			canRetryBody = true
		}
	}

	doRequest := func(di *DaemonInfo) (*http.Response, error) {
		target := fmt.Sprintf("http://127.0.0.1:%d%s", di.Port, daemonPath)
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		var bodyReader io.Reader
		if bufferedBody != nil {
			bodyReader = bytes.NewReader(bufferedBody)
		} else if r.Body != nil && r.Method != http.MethodGet && r.Method != http.MethodHead {
			bodyReader = r.Body
		}
		req, reqErr := http.NewRequestWithContext(ctx, r.Method, target, bodyReader)
		if reqErr != nil {
			return nil, reqErr
		}
		req.Header.Set("X-Suiso-Token", di.Token)
		req.Header.Set("X-Fischglas-Token", di.Token)
		req.Header.Set("X-Click2Site-Token", di.Token)
		req.Header.Set("X-Prompt2site-Token", di.Token)
		for _, h := range []string{"Content-Type", "Range", "If-None-Match", "If-Modified-Since", "Accept"} {
			if v := r.Header.Get(h); v != "" {
				req.Header.Set(h, v)
			}
		}
		hc := c.HTTPClient
		if hc == nil {
			hc = proxyHTTPClient
		}
		return hc.Do(req)
	}

	res, err := doRequest(info)
	needRecover := err != nil || (res != nil && res.StatusCode == http.StatusUnauthorized)
	if needRecover && canRetryBody {
		if res != nil {
			_ = res.Body.Close()
		}
		ver := c.CheckAndEnsureDaemon(ctx)
		if ver.OK {
			if fresh, ferr := c.loadDaemonInfo(); ferr == nil {
				res, err = doRequest(fresh)
			}
		}
	}
	if err != nil {
		return err
	}
	defer res.Body.Close()
	for _, h := range []string{
		"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges",
		"Content-Encoding", "Vary",
		"Content-Disposition", "Content-Security-Policy", "Cache-Control",
		"X-Content-Type-Options", "Referrer-Policy", "ETag", "Last-Modified",
		"Cross-Origin-Opener-Policy", "Cross-Origin-Embedder-Policy",
		"Cross-Origin-Resource-Policy", "X-Suiso-Office-Cache",
	} {
		if v := res.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	w.WriteHeader(res.StatusCode)
	_, _ = io.Copy(w, res.Body)
	return nil
}

func (c *Client) loadDaemonInfo() (*DaemonInfo, error) {
	if c.StateDir != "" {
		return readDaemonInfoFile(filepath.Join(c.StateDir, "daemon.json"))
	}
	dirs, err := candidateStateDirs()
	if err != nil {
		return nil, err
	}
	var firstErr error
	for _, dir := range dirs {
		info, rerr := readDaemonInfoFile(filepath.Join(dir, "daemon.json"))
		if rerr == nil {
			return info, nil
		}
		if firstErr == nil {
			firstErr = rerr
		}
	}
	return nil, firstErr
}

func readDaemonInfoFile(path string) (*DaemonInfo, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("bridge: el demonio no está activo (%w)", err)
	}
	var info DaemonInfo
	if err := json.Unmarshal(data, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

func candidateStateDirs() ([]string, error) {
	if d := os.Getenv("SUISO_DIR"); d != "" {
		return []string{d}, nil
	}
	if d := os.Getenv("FISCHGLAS_DIR"); d != "" {
		return []string{d}, nil
	}
	if d := os.Getenv("CLICK2SITE_DIR"); d != "" {
		return []string{d}, nil
	}
	if d := os.Getenv("PROMPT2SITE_DIR"); d != "" {
		return []string{d}, nil
	}
	if runtime.GOOS == "windows" {
		base, err := os.UserConfigDir()
		if err != nil {
			return nil, err
		}
		return []string{
			filepath.Join(base, "suiso"),
			filepath.Join(base, "fischglas"),
			filepath.Join(base, "click2site"),
			filepath.Join(base, "prompt2site"),
		}, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return []string{
		filepath.Join(home, ".suiso"),
		filepath.Join(home, ".fischglas"),
		filepath.Join(home, ".click2site"),
		filepath.Join(home, ".prompt2site"),
	}, nil
}

func defaultStateDir() (string, error) {
	dirs, err := candidateStateDirs()
	if err != nil {
		return "", err
	}
	return dirs[0], nil
}
