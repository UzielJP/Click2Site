//go:build linux

package autostart

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

const (
	unit       = "click2site.service"
	legacyUnit = "prompt2site.service"
)

type linuxManager struct{}

func newManager() Manager { return linuxManager{} }

// Install crea una unidad systemd --user y la habilita. Documentación
// oficial: https://www.freedesktop.org/software/systemd/man/latest/systemd.service.html
// Nota: para que arranque sin una sesión iniciada hace falta
// `loginctl enable-linger $USER` (https://www.freedesktop.org/software/systemd/man/latest/loginctl.html).
func (linuxManager) Install(exePath string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(home, ".config", "systemd", "user")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	content := fmt.Sprintf(`[Unit]
Description=Click2Site daemon

[Service]
ExecStart=%s daemon
Restart=on-failure

[Install]
WantedBy=default.target
`, exePath)
	if err := os.WriteFile(filepath.Join(dir, unit), []byte(content), 0o644); err != nil {
		return err
	}
	_ = exec.Command("systemctl", "--user", "disable", "--now", "prompt2site").Run()
	_ = os.Remove(filepath.Join(dir, legacyUnit))
	for _, args := range [][]string{
		{"systemctl", "--user", "daemon-reload"},
		{"systemctl", "--user", "enable", "--now", "click2site"},
	} {
		if out, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil {
			return fmt.Errorf("systemctl: %v (%s)", err, out)
		}
	}
	return nil
}

func (linuxManager) Remove() error {
	_ = exec.Command("systemctl", "--user", "disable", "--now", "click2site").Run()
	_ = exec.Command("systemctl", "--user", "disable", "--now", "prompt2site").Run()
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(home, ".config", "systemd", "user", unit))
	_ = os.Remove(filepath.Join(home, ".config", "systemd", "user", legacyUnit))
	_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
	return nil
}

func (linuxManager) Status() (bool, error) {
	if exec.Command("systemctl", "--user", "is-active", "--quiet", "click2site").Run() == nil {
		return true, nil
	}
	err := exec.Command("systemctl", "--user", "is-active", "--quiet", "prompt2site").Run()
	return err == nil, nil
}
