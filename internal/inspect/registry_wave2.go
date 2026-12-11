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
	beforeAfterV1Re = regexp.MustCompile(`(?i)^(.+?)[-_ ]?(?:v1|antes|before)(\.[^.]+)$`)
	beforeAfterV2Re = regexp.MustCompile(`(?i)^(.+?)[-_ ]?(?:v2|despues|después|after)(\.[^.]+)$`)
	codeSourceExts  = map[string]string{
		".go":    "go",
		".js":    "javascript",
		".mjs":   "javascript",
		".cjs":   "javascript",
		".ts":    "typescript",
		".jsx":   "javascript",
		".tsx":   "typescript",
		".py":    "python",
		".rs":    "rust",
		".c":     "c",
		".h":     "c",
		".cpp":   "cpp",
		".hpp":   "cpp",
		".java":  "java",
		".cs":    "csharp",
		".rb":    "ruby",
		".php":   "php",
		".sh":    "bash",
		".bash":  "bash",
		".ps1":   "powershell",
		".css":   "css",
		".scss":  "css",
		".html":  "html",
		".htm":   "html",
		".sql":   "sql",
		".yaml":  "yaml",
		".yml":   "yaml",
		".toml":  "toml",
		".xml":   "xml",
		".kt":    "kotlin",
		".swift": "swift",
	}
)

func init() {
	// Orden 3 (prioridad 30): api-docs — openapi.json, swagger.json o colección Postman (PL-12).
	RegisterTemplate(TemplateSpec{
		Name:        "api-docs",
		Priority:    30,
		AssetSubdir: "assets",
		Detect: func(ctx *DetectContext) DetectMatch {
			for _, it := range ctx.Items {
				if it.Extension != ".json" {
					continue
				}
				base := strings.ToLower(path.Base(it.RelPath))
				if base == "openapi.json" || base == "swagger.json" {
					return DetectMatch{
						Matched:    true,
						Confidence: "high",
						Reason:     fmt.Sprintf("especificación de API detectada (%s)", it.RelPath),
					}
				}
				if kind := detectAPISpecKind(ctx, it.RelPath); kind != "" {
					return DetectMatch{
						Matched:    true,
						Confidence: "high",
						Reason:     fmt.Sprintf("documento %s detectado (%s)", kind, it.RelPath),
					}
				}
			}
			return DetectMatch{}
		},
		BuildItems: func(items []Item, rootDir string) []ContentItem {
			dctx := NewDetectContext(rootDir, items)
			var out []ContentItem
			for _, it := range items {
				if it.Extension != ".json" {
					continue
				}
				kind := detectAPISpecKind(dctx, it.RelPath)
				if kind == "" {
					base := strings.ToLower(path.Base(it.RelPath))
					if base == "openapi.json" || base == "swagger.json" {
						kind = "openapi"
					}
				}
				if kind == "" {
					continue
				}
				out = append(out, ContentItem{
					ID:    it.ID,
					Name:  it.Name,
					Entry: "assets/" + it.RelPath,
					Type:  "data",
					Extra: map[string]any{
						"size":      it.Size,
						"extension": it.Extension,
						"specKind":  kind,
					},
				})
			}
			if len(out) == 0 {
				return buildDefaultAssetItems(items, "assets")
			}
			return out
		},
		DefaultDescription: func(_ int) string {
			return "Documentación interactiva de API (OpenAPI / Postman)"
		},
		MismatchWarning: func(items []Item) string {
			for _, it := range items {
				if it.Extension == ".json" {
					return ""
				}
			}
			return "el template 'api-docs' espera un archivo OpenAPI en JSON o una colección Postman (.json)"
		},
	})

	// Orden 7 (prioridad 70): notebook-viewer — ≥50% archivos .ipynb (PL-9).
	RegisterTemplate(TemplateSpec{
		Name:        "notebook-viewer",
		Priority:    70,
		AssetSubdir: "assets",
		Detect: func(ctx *DetectContext) DetectMatch {
			countable := ctx.CountableItems()
			nbCount := 0
			for _, it := range countable {
				if it.Extension == ".ipynb" {
					nbCount++
				}
			}
			if len(countable) > 0 && nbCount >= 1 && float64(nbCount)/float64(len(countable)) >= 0.5 {
				return DetectMatch{
					Matched:    true,
					Confidence: "high",
					Reason:     fmt.Sprintf("%d de %d archivos son notebooks Jupyter (.ipynb, ≥50%%)", nbCount, len(countable)),
				}
			}
			return DetectMatch{}
		},
		BuildItems: func(items []Item, _ string) []ContentItem {
			var out []ContentItem
			for _, it := range items {
				if it.Extension != ".ipynb" {
					continue
				}
				out = append(out, ContentItem{
					ID:    it.ID,
					Name:  it.Name,
					Entry: "assets/" + it.RelPath,
					Type:  "data",
					Extra: map[string]any{
						"size":      it.Size,
						"extension": it.Extension,
						"format":    "ipynb",
					},
				})
			}
			if len(out) == 0 {
				return buildDefaultAssetItems(items, "assets")
			}
			return out
		},
		DefaultDescription: func(count int) string {
			return fmt.Sprintf("Visor de notebooks Jupyter (%d cuadernos)", count)
		},
		MismatchWarning: func(items []Item) string {
			for _, it := range items {
				if it.Extension == ".ipynb" {
					return "aviso de privacidad: las salidas guardadas en los notebooks (.ipynb) pueden contener datos o claves y quedarán públicas"
				}
			}
			return "el template 'notebook-viewer' espera archivos .ipynb"
		},
	})

	// Orden 14 (prioridad 140): before-after — pares de imágenes antes/después o archivos .diff/.patch (PL-11).
	RegisterTemplate(TemplateSpec{
		Name:        "before-after",
		Priority:    140,
		AssetSubdir: "assets",
		Detect: func(ctx *DetectContext) DetectMatch {
			countable := ctx.CountableItems()
			diffCount := 0
			for _, it := range countable {
				if it.Extension == ".diff" || it.Extension == ".patch" {
					diffCount++
				}
			}
			if diffCount >= 1 && len(countable) > 0 && float64(diffCount)/float64(len(countable)) >= 0.5 {
				return DetectMatch{
					Matched:    true,
					Confidence: "high",
					Reason:     fmt.Sprintf("%d archivo(s) de diferencias (.diff/.patch)", diffCount),
				}
			}
			pairs := findBeforeAfterPairs(ctx.Items)
			if len(pairs) >= 1 {
				return DetectMatch{
					Matched:    true,
					Confidence: "high",
					Reason:     fmt.Sprintf("%d par(es) de imágenes antes/después detectados", len(pairs)),
				}
			}
			return DetectMatch{}
		},
		BuildItems: func(items []Item, _ string) []ContentItem {
			var out []ContentItem
			pairedPaths := map[string]bool{}
			pairs := findBeforeAfterPairs(items)
			for idx, p := range pairs {
				pairedPaths[p.before.RelPath] = true
				pairedPaths[p.after.RelPath] = true
				out = append(out, ContentItem{
					ID:    fmt.Sprintf("pair-%d-%s", idx+1, p.key),
					Name:  humanTitle(p.key),
					Entry: "assets/" + p.before.RelPath,
					Thumb: "assets/" + p.after.RelPath,
					Type:  "image",
					Extra: map[string]any{
						"kind":        "image-pair",
						"beforeEntry": "assets/" + p.before.RelPath,
						"afterEntry":  "assets/" + p.after.RelPath,
						"beforeLabel": path.Base(p.before.RelPath),
						"afterLabel":  path.Base(p.after.RelPath),
					},
				})
			}
			// Incluir archivos .diff/.patch e imágenes sueltas (para permitir corregir pares en UI).
			for _, it := range items {
				if it.Extension == ".diff" || it.Extension == ".patch" {
					out = append(out, ContentItem{
						ID:    it.ID,
						Name:  it.Name,
						Entry: "assets/" + it.RelPath,
						Type:  "other",
						Extra: map[string]any{
							"kind":      "diff",
							"size":      it.Size,
							"extension": it.Extension,
						},
					})
				} else if it.Type == "image" && !pairedPaths[it.RelPath] {
					out = append(out, ContentItem{
						ID:    it.ID,
						Name:  it.Name,
						Entry: "assets/" + it.RelPath,
						Thumb: "assets/" + it.RelPath,
						Type:  "image",
						Extra: map[string]any{
							"kind":      "image-single",
							"size":      it.Size,
							"extension": it.Extension,
						},
					})
				}
			}
			if len(out) == 0 {
				return buildDefaultAssetItems(items, "assets")
			}
			return out
		},
		DefaultDescription: func(_ int) string {
			return "Comparador visual antes/después y visor de diffs"
		},
		MismatchWarning: func(items []Item) string {
			for _, it := range items {
				if it.Type == "image" || it.Extension == ".diff" || it.Extension == ".patch" {
					return ""
				}
			}
			return "el template 'before-after' espera pares de imágenes (-v1/-v2, antes/despues) o archivos .diff/.patch"
		},
	})

	// Orden 15 (prioridad 150): code-viewer — ≥60% código fuente (PL-10).
	RegisterTemplate(TemplateSpec{
		Name:        "code-viewer",
		Priority:    150,
		AssetSubdir: "assets",
		Detect: func(ctx *DetectContext) DetectMatch {
			countable := ctx.CountableItems()
			codeCount := 0
			for _, it := range countable {
				if _, ok := codeSourceExts[it.Extension]; ok {
					codeCount++
				}
			}
			if len(countable) > 0 && codeCount >= 1 && float64(codeCount)/float64(len(countable)) >= 0.6 {
				return DetectMatch{
					Matched:    true,
					Confidence: "high",
					Reason:     fmt.Sprintf("%d de %d archivos son código fuente (≥60%%)", codeCount, len(countable)),
				}
			}
			return DetectMatch{}
		},
		BuildItems: func(items []Item, _ string) []ContentItem {
			out := make([]ContentItem, 0, len(items))
			for _, it := range items {
				lang := codeSourceExts[it.Extension]
				if lang == "" {
					switch it.Extension {
					case ".json":
						lang = "json"
					case ".md", ".markdown":
						lang = "markdown"
					case ".txt":
						lang = "text"
					default:
						lang = "text"
					}
				}
				ciType := it.Type
				if ciType == "" {
					ciType = "other"
				}
				out = append(out, ContentItem{
					ID:    it.ID,
					Name:  it.RelPath,
					Entry: "assets/" + it.RelPath,
					Type:  ciType,
					Extra: map[string]any{
						"path":      it.RelPath,
						"language":  lang,
						"size":      it.Size,
						"extension": it.Extension,
					},
				})
			}
			return out
		},
		DefaultDescription: func(count int) string {
			return fmt.Sprintf("Visor de código fuente (%d archivos)", count)
		},
		MismatchWarning: func(items []Item) string {
			for _, it := range items {
				if _, ok := codeSourceExts[it.Extension]; ok {
					return ""
				}
			}
			return "el template 'code-viewer' fue seleccionado pero no se detectaron archivos de código fuente"
		},
	})
}

func detectAPISpecKind(ctx *DetectContext, relPath string) string {
	head, err := ctx.PeekHead(relPath, 4096)
	if err != nil {
		return ""
	}
	trimmed := bytes.TrimSpace(head)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return ""
	}
	low := strings.ToLower(string(trimmed))
	if strings.Contains(low, `"openapi"`) {
		return "openapi"
	}
	if strings.Contains(low, `"swagger"`) {
		return "swagger"
	}
	if strings.Contains(low, `"_postman_id"`) || strings.Contains(low, "schema.getpostman.com") {
		return "postman"
	}
	// Verificar JSON completo si entra en el buffer para claves info + paths/item.
	if len(head) < 4096 {
		var obj map[string]any
		if json.Unmarshal(trimmed, &obj) == nil {
			if _, ok := obj["openapi"]; ok {
				return "openapi"
			}
			if _, ok := obj["swagger"]; ok {
				return "swagger"
			}
			if info, ok := obj["info"].(map[string]any); ok {
				if _, ok := info["_postman_id"]; ok {
					return "postman"
				}
				if schema, ok := info["schema"].(string); ok && strings.Contains(strings.ToLower(schema), "getpostman") {
					return "postman"
				}
			}
		}
	}
	return ""
}

type imagePair struct {
	key    string
	before Item
	after  Item
}

func findBeforeAfterPairs(items []Item) []imagePair {
	v1ByKey := map[string]Item{}
	v2ByKey := map[string]Item{}
	for _, it := range items {
		if it.Type != "image" {
			continue
		}
		dir := path.Dir(it.RelPath)
		base := path.Base(it.RelPath)
		prefix := ""
		if dir != "." && dir != "" {
			prefix = dir + "/"
		}
		if m := beforeAfterV1Re.FindStringSubmatch(base); len(m) == 3 {
			key := strings.ToLower(prefix + strings.TrimRight(m[1], "-_ "))
			v1ByKey[key] = it
			continue
		}
		if m := beforeAfterV2Re.FindStringSubmatch(base); len(m) == 3 {
			key := strings.ToLower(prefix + strings.TrimRight(m[1], "-_ "))
			v2ByKey[key] = it
		}
	}
	var keys []string
	for k := range v1ByKey {
		if _, ok := v2ByKey[k]; ok {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	out := make([]imagePair, 0, len(keys))
	for _, k := range keys {
		out = append(out, imagePair{key: k, before: v1ByKey[k], after: v2ByKey[k]})
	}
	return out
}
