//go:build windows

package cli

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

const (
	createNewProcessGroup  = 0x00000200
	createBreakawayFromJob = 0x01000000
	createNoWindow         = 0x08000000
)

// startDetached lanza el proceso demonio desacoplado sin consola visible.
func startDetached(exe string, args ...string) error {
	return startDetachedWithLog(exe, "", args...)
}

// startDetachedWithLog intenta primero CreateProcess con CREATE_BREAKAWAY_FROM_JOB
// (rápido, hereda exactamente el entorno del usuario y registra stderr en logPath);
// si el Job Object padre no permite breakaway en ejecución real, intenta WMI y
// finalmente CreateProcess estándar sin breakaway.
func startDetachedWithLog(exe, logPath string, args ...string) error {
	if err := spawnWindows(exe, logPath, createNoWindow|createNewProcessGroup|createBreakawayFromJob, args...); err == nil {
		return nil
	}

	if os.Getenv("SUISO_DIR") == "" && os.Getenv("FISCHGLAS_DIR") == "" && os.Getenv("CLICK2SITE_DIR") == "" && os.Getenv("PROMPT2SITE_DIR") == "" && os.Getenv("PROMPT2SITE_FAKE_CLOUDFLARED") == "" {
		if err := startViaWMI(exe, args...); err == nil {
			return nil
		}
	}

	if err := spawnWindows(exe, logPath, createNoWindow|createNewProcessGroup, args...); err == nil {
		return nil
	}
	return fmt.Errorf("no se pudo iniciar el proceso en segundo plano: %s", exe)
}

func spawnWindows(exe, logPath string, flags uint32, args ...string) error {
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: flags,
		HideWindow:    true,
	}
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

func startViaWMI(exe string, args ...string) error {
	escapedExe := strings.ReplaceAll(exe, "'", "''")
	cmdParts := []string{fmt.Sprintf(`"%s"`, escapedExe)}
	for _, a := range args {
		cmdParts = append(cmdParts, strings.ReplaceAll(a, "'", "''"))
	}
	cmdLine := strings.Join(cmdParts, " ")
	psScript := fmt.Sprintf(
		`$si = New-CimInstance -ClassName Win32_ProcessStartup -ClientOnly -Property @{ShowWindow=[uint16]0}; `+
			`$r = Invoke-CimMethod -ClassName Win32_Process -MethodName Create -Arguments @{CommandLine='%s'; ProcessStartupInformation=$si}; `+
			`if ($r.ReturnValue -ne 0) { exit 1 }`,
		cmdLine,
	)
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", psScript)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow, HideWindow: true}
	return cmd.Run()
}
