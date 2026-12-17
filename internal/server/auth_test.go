package server

import (
	"context"
	"encoding/base64"
	"fmt"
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

func TestAuthRateLimitIgnoresSpoofedIPHeaders(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<h1>SECRETO</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	hash, err := HashPassword("clave-segura-2026")
	if err != nil {
		t.Fatal(err)
	}
	srv, err := New(Options{
		Root:         dir,
		Addr:         "127.0.0.1:0",
		PasswordHash: hash,
	})
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()

	// 30 intentos fallidos rotando CF-Connecting-IP y X-Forwarded-For desde la
	// misma conexión TCP deben terminar en 429 (no se confía en esos encabezados
	// en acceso directo).
	got429 := false
	for i := 0; i < 30; i++ {
		form := url.Values{"password": {"incorrecta"}, "next": {"/"}}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, authLoginPath, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("CF-Connecting-IP", fmt.Sprintf("203.0.113.%d", i+1))
		req.Header.Set("X-Forwarded-For", fmt.Sprintf("198.51.100.%d", i+1))
		req.RemoteAddr = "127.0.0.1:51000"
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			got429 = true
			break
		}
	}
	if !got429 {
		t.Fatal("30 intentos fallidos rotando CF-Connecting-IP y X-Forwarded-For nunca dispararon 429")
	}

	// También con Basic Auth rotando encabezados desde otra conexión directa.
	gotBasic429 := false
	for i := 0; i < 30; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.SetBasicAuth("u", "mal")
		req.Header.Set("CF-Connecting-IP", fmt.Sprintf("203.0.113.%d", 100+i))
		req.Header.Set("X-Forwarded-For", fmt.Sprintf("198.51.100.%d", 100+i))
		req.RemoteAddr = "10.0.0.99:52000"
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			gotBasic429 = true
			break
		}
	}
	if !gotBasic429 {
		t.Fatal("30 intentos Basic Auth fallidos rotando encabezados nunca dispararon 429")
	}

	// Un login válido desde otra conexión real sigue funcionando.
	form := url.Values{"password": {"clave-segura-2026"}, "next": {"/"}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, authLoginPath, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.RemoteAddr = "10.0.0.100:53000"
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("login válido desde otra conexión esperaba 303, obtuve %d", rec.Code)
	}
}

func TestAuthRateLimitTrustsCloudflareOnlyWhenEnabledAndLoopback(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<h1>OK</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	hash, err := HashPassword("clave-tunel-2026")
	if err != nil {
		t.Fatal(err)
	}
	srv, err := New(Options{
		Root:                   dir,
		Addr:                   "127.0.0.1:0",
		PasswordHash:           hash,
		AuthMaxAttempts:        3,
		AuthWindow:             time.Minute,
		TrustCloudflareHeaders: true,
		AuthGlobalSlowdownStep: -1, // probar solo el límite por IP
	})
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()

	// 1. Desde loopback (cloudflared), CF-Connecting-IP aísla el bloqueo por visitante.
	for i := 0; i < 3; i++ {
		form := url.Values{"password": {"mal"}, "next": {"/"}}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, authLoginPath, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("CF-Connecting-IP", "203.0.113.10")
		req.RemoteAddr = "127.0.0.1:50001"
		h.ServeHTTP(rec, req)
		if i == 2 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("visitante A debía recibir 429 en intento 3, obtuve %d", rec.Code)
		}
	}

	// Visitante B detrás del mismo túnel loopback no queda bloqueado por A.
	form := url.Values{"password": {"clave-tunel-2026"}, "next": {"/"}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, authLoginPath, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("CF-Connecting-IP", "203.0.113.20")
	req.RemoteAddr = "127.0.0.1:50002"
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("visitante B debía entrar con 303, obtuve %d", rec.Code)
	}

	// 2. Sin CF-Connecting-IP, X-Forwarded-For sigue ignorado.
	got429XFF := false
	for i := 0; i < 5; i++ {
		f := url.Values{"password": {"mal"}, "next": {"/"}}
		rRec := httptest.NewRecorder()
		rReq := httptest.NewRequest(http.MethodPost, authLoginPath, strings.NewReader(f.Encode()))
		rReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rReq.Header.Set("X-Forwarded-For", fmt.Sprintf("198.51.100.%d", i+1))
		rReq.RemoteAddr = "127.0.0.1:50003"
		h.ServeHTTP(rRec, rReq)
		if rRec.Code == http.StatusTooManyRequests {
			got429XFF = true
			break
		}
	}
	if !got429XFF {
		t.Fatal("X-Forwarded-For no debía permitir saltear el límite cuando TrustForwardedFor=false")
	}

	// 3. Si la conexión TCP no viene de loopback, CF-Connecting-IP se ignora.
	got429NonLoopback := false
	for i := 0; i < 5; i++ {
		f := url.Values{"password": {"mal"}, "next": {"/"}}
		rRec := httptest.NewRecorder()
		rReq := httptest.NewRequest(http.MethodPost, authLoginPath, strings.NewReader(f.Encode()))
		rReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rReq.Header.Set("CF-Connecting-IP", fmt.Sprintf("203.0.113.%d", 50+i))
		rReq.RemoteAddr = "192.0.2.55:50004"
		h.ServeHTTP(rRec, rReq)
		if rRec.Code == http.StatusTooManyRequests {
			got429NonLoopback = true
			break
		}
	}
	if !got429NonLoopback {
		t.Fatal("CF-Connecting-IP no debe confiarse si RemoteAddr no es loopback")
	}

	// 4. Al desactivar confianza (p. ej. respaldo a modo ssh), rotar CF-Connecting-IP
	// vuelve a caer en el mismo bucket de RemoteAddr (429).
	srv.SetTrustCloudflareHeaders(false)
	got429AfterDisable := false
	for i := 0; i < 5; i++ {
		f := url.Values{"password": {"mal"}, "next": {"/"}}
		rRec := httptest.NewRecorder()
		rReq := httptest.NewRequest(http.MethodPost, authLoginPath, strings.NewReader(f.Encode()))
		rReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rReq.Header.Set("CF-Connecting-IP", fmt.Sprintf("203.0.113.%d", 80+i))
		rReq.RemoteAddr = "127.0.0.1:50005"
		h.ServeHTTP(rRec, rReq)
		if rRec.Code == http.StatusTooManyRequests {
			got429AfterDisable = true
			break
		}
	}
	if !got429AfterDisable {
		t.Fatal("tras SetTrustCloudflareHeaders(false), rotar CF-Connecting-IP debió disparar 429")
	}
}

func TestAuthTrustForwardedForUsesRightmostValidIP(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<h1>OK</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	hash, err := HashPassword("clave-proxy-2026")
	if err != nil {
		t.Fatal(err)
	}
	srv, err := New(Options{
		Root:                   dir,
		Addr:                   "127.0.0.1:0",
		PasswordHash:           hash,
		AuthMaxAttempts:        3,
		AuthWindow:             time.Minute,
		TrustForwardedFor:      true,
		AuthGlobalSlowdownStep: -1,
	})
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()

	// Un atacante que antepone IPs falsas en X-Forwarded-For antes de la IP real
	// agregada por el proxy local igual termina bloqueado en 429.
	got429 := false
	for i := 0; i < 5; i++ {
		form := url.Values{"password": {"mal"}, "next": {"/"}}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, authLoginPath, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("X-Forwarded-For", fmt.Sprintf("198.51.100.%d, 203.0.113.77", i+1))
		req.RemoteAddr = "127.0.0.1:54000"
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			got429 = true
			break
		}
	}
	if !got429 {
		t.Fatal("prefijar IPs falsas en X-Forwarded-For no debía saltear el límite")
	}
}

// TestAuthTrustForwardedForBehindCaddyMultipleHeadersCannotBypassRateLimit verifica
// que enviar múltiples encabezados X-Forwarded-For (atacante primero, Caddy/proxy
// agregando el real al final) no permite saltear el rate limit (Paso 2).
func TestAuthTrustForwardedForBehindCaddyMultipleHeadersCannotBypassRateLimit(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "index.html"), []byte("<h1>OK</h1>"), 0o644)
	hash, err := HashPassword("clave-caddy-2026")
	if err != nil {
		t.Fatal(err)
	}
	srv, err := New(Options{
		Root:                   dir,
		Addr:                   "127.0.0.1:0",
		PasswordHash:           hash,
		AuthMaxAttempts:        3,
		AuthWindow:             time.Minute,
		TrustForwardedFor:      true,
		AuthGlobalSlowdownStep: -1,
	})
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()

	got429 := false
	for i := 0; i < 5; i++ {
		form := url.Values{"password": {"mal"}, "next": {"/"}}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, authLoginPath, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Add("X-Forwarded-For", fmt.Sprintf("198.51.100.%d", i+1)) // inyectada por atacante
		req.Header.Add("X-Forwarded-For", "203.0.113.42")                    // agregada por Caddy en último lugar
		req.RemoteAddr = "127.0.0.1:54001"
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			got429 = true
			break
		}
	}
	if !got429 {
		t.Fatal("múltiples encabezados X-Forwarded-For no deben permitir saltear el rate limit detrás de Caddy")
	}
}

func TestAuthGlobalSlowdownAcrossRotatingIPs(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<h1>OK</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	hash, err := HashPassword("clave-freno-2026")
	if err != nil {
		t.Fatal(err)
	}
	srv, err := New(Options{
		Root:                        dir,
		Addr:                        "127.0.0.1:0",
		PasswordHash:                hash,
		AuthMaxAttempts:             5,
		AuthWindow:                  time.Minute,
		TrustCloudflareHeaders:      true,
		AuthGlobalSlowdownThreshold: 4,
		AuthGlobalSlowdownStep:      25 * time.Millisecond,
		AuthGlobalSlowdownMax:       75 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()

	// 4 fallos desde 4 IPs distintas alcanzan el umbral global.
	for i := 0; i < 4; i++ {
		form := url.Values{"password": {"mal"}, "next": {"/"}}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, authLoginPath, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("CF-Connecting-IP", fmt.Sprintf("203.0.113.%d", i+1))
		req.RemoteAddr = "127.0.0.1:55000"
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("fallo %d esperaba 401, obtuve %d", i+1, rec.Code)
		}
	}

	// El siguiente intento desde otra IP nueva sufre demora global (>= 25 ms),
	// pero un login correcto igual entra (no queda bloqueado con 429).
	start := time.Now()
	form := url.Values{"password": {"clave-freno-2026"}, "next": {"/"}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, authLoginPath, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("CF-Connecting-IP", "203.0.113.200")
	req.RemoteAddr = "127.0.0.1:55001"
	h.ServeHTTP(rec, req)
	elapsed := time.Since(start)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("login válido bajo freno global debía entrar con 303, obtuve %d", rec.Code)
	}
	if elapsed < 20*time.Millisecond {
		t.Fatalf("esperaba demora por freno global (>=20ms), tardó %v", elapsed)
	}

	// Si el cliente cancela el contexto durante la espera, no queda colgado.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	recCancel := httptest.NewRecorder()
	reqCancel := httptest.NewRequest(http.MethodPost, authLoginPath, strings.NewReader(url.Values{"password": {"mal"}}.Encode())).WithContext(ctx)
	reqCancel.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqCancel.Header.Set("CF-Connecting-IP", "203.0.113.201")
	reqCancel.RemoteAddr = "127.0.0.1:55002"
	startCancel := time.Now()
	h.ServeHTTP(recCancel, reqCancel)
	if time.Since(startCancel) > 50*time.Millisecond {
		t.Fatalf("contexto cancelado no debía esperar la demora global")
	}
}

func TestAuthLegacy100kPBKDF2HashStillWorks(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<h1>LEGADO</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Incluso una contraseña vieja de 5 caracteres con 100.000 iteraciones
	// sigue entrando y se rehashea a 600.000 al iniciar sesión (FG-002).
	salt := []byte("0123456789abcdef")
	dk := pbkdf2SHA256([]byte("vieja"), salt, 100000, pbkdf2KeyLen)
	legacyHash := fmt.Sprintf("pbkdf2-sha256$100000$%s$%s",
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(dk),
	)
	if !VerifyPassword("vieja", legacyHash) {
		t.Fatal("VerifyPassword debe aceptar hashes PBKDF2 de 100.000 iteraciones")
	}
	if !NeedsRehash(legacyHash) {
		t.Fatal("NeedsRehash debe devolver true para 100.000 iteraciones")
	}

	var rehashed string
	srv, err := New(Options{
		Root:             dir,
		Addr:             "127.0.0.1:0",
		PasswordHash:     legacyHash,
		OnPasswordRehash: func(h string) { rehashed = h },
	})
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{"password": {"vieja"}, "next": {"/"}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, authLoginPath, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.RemoteAddr = "127.0.0.1:56000"
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("login con hash legado esperaba 303, obtuve %d", rec.Code)
	}
	if !strings.HasPrefix(rehashed, "pbkdf2-sha256$600000$") {
		t.Fatalf("esperaba rehash a 600000 iteraciones, obtuve %q", rehashed)
	}
	if NeedsRehash(rehashed) {
		t.Fatal("NeedsRehash debe devolver false para 600.000 iteraciones")
	}
	if !VerifyPassword("vieja", rehashed) {
		t.Fatal("el hash rehasheado no verifica la contraseña original")
	}
	// La cookie emitida en el login debe funcionar inmediatamente contra el hash actualizado.
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("esperaba cookie de sesión tras login con rehash")
	}
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	req2.AddCookie(cookies[0])
	srv.Handler().ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || !strings.Contains(rec2.Body.String(), "LEGADO") {
		t.Fatalf("cookie tras rehash esperaba 200 LEGADO, obtuve %d", rec2.Code)
	}
}

func TestHashPasswordPolicyFG002(t *testing.T) {
	for _, short := range []string{"", "1234", "1234567", "áéíóú12"} {
		if _, err := HashPassword(short); err == nil {
			t.Errorf("HashPassword(%q) debía rechazar contraseña menor a 8 caracteres", short)
		}
	}
	h, err := HashPassword("clave123")
	if err != nil {
		t.Fatalf("HashPassword con 8 caracteres falló: %v", err)
	}
	if !strings.HasPrefix(h, "pbkdf2-sha256$600000$") {
		t.Fatalf("esperaba prefijo pbkdf2-sha256$600000$, obtuve %q", h)
	}
	if NeedsRehash(h) {
		t.Fatal("hash nuevo de 600.000 iteraciones no debería requerir rehash")
	}
	if !VerifyPassword("clave123", h) {
		t.Fatal("VerifyPassword falló para hash de 600.000 iteraciones")
	}
}
