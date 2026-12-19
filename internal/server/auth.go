package server

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	minPasswordLength        = 8
	pbkdf2Iterations         = 600000
	pbkdf2MinVerifyIters     = 10000
	pbkdf2MaxVerifyIters     = 2000000
	pbkdf2KeyLen             = 32
	authCookieName           = "__c2s_auth"
	authLoginPath            = "/__c2s_login"
	authLogoutPath           = "/__c2s_logout"
	defaultMaxAuthRetries    = 8
	defaultAuthWindow        = 5 * time.Minute
	defaultGlobalSlowdownMin = 16
	defaultGlobalSlowStep    = 250 * time.Millisecond
	defaultGlobalSlowMax     = 2 * time.Second
	maxTrackedAuthKeys       = 1024
	authSessionTTL           = 24 * time.Hour
)

// HashPassword deriva un hash PBKDF2-HMAC-SHA256 salado sin dependencias externas
// para protección básica local y de túnel (Hito 10 · PV-1, FG-002). Nunca se
// guarda la contraseña en texto plano. Exige al menos 8 caracteres al crear.
func HashPassword(password string) (string, error) {
	if len([]rune(password)) < minPasswordLength {
		return "", errors.New("la contraseña debe tener al menos 8 caracteres")
	}
	if len(password) > 256 {
		return "", errors.New("la contraseña supera el máximo de 256 caracteres")
	}
	return derivePasswordHash(password, pbkdf2Iterations)
}

func derivePasswordHash(password string, iters int) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	dk := pbkdf2SHA256([]byte(password), salt, iters, pbkdf2KeyLen)
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s",
		iters,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(dk),
	), nil
}

// parsePasswordHash valida el formato versionado del hash almacenado y devuelve
// sus iteraciones, sal y clave derivada. Soporta tanto el formato legado
// (pbkdf2-sha256$100000$...) como el actual (pbkdf2-sha256$600000$...).
func parsePasswordHash(storedHash string) (iters int, salt, dk []byte, ok bool) {
	parts := strings.Split(storedHash, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return 0, nil, nil, false
	}
	iters, err := strconv.Atoi(parts[1])
	if err != nil || iters < pbkdf2MinVerifyIters || iters > pbkdf2MaxVerifyIters {
		return 0, nil, nil, false
	}
	salt, err = base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil || len(salt) < 8 {
		return 0, nil, nil, false
	}
	dk, err = base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil || len(dk) == 0 {
		return 0, nil, nil, false
	}
	return iters, salt, dk, true
}

// NeedsRehash indica si un hash válido fue derivado con menos iteraciones que
// el parámetro actual (p. ej. 100.000 vs 600.000) y debe actualizarse al
// iniciar sesión (FG-002).
func NeedsRehash(storedHash string) bool {
	iters, _, _, ok := parsePasswordHash(storedHash)
	return ok && iters < pbkdf2Iterations
}

// VerifyPassword compara en tiempo constante una contraseña contra un hash
// generado por HashPassword, respetando las iteraciones registradas en el hash.
func VerifyPassword(password, storedHash string) bool {
	iters, salt, want, ok := parsePasswordHash(storedHash)
	if !ok {
		return false
	}
	got := pbkdf2SHA256([]byte(password), salt, iters, len(want))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// pbkdf2SHA256 implementa RFC 2898 PBKDF2 con HMAC-SHA256 usando solo stdlib.
func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	hashLen := sha256.Size
	numBlocks := (keyLen + hashLen - 1) / hashLen
	dk := make([]byte, 0, numBlocks*hashLen)
	var blockIdx [4]byte
	for block := 1; block <= numBlocks; block++ {
		binary.BigEndian.PutUint32(blockIdx[:], uint32(block))
		mac := hmac.New(sha256.New, password)
		mac.Write(salt)
		mac.Write(blockIdx[:])
		u := mac.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)
		for i := 1; i < iter; i++ {
			mac.Reset()
			mac.Write(u)
			u = mac.Sum(nil)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}

type authGate struct {
	s          *Server
	next       http.Handler
	sessionKey []byte

	mu                 sync.Mutex
	attempts           map[string][]time.Time
	globalAttempts     []time.Time
	maxTries           int
	window             time.Duration
	globalSlowdownAt   int
	globalSlowdownStep time.Duration
	globalSlowdownMax  time.Duration
}

func newAuthGate(s *Server, next http.Handler) *authGate {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	maxTries := s.opts.AuthMaxAttempts
	if maxTries <= 0 {
		maxTries = defaultMaxAuthRetries
	}
	win := s.opts.AuthWindow
	if win <= 0 {
		win = defaultAuthWindow
	}
	slowAt := s.opts.AuthGlobalSlowdownThreshold
	if slowAt <= 0 {
		slowAt = maxTries * 2
		if slowAt < defaultGlobalSlowdownMin {
			slowAt = defaultGlobalSlowdownMin
		}
	}
	slowStep := s.opts.AuthGlobalSlowdownStep
	if slowStep == 0 {
		slowStep = defaultGlobalSlowStep
	} else if slowStep < 0 {
		slowStep = 0
	}
	slowMax := s.opts.AuthGlobalSlowdownMax
	if slowMax <= 0 {
		slowMax = defaultGlobalSlowMax
	}
	return &authGate{
		s:                  s,
		next:               next,
		sessionKey:         key,
		attempts:           make(map[string][]time.Time),
		maxTries:           maxTries,
		window:             win,
		globalSlowdownAt:   slowAt,
		globalSlowdownStep: slowStep,
		globalSlowdownMax:  slowMax,
	}
}

func (g *authGate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	hash := g.s.currentPasswordHash()
	mu := g.s.currentMultiUser()
	hasMulti := mu != nil && mu.HasUsers()
	if hash == "" && !hasMulti {
		g.next.ServeHTTP(w, r)
		return
	}

	// Nunca aceptar contraseñas ni códigos TOTP en la URL (R4).
	q := r.URL.Query()
	if q.Has("password") || q.Has("pass") || q.Has("pwd") || q.Has("totp") || q.Has("otp") {
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "La contraseña y los códigos 2FA nunca se aceptan en la URL.", http.StatusBadRequest)
		return
	}

	clientIP := g.clientKeyFromRequest(r)

	if r.URL.Path == authLogoutPath && r.Method == http.MethodPost {
		if hasMulti {
			if c, err := r.Cookie(authCookieName); err == nil {
				if uname, ok := g.verifyMultiUserCookie(c.Value, mu); ok {
					mu.LogAudit(AuditEvent{
						Username: uname,
						Action:   "logout",
						Outcome:  "info",
						ClientIP: clientIP,
						Method:   r.Method,
						Path:     r.URL.Path,
					})
				}
			}
		}
		http.SetCookie(w, &http.Cookie{
			Name:     authCookieName,
			Value:    "",
			Path:     "/",
			MaxAge:   -1,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		})
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	// 1. Validar cookie de sesión firmada (multiusuario PEC-404 o contraseña única heredada).
	if c, err := r.Cookie(authCookieName); err == nil {
		validSession := false
		if hasMulti {
			if _, ok := g.verifyMultiUserCookie(c.Value, mu); ok {
				validSession = true
			}
		}
		if !validSession && hash != "" && g.verifyCookie(c.Value, hash) {
			validSession = true
		}
		if validSession {
			if r.URL.Path == authLoginPath {
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
			g.next.ServeHTTP(w, r)
			return
		}
	}

	// 2. Validar formulario POST /__c2s_login.
	if r.URL.Path == authLoginPath && r.Method == http.MethodPost {
		if g.isRateLimited(clientIP) {
			g.renderLoginMode(w, r, http.StatusTooManyRequests, "Demasiados intentos fallidos. Esperá unos minutos antes de volver a probar.", hasMulti, hash != "")
			return
		}
		if !waitWithContext(r.Context(), g.globalSlowdownDelay()) {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if err := r.ParseForm(); err != nil {
			g.renderLoginMode(w, r, http.StatusBadRequest, "Solicitud inválida.", hasMulti, hash != "")
			return
		}
		uname := strings.TrimSpace(r.PostFormValue("username"))
		pw := r.PostFormValue("password")
		totpCode := strings.TrimSpace(r.PostFormValue("totp"))

		if hasMulti && (uname != "" || hash == "") {
			user, err := mu.Authenticate(uname, pw, totpCode, time.Now().UTC(), clientIP, r.Method, r.URL.Path)
			if err != nil {
				g.recordFailure(clientIP)
				if g.isRateLimited(clientIP) {
					g.renderLoginMode(w, r, http.StatusTooManyRequests, "Demasiados intentos fallidos. Esperá unos minutos antes de volver a probar.", hasMulti, hash != "")
					return
				}
				msg := "Usuario o contraseña incorrectos."
				switch {
				case errors.Is(err, ErrTOTPRequired):
					msg = "Ingresá tu código de 6 dígitos (TOTP 2FA)."
				case errors.Is(err, ErrInvalidTOTPCode), errors.Is(err, ErrTOTPReplay):
					msg = "Código TOTP inválido o ya utilizado."
				case errors.Is(err, ErrUserRevoked):
					msg = "Esta cuenta fue revocada por el administrador."
				}
				g.renderLoginMode(w, r, http.StatusUnauthorized, msg, hasMulti, hash != "")
				return
			}
			g.clearFailures(clientIP)
			g.setMultiUserSessionCookie(w, r, user)
			target := sanitizeNextRedirect(r.PostFormValue("next"))
			http.Redirect(w, r, target, http.StatusSeeOther)
			return
		}

		if hash == "" || !VerifyPassword(pw, hash) {
			g.recordFailure(clientIP)
			if g.isRateLimited(clientIP) {
				g.renderLoginMode(w, r, http.StatusTooManyRequests, "Demasiados intentos fallidos. Esperá unos minutos antes de volver a probar.", hasMulti, hash != "")
				return
			}
			g.renderLoginMode(w, r, http.StatusUnauthorized, "Contraseña incorrecta.", hasMulti, hash != "")
			return
		}
		g.clearFailures(clientIP)
		hash = g.upgradeHashIfNeeded(pw, hash)
		g.setSessionCookie(w, r, hash)
		target := sanitizeNextRedirect(r.PostFormValue("next"))
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}

	// 3. Validar HTTP Basic Auth opcional (p. ej. clientes API / scripts).
	if user, pass, ok := r.BasicAuth(); ok {
		if g.isRateLimited(clientIP) {
			w.Header().Set("Retry-After", strconv.Itoa(int(g.window.Seconds())))
			http.Error(w, "Demasiados intentos fallidos.", http.StatusTooManyRequests)
			return
		}
		if !waitWithContext(r.Context(), g.globalSlowdownDelay()) {
			return
		}
		if hasMulti && (strings.TrimSpace(user) != "" || hash == "") {
			totpHdr := strings.TrimSpace(r.Header.Get("X-Suiso-TOTP"))
			if totpHdr == "" {
				totpHdr = strings.TrimSpace(r.Header.Get("X-TOTP-Code"))
			}
			if _, err := mu.Authenticate(user, pass, totpHdr, time.Now().UTC(), clientIP, r.Method, r.URL.Path); err == nil {
				g.clearFailures(clientIP)
				g.next.ServeHTTP(w, r)
				return
			}
			g.recordFailure(clientIP)
			if g.isRateLimited(clientIP) {
				w.Header().Set("Retry-After", strconv.Itoa(int(g.window.Seconds())))
				http.Error(w, "Demasiados intentos fallidos.", http.StatusTooManyRequests)
				return
			}
			w.Header().Set("WWW-Authenticate", `Basic realm="Suiso - Acceso multiusuario"`)
			http.Error(w, "Credenciales inválidas.", http.StatusUnauthorized)
			return
		}
		if hash != "" && VerifyPassword(pass, hash) {
			g.clearFailures(clientIP)
			g.upgradeHashIfNeeded(pass, hash)
			g.next.ServeHTTP(w, r)
			return
		}
		g.recordFailure(clientIP)
		if g.isRateLimited(clientIP) {
			w.Header().Set("Retry-After", strconv.Itoa(int(g.window.Seconds())))
			http.Error(w, "Demasiados intentos fallidos.", http.StatusTooManyRequests)
			return
		}
		w.Header().Set("WWW-Authenticate", `Basic realm="Click2Site - Proteccion basica"`)
		http.Error(w, "Contraseña incorrecta.", http.StatusUnauthorized)
		return
	}

	// 4. Ninguna credencial válida -> pedir autenticación antes de servir nada.
	g.renderLoginMode(w, r, http.StatusUnauthorized, "", hasMulti, hash != "")
}

func (g *authGate) upgradeHashIfNeeded(password, currentHash string) string {
	if !NeedsRehash(currentHash) {
		return currentHash
	}
	newHash, err := derivePasswordHash(password, pbkdf2Iterations)
	if err != nil {
		return currentHash
	}
	if !g.s.upgradePasswordHash(currentHash, newHash) {
		return g.s.currentPasswordHash()
	}
	if g.s.opts.OnPasswordRehash != nil {
		g.s.opts.OnPasswordRehash(newHash)
	}
	return newHash
}

func (g *authGate) setSessionCookie(w http.ResponseWriter, r *http.Request, hash string) {
	exp := time.Now().Add(authSessionTTL).Unix()
	payload := strconv.FormatInt(exp, 10)
	sig := g.signToken(payload, hash)
	trustCF, trustXFF := g.s.trustProxyHeaders()
	proxiedHTTPS := (trustCF || trustXFF) && isLoopbackIP(remoteIPFromAddr(r.RemoteAddr)) &&
		strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	secure := r.TLS != nil || proxiedHTTPS
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    payload + "." + sig,
		Path:     "/",
		MaxAge:   int(authSessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (g *authGate) verifyCookie(val, hash string) bool {
	parts := strings.SplitN(val, ".", 2)
	if len(parts) != 2 {
		return false
	}
	exp, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	want := g.signToken(parts[0], hash)
	return subtle.ConstantTimeCompare([]byte(parts[1]), []byte(want)) == 1
}

func (g *authGate) signToken(payload, hash string) string {
	mac := hmac.New(sha256.New, g.sessionKey)
	mac.Write([]byte(hash))
	mac.Write([]byte("|"))
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (g *authGate) setMultiUserSessionCookie(w http.ResponseWriter, r *http.Request, user SiteUser) {
	exp := time.Now().Add(authSessionTTL).Unix()
	encUser := base64.RawURLEncoding.EncodeToString([]byte(user.Username))
	verStr := strconv.Itoa(user.TokenVersion)
	expStr := strconv.FormatInt(exp, 10)
	payload := "u." + encUser + "." + verStr + "." + expStr
	sig := g.signToken(payload, user.PasswordHash)
	trustCF, trustXFF := g.s.trustProxyHeaders()
	proxiedHTTPS := (trustCF || trustXFF) && isLoopbackIP(remoteIPFromAddr(r.RemoteAddr)) &&
		strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	secure := r.TLS != nil || proxiedHTTPS
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    payload + "." + sig,
		Path:     "/",
		MaxAge:   int(authSessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (g *authGate) verifyMultiUserCookie(val string, mu *MultiUserStore) (string, bool) {
	parts := strings.Split(val, ".")
	if len(parts) != 5 || parts[0] != "u" {
		return "", false
	}
	rawUser, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || len(rawUser) == 0 {
		return "", false
	}
	uname := string(rawUser)
	tokVer, err := strconv.Atoi(parts[2])
	if err != nil || tokVer <= 0 {
		return "", false
	}
	exp, err := strconv.ParseInt(parts[3], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return "", false
	}
	user, ok := mu.lookupActiveSessionUser(uname, tokVer)
	if !ok {
		return "", false
	}
	payload := parts[0] + "." + parts[1] + "." + parts[2] + "." + parts[3]
	want := g.signToken(payload, user.PasswordHash)
	if subtle.ConstantTimeCompare([]byte(parts[4]), []byte(want)) != 1 {
		return "", false
	}
	return user.Username, true
}

func (g *authGate) isRateLimited(ip string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	cutoff := time.Now().Add(-g.window)
	list := g.prune(g.attempts[ip], cutoff)
	if len(list) == 0 {
		delete(g.attempts, ip)
		return false
	}
	g.attempts[ip] = list
	return len(list) >= g.maxTries
}

func (g *authGate) recordFailure(ip string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-g.window)
	if len(g.attempts) >= maxTrackedAuthKeys {
		for k, ts := range g.attempts {
			pruned := g.prune(ts, cutoff)
			if len(pruned) == 0 {
				delete(g.attempts, k)
			} else {
				g.attempts[k] = pruned
			}
		}
		if _, exists := g.attempts[ip]; !exists && len(g.attempts) >= maxTrackedAuthKeys {
			var oldestKey string
			var oldestTime time.Time
			for k, ts := range g.attempts {
				last := ts[len(ts)-1]
				if oldestKey == "" || last.Before(oldestTime) {
					oldestKey = k
					oldestTime = last
				}
			}
			if oldestKey != "" {
				delete(g.attempts, oldestKey)
			}
		}
	}
	list := g.prune(g.attempts[ip], cutoff)
	g.attempts[ip] = append(list, now)

	g.globalAttempts = append(g.prune(g.globalAttempts, cutoff), now)
	maxGlobal := g.globalSlowdownAt + 64
	if len(g.globalAttempts) > maxGlobal {
		g.globalAttempts = append([]time.Time(nil), g.globalAttempts[len(g.globalAttempts)-maxGlobal:]...)
	}
}

func (g *authGate) globalSlowdownDelay() time.Duration {
	if g.globalSlowdownStep <= 0 {
		return 0
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	cutoff := time.Now().Add(-g.window)
	g.globalAttempts = g.prune(g.globalAttempts, cutoff)
	n := len(g.globalAttempts)
	if n < g.globalSlowdownAt {
		return 0
	}
	excess := n - g.globalSlowdownAt + 1
	delay := time.Duration(excess) * g.globalSlowdownStep
	if delay > g.globalSlowdownMax {
		delay = g.globalSlowdownMax
	}
	return delay
}

func waitWithContext(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return true
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

func (g *authGate) clearFailures(ip string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.attempts, ip)
}

func (g *authGate) prune(ts []time.Time, cutoff time.Time) []time.Time {
	out := ts[:0]
	for _, t := range ts {
		if t.After(cutoff) {
			out = append(out, t)
		}
	}
	return out
}

func (g *authGate) clientKeyFromRequest(r *http.Request) string {
	remote := remoteIPFromAddr(r.RemoteAddr)
	trustCF, trustXFF := g.s.trustProxyHeaders()
	// Solo confiar en encabezados de proxy cuando el modo activo los espera y
	// la conexión TCP proviene de loopback (p. ej. cloudflared o proxy local).
	if isLoopbackIP(remote) {
		if trustCF {
			// Leer desde la última línea CF-Connecting-IP (no solo Header.Get que devuelve la primera).
			vals := r.Header.Values("CF-Connecting-IP")
			for i := len(vals) - 1; i >= 0; i-- {
				if ip := parseHeaderIP(vals[i]); ip != "" {
					return ip
				}
			}
		}
		if trustXFF {
			// Iterar desde la última línea X-Forwarded-For y la última IP válida
			// (la agregada por Caddy/proxy local confiable), evitando el bypass
			// cuando el atacante envía una primera línea X-Forwarded-For falsa.
			vals := r.Header.Values("X-Forwarded-For")
			for hIdx := len(vals) - 1; hIdx >= 0; hIdx-- {
				parts := strings.Split(vals[hIdx], ",")
				for i := len(parts) - 1; i >= 0; i-- {
					if ip := parseHeaderIP(parts[i]); ip != "" {
						return ip
					}
				}
			}
		}
	}
	return remote
}

func remoteIPFromAddr(addr string) string {
	host, _, err := net.SplitHostPort(addr)
	if err == nil && host != "" {
		if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil {
			return ip.String()
		}
		return host
	}
	trimmed := strings.TrimSpace(addr)
	if ip := net.ParseIP(strings.Trim(trimmed, "[]")); ip != nil {
		return ip.String()
	}
	return trimmed
}

func isLoopbackIP(host string) bool {
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

func parseHeaderIP(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if ip := net.ParseIP(s); ip != nil {
		return ip.String()
	}
	return ""
}

func sanitizeNextRedirect(raw string) string {
	if raw == "" || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") || strings.ContainsAny(raw, "\r\n") {
		return "/"
	}
	if raw == authLoginPath || raw == authLogoutPath {
		return "/"
	}
	return raw
}

func (g *authGate) renderLoginMode(w http.ResponseWriter, r *http.Request, status int, errMsg string, multiUser, allowLegacyPw bool) {
	if !multiUser {
		g.renderLogin(w, r, status, errMsg)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	if status == http.StatusTooManyRequests {
		w.Header().Set("Retry-After", strconv.Itoa(int(g.window.Seconds())))
	}
	w.WriteHeader(status)

	nextPath := sanitizeNextRedirect(r.URL.RequestURI())
	if r.URL.Path == authLoginPath {
		nextPath = sanitizeNextRedirect(r.PostFormValue("next"))
	}
	errHTML := ""
	if errMsg != "" {
		errHTML = `<div class="err" role="alert">` + html.EscapeString(errMsg) + `</div>`
	}
	userReq := "required"
	if allowLegacyPw {
		userReq = ""
	}
	page := `<!doctype html>
<html lang="es">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Sitio protegido · Acceso multiusuario</title>
<style>
  *{box-sizing:border-box}
  body{margin:0;min-height:100vh;display:grid;place-items:center;padding:20px;font-family:"Segoe UI",system-ui,sans-serif;background:linear-gradient(160deg,#dff3ff 0%,#eef9ff 48%,#d2f0df 100%);color:#102a43}
  .card{width:100%;max-width:430px;background:rgba(255,255,255,.90);border:1px solid rgba(255,255,255,.95);border-radius:16px;box-shadow:0 16px 40px rgba(15,61,94,.16),inset 0 1px 0 #fff;padding:24px}
  .badge{display:inline-block;padding:4px 10px;border-radius:999px;font-size:12px;font-weight:700;color:#0b5d8a;background:linear-gradient(180deg,#e9f7ff,#cdeeff);border:1px solid #9bd3f4;margin-bottom:10px}
  h1{margin:0 0 8px;font-size:21px;color:#0f2f4c}
  p{margin:0 0 14px;font-size:14px;line-height:1.45;color:#33536d}
  label{display:block;font-size:13px;font-weight:600;margin:10px 0 6px;color:#123859}
  input{width:100%;padding:10px 12px;border-radius:9px;border:1px solid #8eb8d6;font-size:15px;outline:none;background:#fff}
  input:focus{border-color:#0f82c4;box-shadow:0 0 0 3px rgba(15,130,196,.18)}
  button{margin-top:16px;width:100%;padding:11px 16px;border-radius:10px;border:1px solid #167346;background:linear-gradient(180deg,#59d185 0%,#28a45c 52%,#1f8e4d 100%);color:#fff;font-weight:700;font-size:15px;cursor:pointer;box-shadow:0 3px 8px rgba(31,142,77,.25),inset 0 1px 0 rgba(255,255,255,.55)}
  .err{margin:0 0 12px;padding:10px 12px;border-radius:9px;background:#fff1f0;border:1px solid #f4a4a0;color:#9b1c1c;font-size:13px;font-weight:600}
  .note{margin-top:14px;padding:10px 12px;border-radius:9px;background:#f0f7fc;border:1px solid #cfe4f5;font-size:12px;color:#3c5b74;line-height:1.4}
</style>
</head>
<body>
  <main class="card">
    <span class="badge">Nivel 4 · Multiusuario + TOTP 2FA</span>
    <h1>Iniciar sesión</h1>
    <p>Ingresá con tu cuenta local autorizada para este sitio.</p>
    ` + errHTML + `
    <form method="post" action="` + authLoginPath + `">
      <input type="hidden" name="next" value="` + html.EscapeString(nextPath) + `">
      <label for="uname">Usuario</label>
      <input id="uname" name="username" type="text" autocomplete="username" ` + userReq + ` autofocus>
      <label for="pw">Contraseña</label>
      <input id="pw" name="password" type="password" autocomplete="current-password" required>
      <label for="totp">Código 2FA (TOTP 6 dígitos, si está activado)</label>
      <input id="totp" name="totp" type="text" inputmode="numeric" pattern="[0-9 ]{0,8}" autocomplete="one-time-code" placeholder="000000">
      <button type="submit">Entrar al sitio</button>
    </form>
    <div class="note">
      Acceso auditado localmente. Las cuentas revocadas pierden su sesión al instante.
    </div>
  </main>
</body>
</html>`
	_, _ = w.Write([]byte(page))
}

func (g *authGate) renderLogin(w http.ResponseWriter, r *http.Request, status int, errMsg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	if status == http.StatusTooManyRequests {
		w.Header().Set("Retry-After", strconv.Itoa(int(g.window.Seconds())))
	}
	w.WriteHeader(status)

	nextPath := sanitizeNextRedirect(r.URL.RequestURI())
	if r.URL.Path == authLoginPath {
		nextPath = sanitizeNextRedirect(r.PostFormValue("next"))
	}
	errHTML := ""
	if errMsg != "" {
		errHTML = `<div class="err" role="alert">` + html.EscapeString(errMsg) + `</div>`
	}
	page := `<!doctype html>
<html lang="es">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Sitio protegido · Protección básica</title>
<style>
  *{box-sizing:border-box}
  body{margin:0;min-height:100vh;display:grid;place-items:center;padding:20px;font-family:"Segoe UI",system-ui,sans-serif;background:linear-gradient(160deg,#dff3ff 0%,#eef9ff 48%,#d2f0df 100%);color:#102a43}
  .card{width:100%;max-width:420px;background:rgba(255,255,255,.88);border:1px solid rgba(255,255,255,.95);border-radius:16px;box-shadow:0 16px 40px rgba(15,61,94,.16),inset 0 1px 0 #fff;padding:24px}
  .badge{display:inline-block;padding:4px 10px;border-radius:999px;font-size:12px;font-weight:700;color:#0b5d8a;background:linear-gradient(180deg,#e9f7ff,#cdeeff);border:1px solid #9bd3f4;margin-bottom:10px}
  h1{margin:0 0 8px;font-size:21px;color:#0f2f4c}
  p{margin:0 0 14px;font-size:14px;line-height:1.45;color:#33536d}
  label{display:block;font-size:13px;font-weight:600;margin-bottom:6px;color:#123859}
  input[type=password]{width:100%;padding:10px 12px;border-radius:9px;border:1px solid #8eb8d6;font-size:15px;outline:none;background:#fff}
  input[type=password]:focus{border-color:#0f82c4;box-shadow:0 0 0 3px rgba(15,130,196,.18)}
  button{margin-top:14px;width:100%;padding:11px 16px;border-radius:10px;border:1px solid #167346;background:linear-gradient(180deg,#59d185 0%,#28a45c 52%,#1f8e4d 100%);color:#fff;font-weight:700;font-size:15px;cursor:pointer;box-shadow:0 3px 8px rgba(31,142,77,.25),inset 0 1px 0 rgba(255,255,255,.55)}
  button:hover{filter:brightness(1.04)}
  .err{margin:0 0 12px;padding:10px 12px;border-radius:9px;background:#fff1f0;border:1px solid #f4a4a0;color:#9b1c1c;font-size:13px;font-weight:600}
  .note{margin-top:14px;padding:10px 12px;border-radius:9px;background:#f0f7fc;border:1px solid #cfe4f5;font-size:12px;color:#3c5b74;line-height:1.4}
</style>
</head>
<body>
  <main class="card">
    <span class="badge">Protección básica</span>
    <h1>Ingresá la contraseña</h1>
    <p>Este sitio está resguardado con una contraseña compartida antes de mostrar su contenido.</p>
    ` + errHTML + `
    <form method="post" action="` + authLoginPath + `">
      <input type="hidden" name="next" value="` + html.EscapeString(nextPath) + `">
      <label for="pw">Contraseña del sitio</label>
      <input id="pw" name="password" type="password" autocomplete="current-password" required autofocus>
      <button type="submit">Entrar al sitio</button>
    </form>
    <div class="note">
      Aviso: esta función ofrece <strong>protección básica</strong>, no seguridad fuerte. Quien tenga la contraseña puede reenviarla a otras personas.
    </div>
  </main>
</body>
</html>`
	_, _ = w.Write([]byte(page))
}
