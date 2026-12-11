package inspect

import (
	"bytes"
	"fmt"
	"strings"
)

var (
	model3DExts = map[string]bool{
		".glb":  true,
		".gltf": true,
		".stl":  true,
		".obj":  true,
	}
	// PL-16: solo NES, Game Boy y GBA al principio.
	// .md NUNCA cuenta como ROM (evita chocar con documentación Markdown).
	retroROMExts = map[string]string{
		".nes": "NES",
		".gb":  "Game Boy",
		".gbc": "Game Boy Color",
		".gba": "Game Boy Advance",
	}
	sqliteExts = map[string]bool{
		".sqlite":  true,
		".sqlite3": true,
		".db":      true,
	}
	sqliteMagic = []byte("SQLite format 3\x00")
)

const heavy3DModelBytes int64 = 10 * 1024 * 1024 // 10 MiB

func init() {
	// Prioridad 15: app-bundle — manifiesto explícito app-bundle.json; nunca se adivina por extensiones (PL-17).
	RegisterTemplate(TemplateSpec{
		Name:        "app-bundle",
		Priority:    15,
		AssetSubdir: "assets",
		Detect: func(ctx *DetectContext) DetectMatch {
			if _, ok := ctx.HasFile("app-bundle.json"); ok {
				return DetectMatch{
					Matched:    true,
					Confidence: "high",
					Reason:     "manifiesto explícito app-bundle.json detectado",
				}
			}
			return DetectMatch{}
		},
		BuildItems: func(items []Item, _ string) []ContentItem {
			out := buildDefaultAssetItems(items, "assets")
			for i := range out {
				if strings.EqualFold(out[i].Entry, "assets/app-bundle.json") {
					if out[i].Extra == nil {
						out[i].Extra = map[string]any{}
					}
					out[i].Extra["role"] = "manifest"
				}
			}
			return out
		},
		DefaultDescription: func(_ int) string {
			return "Aplicación interactiva multipanel (texto, datos y WASM)"
		},
		MismatchWarning: func(items []Item) string {
			for _, it := range items {
				if strings.EqualFold(it.RelPath, "app-bundle.json") {
					return ""
				}
			}
			return "el template 'app-bundle' requiere un manifiesto explícito app-bundle.json en la raíz"
		},
	})

	// Orden 8 (prioridad 80): 3d-viewer — ≥50% modelos 3D GLB/GLTF/STL/OBJ (PL-14).
	RegisterTemplate(TemplateSpec{
		Name:        "3d-viewer",
		Priority:    80,
		AssetSubdir: "assets",
		Detect: func(ctx *DetectContext) DetectMatch {
			countable := ctx.CountableItems()
			count3D := 0
			for _, it := range countable {
				if model3DExts[it.Extension] {
					count3D++
				}
			}
			if len(countable) > 0 && count3D >= 1 && float64(count3D)/float64(len(countable)) >= 0.5 {
				return DetectMatch{
					Matched:    true,
					Confidence: "high",
					Reason:     fmt.Sprintf("%d de %d archivos son modelos 3D (≥50%%)", count3D, len(countable)),
				}
			}
			return DetectMatch{}
		},
		BuildItems: func(items []Item, _ string) []ContentItem {
			var out []ContentItem
			for _, it := range items {
				if !model3DExts[it.Extension] {
					continue
				}
				out = append(out, ContentItem{
					ID:    it.ID,
					Name:  it.Name,
					Entry: "assets/" + it.RelPath,
					Type:  "other",
					Extra: map[string]any{
						"size":      it.Size,
						"extension": it.Extension,
						"format":    strings.TrimPrefix(it.Extension, "."),
						"heavy":     it.Size > heavy3DModelBytes,
					},
				})
			}
			if len(out) == 0 {
				return buildDefaultAssetItems(items, "assets")
			}
			return out
		},
		DefaultDescription: func(count int) string {
			return fmt.Sprintf("Visor 3D interactivo (%d modelos)", count)
		},
		MismatchWarning: func(items []Item) string {
			hasModel := false
			hasHeavy := false
			for _, it := range items {
				if model3DExts[it.Extension] {
					hasModel = true
					if it.Size > heavy3DModelBytes {
						hasHeavy = true
					}
				}
			}
			if !hasModel {
				return "el template '3d-viewer' espera modelos .glb, .gltf, .stl u .obj"
			}
			if hasHeavy {
				return "aviso de rendimiento: hay modelos 3D de más de 10 MiB que pueden tardar en cargar en teléfonos"
			}
			return ""
		},
	})

	// Orden 9 (prioridad 90): retro-emulator — ≥70% ROMs reconocidas NES/GB/GBC/GBA (PL-16).
	// .md queda explícitamente excluido para no interferir con Markdown.
	RegisterTemplate(TemplateSpec{
		Name:         "retro-emulator",
		Priority:     90,
		AssetSubdir:  "assets",
		DefaultTheme: "dark",
		Detect: func(ctx *DetectContext) DetectMatch {
			countable := ctx.CountableItems()
			romCount := 0
			for _, it := range countable {
				if _, ok := retroROMExts[it.Extension]; ok {
					romCount++
				}
			}
			if len(countable) > 0 && romCount >= 1 && float64(romCount)/float64(len(countable)) >= 0.7 {
				return DetectMatch{
					Matched:    true,
					Confidence: "high",
					Reason:     fmt.Sprintf("%d de %d archivos son ROMs NES/GB/GBC/GBA (≥70%%)", romCount, len(countable)),
				}
			}
			return DetectMatch{}
		},
		BuildItems: func(items []Item, _ string) []ContentItem {
			var out []ContentItem
			for _, it := range items {
				sys, ok := retroROMExts[it.Extension]
				if !ok {
					continue
				}
				out = append(out, ContentItem{
					ID:    it.ID,
					Name:  it.Name,
					Entry: "assets/" + it.RelPath,
					Type:  "other",
					Extra: map[string]any{
						"size":      it.Size,
						"extension": it.Extension,
						"system":    sys,
					},
				})
			}
			if len(out) == 0 {
				return buildDefaultAssetItems(items, "assets")
			}
			return out
		},
		DefaultDescription: func(_ int) string {
			return "Consola retro en el navegador (NES, Game Boy y GBA)"
		},
		MismatchWarning: func(items []Item) string {
			for _, it := range items {
				if _, ok := retroROMExts[it.Extension]; ok {
					return "aviso legal: publicá únicamente ROMs propias o de distribución libre (los núcleos emuladores se instalan como paquete opcional verificado según PL-13)"
				}
			}
			return "el template 'retro-emulator' admite únicamente ROMs .nes, .gb, .gbc y .gba (.md no cuenta como ROM)"
		},
	})

	// Orden 10 (prioridad 100): sqlite-studio — ≥50% bases SQLite (PL-15; DuckDB fuera).
	RegisterTemplate(TemplateSpec{
		Name:        "sqlite-studio",
		Priority:    100,
		AssetSubdir: "assets",
		Detect: func(ctx *DetectContext) DetectMatch {
			countable := ctx.CountableItems()
			dbCount := 0
			for _, it := range countable {
				if isSQLiteItem(ctx, it) {
					dbCount++
				}
			}
			if len(countable) > 0 && dbCount >= 1 && float64(dbCount)/float64(len(countable)) >= 0.5 {
				return DetectMatch{
					Matched:    true,
					Confidence: "high",
					Reason:     fmt.Sprintf("%d de %d archivos son bases SQLite (≥50%%)", dbCount, len(countable)),
				}
			}
			return DetectMatch{}
		},
		BuildItems: func(items []Item, rootDir string) []ContentItem {
			dctx := NewDetectContext(rootDir, items)
			var out []ContentItem
			for _, it := range items {
				if !isSQLiteItem(dctx, it) && !sqliteExts[it.Extension] {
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
						"format":    "sqlite",
					},
				})
			}
			if len(out) == 0 {
				return buildDefaultAssetItems(items, "assets")
			}
			return out
		},
		DefaultDescription: func(_ int) string {
			return "Explorador SQLite de solo lectura en memoria"
		},
		MismatchWarning: func(items []Item) string {
			for _, it := range items {
				if sqliteExts[it.Extension] {
					return "aviso crítico de privacidad: al publicar se expone la base SQLite completa y el escáner de secretos NO revisa archivos binarios"
				}
			}
			return "el template 'sqlite-studio' espera archivos .sqlite, .sqlite3 o .db (DuckDB queda fuera de la v1)"
		},
	})
}

func isSQLiteItem(ctx *DetectContext, it Item) bool {
	if !sqliteExts[it.Extension] {
		return false
	}
	head, err := ctx.PeekHead(it.RelPath, len(sqliteMagic))
	if err != nil {
		// Si no se puede leer (p. ej. archivo vacío en prueba), solo aceptar .sqlite/.sqlite3.
		return it.Extension == ".sqlite" || it.Extension == ".sqlite3"
	}
	if len(head) == 0 {
		return it.Extension == ".sqlite" || it.Extension == ".sqlite3"
	}
	return bytes.HasPrefix(head, sqliteMagic)
}
