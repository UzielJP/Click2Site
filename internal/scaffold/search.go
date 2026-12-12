package scaffold

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"click2site/internal/inspect"
	"click2site/internal/release"
)

const (
	maxIndexedFileBytes = 64 * 1024
	maxIndexedTextRunes = 6000
)

// SearchIndexEntry describe un documento o archivo indexado para la búsqueda
// local sin dependencias externas dentro de docs y file-gallery (Hito 11 · AG-2).
type SearchIndexEntry struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Filename string `json:"filename"`
	Path     string `json:"path"`
	Type     string `json:"type,omitempty"`
	Size     int64  `json:"size,omitempty"`
	ModTime  string `json:"modTime,omitempty"`
	Text     string `json:"text,omitempty"`
}

// SearchIndex es el archivo site/search-index.json generado al armar el sitio.
type SearchIndex struct {
	Version  int                `json:"version"`
	Template string             `json:"template"`
	Entries  []SearchIndexEntry `json:"entries"`
}

func supportsSearchIndex(tmpl string) bool {
	return tmpl == "docs" || tmpl == "file-gallery"
}

func isIndexableTextExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".md", ".markdown", ".txt", ".csv", ".tsv", ".json", ".yaml", ".yml", ".toml", ".xml", ".sql", ".log", ".ini", ".cfg", ".html", ".htm":
		return true
	default:
		return false
	}
}

// writeSearchIndex genera site/search-index.json respetando estrictamente las
// exclusiones y el escáner de secretos (AG-2): nunca indexa archivos que no se
// publican ni texto que contenga posibles secretos.
func writeSearchIndex(outDir string, content *inspect.Content) (int64, error) {
	if content == nil || !supportsSearchIndex(content.Template) {
		return 0, nil
	}
	idx := SearchIndex{
		Version:  1,
		Template: content.Template,
		Entries:  make([]SearchIndexEntry, 0, len(content.Items)),
	}

	for _, it := range content.Items {
		if it.Entry == "" {
			continue
		}
		relSlash := filepath.ToSlash(strings.TrimPrefix(it.Entry, "./"))
		// Excluir cualquier dotfile o ruta fuera de outDir.
		if strings.HasPrefix(filepath.Base(relSlash), ".") || strings.Contains(relSlash, "..") {
			continue
		}
		fullPath := filepath.Join(outDir, filepath.FromSlash(relSlash))
		fi, err := os.Lstat(fullPath)
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}

		entry := SearchIndexEntry{
			ID:       it.ID,
			Title:    it.Name,
			Filename: filepath.Base(relSlash),
			Path:     relSlash,
			Type:     it.Type,
			Size:     fi.Size(),
		}
		if it.Extra != nil {
			if mt, ok := it.Extra["modTime"].(string); ok && mt != "" {
				entry.ModTime = mt
			}
		}

		ext := filepath.Ext(relSlash)
		if isIndexableTextExt(ext) {
			// Respetar el escáner de secretos antes de copiar texto al índice (AG-2).
			findings, unreviewed, scanErr := release.ScanFilePath(fullPath, relSlash)
			if scanErr == nil && !unreviewed && len(findings) == 0 {
				if txt := readIndexText(fullPath); txt != "" {
					entry.Text = txt
				}
			}
		}
		idx.Entries = append(idx.Entries, entry)
	}

	raw, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return 0, err
	}
	raw = append(raw, '\n')
	dst := filepath.Join(outDir, "search-index.json")
	if err := os.WriteFile(dst, raw, 0o644); err != nil {
		return 0, err
	}
	return int64(len(raw)), nil
}

func readIndexText(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxIndexedFileBytes))
	if err != nil || len(raw) == 0 {
		return ""
	}
	if bytes.IndexByte(raw, 0) >= 0 || !utf8.Valid(raw) {
		return ""
	}
	return normalizeSearchText(string(raw), maxIndexedTextRunes)
}

func normalizeSearchText(s string, maxRunes int) string {
	var b strings.Builder
	b.Grow(min(len(s), maxRunes))
	lastSpace := true
	runes := 0
	for _, r := range s {
		if unicode.IsSpace(r) || r == '#' || r == '`' || r == '*' || r == '|' {
			if !lastSpace && runes < maxRunes {
				b.WriteByte(' ')
				runes++
				lastSpace = true
			}
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		if runes >= maxRunes {
			break
		}
		b.WriteRune(r)
		runes++
		lastSpace = false
	}
	return strings.TrimSpace(b.String())
}
