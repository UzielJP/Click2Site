//go:build !windows

package installer

import "errors"

// RegisterOpenWith en sistemas no-Windows se gestiona vía .desktop (Linux) o Info.plist (macOS).
func RegisterOpenWith(targetDir string, selectedGroupIDs []string) error { return nil }

// UnregisterOpenWith es no-op en sistemas sin registro HKCU.
func UnregisterOpenWith(targetDir string) error { return nil }

// OpenDefaultAppsSettings solo aplica a Windows (ms-settings:defaultapps).
func OpenDefaultAppsSettings() error {
	return errors.New("configuración de aplicaciones predeterminadas solo disponible en Windows")
}
