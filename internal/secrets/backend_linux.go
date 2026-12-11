//go:build linux

package secrets

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const (
	linuxService   = "prompt2site"
	linuxB64Prefix = "p2s-b64:"
)

type linuxBackend struct{}

func newOSBackend() Backend { return linuxBackend{} }

func (linuxBackend) Name() string { return "linux-secret-tool" }

func (linuxBackend) Available() bool {
	if _, err := exec.LookPath("secret-tool"); err != nil {
		return false
	}
	return os.Getenv("DBUS_SESSION_BUS_ADDRESS") != "" || os.Getenv("XDG_RUNTIME_DIR") != ""
}

// Set entrega el secreto exclusivamente por stdin a `secret-tool store` (nunca en argv).
// Los valores multilínea (p. ej. claves privadas SSH) se codifican en base64 para no perder saltos de línea.
func (linuxBackend) Set(name, value string) error {
	stored := value
	if strings.ContainsAny(value, "\r\n") || strings.HasPrefix(value, linuxB64Prefix) {
		stored = linuxB64Prefix + base64.StdEncoding.EncodeToString([]byte(value))
	}
	cmd := exec.Command("secret-tool", "store", "--label=prompt2site: "+name, "service", linuxService, "account", name)
	cmd.Stdin = strings.NewReader(stored)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return mapLinuxErr(stderr.String(), err)
	}
	return nil
}

func (linuxBackend) Get(name string) (string, error) {
	cmd := exec.Command("secret-tool", "lookup", "service", linuxService, "account", name)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if strings.TrimSpace(stderr.String()) == "" && stdout.Len() == 0 {
			return "", ErrNotFound
		}
		return "", mapLinuxErr(stderr.String(), err)
	}
	val := strings.TrimRight(stdout.String(), "\r\n")
	if val == "" {
		return "", ErrNotFound
	}
	if strings.HasPrefix(val, linuxB64Prefix) {
		if raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(val, linuxB64Prefix)); err == nil {
			return string(raw), nil
		}
	}
	return val, nil
}

func (linuxBackend) Delete(name string) error {
	cmd := exec.Command("secret-tool", "clear", "service", linuxService, "account", name)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return mapLinuxErr(stderr.String(), err)
	}
	return nil
}

func (linuxBackend) List() ([]string, error) {
	cmd := exec.Command("secret-tool", "search", "--all", "service", linuxService)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if strings.TrimSpace(stderr.String()) == "" && stdout.Len() == 0 {
			return nil, nil
		}
		return nil, mapLinuxErr(stderr.String(), err)
	}
	var out []string
	seen := map[string]bool{}
	for _, line := range strings.Split(stdout.String(), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "attribute.account = ") {
			acct := strings.TrimSpace(strings.TrimPrefix(line, "attribute.account = "))
			if acct != "" && !seen[acct] {
				seen[acct] = true
				out = append(out, acct)
			}
		}
	}
	return out, nil
}

func mapLinuxErr(stderr string, err error) error {
	low := strings.ToLower(stderr)
	if strings.Contains(low, "locked") || strings.Contains(low, "prompt") || strings.Contains(low, "dismissed") {
		return ErrLocked
	}
	if strings.Contains(low, "cannot autolaunch") || strings.Contains(low, "no such interface") || strings.Contains(low, "not provided by any .service") {
		return ErrUnavailable
	}
	return fmt.Errorf("linux secret-tool: %w (%s)", err, strings.TrimSpace(stderr))
}
