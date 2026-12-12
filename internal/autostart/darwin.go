//go:build darwin

package autostart

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

const (
	label       = "dev.click2site.daemon"
	legacyLabel = "com.prompt2site.daemon"
)

type darwinManager struct{}

func newManager() Manager { return darwinManager{} }

// Install escribe un LaunchAgent con RunAtLoad y KeepAlive y lo carga con
// launchctl. Documentación oficial:
// https://developer.apple.com/library/archive/documentation/MacOSX/Conceptual/BPSystemStartup/Chapters/CreatingLaunchdJobs.html
func (darwinManager) Install(exePath string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(home, "Library", "LaunchAgents")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	plist := filepath.Join(dir, label+".plist")
	content := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>daemon</string>
	</array>
	<key>RunAtLoad</key><true/>
	<key>KeepAlive</key><true/>
</dict>
</plist>
`, label, exePath)
	if err := os.WriteFile(plist, []byte(content), 0o644); err != nil {
		return err
	}
	// Limpiar LaunchAgent heredado si existía para no duplicar el demonio.
	legacyPlist := filepath.Join(dir, legacyLabel+".plist")
	_ = exec.Command("launchctl", "bootout", fmt.Sprintf("gui/%d/%s", os.Getuid(), legacyLabel)).Run()
	_ = exec.Command("launchctl", "unload", legacyPlist).Run()
	_ = os.Remove(legacyPlist)

	out, err := exec.Command("launchctl", "bootstrap", fmt.Sprintf("gui/%d", os.Getuid()), plist).CombinedOutput()
	if err != nil {
		// Fallback al método clásico (macOS anteriores).
		out2, err2 := exec.Command("launchctl", "load", "-w", plist).CombinedOutput()
		if err2 != nil {
			return fmt.Errorf("launchctl: %v (%s / %s)", err2, out, out2)
		}
	}
	return nil
}

func (darwinManager) Remove() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	legacyPlist := filepath.Join(home, "Library", "LaunchAgents", legacyLabel+".plist")
	_ = exec.Command("launchctl", "bootout", fmt.Sprintf("gui/%d/%s", os.Getuid(), legacyLabel)).Run()
	_ = exec.Command("launchctl", "unload", legacyPlist).Run()
	_ = os.Remove(legacyPlist)

	plist := filepath.Join(home, "Library", "LaunchAgents", label+".plist")
	_ = exec.Command("launchctl", "bootout", fmt.Sprintf("gui/%d/%s", os.Getuid(), label)).Run()
	_ = exec.Command("launchctl", "unload", plist).Run()
	err = os.Remove(plist)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (darwinManager) Status() (bool, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return false, err
	}
	if _, err := os.Stat(filepath.Join(home, "Library", "LaunchAgents", label+".plist")); err == nil {
		return true, nil
	}
	_, err = os.Stat(filepath.Join(home, "Library", "LaunchAgents", legacyLabel+".plist"))
	return err == nil, nil
}
