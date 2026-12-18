//go:build !windows

package app

import (
	"os"
	"path/filepath"
	"strings"
)

func platformKnownFolders(home string) map[string]string {
	out := make(map[string]string)
	// En Linux, respetar ~/.config/user-dirs.dirs si existe.
	cfgPath := filepath.Join(home, ".config", "user-dirs.dirs")
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return out
	}
	keyMap := map[string]string{
		"XDG_DOWNLOAD_DIR":  "downloads",
		"XDG_DOCUMENTS_DIR": "documents",
		"XDG_DESKTOP_DIR":   "desktop",
		"XDG_PICTURES_DIR":  "pictures",
		"XDG_MUSIC_DIR":     "music",
		"XDG_VIDEOS_DIR":    "videos",
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		id, ok := keyMap[strings.TrimSpace(k)]
		if !ok {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"`)
		v = strings.ReplaceAll(v, "$HOME", home)
		if v != "" {
			out[id] = filepath.Clean(v)
		}
	}
	return out
}

func collectSystemDrives() []UserLocation {
	entries, files := quickCountDir("/")
	return []UserLocation{
		{
			ID:      "drive-root",
			Name:    "Disco del sistema (/)",
			Path:    "/",
			Tone:    "blue",
			Emoji:   "💾",
			Entries: entries,
			Files:   files,
			Exists:  true,
			Kind:    "drive",
		},
	}
}
