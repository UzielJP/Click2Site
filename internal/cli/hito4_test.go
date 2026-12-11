package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"prompt2site/internal/cloudflare"
)

func makeSampleCFToken(t *testing.T) string {
	t.Helper()
	raw, _ := json.Marshal(map[string]string{
		"a": "acct-demo-123",
		"t": "tun-demo-456",
		"s": "super-secret-bytes-789",
	})
	return base64.StdEncoding.EncodeToString(raw)
}

// TestConnectionsListSaveDeleteAndAffectedSites verifica CS-2 y CS-3 en CLI.
func TestConnectionsListSaveDeleteAndAffectedSites(t *testing.T) {
	stateDir := startCLITestDaemon(t)
	proj := newProject(t)
	tok := makeSampleCFToken(t)
	port := freeTestPort(t)

	// Publicar un sitio named para generar la conexión named:mi-dom en el almacén.
	t.Setenv("PROMPT2SITE_DIR", stateDir)
	var outB, errB bytes.Buffer
	code := RunWithInput([]string{
		"publish", proj, "--name", "mi-dom", "--mode", "named", "--port", port,
		"--public-url", "https://mi.ejemplo.com", "--token-stdin", "--yes", "--json",
	}, strings.NewReader(tok+"\n"), &outB, &errB)
	if code != ExitOK {
		t.Fatalf("publish named = %d (stderr: %s)", code, errB.String())
	}

	// Listar conexiones: debe mostrar nombre, tipo, fecha y sitio afectado, NUNCA el valor.
	code, out, errOut := runCLI(t, stateDir, "connections", "list", "--json")
	if code != ExitOK {
		t.Fatalf("connections list = %d (stderr: %s)", code, errOut)
	}
	if strings.Contains(out, tok) || strings.Contains(out, "super-secret-bytes-789") {
		t.Fatalf("connections list expuso el valor del secreto: %s", out)
	}
	if !strings.Contains(out, `"named:mi-dom"`) || !strings.Contains(out, `"mi-dom"`) {
		t.Fatalf("connections list no incluyó la conexión ni el sitio afectado: %s", out)
	}

	// Eliminar sin --yes => código 2 e indica sitios que dejarán de funcionar.
	code, out, _ = runCLI(t, stateDir, "connections", "delete", "named:mi-dom", "--json")
	if code != ExitNeedConfirm {
		t.Fatalf("connections delete sin --yes = %d, esperaba %d (%s)", code, ExitNeedConfirm, out)
	}
	if !strings.Contains(out, `"mi-dom"`) || !strings.Contains(out, `"requiresConfirmation": true`) {
		t.Fatalf("confirmación de borrado no listó sitios afectados: %s", out)
	}

	// Eliminar con --yes => código 0 y ya no aparece en list.
	code, out, errOut = runCLI(t, stateDir, "connections", "delete", "named:mi-dom", "--yes", "--json")
	if code != ExitOK {
		t.Fatalf("connections delete --yes = %d (stderr: %s)", code, errOut)
	}
	code, out, _ = runCLI(t, stateDir, "connections", "list", "--json")
	if code != ExitOK || strings.Contains(out, `"named:mi-dom"`) {
		t.Fatalf("la conexión siguió existiendo tras delete: %s", out)
	}

	// Guardar una Global API Key debe rechazarse explícitamente (CS-3).
	outB.Reset()
	errB.Reset()
	code = RunWithInput([]string{
		"connections", "save", "cf-bad", "--type", "cloudflare-named-tunnel", "--token-stdin", "--json",
	}, strings.NewReader("0123456789abcdef0123456789abcdef01234\n"), &outB, &errB)
	if code != ExitError || !strings.Contains(outB.String(), "Global API Key") {
		t.Fatalf("esperaba rechazo por Global API Key, code=%d out=%s", code, outB.String())
	}
}

// TestPublishNamedPanelMappingFallbackWarningAndVerify verifica CS-3, CS-4 y CS-5.
func TestPublishNamedPanelMappingFallbackWarningAndVerify(t *testing.T) {
	stateDir := startCLITestDaemon(t)
	proj := newProject(t)
	tok := makeSampleCFToken(t)
	port := freeTestPort(t)

	tokFile := filepath.Join(t.TempDir(), "tok")
	if err := os.WriteFile(tokFile, []byte(tok), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. Global API Key en publish --mode named debe fallar antes de preparar nada.
	badFile := filepath.Join(t.TempDir(), "global.key")
	_ = os.WriteFile(badFile, []byte("0123456789abcdef0123456789abcdef01234"), 0o600)
	code, out, _ := runCLI(t, stateDir, "publish", proj,
		"--name", "bad-cf", "--mode", "named", "--port", port,
		"--public-url", "https://bad.ejemplo.com", "--token-file", badFile, "--json")
	if code != ExitError || !strings.Contains(out, "Global API Key") {
		t.Fatalf("publish aceptó Global API Key: code=%d out=%s", code, out)
	}

	// 2. Revisión sin --yes muestra mapeo exacto del panel y aviso de cambio de URL por respaldo ssh.
	code, out, errOut := runCLI(t, stateDir, "publish", proj,
		"--name", "ok-cf", "--mode", "named", "--port", port,
		"--public-url", "https://ok.ejemplo.com", "--token-file", tokFile, "--json")
	if code != ExitNeedConfirm {
		t.Fatalf("revisión named = %d (stderr: %s)", code, errOut)
	}
	if !strings.Contains(out, `"panelMapping"`) || !strings.Contains(out, "127.0.0.1:"+port) {
		t.Fatalf("resumen named no incluyó mapeo exacto del panel: %s", out)
	}
	if !strings.Contains(out, "cambiará la URL pública") {
		t.Fatalf("resumen named con respaldo ssh no advirtió cambio de URL: %s", out)
	}

	// 3. Con --fallback none desaparece el aviso de respaldo ssh.
	code, out, _ = runCLI(t, stateDir, "publish", proj,
		"--name", "ok-cf-nofb", "--mode", "named", "--port", port,
		"--public-url", "https://ok.ejemplo.com", "--token-file", tokFile, "--fallback", "none", "--json")
	if code != ExitNeedConfirm {
		t.Fatalf("revisión --fallback none = %d", code)
	}
	if strings.Contains(out, "cambiará la URL pública") {
		t.Fatalf("--fallback none no debería advertir cambio a ssh: %s", out)
	}

	// 4. --verify distingue falla de ruta del panel y éxito.
	prevHook := verifyNamedHook
	defer func() { verifyNamedHook = prevHook }()

	verifyNamedHook = func(ctx context.Context, opts cloudflare.VerifyOptions) cloudflare.VerifyResult {
		return cloudflare.VerifyResult{
			OK:       false,
			Cause:    cloudflare.CausePanelRoute,
			Message:  "ruta del panel incorrecta",
			NextStep: "revisá Public Hostnames",
		}
	}
	code, out, _ = runCLI(t, stateDir, "publish", proj,
		"--name", "ok-cf", "--mode", "named", "--port", port,
		"--public-url", "https://ok.ejemplo.com", "--token-file", tokFile, "--yes", "--verify", "--json")
	if code != ExitError || !strings.Contains(out, `"named_verify_panel_route"`) {
		t.Fatalf("esperaba error named_verify_panel_route, code=%d out=%s", code, out)
	}

	verifyNamedHook = func(ctx context.Context, opts cloudflare.VerifyOptions) cloudflare.VerifyResult {
		return cloudflare.VerifyResult{OK: true, Cause: cloudflare.CauseOK, Message: "ok"}
	}
	code, out, errOut = runCLI(t, stateDir, "publish", proj,
		"--name", "ok-cf", "--mode", "named", "--port", port,
		"--public-url", "https://ok.ejemplo.com", "--token-file", tokFile, "--yes", "--verify", "--json")
	if code != ExitOK || !strings.Contains(out, `"cause": "ok"`) {
		t.Fatalf("esperaba éxito verificado, code=%d out=%s err=%s", code, out, errOut)
	}

	// 5. Republicar un sitio named reutilizando el token ya guardado en el almacén seguro (sin --token-file).
	code, out, errOut = runCLI(t, stateDir, "publish", proj,
		"--name", "ok-cf", "--mode", "named", "--port", port,
		"--public-url", "https://ok.ejemplo.com", "--yes", "--json")
	if code != ExitOK {
		t.Fatalf("esperaba republicación named reutilizando token guardado, code=%d out=%s err=%s", code, out, errOut)
	}
}

// TestCloudflareCreateTunnelConfirmationAndCleanup verifica CS-6 en CLI.
func TestCloudflareCreateTunnelConfirmationAndCleanup(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/user/tokens/verify":
			_, _ = w.Write([]byte(`{"success":true,"result":{"id":"t1","status":"active"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/accounts/acc1/cfd_tunnel":
			_, _ = w.Write([]byte(`{"success":true,"result":{"id":"tun-1","token":"eyJhIjoiYWNjMSIsInQiOiJ0dW4tMSIsInMiOiJzZWMifQ=="}}`))
		case r.Method == http.MethodPut && r.URL.Path == "/accounts/acc1/cfd_tunnel/tun-1/configurations":
			_, _ = w.Write([]byte(`{"success":true,"result":{}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/zones/z1/dns_records":
			_, _ = w.Write([]byte(`{"success":true,"result":{"id":"dns-1","type":"CNAME","name":"sitio.ejemplo.com","content":"tun-1.cfargotunnel.com","proxied":true}}`))
		case r.Method == http.MethodDelete:
			_, _ = w.Write([]byte(`{"success":true,"result":{}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prevBase := cloudflareAPIBaseURL
	cloudflareAPIBaseURL = srv.URL
	defer func() { cloudflareAPIBaseURL = prevBase }()

	stateDir := t.TempDir()
	// Sin --yes muestra plan y sale con código 2.
	code, out, _ := runCLI(t, stateDir, "cloudflare", "create-tunnel",
		"--account-id", "acc1", "--zone-id", "z1", "--name", "mi-t",
		"--hostname", "sitio.ejemplo.com", "--port", "8080", "--json")
	if code != ExitNeedConfirm || !strings.Contains(out, `"requiresConfirmation": true`) {
		t.Fatalf("create-tunnel sin --yes = %d out=%s", code, out)
	}

	// Con --yes y --token-stdin crea el túnel y guarda el token en el almacén seguro.
	t.Setenv("PROMPT2SITE_DIR", stateDir)
	var outB, errB bytes.Buffer
	code = RunWithInput([]string{
		"cloudflare", "create-tunnel",
		"--account-id", "acc1", "--zone-id", "z1", "--name", "mi-t",
		"--hostname", "sitio.ejemplo.com", "--port", "8080", "--site", "mi-s",
		"--token-stdin", "--yes", "--json",
	}, strings.NewReader("scoped_cf_api_token_ok\n"), &outB, &errB)
	if code != ExitOK || !strings.Contains(outB.String(), `"savedKey": "named:mi-s"`) {
		t.Fatalf("create-tunnel --yes = %d out=%s err=%s", code, outB.String(), errB.String())
	}
}
