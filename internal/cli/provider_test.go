package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"click2site/internal/provider"
)

func TestCLIProviderConnectPublishSwitchBlockAndRollback(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLICK2SITE_DIR", dir)

	mockNetlify := provider.NewMockProvider("nfp_valid_token_1234567890abcdef")
	mockVercel := provider.NewMockProvider("vcp_valid_token_1234567890abcdef")

	origLookup := lookupProviderHook
	t.Cleanup(func() { lookupProviderHook = origLookup })
	lookupProviderHook = func(name string) (provider.Provider, error) {
		switch provider.CanonicalName(name) {
		case "netlify":
			return &namedMockProvider{MockProvider: mockNetlify, id: "netlify", label: "Netlify"}, nil
		case "vercel":
			return &namedMockProvider{MockProvider: mockVercel, id: "vercel", label: "Vercel"}, nil
		default:
			return origLookup(name)
		}
	}

	// 1. Habilitar consentimiento de archivo en entorno aislado de prueba (CS-1).
	var out, errOut bytes.Buffer
	if code := RunWithInput([]string{"connections", "consent-file", "on", "--json"}, nil, &out, &errOut); code != ExitOK {
		t.Fatalf("consent-file on: code=%d err=%s", code, errOut.String())
	}

	// 2. Conectar Netlify SIN --yes -> debe pedir confirmación antes de la llamada de prueba (HE-1, código 2).
	out.Reset()
	errOut.Reset()
	code := RunWithInput(
		[]string{"provider", "connect", "netlify", "--token-stdin", "--json"},
		strings.NewReader("nfp_valid_token_1234567890abcdef\n"),
		&out, &errOut,
	)
	if code != ExitNeedConfirm {
		t.Fatalf("connect sin --yes esperaba 2, obtuve %d out=%s err=%s", code, out.String(), errOut.String())
	}

	// 3. Conectar Netlify CON --yes -> valida y guarda en CS-1 sin mostrar el valor.
	out.Reset()
	errOut.Reset()
	code = RunWithInput(
		[]string{"provider", "connect", "netlify", "--token-stdin", "--yes", "--json"},
		strings.NewReader("nfp_valid_token_1234567890abcdef\n"),
		&out, &errOut,
	)
	if code != ExitOK {
		t.Fatalf("connect con --yes falló: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	if strings.Contains(out.String(), "nfp_valid_token_1234567890abcdef") {
		t.Fatal("el token se filtró en la salida JSON")
	}

	// 4. Preparar carpeta de sitio y verificar PV-3: contraseña en Netlify DEBE bloquearse.
	siteFolder := t.TempDir()
	if err := os.MkdirAll(filepath.Join(siteFolder, "site"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siteFolder, "site", "index.html"), []byte("<h1>V1</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}

	out.Reset()
	errOut.Reset()
	code = RunWithInput(
		[]string{"publish", siteFolder, "--name", "demo-he", "--mode", "netlify", "--password-stdin", "--yes", "--json"},
		strings.NewReader("mi-clave-123\n"),
		&out, &errOut,
	)
	if code != ExitError || !strings.Contains(out.String(), provider.ErrCodeUnsupported) {
		t.Fatalf("PV-3 debía bloquear contraseña en Netlify: code=%d out=%s", code, out.String())
	}

	// 5. Publicar en Netlify sin --yes -> código 2 con aviso R11 y releaseId.
	out.Reset()
	errOut.Reset()
	code = RunWithInput([]string{"publish", siteFolder, "--name", "demo-he", "--mode", "netlify", "--json"}, nil, &out, &errOut)
	if code != ExitNeedConfirm {
		t.Fatalf("publish sin --yes esperaba 2, obtuve %d out=%s", code, out.String())
	}
	var sumResp struct {
		ReleaseID        string `json:"releaseId"`
		ThirdPartyNotice string `json:"thirdPartyNotice"`
		Provider         string `json:"provider"`
	}
	if err := json.Unmarshal(out.Bytes(), &sumResp); err != nil {
		t.Fatalf("json summary: %v (%s)", err, out.String())
	}
	if sumResp.ReleaseID == "" || sumResp.Provider != "netlify" || !strings.Contains(sumResp.ThirdPartyNotice, "servidores externos") {
		t.Fatalf("resumen R11 incompleto: %+v", sumResp)
	}

	// 6. Confirmar publicación v1 con --yes --release <id>.
	out.Reset()
	errOut.Reset()
	code = RunWithInput([]string{"publish", siteFolder, "--name", "demo-he", "--mode", "netlify", "--yes", "--release", sumResp.ReleaseID, "--json"}, nil, &out, &errOut)
	if code != ExitOK {
		t.Fatalf("publish v1 falló: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	var pub1 struct {
		DeployID  string `json:"deployId"`
		PublicURL string `json:"publicUrl"`
	}
	if err := json.Unmarshal(out.Bytes(), &pub1); err != nil {
		t.Fatal(err)
	}
	if pub1.DeployID == "" || pub1.PublicURL == "" {
		t.Fatalf("pub1 incompleto: %+v", pub1)
	}

	// 7. CS-2 / HE-1: connections delete sin --yes indica qué sitio deja de actualizarse.
	out.Reset()
	errOut.Reset()
	code = RunWithInput([]string{"connections", "delete", "provider:netlify", "--json"}, nil, &out, &errOut)
	if code != ExitNeedConfirm || !strings.Contains(out.String(), "demo-he") {
		t.Fatalf("connections delete debía avisar sobre demo-he: code=%d out=%s", code, out.String())
	}

	// 8. HE-5: cambiar de Netlify a Vercel SIN --confirm-provider-switch -> bloqueado (código 2).
	out.Reset()
	errOut.Reset()
	code = RunWithInput([]string{"publish", siteFolder, "--name", "demo-he", "--mode", "vercel", "--yes", "--json"}, nil, &out, &errOut)
	if code != ExitNeedConfirm || !strings.Contains(out.String(), "requiresProviderSwitchConfirmation") {
		t.Fatalf("HE-5 debía bloquear cambio de proveedor sin confirmación: code=%d out=%s", code, out.String())
	}

	// 9. HE-5: --fallback con dos proveedores externos sin confirmación -> bloqueado (código 2).
	out.Reset()
	errOut.Reset()
	code = RunWithInput([]string{"publish", siteFolder, "--name", "demo-he", "--mode", "netlify", "--fallback", "netlify,vercel", "--yes", "--json"}, nil, &out, &errOut)
	if code != ExitNeedConfirm {
		t.Fatalf("HE-5 debía bloquear dos proveedores simultáneos en --fallback: code=%d out=%s", code, out.String())
	}

	// 10. Publicar v2 en Netlify y luego hacer rollback remoto a v1.
	if err := os.WriteFile(filepath.Join(siteFolder, "site", "index.html"), []byte("<h1>V2</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	code = RunWithInput([]string{"publish", siteFolder, "--name", "demo-he", "--mode", "netlify", "--yes", "--json"}, nil, &out, &errOut)
	if code != ExitOK {
		t.Fatalf("publish v2 falló: code=%d out=%s", code, out.String())
	}

	out.Reset()
	errOut.Reset()
	code = RunWithInput([]string{"provider", "rollback", "demo-he", "--deploy", pub1.DeployID, "--yes", "--json"}, nil, &out, &errOut)
	if code != ExitOK || !strings.Contains(out.String(), pub1.DeployID) {
		t.Fatalf("provider rollback falló: code=%d out=%s", code, out.String())
	}
}

type namedMockProvider struct {
	*provider.MockProvider
	id    string
	label string
}

func (n *namedMockProvider) Name() string        { return n.id }
func (n *namedMockProvider) DisplayName() string { return n.label }
func (n *namedMockProvider) Guide() provider.ConnectionGuide {
	g := n.MockProvider.Guide()
	g.Provider = n.id
	g.DisplayName = n.label
	g.ThirdPartyNotice = provider.ThirdPartyNotice(n.label)
	g.SecretKeyName = provider.SecretName(n.id)
	return g
}
