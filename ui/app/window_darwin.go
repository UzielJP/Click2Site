//go:build darwin

package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func findDesktopHost() string {
	candidates := []string{
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
	}
	for _, p := range candidates {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p
		}
	}
	return ""
}

// OpenDesktopWindow abre la app en modo ventana dedicada en macOS (DK-1),
// con respaldo seguro al navegador predeterminado si no hay Chromium instalado.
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
	}
	if opts.ProfileDir != "" {
		_ = os.MkdirAll(opts.ProfileDir, 0o700)
		args = append(args, "--user-data-dir="+opts.ProfileDir)
	}
	cmd := exec.Command(host, args...)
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
