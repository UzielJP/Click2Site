//go:build linux

package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func findDesktopHost() string {
	for _, bin := range []string{"google-chrome", "chromium", "chromium-browser", "microsoft-edge", "brave-browser"} {
		if p, err := exec.LookPath(bin); err == nil {
			return p
		}
	}
	return ""
}

// OpenDesktopWindow abre la app en ventana dedicada sin barra de direcciones en Linux (DK-1).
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

	class := opts.AppClass
	if class == "" {
		class = "prompt2site"
	}
	args := []string{
		"--app=" + opts.URL,
		"--class=" + class,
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
