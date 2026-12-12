package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runSession(t *testing.T, inputLines ...string) []Response {
	t.Helper()
	t.Setenv("PROMPT2SITE_DIR", t.TempDir())
	inBuf := bytes.NewBufferString(strings.Join(inputLines, "\n") + "\n")
	var outBuf, errBuf bytes.Buffer

	srv := New(inBuf, &outBuf, &errBuf)
	if err := srv.Run(context.Background()); err != nil {
		t.Fatalf("srv.Run falló: %v", err)
	}

	var responses []Response
	dec := json.NewDecoder(&outBuf)
	for dec.More() {
		var r Response
		if err := dec.Decode(&r); err != nil {
			t.Fatalf("decodificando respuesta JSON-RPC: %v (raw: %s)", err, outBuf.String())
		}
		responses = append(responses, r)
	}
	return responses
}

func TestInitializeAndPing(t *testing.T) {
	resps := runSession(t,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"0.1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
	)
	if len(resps) != 2 {
		t.Fatalf("len(resps) = %d, esperaba 2 (las notificaciones no responden)", len(resps))
	}
	if resps[0].Error != nil {
		t.Fatalf("initialize devolvió error: %+v", resps[0].Error)
	}
	raw, _ := json.Marshal(resps[0].Result)
	if !strings.Contains(string(raw), `"name":"click2site"`) || !strings.Contains(string(raw), `"capabilities"`) {
		t.Errorf("respuesta de initialize inesperada: %s", string(raw))
	}
	if resps[1].Error != nil {
		t.Errorf("ping devolvió error: %+v", resps[1].Error)
	}
}

func TestToolsListReturnsNineTools(t *testing.T) {
	resps := runSession(t, `{"jsonrpc":"2.0","id":10,"method":"tools/list"}`)
	if len(resps) != 1 || resps[0].Error != nil {
		t.Fatalf("tools/list falló: %+v", resps)
	}
	raw, _ := json.Marshal(resps[0].Result)
	var parsed struct {
		Tools []ToolDefinition `json:"tools"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.Tools) != 9 {
		t.Fatalf("len(Tools) = %d, esperaba 9", len(parsed.Tools))
	}
}

func TestToolsCallListTemplates(t *testing.T) {
	resps := runSession(t, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_templates","arguments":{}}}`)
	if len(resps) != 1 || resps[0].Error != nil {
		t.Fatalf("list_templates falló: %+v", resps)
	}
	raw, _ := json.Marshal(resps[0].Result)
	var toolRes CallToolResult
	if err := json.Unmarshal(raw, &toolRes); err != nil {
		t.Fatal(err)
	}
	if toolRes.IsError || len(toolRes.Content) == 0 {
		t.Fatalf("list_templates devolvió error: %+v", toolRes)
	}
	for _, name := range []string{"file-gallery", "photo-wall", "landing", "docs", "wasm-games"} {
		if !strings.Contains(toolRes.Content[0].Text, name) {
			t.Errorf("falta template %q en list_templates", name)
		}
	}
}

func TestToolsCallInspectScaffoldAndDryRunPublish(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "juego.wasm"), []byte("\x00asm\x01\x00\x00\x00"), 0o644); err != nil {
		t.Fatal(err)
	}
	escapedDir, _ := json.Marshal(dir)

	resps := runSession(t,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"inspect_directory","arguments":{"path":`+string(escapedDir)+`}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"scaffold_site","arguments":{"path":`+string(escapedDir)+`}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"publish_site","arguments":{"path":`+string(escapedDir)+`,"confirm":false}}}`,
	)
	if len(resps) != 3 {
		t.Fatalf("len(resps) = %d, esperaba 3", len(resps))
	}

	// 1. inspect_directory
	raw1, _ := json.Marshal(resps[0].Result)
	if !strings.Contains(string(raw1), "wasm-games") {
		t.Errorf("inspect_directory no sugirió wasm-games: %s", string(raw1))
	}

	// 2. scaffold_site
	if _, err := os.Stat(filepath.Join(dir, "site", "index.html")); err != nil {
		t.Errorf("scaffold_site no generó site/index.html: %v", err)
	}

	// 3. publish_site sin confirm
	raw3, _ := json.Marshal(resps[2].Result)
	var toolRes3 CallToolResult
	if err := json.Unmarshal(raw3, &toolRes3); err != nil {
		t.Fatal(err)
	}
	if len(toolRes3.Content) == 0 || !strings.Contains(toolRes3.Content[0].Text, `"requiresConfirmation": true`) || !strings.Contains(toolRes3.Content[0].Text, `"published": false`) {
		t.Errorf("publish_site sin confirm no devolvió modo resumen: %+v", toolRes3)
	}
	if !strings.Contains(toolRes3.Content[0].Text, `"unreviewed"`) || !strings.Contains(toolRes3.Content[0].Text, `juego.wasm`) {
		t.Errorf("publish_site no informó el binario .wasm en unreviewed: %s", toolRes3.Content[0].Text)
	}
}

func TestToolsCallUnknownTool(t *testing.T) {
	resps := runSession(t, `{"jsonrpc":"2.0","id":99,"method":"tools/call","params":{"name":"tool_inexistente","arguments":{}}}`)
	if len(resps) != 1 {
		t.Fatalf("len(resps) = %d, esperaba 1", len(resps))
	}
	if resps[0].Error == nil {
		t.Fatalf("esperaba error JSON-RPC para tool inexistente, obtuvo: %+v", resps[0])
	}
}

func TestMalformedJSONReturnsParseError(t *testing.T) {
	resps := runSession(t, `{json malformado`)
	if len(resps) != 1 {
		t.Fatalf("len(resps) = %d, esperaba 1", len(resps))
	}
	if resps[0].Error == nil || resps[0].Error.Code != ErrCodeParseError {
		t.Fatalf("esperaba error -32700 (Parse error), obtuvo: %+v", resps[0].Error)
	}
}

// TestMCPPublishReviewDoesNotTouchCurrent reproduce MS-1 en MCP:
// confirm:false no modifica current/, devuelve releaseId y fileList con hashes,
// y confirm:true exige releaseId.
func TestMCPPublishReviewDoesNotTouchCurrent(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("PROMPT2SITE_DIR", stateDir)

	dir := t.TempDir()
	siteDir := filepath.Join(dir, "site")
	if err := os.MkdirAll(siteDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<h1>v2</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Simulamos una v1 ya publicada en current/.
	currentDir := filepath.Join(stateDir, "releases", "demo", "current")
	if err := os.MkdirAll(currentDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(currentDir, "index.html"), []byte("<h1>v1</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}

	escapedDir, _ := json.Marshal(dir)
	inBuf := bytes.NewBufferString(strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"publish_site","arguments":{"path":` + string(escapedDir) + `,"name":"demo","confirm":false}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"publish_site","arguments":{"path":` + string(escapedDir) + `,"name":"demo","confirm":true}}}`,
	}, "\n") + "\n")
	var outBuf, errBuf bytes.Buffer
	srv := New(inBuf, &outBuf, &errBuf)
	srv.PublishFunc = func(params PublishSiteParams) (any, error) {
		return map[string]any{"published": true, "releaseId": params.ReleaseID}, nil
	}
	if err := srv.Run(context.Background()); err != nil {
		t.Fatalf("srv.Run: %v", err)
	}

	var resps []Response
	dec := json.NewDecoder(&outBuf)
	for dec.More() {
		var r Response
		if err := dec.Decode(&r); err != nil {
			t.Fatalf("decode: %v", err)
		}
		resps = append(resps, r)
	}
	if len(resps) != 2 {
		t.Fatalf("len(resps) = %d, esperaba 2", len(resps))
	}

	// 1. current/ debe seguir teniendo v1 intacto.
	gotCurrent, err := os.ReadFile(filepath.Join(currentDir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if string(gotCurrent) != "<h1>v1</h1>" {
		t.Fatalf("publish_site confirm:false modificó current/: %q, esperaba <h1>v1</h1>", string(gotCurrent))
	}

	// 2. La revisión debe devolver releaseId y fileList con sha256.
	raw1, _ := json.Marshal(resps[0].Result)
	var toolRes1 CallToolResult
	if err := json.Unmarshal(raw1, &toolRes1); err != nil {
		t.Fatal(err)
	}
	if toolRes1.IsError || len(toolRes1.Content) == 0 {
		t.Fatalf("confirm:false devolvió error: %+v", toolRes1)
	}
	var payload struct {
		ReleaseID string `json:"releaseId"`
		FileList  []struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
		} `json:"fileList"`
	}
	if err := json.Unmarshal([]byte(toolRes1.Content[0].Text), &payload); err != nil {
		t.Fatalf("payload: %v (%s)", err, toolRes1.Content[0].Text)
	}
	if payload.ReleaseID == "" || len(payload.FileList) != 1 || len(payload.FileList[0].SHA256) != 64 {
		t.Fatalf("resumen MCP incompleto: %+v", payload)
	}

	// 3. confirm:true sin releaseId debe fallar.
	raw2, _ := json.Marshal(resps[1].Result)
	var toolRes2 CallToolResult
	if err := json.Unmarshal(raw2, &toolRes2); err != nil {
		t.Fatal(err)
	}
	if !toolRes2.IsError {
		t.Fatalf("publish_site confirm:true sin releaseId debería fallar, obtuvo: %+v", toolRes2)
	}

	// 4. confirm:true con el releaseId devuelto debe aceptarse.
	inBuf2 := bytes.NewBufferString(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"publish_site","arguments":{"path":` + string(escapedDir) + `,"name":"demo","confirm":true,"releaseId":"` + payload.ReleaseID + `"}}}` + "\n")
	var outBuf2, errBuf2 bytes.Buffer
	var gotReleaseID string
	srv2 := New(inBuf2, &outBuf2, &errBuf2)
	srv2.PublishFunc = func(params PublishSiteParams) (any, error) {
		gotReleaseID = params.ReleaseID
		return map[string]any{"published": true, "releaseId": params.ReleaseID}, nil
	}
	if err := srv2.Run(context.Background()); err != nil {
		t.Fatalf("srv2.Run: %v", err)
	}
	if gotReleaseID != payload.ReleaseID {
		t.Fatalf("PublishFunc recibió releaseId=%q, esperaba %q", gotReleaseID, payload.ReleaseID)
	}
}
