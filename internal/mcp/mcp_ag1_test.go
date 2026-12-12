package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"click2site/internal/release"
	"click2site/internal/state"
)

func TestMCPAG1PreviewUpdateAndRollbackRequireReleaseID(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("CLICK2SITE_DIR", stateDir)
	t.Setenv("PROMPT2SITE_DIR", "")

	folder := t.TempDir()
	siteDir := filepath.Join(folder, "site")
	if err := os.MkdirAll(siteDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<h1>V1</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Registrar sitio y crear 2 releases archivadas.
	relStore := &release.Store{Dir: filepath.Join(stateDir, "releases", "demo")}
	p1, err := relStore.Prepare(siteDir, release.Options{})
	if err != nil {
		t.Fatal(err)
	}
	a1, err := relStore.Activate(p1.ReleaseID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<h1>V2</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	p2, err := relStore.Prepare(siteDir, release.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := relStore.Activate(p2.ReleaseID); err != nil {
		t.Fatal(err)
	}
	st, err := state.Load()
	if err != nil {
		t.Fatal(err)
	}
	st.Upsert(state.Site{
		Name:      "demo",
		Folder:    folder,
		SiteDir:   siteDir,
		Mode:      "quick",
		PublicURL: "https://demo.trycloudflare.com",
		Status:    "running",
	})
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}

	var gotPreview, gotUpdate, gotRollback string
	run := func(line string) CallToolResult {
		var outBuf, errBuf bytes.Buffer
		srv := New(strings.NewReader(line+"\n"), &outBuf, &errBuf)
		srv.PreviewFunc = func(args PreviewSiteParams) (any, error) {
			gotPreview = args.Path
			return map[string]any{"url": "http://127.0.0.1:49001", "localOnly": true}, nil
		}
		srv.UpdateFunc = func(args UpdateSiteParams) (any, error) {
			gotUpdate = args.ReleaseID
			return map[string]any{"updated": true, "releaseId": args.ReleaseID}, nil
		}
		srv.RollbackFunc = func(args RollbackSiteParams) (any, error) {
			gotRollback = args.ReleaseID
			return map[string]any{"rolledBack": true, "releaseId": args.ReleaseID}, nil
		}
		if err := srv.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		var resp Response
		if err := json.Unmarshal(outBuf.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v (%s)", err, outBuf.String())
		}
		if resp.Error != nil {
			t.Fatalf("unexpected RPC error: %+v", resp.Error)
		}
		raw, _ := json.Marshal(resp.Result)
		var res CallToolResult
		_ = json.Unmarshal(raw, &res)
		return res
	}

	// 1. preview_site
	escFolder, _ := json.Marshal(folder)
	prevRes := run(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"preview_site","arguments":{"path":` + string(escFolder) + `}}}`)
	if prevRes.IsError || gotPreview == "" {
		t.Fatalf("preview_site falló: %+v", prevRes)
	}

	// 2. update_site confirm=true SIN releaseId -> DEBE rechazarse (AG-1).
	badUpd := run(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"update_site","arguments":{"name":"demo","confirm":true}}}`)
	if !badUpd.IsError || !strings.Contains(badUpd.Content[0].Text, "releaseId") {
		t.Fatalf("update_site sin releaseId debía fallar: %+v", badUpd)
	}

	// 3. update_site confirm=false prepara releaseId -> luego confirm=true con ese releaseId funciona.
	dryUpd := run(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"update_site","arguments":{"name":"demo","confirm":false}}}`)
	if dryUpd.IsError {
		t.Fatalf("update_site dry-run falló: %+v", dryUpd)
	}
	var updSummary struct {
		ReleaseID string `json:"releaseId"`
	}
	_ = json.Unmarshal([]byte(dryUpd.Content[0].Text), &updSummary)
	if updSummary.ReleaseID == "" {
		t.Fatalf("update_site dry-run no devolvió releaseId: %s", dryUpd.Content[0].Text)
	}
	okUpd := run(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"update_site","arguments":{"name":"demo","confirm":true,"releaseId":"` + updSummary.ReleaseID + `"}}}`)
	if okUpd.IsError || gotUpdate != updSummary.ReleaseID {
		t.Fatalf("update_site confirm=true falló: %+v", okUpd)
	}

	// 4. rollback_site confirm=true SIN releaseId -> DEBE rechazarse (AG-1).
	badRb := run(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"rollback_site","arguments":{"name":"demo","confirm":true}}}`)
	if !badRb.IsError || !strings.Contains(badRb.Content[0].Text, "releaseId") {
		t.Fatalf("rollback_site sin releaseId debía fallar: %+v", badRb)
	}

	// 5. rollback_site confirm=false lista releases -> luego confirm=true con v1ArchID funciona.
	v1ArchID := filepath.Base(a1.ReleaseDir)
	dryRb := run(`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"rollback_site","arguments":{"name":"demo","confirm":false}}}`)
	if dryRb.IsError || !strings.Contains(dryRb.Content[0].Text, v1ArchID) {
		t.Fatalf("rollback_site dry-run no listó %s: %+v", v1ArchID, dryRb)
	}
	okRb := run(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"rollback_site","arguments":{"name":"demo","confirm":true,"releaseId":"` + v1ArchID + `"}}}`)
	if okRb.IsError || gotRollback != v1ArchID {
		t.Fatalf("rollback_site confirm=true falló: %+v", okRb)
	}
}
