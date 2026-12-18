package provider

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"click2site/internal/release"
)

func makeTestReleaseStore(t *testing.T, files map[string]string) (*release.Store, string) {
	t.Helper()
	src := t.TempDir()
	for rel, content := range files {
		full := filepath.Join(src, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	store := &release.Store{Dir: filepath.Join(t.TempDir(), "releases")}
	return store, src
}

func TestPrepareForProviderRunsScannerAndAppliesR11(t *testing.T) {
	// 1. Carpeta con secreto debe ser bloqueada ANTES de cualquier subida (EX-3, R3).
	secretToken := "ghp_" + strings.Repeat("A1b2C3d4", 5)
	storeSecret, srcSecret := makeTestReleaseStore(t, map[string]string{
		"index.html": "<h1>ok</h1>",
		"leak.js":    "const k = '" + secretToken + "';",
	})
	mock := NewMockProvider("mock-valid-token-1234567890")
	_, err := PrepareForProvider(mock, storeSecret, srcSecret, "mi-sitio", "", release.Options{})
	if err == nil {
		t.Fatal("esperaba bloqueo del escáner de secretos antes de subir al proveedor")
	}

	// 2. Carpeta limpia produce resumen con R11 y aviso de cambio de proveedor (HE-5).
	store, src := makeTestReleaseStore(t, map[string]string{
		"index.html": "<h1>v1</h1>",
		"style.css":  "body{color:#111}",
	})
	sum, err := PrepareForProvider(mock, store, src, "mi-sitio", "vercel", release.Options{})
	if err != nil {
		t.Fatalf("PrepareForProvider: %v", err)
	}
	if sum.Provider != "mock" {
		t.Fatalf("provider=%q, esperaba mock", sum.Provider)
	}
	if !strings.Contains(sum.ThirdPartyNotice, "servidores externos") {
		t.Fatalf("falta aviso R11 en ThirdPartyNotice: %q", sum.ThirdPartyNotice)
	}
	if sum.SwitchWarning == "" {
		t.Fatal("esperaba SwitchWarning al cambiar de proveedor (HE-5)")
	}
	if !sum.RequiresConfirmation {
		t.Fatal("RequiresConfirmation debe ser true")
	}

	// 3. Modificar carpeta original después de Prepare no altera la release congelada subida (MS-1).
	if err := os.WriteFile(filepath.Join(src, "index.html"), []byte("<h1>MUTADO</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	res1, site, err := DeployPrepared(context.Background(), mock, store, "mock-valid-token-1234567890", sum.Release.ReleaseID, SiteRequest{Name: "mi-sitio"})
	if err != nil {
		t.Fatalf("DeployPrepared v1: %v", err)
	}
	if res1.URL == "" || res1.DeployID == "" {
		t.Fatalf("resultado incompleto: %+v", res1)
	}
	if got := string(mock.DeployedContent[mock.ActiveDeployID[site.ID]]["index.html"]); got != "<h1>v1</h1>" {
		t.Fatalf("se subió contenido distinto a la release congelada: %q", got)
	}

	// 4. Fallo de archivo rechazado a medias NO altera el sitio publicado en vivo.
	store2, src2 := makeTestReleaseStore(t, map[string]string{
		"index.html": "<h1>v2-mala</h1>",
		"bad.bin":    "xxx",
	})
	sum2, err := PrepareForProvider(mock, store2, src2, "mi-sitio", "", release.Options{})
	if err != nil {
		t.Fatal(err)
	}
	mock.FailOnFile = "bad.bin"
	_, _, err = DeployPrepared(context.Background(), mock, store2, "mock-valid-token-1234567890", sum2.Release.ReleaseID, SiteRequest{Name: "mi-sitio", SiteID: site.ID})
	if ErrorCode(err) != ErrCodeFileRejected {
		t.Fatalf("esperaba código %s, obtuve %v", ErrCodeFileRejected, err)
	}
	if got := string(mock.DeployedContent[mock.ActiveDeployID[site.ID]]["index.html"]); got != "<h1>v1</h1>" {
		t.Fatalf("el fallo parcial corrompió el sitio en vivo: %q", got)
	}

	// 5. Publicar v2 sana y hacer rollback remoto a v1.
	mock.FailOnFile = ""
	res2, _, err := DeployPrepared(context.Background(), mock, store2, "mock-valid-token-1234567890", sum2.Release.ReleaseID, SiteRequest{Name: "mi-sitio", SiteID: site.ID})
	if err != nil {
		t.Fatalf("DeployPrepared v2: %v", err)
	}
	if res2.URL != res1.URL {
		t.Fatalf("la URL cambió al actualizar: %q vs %q", res1.URL, res2.URL)
	}
	if got := string(mock.DeployedContent[mock.ActiveDeployID[site.ID]]["index.html"]); got != "<h1>v2-mala</h1>" {
		t.Fatalf("v2 no se activó: %q", got)
	}
	restored, err := mock.ActivateDeploy(context.Background(), "mock-valid-token-1234567890", *site, res1.DeployID)
	if err != nil {
		t.Fatalf("ActivateDeploy: %v", err)
	}
	if restored.DeployID != res1.DeployID {
		t.Fatalf("rollback devolvió %q, esperaba %q", restored.DeployID, res1.DeployID)
	}
	if got := string(mock.DeployedContent[mock.ActiveDeployID[site.ID]]["index.html"]); got != "<h1>v1</h1>" {
		t.Fatalf("rollback no restauró v1: %q", got)
	}
}

func TestNetlifySimulatedAPI(t *testing.T) {
	var mu sync.Mutex
	validToken := "nfp_1234567890abcdefghijklmnop"
	liveDeploy := ""
	deployFiles := map[string]map[string][]byte{}
	deploySeq := 0
	rateLimitNext := false
	rejectPath := ""

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+validToken {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"invalid token"}`))
			return
		}
		if rateLimitNext {
			rateLimitNext = false
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"message":"rate limit exceeded"}`))
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "usr-1", "full_name": "Ana", "email": "ana@example.com"})
		case r.Method == http.MethodGet && r.URL.Path == "/sites":
			_ = json.NewEncoder(w).Encode([]any{})
		case r.Method == http.MethodGet && r.URL.Path == "/sites/site-1":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "site-1", "name": "mi-web", "ssl_url": "https://mi-web.netlify.app"})
		case r.Method == http.MethodPost && r.URL.Path == "/sites":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "site-1", "name": "mi-web", "ssl_url": "https://mi-web.netlify.app"})
		case r.Method == http.MethodPost && r.URL.Path == "/sites/site-1/deploys":
			var body struct {
				Files map[string]string `json:"files"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			deploySeq++
			id := "dep-" + string(rune('0'+deploySeq))
			req := make([]string, 0, len(body.Files))
			for _, sha := range body.Files {
				req = append(req, sha)
			}
			deployFiles[id] = map[string][]byte{}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":       id,
				"state":    "uploading",
				"required": req,
				"ssl_url":  "https://mi-web.netlify.app",
			})
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/deploys/"):
			rest := strings.TrimPrefix(r.URL.Path, "/deploys/")
			parts := strings.SplitN(rest, "/files/", 2)
			depID, rel := parts[0], parts[1]
			if rejectPath != "" && rel == rejectPath {
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = w.Write([]byte(`{"message":"rejected file"}`))
				return
			}
			raw, _ := io.ReadAll(r.Body)
			deployFiles[depID][rel] = raw
			// Solo activa cuando se subió index.html (simula deploy atómico).
			if rel == "index.html" && rejectPath == "" {
				liveDeploy = depID
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodGet && r.URL.Path == "/sites/site-1/deploys":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"id": liveDeploy, "created_at": "2026-12-12T10:00:00Z", "state": "ready", "ssl_url": "https://mi-web.netlify.app"},
				{"id": "dep-1", "created_at": "2026-12-12T09:00:00Z", "state": "ready", "ssl_url": "https://mi-web.netlify.app"},
			})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/restore"):
			parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
			targetID := parts[3]
			liveDeploy = targetID
			_ = json.NewEncoder(w).Encode(map[string]any{"id": targetID, "ssl_url": "https://mi-web.netlify.app"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	nl := NewNetlify(srv.URL)
	ctx := context.Background()

	// Auth inválida -> código estable.
	if _, err := nl.ValidateCredential(ctx, "nfp_invalid_token_1234567890"); ErrorCode(err) != ErrCodeAuthInvalid {
		t.Fatalf("esperaba %s, obtuve %v", ErrCodeAuthInvalid, err)
	}
	cred, err := nl.ValidateCredential(ctx, validToken)
	if err != nil || !cred.Verified || cred.AccountName != "Ana" {
		t.Fatalf("ValidateCredential: %+v err=%v", cred, err)
	}

	// Deploy v1 exitoso.
	store, src := makeTestReleaseStore(t, map[string]string{
		"index.html": "<h1>Netlify v1</h1>",
		"app.js":     "console.log(1)",
	})
	sum, err := PrepareForProvider(nl, store, src, "mi-web", "", release.Options{})
	if err != nil {
		t.Fatal(err)
	}
	res1, site, err := DeployPrepared(ctx, nl, store, validToken, sum.Release.ReleaseID, SiteRequest{Name: "mi-web"})
	if err != nil {
		t.Fatalf("DeployPrepared v1: %v", err)
	}
	if res1.URL != "https://mi-web.netlify.app" || res1.UploadedFiles != 2 {
		t.Fatalf("resultado inesperado: %+v", res1)
	}

	// Rate limit 429 -> código estable.
	mu.Lock()
	rateLimitNext = true
	mu.Unlock()
	if _, err := nl.ListDeploys(ctx, validToken, *site); ErrorCode(err) != ErrCodeRateLimited {
		t.Fatalf("esperaba %s, obtuve %v", ErrCodeRateLimited, err)
	}

	// Archivo rechazado a medias NO cambia liveDeploy.
	store2, src2 := makeTestReleaseStore(t, map[string]string{
		"index.html": "<h1>v2</h1>",
		"bad.dat":    "nope",
	})
	sum2, err := PrepareForProvider(nl, store2, src2, "mi-web", "", release.Options{})
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	rejectPath = "bad.dat"
	mu.Unlock()
	_, _, err = DeployPrepared(ctx, nl, store2, validToken, sum2.Release.ReleaseID, SiteRequest{Name: "mi-web", SiteID: site.ID})
	if ErrorCode(err) != ErrCodeFileRejected {
		t.Fatalf("esperaba %s, obtuve %v", ErrCodeFileRejected, err)
	}
	mu.Lock()
	if liveDeploy != "dep-1" {
		t.Fatalf("liveDeploy cambió pese a archivo rechazado: %q", liveDeploy)
	}
	rejectPath = ""
	mu.Unlock()

	// Restore/rollback.
	restored, err := nl.ActivateDeploy(ctx, validToken, *site, "dep-1")
	if err != nil || restored.DeployID != "dep-1" || restored.URL != "https://mi-web.netlify.app" {
		t.Fatalf("ActivateDeploy: %+v err=%v", restored, err)
	}
}

func TestVercelSimulatedAPIAndFrameworkDisabled(t *testing.T) {
	validToken := "vcp_1234567890abcdefghijklmnop"
	var gotProjectFramework any = "NOT_SET"
	var gotDeployFramework any = "NOT_SET"
	uploadedDigests := map[string]int{}
	rejectDigestOnce := false

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+validToken {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"unauthorized"}}`))
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v2/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"user": map[string]any{"id": "u1", "username": "dev", "email": "dev@example.com"}})
		case r.Method == http.MethodGet && r.URL.Path == "/v9/projects/mi-app":
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodPost && r.URL.Path == "/v10/projects":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			gotProjectFramework = body["framework"]
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "prj_123", "name": body["name"]})
		case r.Method == http.MethodPost && r.URL.Path == "/v2/files":
			if rejectDigestOnce {
				rejectDigestOnce = false
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = w.Write([]byte(`{"error":{"message":"file rejected"}}`))
				return
			}
			dg := r.Header.Get("x-vercel-digest")
			if len(dg) != 40 {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			uploadedDigests[dg]++
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v13/deployments":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if ps, ok := body["projectSettings"].(map[string]any); ok {
				gotDeployFramework = ps["framework"]
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":    "dpl_1",
				"url":   "mi-app-abc.vercel.app",
				"alias": []string{"mi-app.vercel.app"},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v9/projects/prj_123/rollback/dpl_1":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	vc := NewVercel(srv.URL)
	ctx := context.Background()

	// Guía verificada: Hobby no comercial + token acotable a Team.
	g := vc.Guide()
	if !g.CanScopeToTeam {
		t.Fatal("Vercel Guide debe declarar CanScopeToTeam=true")
	}
	if !strings.Contains(strings.ToLower(g.FreeTierNotice), "no comercial") {
		t.Fatalf("FreeTierNotice debe advertir uso no comercial del plan Hobby: %q", g.FreeTierNotice)
	}

	// Nombre inválido rechazado antes de llamar API.
	if _, err := vc.EnsureSite(ctx, validToken, SiteRequest{Name: "Mal Nombre!"}); ErrorCode(err) != ErrCodeInvalidName {
		t.Fatalf("esperaba %s, obtuve %v", ErrCodeInvalidName, err)
	}

	store, src := makeTestReleaseStore(t, map[string]string{
		"index.html":   "<h1>Vercel</h1>",
		"package.json": `{"name":"looks-like-project"}`, // sin framework:null fallaría en Vercel
	})
	sum, err := PrepareForProvider(vc, store, src, "mi-app", "", release.Options{})
	if err != nil {
		t.Fatal(err)
	}
	res, site, err := DeployPrepared(ctx, vc, store, validToken, sum.Release.ReleaseID, SiteRequest{Name: "mi-app"})
	if err != nil {
		t.Fatalf("DeployPrepared vercel: %v", err)
	}
	if gotProjectFramework != nil || gotDeployFramework != nil {
		t.Fatalf("framework detection NO se desactivó (project=%v deploy=%v)", gotProjectFramework, gotDeployFramework)
	}
	if res.URL != "https://mi-app.vercel.app" || len(uploadedDigests) != 2 {
		t.Fatalf("resultado vercel inesperado: %+v digests=%d", res, len(uploadedDigests))
	}

	// Rollback.
	if _, err := vc.ActivateDeploy(ctx, validToken, *site, "dpl_1"); err != nil {
		t.Fatalf("ActivateDeploy vercel: %v", err)
	}
}

func TestVercelAutoTeamPollingRealAliasAnd402(t *testing.T) {
	validToken := "vcp_team_scoped_1234567890abcdef"
	var mu sync.Mutex
	pollCalls := 0
	failDeploy := false
	return402 := false

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+validToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v2/teams":
			_ = json.NewEncoder(w).Encode(map[string]any{"teams": []map[string]any{{"id": "team_hobby_1"}}})
		case r.Method == http.MethodGet && r.URL.Path == "/v9/projects/mi-sitio":
			if r.URL.Query().Get("teamId") != "team_hobby_1" {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"error":{"message":"not_authorized"}}`))
				return
			}
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodPost && r.URL.Path == "/v10/projects":
			if r.URL.Query().Get("teamId") != "team_hobby_1" {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"error":{"message":"not_authorized"}}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "prj_t1", "name": "mi-sitio"})
		case r.Method == http.MethodPost && r.URL.Path == "/v2/files":
			if r.URL.Query().Get("teamId") != "team_hobby_1" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v13/deployments":
			if r.URL.Query().Get("teamId") != "team_hobby_1" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			if return402 {
				return402 = false
				w.WriteHeader(http.StatusPaymentRequired)
				_, _ = w.Write([]byte(`{"error":{"message":"api-deployments-free-per-day"}}`))
				return
			}
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			ps, _ := body["projectSettings"].(map[string]any)
			if ps == nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			for _, k := range []string{"framework", "buildCommand", "outputDirectory", "installCommand"} {
				if _, ok := ps[k]; !ok {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
			}
			// Inicialmente QUEUED y sin alias (comportamiento real de Vercel).
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":         "dpl_async_1",
				"url":        "mi-sitio-preview123.vercel.app",
				"readyState": "QUEUED",
				"alias":      []string{},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v13/deployments/dpl_async_1":
			pollCalls++
			if failDeploy {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"id":           "dpl_async_1",
					"readyState":   "ERROR",
					"errorMessage": "build failed in test",
				})
				return
			}
			if pollCalls < 2 {
				_ = json.NewEncoder(w).Encode(map[string]any{"id": "dpl_async_1", "readyState": "BUILDING"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":         "dpl_async_1",
				"url":        "mi-sitio-preview123.vercel.app",
				"readyState": "READY",
				"alias":      []string{"mi-sitio-real-team.vercel.app"},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	vc := NewVercel(srv.URL)
	vc.PollInterval = 5 * time.Millisecond
	ctx := context.Background()

	store, src := makeTestReleaseStore(t, map[string]string{"index.html": "<h1>ok</h1>", "a.css": "body{}"})
	sum, err := PrepareForProvider(vc, store, src, "mi-sitio", "", release.Options{})
	if err != nil {
		t.Fatal(err)
	}
	res, site, err := DeployPrepared(ctx, vc, store, validToken, sum.Release.ReleaseID, SiteRequest{Name: "mi-sitio"})
	if err != nil {
		t.Fatalf("DeployPrepared con Team autodetectado falló: %v", err)
	}
	if site.TeamID != "team_hobby_1" {
		t.Fatalf("esperaba teamId autodetectado team_hobby_1, obtuve %q", site.TeamID)
	}
	if res.URL != "https://mi-sitio-real-team.vercel.app" {
		t.Fatalf("debió devolver el alias real tras polling READY, obtuve %q", res.URL)
	}

	// Si Vercel termina en ERROR, Deploy debe devolver error y no reportar éxito.
	mu.Lock()
	pollCalls = 0
	failDeploy = true
	mu.Unlock()
	store2, src2 := makeTestReleaseStore(t, map[string]string{"index.html": "<h1>bad</h1>"})
	sum2, err := PrepareForProvider(vc, store2, src2, "mi-sitio", "", release.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := DeployPrepared(ctx, vc, store2, validToken, sum2.Release.ReleaseID, SiteRequest{Name: "mi-sitio", TeamID: site.TeamID}); err == nil || !strings.Contains(err.Error(), "build failed") {
		t.Fatalf("esperaba error explícito cuando Vercel devuelve ERROR, obtuve: %v", err)
	}

	// HTTP 402 (tope diario Hobby) debe mapearse a ErrCodeRateLimited.
	mu.Lock()
	failDeploy = false
	return402 = true
	mu.Unlock()
	if _, _, err := DeployPrepared(ctx, vc, store2, validToken, sum2.Release.ReleaseID, SiteRequest{Name: "mi-sitio", TeamID: site.TeamID}); ErrorCode(err) != ErrCodeRateLimited {
		t.Fatalf("esperaba %s para HTTP 402, obtuve: %v", ErrCodeRateLimited, err)
	}
}

func TestNetlifySiteNameConflict422AndDeployPolling(t *testing.T) {
	validToken := "nfp_1234567890abcdefghijklmnop"
	var polls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sites":
			_ = json.NewEncoder(w).Encode([]any{})
		case r.Method == http.MethodPost && r.URL.Path == "/sites":
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"errors":{"subdomain":["must be unique"]}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/sites/s1/deploys":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "d1", "state": "uploading", "required": []string{}, "ssl_url": "https://ok.netlify.app"})
		case r.Method == http.MethodGet && r.URL.Path == "/deploys/d1":
			polls++
			st := "processing"
			if polls >= 2 {
				st = "ready"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "d1", "state": st, "ssl_url": "https://ok.netlify.app"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	nl := NewNetlify(srv.URL)
	nl.PollInterval = 5 * time.Millisecond
	ctx := context.Background()

	// Colisión de nombre 422 -> ErrCodeSiteConflict (no ErrCodeFileRejected).
	if _, err := nl.EnsureSite(ctx, validToken, SiteRequest{Name: "portfolio"}); ErrorCode(err) != ErrCodeSiteConflict {
		t.Fatalf("esperaba %s para colisión de nombre Netlify, obtuve: %v", ErrCodeSiteConflict, err)
	}
	// Deploy espera hasta state == ready.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<h1>ok</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := nl.Deploy(ctx, validToken, SiteInfo{ID: "s1", Name: "ok", URL: "https://ok.netlify.app"}, dir, []release.FileEntry{{Path: "index.html"}})
	if err != nil || polls < 2 || res.URL != "https://ok.netlify.app" {
		t.Fatalf("esperaba polling hasta ready (polls=%d): res=%+v err=%v", polls, res, err)
	}
}

func TestCloudflareWorkersSimulatedAPIAndGlobalKeyRejection(t *testing.T) {
	cf := NewCloudflareWorkers("")

	// HE-4: Global API Key (37 hex chars) DEBE rechazarse localmente con aviso explícito.
	globalKey := strings.Repeat("a", 37)
	err := cf.ValidateTokenFormat(globalKey)
	if ErrorCode(err) != ErrCodeInvalidToken || !strings.Contains(err.Error(), "Global API Key") {
		t.Fatalf("esperaba rechazo explícito de Global API Key, obtuve: %v", err)
	}

	validToken := "cf_tok_scoped_workers_1234567890abcdef"
	var sawSession, sawUpload, sawScriptPut, sawSubdomainEnable, sawRollback bool
	var putMeta map[string]any
	var putPartNames []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/user/tokens/verify":
			if r.Header.Get("Authorization") != "Bearer "+validToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]any{"status": "active"}})
		case r.Method == http.MethodGet && r.URL.Path == "/accounts":
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": []map[string]any{{"id": "acc-1", "name": "Mi Cuenta"}}})
		case r.Method == http.MethodGet && r.URL.Path == "/accounts/acc-1/workers/subdomain":
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]any{"subdomain": "uziel"}})
		case r.Method == http.MethodPost && r.URL.Path == "/accounts/acc-1/workers/scripts/mi-worker/assets-upload-session":
			sawSession = true
			var body struct {
				Manifest map[string]struct {
					Hash string `json:"hash"`
					Size int64  `json:"size"`
				} `json:"manifest"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			bucket := []string{}
			for _, m := range body.Manifest {
				bucket = append(bucket, m.Hash)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"result":  map[string]any{"jwt": "session-jwt-1", "buckets": [][]string{bucket}},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/accounts/acc-1/workers/assets/upload":
			if r.Header.Get("Authorization") != "Bearer session-jwt-1" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			sawUpload = true
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]any{"jwt": "completion-jwt-final"}})
		case r.Method == http.MethodPut && r.URL.Path == "/accounts/acc-1/workers/scripts/mi-worker":
			if r.Header.Get("Authorization") != "Bearer "+validToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			sawScriptPut = true
			if mr, err := r.MultipartReader(); err == nil {
				for {
					p, perr := mr.NextPart()
					if perr != nil {
						break
					}
					putPartNames = append(putPartNames, p.FormName())
					raw, _ := io.ReadAll(p)
					if p.FormName() == "metadata" {
						_ = json.Unmarshal(raw, &putMeta)
					}
				}
			}
			// Cloudflare devuelve el nombre del script en PUT; el version_id real sale de /versions.
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]any{"id": "mi-worker"}})
		case r.Method == http.MethodPost && r.URL.Path == "/accounts/acc-1/workers/scripts/mi-worker/subdomain":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if enabled, _ := body["enabled"].(bool); !enabled {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			sawSubdomainEnable = true
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]any{"enabled": true}})
		case r.Method == http.MethodGet && r.URL.Path == "/accounts/acc-1/workers/scripts/mi-worker/versions":
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]any{"items": []map[string]any{
				{"id": "ver-2", "created_on": "2026-12-12T11:00:00Z"},
				{"id": "ver-1", "created_on": "2026-12-12T10:00:00Z"},
			}}})
		case r.Method == http.MethodPost && r.URL.Path == "/accounts/acc-1/workers/scripts/mi-worker/deployments":
			sawRollback = true
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cf = NewCloudflareWorkers(srv.URL)
	ctx := context.Background()
	store, src := makeTestReleaseStore(t, map[string]string{
		"index.html": "<h1>CF Workers Static Assets</h1>",
		"empty.txt":  "",
		"empty.css":  "",
	})
	sum, err := PrepareForProvider(cf, store, src, "mi-worker", "", release.Options{})
	if err != nil {
		t.Fatal(err)
	}
	res, site, err := DeployPrepared(ctx, cf, store, validToken, sum.Release.ReleaseID, SiteRequest{Name: "mi-worker"})
	if err != nil {
		t.Fatalf("DeployPrepared cf: %v", err)
	}
	if !sawSession || !sawUpload || !sawScriptPut || !sawSubdomainEnable {
		t.Fatalf("faltó algún paso del flujo de Workers Static Assets: session=%v upload=%v put=%v subdomain=%v",
			sawSession, sawUpload, sawScriptPut, sawSubdomainEnable)
	}
	if _, hasMain := putMeta["main_module"]; hasMain {
		t.Fatalf("Worker estático puro no debe subir main_module/worker.mjs: %+v", putMeta)
	}
	if len(putPartNames) != 1 || putPartNames[0] != "metadata" {
		t.Fatalf("esperaba solo parte metadata (assets-only), obtuve: %v", putPartNames)
	}
	if res.UploadedFiles != 3 {
		t.Fatalf("archivos idénticos con distinta extensión no deben colisionar en hash: uploaded=%d", res.UploadedFiles)
	}
	if res.DeployID != "ver-2" {
		t.Fatalf("esperaba version_id resuelto desde /versions (ver-2), obtuve %q", res.DeployID)
	}
	if res.URL != "https://mi-worker.uziel.workers.dev" {
		t.Fatalf("URL inesperada: %q", res.URL)
	}
	if _, err := cf.ActivateDeploy(ctx, validToken, *site, "ver-1"); err != nil || !sawRollback {
		t.Fatalf("rollback falló: %v", err)
	}
}

func TestCloudflareWorkersAccountTokenMissingSubdomainAnd25MiBLimit(t *testing.T) {
	acctToken := "cf_acct_token_1234567890abcdef"
	subExists := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/user/tokens/verify":
			// Los Account API Tokens devuelven 401 en /user/tokens/verify.
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":1000,"message":"Invalid access token"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/accounts":
			if r.Header.Get("Authorization") != "Bearer "+acctToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": []map[string]any{{"id": "acc-acct", "name": "Cuenta Empresa"}}})
		case r.Method == http.MethodGet && r.URL.Path == "/accounts/acc-acct/workers/subdomain":
			if !subExists {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":10007,"message":"workers.api.error.subdomain_not_found"}]}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]any{"subdomain": "miempresa"}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cf := NewCloudflareWorkers(srv.URL)
	ctx := context.Background()

	// Account API Token debe validarse vía /accounts aunque /user/tokens/verify dé 401.
	cred, err := cf.ValidateCredential(ctx, acctToken)
	if err != nil || !cred.Verified || cred.AccountID != "acc-acct" {
		t.Fatalf("Account API Token debió validarse: cred=%+v err=%v", cred, err)
	}

	// Sin subdominio workers.dev configurado debe devolver error claro (jamás inventar <name>.workers.dev).
	if _, err := cf.EnsureSite(ctx, acctToken, SiteRequest{Name: "mi-web"}); ErrorCode(err) != ErrCodeNotFound || !strings.Contains(err.Error(), "workers.dev") {
		t.Fatalf("esperaba error claro por falta de subdominio workers.dev, obtuve: %v", err)
	}

	// Con subdominio activo debe rechazar archivos > 25 MiB antes de subir nada.
	subExists = true
	site, err := cf.EnsureSite(ctx, acctToken, SiteRequest{Name: "mi-web"})
	if err != nil || site.URL != "https://mi-web.miempresa.workers.dev" {
		t.Fatalf("EnsureSite: %+v err=%v", site, err)
	}
	dir := t.TempDir()
	bigPath := filepath.Join(dir, "video.bin")
	f, err := os.Create(bigPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(cfMaxAssetSizeBytes + 1); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
	_, err = cf.Deploy(ctx, acctToken, *site, dir, []release.FileEntry{{Path: "video.bin", Size: cfMaxAssetSizeBytes + 1}})
	if ErrorCode(err) != ErrCodeFileRejected || !strings.Contains(err.Error(), "25 MiB") {
		t.Fatalf("esperaba rechazo por tope de 25 MiB, obtuve: %v", err)
	}
}

func TestOAuthPKCELoopbackFlowAndShutdown(t *testing.T) {
	var receivedVerifier string
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		receivedVerifier = r.FormValue("code_verifier")
		if r.FormValue("code") != "auth-code-xyz" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "oauth_tok_12345678901234567890"})
	}))
	defer tokenSrv.Close()

	// 1. Verificar rechazo de state inválido.
	badSess, err := StartOAuthPKCE(OAuthConfig{
		Provider:     "netlify",
		ClientID:     "cid-1",
		AuthorizeURL: "https://example.test/authorize",
		TokenURL:     tokenSrv.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(badSess.RedirectURI, "http://127.0.0.1:") {
		t.Fatalf("RedirectURI viola R1 (debe ser 127.0.0.1): %q", badSess.RedirectURI)
	}
	go func() {
		resp, err := http.Get(badSess.RedirectURI + "?code=abc&state=wrong-state")
		if err == nil {
			resp.Body.Close()
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := badSess.WaitAndExchange(ctx); ErrorCode(err) != ErrCodeAuthInvalid {
		t.Fatalf("esperaba rechazo por state inválido, obtuve: %v", err)
	}

	// 2. Flujo exitoso con PKCE S256 y apagado automático del servidor 127.0.0.1.
	sess, err := StartOAuthPKCE(OAuthConfig{
		Provider:     "netlify",
		ClientID:     "cid-1",
		AuthorizeURL: "https://example.test/authorize",
		TokenURL:     tokenSrv.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	parsedAuth, err := url.Parse(sess.AuthorizeURL)
	if err != nil {
		t.Fatal(err)
	}
	gotChallenge := parsedAuth.Query().Get("code_challenge")
	expectedHash := sha256.Sum256([]byte(sess.CodeVerifier))
	expectedChallenge := base64.RawURLEncoding.EncodeToString(expectedHash[:])
	if gotChallenge != expectedChallenge {
		t.Fatalf("code_challenge S256 no coincide")
	}

	go func() {
		resp, err := http.Get(sess.RedirectURI + "?code=auth-code-xyz&state=" + url.QueryEscape(sess.State))
		if err == nil {
			resp.Body.Close()
		}
	}()

	tok, err := sess.WaitAndExchange(ctx)
	if err != nil {
		t.Fatalf("WaitAndExchange: %v", err)
	}
	if tok != "oauth_tok_12345678901234567890" {
		t.Fatalf("token inesperado: %q", tok)
	}
	if receivedVerifier != sess.CodeVerifier {
		t.Fatalf("code_verifier no se envió correctamente al endpoint de token")
	}
	// Confirmar que el servidor loopback se apagó inmediatamente al terminar (HE-6).
	if _, err := http.Get(sess.RedirectURI); err == nil {
		t.Fatal("el servidor 127.0.0.1 de OAuth quedó encendido después de terminar")
	}
}

func TestCapabilitiesMatrixAndPasswordBlockingPV3(t *testing.T) {
	caps := AllCapabilities()
	if len(caps) < 7 {
		t.Fatalf("faltan modos en la matriz PV-3: %d", len(caps))
	}
	for _, allowed := range []string{"quick", "named", "ssh", "vps"} {
		if err := CheckPasswordSupport(allowed); err != nil {
			t.Fatalf("modo %q debería soportar contraseña básica: %v", allowed, err)
		}
	}
	for _, blocked := range []string{"netlify", "vercel", "cloudflare-workers", "cloudflare-pages", "github-pages"} {
		err := CheckPasswordSupport(blocked)
		if err == nil {
			t.Fatalf("modo %q NO soporta contraseña en plan gratuito y debía bloquearse (PV-3)", blocked)
		}
		if ErrorCode(err) != ErrCodeUnsupported {
			t.Fatalf("código inesperado para %q: %v", blocked, err)
		}
	}
}

func TestCloudflareTokenTemplateURLAndMultiProviderOAuth(t *testing.T) {
	// 1. Verificar API Token Template URL oficial de Cloudflare Workers.
	cf := NewCloudflareWorkers("")
	g := cf.Guide()
	if !g.TokenURLPrefilled {
		t.Fatal("CloudflareWorkers Guide debe marcar TokenURLPrefilled=true")
	}
	parsed, err := url.Parse(g.TokenURL)
	if err != nil {
		t.Fatalf("Template URL inválida: %v", err)
	}
	if parsed.Scheme != "https" || parsed.Host != "dash.cloudflare.com" || parsed.Path != "/profile/api-tokens" {
		t.Fatalf("endpoint inesperado en Template URL: %s", g.TokenURL)
	}
	q := parsed.Query()
	if q.Get("accountId") != "*" || q.Get("zoneId") != "all" || q.Get("name") != "Click2Site-Workers" {
		t.Fatalf("parámetros de alcance/nombre inesperados: %v", q)
	}
	var perms []map[string]string
	if err := json.Unmarshal([]byte(q.Get("permissionGroupKeys")), &perms); err != nil {
		t.Fatalf("permissionGroupKeys JSON inválido: %v", err)
	}
	if len(perms) != 2 || perms[0]["key"] != "workers_scripts" || perms[0]["type"] != "edit" || perms[1]["key"] != "account_settings" || perms[1]["type"] != "read" {
		t.Fatalf("permissionGroupKeys inesperados: %+v", perms)
	}

	// 2. Verificar resolución de Client ID por variable de entorno y endpoints OAuth PKCE para los 3 proveedores.
	t.Setenv("CLICK2SITE_OAUTH_CLIENT_ID_CLOUDFLARE", "cf-pub-client-123")
	if !HasBuiltInOAuthClient("cloudflare-workers") {
		t.Fatal("HasBuiltInOAuthClient debía ser true con CLICK2SITE_OAUTH_CLIENT_ID_CLOUDFLARE")
	}
	cfOAuth, err := OAuthConfigFor("cloudflare-workers", "")
	if err != nil {
		t.Fatalf("OAuthConfigFor cloudflare-workers: %v", err)
	}
	if cfOAuth.ClientID != "cf-pub-client-123" || cfOAuth.AuthorizeURL != "https://dash.cloudflare.com/oauth2/auth" || cfOAuth.TokenURL != "https://dash.cloudflare.com/oauth2/token" {
		t.Fatalf("CloudflareOAuthConfig inesperado: %+v", cfOAuth)
	}
	if !strings.Contains(cfOAuth.Scopes, "workers-platform.write") {
		t.Fatalf("faltan scopes de Workers en CloudflareOAuthConfig: %q", cfOAuth.Scopes)
	}

	vcOAuth, err := OAuthConfigFor("vercel", "vc-pub-client-456")
	if err != nil {
		t.Fatalf("OAuthConfigFor vercel: %v", err)
	}
	if vcOAuth.AuthorizeURL != "https://vercel.com/oauth/authorize" || vcOAuth.TokenURL != "https://api.vercel.com/login/oauth/token" {
		t.Fatalf("VercelOAuthConfig inesperado: %+v", vcOAuth)
	}

	// 3. Verificar puerto loopback fijo (CallbackPorts) + refresh_token en WaitAndExchangeFull.
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token":  "cf_oauth_access_1234567890",
			"refresh_token": "cf_oauth_refresh_9876543210",
			"expires_in":    3600,
		})
	}))
	defer tokenSrv.Close()

	sess, err := StartOAuthPKCE(OAuthConfig{
		Provider:      "cloudflare-workers",
		ClientID:      "cf-pub-client-123",
		AuthorizeURL:  "https://dash.cloudflare.com/oauth2/auth",
		TokenURL:      tokenSrv.URL,
		Scopes:        "workers-platform.write",
		CallbackPorts: []int{48739},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(sess.RedirectURI, "http://127.0.0.1:") || !strings.HasSuffix(sess.RedirectURI, "/callback") {
		t.Fatalf("RedirectURI inesperado: %q", sess.RedirectURI)
	}
	go func() {
		resp, err := http.Get(sess.RedirectURI + "?code=ok-code&state=" + url.QueryEscape(sess.State))
		if err == nil {
			resp.Body.Close()
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	full, err := sess.WaitAndExchangeFull(ctx)
	if err != nil {
		t.Fatalf("WaitAndExchangeFull: %v", err)
	}
	if full.AccessToken != "cf_oauth_access_1234567890" || full.RefreshToken != "cf_oauth_refresh_9876543210" {
		t.Fatalf("tokens OAuth inesperados: %+v", full)
	}
}

func TestGitHubPagesSimulatedAPIWithoutGitBinary(t *testing.T) {
	validToken := "ghp_1234567890abcdefghijklmnop123456"
	var mu sync.Mutex
	repoCreated := false
	blobCount := 0
	sawTree := false
	sawCommit := false
	sawRef := false
	sawPages := false
	sawRollback := false
	hasNoJekyll := false

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+validToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"login": "uziel", "name": "Uziel"})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/uziel/mi-portfolio":
			if !repoCreated {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"name": "mi-portfolio", "full_name": "uziel/mi-portfolio"})
		case r.Method == http.MethodPost && r.URL.Path == "/user/repos":
			repoCreated = true
			_ = json.NewEncoder(w).Encode(map[string]any{"name": "mi-portfolio", "full_name": "uziel/mi-portfolio"})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/uziel/mi-portfolio/git/ref/heads/gh-pages":
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodPost && r.URL.Path == "/repos/uziel/mi-portfolio/git/blobs":
			blobCount++
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "blob-sha-" + string(rune('0'+blobCount))})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/uziel/mi-portfolio/git/trees":
			var body struct {
				Tree []struct {
					Path string `json:"path"`
				} `json:"tree"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			for _, e := range body.Tree {
				if e.Path == ".nojekyll" {
					hasNoJekyll = true
				}
			}
			sawTree = true
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "tree-sha-1"})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/uziel/mi-portfolio/git/commits":
			sawCommit = true
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "commit-sha-1"})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/uziel/mi-portfolio/git/refs":
			sawRef = true
			_ = json.NewEncoder(w).Encode(map[string]any{"ref": "refs/heads/gh-pages"})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/uziel/mi-portfolio/pages":
			sawPages = true
			_ = json.NewEncoder(w).Encode(map[string]any{"html_url": "https://uziel.github.io/mi-portfolio/"})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/uziel/mi-portfolio/commits":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"sha": "commit-sha-2", "commit": map[string]any{"author": map[string]any{"date": "2026-12-18T10:00:00Z"}}},
				{"sha": "commit-sha-1", "commit": map[string]any{"author": map[string]any{"date": "2026-12-18T09:00:00Z"}}},
			})
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/uziel/mi-portfolio/git/refs/heads/gh-pages":
			sawRollback = true
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]any{"sha": "commit-sha-1"}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	gh := NewGitHubPages(srv.URL)
	ctx := context.Background()
	cred, err := gh.ValidateCredential(ctx, validToken)
	if err != nil || !cred.Verified || cred.AccountID != "uziel" {
		t.Fatalf("ValidateCredential github-pages: %+v err=%v", cred, err)
	}

	store, src := makeTestReleaseStore(t, map[string]string{
		"index.html": "<h1>GitHub Pages</h1>",
		"app.js":     "console.log('ok')",
	})
	sum, err := PrepareForProvider(gh, store, src, "mi-portfolio", "", release.Options{})
	if err != nil {
		t.Fatal(err)
	}
	res, site, err := DeployPrepared(ctx, gh, store, validToken, sum.Release.ReleaseID, SiteRequest{Name: "mi-portfolio"})
	if err != nil {
		t.Fatalf("DeployPrepared github-pages: %v", err)
	}
	if !repoCreated || !sawTree || !sawCommit || !sawRef || !sawPages || !hasNoJekyll {
		t.Fatalf("faltó paso GitHub Pages: repo=%v tree=%v commit=%v ref=%v pages=%v nojekyll=%v",
			repoCreated, sawTree, sawCommit, sawRef, sawPages, hasNoJekyll)
	}
	if res.URL != "https://uziel.github.io/mi-portfolio/" || res.DeployID != "commit-sha-1" {
		t.Fatalf("resultado inesperado: %+v", res)
	}
	deploys, err := gh.ListDeploys(ctx, validToken, *site)
	if err != nil || len(deploys) != 2 {
		t.Fatalf("ListDeploys: %+v err=%v", deploys, err)
	}
	if _, err := gh.ActivateDeploy(ctx, validToken, *site, "commit-sha-1"); err != nil || !sawRollback {
		t.Fatalf("rollback github-pages falló: %v", err)
	}
}
