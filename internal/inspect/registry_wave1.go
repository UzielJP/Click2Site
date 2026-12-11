package inspect

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

var (
	datedMDRe      = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})[-_ ]`)
	sequentialMDRe = regexp.MustCompile(`^\d{2,3}[-_]`)
	frontDateRe    = regexp.MustCompile(`(?im)^date\s*:\s*["']?(\d{4}-\d{2}-\d{2})["']?`)
	frontTagsRe    = regexp.MustCompile(`(?im)^tags\s*:\s*(.+)$`)
	slidesMarkerRe = regexp.MustCompile(`(?im)^slides\s*:\s*true\b`)
	kanbanColRe    = regexp.MustCompile(`(?m)^##\s+\S`)
	kanbanTaskRe   = regexp.MustCompile(`(?m)^\s*[-*]\s+\[[ xX]\]\s+`)
)

func init() {
	// Orden 2 (prioridad 20): link-hub — links.json y pocos archivos más (PL-8).
	RegisterTemplate(TemplateSpec{
		Name:        "link-hub",
		Priority:    20,
		AssetSubdir: "assets",
		Detect: func(ctx *DetectContext) DetectMatch {
			if _, ok := ctx.HasFile("links.json"); !ok {
				return DetectMatch{}
			}
			if len(ctx.CountableItems()) <= 5 {
				return DetectMatch{
					Matched:    true,
					Confidence: "high",
					Reason:     "contiene links.json con pocos archivos complementarios",
				}
			}
			return DetectMatch{}
		},
		BuildItems: func(items []Item, _ string) []ContentItem {
			var avatar string
			for _, it := range items {
				if it.Type == "image" {
					avatar = "assets/" + it.RelPath
					stem := strings.ToLower(strings.TrimSuffix(path.Base(it.RelPath), it.Extension))
					if stem == "avatar" || stem == "profile" || stem == "perfil" {
						break
					}
				}
			}
			out := buildDefaultAssetItems(items, "assets")
			for i := range out {
				if strings.EqualFold(path.Base(out[i].Entry), "links.json") {
					if out[i].Extra == nil {
						out[i].Extra = map[string]any{}
					}
					out[i].Extra["role"] = "links"
					if avatar != "" {
						out[i].Thumb = avatar
						out[i].Extra["avatar"] = avatar
					}
				}
			}
			return out
		},
		DefaultDescription: func(_ int) string {
			return "Página personal de enlaces"
		},
		MismatchWarning: func(items []Item) string {
			for _, it := range items {
				if strings.EqualFold(it.RelPath, "links.json") {
					return ""
				}
			}
			return "el template 'link-hub' espera un archivo links.json en la raíz"
		},
	})

	// Orden 4 (prioridad 40): slides — slides.md, *.slides.md, slides: true o 01-*.md (PL-5).
	RegisterTemplate(TemplateSpec{
		Name:        "slides",
		Priority:    40,
		AssetSubdir: "assets",
		Detect: func(ctx *DetectContext) DetectMatch {
			seqCount := 0
			for _, it := range ctx.Items {
				if it.Type != "markdown" {
					continue
				}
				base := strings.ToLower(path.Base(it.RelPath))
				if base == "slides.md" || strings.HasSuffix(base, ".slides.md") {
					return DetectMatch{
						Matched:    true,
						Confidence: "high",
						Reason:     fmt.Sprintf("archivo de presentación detectado (%s)", it.RelPath),
					}
				}
				if head, err := ctx.PeekHead(it.RelPath, 1024); err == nil && slidesMarkerRe.Match(head) {
					return DetectMatch{
						Matched:    true,
						Confidence: "high",
						Reason:     fmt.Sprintf("marca 'slides: true' detectada en %s", it.RelPath),
					}
				}
				if sequentialMDRe.MatchString(base) {
					seqCount++
				}
			}
			countable := ctx.CountableItems()
			if seqCount >= 2 && len(countable) > 0 && float64(seqCount)/float64(len(countable)) >= 0.6 {
				return DetectMatch{
					Matched:    true,
					Confidence: "medium",
					Reason:     fmt.Sprintf("%d archivos Markdown secuenciales (01-*.md, 02-*.md)", seqCount),
				}
			}
			return DetectMatch{}
		},
		BuildItems: func(items []Item, rootDir string) []ContentItem {
			dctx := NewDetectContext(rootDir, items)
			var out []ContentItem
			for _, it := range items {
				if it.Type != "markdown" {
					continue
				}
				base := strings.ToLower(path.Base(it.RelPath))
				splitByHR := base == "slides.md" || strings.HasSuffix(base, ".slides.md")
				if !splitByHR {
					if head, err := dctx.PeekHead(it.RelPath, 1024); err == nil && slidesMarkerRe.Match(head) {
						splitByHR = true
					}
				}
				out = append(out, ContentItem{
					ID:    it.ID,
					Name:  it.Name,
					Entry: "assets/" + it.RelPath,
					Type:  "markdown",
					Extra: map[string]any{
						"size":      it.Size,
						"extension": it.Extension,
						"splitByHR": splitByHR,
					},
				})
			}
			if len(out) == 0 {
				return buildDefaultAssetItems(items, "assets")
			}
			return out
		},
		DefaultDescription: func(_ int) string {
			return "Presentación interactiva en Markdown"
		},
		MismatchWarning: func(items []Item) string {
			for _, it := range items {
				if it.Type == "markdown" {
					return ""
				}
			}
			return "el template 'slides' fue seleccionado pero no se detectaron archivos Markdown"
		},
	})

	// Orden 5 (prioridad 50): kanban — TODO.md, ROADMAP.md o BOARD.md con columnas (PL-7).
	RegisterTemplate(TemplateSpec{
		Name:        "kanban",
		Priority:    50,
		AssetSubdir: "assets",
		Detect: func(ctx *DetectContext) DetectMatch {
			countable := ctx.CountableItems()
			if len(countable) > 5 {
				return DetectMatch{}
			}
			for _, name := range []string{"todo.md", "roadmap.md", "board.md"} {
				if it, ok := ctx.HasFile(name); ok {
					head, err := ctx.PeekHead(it.RelPath, 4096)
					if err == nil && kanbanColRe.Match(head) && kanbanTaskRe.Match(head) {
						return DetectMatch{
							Matched:    true,
							Confidence: "high",
							Reason:     fmt.Sprintf("tablero estructurado con columnas y tareas en %s", it.RelPath),
						}
					}
				}
			}
			return DetectMatch{}
		},
		BuildItems: func(items []Item, _ string) []ContentItem {
			var boards []Item
			for _, it := range items {
				base := strings.ToLower(path.Base(it.RelPath))
				if base == "todo.md" || base == "roadmap.md" || base == "board.md" || it.Type == "markdown" {
					boards = append(boards, it)
				}
			}
			if len(boards) == 0 {
				return buildDefaultAssetItems(items, "assets")
			}
			return buildDefaultAssetItems(boards, "assets")
		},
		DefaultDescription: func(_ int) string {
			return "Tablero Kanban de solo lectura"
		},
		MismatchWarning: func(items []Item) string {
			for _, it := range items {
				if it.Type == "markdown" {
					return ""
				}
			}
			return "el template 'kanban' espera un archivo Markdown (TODO.md, ROADMAP.md o BOARD.md)"
		},
	})

	// Orden 11 (prioridad 110): audio-player — ≥70% archivos de audio (PL-3).
	RegisterTemplate(TemplateSpec{
		Name:        "audio-player",
		Priority:    110,
		AssetSubdir: "assets",
		Detect: func(ctx *DetectContext) DetectMatch {
			countable := ctx.CountableItems()
			audioCount := 0
			for _, it := range countable {
				if it.Type == "audio" {
					audioCount++
				}
			}
			if len(countable) > 0 && audioCount >= 1 && float64(audioCount)/float64(len(countable)) >= 0.7 {
				return DetectMatch{
					Matched:    true,
					Confidence: "high",
					Reason:     fmt.Sprintf("%d de %d archivos son pistas de audio (≥70%%)", audioCount, len(countable)),
				}
			}
			return DetectMatch{}
		},
		BuildItems: func(items []Item, _ string) []ContentItem {
			cover := ""
			for _, it := range items {
				if it.Type == "image" {
					if cover == "" {
						cover = "assets/" + it.RelPath
					}
					stem := strings.ToLower(strings.TrimSuffix(path.Base(it.RelPath), it.Extension))
					if stem == "cover" || stem == "portada" || stem == "folder" {
						cover = "assets/" + it.RelPath
						break
					}
				}
			}
			var out []ContentItem
			track := 1
			for _, it := range items {
				if it.Type != "audio" {
					continue
				}
				out = append(out, ContentItem{
					ID:    it.ID,
					Name:  it.Name,
					Entry: "assets/" + it.RelPath,
					Thumb: cover,
					Type:  "audio",
					Extra: map[string]any{
						"size":          it.Size,
						"extension":     it.Extension,
						"track":         track,
						"allowDownload": true,
					},
				})
				track++
			}
			if len(out) == 0 {
				return buildDefaultAssetItems(items, "assets")
			}
			return out
		},
		DefaultDescription: func(count int) string {
			return fmt.Sprintf("Reproductor de audio (%d elementos)", count)
		},
		MismatchWarning: func(items []Item) string {
			for _, it := range items {
				if it.Type == "audio" {
					return ""
				}
			}
			return "el template 'audio-player' fue seleccionado pero no se detectaron archivos de audio"
		},
	})

	// Orden 12 (prioridad 120): data-explorer — ≥60% CSV, TSV o JSON tabular (PL-4).
	RegisterTemplate(TemplateSpec{
		Name:        "data-explorer",
		Priority:    120,
		AssetSubdir: "assets",
		Detect: func(ctx *DetectContext) DetectMatch {
			countable := ctx.CountableItems()
			dataCount := 0
			for _, it := range countable {
				switch it.Extension {
				case ".csv", ".tsv":
					dataCount++
				case ".json":
					if isTabularJSON(ctx, it.RelPath) {
						dataCount++
					}
				}
			}
			if len(countable) > 0 && dataCount >= 1 && float64(dataCount)/float64(len(countable)) >= 0.6 {
				return DetectMatch{
					Matched:    true,
					Confidence: "high",
					Reason:     fmt.Sprintf("%d de %d archivos son tablas CSV/TSV/JSON (≥60%%)", dataCount, len(countable)),
				}
			}
			return DetectMatch{}
		},
		BuildItems: func(items []Item, _ string) []ContentItem {
			var out []ContentItem
			for _, it := range items {
				if it.Extension != ".csv" && it.Extension != ".tsv" && it.Extension != ".json" {
					continue
				}
				format := strings.TrimPrefix(it.Extension, ".")
				out = append(out, ContentItem{
					ID:    it.ID,
					Name:  it.Name,
					Entry: "assets/" + it.RelPath,
					Type:  "data",
					Extra: map[string]any{
						"size":      it.Size,
						"extension": it.Extension,
						"format":    format,
					},
				})
			}
			if len(out) == 0 {
				return buildDefaultAssetItems(items, "assets")
			}
			return out
		},
		DefaultDescription: func(count int) string {
			return fmt.Sprintf("Explorador interactivo de datos (%d tablas)", count)
		},
		MismatchWarning: func(items []Item) string {
			for _, it := range items {
				if it.Extension == ".csv" || it.Extension == ".tsv" || it.Extension == ".json" {
					return "aviso de privacidad: todos los datos de los archivos CSV/TSV/JSON quedarán públicos al publicar"
				}
			}
			return "el template 'data-explorer' espera archivos .csv, .tsv o .json de objetos"
		},
	})

	// Orden 13 (prioridad 130): changelog — ≥3 .md con fecha y ≥70% del total (PL-6).
	RegisterTemplate(TemplateSpec{
		Name:        "changelog",
		Priority:    130,
		AssetSubdir: "assets",
		Detect: func(ctx *DetectContext) DetectMatch {
			countable := ctx.CountableItems()
			datedCount := 0
			for _, it := range countable {
				if it.Type != "markdown" {
					continue
				}
				if extractEntryDate(ctx, it) != "" {
					datedCount++
				}
			}
			if datedCount >= 3 && len(countable) > 0 && float64(datedCount)/float64(len(countable)) >= 0.7 {
				return DetectMatch{
					Matched:    true,
					Confidence: "high",
					Reason:     fmt.Sprintf("%d entradas Markdown con fecha (≥3 y ≥70%%)", datedCount),
				}
			}
			return DetectMatch{}
		},
		BuildItems: func(items []Item, rootDir string) []ContentItem {
			dctx := NewDetectContext(rootDir, items)
			type entry struct {
				ci   ContentItem
				date string
			}
			var entries []entry
			for _, it := range items {
				if it.Type != "markdown" {
					continue
				}
				date := extractEntryDate(dctx, it)
				tags := extractEntryTags(dctx, it)
				readMins := int(it.Size/1000) + 1
				extra := map[string]any{
					"size":           it.Size,
					"extension":      it.Extension,
					"date":           date,
					"readingMinutes": readMins,
				}
				if len(tags) > 0 {
					extra["tags"] = tags
				}
				entries = append(entries, entry{
					date: date,
					ci: ContentItem{
						ID:    it.ID,
						Name:  it.Name,
						Entry: "assets/" + it.RelPath,
						Type:  "markdown",
						Extra: extra,
					},
				})
			}
			if len(entries) == 0 {
				return buildDefaultAssetItems(items, "assets")
			}
			sort.Slice(entries, func(i, j int) bool {
				if entries[i].date != entries[j].date {
					return entries[i].date > entries[j].date
				}
				return entries[i].ci.Entry > entries[j].ci.Entry
			})
			out := make([]ContentItem, len(entries))
			for i, e := range entries {
				out[i] = e.ci
			}
			return out
		},
		DefaultDescription: func(_ int) string {
			return "Bitácora de novedades y publicaciones"
		},
		MismatchWarning: func(items []Item) string {
			for _, it := range items {
				if it.Type == "markdown" {
					return ""
				}
			}
			return "el template 'changelog' espera archivos Markdown con fecha"
		},
	})
}

func isTabularJSON(ctx *DetectContext, relPath string) bool {
	if strings.EqualFold(path.Base(relPath), "package.json") || strings.EqualFold(path.Base(relPath), "links.json") {
		return false
	}
	head, err := ctx.PeekHead(relPath, 2048)
	if err != nil {
		return false
	}
	trimmed := bytes.TrimSpace(head)
	if len(trimmed) < 2 || trimmed[0] != '[' {
		return false
	}
	rest := bytes.TrimSpace(trimmed[1:])
	if len(rest) == 0 || rest[0] != '{' {
		return false
	}
	// Si cabe en el buffer, verificar JSON válido; si es grande, el prefijo `[{` alcanza.
	var arr []map[string]any
	if len(head) < 2048 {
		return json.Unmarshal(trimmed, &arr) == nil && len(arr) > 0
	}
	return true
}

func extractEntryDate(ctx *DetectContext, it Item) string {
	base := path.Base(it.RelPath)
	if m := datedMDRe.FindStringSubmatch(base); len(m) == 2 {
		return m[1]
	}
	if head, err := ctx.PeekHead(it.RelPath, 1024); err == nil {
		if m := frontDateRe.FindSubmatch(head); len(m) == 2 {
			return string(m[1])
		}
	}
	return ""
}

func extractEntryTags(ctx *DetectContext, it Item) []string {
	head, err := ctx.PeekHead(it.RelPath, 1024)
	if err != nil {
		return nil
	}
	m := frontTagsRe.FindSubmatch(head)
	if len(m) != 2 {
		return nil
	}
	raw := strings.TrimSpace(string(m[1]))
	raw = strings.Trim(raw, "[]")
	var tags []string
	for _, part := range strings.Split(raw, ",") {
		t := strings.Trim(strings.TrimSpace(part), `"'`)
		if t != "" {
			tags = append(tags, t)
		}
	}
	return tags
}
