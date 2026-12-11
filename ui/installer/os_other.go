//go:build !windows && !linux && !darwin

package installer

import (
	"os"
	"path/filepath"
)

func DefaultInstallDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "prompt2site")
}
func StopRunningInDir(dir string)                          {}
func CreateShortcuts(targetDir string, opts Options) error { return nil }
func AddToUserPath(targetDir string) error                 { return nil }
func RegisterUninstall(targetDir, version string, sizeKB int) error {
	return nil
}
func RunPostInstallEngine(targetDir string, args ...string) error { return nil }
func LaunchInstalledApp(targetDir string, openGuide bool) error   { return nil }
func RunUninstall(targetDir string, removeUserData bool, skipOS bool) error {
	return os.RemoveAll(targetDir)
}
