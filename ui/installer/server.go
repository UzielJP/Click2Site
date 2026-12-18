package installer

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"click2site-ui/app"
)

// WizardServer sirve el instalador visual de 5 pasos con barra lateral azul (PDF 1 págs. 2–7)
// o el desinstalador visual con ícono rojo, estrictamente en 127.0.0.1 con token de sesión.
type WizardServer struct {
	Mode           string // "install" o "uninstall"
	Version        string
	PayloadTarGz   []byte
	AppIconPNG     []byte // ícono azul globo+cursor (para barra lateral del instalador)
	IconPNG        []byte // ícono verde (setup) o rojo (uninstall)
	IconICO        []byte
	DefaultDir     string
	SkipOSRegister bool
	PickFn         func(context.Context) (string, error)
	OnQuit         func()

	token string
	ln    net.Listener
	srv   *http.Server

	mu         sync.Mutex
	pickMu     sync.Mutex
	pickActive bool
	lastAct    atomic.Int64
	installing bool
	events     []ProgressEvent
	installErr string
	done       bool
	targetUsed string
}

func (s *WizardServer) TouchActivity() {
	s.lastAct.Store(time.Now().UnixNano())
}

func (s *WizardServer) LastActivity() time.Time {
	ns := s.lastAct.Load()
	if ns == 0 {
		return time.Time{}
	}
	return time.Unix(0, ns)
}

// NewWizardServer crea un servidor local para el asistente visual de instalación/desinstalación.
func NewWizardServer(mode, version string, payload []byte) (*WizardServer, error) {
	if mode != "install" && mode != "uninstall" {
		mode = "install"
	}
	if version == "" {
		version = "1.0.0"
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	return &WizardServer{
		Mode:         mode,
		Version:      version,
		PayloadTarGz: payload,
		DefaultDir:   DefaultInstallDir(),
		PickFn:       app.PickFolder,
		token:        hex.EncodeToString(buf),
	}, nil
}

func (s *WizardServer) Token() string { return s.token }

func (s *WizardServer) Listen() (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	s.ln = ln
	s.srv = &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
	}
	return "http://" + ln.Addr().String(), nil
}

func (s *WizardServer) Serve() error {
	if s.srv == nil || s.ln == nil {
		return errors.New("installer: llamá a Listen() antes de Serve()")
	}
	return s.srv.Serve(s.ln)
}

func (s *WizardServer) Shutdown(ctx context.Context) error {
	if s.srv == nil {
		return nil
	}
	return s.srv.Shutdown(ctx)
}

func (s *WizardServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("hb") == "1" {
			s.TouchActivity()
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
	mux.HandleFunc("/app-icon-256.png", func(w http.ResponseWriter, r *http.Request) {
		raw := s.AppIconPNG
		if len(raw) == 0 {
			raw = s.IconPNG
		}
		if len(raw) == 0 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(raw)
	})
	mux.HandleFunc("/icon-256.png", func(w http.ResponseWriter, r *http.Request) {
		if len(s.IconPNG) == 0 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(s.IconPNG)
	})
	mux.HandleFunc("/icon.ico", func(w http.ResponseWriter, r *http.Request) {
		if len(s.IconICO) == 0 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "image/x-icon")
		_, _ = w.Write(s.IconICO)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			http.NotFound(w, r)
			return
		}
		cfg, _ := json.Marshal(map[string]any{
			"token":          s.token,
			"mode":           s.Mode,
			"version":        s.Version,
			"defaultDir":     s.DefaultDir,
			"os":             runtime.GOOS,
			"openWithGroups": OpenWithGroups(),
			"defaultAppsUri": WindowsDefaultAppsURI,
		})
		page := bytes.Replace([]byte(wizardHTML), []byte("/*__CFG__*/"), []byte("window.__SETUP_CFG__="+string(cfg)+";"), 1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(page)
	})

	apiMux := http.NewServeMux()
	apiMux.HandleFunc("/api/pick-folder", s.handlePickFolder)
	apiMux.HandleFunc("/api/install", s.handleInstall)
	apiMux.HandleFunc("/api/progress", s.handleProgress)
	apiMux.HandleFunc("/api/finish", s.handleFinish)
	apiMux.HandleFunc("/api/uninstall", s.handleUninstall)
	apiMux.HandleFunc("/api/open-default-apps", s.handleOpenDefaultApps)
	apiMux.HandleFunc("/api/close", s.handleClose)

	mux.Handle("/api/", s.requireToken(apiMux))
	return s.requireLoopbackHost(mux)
}

func (s *WizardServer) requireLoopbackHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "" {
			h, _, err := net.SplitHostPort(r.Host)
			if err != nil {
				h = r.Host
			}
			if h != "127.0.0.1" && h != "localhost" && h != "::1" {
				http.Error(w, "host no permitido", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *WizardServer) requireToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-UI-Token") != s.token {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "no autorizado"})
			return
		}
		s.TouchActivity()
		next.ServeHTTP(w, r)
	})
}

func (s *WizardServer) handlePickFolder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	s.pickMu.Lock()
	if s.pickActive {
		s.pickMu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"busy": true, "cancelled": true})
		return
	}
	s.pickActive = true
	s.pickMu.Unlock()
	defer func() {
		s.pickMu.Lock()
		s.pickActive = false
		s.pickMu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	dir, err := s.PickFn(ctx)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"cancelled": true})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"folder": dir})
}

func (s *WizardServer) handleInstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req Options
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "opciones inválidas"})
		return
	}
	if strings.TrimSpace(req.TargetDir) == "" {
		req.TargetDir = s.DefaultDir
	}
	req.Version = s.Version
	if s.SkipOSRegister {
		req.SkipOSRegister = true
	}

	s.mu.Lock()
	if s.installing {
		s.mu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]any{"error": "ya hay una instalación en curso"})
		return
	}
	s.installing = true
	s.done = false
	s.installErr = ""
	s.events = nil
	s.targetUsed = req.TargetDir
	s.mu.Unlock()

	go func() {
		err := RunInstall(s.PayloadTarGz, req, func(ev ProgressEvent) {
			s.mu.Lock()
			// Actualizar el último paso si coincide el ID, para que pase de "running" a "ok" sin duplicar filas.
			updated := false
			for i := range s.events {
				if s.events[i].Step == ev.Step {
					s.events[i] = ev
					updated = true
					break
				}
			}
			if !updated {
				s.events = append(s.events, ev)
			}
			s.mu.Unlock()
		})
		s.mu.Lock()
		s.installing = false
		if err != nil {
			s.installErr = err.Error()
		} else {
			s.done = true
		}
		s.mu.Unlock()
	}()

	writeJSON(w, http.StatusOK, map[string]any{"started": true, "targetDir": req.TargetDir})
}

func (s *WizardServer) handleProgress(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"installing": s.installing,
		"done":       s.done,
		"error":      s.installErr,
		"events":     s.events,
		"targetDir":  s.targetUsed,
	})
}

func (s *WizardServer) handleFinish(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Launch    bool `json:"launch"`
		OpenGuide bool `json:"openGuide"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<14)).Decode(&req)

	s.mu.Lock()
	target := s.targetUsed
	s.mu.Unlock()
	if target == "" {
		target = s.DefaultDir
	}
	if req.Launch && !s.SkipOSRegister {
		_ = LaunchInstalledApp(target, req.OpenGuide)
	}
	writeJSON(w, http.StatusOK, map[string]any{"closing": true})
	s.quitSoon()
}

func (s *WizardServer) handleUninstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		RemoveUserData bool `json:"removeUserData"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<14)).Decode(&req)
	if err := RunUninstall(s.DefaultDir, req.RemoveUserData, s.SkipOSRegister); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"uninstalled": true})
}

func (s *WizardServer) handleOpenDefaultApps(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	if !s.SkipOSRegister {
		if err := OpenDefaultAppsSettings(); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"opened": true, "uri": WindowsDefaultAppsURI})
}

func (s *WizardServer) handleClose(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"closing": true})
	s.quitSoon()
}

func (s *WizardServer) quitSoon() {
	if s.OnQuit != nil {
		go func() {
			time.Sleep(180 * time.Millisecond)
			s.OnQuit()
		}()
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// wizardHTML replica fielmente el instalador visual de 5 pasos con barra lateral azul (PDF 1 págs. 2–7)
// y el desinstalador visual con ícono rojo (PDF 1 pág. 1), sin CMD y sin dependencias externas.
const wizardHTML = `<!doctype html>
<html lang="es">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Instalación de Fischglas (Click2Site)</title>
<link rel="icon" type="image/x-icon" href="/icon.ico">
<link rel="icon" type="image/png" href="/icon-256.png">
<style>
  *{box-sizing:border-box}
  html,body{margin:0;height:100%;font-family:"Segoe UI",-apple-system,BlinkMacSystemFont,Arial,sans-serif;color:#22354a}
  body{
    background:
      radial-gradient(ellipse 75% 45% at 15% 100%,rgba(169,224,168,.92),transparent 70%),
      radial-gradient(ellipse 70% 45% at 88% 98%,rgba(168,225,178,.86),transparent 70%),
      radial-gradient(ellipse 100% 65% at 50% 0%,#3794e5 0%,#67b9f7 45%,#a9dbfc 80%,#dbf2ff 100%);
    display:flex;align-items:center;justify-content:center;padding:14px;
  }
  .hidden{display:none!important}
  .win{
    width:100%;max-width:780px;min-height:530px;display:flex;flex-direction:column;
    border-radius:14px;background:rgba(255,255,255,.78);border:1.5px solid rgba(255,255,255,.95);
    box-shadow:0 20px 48px rgba(11,56,112,.30);overflow:hidden;
  }
  .win.compact{max-width:540px;min-height:380px}
  .hdr{
    padding:9px 14px;display:flex;align-items:center;justify-content:space-between;gap:10px;
    background:linear-gradient(180deg,#f0f8ff 0%,#d1e7fc 50%,#bddcf9 52%,#d6ebfd 100%);
    border-bottom:1px solid #9dc0e3;
  }
  .hdr-left{display:flex;align-items:center;gap:8px}
  .hdr-left img{width:20px;height:20px;border-radius:4px}
  .hdr-title{font-size:.92rem;font-weight:700;color:#10355f;text-shadow:0 1px 0 rgba(255,255,255,.85)}
  .win-x{
    width:42px;height:22px;border-radius:6px;border:1px solid #a01f12;color:#fff;font-weight:700;font-size:.82rem;cursor:pointer;
    background:linear-gradient(180deg,#ff9486 0%,#df3b28 48%,#c42111 52%,#e44b39 100%);
    box-shadow:inset 0 1px 1px rgba(255,255,255,.72);
  }
  .win-x:hover{filter:brightness(1.06)}

  /* Diseño de 2 columnas del PDF 1 (págs. 2–7) */
  .split{flex:1;display:grid;grid-template-columns:225px minmax(0,1fr);background:#ffffff}
  .side{
    background:linear-gradient(180deg,#3d9df2 0%,#1d6fcd 48%,#0e4897 100%);
    color:#ffffff;padding:24px 20px;display:flex;flex-direction:column;gap:18px;
    border-right:1px solid #0e4a98;
  }
  .side-brand{display:flex;flex-direction:column;align-items:flex-start;gap:10px}
  .side-brand img{width:76px;height:76px;border-radius:16px;filter:drop-shadow(0 6px 12px rgba(7,36,82,.42))}
  .side-wordmark{font-size:1.58rem;font-weight:500;letter-spacing:-.02em;color:#ffffff}
  .side-wordmark .two{color:#ff9b2e;font-weight:700}
  .side-wordmark .site{color:#d3ecff}
  .steps{list-style:none;margin:8px 0 0;padding:0;display:flex;flex-direction:column;gap:13px}
  .step-it{display:flex;align-items:center;gap:11px;font-size:.95rem;color:rgba(224,242,255,.82);font-weight:500}
  .step-it.active{color:#ffffff;font-weight:700}
  .step-it.done{color:#e6f6ff}
  .s-orb{
    width:24px;height:24px;border-radius:50%;display:inline-grid;place-items:center;font-size:.78rem;font-weight:700;flex-shrink:0;
    background:rgba(255,255,255,.22);border:1px solid rgba(255,255,255,.35);color:#ffffff;
  }
  .step-it.active .s-orb{
    background:linear-gradient(180deg,#ffc566 0%,#e56e0c 100%);border-color:#fff2d6;
    box-shadow:0 2px 6px rgba(0,0,0,.28),inset 0 1px 1px rgba(255,255,255,.75);
  }
  .step-it.done .s-orb{
    background:linear-gradient(180deg,#92e663 0%,#34a516 100%);border-color:#d8f8c4;
    box-shadow:inset 0 1px 1px rgba(255,255,255,.8);
  }

  .pane{padding:28px 30px 22px;display:flex;flex-direction:column;gap:15px}
  h1{margin:0;font-size:1.68rem;font-weight:500;color:#0e3866;line-height:1.2}
  .sub{margin:-8px 0 0;font-size:.94rem;color:#5a7087}
  p{margin:0;font-size:.94rem;color:#2c4257;line-height:1.5}

  .callout-yellow{
    background:linear-gradient(180deg,#fffce2 0%,#fef0a7 100%);border:1px solid #d9bd4f;
    border-radius:10px;padding:12px 15px;font-size:.91rem;color:#3d3006;
  }
  .callout-blue{
    background:linear-gradient(180deg,#edf6ff 0%,#dceefe 100%);border:1px solid #9bc0e6;
    border-radius:10px;padding:12px 15px;font-size:.9rem;color:#173b61;
  }
  .callout-err{
    background:linear-gradient(180deg,#fff3f1 0%,#fde1dd 100%);border:1px solid #df8c83;
    border-radius:10px;padding:11px 14px;color:#6b1a12;font-size:.9rem;
  }

  .rules-box{
    border:1px solid #bccfe2;border-radius:11px;padding:14px 16px;background:#fafdff;
    max-height:215px;overflow:auto;display:flex;flex-direction:column;gap:11px;
  }
  .rules-box strong{display:block;color:#0e3866;font-size:.92rem;margin-bottom:2px}
  .rules-box span{font-size:.89rem;color:#395169}
  .link{background:none;border:0;padding:0;color:#1966c4;font:inherit;font-size:.89rem;text-decoration:underline;cursor:pointer;text-align:left}

  .path-row{display:flex;gap:8px;align-items:center}
  .path-row input{flex:1;padding:9px 12px;border-radius:9px;border:1px solid #a9bfd4;font-size:.93rem;color:#1c344d}
  .opt-list{display:flex;flex-direction:column;gap:12px;margin-top:2px}
  .opt{display:flex;align-items:flex-start;gap:10px;cursor:pointer}
  .opt input{width:18px;height:18px;margin-top:2px;accent-color:#1c77e0;flex-shrink:0}
  .opt strong{display:block;font-size:.93rem;color:#123760}
  .opt small{display:block;font-size:.83rem;color:#5a7087;margin-top:1px}
  .opt .tag-opt{font-weight:400;color:#5a7087}

  /* Tabla resumen Paso 4A (Pág. 5) */
  .sum-table{width:100%;border-collapse:separate;border-spacing:0;border:1px solid #c5d7e8;border-radius:11px;overflow:hidden;font-size:.91rem}
  .sum-table tr:nth-child(even){background:#f5f9fd}
  .sum-table td{padding:10px 14px;border-bottom:1px solid #e1ebf4}
  .sum-table tr:last-child td{border-bottom:0}
  .sum-table td:first-child{color:#4d657d;width:48%}
  .sum-table td:last-child{font-weight:700;color:#11365e;word-break:break-all}

  /* Barra de progreso verde rayada animada estilo Frutiger Aero / Vista (Pág. 6) */
  .pbar-wrap{
    height:24px;border-radius:999px;background:linear-gradient(180deg,#dbe5ef 0%,#eef4f9 100%);
    border:1px solid #9fb6cc;overflow:hidden;padding:2px;box-shadow:inset 0 1px 3px rgba(0,0,0,.14);
  }
  @keyframes stripes{from{background-position:0 0,0 0}to{background-position:36px 0,0 0}}
  .pbar-green{
    height:100%;width:12%;border-radius:999px;transition:width .28s ease;
    background-image:
      repeating-linear-gradient(-45deg,rgba(255,255,255,.32) 0 10px,rgba(255,255,255,0) 10px 20px),
      linear-gradient(180deg,#9cf06e 0%,#48bd26 48%,#2f9e13 52%,#5dd438 100%);
    background-size:36px 36px,100% 100%;
    animation:stripes 1.1s linear infinite;
    box-shadow:inset 0 1px 1px rgba(255,255,255,.8);
  }
  .prog-steps{display:flex;flex-direction:column;gap:10px;margin-top:4px}
  .prog-row{display:flex;align-items:center;gap:10px;font-size:.93rem;color:#22384f}
  .orb{width:22px;height:22px;border-radius:50%;display:inline-grid;place-items:center;font-size:.75rem;font-weight:700;color:#fff;flex-shrink:0;box-shadow:inset 0 1px 1px rgba(255,255,255,.8)}
  .orb.ok{background:linear-gradient(180deg,#8be35e 0%,#35a617 100%)}
  .orb.run{background:linear-gradient(180deg,#ffbf5a 0%,#e2720d 100%)}
  .orb.big{width:46px;height:46px;font-size:1.45rem}

  .done-banner{display:flex;align-items:center;gap:14px;font-size:1.05rem;font-weight:700;color:#133860}

  .ftr{
    padding:12px 20px;background:linear-gradient(180deg,#f5f9fc 0%,#eaf3ef 100%);
    border-top:1px solid #cedee9;display:flex;justify-content:flex-end;align-items:center;gap:10px;
  }
  .pill{
    padding:8px 24px;border-radius:999px;font-size:.92rem;font-weight:600;cursor:pointer;border:1px solid transparent;
    transition:filter .14s,transform .06s;
  }
  .pill:hover:not(:disabled){filter:brightness(1.05)}
  .pill:active:not(:disabled){transform:translateY(1px)}
  .pill:disabled{opacity:.5;cursor:not-allowed}
  .pill.blue{color:#fff;border-color:#155ab0;text-shadow:0 -1px 0 rgba(8,49,108,.45);
    background:linear-gradient(180deg,#7cc3ff 0%,#338ff2 48%,#1872de 52%,#3d9cfa 100%);
    box-shadow:inset 0 1px 1px rgba(255,255,255,.78),0 2px 5px rgba(17,74,146,.24)}
  .pill.green{color:#fff;border-color:#2b8016;text-shadow:0 -1px 0 rgba(17,75,7,.45);
    background:linear-gradient(180deg,#94e56a 0%,#4ec12b 48%,#35a516 52%,#59d035 100%);
    box-shadow:inset 0 1px 1px rgba(255,255,255,.76),0 2px 5px rgba(32,114,15,.26)}
  .pill.red{color:#fff;border-color:#a82012;text-shadow:0 -1px 0 rgba(112,14,6,.45);
    background:linear-gradient(180deg,#ff8f80 0%,#e44230 48%,#ca2615 52%,#e95342 100%);
    box-shadow:inset 0 1px 1px rgba(255,255,255,.72),0 2px 5px rgba(174,34,18,.28)}
  .pill.silver{color:#163961;border-color:#9eb1c6;text-shadow:0 1px 0 rgba(255,255,255,.9);
    background:linear-gradient(180deg,#fff 0%,#f0f4f8 48%,#dfe7f0 52%,#f4f7fb 100%);
    box-shadow:inset 0 1px 1px rgba(255,255,255,.96),0 1px 3px rgba(19,55,96,.14)}
</style>
<script>/*__CFG__*/</script>
</head>
<body>
<div id="win" class="win">
  <header class="hdr">
    <div class="hdr-left">
      <img id="hdr-icon" src="/app-icon-256.png" alt="">
      <span id="hdr-title" class="hdr-title">Instalación de Fischglas (Click2Site)</span>
    </div>
    <button id="btn-win-close" class="win-x" type="button" title="Cerrar">✕</button>
  </header>

  <!-- ===== MODO INSTALAR (5 PASOS CON BARRA LATERAL AZUL — PDF 1 PÁGS. 2–7) ===== -->
  <div id="mode-install" class="hidden" style="display:flex;flex-direction:column;flex:1">
    <div class="split">
      <aside class="side">
        <div class="side-brand">
          <img src="/app-icon-256.png" alt="Click2Site">
          <div class="side-wordmark">Click<span class="two">2</span><span class="site">Site</span></div>
        </div>
        <ol class="steps" id="side-steps">
          <li class="step-it active" data-s="1"><span class="s-orb">1</span><span>Bienvenida</span></li>
          <li class="step-it" data-s="2"><span class="s-orb">2</span><span>Condiciones</span></li>
          <li class="step-it" data-s="3"><span class="s-orb">3</span><span>Opciones</span></li>
          <li class="step-it" data-s="4"><span class="s-orb">4</span><span>Instalar</span></li>
          <li class="step-it" data-s="5"><span class="s-orb">5</span><span>Listo</span></li>
        </ol>
      </aside>

      <!-- Paso 1: Bienvenida -->
      <section id="st-1" class="pane">
        <h1>Te damos la bienvenida</h1>
        <p class="sub">Vamos a instalar Click2Site en tu compu. Tarda menos de un minuto.</p>
        <p>Click2Site convierte una carpeta de tu compu en una página web que podés compartir con un enlace.</p>
        <div class="callout-yellow"><strong>Antes de empezar:</strong> cerrá otros programas si querés. No hace falta reiniciar la compu.</div>
        <p>Tus archivos nunca se modifican y el programa no envía datos tuyos a nadie.</p>
      </section>

      <!-- Paso 2: Condiciones -->
      <section id="st-2" class="pane hidden">
        <h1>Antes de instalar</h1>
        <p class="sub">Leé estas reglas simples. Son pocas.</p>
        <div class="rules-box">
          <div><strong>Qué podés hacer</strong><span>Usarlo gratis, copiarlo y mejorarlo, según su licencia de código abierto (Apache-2.0).</span></div>
          <div><strong>Qué no se permite</strong><span>Publicar engaños para robar datos, programas dañinos o contenido ilegal.</span></div>
          <div><strong>Tu responsabilidad</strong><span>Cada persona responde por lo que publica. El programa se ofrece sin garantía ni soporte.</span></div>
        </div>
        <button id="btn-license-toggle" class="link" type="button">Leer la licencia completa</button>
        <div id="license-full" class="callout-blue hidden" style="font-size:.82rem">Licencia Apache 2.0: libre uso, copia, modificación y distribución manteniendo el aviso de derechos y sin garantías implícitas. Sin telemetría ni envío de datos.</div>
        <label class="opt">
          <input id="opt-accept" type="checkbox" checked>
          <strong>Entiendo y acepto estas condiciones</strong>
        </label>
      </section>

      <!-- Paso 3: Opciones -->
      <section id="st-3" class="pane hidden">
        <h1>Elegí cómo instalarlo</h1>
        <p class="sub">Lo recomendado ya viene marcado. Podés cambiarlo.</p>
        <div class="path-row">
          <input id="dir-input" type="text" aria-label="Carpeta de instalación">
          <button id="btn-browse" class="pill silver" type="button">Cambiar...</button>
        </div>
        <div class="opt-list">
          <label class="opt">
            <input id="opt-desktop" type="checkbox" checked>
            <div><strong>Acceso directo en el escritorio</strong><small>Para abrirlo con un doble clic.</small></div>
          </label>
          <label class="opt">
            <input id="opt-tunnel" type="checkbox" checked>
            <div><strong>Descargar la herramienta que crea el enlace <span class="tag-opt">(recomendado)</span></strong><small>Se baja de github.com. Sin ella no podés publicar.</small></div>
          </label>
          <label class="opt">
            <input id="opt-autostart" type="checkbox">
            <div><strong>Abrir Click2Site al encender la compu</strong><small>Apagado por defecto. Tu sitio solo se ve con la compu prendida.</small></div>
          </label>
          <label class="opt">
            <input id="opt-ai" type="checkbox">
            <div><strong>Conectar con asistentes de IA <span class="tag-opt">(opcional)</span></strong><small>No hace falta para usar el programa.</small></div>
          </label>
          <details id="openwith-details" style="border:1px solid #c5d7e8;border-radius:9px;padding:8px 11px;background:#f8fbff">
            <summary style="cursor:pointer;font-size:.9rem;font-weight:600;color:#123760">Opción «Abrir con Fischglas» (todo desactivado por defecto)</summary>
            <small style="display:block;color:#5a7087;margin:4px 0 8px">Solo agrega Fischglas como opción por usuario (HKCU). Nunca se declara predeterminado ni toca tus asociaciones.</small>
            <div id="openwith-groups" style="display:grid;grid-template-columns:1fr 1fr;gap:6px;max-height:110px;overflow:auto"></div>
          </details>
        </div>
      </section>

      <!-- Paso 4A: Resumen antes de instalar -->
      <section id="st-4a" class="pane hidden">
        <h1>Todo listo para instalar</h1>
        <p class="sub">Revisá el resumen. Si algo no te cierra, volvé atrás.</p>
        <table class="sum-table">
          <tr><td>Dónde se instala</td><td id="sum-dir"></td></tr>
          <tr><td>Acceso directo</td><td id="sum-desktop">Sí</td></tr>
          <tr><td>Descargar herramienta del enlace</td><td id="sum-tunnel">Sí, desde github.com</td></tr>
          <tr><td>Abrir al encender la compu</td><td id="sum-auto">No</td></tr>
          <tr><td>Asistentes de IA</td><td id="sum-ai">No</td></tr>
          <tr><td>Opción «Abrir con»</td><td id="sum-openwith">No (ningún grupo marcado)</td></tr>
        </table>
        <p>Al tocar «Instalar» se copian los archivos y se aplica la configuración elegida.</p>
      </section>

      <!-- Paso 4B: Instalando con barra verde rayada -->
      <section id="st-4b" class="pane hidden">
        <h1>Instalando...</h1>
        <p class="sub">Esperá un momento. No cierres esta ventana.</p>
        <div class="pbar-wrap"><div id="pbar" class="pbar-green"></div></div>
        <div id="prog-pct" style="font-size:.9rem;color:#4f667e">12 % completado</div>
        <div id="prog-list" class="prog-steps"></div>
        <div id="prog-err" class="callout-err hidden"></div>
      </section>

      <!-- Paso 5: Listo -->
      <section id="st-5" class="pane hidden">
        <h1>¡Click2Site está instalado!</h1>
        <p class="sub">Ya podés publicar tu primera carpeta.</p>
        <div class="done-banner">
          <span class="orb ok big">✓</span>
          <span>La instalación terminó sin problemas.</span>
        </div>
        <div class="opt-list">
          <label class="opt">
            <input id="opt-launch" type="checkbox" checked>
            <div><strong>Abrir Click2Site ahora</strong></div>
          </label>
          <label class="opt">
            <input id="opt-guide" type="checkbox" checked>
            <div><strong>Ver la guía de inicio rápido</strong><small>Te muestra los 3 pasos para publicar.</small></div>
          </label>
        </div>
        <p style="font-size:.86rem;color:#5a7087;margin-top:6px">Para quitar el programa más adelante: Configuración de Windows › Aplicaciones › Click2Site.</p>
        <div id="default-apps-wrap" class="hidden" style="margin-top:4px">
          <button id="btn-default-apps" class="pill silver" type="button">Abrir Configuración › Aplicaciones predeterminadas</button>
        </div>
      </section>
    </div>

    <footer class="ftr">
      <button id="btn-cancel" class="pill silver" type="button">Cancelar</button>
      <button id="btn-back" class="pill silver hidden" type="button">‹ Atrás</button>
      <button id="btn-next" class="pill blue" type="button">Siguiente ›</button>
      <button id="btn-install" class="pill green hidden" type="button">Instalar</button>
      <button id="btn-finish" class="pill green hidden" type="button">Finalizar</button>
    </footer>
  </div>

  <!-- ===== MODO DESINSTALAR (ÍCONO ROJO TACHO — PDF 1 PÁG. 1) ===== -->
  <div id="mode-uninstall" class="hidden" style="display:flex;flex-direction:column;flex:1;background:#fff">
    <div id="un-1" class="pane" style="flex:1">
      <div style="display:flex;align-items:center;gap:14px">
        <img src="/icon-256.png" alt="" style="width:58px;height:58px;border-radius:13px;filter:drop-shadow(0 4px 8px rgba(146,24,12,.25))">
        <div>
          <h1>¿Desinstalar Click2Site?</h1>
          <p class="sub" style="margin-top:3px">Se quitarán el programa y sus accesos directos.</p>
        </div>
      </div>
      <div class="callout-blue"><strong>Tus carpetas de fotos, música o documentos nunca se tocan ni se borran.</strong></div>
      <label class="opt">
        <input id="opt-remove-data" type="checkbox">
        <div><strong>Borrar también la configuración guardada</strong><small>Opcional. Por defecto se conservan tus preferencias.</small></div>
      </label>
      <div id="un-err" class="callout-err hidden"></div>
    </div>
    <div id="un-2" class="pane hidden" style="flex:1;align-items:center;justify-content:center;text-align:center">
      <span class="orb ok big">✓</span>
      <h1>Click2Site fue desinstalado</h1>
      <p>Ya podés cerrar esta ventana. Tus archivos personales quedaron intactos.</p>
    </div>
    <footer class="ftr">
      <button id="btn-un-cancel" class="pill silver" type="button">Cancelar</button>
      <button id="btn-un-confirm" class="pill red" type="button">Sí, desinstalar</button>
      <button id="btn-un-close" class="pill blue hidden" type="button">Cerrar</button>
    </footer>
  </div>
</div>

<script>
(function(){
  const cfg = window.__SETUP_CFG__ || {};
  setInterval(() => fetch('/healthz?hb=1', { cache: 'no-store' }).catch(() => {}), 3500);
  fetch('/healthz?hb=1', { cache: 'no-store' }).catch(() => {});
  async function api(path, body) {
    const res = await fetch(path, {
      method: body === undefined ? 'GET' : 'POST',
      headers: { 'X-UI-Token': cfg.token || '', 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body)
    });
    return { ok: res.ok, data: await res.json().catch(() => ({})) };
  }
  const closeWin = async () => { await api('/api/close', {}); window.close(); };
  document.getElementById('btn-win-close').onclick = closeWin;

  if (cfg.mode === 'uninstall') {
    document.title = 'Desinstalar Click2Site';
    document.getElementById('win').classList.add('compact');
    document.getElementById('hdr-icon').src = '/icon-256.png';
    document.getElementById('hdr-title').textContent = 'Desinstalar Click2Site';
    document.getElementById('mode-uninstall').classList.remove('hidden');
    document.getElementById('btn-un-cancel').onclick = closeWin;
    document.getElementById('btn-un-close').onclick = closeWin;
    document.getElementById('btn-un-confirm').onclick = async () => {
      const btn = document.getElementById('btn-un-confirm');
      btn.disabled = true; btn.textContent = 'Desinstalando...';
      const r = await api('/api/uninstall', { removeUserData: document.getElementById('opt-remove-data').checked });
      if (!r.ok || r.data.error) {
        const er = document.getElementById('un-err');
        er.textContent = r.data.error || 'No se pudo desinstalar.';
        er.classList.remove('hidden');
        btn.disabled = false; btn.textContent = 'Sí, desinstalar';
        return;
      }
      document.getElementById('un-1').classList.add('hidden');
      document.getElementById('un-2').classList.remove('hidden');
      document.getElementById('btn-un-cancel').classList.add('hidden');
      btn.classList.add('hidden');
      document.getElementById('btn-un-close').classList.remove('hidden');
    };
    return;
  }

  // Modo instalar (5 pasos fieles al PDF 1)
  document.getElementById('mode-install').classList.remove('hidden');
  document.getElementById('dir-input').value = cfg.defaultDir || '';
  document.getElementById('btn-license-toggle').onclick = () => document.getElementById('license-full').classList.toggle('hidden');
  const owBox = document.getElementById('openwith-groups');
  if (owBox && Array.isArray(cfg.openWithGroups)) {
    owBox.innerHTML = cfg.openWithGroups.map(g =>
      '<label style="display:flex;align-items:flex-start;gap:6px;font-size:.81rem;cursor:pointer">' +
      '<input type="checkbox" class="opt-ow" value="' + g.id + '"><span>' + g.label.replace(/</g,'&lt;') + '</span></label>'
    ).join('');
  }
  function selectedOpenWith() {
    return Array.from(document.querySelectorAll('.opt-ow:checked')).map(el => el.value);
  }
  if (cfg.os === 'windows') {
    const dw = document.getElementById('default-apps-wrap');
    if (dw) dw.classList.remove('hidden');
    const db = document.getElementById('btn-default-apps');
    if (db) db.onclick = () => api('/api/open-default-apps', {});
  }

  let view = '1'; // '1', '2', '3', '4a', '4b', '5'
  const sideStepNum = { '1': 1, '2': 2, '3': 3, '4a': 4, '4b': 4, '5': 5 };

  function syncAccept() {
    if (view === '2') document.getElementById('btn-next').disabled = !document.getElementById('opt-accept').checked;
    else document.getElementById('btn-next').disabled = false;
  }
  document.getElementById('opt-accept').onchange = syncAccept;

  function showView(v) {
    view = v;
    ['1','2','3','4a','4b','5'].forEach(id => document.getElementById('st-' + id).classList.toggle('hidden', id !== v));
    const cur = sideStepNum[v];
    document.querySelectorAll('#side-steps .step-it').forEach(li => {
      const n = Number(li.getAttribute('data-s'));
      li.classList.toggle('active', n === cur);
      li.classList.toggle('done', n < cur);
      li.querySelector('.s-orb').textContent = n < cur ? '✓' : String(n);
    });
    document.getElementById('btn-cancel').classList.toggle('hidden', v === '5');
    document.getElementById('btn-back').classList.toggle('hidden', !(v === '2' || v === '3' || v === '4a'));
    document.getElementById('btn-next').classList.toggle('hidden', !(v === '1' || v === '2' || v === '3'));
    document.getElementById('btn-install').classList.toggle('hidden', v !== '4a');
    document.getElementById('btn-finish').classList.toggle('hidden', v !== '5');
    if (v === '4a') {
      document.getElementById('sum-dir').textContent = document.getElementById('dir-input').value.trim() || cfg.defaultDir;
      document.getElementById('sum-desktop').textContent = document.getElementById('opt-desktop').checked ? 'Sí' : 'No';
      document.getElementById('sum-tunnel').textContent = document.getElementById('opt-tunnel').checked ? 'Sí, desde github.com' : 'No';
      document.getElementById('sum-auto').textContent = document.getElementById('opt-autostart').checked ? 'Sí' : 'No';
      document.getElementById('sum-ai').textContent = document.getElementById('opt-ai').checked ? 'Sí' : 'No';
      const owSel = selectedOpenWith();
      document.getElementById('sum-openwith').textContent = owSel.length ? (owSel.length + ' grupo(s): ' + owSel.join(', ')) : 'No (ningún grupo marcado)';
    }
    syncAccept();
  }
  showView('1');

  document.getElementById('btn-cancel').onclick = closeWin;
  document.getElementById('btn-next').onclick = () => {
    if (view === '1') showView('2');
    else if (view === '2') showView('3');
    else if (view === '3') showView('4a');
  };
  document.getElementById('btn-back').onclick = () => {
    if (view === '2') showView('1');
    else if (view === '3') showView('2');
    else if (view === '4a') showView('3');
  };
  document.getElementById('btn-browse').onclick = async () => {
    const r = await api('/api/pick-folder', {});
    if (r.data && r.data.folder) document.getElementById('dir-input').value = r.data.folder;
  };
  document.getElementById('btn-install').onclick = async () => {
    showView('4b');
    const dir = document.getElementById('dir-input').value.trim();
    const r = await api('/api/install', {
      targetDir: dir,
      desktopShortcut: document.getElementById('opt-desktop').checked,
      startMenu: true,
      downloadTunnelTool: document.getElementById('opt-tunnel').checked,
      enableAutostart: document.getElementById('opt-autostart').checked,
      installAiSkills: document.getElementById('opt-ai').checked,
      openWithGroups: selectedOpenWith()
    });
    if (!r.ok || r.data.error) {
      const er = document.getElementById('prog-err');
      er.textContent = r.data.error || 'Error iniciando la instalación.';
      er.classList.remove('hidden');
      return;
    }
    const poll = setInterval(async () => {
      const p = await api('/api/progress');
      const d = p.data || {};
      const evs = (d.events || []).filter(e => e.step !== 'done');
      const all = d.events || [];
      if (all.length) {
        const last = all[all.length - 1];
        const pct = Math.max(12, last.percent || 12);
        document.getElementById('pbar').style.width = pct + '%';
        document.getElementById('prog-pct').textContent = pct + ' % completado';
        document.getElementById('prog-list').innerHTML = evs.map(e => {
          const isOk = e.status === 'ok';
          const cls = isOk ? 'ok' : 'run';
          const sym = isOk ? '✓' : (e.status === 'warn' ? '!' : '…');
          return '<div class="prog-row"><span class="orb ' + cls + '">' + sym + '</span><span>' + e.message.replace(/</g,'&lt;') + '</span></div>';
        }).join('');
      }
      if (d.error) {
        clearInterval(poll);
        const er = document.getElementById('prog-err');
        er.textContent = d.error;
        er.classList.remove('hidden');
      } else if (d.done) {
        clearInterval(poll);
        showView('5');
      }
    }, 180);
  };
  document.getElementById('btn-finish').onclick = async () => {
    await api('/api/finish', {
      launch: document.getElementById('opt-launch').checked,
      openGuide: document.getElementById('opt-guide').checked
    });
    window.close();
  };
})();
</script>
</body>
</html>`
