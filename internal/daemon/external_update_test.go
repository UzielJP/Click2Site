package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"click2site/internal/provider"
	"click2site/internal/state"
)

func TestDaemonUpdateExternalProviderRedeploys(t *testing.T) {
	t.Setenv("PROMPT2SITE_DIR", t.TempDir())
	t.Setenv("CLICK2SITE_DIR", "")
	t.Setenv("FISCHGLAS_DIR", "")

	mock := provider.NewMockProvider("mock-token-1234567890abcdef")
	d, err := New(Options{
		ProviderLookup: func(name string) (provider.Provider, error) {
			return mock, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Guardar credencial simulada en el almacén del demonio.
	if err := d.secrets.Set(provider.SecretName(mock.Name()), "static-provider-mock", "mock-token-1234567890abcdef"); err != nil {
		t.Fatal(err)
	}

	folder := t.TempDir()
	siteDir := filepath.Join(folder, "site")
	if err := os.MkdirAll(siteDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "index.html"), []byte("<h1>v2 actualizada</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<h1>v1</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- d.Run(ctx) }()

	// Esperar a que el demonio publique puerto y estado.
	deadline := time.Now().Add(3 * time.Second)
	for d.Port() == 0 || d.st == nil {
		if time.Now().After(deadline) {
			t.Fatal("el demonio no arrancó a tiempo")
		}
		time.Sleep(15 * time.Millisecond)
	}

	d.mu.Lock()
	d.st.Upsert(state.Site{
		Name:           "mi-externo",
		Folder:         folder,
		SiteDir:        siteDir,
		Mode:           "mock",
		Provider:       "mock",
		ProviderSiteID: "mock-site-1",
		PublicURL:      "https://mi-externo.mock.example",
		Status:         "published",
	})
	_ = d.st.Save()
	d.mu.Unlock()

	body, _ := json.Marshal(map[string]any{"name": "mi-externo"})
	req, err := http.NewRequest(http.MethodPost, "http://127.0.0.1:"+itoa(d.Port())+"/update", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Click2Site-Token", d.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /update devolvió HTTP %d", resp.StatusCode)
	}
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out["hotUpdated"] != true {
		t.Fatalf("esperaba hotUpdated=true al re-desplegar proveedor externo: %+v", out)
	}
	if out["deployId"] == "" || out["deployId"] == nil {
		t.Fatalf("esperaba deployId nuevo tras re-despliegue: %+v", out)
	}
	activeDep := mock.ActiveDeployID["site-mi-externo"]
	if activeDep == "" {
		t.Fatal("el proveedor externo no recibió ningún despliegue en POST /update")
	}
	if got := string(mock.DeployedContent[activeDep]["index.html"]); got != "<h1>v2 actualizada</h1>" {
		t.Fatalf("el proveedor externo recibió contenido viejo: %q", got)
	}

	cancel()
	<-done
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
