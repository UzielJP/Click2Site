package daemon

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDaemonToolsBatchSecurityAuthOriginHostAndMethod(t *testing.T) {
	d := &Daemon{token: "tok-tools-batch-secreto", stateDir: t.TempDir()}
	h := d.api()

	endpoints := []struct {
		method      string
		wrongMethod string
		path        string
	}{
		{http.MethodPost, http.MethodGet, "/explorer/tools/batch-rename/preview"},
		{http.MethodPost, http.MethodGet, "/explorer/tools/batch-rename/apply"},
		{http.MethodPost, http.MethodGet, "/explorer/tools/batch-rename/undo"},
		{http.MethodGet, http.MethodPost, "/explorer/tools/duplicates"},
		{http.MethodGet, http.MethodDelete, "/explorer/tags"},
		{http.MethodPost, http.MethodPut, "/explorer/tags"},
	}

	for _, ep := range endpoints {
		t.Run("sin_token_"+ep.method+"_"+ep.path, func(t *testing.T) {
			req := httptest.NewRequest(ep.method, "http://127.0.0.1:43210"+ep.path, strings.NewReader("{}"))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("%s %s sin token dio %d, esperaba 401", ep.method, ep.path, rec.Code)
			}
		})

		t.Run("token_invalido_"+ep.method+"_"+ep.path, func(t *testing.T) {
			req := httptest.NewRequest(ep.method, "http://127.0.0.1:43210"+ep.path, strings.NewReader("{}"))
			req.Header.Set("X-Suiso-Token", "invalido")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("%s %s token inválido dio %d, esperaba 401", ep.method, ep.path, rec.Code)
			}
		})

		t.Run("csrf_origin_ajeno_"+ep.method+"_"+ep.path, func(t *testing.T) {
			for _, badOrigin := range []string{"https://evil.example", "http://atacante.local:9000", "null", "file://"} {
				req := httptest.NewRequest(ep.method, "http://127.0.0.1:43210"+ep.path, strings.NewReader("{}"))
				req.Header.Set("X-Suiso-Token", d.token)
				req.Header.Set("Origin", badOrigin)
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				if rec.Code != http.StatusForbidden {
					t.Fatalf("%s %s Origin=%q dio %d, esperaba 403", ep.method, ep.path, badOrigin, rec.Code)
				}
			}
		})

		t.Run("host_no_loopback_"+ep.method+"_"+ep.path, func(t *testing.T) {
			for _, badHost := range []string{"evil.example:43210", "0.0.0.0:43210", "192.168.0.5:43210"} {
				req := httptest.NewRequest(ep.method, "http://127.0.0.1:43210"+ep.path, strings.NewReader("{}"))
				req.Host = badHost
				req.Header.Set("X-Suiso-Token", d.token)
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				if rec.Code != http.StatusForbidden {
					t.Fatalf("%s %s Host=%q dio %d, esperaba 403", ep.method, ep.path, badHost, rec.Code)
				}
			}
		})

		t.Run("metodo_invalido_"+ep.wrongMethod+"_"+ep.path, func(t *testing.T) {
			req := httptest.NewRequest(ep.wrongMethod, "http://127.0.0.1:43210"+ep.path, strings.NewReader("{}"))
			req.Header.Set("X-Suiso-Token", d.token)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("%s %s dio %d, esperaba 405", ep.wrongMethod, ep.path, rec.Code)
			}
		})
	}
}

func TestDaemonToolsBatchEndToEnd(t *testing.T) {
	stateDir := t.TempDir()
	folder := t.TempDir()
	_ = os.WriteFile(filepath.Join(folder, "nota 1.txt"), []byte("contenido-dup-123456"), 0o644)
	_ = os.WriteFile(filepath.Join(folder, "nota 2.txt"), []byte("contenido-dup-123456"), 0o644)
	_ = os.WriteFile(filepath.Join(folder, "existente.txt"), []byte("intocable"), 0o644)

	d := &Daemon{token: "tok-e2e-batch", stateDir: stateDir}
	h := d.api()

	callJSON := func(method, target string, body any) *httptest.ResponseRecorder {
		var rBody *bytes.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rBody = bytes.NewReader(raw)
		} else {
			rBody = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, "http://127.0.0.1:43210"+target, rBody)
		req.Header.Set("X-Suiso-Token", d.token)
		req.Header.Set("Origin", "http://127.0.0.1:51234")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// 1. Batch Rename Preview -> Apply -> Undo
	rule := map[string]any{
		"prefix":        "doc_",
		"caseTransform": "kebab",
		"numbering": map[string]any{
			"enabled":   true,
			"start":     1,
			"padding":   2,
			"position":  "suffix",
			"separator": "-",
		},
	}
	recPrev := callJSON(http.MethodPost, "/explorer/tools/batch-rename/preview", map[string]any{
		"root":  folder,
		"paths": []string{"nota 1.txt", "nota 2.txt"},
		"rule":  rule,
	})
	if recPrev.Code != http.StatusOK {
		t.Fatalf("preview dio %d: %s", recPrev.Code, recPrev.Body.String())
	}
	var prevRes struct {
		CanApply    bool `json:"canApply"`
		ChangeCount int  `json:"changeCount"`
		Items       []struct {
			NewName string `json:"newName"`
		} `json:"items"`
	}
	if err := json.Unmarshal(recPrev.Body.Bytes(), &prevRes); err != nil || !prevRes.CanApply || prevRes.ChangeCount != 2 {
		t.Fatalf("respuesta preview inesperada: err=%v body=%s", err, recPrev.Body.String())
	}
	if prevRes.Items[0].NewName != "doc_nota-1-01.txt" {
		t.Fatalf("NewName[0]=%q, esperaba doc_nota-1-01.txt", prevRes.Items[0].NewName)
	}

	recApply := callJSON(http.MethodPost, "/explorer/tools/batch-rename/apply", map[string]any{
		"root":  folder,
		"paths": []string{"nota 1.txt", "nota 2.txt"},
		"rule":  rule,
	})
	if recApply.Code != http.StatusOK {
		t.Fatalf("apply dio %d: %s", recApply.Code, recApply.Body.String())
	}
	var applyRes struct {
		BatchID      string `json:"batchId"`
		RenamedCount int    `json:"renamedCount"`
	}
	if err := json.Unmarshal(recApply.Body.Bytes(), &applyRes); err != nil || applyRes.BatchID == "" || applyRes.RenamedCount != 2 {
		t.Fatalf("respuesta apply inesperada: %s", recApply.Body.String())
	}

	// Conflicto contra existente.txt devuelve 409 sin sobrescribir.
	recConf := callJSON(http.MethodPost, "/explorer/tools/batch-rename/apply", map[string]any{
		"root":  folder,
		"paths": []string{"doc_nota-1-01.txt"},
		"rule":  map[string]any{"find": "doc_nota-1-01", "replace": "existente"},
	})
	if recConf.Code != http.StatusConflict {
		t.Fatalf("esperaba 409 en conflicto de batch-rename, obtuve %d: %s", recConf.Code, recConf.Body.String())
	}

	// Path traversal en batch-rename devuelve 403.
	recTrav := callJSON(http.MethodPost, "/explorer/tools/batch-rename/preview", map[string]any{
		"root":  folder,
		"paths": []string{"../secreto.txt"},
		"rule":  map[string]any{"prefix": "x_"},
	})
	if recTrav.Code != http.StatusForbidden {
		t.Fatalf("esperaba 403 en traversal de batch-rename, obtuve %d: %s", recTrav.Code, recTrav.Body.String())
	}

	// Undo revierte los nombres originales.
	recUndo := callJSON(http.MethodPost, "/explorer/tools/batch-rename/undo", map[string]any{
		"root":    folder,
		"batchId": applyRes.BatchID,
	})
	if recUndo.Code != http.StatusOK {
		t.Fatalf("undo dio %d: %s", recUndo.Code, recUndo.Body.String())
	}
	if _, err := os.Stat(filepath.Join(folder, "nota 1.txt")); err != nil {
		t.Fatalf("nota 1.txt no restaurado tras undo: %v", err)
	}

	// 2. Duplicates endpoint (read-only) + traversal block
	recDup := callJSON(http.MethodGet, "/explorer/tools/duplicates?root="+url.QueryEscape(folder), nil)
	if recDup.Code != http.StatusOK {
		t.Fatalf("duplicates dio %d: %s", recDup.Code, recDup.Body.String())
	}
	var dupRes struct {
		TotalGroups      int   `json:"totalGroups"`
		DuplicateFiles   int   `json:"duplicateFiles"`
		ReclaimableBytes int64 `json:"reclaimableBytes"`
	}
	if err := json.Unmarshal(recDup.Body.Bytes(), &dupRes); err != nil || dupRes.TotalGroups != 1 || dupRes.DuplicateFiles != 1 {
		t.Fatalf("respuesta duplicates inesperada: %s", recDup.Body.String())
	}
	recDupTrav := callJSON(http.MethodGet, "/explorer/tools/duplicates?root="+url.QueryEscape(folder)+"&dir=../fuera", nil)
	if recDupTrav.Code != http.StatusForbidden {
		t.Fatalf("duplicates con dir traversal debía dar 403, dio %d", recDupTrav.Code)
	}

	// 3. Tags & Favorites endpoints (guardado solo en <stateDir>/explorer-meta/tags.json)
	recTagAdd := callJSON(http.MethodPost, "/explorer/tags", map[string]any{
		"root":    folder,
		"relPath": "nota 1.txt",
		"action":  "add_tag",
		"tag":     "Importante",
	})
	if recTagAdd.Code != http.StatusOK {
		t.Fatalf("POST /explorer/tags add_tag dio %d: %s", recTagAdd.Code, recTagAdd.Body.String())
	}
	recFav := callJSON(http.MethodPost, "/explorer/tags", map[string]any{
		"root":    folder,
		"relPath": "nota 1.txt",
		"action":  "toggle_favorite",
	})
	if recFav.Code != http.StatusOK {
		t.Fatalf("POST /explorer/tags toggle_favorite dio %d: %s", recFav.Code, recFav.Body.String())
	}

	recTagsGet := callJSON(http.MethodGet, "/explorer/tags?root="+url.QueryEscape(folder)+"&favorites=1&path="+url.QueryEscape("nota 1.txt"), nil)
	if recTagsGet.Code != http.StatusOK {
		t.Fatalf("GET /explorer/tags dio %d: %s", recTagsGet.Code, recTagsGet.Body.String())
	}
	var tagsResp struct {
		FavoritesCount int `json:"favoritesCount"`
		Items          []struct {
			RelPath  string   `json:"relPath"`
			Tags     []string `json:"tags"`
			Favorite bool     `json:"favorite"`
		} `json:"items"`
		Item struct {
			Favorite bool     `json:"favorite"`
			Tags     []string `json:"tags"`
		} `json:"item"`
	}
	if err := json.Unmarshal(recTagsGet.Body.Bytes(), &tagsResp); err != nil {
		t.Fatalf("JSON tags inválido: %v", err)
	}
	if tagsResp.FavoritesCount != 1 || len(tagsResp.Items) != 1 || !tagsResp.Item.Favorite || len(tagsResp.Item.Tags) != 1 {
		t.Fatalf("respuesta GET /explorer/tags inesperada: %s", recTagsGet.Body.String())
	}

	// Confirmar que tags.json vive en <stateDir>/explorer-meta/tags.json y NO en folder.
	if _, err := os.Stat(filepath.Join(stateDir, "explorer-meta", "tags.json")); err != nil {
		t.Fatalf("tags.json no encontrado en stateDir: %v", err)
	}
	entries, _ := os.ReadDir(folder)
	for _, de := range entries {
		if strings.HasPrefix(de.Name(), ".") || de.Name() == "tags.json" {
			t.Fatalf("se creó archivo de metadatos dentro de carpeta de usuario: %s", de.Name())
		}
	}

	// Traversal en tags rechazado con 403.
	recTagTrav := callJSON(http.MethodPost, "/explorer/tags", map[string]any{
		"root":    folder,
		"relPath": "../../etc/passwd",
		"action":  "add_tag",
		"tag":     "x",
	})
	if recTagTrav.Code != http.StatusForbidden {
		t.Fatalf("POST /explorer/tags traversal debía dar 403, dio %d", recTagTrav.Code)
	}
}
