//go:build !windows

package cli

import (
	"os"
	"os/exec"
	"syscall"
)

// startDetached lanza el proceso en una nueva sesión (setsid) para que
// sobreviva al cierre de la terminal o subshell en Linux y macOS.
func startDetached(exe string, args ...string) error {
	return startDetachedWithLog(exe, "", args...)
}

func startDetachedWithLog(exe, logPath string, args ...string) error {
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	var logFile *os.File
	if logPath != "" {
		if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600); err == nil {
			logFile = f
			cmd.Stderr = f
		}
	}
	err := cmd.Start()
	if logFile != nil {
		_ = logFile.Close()
	}
	if err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}
