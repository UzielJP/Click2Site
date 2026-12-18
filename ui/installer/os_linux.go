//go:build linux

package installer

import (
	"os"
	"os/exec"
	"path/filepath"
)

func DefaultInstallDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "click2site")
}

func StopRunningInDir(dir string) {}

func CreateShortcuts(targetDir string, opts Options) error {
	home, _ := os.UserHomeDir()
	binDir := filepath.Join(home, ".local", "bin")
	appDir := filepath.Join(home, ".local", "share", "applications")
	iconDir := filepath.Join(home, ".local", "share", "icons", "hicolor", "256x256", "apps")

	_ = os.MkdirAll(binDir, 0o755)
	_ = os.MkdirAll(appDir, 0o755)
	_ = os.MkdirAll(iconDir, 0o755)

	for _, name := range []string{"fischglas", "click2site", "click2site-ui", "click2site-uninstall"} {
		src := filepath.Join(targetDir, name)
		if _, err := os.Stat(src); err != nil {
			continue
		}
		_ = os.Chmod(src, 0o755)
		dst := filepath.Join(binDir, name)
		_ = os.Remove(dst)
		_ = os.Symlink(src, dst)
	}

	if rawIcon, err := os.ReadFile(filepath.Join(targetDir, "icon-256.png")); err == nil {
		_ = os.WriteFile(filepath.Join(iconDir, "click2site.png"), rawIcon, 0o644)
		_ = os.WriteFile(filepath.Join(iconDir, "suiso.png"), rawIcon, 0o644)
	}

	desktopEntry := RenderLinuxDesktopEntry(filepath.Join(targetDir, "click2site-ui"))

	if opts.StartMenu {
		if err := os.WriteFile(filepath.Join(appDir, "click2site.desktop"), []byte(desktopEntry), 0o644); err != nil {
			return err
		}
		// Actualizar la caché de aplicaciones de escritorio como opción (jamás xdg-mime default).
		_ = exec.Command("update-desktop-database", appDir).Run()
	}
	if opts.DesktopShortcut {
		deskDir := filepath.Join(home, "Desktop")
		if fi, err := os.Stat(deskDir); err == nil && fi.IsDir() {
			_ = os.WriteFile(filepath.Join(deskDir, "click2site.desktop"), []byte(desktopEntry), 0o755)
		}
	}
	return nil
}

func AddToUserPath(targetDir string) error { return nil }

func RegisterUninstall(targetDir, version string, sizeKB int) error { return nil }

func RunPostInstallEngine(targetDir string, args ...string) error {
	return exec.Command(filepath.Join(targetDir, "click2site"), args...).Run()
}

func LaunchInstalledApp(targetDir string, openGuide bool) error {
	var args []string
	if openGuide {
		args = append(args, "-guide")
	}
	cmd := exec.Command(filepath.Join(targetDir, "click2site-ui"), args...)
	cmd.Dir = targetDir
	return cmd.Start()
}

func RunUninstall(targetDir string, removeUserData bool, skipOS bool) error {
	if targetDir == "" {
		targetDir = DefaultInstallDir()
	}
	if !skipOS {
		engine := filepath.Join(targetDir, "click2site")
		_ = exec.Command(engine, "stop", "--all").Run()
		_ = exec.Command(engine, "autostart", "off").Run()
		home, _ := os.UserHomeDir()
		for _, p := range []string{
			filepath.Join(home, ".local", "bin", "fischglas"),
			filepath.Join(home, ".local", "bin", "click2site"),
			filepath.Join(home, ".local", "bin", "click2site-ui"),
			filepath.Join(home, ".local", "bin", "click2site-uninstall"),
			filepath.Join(home, ".local", "share", "applications", "click2site.desktop"),
			filepath.Join(home, "Desktop", "click2site.desktop"),
			filepath.Join(home, ".local", "share", "icons", "hicolor", "256x256", "apps", "click2site.png"),
			filepath.Join(home, ".local", "share", "icons", "hicolor", "256x256", "apps", "suiso.png"),
		} {
			_ = os.Remove(p)
		}
		if removeUserData {
			_ = os.RemoveAll(filepath.Join(home, ".fischglas"))
			_ = os.RemoveAll(filepath.Join(home, ".click2site"))
			_ = os.RemoveAll(filepath.Join(home, ".prompt2site"))
			if cfgDir, err := os.UserConfigDir(); err == nil {
				_ = os.RemoveAll(filepath.Join(cfgDir, "fischglas"))
				_ = os.RemoveAll(filepath.Join(cfgDir, "click2site"))
				_ = os.RemoveAll(filepath.Join(cfgDir, "prompt2site"))
			}
		}
	}
	return os.RemoveAll(targetDir)
}
