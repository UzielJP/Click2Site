//go:build windows

package bridge

import (
	"os/exec"
	"syscall"
)

// hideWindow evita destellos de consola negra cuando la app gráfica de Windows
// invoca al binario del motor prompt2site.exe en segundo plano.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
