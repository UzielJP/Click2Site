//go:build windows

package autostart

import (
	"fmt"
	"os/exec"
	"strings"
)

const (
	runKey         = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
	taskName       = "Click2Site"
	legacyTaskName = "Prompt2site"
)

type windowsManager struct{}

var runRegCmd = func(args ...string) ([]byte, error) {
	return exec.Command("reg", args...).CombinedOutput()
}

func newManager() Manager { return windowsManager{} }

// Install registra el inicio automático del demonio en el registro del usuario
// actual (HKCU\...\Run) sin requerir privilegios de administrador. Flags
// verificados con `reg add /?` localmente.
func (windowsManager) Install(exePath string) error {
	val := fmt.Sprintf(`"%s" daemon`, exePath)
	out, err := runRegCmd(
		"add", runKey,
		"/v", taskName,
		"/t", "REG_SZ",
		"/d", val,
		"/f",
	)
	if err != nil {
		return fmt.Errorf("reg add: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	// Quitar el registro heredado de prompt2site si existía para no duplicar arranque.
	_, _ = runRegCmd("delete", runKey, "/v", legacyTaskName, "/f")
	return nil
}

func (windowsManager) Remove() error {
	_, _ = runRegCmd("delete", runKey, "/v", legacyTaskName, "/f")
	out, err := runRegCmd("delete", runKey, "/v", taskName, "/f")
	if err != nil {
		// Si no existía la clave, no es un error fatal.
		if status, _ := (windowsManager{}).Status(); !status {
			return nil
		}
		return fmt.Errorf("reg delete: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (windowsManager) Status() (bool, error) {
	if _, err := runRegCmd("query", runKey, "/v", taskName); err == nil {
		return true, nil
	}
	_, err := runRegCmd("query", runKey, "/v", legacyTaskName)
	return err == nil, nil
}
