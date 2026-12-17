package scaffold

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"click2site/internal/server"
	"click2site/internal/templates"
)

// TestAll20TemplatesScaffoldServeAndZeroCDN verifica H0-06 en local: las 20
// plantillas embebidas generan site/, abren con HTTP 200 en 127.0.0.1, todos
// sus assets CSS/JS locales responden 200, content.json es válido y no hay CDN.
func TestAll20TemplatesScaffoldServeAndZeroCDN(t *testing.T) {
	all, err := templates.List()
	if err != nil {
		t.Fatalf("templates.List: %v", err)
	}
	if len(all) != 20 {
		t.Fatalf("esperaba 20 plantillas registradas, obtuve %d", len(all))
	}

	assetRefRe := regexp.MustCompile(`(?:src|href)="([^"]+)"`)

	for _, meta := range all {
		t.Run(meta.Name, func(t *testing.T) {
			src := t.TempDir()
			write := func(rel, content string) {
				p := filepath.Join(src, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			// Carpeta de ejemplo adaptada según la plantilla.
			switch meta.Name {
			case "static":
				write("index.html", "<!doctype html><html><body><h1>Mi web</h1></body></html>")
			case "app-bundle":
				write("index.html", "<!doctype html><html><body><h1>App</h1></body></html>")
				write("app-bundle.json", `{"version":1,"title":"Demo","apps":[{"id":"a1","title":"App 1","entry":"index.html"}]}`)
			default:
				write("foto-v1.png", "\x89PNG\r\n\x1a\n")
				write("foto-v2.png", "\x89PNG\r\n\x1a\n")
				write("guia.md", "# Guía\n\n---\n\n## Paso 2\n\n- [ ] Tarea")
				write("datos.csv", "nombre,valor\nuno,10\ndos,20\n")
				write("openapi.json", `{"openapi":"3.0.0","info":{"title":"Demo","version":"1.0"},"paths":{}}`)
				write("main.go", "package main\nfunc main(){}\n")
				write("demo.ipynb", `{"cells":[{"cell_type":"markdown","source":["# Hola"]}],"metadata":{},"nbformat":4,"nbformat_minor":5}`)
				write("audio.mp3", "ID3\x03\x00\x00\x00\x00\x00\x00")
			}

			outDir := filepath.Join(t.TempDir(), "site")
			res, err := Run(Options{
				SourceDir: src,
				Template:  meta.Name,
				OutputDir: outDir,
				Force:     true,
			})
			if err != nil {
				t.Fatalf("scaffold.Run(%s): %v", meta.Name, err)
			}
			if res.Files == 0 {
				t.Fatalf("%s generó 0 archivos", meta.Name)
			}

			srv, err := server.New(server.Options{Root: outDir, Addr: "127.0.0.1:0"})
			if err != nil {
				t.Fatalf("server.New(%s): %v", meta.Name, err)
			}
			h := srv.Handler()

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s GET / = %d", meta.Name, rec.Code)
			}
			htmlStr := rec.Body.String()

			// Comprobar todos los assets CSS/JS locales referenciados y cero CDN.
			for _, m := range assetRefRe.FindAllStringSubmatch(htmlStr, -1) {
				ref := m[1]
				if strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://") {
					if strings.HasSuffix(ref, ".js") || strings.HasSuffix(ref, ".css") {
						t.Errorf("%s referencia CDN externo prohibido: %s", meta.Name, ref)
					}
					continue
				}
				if strings.HasPrefix(ref, "#") || strings.HasPrefix(ref, "data:") || strings.HasPrefix(ref, "mailto:") {
					continue
				}
				target := "/" + strings.TrimPrefix(ref, "./")
				target = strings.SplitN(target, "?", 2)[0]
				rAsset := httptest.NewRecorder()
				h.ServeHTTP(rAsset, httptest.NewRequest(http.MethodGet, target, nil))
				if rAsset.Code != http.StatusOK {
					t.Errorf("%s asset faltante %s -> HTTP %d", meta.Name, target, rAsset.Code)
				}
			}

			if meta.Name != "static" {
				rCJ := httptest.NewRecorder()
				h.ServeHTTP(rCJ, httptest.NewRequest(http.MethodGet, "/content.json", nil))
				if rCJ.Code != http.StatusOK {
					t.Fatalf("%s GET /content.json = %d", meta.Name, rCJ.Code)
				}
				var parsed map[string]any
				if err := json.Unmarshal(rCJ.Body.Bytes(), &parsed); err != nil {
					t.Fatalf("%s content.json inválido: %v", meta.Name, err)
				}
			}
		})
	}
}
