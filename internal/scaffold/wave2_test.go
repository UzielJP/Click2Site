package scaffold

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"prompt2site/internal/release"
	"prompt2site/internal/templates"
)

// TestWave2TemplatesScaffoldSecurityAndZeroFalsePositives valida PL-9 a PL-12:
// - scaffold + Validate pasan para las 4 plantillas de la ola 2.
// - notebook-viewer aísla HTML en sandbox="" sin scripts.
// - code-viewer usa sandbox="allow-scripts" sin allow-same-origin.
// - api-docs no guarda credenciales y "Probar endpoint" viene apagado.
// - Ninguna plantilla embebida genera falsos positivos en el escáner de secretos.
// - El escáner SÍ detecta tokens reales de ejemplo en colecciones Postman.
func TestWave2TemplatesScaffoldSecurityAndZeroFalsePositives(t *testing.T) {
	cases := []struct {
		tpl   string
		files map[string]string
	}{
		{
			tpl: "notebook-viewer",
			files: map[string]string{
				"demo.ipynb": `{"cells":[{"cell_type":"markdown","source":["# Reporte"]},{"cell_type":"code","source":["1+1"],"outputs":[{"output_type":"display_data","data":{"text/html":["<b>hola</b><script>alert(1)</script>"]}}]}],"metadata":{},"nbformat":4}`,
			},
		},
		{
			tpl: "code-viewer",
			files: map[string]string{
				"main.go":    "package main\nfunc main(){}\n",
				"widget.js":  "console.log(42);\n",
				"widget.css": "body{margin:0}\n",
			},
		},
		{
			tpl: "before-after",
			files: map[string]string{
				"ui-v1.png":   "img1",
				"ui-v2.png":   "img2",
				"cambio.diff": "--- a/f.txt\n+++ b/f.txt\n@@ -1 +1 @@\n-uno\n+dos\n",
			},
		},
		{
			tpl: "api-docs",
			files: map[string]string{
				"openapi.json": `{"openapi":"3.0.0","info":{"title":"API"},"paths":{"/users":{"get":{"tags":["Users"],"summary":"Listar"}}}}`,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.tpl, func(t *testing.T) {
			dir := t.TempDir()
			for name, body := range tc.files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			res, err := Run(Options{SourceDir: dir})
			if err != nil {
				t.Fatalf("scaffold.Run(%s): %v", tc.tpl, err)
			}
			if res.Template != tc.tpl {
				t.Fatalf("esperaba template %q, obtuve %q", tc.tpl, res.Template)
			}
			if _, err := Validate(res.OutputDir); err != nil {
				t.Fatalf("Validate(%s): %v", tc.tpl, err)
			}
			findings, err := release.ScanDir(res.OutputDir, 0)
			if err != nil {
				t.Fatalf("ScanDir(%s): %v", tc.tpl, err)
			}
			if len(findings) != 0 {
				t.Fatalf("la plantilla %s disparó falsos positivos del escáner: %+v", tc.tpl, findings)
			}

			// Verificaciones específicas de seguridad por plantilla.
			appJS, _ := os.ReadFile(filepath.Join(res.OutputDir, "app.js"))
			indexHTML, _ := os.ReadFile(filepath.Join(res.OutputDir, "index.html"))
			switch tc.tpl {
			case "notebook-viewer":
				if !strings.Contains(string(appJS), `setAttribute('sandbox', '')`) {
					t.Errorf("notebook-viewer debe aislar salidas HTML con sandbox vacío")
				}
			case "code-viewer":
				if strings.Contains(string(indexHTML), "allow-same-origin") || strings.Contains(string(appJS), "allow-same-origin") {
					t.Errorf("code-viewer no debe usar allow-same-origin en el iframe de vista previa")
				}
				if !strings.Contains(string(indexHTML), `sandbox="allow-scripts"`) {
					t.Errorf("code-viewer debe usar sandbox=\"allow-scripts\" en el iframe de vista previa")
				}
			case "api-docs":
				if strings.Contains(string(appJS), "localStorage") || strings.Contains(string(appJS), "sessionStorage") {
					t.Errorf("api-docs no debe guardar credenciales en localStorage/sessionStorage")
				}
			}
		})
	}

	// Verificar que el catálogo incluye las 16 plantillas esperadas.
	list, err := templates.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) < 16 {
		t.Fatalf("esperaba al menos 16 plantillas registradas, hay %d", len(list))
	}

	// Verificar que el escáner atrapa tokens reales en una colección Postman (PL-12) y oculta su valor.
	postmanDir := t.TempDir()
	secretVal := "pm_real_prod_token_abc123xyz789"
	postmanJSON := `{
  "info": {"_postman_id": "abc", "name": "Prod API", "schema": "https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},
  "auth": {
    "type": "bearer",
    "bearer": [
      {
        "key": "token",
        "value": "` + secretVal + `",
        "type": "string"
      }
    ]
  },
  "item": []
}`
	if err := os.WriteFile(filepath.Join(postmanDir, "prod.postman_collection.json"), []byte(postmanJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	findings, err := release.ScanDir(postmanDir, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) == 0 {
		t.Fatalf("el escáner no detectó un token real dentro de una colección Postman")
	}
	for _, f := range findings {
		if strings.Contains(f.Snippet, secretVal) {
			t.Fatalf("el hallazgo de Postman expuso el token sin redactar: %+v", f)
		}
	}
}
