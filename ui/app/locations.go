package app

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// UserLocation representa una carpeta estándar del dispositivo para la vista
// inicial "Esta PC" y la barra lateral de Suisō (solo lectura).
type UserLocation struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	Tone    string `json:"tone"`  // gold, blue, green, purple, orange
	Emoji   string `json:"emoji"` // glifo simple para la carpeta
	Entries int    `json:"entries"`
	Files   int    `json:"files"`
	Exists  bool   `json:"exists"`
}

func (s *Server) handleLocations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	home, _ := os.UserHomeDir()
	locs := collectUserLocations(home)
	totalFiles := 0
	for _, l := range locs {
		totalFiles += l.Files
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"home":       home,
		"locations":  locs,
		"totalFiles": totalFiles,
	})
}

func collectUserLocations(home string) []UserLocation {
	if strings.TrimSpace(home) == "" {
		return []UserLocation{}
	}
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
		for _, rel := range d.candidates {
			cand := filepath.Join(home, filepath.FromSlash(rel))
			if info, err := os.Stat(cand); err == nil && info.IsDir() {
				resolved = cand
				break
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
		})
	}
	return out
}

func quickCountDir(dir string) (entries int, files int) {
	list, err := os.ReadDir(dir)
	if err != nil {
		return 0, 0
	}
	for _, de := range list {
		name := de.Name()
		if strings.HasPrefix(name, ".") || strings.EqualFold(name, "desktop.ini") || strings.EqualFold(name, "thumbs.db") {
			continue
		}
		entries++
		if !de.IsDir() {
			files++
		}
	}
	return entries, files
}
