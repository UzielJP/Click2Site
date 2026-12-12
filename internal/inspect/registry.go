package inspect

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// DetectContext provee a las reglas de detección acceso a los archivos
// inspeccionados y a la lectura segura del comienzo de cualquier archivo.
type DetectContext struct {
	RootDir string
	Items   []Item
	heads   map[string][]byte
}

// NewDetectContext crea un contexto de detección para una carpeta ya recorrida.
func NewDetectContext(rootDir string, items []Item) *DetectContext {
	return &DetectContext{
		RootDir: rootDir,
		Items:   items,
		heads:   make(map[string][]byte),
	}
}

// PeekHead lee hasta maxBytes del comienzo de un archivo relativo a RootDir.
// Cachea el resultado por ruta para evitar lecturas repetidas entre reglas.
func (c *DetectContext) PeekHead(relPath string, maxBytes int) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = 4096
	}
	if cached, ok := c.heads[relPath]; ok {
		if len(cached) > maxBytes {
			return cached[:maxBytes], nil
		}
		return cached, nil
	}
	if c.RootDir == "" {
		return nil, os.ErrNotExist
	}
	full := filepath.Join(c.RootDir, filepath.FromSlash(relPath))
	f, err := os.Open(full)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf, err := io.ReadAll(io.LimitReader(f, int64(maxBytes)))
	if err != nil {
		return nil, err
	}
	c.heads[relPath] = buf
	return buf, nil
}

// HasFile indica si existe un archivo con esa ruta relativa exacta (sin distinguir mayúsculas).
func (c *DetectContext) HasFile(relPath string) (Item, bool) {
	target := strings.ToLower(relPath)
	for _, it := range c.Items {
		if strings.ToLower(it.RelPath) == target {
			return it, true
		}
	}
	return Item{}, false
}

// CountableItems excluye README y posibles portadas/avatares del cálculo de
// porcentajes (regla del plan de plantillas).
func (c *DetectContext) CountableItems() []Item {
	var out []Item
	for _, it := range c.Items {
		if isReadmeOrCover(it) {
			continue
		}
		out = append(out, it)
	}
	if len(out) == 0 {
		return c.Items
	}
	return out
}

func isReadmeOrCover(it Item) bool {
	base := strings.ToLower(path.Base(it.RelPath))
	stem := strings.TrimSuffix(base, strings.ToLower(it.Extension))
	if stem == "readme" {
		return true
	}
	if it.Type == "image" {
		switch stem {
		case "cover", "portada", "folder", "avatar", "thumbnail", "thumb":
			return true
		}
	}
	return false
}

// DetectMatch describe si una plantilla coincide con la carpeta y por qué.
type DetectMatch struct {
	Matched    bool
	Confidence string // "high", "medium", "low"
	Reason     string
}

// TemplateSpec declara en un único lugar todo lo que el motor necesita saber
// sobre una plantilla: prioridad, detección, carpeta de assets, armado de items
// y avisos de discrepancia (PL-1).
type TemplateSpec struct {
	Name               string
	Priority           int
	AssetSubdir        string // "assets", "games", o "" para copia directa (static)
	RawCopy            bool   // true: copia estructura tal cual sin envolver (static)
	DefaultTheme       string // "auto" o "dark"
	Detect             func(ctx *DetectContext) DetectMatch
	BuildItems         func(items []Item, rootDir string) []ContentItem
	DefaultDescription func(count int) string
	MismatchWarning    func(items []Item) string
}

var templateRegistry = map[string]TemplateSpec{}

// RegisterTemplate registra (o reemplaza) una especificación de plantilla.
func RegisterTemplate(spec TemplateSpec) {
	if spec.AssetSubdir == "" && !spec.RawCopy {
		spec.AssetSubdir = "assets"
	}
	if spec.DefaultTheme == "" {
		spec.DefaultTheme = "auto"
	}
	templateRegistry[spec.Name] = spec
}

// LookupTemplate devuelve la especificación registrada de una plantilla.
func LookupTemplate(name string) (TemplateSpec, bool) {
	spec, ok := templateRegistry[name]
	return spec, ok
}

// RegisteredTemplates devuelve todas las plantillas registradas ordenadas por
// prioridad ascendente (menor número = evaluada primero).
func RegisteredTemplates() []TemplateSpec {
	out := make([]TemplateSpec, 0, len(templateRegistry))
	for _, spec := range templateRegistry {
		out = append(out, spec)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority < out[j].Priority
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// DetectTemplateWithReason evalúa las plantillas registradas en orden de
// prioridad y devuelve nombre, confianza y motivo de la primera coincidencia.
func DetectTemplateWithReason(ctx *DetectContext) (template, confidence, reason string) {
	if len(ctx.Items) == 0 {
		return "file-gallery", "low", "carpeta sin archivos clasificables"
	}
	for _, spec := range RegisteredTemplates() {
		if spec.Detect == nil {
			continue
		}
		if m := spec.Detect(ctx); m.Matched {
			conf := m.Confidence
			if conf == "" {
				conf = "medium"
			}
			return spec.Name, conf, m.Reason
		}
	}
	return "file-gallery", "low", "plantilla general por defecto"
}

func buildDefaultAssetItems(items []Item, subdir string) []ContentItem {
	prefix := ""
	if subdir != "" {
		prefix = subdir + "/"
	}
	out := make([]ContentItem, 0, len(items))
	for _, it := range items {
		entry := prefix + it.RelPath
		thumb := ""
		if it.Type == "image" {
			thumb = entry
		}
		out = append(out, ContentItem{
			ID:          it.ID,
			Name:        it.Name,
			Description: it.Description,
			Entry:       entry,
			Thumb:       thumb,
			Type:        it.Type,
			Extra: map[string]any{
				"size":      it.Size,
				"extension": it.Extension,
				"modTime":   it.ModTime,
			},
		})
	}
	return out
}

func init() {
	// Orden 1 (prioridad 10): static — sitio web ya hecho (index.html en raíz y ningún .wasm).
	RegisterTemplate(TemplateSpec{
		Name:        "static",
		Priority:    10,
		AssetSubdir: "",
		RawCopy:     true,
		Detect: func(ctx *DetectContext) DetectMatch {
			hasRootIndex := false
			for _, it := range ctx.Items {
				if it.Type == "wasm" {
					return DetectMatch{}
				}
				if strings.EqualFold(it.RelPath, "index.html") {
					hasRootIndex = true
				}
			}
			if hasRootIndex {
				return DetectMatch{
					Matched:    true,
					Confidence: "high",
					Reason:     "contiene index.html en la raíz y ningún archivo .wasm",
				}
			}
			return DetectMatch{}
		},
		BuildItems: func(items []Item, _ string) []ContentItem {
			return buildDefaultAssetItems(items, "")
		},
		DefaultDescription: func(count int) string {
			return fmt.Sprintf("Sitio web estático (%d archivos)", count)
		},
		MismatchWarning: func(items []Item) string {
			for _, it := range items {
				if strings.EqualFold(it.RelPath, "index.html") {
					return ""
				}
			}
			return "el template 'static' fue seleccionado pero no se detectó un index.html en la raíz"
		},
	})

	// Orden 6 (prioridad 60): wasm-games (actual).
	RegisterTemplate(TemplateSpec{
		Name:         "wasm-games",
		Priority:     60,
		AssetSubdir:  "games",
		DefaultTheme: "dark",
		Detect: func(ctx *DetectContext) DetectMatch {
			wasmCount := 0
			for _, it := range ctx.Items {
				if it.Type == "wasm" {
					wasmCount++
				}
			}
			if wasmCount >= 1 {
				return DetectMatch{
					Matched:    true,
					Confidence: "high",
					Reason:     fmt.Sprintf("se detectaron %d archivo(s) WebAssembly (.wasm)", wasmCount),
				}
			}
			return DetectMatch{}
		},
		BuildItems: func(items []Item, _ string) []ContentItem {
			return buildWasmItems(items)
		},
		DefaultDescription: func(_ int) string {
			return "Colección de juegos y demos WebAssembly"
		},
		MismatchWarning: func(items []Item) string {
			for _, it := range items {
				if it.Type == "wasm" {
					return ""
				}
			}
			return "el template 'wasm-games' fue seleccionado pero no se detectaron archivos .wasm en la carpeta"
		},
	})

	// Orden 16a (prioridad 160): photo-wall (actual: ≥80% imágenes).
	RegisterTemplate(TemplateSpec{
		Name:        "photo-wall",
		Priority:    160,
		AssetSubdir: "assets",
		Detect: func(ctx *DetectContext) DetectMatch {
			total := len(ctx.Items)
			imgCount := 0
			for _, it := range ctx.Items {
				if it.Type == "image" {
					imgCount++
				}
			}
			if total > 0 && float64(imgCount)/float64(total) >= 0.8 {
				return DetectMatch{
					Matched:    true,
					Confidence: "high",
					Reason:     fmt.Sprintf("%d de %d archivos son imágenes (≥80%%)", imgCount, total),
				}
			}
			return DetectMatch{}
		},
		BuildItems: func(items []Item, _ string) []ContentItem {
			return buildPhotoItems(items)
		},
		DefaultDescription: func(count int) string {
			return fmt.Sprintf("Galería fotográfica (%d elementos)", count)
		},
		MismatchWarning: func(items []Item) string {
			for _, it := range items {
				if it.Type == "image" {
					return ""
				}
			}
			return "el template 'photo-wall' fue seleccionado pero no se detectaron imágenes en la carpeta"
		},
	})

	// Orden 16b (prioridad 161): docs (actual: ≥80% .md o .txt).
	RegisterTemplate(TemplateSpec{
		Name:        "docs",
		Priority:    161,
		AssetSubdir: "assets",
		Detect: func(ctx *DetectContext) DetectMatch {
			total := len(ctx.Items)
			mdOrTxt := 0
			for _, it := range ctx.Items {
				if it.Type == "markdown" || (it.Type == "doc" && it.Extension == ".txt") {
					mdOrTxt++
				}
			}
			if total > 0 && float64(mdOrTxt)/float64(total) >= 0.8 {
				return DetectMatch{
					Matched:    true,
					Confidence: "high",
					Reason:     fmt.Sprintf("%d de %d archivos son Markdown o texto (≥80%%)", mdOrTxt, total),
				}
			}
			return DetectMatch{}
		},
		BuildItems: func(items []Item, _ string) []ContentItem {
			return buildDocItems(items)
		},
		DefaultDescription: func(_ int) string {
			return "Documentación y notas"
		},
		MismatchWarning: func(items []Item) string {
			for _, it := range items {
				if it.Type == "markdown" || it.Type == "doc" || it.Type == "pdf" {
					return ""
				}
			}
			return "el template 'docs' fue seleccionado pero no se detectaron documentos (.md, .txt, .pdf) en la carpeta"
		},
	})

	// Orden 16c (prioridad 162): landing (actual: ≤5 archivos con imágenes + texto).
	RegisterTemplate(TemplateSpec{
		Name:        "landing",
		Priority:    162,
		AssetSubdir: "assets",
		Detect: func(ctx *DetectContext) DetectMatch {
			total := len(ctx.Items)
			imgCount, mdOrTxt := 0, 0
			for _, it := range ctx.Items {
				if it.Type == "image" {
					imgCount++
				} else if it.Type == "markdown" || (it.Type == "doc" && it.Extension == ".txt") {
					mdOrTxt++
				}
			}
			if total <= 5 && imgCount >= 1 && mdOrTxt >= 1 && (imgCount+mdOrTxt == total) {
				return DetectMatch{
					Matched:    true,
					Confidence: "medium",
					Reason:     "combinación breve de texto e imágenes ideal para presentación",
				}
			}
			return DetectMatch{}
		},
		BuildItems: func(items []Item, _ string) []ContentItem {
			return buildDefaultAssetItems(items, "assets")
		},
		DefaultDescription: func(_ int) string {
			return "Página de presentación"
		},
	})

	// Orden 16d (prioridad 163): file-gallery (actual: mezcla de categorías o fallback).
	RegisterTemplate(TemplateSpec{
		Name:        "file-gallery",
		Priority:    163,
		AssetSubdir: "assets",
		Detect: func(ctx *DetectContext) DetectMatch {
			cats := map[string]bool{}
			comicCount := 0
			for _, it := range ctx.Items {
				switch it.Type {
				case "comic":
					comicCount++
					cats["comic"] = true
				case "pdf", "image", "audio", "video", "data":
					cats[it.Type] = true
				case "markdown", "doc":
					cats["doc"] = true
				default:
					if isArchiveExt(it.Extension) {
						cats["archive"] = true
					}
				}
			}
			if comicCount >= 1 {
				return DetectMatch{
					Matched:    true,
					Confidence: "high",
					Reason:     fmt.Sprintf("se detectaron %d cómic(s) (.cbz/.cbr) listos para leer con el visor integrado y descargar", comicCount),
				}
			}
			if len(cats) >= 2 {
				return DetectMatch{
					Matched:    true,
					Confidence: "high",
					Reason:     "mezcla de distintos tipos de archivos",
				}
			}
			return DetectMatch{
				Matched:    true,
				Confidence: "low",
				Reason:     "galería general por defecto",
			}
		},
		BuildItems: func(items []Item, _ string) []ContentItem {
			return buildDefaultAssetItems(items, "assets")
		},
		DefaultDescription: func(count int) string {
			return fmt.Sprintf("Galería de archivos (%d elementos)", count)
		},
	})
}
