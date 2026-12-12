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

func newManager() Manager { return windowsManager{} }

// Install registra el inicio automático del demonio en el registro del usuario
// actual (HKCU\...\Run) sin requerir privilegios de administrador. Flags
// verificados con `reg add /?` localmente.
func (windowsManager) Install(exePath string) error {
	val := fmt.Sprintf(`"%s" daemon`, exePath)
	out, err := exec.Command("reg",
		"add", runKey,
		"/v", taskName,
		"/t", "REG_SZ",
		"/d", val,
		"/f",
	).CombinedOutput()
	if err != nil {
		return fmt.Errorf("reg add: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	// Quitar el registro heredado de prompt2site si existía para no duplicar arranque.
	_ = exec.Command("reg", "delete", runKey, "/v", legacyTaskName, "/f").Run()
	return nil
}

func (windowsManager) Remove() error {
	_ = exec.Command("reg", "delete", runKey, "/v", legacyTaskName, "/f").Run()
	out, err := exec.Command("reg", "delete", runKey, "/v", taskName, "/f").CombinedOutput()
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
	if exec.Command("reg", "query", runKey, "/v", taskName).Run() == nil {
		return true, nil
	}
	err := exec.Command("reg", "query", runKey, "/v", legacyTaskName).Run()
	return err == nil, nil
}
