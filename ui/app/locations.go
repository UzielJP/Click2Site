package app

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// UserLocation representa una carpeta estándar, raíz de usuario o unidad del
// dispositivo para la vista inicial y la barra lateral de Suisō (solo lectura).
type UserLocation struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	Tone    string `json:"tone"`  // gold, blue, green, purple, orange
	Emoji   string `json:"emoji"` // glifo simple para la carpeta
	Entries int    `json:"entries"`
	Files   int    `json:"files"`
	Exists  bool   `json:"exists"`
	Kind    string `json:"kind,omitempty"` // "known", "home", "drive"
}

func (s *Server) handleLocations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	home, _ := os.UserHomeDir()
	locs := collectUserLocations(home)
	primaryHome := detectPrimaryUserHome(home, locs)
	primaryDrive, primaryRelDir := splitPathFromDrive(primaryHome)
	drives := collectSystemDrives()
	userRoots := collectUserRoots(home, primaryHome)

	totalFiles := 0
	for _, l := range locs {
		totalFiles += l.Files
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"home":          home,
		"primaryHome":   primaryHome,
		"primaryDrive":  primaryDrive,
		"primaryRelDir": primaryRelDir,
		"drives":        drives,
		"userRoots":     userRoots,
		"locations":     locs,
		"totalFiles":    totalFiles,
	})
}

func collectUserLocations(home string) []UserLocation {
	if strings.TrimSpace(home) == "" {
		return []UserLocation{}
	}
	osKnown := platformKnownFolders(home)
	defs := []struct {
		id         string
		name       string
		candidates []string
		tone       string
		emoji      string
	}{
		{"downloads", "Descargas", []string{"Downloads", "Descargas"}, "gold", "↓"},
		{"documents", "Documentos", []string{"Documents", "Documentos", "OneDrive/Documents", "OneDrive/Documentos"}, "blue", "📄"},
		{"desktop", "Escritorio", []string{"Desktop", "Escritorio", "OneDrive/Desktop", "OneDrive/Escritorio"}, "gold", "🖥"},
		{"pictures", "Imágenes", []string{"Pictures", "Imágenes", "OneDrive/Pictures", "OneDrive/Imágenes"}, "purple", "🖼"},
		{"music", "Música", []string{"Music", "Música"}, "green", "♫"},
		{"videos", "Videos", []string{"Videos", "Vídeos"}, "orange", "▶"},
	}

	out := make([]UserLocation, 0, len(defs))
	for _, d := range defs {
		resolved := ""
		if cand := strings.TrimSpace(osKnown[d.id]); cand != "" {
			if info, err := os.Stat(cand); err == nil && info.IsDir() {
				resolved = filepath.Clean(cand)
			}
		}
		if resolved == "" {
			for _, rel := range d.candidates {
				cand := filepath.Join(home, filepath.FromSlash(rel))
				if info, err := os.Stat(cand); err == nil && info.IsDir() {
					resolved = filepath.Clean(cand)
					break
				}
			}
		}
		if resolved == "" {
			continue
		}
		entries, files := quickCountDir(resolved)
		out = append(out, UserLocation{
			ID:      d.id,
			Name:    d.name,
			Path:    resolved,
			Tone:    d.tone,
			Emoji:   d.emoji,
			Entries: entries,
			Files:   files,
			Exists:  true,
			Kind:    "known",
		})
	}
	return out
}

// detectPrimaryUserHome determina la raíz principal de carpetas del usuario.
// En Windows, si las carpetas estándar (Escritorio, Documentos, Descargas, etc.)
// fueron redirigidas a otro disco (ej. D:\Users\Usuario), devuelve esa raíz para
// que el usuario vea todas sus carpetas reales en ese disco desde el inicio.
func detectPrimaryUserHome(home string, locs []UserLocation) string {
	cleanHome := filepath.Clean(strings.TrimSpace(home))
	counts := make(map[string]int)
	canonical := make(map[string]string)
	bestKey := ""
	bestCount := 0
	for _, l := range locs {
		if strings.TrimSpace(l.Path) == "" {
			continue
		}
		parent := filepath.Clean(filepath.Dir(l.Path))
		if parent == "" || parent == "." || parent == l.Path {
			continue
		}
		key := strings.ToLower(parent)
		counts[key]++
		if _, ok := canonical[key]; !ok {
			canonical[key] = parent
		}
		if counts[key] > bestCount {
			bestCount = counts[key]
			bestKey = key
		}
	}
	if bestCount >= 2 && bestKey != "" {
		cand := canonical[bestKey]
		if info, err := os.Stat(cand); err == nil && info.IsDir() {
			return cand
		}
	}
	if cleanHome != "" && cleanHome != "." {
		if info, err := os.Stat(cleanHome); err == nil && info.IsDir() {
			return cleanHome
		}
	}
	return cleanHome
}

func collectUserRoots(home, primaryHome string) []UserLocation {
	out := make([]UserLocation, 0, 2)
	seen := make(map[string]bool)
	add := func(id, label, p, emoji string) {
		clean := filepath.Clean(strings.TrimSpace(p))
		if clean == "" || clean == "." {
			return
		}
		key := strings.ToLower(clean)
		if seen[key] {
			return
		}
		info, err := os.Stat(clean)
		if err != nil || !info.IsDir() {
			return
		}
		seen[key] = true
		entries, files := quickCountDir(clean)
		out = append(out, UserLocation{
			ID:      id,
			Name:    label,
			Path:    clean,
			Tone:    "blue",
			Emoji:   emoji,
			Entries: entries,
			Files:   files,
			Exists:  true,
			Kind:    "home",
		})
	}

	if primaryHome != "" {
		base := filepath.Base(primaryHome)
		vol := filepath.VolumeName(primaryHome)
		lbl := "Mi usuario"
		if base != "" && base != "." && base != string(filepath.Separator) {
			if vol != "" {
				lbl = base + " (" + vol + ")"
			} else {
				lbl = base
			}
		}
		add("home", lbl, primaryHome, "🏠")
	}
	if home != "" {
		base := filepath.Base(home)
		vol := filepath.VolumeName(home)
		lbl := "Perfil de usuario"
		if base != "" && base != "." && vol != "" {
			lbl = base + " (" + vol + ")"
		}
		add("profile", lbl, home, "👤")
	}
	return out
}

// splitPathFromDrive descompone una ruta absoluta en (raíz de disco, subcarpeta relativa)
// para permitir navegar hacia arriba hasta la raíz del disco y volver a "Esta PC".
func splitPathFromDrive(p string) (driveRoot, relDir string) {
	clean := filepath.Clean(strings.TrimSpace(p))
	if clean == "" || clean == "." {
		return "", ""
	}
	if vol := filepath.VolumeName(clean); vol != "" {
		// Evitar descomponer rutas UNC (\\servidor\recurso) más allá del recurso.
		if strings.HasPrefix(vol, `\\`) {
			return clean, ""
		}
		driveRoot = vol + string(filepath.Separator)
		rel, err := filepath.Rel(driveRoot, clean)
		if err != nil || rel == "." {
			return driveRoot, ""
		}
		return driveRoot, filepath.ToSlash(rel)
	}
	if strings.HasPrefix(clean, "/") {
		rel := strings.TrimPrefix(filepath.ToSlash(clean), "/")
		return "/", rel
	}
	return clean, ""
}

func quickCountDir(dir string) (entries int, files int) {
	list, err := os.ReadDir(dir)
	if err != nil {
		return 0, 0
	}
	for _, de := range list {
		name := de.Name()
		if strings.HasPrefix(name, ".") || strings.EqualFold(name, "desktop.ini") || strings.EqualFold(name, "thumbs.db") || strings.EqualFold(name, "ntuser.dat") {
			continue
		}
		entries++
		if !de.IsDir() {
			files++
		}
	}
	return entries, files
}
