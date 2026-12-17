package explorer

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ModularTemplate define una plantilla compuesta combinando módulos (H10-04).
// Es un archivo JSON portable que se puede guardar en la app y exportar/compartir.
type ModularTemplate struct {
	SchemaVersion int      `json:"schemaVersion"`
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Description   string   `json:"description,omitempty"`
	Theme         string   `json:"theme"`  // aero | mint | graphite | night
	Layout        string   `json:"layout"` // tabs | stacked | grid
	Modules       []string `json:"modules"`
	CreatedAt     string   `json:"createdAt"`
}

var allowedBuilderModules = map[string]string{
	"files":    "Índice de archivos y buscador",
	"gallery":  "Galería de imágenes",
	"pdf":      "Lector de documentos PDF",
	"audio":    "Reproductor de audio",
	"video":    "Reproductor de video",
	"markdown": "Notas y documentos Markdown",
	"data":     "Tablas CSV / JSON",
	"board":    "Pizarra en Canvas",
}

// SaveModularTemplate guarda una plantilla modular en el almacén local (y
// opcionalmente exporta una copia .fg-template.json dentro de la carpeta).
func (s *Store) SaveModularTemplate(tpl ModularTemplate, exportRelPath string) (ModularTemplate, string, error) {
	tpl.Name = strings.TrimSpace(tpl.Name)
	if tpl.Name == "" {
		return ModularTemplate{}, "", errors.New("la plantilla necesita un nombre")
	}
	var cleanMods []string
	seen := map[string]bool{}
	for _, m := range tpl.Modules {
		m = strings.ToLower(strings.TrimSpace(m))
		if _, ok := allowedBuilderModules[m]; ok && !seen[m] {
			seen[m] = true
			cleanMods = append(cleanMods, m)
		}
	}
	if len(cleanMods) == 0 {
		return ModularTemplate{}, "", errors.New("elegí al menos un módulo válido para la plantilla")
	}
	if tpl.Theme == "" {
		tpl.Theme = "aero"
	}
	if tpl.Layout == "" {
		tpl.Layout = "stacked"
	}
	if tpl.ID == "" {
		tpl.ID = newRandomID("tpl")
	}
	tpl.SchemaVersion = 1
	tpl.Modules = cleanMods
	tpl.CreatedAt = time.Now().UTC().Format(time.RFC3339)

	dir := filepath.Join(s.metaDir, "modular-templates")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return ModularTemplate{}, "", err
	}
	raw, _ := json.MarshalIndent(tpl, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, tpl.ID+".json"), raw, 0o600); err != nil {
		return ModularTemplate{}, "", err
	}

	var exported string
	if strings.TrimSpace(exportRelPath) != "" {
		if !strings.HasSuffix(strings.ToLower(exportRelPath), ".fg-template.json") {
			exportRelPath += ".fg-template.json"
		}
		res, err := s.SaveFile(exportRelPath, raw, SaveOptions{Author: "dueño", Note: "plantilla modular exportada"})
		if err != nil {
			return tpl, "", err
		}
		exported = res.Entry.RelPath
	}
	return tpl, exported, nil
}

// ListModularTemplates devuelve las plantillas modulares guardadas (H10-04).
func (s *Store) ListModularTemplates() ([]ModularTemplate, error) {
	dir := filepath.Join(s.metaDir, "modular-templates")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []ModularTemplate{}, nil
		}
		return nil, err
	}
	out := make([]ModularTemplate, 0, len(entries))
	for _, de := range entries {
		if de.IsDir() || !strings.HasSuffix(de.Name(), ".json") {
			continue
		}
		raw, rerr := os.ReadFile(filepath.Join(dir, de.Name()))
		if rerr != nil {
			continue
		}
		var tpl ModularTemplate
		if json.Unmarshal(raw, &tpl) == nil && tpl.ID != "" {
			out = append(out, tpl)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out, nil
}

// ExportModularPageHTML genera una página HTML autocontenida (cero CDN) con los
// módulos combinados y la guarda dentro de la carpeta sin tocar archivos previos (H10-04, PEC-808).
func (s *Store) ExportModularPageHTML(tpl ModularTemplate, destRelHTML string) (SaveResult, error) {
	if strings.TrimSpace(destRelHTML) == "" {
		destRelHTML = "mi-pagina-modular.html"
	}
	if !strings.HasSuffix(strings.ToLower(destRelHTML), ".html") {
		destRelHTML += ".html"
	}
	listRes, err := s.List("", ListOptions{Limit: 500})
	if err != nil {
		return SaveResult{}, err
	}

	var sections strings.Builder
	for _, mod := range tpl.Modules {
		label := allowedBuilderModules[mod]
		if label == "" {
			continue
		}
		fmt.Fprintf(&sections, `<section class="mod-card"><h2>%s</h2>`, html.EscapeString(label))
		switch mod {
		case "gallery":
			sections.WriteString(`<div class="grid">`)
			for _, e := range listRes.Entries {
				if e.Category == "image" {
					fmt.Fprintf(&sections, `<figure><img src="%s" alt="%s" loading="lazy"><figcaption>%s</figcaption></figure>`,
						html.EscapeString(e.RelPath), html.EscapeString(e.Name), html.EscapeString(e.Name))
				}
			}
			sections.WriteString(`</div>`)
		case "audio":
			for _, e := range listRes.Entries {
				if e.Category == "audio" {
					fmt.Fprintf(&sections, `<div class="row"><strong>%s</strong><audio controls src="%s"></audio></div>`,
						html.EscapeString(e.Name), html.EscapeString(e.RelPath))
				}
			}
		case "video":
			for _, e := range listRes.Entries {
				if e.Category == "video" {
					fmt.Fprintf(&sections, `<div class="row"><strong>%s</strong><video controls src="%s" style="max-width:100%%"></video></div>`,
						html.EscapeString(e.Name), html.EscapeString(e.RelPath))
				}
			}
		case "pdf":
			for _, e := range listRes.Entries {
				if e.Category == "pdf" {
					fmt.Fprintf(&sections, `<div class="row"><a href="%s">%s</a></div>`,
						html.EscapeString(e.RelPath), html.EscapeString(e.Name))
				}
			}
		case "board":
			sections.WriteString(`<canvas id="mod-board" width="760" height="280" style="max-width:100%;border:1px solid #9bc0dc;border-radius:8px;background:#fff"></canvas>
<script>(function(){const c=document.getElementById('mod-board'),x=c.getContext('2d');let d=false;c.onmousedown=e=>{d=true;x.beginPath();x.moveTo(e.offsetX,e.offsetY)};c.onmousemove=e=>{if(!d)return;x.lineWidth=3;x.strokeStyle='#0f62fe';x.lineTo(e.offsetX,e.offsetY);x.stroke()};window.onmouseup=()=>d=false;})();</script>`)
		default:
			sections.WriteString(`<ul>`)
			for _, e := range listRes.Entries {
				if !e.IsDir {
					fmt.Fprintf(&sections, `<li><a href="%s">%s</a> <small>(%d B)</small></li>`,
						html.EscapeString(e.RelPath), html.EscapeString(e.Name), e.Size)
				}
			}
			sections.WriteString(`</ul>`)
		}
		sections.WriteString(`</section>`)
	}

	bg := "linear-gradient(160deg,#dff3ff 0%,#eef9ff 52%,#d6f4e4 100%)"
	if tpl.Theme == "mint" {
		bg = "linear-gradient(160deg,#d3f8e2 0%,#ecfdf5 55%,#bfe9f7 100%)"
	} else if tpl.Theme == "night" {
		bg = "linear-gradient(160deg,#0f172a 0%,#1e293b 55%,#0b2545 100%)"
	}
	fg := "#102a43"
	cardBg := "rgba(255,255,255,.94)"
	if tpl.Theme == "night" {
		fg = "#e2edf8"
		cardBg = "#162235"
	}

	doc := fmt.Sprintf(`<!doctype html>
<html lang="es">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>%s</title>
<style>
*{box-sizing:border-box}
body{margin:0;min-height:100vh;padding:24px;font-family:"Segoe UI",system-ui,sans-serif;background:%s;color:%s}
main{max-width:1040px;margin:0 auto;display:grid;gap:16px}
.mod-card{background:%s;border:1px solid rgba(155,192,220,.6);border-radius:14px;padding:18px;box-shadow:0 10px 26px rgba(15,61,94,.12)}
.grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(160px,1fr));gap:10px}
.grid img{width:100%%;height:130px;object-fit:cover;border-radius:8px}
figure{margin:0}figcaption{font-size:12px;margin-top:4px}
.row{margin:8px 0;display:flex;flex-direction:column;gap:6px}
</style>
</head>
<body>
<main>
  <header class="mod-card">
    <h1 style="margin:0 0 6px">%s</h1>
    <p style="margin:0;opacity:.8">%s</p>
  </header>
  %s
</main>
</body>
</html>`,
		html.EscapeString(tpl.Name), bg, fg, cardBg,
		html.EscapeString(tpl.Name), html.EscapeString(tpl.Description), sections.String(),
	)

	return s.SaveFile(destRelHTML, []byte(doc), SaveOptions{
		Author: "dueño",
		Note:   "exportación de plantilla modular " + tpl.Name,
	})
}
