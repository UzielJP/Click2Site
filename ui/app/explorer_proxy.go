package app

import (
	"crypto/subtle"
	"net/http"
	"net/url"
	"strings"
)

// registerExplorerAndShareProxy monta los endpoints /api/explorer/*, /api/share/*,
// /api/packs/*, /api/yjs/*, /api/sites/users*, /api/qr, /explorer-file y /packs-serve/*
// reenviándolos al demonio en 127.0.0.1 vía ui/bridge (respetando BA-3: ui/ no importa internal/).
func (s *Server) registerExplorerAndShareProxy(mux, apiMux *http.ServeMux) {
	proxyStripAPI := func(w http.ResponseWriter, r *http.Request) {
		sub := strings.TrimPrefix(r.URL.Path, "/api")
		if err := s.Client.ProxyDaemon(r.Context(), w, r, sub); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		}
	}
	apiMux.HandleFunc("/api/explorer/", proxyStripAPI)
	apiMux.HandleFunc("/api/share/", proxyStripAPI)
	apiMux.HandleFunc("/api/packs/", proxyStripAPI)
	apiMux.HandleFunc("/api/yjs/", proxyStripAPI)
	apiMux.HandleFunc("/api/sites/users", proxyStripAPI)
	apiMux.HandleFunc("/api/sites/users/", proxyStripAPI)
	apiMux.HandleFunc("/api/qr", func(w http.ResponseWriter, r *http.Request) {
		if err := s.Client.ProxyDaemon(r.Context(), w, r, "/qr"); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		}
	})

	// /explorer-file sirve archivos locales en <img>, <audio>, <video> y <iframe sandbox>
	// exigiendo token de sesión (?t=<uiToken> o cabecera X-UI-Token) para bloquear CSRF/hotlink.
	mux.HandleFunc("/explorer-file", func(w http.ResponseWriter, r *http.Request) {
		tok := r.Header.Get("X-UI-Token")
		if tok == "" {
			tok = r.URL.Query().Get("t")
		}
		if subtle.ConstantTimeCompare([]byte(tok), []byte(s.token)) != 1 {
			http.Error(w, "token inválido", http.StatusUnauthorized)
			return
		}
		// Eliminar el token de la query antes de reenviar al demonio.
		q := r.URL.Query()
		q.Del("t")
		clone := r.Clone(r.Context())
		u := *r.URL
		u.RawQuery = q.Encode()
		clone.URL = &u
		if err := s.Client.ProxyDaemon(r.Context(), w, clone, "/explorer/file"); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
		}
	})

	// /qr-image permite descargar/mostrar un QR directamente en <img> o <a> con token UI.
	mux.HandleFunc("/qr-image", func(w http.ResponseWriter, r *http.Request) {
		tok := r.Header.Get("X-UI-Token")
		if tok == "" {
			tok = r.URL.Query().Get("t")
		}
		if subtle.ConstantTimeCompare([]byte(tok), []byte(s.token)) != 1 {
			http.Error(w, "token inválido", http.StatusUnauthorized)
			return
		}
		q := url.Values{}
		q.Set("text", r.URL.Query().Get("text"))
		if fmtVal := r.URL.Query().Get("format"); fmtVal != "" {
			q.Set("format", fmtVal)
		}
		clone := r.Clone(r.Context())
		u := *r.URL
		u.RawQuery = q.Encode()
		clone.URL = &u
		if err := s.Client.ProxyDaemon(r.Context(), w, clone, "/qr"); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
		}
	})

	// /explorer-cbz-page sirve imágenes de páginas de cómic .cbz con token UI.
	mux.HandleFunc("/explorer-cbz-page", func(w http.ResponseWriter, r *http.Request) {
		tok := r.Header.Get("X-UI-Token")
		if tok == "" {
			tok = r.URL.Query().Get("t")
		}
		if subtle.ConstantTimeCompare([]byte(tok), []byte(s.token)) != 1 {
			http.Error(w, "token inválido", http.StatusUnauthorized)
			return
		}
		q := r.URL.Query()
		q.Del("t")
		clone := r.Clone(r.Context())
		u := *r.URL
		u.RawQuery = q.Encode()
		clone.URL = &u
		if err := s.Client.ProxyDaemon(r.Context(), w, clone, "/explorer/ebook/cbz/page"); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
		}
	})

	// /explorer-office-pdf sirve el PDF cacheado del puente local LibreOffice con token UI.
	mux.HandleFunc("/explorer-office-pdf", func(w http.ResponseWriter, r *http.Request) {
		tok := r.Header.Get("X-UI-Token")
		if tok == "" {
			tok = r.URL.Query().Get("t")
		}
		if subtle.ConstantTimeCompare([]byte(tok), []byte(s.token)) != 1 {
			http.Error(w, "token inválido", http.StatusUnauthorized)
			return
		}
		q := r.URL.Query()
		q.Del("t")
		clone := r.Clone(r.Context())
		u := *r.URL
		u.RawQuery = q.Encode()
		clone.URL = &u
		if err := s.Client.ProxyDaemon(r.Context(), w, clone, "/explorer/docs/office-pdf"); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
		}
	})

	// /packs-serve/<id>/<file> sirve archivos de packs opcionales verificados con token UI
	// (?t=, X-UI-Token o cookie HttpOnly SameSite=Strict emitida tras autenticar ?t=)
	// preservando CSP cero-CDN, nosniff, Brotli y COOP/COEP para módulos en <iframe>/<script>/Worker.
	mux.HandleFunc("/packs-serve/", func(w http.ResponseWriter, r *http.Request) {
		tok := r.Header.Get("X-UI-Token")
		fromExplicit := tok != ""
		if tok == "" {
			if qTok := r.URL.Query().Get("t"); qTok != "" {
				tok = qTok
				fromExplicit = true
			} else if c, err := r.Cookie("suiso_pack_tok"); err == nil && c.Value != "" {
				sfs := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")))
				if sfs != "" && sfs != "same-origin" && sfs != "none" {
					http.Error(w, "origen no permitido", http.StatusForbidden)
					return
				}
				tok = c.Value
			}
		}
		if subtle.ConstantTimeCompare([]byte(tok), []byte(s.token)) != 1 {
			http.Error(w, "token inválido", http.StatusUnauthorized)
			return
		}
		if fromExplicit {
			http.SetCookie(w, &http.Cookie{
				Name:     "suiso_pack_tok",
				Value:    s.token,
				Path:     "/packs-serve/",
				HttpOnly: true,
				SameSite: http.SameSiteStrictMode,
			})
		}
		q := r.URL.Query()
		q.Del("t")
		clone := r.Clone(r.Context())
		u := *r.URL
		u.RawQuery = q.Encode()
		clone.URL = &u
		daemonPath := "/packs/serve/" + strings.TrimPrefix(r.URL.Path, "/packs-serve/")
		if err := s.Client.ProxyDaemon(r.Context(), w, clone, daemonPath); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
		}
	})
}
