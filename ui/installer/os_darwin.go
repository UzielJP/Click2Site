//go:build darwin

package installer

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func DefaultInstallDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Applications", "Click2Site.app")
}

func StopRunningInDir(dir string) {}

func CreateShortcuts(targetDir string, opts Options) error {
	// En macOS el payload se extrae en Contents/MacOS o la raíz del .app; asegurar Info.plist y permisos.
	macOSDir := filepath.Join(targetDir, "Contents", "MacOS")
	resDir := filepath.Join(targetDir, "Contents", "Resources")
	_ = os.MkdirAll(macOSDir, 0o755)
	_ = os.MkdirAll(resDir, 0o755)

	for _, name := range []string{"click2site", "click2site-ui", "click2site-uninstall"} {
		flat := filepath.Join(targetDir, name)
		dest := filepath.Join(macOSDir, name)
		if _, err := os.Stat(flat); err == nil {
			_ = os.Rename(flat, dest)
		}
		_ = os.Chmod(dest, 0o755)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "icon-256.png")); err == nil {
		_ = os.Rename(filepath.Join(targetDir, "icon-256.png"), filepath.Join(resDir, "icon-256.png"))
	}

	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key><string>es</string>
  <key>CFBundleDisplayName</key><string>Click2Site</string>
  <key>CFBundleExecutable</key><string>click2site-ui</string>
  <key>CFBundleIdentifier</key><string>dev.click2site.app</string>
  <key>CFBundleName</key><string>Click2Site</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>%s</string>
  <key>CFBundleVersion</key><string>%s</string>
  <key>LSMinimumSystemVersion</key><string>12.0</string>
</dict>
</plist>
`, opts.Version, opts.Version)
	return os.WriteFile(filepath.Join(targetDir, "Contents", "Info.plist"), []byte(plist), 0o644)
}

func AddToUserPath(targetDir string) error { return nil }

func RegisterUninstall(targetDir, version string, sizeKB int) error { return nil }

func RunPostInstallEngine(targetDir string, args ...string) error {
	return exec.Command(filepath.Join(targetDir, "Contents", "MacOS", "click2site"), args...).Run()
}

func LaunchInstalledApp(targetDir string, openGuide bool) error {
	if openGuide {
		return exec.Command("open", targetDir, "--args", "-guide").Start()
	}
	return exec.Command("open", targetDir).Start()
}

func RunUninstall(targetDir string, removeUserData bool, skipOS bool) error {
	if targetDir == "" {
		targetDir = DefaultInstallDir()
	}
	if !skipOS {
		engine := filepath.Join(targetDir, "Contents", "MacOS", "click2site")
		_ = exec.Command(engine, "stop", "--all").Run()
		_ = exec.Command(engine, "autostart", "off").Run()
		if removeUserData {
			home, _ := os.UserHomeDir()
			if home != "" {
				_ = os.RemoveAll(filepath.Join(home, ".click2site"))
				_ = os.RemoveAll(filepath.Join(home, ".prompt2site"))
			}
			if cfgDir, err := os.UserConfigDir(); err == nil {
				_ = os.RemoveAll(filepath.Join(cfgDir, "click2site"))
				_ = os.RemoveAll(filepath.Join(cfgDir, "prompt2site"))
			}
		}
	}
	return os.RemoveAll(targetDir)
}
