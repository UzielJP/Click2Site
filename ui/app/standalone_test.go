package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"click2site-ui/bridge"
)

func TestParseOpenArgsSpacesUnicodeUNCAndLongPaths(t *testing.T) {
	in := []string{
		` "C:\Users\María José\Mis fotos\vacaciones 2026.png" `,
		`\\?\C:\carpeta larga\documento año.pdf`,
		`\\?\UNC\servidor\compartida\hoja.xlsx`,
		`\\servidor\compartida\hoja.xlsx`, // duplicado tras normalizar UNC
		"mal\x00nulo.txt",
		"--no-open",
		"",
	}
	got := ParseOpenArgs(in)
	if len(got) != 3 {
		t.Fatalf("ParseOpenArgs devolvió %d elementos (%v), esperaba 3", len(got), got)
	}
	if got[0] != `C:\Users\María José\Mis fotos\vacaciones 2026.png` {
		t.Fatalf("arg[0] inesperado: %q", got[0])
	}
	if got[1] != `C:\carpeta larga\documento año.pdf` {
		t.Fatalf("arg[1] ruta larga no normalizada: %q", got[1])
	}
	if got[2] != `\\servidor\compartida\hoja.xlsx` {
		t.Fatalf("arg[2] UNC no normalizada: %q", got[2])
	}
}

func TestStandaloneSingleInstancePathJailReadOnlyAndExecutableSafety(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	notePath := filepath.Join(dir, "nota con espacios.md")
	exePath := filepath.Join(dir, "instalador.exe")
	secretPath := filepath.Join(outside, "privado.txt")
	_ = os.WriteFile(notePath, []byte("# Hola"), 0o644)
	_ = os.WriteFile(exePath, []byte("MZ\x90\x00NO-EJECUTAR"), 0o644)
	_ = os.WriteFile(secretPath, []byte("SECRETO"), 0o644)

	srv, err := NewServer(&bridge.Client{StateDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Instancia única: segunda invocación reenvía los archivos por 127.0.0.1 con token.
	if err := ForwardStandaloneToInstance(ts.URL, "token-malo", []string{notePath}); err == nil {
		t.Fatal("ForwardStandaloneToInstance debía fallar con token inválido")
	}
	if err := ForwardStandaloneToInstance(ts.URL, srv.Token(), []string{notePath, exePath}); err != nil {
		t.Fatalf("ForwardStandaloneToInstance falló: %v", err)
	}

	// 2. Verificar sesiones creadas: modo solo lectura por defecto y ejecutable como unsupported.
	reqList, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/standalone/list", nil)
	reqList.Header.Set("X-UI-Token", srv.Token())
	respList, err := ts.Client().Do(reqList)
	if err != nil {
		t.Fatal(err)
	}
	var listed struct {
		Sessions []StandaloneSession `json:"sessions"`
	}
	_ = json.NewDecoder(respList.Body).Decode(&listed)
	respList.Body.Close()
	if len(listed.Sessions) != 2 {
		t.Fatalf("esperaba 2 sesiones sueltas, obtuve %d", len(listed.Sessions))
	}
	noteSess := listed.Sessions[0]
	exeSess := listed.Sessions[1]
	if !noteSess.ReadOnly || noteSess.EditConfirmed || noteSess.ViewerID != "markdown" {
		t.Fatalf("sesión markdown inesperada: %+v", noteSess)
	}
	if !exeSess.Executable || exeSess.ViewerID != "unsupported" || !exeSess.ReadOnly {
		t.Fatalf("ejecutable debe abrirse como unsupported + Executable=true + ReadOnly=true: %+v", exeSess)
	}

	// 3. Cárcel de rutas: archivo dentro sí se lee; traversal o ruta absoluta fuera -> 403.
	reqOK, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/standalone/file?id="+noteSess.ID+"&path=nota+con+espacios.md", nil)
	reqOK.Header.Set("X-UI-Token", srv.Token())
	respOK, _ := ts.Client().Do(reqOK)
	respOK.Body.Close()
	if respOK.StatusCode != http.StatusOK {
		t.Fatalf("lectura dentro de carpeta contenedora dio %d", respOK.StatusCode)
	}
	for _, bad := range []string{"../privado.txt", "/etc/passwd", secretPath} {
		reqBad, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/standalone/file?id="+noteSess.ID+"&path="+bad, nil)
		reqBad.Header.Set("X-UI-Token", srv.Token())
		respBad, _ := ts.Client().Do(reqBad)
		respBad.Body.Close()
		if respBad.StatusCode != http.StatusForbidden {
			t.Fatalf("ruta hostil %q en archivo suelto debía dar 403, obtuve %d", bad, respBad.StatusCode)
		}
	}

	// 4. Confirmación explícita requerida para salir de solo lectura.
	reqNoConf, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/standalone/confirm-edit", strings.NewReader(`{"id":"`+noteSess.ID+`","confirm":false}`))
	reqNoConf.Header.Set("X-UI-Token", srv.Token())
	respNoConf, _ := ts.Client().Do(reqNoConf)
	respNoConf.Body.Close()
	if respNoConf.StatusCode != http.StatusBadRequest {
		t.Fatalf("confirm:false debía devolver 400, obtuve %d", respNoConf.StatusCode)
	}
	reqConf, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/standalone/confirm-edit", strings.NewReader(`{"id":"`+noteSess.ID+`","confirm":true}`))
	reqConf.Header.Set("X-UI-Token", srv.Token())
	respConf, _ := ts.Client().Do(reqConf)
	var confirmed StandaloneSession
	_ = json.NewDecoder(respConf.Body).Decode(&confirmed)
	respConf.Body.Close()
	if respConf.StatusCode != http.StatusOK || confirmed.ReadOnly || !confirmed.EditConfirmed {
		t.Fatalf("confirm:true falló: status=%d sess=%+v", respConf.StatusCode, confirmed)
	}

	// 5. /standalone-file exige token (?t= o X-UI-Token) y sirve el archivo para <img>/<video>/<object>.
	encPath := url.QueryEscape(noteSess.RelPath)
	respNoTok, err := http.Get(ts.URL + "/standalone-file?id=" + noteSess.ID + "&path=" + encPath)
	if err != nil {
		t.Fatalf("GET /standalone-file sin token: %v", err)
	}
	respNoTok.Body.Close()
	if respNoTok.StatusCode != http.StatusUnauthorized {
		t.Fatalf("esperaba 401 sin token en /standalone-file, got %d", respNoTok.StatusCode)
	}

	respQueryTok, err := http.Get(ts.URL + "/standalone-file?id=" + noteSess.ID + "&path=" + encPath + "&t=" + srv.Token())
	if err != nil {
		t.Fatalf("GET /standalone-file con ?t=: %v", err)
	}
	respQueryTok.Body.Close()
	if respQueryTok.StatusCode != http.StatusOK {
		t.Fatalf("esperaba 200 con ?t= en /standalone-file, got %d", respQueryTok.StatusCode)
	}
}
