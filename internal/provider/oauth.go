package provider

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Client IDs públicos opcionales inyectables al compilar vía -ldflags (o por
// variable de entorno CLICK2SITE_OAUTH_CLIENT_ID_<PROVEEDOR>). Son públicos
// (PKCE sin Client Secret) y si están vacíos el flujo de token pegado/Template
// URL funciona igualmente sin registrar ninguna app central.
var (
	DefaultNetlifyOAuthClientID    = ""
	DefaultCloudflareOAuthClientID = ""
	DefaultVercelOAuthClientID     = ""
)

// DefaultOAuthCallbackPorts son puertos loopback fijos recomendados al registrar
// redirect_uris estrictos (`http://127.0.0.1:<puerto>/callback`) en clientes
// OAuth públicos de Cloudflare, Vercel o Netlify.
var DefaultOAuthCallbackPorts = []int{48731, 48732, 48733}

// OAuthConfig configura el flujo opcional de conexión por navegador OAuth 2.0 +
// PKCE usando un servidor efímero estrictamente en 127.0.0.1 (R1, Hito 9 · HE-6).
// La app nunca ve ni guarda las credenciales del proveedor (p. ej. login con Google):
// únicamente recibe el código OAuth y guarda el token resultante en CS-1.
type OAuthConfig struct {
	Provider      string
	ClientID      string
	AuthorizeURL  string
	TokenURL      string
	Scopes        string
	CallbackPorts []int // puertos loopback preferidos en 127.0.0.1 (vacío => puerto efímero :0)
	HTTPClient    *http.Client
}

// OAuthTokenResult contiene el token obtenido en el intercambio OAuth 2.0 + PKCE.
type OAuthTokenResult struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token,omitempty"`
	TokenType    string `json:"token_type,omitempty"`
	ExpiresIn    int    `json:"expires_in,omitempty"`
}

// ResolveOAuthClientID devuelve el Client ID efectivo: explícito, variable de
// entorno o compilado con -ldflags.
func ResolveOAuthClientID(providerName, explicit string) string {
	if s := strings.TrimSpace(explicit); s != "" {
		return s
	}
	switch CanonicalName(providerName) {
	case "netlify":
		if v := strings.TrimSpace(os.Getenv("CLICK2SITE_OAUTH_CLIENT_ID_NETLIFY")); v != "" {
			return v
		}
		return strings.TrimSpace(DefaultNetlifyOAuthClientID)
	case "cloudflare-workers":
		if v := strings.TrimSpace(os.Getenv("CLICK2SITE_OAUTH_CLIENT_ID_CLOUDFLARE")); v != "" {
			return v
		}
		return strings.TrimSpace(DefaultCloudflareOAuthClientID)
	case "vercel":
		if v := strings.TrimSpace(os.Getenv("CLICK2SITE_OAUTH_CLIENT_ID_VERCEL")); v != "" {
			return v
		}
		return strings.TrimSpace(DefaultVercelOAuthClientID)
	default:
		return ""
	}
}

// HasBuiltInOAuthClient indica si hay un Client ID público ya configurado para
// ofrecer conexión directa por navegador en 1 clic sin pedir Client ID al usuario.
func HasBuiltInOAuthClient(providerName string) bool {
	return ResolveOAuthClientID(providerName, "") != ""
}

// NetlifyOAuthConfig devuelve los endpoints oficiales de OAuth 2.0 + PKCE para Netlify.
func NetlifyOAuthConfig(clientID string) OAuthConfig {
	return OAuthConfig{
		Provider:      "netlify",
		ClientID:      ResolveOAuthClientID("netlify", clientID),
		AuthorizeURL:  "https://app.netlify.com/authorize",
		TokenURL:      "https://api.netlify.com/oauth/token",
		CallbackPorts: append([]int(nil), DefaultOAuthCallbackPorts...),
		HTTPClient:    defaultHTTPClient(),
	}
}

// CloudflareOAuthConfig devuelve los endpoints oficiales de Self-Managed OAuth
// Clients de Cloudflare (Authorization Code + PKCE S256, token_endpoint_auth_method=none).
// Nota: para terceros requiere promover el cliente a Público verificando un dominio por DNS TXT.
func CloudflareOAuthConfig(clientID string) OAuthConfig {
	return OAuthConfig{
		Provider:      "cloudflare-workers",
		ClientID:      ResolveOAuthClientID("cloudflare-workers", clientID),
		AuthorizeURL:  "https://dash.cloudflare.com/oauth2/auth",
		TokenURL:      "https://dash.cloudflare.com/oauth2/token",
		Scopes:        "workers-platform.read workers-platform.write account:read offline_access",
		CallbackPorts: append([]int(nil), DefaultOAuthCallbackPorts...),
		HTTPClient:    defaultHTTPClient(),
	}
}

// VercelOAuthConfig devuelve los endpoints oficiales de Sign in with Vercel (OAuth 2.0 + PKCE S256).
func VercelOAuthConfig(clientID string) OAuthConfig {
	return OAuthConfig{
		Provider:      "vercel",
		ClientID:      ResolveOAuthClientID("vercel", clientID),
		AuthorizeURL:  "https://vercel.com/oauth/authorize",
		TokenURL:      "https://api.vercel.com/login/oauth/token",
		Scopes:        "openid email profile offline_access",
		CallbackPorts: append([]int(nil), DefaultOAuthCallbackPorts...),
		HTTPClient:    defaultHTTPClient(),
	}
}

// OAuthConfigFor devuelve la configuración OAuth 2.0 + PKCE para el proveedor indicado.
func OAuthConfigFor(providerName, clientID string) (OAuthConfig, error) {
	switch CanonicalName(providerName) {
	case "netlify":
		return NetlifyOAuthConfig(clientID), nil
	case "cloudflare-workers":
		return CloudflareOAuthConfig(clientID), nil
	case "vercel":
		return VercelOAuthConfig(clientID), nil
	default:
		return OAuthConfig{}, &ProviderError{
			Provider: providerName,
			Code:     ErrCodeUnsupported,
			Message:  fmt.Sprintf("el proveedor %q no soporta OAuth en Click2Site; usá el flujo con token pegado", providerName),
		}
	}
}

// OAuthSession representa un servidor loopback 127.0.0.1 temporal con PKCE y
// estado aleatorio que se apaga automáticamente al recibir la respuesta o al
// cancelarse el contexto.
type OAuthSession struct {
	AuthorizeURL string
	RedirectURI  string
	State        string
	CodeVerifier string

	cfg    OAuthConfig
	ln     net.Listener
	srv    *http.Server
	resCh  chan oauthCallbackResult
	closed sync.Once
}

type oauthCallbackResult struct {
	code string
	err  error
}

// StartOAuthPKCE inicia un servidor temporal exclusivamente en 127.0.0.1:0,
// genera `state` y `code_verifier`/`code_challenge` (S256) y devuelve la URL
// de autorización para abrir en el navegador del usuario.
func StartOAuthPKCE(cfg OAuthConfig) (*OAuthSession, error) {
	if strings.TrimSpace(cfg.ClientID) == "" {
		return nil, &ProviderError{
			Provider: cfg.Provider,
			Code:     ErrCodeUnsupported,
			Message:  "OAuth requiere un Client ID registrado para este proveedor; podés usar el flujo de token pegado en cualquier momento",
		}
	}
	if cfg.AuthorizeURL == "" || cfg.TokenURL == "" {
		return nil, &ProviderError{Provider: cfg.Provider, Code: ErrCodeUnsupported, Message: "endpoints OAuth incompletos"}
	}

	verifier, challenge, err := generatePKCE()
	if err != nil {
		return nil, err
	}
	stateBuf := make([]byte, 16)
	if _, err := rand.Read(stateBuf); err != nil {
		return nil, err
	}
	state := hex.EncodeToString(stateBuf)

	// R1: escuchar estrictamente en 127.0.0.1 (probando puertos fijos si se
	// especificaron para cumplir redirect_uris estrictas, con fallback a :0).
	ln, err := listenLoopbackOAuth(cfg.CallbackPorts)
	if err != nil {
		return nil, err
	}
	redirectURI := "http://" + ln.Addr().String() + "/callback"

	u, err := url.Parse(cfg.AuthorizeURL)
	if err != nil {
		ln.Close()
		return nil, err
	}
	q := u.Query()
	q.Set("client_id", cfg.ClientID)
	q.Set("response_type", "code")
	q.Set("redirect_uri", redirectURI)
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	if cfg.Scopes != "" {
		q.Set("scope", cfg.Scopes)
	}
	u.RawQuery = q.Encode()

	sess := &OAuthSession{
		AuthorizeURL: u.String(),
		RedirectURI:  redirectURI,
		State:        state,
		CodeVerifier: verifier,
		cfg:          cfg,
		ln:           ln,
		resCh:        make(chan oauthCallbackResult, 1),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/callback", sess.handleCallback)
	sess.srv = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() { _ = sess.srv.Serve(ln) }()
	return sess, nil
}

func (s *OAuthSession) handleCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	gotState := q.Get("state")
	if subtle.ConstantTimeCompare([]byte(gotState), []byte(s.State)) != 1 {
		http.Error(w, "Estado OAuth inválido.", http.StatusBadRequest)
		s.deliver(oauthCallbackResult{err: &ProviderError{
			Provider: s.cfg.Provider,
			Code:     ErrCodeAuthInvalid,
			Message:  "el parámetro state de OAuth no coincide (solicitud rechazada)",
		}})
		return
	}
	if errParam := q.Get("error"); errParam != "" {
		http.Error(w, "Conexión cancelada.", http.StatusBadRequest)
		s.deliver(oauthCallbackResult{err: &ProviderError{
			Provider: s.cfg.Provider,
			Code:     ErrCodeAuthInvalid,
			Message:  "autorización OAuth rechazada: " + errParam,
		}})
		return
	}
	code := strings.TrimSpace(q.Get("code"))
	if code == "" {
		http.Error(w, "Falta el código de autorización.", http.StatusBadRequest)
		s.deliver(oauthCallbackResult{err: &ProviderError{
			Provider: s.cfg.Provider,
			Code:     ErrCodeAuthInvalid,
			Message:  "el proveedor no devolvió código de autorización",
		}})
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, "<!doctype html><html lang='es'><body style='font-family:Segoe UI,sans-serif;padding:32px;text-align:center'><h2>¡Listo! Ya podés cerrar esta pestaña</h2><p>Volvé a Click2Site para terminar de guardar tu conexión de forma segura.</p></body></html>")
	s.deliver(oauthCallbackResult{code: code})
}

func (s *OAuthSession) deliver(res oauthCallbackResult) {
	select {
	case s.resCh <- res:
	default:
	}
}

// WaitAndExchange espera el callback del navegador, apaga el servidor 127.0.0.1
// inmediatamente y canjea el código + code_verifier por el access_token.
func (s *OAuthSession) WaitAndExchange(ctx context.Context) (string, error) {
	res, err := s.WaitAndExchangeFull(ctx)
	if err != nil {
		return "", err
	}
	return res.AccessToken, nil
}

// WaitAndExchangeFull espera el callback del navegador, apaga el servidor 127.0.0.1
// y devuelve el paquete de tokens OAuth (incluyendo refresh_token si el proveedor lo emite).
func (s *OAuthSession) WaitAndExchangeFull(ctx context.Context) (*OAuthTokenResult, error) {
	defer s.Close()

	var cb oauthCallbackResult
	select {
	case cb = <-s.resCh:
	case <-ctx.Done():
		return nil, &ProviderError{Provider: s.cfg.Provider, Code: ErrCodeNetwork, Message: "se agotó el tiempo esperando la respuesta del navegador", Cause: ctx.Err()}
	}
	if cb.err != nil {
		return nil, cb.err
	}

	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("client_id", s.cfg.ClientID)
	form.Set("code", cb.code)
	form.Set("redirect_uri", s.RedirectURI)
	form.Set("code_verifier", s.CodeVerifier)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, &ProviderError{Provider: s.cfg.Provider, Code: ErrCodeNetwork, Message: err.Error(), Cause: err}
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	hc := s.cfg.HTTPClient
	if hc == nil {
		hc = defaultHTTPClient()
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, &ProviderError{Provider: s.cfg.Provider, Code: ErrCodeNetwork, Message: "error de red canjeando código OAuth", Cause: err}
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return nil, mapHTTPError(s.cfg.Provider, resp.StatusCode, data)
	}
	var tok OAuthTokenResult
	if err := json.Unmarshal(data, &tok); err != nil || strings.TrimSpace(tok.AccessToken) == "" {
		return nil, &ProviderError{Provider: s.cfg.Provider, Code: ErrCodeAuthInvalid, Message: "el proveedor no devolvió access_token válido"}
	}
	tok.AccessToken = strings.TrimSpace(tok.AccessToken)
	tok.RefreshToken = strings.TrimSpace(tok.RefreshToken)
	return &tok, nil
}

func listenLoopbackOAuth(ports []int) (net.Listener, error) {
	for _, p := range ports {
		if p <= 0 || p > 65535 {
			continue
		}
		if ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(p)); err == nil {
			return ln, nil
		}
	}
	return net.Listen("tcp", "127.0.0.1:0")
}

// Close detiene el servidor temporal en 127.0.0.1.
func (s *OAuthSession) Close() {
	s.closed.Do(func() {
		shCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = s.srv.Shutdown(shCtx)
		_ = s.ln.Close()
	})
}

func generatePKCE() (verifier, challenge string, err error) {
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return "", "", err
	}
	verifier = base64.RawURLEncoding.EncodeToString(buf)
	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])
	return verifier, challenge, nil
}
