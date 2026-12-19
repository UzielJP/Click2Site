package server

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMultiUserStoreCRUDPersistenceAndAuditHygiene(t *testing.T) {
	authDir := t.TempDir()
	st, err := OpenMultiUserStore("mi-sitio", authDir)
	if err != nil {
		t.Fatalf("OpenMultiUserStore: %v", err)
	}
	if st.HasUsers() {
		t.Fatal("almacén nuevo no debe tener usuarios")
	}

	// Validaciones de usuario y contraseña.
	if _, _, _, err := st.AddUser("A", "clave-larga-123", "viewer", false); err == nil {
		t.Fatal("debía rechazar usuario de 1 carácter")
	}
	if _, _, _, err := st.AddUser("ana", "corta", "viewer", false); err == nil {
		t.Fatal("debía rechazar contraseña menor a 8 caracteres")
	}
	if _, _, _, err := st.AddUser("ana", "clave-larga-123", "superroot", false); err == nil {
		t.Fatal("debía rechazar rol desconocido")
	}

	const secretPassword = "clave-super-segura-2026!"
	view, totpSec, otpURI, err := st.AddUser("Ana.Lopez", secretPassword, "admin", true)
	if err != nil {
		t.Fatalf("AddUser: %v", err)
	}
	if view.Username != "ana.lopez" || view.Role != "admin" || !view.TOTPEnabled || view.Revoked {
		t.Fatalf("vista de usuario inesperada: %+v", view)
	}
	if totpSec == "" || !strings.HasPrefix(otpURI, "otpauth://totp/") {
		t.Fatalf("TOTP inicial inválido: sec=%q uri=%q", totpSec, otpURI)
	}

	// Verificar que users.json guarda hash PBKDF2 600k y jamás contraseña en texto plano.
	rawUsers, err := os.ReadFile(filepath.Join(authDir, usersFileName))
	if err != nil {
		t.Fatalf("leyendo users.json: %v", err)
	}
	if strings.Contains(string(rawUsers), secretPassword) {
		t.Fatal("users.json jamás debe contener la contraseña en texto plano")
	}
	if !strings.Contains(string(rawUsers), "pbkdf2-sha256$600000$") {
		t.Fatalf("users.json debe usar PBKDF2-SHA256 con 600000 iteraciones: %s", string(rawUsers))
	}

	// Usuario duplicado rechazado.
	if _, _, _, err := st.AddUser("ana.lopez", "otra-clave-segura", "viewer", false); err != ErrUserExists {
		t.Fatalf("esperaba ErrUserExists, obtuve %v", err)
	}

	// Autenticación con TOTP válido + bloqueo de replay.
	now := time.Now().UTC()
	code, err := GenerateTOTPAt(totpSec, now, 6, 30)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Authenticate("ana.lopez", secretPassword, "", now, "127.0.0.1", "POST", "/__c2s_login"); err != ErrTOTPRequired {
		t.Fatalf("esperaba ErrTOTPRequired sin código, obtuve %v", err)
	}
	if _, err := st.Authenticate("ana.lopez", secretPassword, code, now, "127.0.0.1", "POST", "/__c2s_login"); err != nil {
		t.Fatalf("Authenticate válido falló: %v", err)
	}
	if _, err := st.Authenticate("ana.lopez", secretPassword, code, now, "127.0.0.1", "POST", "/__c2s_login"); err != ErrTOTPReplay {
		t.Fatalf("replay del mismo código TOTP debía fallar con ErrTOTPReplay, obtuve %v", err)
	}

	// Reabrir desde disco debe conservar el estado anti-replay persistido (LastTOTPStep).
	reopened, err := OpenMultiUserStore("mi-sitio", authDir)
	if err != nil {
		t.Fatalf("reabrir MultiUserStore: %v", err)
	}
	if _, err := reopened.Authenticate("ana.lopez", secretPassword, code, now, "127.0.0.1", "POST", "/__c2s_login"); err != ErrTOTPReplay {
		t.Fatalf("tras reabrir desde disco el replay debía seguir bloqueado, obtuve %v", err)
	}

	// Verificar audit.jsonl: registra eventos pero JAMÁS contraseñas, hashes, secretos ni códigos TOTP.
	rawAudit, err := os.ReadFile(filepath.Join(authDir, auditLogFileName))
	if err != nil {
		t.Fatalf("leyendo audit.jsonl: %v", err)
	}
	auditText := string(rawAudit)
	for _, sensitive := range []string{secretPassword, totpSec, code, "pbkdf2-sha256"} {
		if strings.Contains(auditText, sensitive) {
			t.Fatalf("audit.jsonl filtró dato sensible %q", sensitive)
		}
	}
	events, err := reopened.ReadAudit(50)
	if err != nil || len(events) < 3 {
		t.Fatalf("ReadAudit inesperado: len=%d err=%v", len(events), err)
	}
}

func TestMultiUserHTTPGateTOTPRevokeAndLegacyCompat(t *testing.T) {
	siteDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<h1>CONTENIDO NIVEL 4</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	legacyHash, err := HashPassword("clave-legada-2026")
	if err != nil {
		t.Fatal(err)
	}
	muStore, err := OpenMultiUserStore("portal", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, totpSec, _, err := muStore.AddUser("marcos", "marcos-pass-2026", "editor", true)
	if err != nil {
		t.Fatal(err)
	}

	srv, err := New(Options{
		Root:            siteDir,
		Addr:            "127.0.0.1:0",
		PasswordHash:    legacyHash,
		MultiUser:       muStore,
		AuthMaxAttempts: 6,
		AuthWindow:      time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()

	// 1. Sin sesión -> 401 sin filtrar contenido y con formulario multiusuario + TOTP.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:51001"
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || strings.Contains(rec.Body.String(), "CONTENIDO NIVEL 4") || !strings.Contains(rec.Body.String(), `name="totp"`) {
		t.Fatalf("gate multiusuario inesperado: status=%d", rec.Code)
	}

	// 2. Código TOTP en query string -> rechazado 400 (R4).
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/?totp=123456", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("totp en URL debía devolver 400, obtuve %d", rec.Code)
	}

	// 3. Login con usuario + contraseña + TOTP válido -> 303 + cookie HttpOnly.
	totpNow, err := GenerateTOTP(totpSec)
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{"username": {"marcos"}, "password": {"marcos-pass-2026"}, "totp": {totpNow}, "next": {"/"}}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, authLoginPath, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.RemoteAddr = "127.0.0.1:51002"
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("login multiusuario válido debía devolver 303, obtuve %d: %s", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 || cookies[0].Name != authCookieName || !cookies[0].HttpOnly {
		t.Fatalf("cookie multiusuario inválida: %+v", cookies)
	}
	userCookie := cookies[0]

	// 4. Cookie da acceso al sitio.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(userCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "CONTENIDO NIVEL 4") {
		t.Fatalf("esperaba 200 con cookie válida, obtuve %d", rec.Code)
	}

	// 5. Revocar usuario invalida su cookie al instante!
	if _, err := muStore.SetRevoked("marcos", true); err != nil {
		t.Fatalf("SetRevoked: %v", err)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(userCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("cookie de usuario revocado debía rechazarse con 401, obtuve %d", rec.Code)
	}

	// 6. Compatibilidad hacia atrás: contraseña única legada sigue funcionando cuando username va vacío.
	legacyForm := url.Values{"password": {"clave-legada-2026"}, "next": {"/"}}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, authLoginPath, strings.NewReader(legacyForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.RemoteAddr = "127.0.0.1:51003"
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("fallback contraseña única legada debía devolver 303, obtuve %d", rec.Code)
	}

	// 7. HTTP Basic Auth multiusuario (usuario sin TOTP).
	if _, _, _, err := muStore.AddUser("botapi", "bot-api-pass-2026", "viewer", false); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("botapi:bot-api-pass-2026")))
	req.RemoteAddr = "127.0.0.1:51004"
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("Basic Auth multiusuario debía devolver 200, obtuve %d", rec.Code)
	}
}
