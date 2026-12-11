package inspect

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWave2TemplateDetectionAndBuild(t *testing.T) {
	t.Run("notebook-viewer", func(t *testing.T) {
		dir := t.TempDir()
		nb := `{"cells":[{"cell_type":"markdown","source":["# Hola"]},{"cell_type":"code","source":["print(1)"],"outputs":[]}],"metadata":{},"nbformat":4}`
		writeFile(t, dir, "analisis.ipynb", nb)
		writeFile(t, dir, "README.md", "# Demo")

		res, err := Inspect(dir)
		if err != nil {
			t.Fatal(err)
		}
		if res.SuggestedTemplate != "notebook-viewer" {
			t.Fatalf("esperaba notebook-viewer, obtuve %q (motivo: %s)", res.SuggestedTemplate, res.Reason)
		}
	})

	t.Run("code-viewer", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "main.go", "package main\nfunc main(){}\n")
		writeFile(t, dir, "app.js", "console.log('hola');\n")
		writeFile(t, dir, "styles.css", "body { color: #111; }\n")
		writeFile(t, dir, "README.md", "# Codigo")

		res, err := Inspect(dir)
		if err != nil {
			t.Fatal(err)
		}
		if res.SuggestedTemplate != "code-viewer" {
			t.Fatalf("esperaba code-viewer, obtuve %q (motivo: %s)", res.SuggestedTemplate, res.Reason)
		}
	})

	t.Run("before-after image pairs", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "hero-v1.png", "png1")
		writeFile(t, dir, "hero-v2.png", "png2")
		writeFile(t, dir, "banner_antes.jpg", "jpg1")
		writeFile(t, dir, "banner_despues.jpg", "jpg2")

		res, err := Inspect(dir)
		if err != nil {
			t.Fatal(err)
		}
		if res.SuggestedTemplate != "before-after" {
			t.Fatalf("esperaba before-after, obtuve %q (motivo: %s)", res.SuggestedTemplate, res.Reason)
		}
		spec, _ := LookupTemplate("before-after")
		items := spec.BuildItems(res.Items, dir)
		if len(items) != 2 {
			t.Fatalf("esperaba 2 pares construidos, obtuve %d: %+v", len(items), items)
		}
	})

	t.Run("before-after diff files", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "cambio.diff", "--- a/x\n+++ b/x\n@@ -1 +1 @@\n-viejo\n+nuevo\n")

		res, err := Inspect(dir)
		if err != nil {
			t.Fatal(err)
		}
		if res.SuggestedTemplate != "before-after" {
			t.Fatalf("esperaba before-after para .diff, obtuve %q", res.SuggestedTemplate)
		}
	})

	t.Run("api-docs openapi and postman", func(t *testing.T) {
		dir1 := t.TempDir()
		writeFile(t, dir1, "openapi.json", `{"openapi":"3.0.0","info":{"title":"Demo"},"paths":{"/ping":{"get":{"summary":"Ping"}}}}`)
		res1, err := Inspect(dir1)
		if err != nil {
			t.Fatal(err)
		}
		if res1.SuggestedTemplate != "api-docs" {
			t.Fatalf("esperaba api-docs para openapi.json, obtuve %q", res1.SuggestedTemplate)
		}

		dir2 := t.TempDir()
		writeFile(t, dir2, "mi-coleccion.json", `{"info":{"_postman_id":"123","name":"Mi API","schema":"https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},"item":[]}`)
		res2, err := Inspect(dir2)
		if err != nil {
			t.Fatal(err)
		}
		if res2.SuggestedTemplate != "api-docs" {
			t.Fatalf("esperaba api-docs para Postman, obtuve %q", res2.SuggestedTemplate)
		}
	})
}

func writeFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
