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
	linuxService             = "fischglas"
	legacyClick2SiteLinuxSvc = "click2site"
	legacyLinuxService       = "prompt2site"
	linuxB64Prefix           = "p2s-b64:"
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
	cmd := exec.Command("secret-tool", "store", "--label=fischglas: "+name, "service", linuxService, "account", name)
	cmd.Stdin = strings.NewReader(stored)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return mapLinuxErr(stderr.String(), err)
	}
	return nil
}

func (linuxBackend) Get(name string) (string, error) {
	for _, svc := range []string{linuxService, legacyClick2SiteLinuxSvc, legacyLinuxService} {
		val, err := getLinuxService(svc, name)
		if err == nil {
			return val, nil
		}
		if err != ErrNotFound {
			return "", err
		}
	}
	return "", ErrNotFound
}

func getLinuxService(service, name string) (string, error) {
	cmd := exec.Command("secret-tool", "lookup", "service", service, "account", name)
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
	var firstErr error
	deletedAny := false
	for _, svc := range []string{linuxService, legacyClick2SiteLinuxSvc, legacyLinuxService} {
		if err := deleteLinuxService(svc, name); err == nil {
			deletedAny = true
		} else if firstErr == nil {
			firstErr = err
		}
	}
	if deletedAny {
		return nil
	}
	return firstErr
}

func deleteLinuxService(service, name string) error {
	cmd := exec.Command("secret-tool", "clear", "service", service, "account", name)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return mapLinuxErr(stderr.String(), err)
	}
	return nil
}

func (linuxBackend) List() ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, service := range []string{linuxService, legacyClick2SiteLinuxSvc, legacyLinuxService} {
		cmd := exec.Command("secret-tool", "search", "--all", "service", service)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			if strings.TrimSpace(stderr.String()) == "" && stdout.Len() == 0 {
				continue
			}
			return nil, mapLinuxErr(stderr.String(), err)
		}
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
