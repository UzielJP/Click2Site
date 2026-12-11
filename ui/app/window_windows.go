//go:build windows

package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// findDesktopHost busca Microsoft Edge (preinstalado en Windows 10/11) o Chrome/Brave
// para abrir una ventana de escritorio independiente en modo --app (sin pestañas ni barra de URL).
func findDesktopHost() string {
	pf86 := os.Getenv("ProgramFiles(x86)")
	pf := os.Getenv("ProgramFiles")
	local := os.Getenv("LOCALAPPDATA")

	candidates := []string{
		filepath.Join(pf86, "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(pf, "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(local, "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(pf, "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(pf86, "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(local, "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(pf, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
		filepath.Join(local, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
	}
	for _, p := range candidates {
		if p != "" {
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
				return p
			}
		}
	}
	for _, bin := range []string{"msedge.exe", "chrome.exe", "brave.exe"} {
		if p, err := exec.LookPath(bin); err == nil {
			return p
		}
	}
	return ""
}

// OpenDesktopWindow abre la aplicación en su propia ventana nativa de escritorio sin
// barra de direcciones ni pestañas del navegador (DK-1). Si no hay motor Chromium,
// recurre al navegador predeterminado del sistema.
func OpenDesktopWindow(opts DesktopWindowOptions) (*DesktopWindow, error) {
	if opts.Width <= 0 {
		opts.Width = 1140
	}
	if opts.Height <= 0 {
		opts.Height = 760
	}
	host := findDesktopHost()
	if host == "" {
		if err := OpenURL(opts.URL); err != nil {
			return nil, err
		}
		return &DesktopWindow{Dedicated: false, StartedAt: time.Now()}, nil
	}

	args := []string{
		"--app=" + opts.URL,
		fmt.Sprintf("--window-size=%d,%d", opts.Width, opts.Height),
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-sync",
		"--disable-extensions",
		"--disable-features=msEdgeSidebarV2,msHubApps,msUndersideButton",
	}
	if opts.ProfileDir != "" {
		_ = os.MkdirAll(opts.ProfileDir, 0o700)
		args = append(args, "--user-data-dir="+opts.ProfileDir)
	}

	cmd := exec.Command(host, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000200} // CREATE_NEW_PROCESS_GROUP
	if err := cmd.Start(); err != nil {
		if fallbackErr := OpenURL(opts.URL); fallbackErr != nil {
			return nil, err
		}
		return &DesktopWindow{Dedicated: false, StartedAt: time.Now()}, nil
	}
	return &DesktopWindow{
		Dedicated: true,
		Browser:   filepath.Base(host),
		StartedAt: time.Now(),
		cmd:       cmd,
	}, nil
}
