//go:build windows

package app

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	locKernel32          = syscall.NewLazyDLL("kernel32.dll")
	procGetLogicalDrives = locKernel32.NewProc("GetLogicalDrives")
	procGetDriveTypeW    = locKernel32.NewProc("GetDriveTypeW")
	procGetVolumeInfoW   = locKernel32.NewProc("GetVolumeInformationW")
)

const (
	driveRemovable = 2
	driveFixed     = 3
	driveRemote    = 4
)

// platformKnownFolders consulta las carpetas estándar reales del usuario en
// HKCU\Software\Microsoft\Windows\CurrentVersion\Explorer\User Shell Folders
// (soporta redirección a otro disco, ej. D:\Users\Usuario\Desktop).
func platformKnownFolders(home string) map[string]string {
	out := make(map[string]string, 6)
	subkey, err := syscall.UTF16PtrFromString(`Software\Microsoft\Windows\CurrentVersion\Explorer\User Shell Folders`)
	if err != nil {
		return out
	}
	var hKey syscall.Handle
	if err := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, subkey, 0, syscall.KEY_READ, &hKey); err != nil {
		return out
	}
	defer syscall.RegCloseKey(hKey)

	mapping := map[string]string{
		"downloads": "{374DE290-123F-4565-9164-39C4925E467B}",
		"documents": "Personal",
		"desktop":   "Desktop",
		"pictures":  "My Pictures",
		"music":     "My Music",
		"videos":    "My Video",
	}
	for id, valName := range mapping {
		raw, ok := readRegString(hKey, valName)
		if !ok || strings.TrimSpace(raw) == "" {
			continue
		}
		expanded := expandWinEnvVars(raw, home)
		if expanded != "" {
			out[id] = filepath.Clean(expanded)
		}
	}
	return out
}

func readRegString(hKey syscall.Handle, name string) (string, bool) {
	ptr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return "", false
	}
	var typ uint32
	var size uint32
	if err := syscall.RegQueryValueEx(hKey, ptr, nil, &typ, nil, &size); err != nil || size == 0 {
		return "", false
	}
	if typ != syscall.REG_SZ && typ != syscall.REG_EXPAND_SZ {
		return "", false
	}
	buf := make([]uint16, size/2+1)
	if err := syscall.RegQueryValueEx(hKey, ptr, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &size); err != nil {
		return "", false
	}
	return syscall.UTF16ToString(buf), true
}

func expandWinEnvVars(raw, home string) string {
	s := raw
	for i := 0; i < 8; i++ {
		start := strings.IndexByte(s, '%')
		if start < 0 {
			break
		}
		end := strings.IndexByte(s[start+1:], '%')
		if end < 0 {
			break
		}
		varName := s[start+1 : start+1+end]
		if varName == "" {
			break
		}
		val := os.Getenv(varName)
		if val == "" && strings.EqualFold(varName, "USERPROFILE") {
			val = home
		}
		if val == "" {
			break
		}
		s = s[:start] + val + s[start+end+2:]
	}
	return s
}

// collectSystemDrives enumera los discos accesibles del equipo (C:\, D:\, etc.).
func collectSystemDrives() []UserLocation {
	mask, _, _ := procGetLogicalDrives.Call()
	if mask == 0 {
		return []UserLocation{}
	}
	out := make([]UserLocation, 0, 4)
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		letter := string(rune('A' + i))
		root := letter + `:\`
		rootPtr, err := syscall.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		dtype, _, _ := procGetDriveTypeW.Call(uintptr(unsafe.Pointer(rootPtr)))
		if dtype != driveFixed && dtype != driveRemovable && dtype != driveRemote {
			continue
		}
		info, serr := os.Stat(root)
		if serr != nil || !info.IsDir() {
			continue
		}
		label := readVolumeLabel(rootPtr)
		name := "Disco local (" + letter + ":)"
		emoji := "💾"
		if dtype == driveRemovable {
			name = "Unidad extraíble (" + letter + ":)"
			emoji = "🔌"
		} else if dtype == driveRemote {
			name = "Unidad de red (" + letter + ":)"
			emoji = "🌐"
		}
		if label != "" {
			name = label + " (" + letter + ":)"
		}
		entries, files := quickCountDir(root)
		out = append(out, UserLocation{
			ID:      "drive-" + strings.ToLower(letter),
			Name:    name,
			Path:    root,
			Tone:    "blue",
			Emoji:   emoji,
			Entries: entries,
			Files:   files,
			Exists:  true,
			Kind:    "drive",
		})
	}
	return out
}

func readVolumeLabel(rootPtr *uint16) string {
	volBuf := make([]uint16, 261)
	r, _, _ := procGetVolumeInfoW.Call(
		uintptr(unsafe.Pointer(rootPtr)),
		uintptr(unsafe.Pointer(&volBuf[0])),
		uintptr(len(volBuf)),
		0, 0, 0, 0, 0,
	)
	if r == 0 {
		return ""
	}
	return strings.TrimSpace(syscall.UTF16ToString(volBuf))
}
