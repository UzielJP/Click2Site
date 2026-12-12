package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHashAndVerifyPassword(t *testing.T) {
	h, err := HashPassword("secreto-demo-2026")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if strings.Contains(h, "secreto-demo-2026") {
		t.Fatal("el hash no puede contener la contraseña en texto plano")
	}
	if !VerifyPassword("secreto-demo-2026", h) {
		t.Fatal("VerifyPassword falló con la contraseña correcta")
	}
	if VerifyPassword("otra-clave", h) {
		t.Fatal("VerifyPassword aceptó una contraseña incorrecta")
	}
}

func TestBasicPasswordGateCookieRateLimitAndHotSwap(t *testing.T) {
	dir1 := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir1, "index.html"), []byte("<h1>SECRETO V1</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir2, "index.html"), []byte("<h1>SECRETO V2</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}

	hash, err := HashPassword("clave-privada-123")
	if err != nil {
		t.Fatal(err)
	}
	srv, err := New(Options{
		Root:            dir1,
		Addr:            "127.0.0.1:0",
		PasswordHash:    hash,
		AuthMaxAttempts: 3,
		AuthWindow:      time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()

	// 1. Sin credencial -> 401 con rótulo «Protección básica» y sin filtrar contenido.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:41001"
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("esperaba 401, obtuve %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "SECRETO V1") {
		t.Fatal("filtró contenido protegido antes de autenticar")
	}
	if !strings.Contains(body, "Protección básica") || !strings.Contains(body, "reenviarla") {
		t.Fatalf("la pantalla de acceso debe mencionar 'Protección básica' y aviso de reenvío: %s", body)
	}

	// 2. Contraseña en URL -> rechazada explícitamente (R4).
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/?password=clave-privada-123", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("esperaba 400 al pasar contraseña por URL, obtuve %d", rec.Code)
	}

	// 3. Límite de intentos -> 3 fallos desde IP atacante disparan 429.
	for i := 0; i < 3; i++ {
		form := url.Values{"password": {"mal"}, "next": {"/"}}
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodPost, authLoginPath, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.RemoteAddr = "10.0.0.5:5555"
		h.ServeHTTP(rec, req)
		if i < 2 && rec.Code != http.StatusUnauthorized {
			t.Fatalf("intento %d esperaba 401, obtuve %d", i+1, rec.Code)
		}
		if i == 2 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("intento %d debía disparar 429, obtuve %d", i+1, rec.Code)
		}
	}

	// 4. Login válido desde otra IP emite cookie HttpOnly y da acceso.
	form := url.Values{"password": {"clave-privada-123"}, "next": {"/"}}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, authLoginPath, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.RemoteAddr = "127.0.0.1:42000"
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("login válido esperaba 303, obtuve %d", rec.Code)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 || cookies[0].Name != authCookieName || !cookies[0].HttpOnly {
		t.Fatalf("cookie de sesión inválida: %+v", cookies)
	}
	sessCookie := cookies[0]

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(sessCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "SECRETO V1") {
		t.Fatalf("esperaba 200 con V1, obtuve %d: %s", rec.Code, rec.Body.String())
	}

	// 5. Actualización sin caída (MS-3) y rollback (EX-2) preservan la protección.
	if err := srv.SetRoot(dir2); err != nil {
		t.Fatal(err)
	}
	// Sin cookie sigue bloqueado:
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("tras SetRoot sin cookie esperaba 401, obtuve %d", rec.Code)
	}
	// Con cookie sirve V2:
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(sessCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "SECRETO V2") {
		t.Fatalf("tras SetRoot con cookie esperaba V2, obtuve %d: %s", rec.Code, rec.Body.String())
	}
	// Rollback a V1 sigue protegido:
	if err := srv.SetRoot(dir1); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(sessCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "SECRETO V1") {
		t.Fatalf("tras rollback esperaba V1, obtuve %d", rec.Code)
	}

	// 6. Basic Auth también funciona para clientes automáticos.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.SetBasicAuth("click2site", "clave-privada-123")
	req.RemoteAddr = "127.0.0.1:43000"
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "SECRETO V1") {
		t.Fatalf("Basic Auth esperaba 200 V1, obtuve %d", rec.Code)
	}
}
