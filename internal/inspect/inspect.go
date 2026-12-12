package inspect

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// DefaultMaxFileSize es el límite de tamaño por archivo por defecto (64 MiB),
// coherente con internal/release.
const DefaultMaxFileSize int64 = 64 << 20

// Options configura la inspección de una carpeta.
type Options struct {
	MaxFileSize int64 // 0 => DefaultMaxFileSize
}

// Result es el resultado de inspeccionar una carpeta.
type Result struct {
	SuggestedTemplate string         `json:"suggestedTemplate"`
	Confidence        string         `json:"confidence"` // "high", "medium", "low"
	Reason            string         `json:"reason,omitempty"`
	FileCount         int            `json:"fileCount"`
	TotalBytes        int64          `json:"totalBytes"`
	FileTypes         map[string]int `json:"fileTypes"` // extensión -> cantidad
	Items             []Item         `json:"items"`
	Excluded          []string       `json:"excluded,omitempty"`
	Warnings          []string       `json:"warnings,omitempty"`
	Content           Content        `json:"content"` // content.json propuesto
}

// Item es un archivo detectado.
type Item struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Path        string `json:"path"`
	RelPath     string `json:"relPath"`
	Extension   string `json:"extension"`
	Size        int64  `json:"size"`
	ModTime     string `json:"modTime,omitempty"` // MD-1: fecha determinista RFC3339 UTC
	Type        string `json:"type"`              // wasm, image, pdf, etc.
	Description string `json:"description,omitempty"`
}

// Inspect recorre una carpeta con las opciones por defecto (64 MiB), clasifica
// sus archivos, sugiere el template más adecuado y genera un content.json borrador.
func Inspect(dir string) (*Result, error) {
	return InspectWithOptions(dir, Options{})
}

// InspectWithOptions recorre una carpeta aplicando opts (como el límite de tamaño).
func InspectWithOptions(dir string, opts Options) (*Result, error) {
	maxFileSize := opts.MaxFileSize
	if maxFileSize <= 0 {
		maxFileSize = DefaultMaxFileSize
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("inspect: %w", err)
	}
	fi, err := os.Stat(absDir)
	if err != nil {
		return nil, fmt.Errorf("inspect: %w", err)
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("inspect: %q no es una carpeta", dir)
	}

	res := &Result{
		FileTypes: make(map[string]int),
		Items:     []Item{},
	}

	usedIDs := make(map[string]int)

	err = filepath.WalkDir(absDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(absDir, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}

		name := d.Name()
		if d.IsDir() {
			switch {
			case name == ".git" || name == "node_modules":
				return filepath.SkipDir
			case strings.HasPrefix(name, "."):
				return filepath.SkipDir
			case rel == "site":
				// Ignorar la carpeta de salida site/ si ya fue generada previamente.
				return filepath.SkipDir
			}
			return nil
		}

		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if strings.HasPrefix(name, ".") {
			if strings.HasPrefix(strings.ToLower(name), ".env") {
				res.Warnings = append(res.Warnings, fmt.Sprintf("%s detectado (se ignorará por seguridad)", filepath.ToSlash(rel)))
			}
			return nil
		}

		info, err := d.Info()
		if err != nil {
			return err
		}

		relSlash := filepath.ToSlash(rel)
		if info.Size() > maxFileSize {
			res.Excluded = append(res.Excluded, fmt.Sprintf("%s (%s, límite %s)", relSlash, formatBytes(info.Size()), formatBytes(maxFileSize)))
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s supera el límite de tamaño (%s > %s) y quedará excluido; usá --max-file-size para subir el límite", relSlash, formatBytes(info.Size()), formatBytes(maxFileSize)))
			return nil
		}

		ext := strings.ToLower(filepath.Ext(name))
		fileType := classifyExtension(ext)

		extKey := ext
		if extKey == "" {
			extKey = "(sin extensión)"
		}
		res.FileTypes[extKey]++
		res.FileCount++
		res.TotalBytes += info.Size()

		baseID := slugify(strings.TrimSuffix(name, filepath.Ext(name)))
		if baseID == "" {
			baseID = "item"
		}
		id := uniqueID(baseID, usedIDs)

		res.Items = append(res.Items, Item{
			ID:        id,
			Name:      humanName(name),
			Path:      filepath.ToSlash(p),
			RelPath:   relSlash,
			Extension: ext,
			Size:      info.Size(),
			ModTime:   info.ModTime().UTC().Format(time.RFC3339),
			Type:      fileType,
		})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("inspect: %w", err)
	}

	if res.FileCount == 0 {
		if len(res.Excluded) > 0 {
			return nil, fmt.Errorf("inspect: todos los archivos de %q superan el límite de tamaño (%s); usá --max-file-size para subir el límite", dir, formatBytes(maxFileSize))
		}
		return nil, fmt.Errorf("inspect: la carpeta %q está vacía o no contiene archivos válidos", dir)
	}

	sort.Slice(res.Items, func(i, j int) bool {
		return res.Items[i].RelPath < res.Items[j].RelPath
	})

	dctx := NewDetectContext(absDir, res.Items)
	tmpl, conf, reason := DetectTemplateWithReason(dctx)
	res.SuggestedTemplate = tmpl
	res.Confidence = conf
	res.Reason = reason

	// Aviso PL-2: si la carpeta parece un proyecto web sin compilar (package.json).
	if _, hasPkg := dctx.HasFile("package.json"); hasPkg {
		res.Warnings = append(res.Warnings, "se detectó package.json (proyecto sin compilar): si tu proyecto necesita compilación, apuntá a la carpeta compilada (p. ej. dist/ o build/)")
	}

	folderTitle := humanTitle(filepath.Base(absDir))
	res.Content = BuildContentWithRoot(folderTitle, res.Items, tmpl, absDir)

	return res, nil
}

// BuildContent construye un objeto Content válido para el template indicado a
// partir de los items detectados en la carpeta.
func BuildContent(title string, items []Item, templateName string) Content {
	return BuildContentWithRoot(title, items, templateName, "")
}

// BuildContentWithRoot construye Content usando el registro de plantillas y
// permitiendo a las plantillas leer metadatos del comienzo de los archivos en rootDir.
func BuildContentWithRoot(title string, items []Item, templateName, rootDir string) Content {
	if title == "" {
		title = "Mi Sitio"
	}
	c := Content{
		Version:     1,
		Template:    templateName,
		Title:       title,
		Description: defaultDescription(templateName, len(items)),
		Theme:       "auto",
		Items:       []ContentItem{},
	}

	if spec, ok := LookupTemplate(templateName); ok {
		if spec.DefaultTheme != "" {
			c.Theme = spec.DefaultTheme
		}
		if spec.DefaultDescription != nil {
			c.Description = spec.DefaultDescription(len(items))
		}
		if spec.BuildItems != nil {
			c.Items = spec.BuildItems(items, rootDir)
			enrichDeterministicMetadata(c.Items, items)
			return c
		}
	}

	c.Items = buildDefaultAssetItems(items, "assets")
	enrichDeterministicMetadata(c.Items, items)
	return c
}

// enrichDeterministicMetadata garantiza que todos los ítems de content.json
// incluyan metadatos deterministas (tipo, tamaño, extensión y fecha RFC3339)
// calculados por el motor sin IA ni llamadas externas (MD-1, R6).
func enrichDeterministicMetadata(contentItems []ContentItem, srcItems []Item) {
	byID := make(map[string]Item, len(srcItems))
	for _, it := range srcItems {
		byID[it.ID] = it
	}
	for i := range contentItems {
		src, ok := byID[contentItems[i].ID]
		if !ok {
			continue
		}
		if contentItems[i].Extra == nil {
			contentItems[i].Extra = map[string]any{}
		}
		if _, exists := contentItems[i].Extra["size"]; !exists {
			contentItems[i].Extra["size"] = src.Size
		}
		if _, exists := contentItems[i].Extra["extension"]; !exists {
			contentItems[i].Extra["extension"] = src.Extension
		}
		if _, exists := contentItems[i].Extra["modTime"]; !exists && src.ModTime != "" {
			contentItems[i].Extra["modTime"] = src.ModTime
		}
	}
}

func buildWasmItems(items []Item) []ContentItem {
	byRel := make(map[string]Item, len(items))
	wasmPerDir := make(map[string]int)
	var wasmItems []Item
	var imageByStem = make(map[string]string)

	for _, it := range items {
		byRel[it.RelPath] = it
		dir := path.Dir(it.RelPath)
		stem := strings.ToLower(strings.TrimSuffix(path.Base(it.RelPath), it.Extension))
		if it.Type == "wasm" {
			wasmItems = append(wasmItems, it)
			wasmPerDir[dir]++
		} else if it.Type == "image" {
			imageByStem[stem] = it.RelPath
		}
	}

	// Si el usuario forzó wasm-games en una carpeta sin archivos .wasm,
	// incluimos todos los items para no fallar silenciosamente.
	if len(wasmItems) == 0 {
		out := make([]ContentItem, 0, len(items))
		for _, it := range items {
			out = append(out, ContentItem{
				ID:    it.ID,
				Name:  it.Name,
				Entry: "games/" + it.RelPath,
				Type:  it.Type,
				Extra: map[string]any{
					"size":      it.Size,
					"extension": it.Extension,
					"modTime":   it.ModTime,
				},
			})
		}
		return out
	}

	usedIDs := make(map[string]int)
	out := make([]ContentItem, 0, len(wasmItems))
	for _, w := range wasmItems {
		dir := path.Dir(w.RelPath)
		baseNoExt := strings.TrimSuffix(path.Base(w.RelPath), w.Extension)
		stemLower := strings.ToLower(baseNoExt)

		// Determinar el entry más apropiado para el juego WASM.
		entryRel := w.RelPath
		sameNameHTML := joinRel(dir, baseNoExt+".html")
		dirIndexHTML := joinRel(dir, "index.html")
		sameNameJS := joinRel(dir, baseNoExt+".js")

		if _, ok := byRel[sameNameHTML]; ok {
			entryRel = sameNameHTML
		} else if _, ok := byRel[dirIndexHTML]; ok && wasmPerDir[dir] == 1 {
			entryRel = dirIndexHTML
		} else if _, ok := byRel[sameNameJS]; ok {
			entryRel = sameNameJS
		}

		name := humanTitle(baseNoExt)
		if (stemLower == "index" || stemLower == "main" || stemLower == "game") && dir != "." {
			name = humanTitle(path.Base(dir))
		}
		id := uniqueID(slugify(name), usedIDs)

		thumb := ""
		if imgRel, ok := imageByStem[stemLower]; ok {
			thumb = "games/" + imgRel
		} else if dir != "." {
			if imgRel, ok := imageByStem[strings.ToLower(path.Base(dir))]; ok {
				thumb = "games/" + imgRel
			}
		}

		extra := map[string]any{
			"wasm":      "games/" + w.RelPath,
			"size":      w.Size,
			"extension": w.Extension,
			"modTime":   w.ModTime,
		}
		if _, ok := byRel[dirIndexHTML]; ok {
			extra["html"] = "games/" + dirIndexHTML
		}

		out = append(out, ContentItem{
			ID:          id,
			Name:        name,
			Description: fmt.Sprintf(" Módulo WebAssembly (%s)", formatBytes(w.Size)),
			Entry:       "games/" + entryRel,
			Thumb:       thumb,
			Type:        "wasm",
			Extra:       extra,
		})
	}
	for i := range out {
		out[i].Description = strings.TrimSpace(out[i].Description)
	}
	return out
}

func buildPhotoItems(items []Item) []ContentItem {
	var filtered []Item
	for _, it := range items {
		if it.Type == "image" {
			filtered = append(filtered, it)
		}
	}
	if len(filtered) == 0 {
		filtered = items
	}
	out := make([]ContentItem, 0, len(filtered))
	for _, it := range filtered {
		entry := "assets/" + it.RelPath
		thumb := ""
		if it.Type == "image" {
			thumb = entry
		}
		out = append(out, ContentItem{
			ID:    it.ID,
			Name:  it.Name,
			Entry: entry,
			Thumb: thumb,
			Type:  it.Type,
			Extra: map[string]any{
				"size":      it.Size,
				"extension": it.Extension,
				"modTime":   it.ModTime,
			},
		})
	}
	return out
}

func buildDocItems(items []Item) []ContentItem {
	var filtered []Item
	for _, it := range items {
		if it.Type == "markdown" || it.Type == "doc" || it.Type == "pdf" {
			filtered = append(filtered, it)
		}
	}
	if len(filtered) == 0 {
		filtered = items
	}
	out := make([]ContentItem, 0, len(filtered))
	for _, it := range filtered {
		out = append(out, ContentItem{
			ID:    it.ID,
			Name:  it.Name,
			Entry: "assets/" + it.RelPath,
			Type:  it.Type,
			Extra: map[string]any{
				"size":      it.Size,
				"extension": it.Extension,
				"modTime":   it.ModTime,
			},
		})
	}
	return out
}

func joinRel(dir, file string) string {
	if dir == "." || dir == "" {
		return file
	}
	return dir + "/" + file
}

func classifyExtension(ext string) string {
	switch ext {
	case ".wasm":
		return "wasm"
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif", ".heic", ".bmp", ".svg", ".ico":
		return "image"
	case ".pdf":
		return "pdf"
	case ".cbz", ".cbr":
		return "comic"
	case ".md", ".markdown":
		return "markdown"
	case ".txt", ".doc", ".docx", ".odt", ".rtf", ".epub", ".ppt", ".pptx", ".xls", ".xlsx":
		return "doc"
	case ".mp3", ".wav", ".ogg", ".flac", ".aac", ".m4a", ".opus":
		return "audio"
	case ".mp4", ".webm", ".mkv", ".mov", ".avi", ".ogv":
		return "video"
	case ".json", ".csv", ".tsv", ".xml", ".yaml", ".yml", ".toml", ".sql", ".db", ".sqlite":
		return "data"
	default:
		return "other"
	}
}

func isArchiveExt(ext string) bool {
	switch ext {
	case ".zip", ".tar", ".gz", ".tgz", ".7z", ".rar", ".bz2", ".xz":
		return true
	default:
		return false
	}
}

func slugify(s string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		default:
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

func uniqueID(base string, used map[string]int) string {
	if base == "" {
		base = "item"
	}
	used[base]++
	if used[base] == 1 {
		return base
	}
	for {
		candidate := fmt.Sprintf("%s-%d", base, used[base])
		if used[candidate] == 0 {
			used[candidate] = 1
			return candidate
		}
		used[base]++
	}
}

func humanName(filename string) string {
	ext := filepath.Ext(filename)
	stem := strings.TrimSuffix(filename, ext)
	if stem == "" {
		return filename
	}
	return humanTitle(stem)
}

func humanTitle(s string) string {
	s = strings.NewReplacer("-", " ", "_", " ", ".", " ").Replace(s)
	words := strings.Fields(s)
	if len(words) == 0 {
		return "Sitio"
	}
	for i, w := range words {
		if len(w) > 0 {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

func defaultDescription(templateName string, count int) string {
	if spec, ok := LookupTemplate(templateName); ok && spec.DefaultDescription != nil {
		return spec.DefaultDescription(count)
	}
	return fmt.Sprintf("Galería de archivos (%d elementos)", count)
}

func formatBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}
