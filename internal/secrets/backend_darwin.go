//go:build darwin

package secrets

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

const (
	darwinService             = "fischglas"
	legacyClick2SiteDarwinSvc = "click2site"
	legacyDarwinService       = "prompt2site"
	darwinB64Prefix           = "p2s-b64:"
)

var darwinAcctRe = regexp.MustCompile(`"acct"<blob>="([^"]+)"`)

type darwinBackend struct{}

func newOSBackend() Backend { return darwinBackend{} }

func (darwinBackend) Name() string { return "macos-keychain" }

func (darwinBackend) Available() bool {
	_, err := exec.LookPath("security")
	return err == nil
}

// Set usa `security -i` leyendo el comando por stdin para que el secreto jamás
// aparezca en la línea de argumentos del proceso (`ps`). Codifica valores con
// saltos de línea o comillas (p. ej. claves SSH ed25519) en base64 sin pérdida.
func (darwinBackend) Set(name, value string) error {
	stored := value
	if strings.ContainsAny(value, "\r\n\"'\\") || strings.HasPrefix(value, darwinB64Prefix) {
		stored = darwinB64Prefix + base64.StdEncoding.EncodeToString([]byte(value))
	}
	cmd := exec.Command("security", "-i")
	line := fmt.Sprintf("add-generic-password -U -s %q -a %q -w %q\n", darwinService, name, stored)
	cmd.Stdin = strings.NewReader(line)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return mapDarwinErr(stderr.String(), err)
	}
	return nil
}

func (darwinBackend) Get(name string) (string, error) {
	for _, svc := range []string{darwinService, legacyClick2SiteDarwinSvc, legacyDarwinService} {
		val, err := getDarwinService(svc, name)
		if err == nil {
			return val, nil
		}
		if err != ErrNotFound {
			return "", err
		}
	}
	return "", ErrNotFound
}

func getDarwinService(service, name string) (string, error) {
	cmd := exec.Command("security", "find-generic-password", "-s", service, "-a", name, "-w")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", mapDarwinErr(stderr.String(), err)
	}
	val := strings.TrimRight(stdout.String(), "\r\n")
	if strings.HasPrefix(val, darwinB64Prefix) {
		if raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(val, darwinB64Prefix)); err == nil {
			return string(raw), nil
		}
	}
	return val, nil
}

func (darwinBackend) Delete(name string) error {
	var firstErr error
	deletedAny := false
	for _, svc := range []string{darwinService, legacyClick2SiteDarwinSvc, legacyDarwinService} {
		err := deleteDarwinService(svc, name)
		if err == nil {
			deletedAny = true
		} else if err != ErrNotFound && firstErr == nil {
			firstErr = err
		}
	}
	if deletedAny {
		return nil
	}
	if firstErr != nil {
		return firstErr
	}
	return ErrNotFound
}

func deleteDarwinService(service, name string) error {
	cmd := exec.Command("security", "delete-generic-password", "-s", service, "-a", name)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return mapDarwinErr(stderr.String(), err)
	}
	return nil
}

func (darwinBackend) List() ([]string, error) {
	cmd := exec.Command("security", "dump-keychain")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, mapDarwinErr(stderr.String(), err)
	}
	var out []string
	seen := map[string]bool{}
	blocks := strings.Split(stdout.String(), "keychain:")
	for _, b := range blocks {
		if !strings.Contains(b, `"svce"<blob>="`+darwinService+`"`) &&
			!strings.Contains(b, `"svce"<blob>="`+legacyClick2SiteDarwinSvc+`"`) &&
			!strings.Contains(b, `"svce"<blob>="`+legacyDarwinService+`"`) {
			continue
		}
		if m := darwinAcctRe.FindStringSubmatch(b); len(m) == 2 && !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	return out, nil
}

func mapDarwinErr(stderr string, err error) error {
	low := strings.ToLower(stderr)
	if strings.Contains(low, "could not be found") || strings.Contains(low, "secitemnotfound") {
		return ErrNotFound
	}
	if strings.Contains(low, "interaction is not allowed") || strings.Contains(low, "locked") {
		return ErrLocked
	}
	return fmt.Errorf("macos keychain: %w (%s)", err, strings.TrimSpace(stderr))
}
