//go:build windows

package installer

import (
	"fmt"
	"path/filepath"
	"strings"
)

// WindowsRegStore ejecuta operaciones HKCU reales mediante reg.exe sin consola visible.
// Nunca permite claves fuera de HKCU ni ninguna clave que mencione UserChoice.
type WindowsRegStore struct{}

func (WindowsRegStore) SetValue(key, name, valType, data string) error {
	if !strings.HasPrefix(key, `HKCU\`) || strings.Contains(strings.ToLower(key), "userchoice") {
		return fmt.Errorf("clave de registro no permitida: %s", key)
	}
	if valType == "" {
		valType = "REG_SZ"
	}
	if name == "" {
		return runHidden("reg.exe", "add", key, "/ve", "/t", valType, "/d", data, "/f")
	}
	return runHidden("reg.exe", "add", key, "/v", name, "/t", valType, "/d", data, "/f")
}

func (WindowsRegStore) DeleteValue(key, name string) error {
	if !strings.HasPrefix(key, `HKCU\`) || strings.Contains(strings.ToLower(key), "userchoice") {
		return fmt.Errorf("clave de registro no permitida: %s", key)
	}
	// Ignorar error si el valor ya no existía al desinstalar.
	_ = runHidden("reg.exe", "delete", key, "/v", name, "/f")
	return nil
}

func (WindowsRegStore) DeleteTree(key string) error {
	if !strings.HasPrefix(key, `HKCU\`) || strings.Contains(strings.ToLower(key), "userchoice") {
		return fmt.Errorf("clave de registro no permitida: %s", key)
	}
	_ = runHidden("reg.exe", "delete", key, "/f")
	return nil
}

// RegisterOpenWith registra en HKCU solo los grupos elegidos explícitamente por el usuario.
func RegisterOpenWith(targetDir string, selectedGroupIDs []string) error {
	if len(selectedGroupIDs) == 0 {
		return nil
	}
	exe := filepath.Join(targetDir, "click2site-ui.exe")
	plan := BuildWindowsOpenWithPlan(exe, selectedGroupIDs)
	return ApplyWindowsOpenWith(WindowsRegStore{}, plan)
}

// UnregisterOpenWith revierte por completo cualquier asociación HKCU de "Abrir con" registrada.
func UnregisterOpenWith(targetDir string) error {
	exe := filepath.Join(targetDir, "click2site-ui.exe")
	plan := BuildWindowsOpenWithPlan(exe, AllOpenWithGroupIDs())
	return RevertWindowsOpenWith(WindowsRegStore{}, plan)
}

// OpenDefaultAppsSettings abre Configuración > Aplicaciones predeterminadas en Windows.
func OpenDefaultAppsSettings() error {
	return runHidden("cmd.exe", "/c", "start", "", WindowsDefaultAppsURI)
}
