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

func (s *WizardServer) IsBusy() bool {
	s.pickMu.Lock()
	pick := s.pickActive
	s.pickMu.Unlock()
	s.mu.Lock()
	inst := s.installing
	s.mu.Unlock()
	return pick || inst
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
		ReadHeaderTimeout: 10 * time.Second,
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

// wizardHTML replica exactamente el Suisō Installer & Uninstaller Brand Kit (6 pasos con
// barra lateral azul + desinstalador rojo con conservación por defecto), conectado a las APIs reales en 127.0.0.1.
const wizardHTML = `<!doctype html>
<html lang="es">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover">
<meta name="theme-color" content="#178bd7">
<title>Instalación de Suisō</title>
<link rel="icon" type="image/x-icon" href="/icon.ico">
<link rel="icon" type="image/png" href="/icon-256.png">
<style>
  :root{--ink:#183b5d;--muted:#607c94;--blue:#147fca;--line:#b8d2e5;--glass:rgba(255,255,255,.88);--green:#2da83b;--red:#d9443b}
  *{box-sizing:border-box}
  html,body{margin:0;min-height:100%;font:14px/1.45 'Segoe UI',Tahoma,Arial,sans-serif;color:var(--ink)}
  body{
    min-height:100vh;padding:24px;display:grid;place-items:center;
    background:
      radial-gradient(circle at 85% 12%,#fff8c9 0 42px,transparent 135px),
      radial-gradient(ellipse at 5% 110%,#75d64b 0 25%,transparent 26%),
      radial-gradient(ellipse at 100% 112%,#47b936 0 28%,transparent 29%),
      linear-gradient(180deg,#1684d2 0%,#67c8f2 48%,#c9efff 72%,#c8f1a9 100%);
    background-attachment:fixed;overflow:auto;
  }
  .hidden{display:none!important}
  .bubble{
    position:fixed;border-radius:50%;pointer-events:none;border:1px solid #fff9;
    background:radial-gradient(circle at 32% 28%,#fff 0 5%,#ffffff66 26%,#80cbef22 52%,#238bd220 100%);
    box-shadow:inset -7px -9px 15px #1a6f9c24,0 4px 10px #174c7720;z-index:0;
  }
  .bubble.a{width:74px;height:74px;left:5%;top:18%}
  .bubble.b{width:36px;height:36px;right:7%;bottom:17%}
  .window{
    position:relative;z-index:1;width:min(1020px,100%);min-height:610px;
    border:1px solid #fff;border-radius:20px;overflow:hidden;
    background:linear-gradient(145deg,#ffffffed,#e9f8ffdb 60%,#f0ffe6d9);
    box-shadow:0 24px 70px #063b69a0,inset 0 1px #fff;
    backdrop-filter:blur(18px);display:flex;flex-direction:column;
  }
  .window.compact{width:min(780px,100%);min-height:0;border-radius:18px}
  .titlebar{
    height:48px;display:flex;align-items:center;gap:11px;padding:0 15px;
    background:linear-gradient(#fbfeff,#e8f6ff 47%,#cce8fa);
    border-bottom:1px solid #a8cce4;box-shadow:inset 0 1px #fff;flex:none;
  }
  .titlebar img{width:28px;height:28px;filter:drop-shadow(0 2px 3px #174e7a55);border-radius:6px}
  .titlebar strong{font-weight:650;color:#174c78;font-size:14px}
  .titlebar span{color:#66839a;font-size:12px}
  .win-actions{margin-left:auto;display:flex;gap:6px}
  .win-actions i,.win-actions button{
    width:25px;height:20px;border-radius:6px;border:1px solid #a4bfd2;
    background:linear-gradient(#fff,#e0edf6);box-shadow:inset 0 1px #fff;padding:0;
  }
  .win-actions button.win-x{
    background:linear-gradient(#ffb3a7,#df554b);border-color:#b43c34;
    color:#fff;font-weight:800;font-size:12px;line-height:1;cursor:pointer;
  }
  .win-actions button.win-x:hover{filter:brightness(1.06)}

  /* Instalador de 6 pasos con barra lateral azul */
  .body{display:grid;grid-template-columns:248px 1fr;flex:1;min-height:0}
  .rail{
    padding:20px 16px;background:linear-gradient(180deg,#48a9e8 0%,#1876bf 55%,#10508d 100%);
    color:#fff;border-right:1px solid #fff8;display:flex;flex-direction:column;
  }
  .brand{display:flex;align-items:center;gap:12px;margin-bottom:24px}
  .brand img{width:68px;height:68px;filter:drop-shadow(0 3px 5px #083a6b77);border-radius:14px}
  .brand-name{font-size:27px;letter-spacing:.2px;color:#fff;text-shadow:0 1px 2px #064477;line-height:1.1}
  .brand small{display:block;color:#e0f6ff;font-size:11px;letter-spacing:1px;margin-top:3px}
  .steps{display:grid;gap:8px}
  .step{display:flex;align-items:center;gap:10px;color:#d7edfb;padding:7px 8px;border-radius:10px;font-size:13px}
  .step .n{
    width:25px;height:25px;border-radius:50%;display:grid;place-items:center;
    background:linear-gradient(#a3d9f8,#4c9bd4);border:1px solid #d3f1ff;
    color:#124f80;font-weight:800;box-shadow:inset 0 1px #fff;flex:none;
  }
  .step.active{background:#ffffff24;color:#fff;font-weight:700}
  .step.active .n{background:linear-gradient(#ffd98b,#f59a24);color:#774500;border-color:#fff1c4}
  .step.done .n{background:linear-gradient(#c5f5a8,#58bc3f);color:#14591e;font-size:14px}
  .rail-note{
    margin-top:auto;padding:11px;border:1px solid #ffffff55;border-radius:11px;
    background:#ffffff18;color:#e7f6ff;font-size:11px;line-height:1.5;
  }
  .content{padding:32px 38px 22px;display:flex;flex-direction:column;min-width:0}
  .page{display:none;flex:1;min-height:360px}
  .page.active{display:block;animation:fade .18s ease}
  @keyframes fade{from{opacity:.4;transform:translateY(4px)}to{opacity:1;transform:none}}
  h1{font-size:29px;font-weight:400;letter-spacing:-.35px;color:#164e80;margin:0 0 5px;text-shadow:0 1px #fff}
  p.lead{margin:0 0 20px;color:var(--muted)}
  .welcome{display:grid;grid-template-columns:150px 1fr;gap:24px;align-items:start}
  .hero-icon{width:150px;filter:drop-shadow(0 7px 12px #155b8c35);border-radius:26px}
  .callout{
    padding:12px 15px;border:1px solid #dec75a;border-radius:11px;
    background:linear-gradient(#fffbdc,#fff2b4);box-shadow:inset 0 1px #fff;
    color:#635622;margin:14px 0;
  }
  .callout strong{color:#5d4a15}
  .callout-err{
    padding:11px 14px;border:1px solid #df8c83;border-radius:11px;
    background:linear-gradient(#fff3f1,#fde1dd);color:#6b1a12;font-size:13px;margin-top:12px;
  }
  .safe{
    display:flex;gap:10px;align-items:flex-start;padding:13px 14px;
    border:1px solid #b7d9c2;border-radius:12px;
    background:linear-gradient(#f7fff7,#e9f8e6);color:#356841;
  }
  .safe .check{
    width:24px;height:24px;border-radius:50%;display:grid;place-items:center;
    background:linear-gradient(#b6ef9d,#4cb53e);color:#fff;font-weight:900;flex:none;
  }
  .legal{
    border:1px solid #bed4e5;border-radius:12px;background:#ffffffd9;
    padding:16px 18px;max-height:275px;overflow:auto;box-shadow:inset 0 1px #fff;
  }
  .legal h3{font-size:14px;color:#245d86;margin:0 0 4px}
  .legal p{font-size:12px;color:#546f85;margin:0 0 12px}
  .legal p:last-child{margin-bottom:0}
  .checkrow{
    display:flex;gap:10px;align-items:flex-start;margin-top:14px;padding:12px;
    border:1px solid #c7dce9;border-radius:10px;background:#f8fcff;cursor:pointer;
  }
  .checkrow input{width:19px;height:19px;accent-color:#1685d0;flex:none;margin:1px 0}
  .options{display:grid;gap:9px}
  .option{
    display:flex;gap:11px;align-items:flex-start;padding:11px 13px;
    border:1px solid #c7dce9;border-radius:11px;background:#ffffffd9;cursor:pointer;
  }
  .option input{width:19px;height:19px;accent-color:#1685d0;flex:none;margin:1px 0}
  .option b{display:block;color:#264f70;font-size:13px}
  .option small{display:block;color:#6c8598;font-size:11px;margin-top:2px}
  .pathrow{display:flex;gap:8px;margin:0 0 12px}
  .pathrow input{
    min-width:0;flex:1;border:1px solid #a9c6da;border-radius:9px;padding:10px 12px;
    background:#fff;box-shadow:inset 0 2px 4px #184e7214;color:#355b78;font:inherit;
  }
  .pathrow button{
    border:1px solid #9dbbd2;border-radius:18px;padding:0 16px;
    background:linear-gradient(#fff,#dcecf7);font-weight:650;color:#315b79;cursor:pointer;
  }
  .extra-details{
    margin-top:8px;border:1px solid #c7dce9;border-radius:11px;padding:8px 12px;background:#f6fbff;
  }
  .extra-details summary{cursor:pointer;font-size:12px;font-weight:700;color:#245d86}
  .ow-groups{display:grid;grid-template-columns:1fr 1fr;gap:6px;margin-top:8px;max-height:110px;overflow:auto}
  .ow-groups label{display:flex;gap:6px;align-items:flex-start;font-size:11.5px;color:#355b78;cursor:pointer}
  .summary{border:1px solid #c3d9e7;border-radius:12px;overflow:hidden;background:#fff}
  .summary-row{display:flex;justify-content:space-between;gap:18px;padding:10px 14px;border-bottom:1px solid #e4edf3;font-size:12.5px}
  .summary-row:nth-child(even){background:#f3f9fd}
  .summary-row:last-child{border:0}
  .summary-row strong{color:#315a77;text-align:right;overflow-wrap:anywhere}
  .progress{
    height:20px;border-radius:12px;border:1px solid #94b3c9;
    background:linear-gradient(#dce6ed,#f8fcff);overflow:hidden;
    box-shadow:inset 0 2px 4px #153e5d25;margin:18px 0 10px;
  }
  @keyframes stripes{from{background-position:0 0}to{background-position:36px 0}}
  .progress i{
    display:block;height:100%;width:12%;
    background:repeating-linear-gradient(135deg,#9eea8b 0 9px,#5cc94d 9px 18px);
    background-size:36px 36px;animation:stripes 1.1s linear infinite;
    border-radius:12px;transition:width .3s;
  }
  .task{display:flex;gap:10px;align-items:center;padding:7px 0;color:#557389;font-size:13px}
  .task .dot{
    width:21px;height:21px;border-radius:50%;display:grid;place-items:center;
    color:#fff;background:linear-gradient(#b8cbd8,#7d9cb1);font-size:11px;font-weight:800;flex:none;
  }
  .task.done .dot{background:linear-gradient(#b5ec9f,#45b338)}
  .task.active .dot{background:linear-gradient(#ffd88d,#ed9223)}
  .finish{
    display:flex;gap:16px;align-items:center;padding:15px;
    border:1px solid #b8dcb7;border-radius:13px;background:linear-gradient(#f8fff5,#e8f8e1);
  }
  .finish .bigcheck{
    width:46px;height:46px;border-radius:50%;display:grid;place-items:center;
    background:linear-gradient(#b8f19a,#4ab63b);color:#fff;font-size:26px;font-weight:900;
    box-shadow:inset 0 1px #fff;flex:none;
  }
  .finish b{font-size:15px;color:#28653a}
  .footer{display:flex;align-items:center;gap:8px;padding-top:16px;margin-top:auto;border-top:1px solid #bed6e6}
  .footer .spacer{flex:1}
  .btn{
    min-height:39px;padding:8px 18px;border:1px solid #93b4cd;border-radius:22px;
    background:linear-gradient(#fff,#e3f0f8 48%,#cfe4f2 50%,#f2faff);
    box-shadow:inset 0 1px #fff,0 2px 4px #17456825;
    color:#2d526f;font-weight:700;font-size:12.5px;cursor:pointer;
  }
  .btn:hover:not(:disabled){filter:brightness(1.04)}
  .btn.primary{
    background:linear-gradient(#a2ddff,#4ba9e8 48%,#1775c5 50%,#53b6f1);
    border-color:#176bae;color:#fff;text-shadow:0 -1px #115185;
  }
  .btn.green{
    background:linear-gradient(#b7f0a0,#68c84e 48%,#329e2d 50%,#70d25b);
    border-color:#368a2b;color:#fff;text-shadow:0 -1px #286d20;
  }
  .btn.red{
    background:linear-gradient(#ffb4a9,#eb6259 48%,#c93d37 50%,#ec746b);
    border-color:#ad332c;color:#fff;text-shadow:0 -1px #90251f;
  }
  .btn:disabled{opacity:.45;cursor:not-allowed}
  .smallnote{font-size:11px;color:#7690a3;margin-top:10px}
  .modal{
    position:fixed;inset:0;background:#07345f88;display:none;
    align-items:center;justify-content:center;padding:18px;z-index:20;
  }
  .modal.open{display:flex}
  .modalbox{
    max-width:460px;width:100%;border:1px solid #fff;border-radius:16px;
    background:linear-gradient(#fafdff,#e7f6ff);box-shadow:0 20px 60px #062c56aa;padding:22px;
  }
  .modalbox h2{margin:0 0 8px;color:#174f7c;font-weight:500}
  .modalbox p{color:#58738a;font-size:13px;margin:0 0 16px}

  /* Desinstalador Suisō */
  .un-main{padding:26px 32px;flex:1}
  .un-hero{display:flex;gap:20px;align-items:center}
  .un-hero img{width:112px;height:112px;border-radius:22px;filter:drop-shadow(0 6px 12px rgba(146,24,12,.25))}
  .un-hero h1{font-size:27px;margin:0}
  .un-hero p{color:var(--muted);margin:4px 0 0}
  .un-footer{
    display:flex;justify-content:flex-end;gap:9px;padding:14px 20px;
    border-top:1px solid #bfd6e6;background:linear-gradient(#f5fbff,#dfedf7);
  }
  .un-done{display:flex;flex-direction:column;align-items:center;justify-content:center;text-align:center;gap:12px;padding:34px 24px}

  @media(max-width:760px){
    body{padding:0;display:block}
    .titlebar span{display:none}
    .window,.window.compact{min-height:100vh;border:0;border-radius:0}
    .titlebar{position:sticky;top:0;z-index:2}
    .body{display:flex;flex-direction:column}
    .rail{padding:10px 14px;flex-direction:row;align-items:center;gap:12px;border-right:0;border-bottom:1px solid #fff7}
    .brand{margin:0;gap:8px}
    .brand img{width:42px;height:42px}
    .brand-name{font-size:20px}
    .brand small,.rail-note{display:none}
    .steps{display:flex;gap:4px;margin-left:auto}
    .step{padding:4px 5px;background:none!important}
    .step span:last-child{display:none}
    .content{padding:22px 18px 16px;flex:1}
    h1{font-size:24px}
    .welcome{grid-template-columns:74px 1fr;gap:14px}
    .hero-icon{width:74px}
    .ow-groups{grid-template-columns:1fr}
    .footer{position:sticky;bottom:0;background:linear-gradient(#edf8fff2,#dff2fff7);padding:12px 0 max(12px,env(safe-area-inset-bottom))}
    .footer .btn{flex:1;padding:8px 12px}
    .footer .spacer{display:none}
    .un-main{padding:22px 18px}
    .un-hero img{width:76px;height:76px}
    .un-footer button{flex:1}
  }
  @media(prefers-reduced-motion:reduce){*{animation:none!important;transition:none!important}}
</style>
<script>/*__CFG__*/</script>
</head>
<body>
<div class="bubble a"></div>
<div class="bubble b"></div>

<div id="win" class="window">
  <header class="titlebar">
    <img id="hdr-icon" src="/app-icon-256.png" alt="">
    <strong id="hdr-title">Instalación de Suisō</strong>
    <span id="hdr-sub">· Asistente de instalación</span>
    <div class="win-actions">
      <i aria-hidden="true"></i>
      <i aria-hidden="true"></i>
      <button id="btn-win-close" class="win-x" type="button" title="Cerrar" aria-label="Cerrar">×</button>
    </div>
  </header>

  <!-- ===== MODO INSTALAR (6 PASOS SUISŌ BRAND KIT) ===== -->
  <div id="mode-install" class="body hidden">
    <aside class="rail">
      <div class="brand">
        <img src="/app-icon-256.png" alt="Suisō">
        <div class="brand-name">Suisō<small>EXPLORADOR DE ARCHIVOS</small></div>
      </div>
      <nav class="steps" id="side-steps" aria-label="Pasos de instalación">
        <div class="step active" data-s="1"><b class="n">1</b><span>Bienvenida</span></div>
        <div class="step" data-s="2"><b class="n">2</b><span>Condiciones</span></div>
        <div class="step" data-s="3"><b class="n">3</b><span>Opciones</span></div>
        <div class="step" data-s="4"><b class="n">4</b><span>Resumen</span></div>
        <div class="step" data-s="5"><b class="n">5</b><span>Instalar</span></div>
        <div class="step" data-s="6"><b class="n">6</b><span>Listo</span></div>
      </nav>
      <div class="rail-note">Tus carpetas personales no se mueven ni se modifican durante la instalación.</div>
    </aside>

    <main class="content">
      <!-- Paso 1: Bienvenida -->
      <section class="page active" id="st-1">
        <h1>Bienvenido a Suisō</h1>
        <p class="lead">Tu espacio para explorar, ordenar y compartir tus archivos.</p>
        <div class="welcome">
          <img class="hero-icon" src="/app-icon-256.png" alt="Icono de Suisō">
          <div>
            <p>Suisō reúne tus carpetas en un explorador claro con 21 visores integrados y te ayuda a compartir solo lo que elijas.</p>
            <div class="callout"><strong>Antes de empezar:</strong> cerrá otros programas si querés. No hace falta reiniciar la computadora.</div>
            <div class="safe"><span class="check">✓</span><span><b>Tu privacidad importa.</b><br>La instalación no modifica tus carpetas ni publica archivos por sí sola. Vos decidís qué compartir.</span></div>
          </div>
        </div>
        <p class="smallnote">Instalación recomendada para tu cuenta. No necesitás permisos de administrador.</p>
      </section>

      <!-- Paso 2: Condiciones -->
      <section class="page" id="st-2">
        <h1>Antes de instalar</h1>
        <p class="lead">Leé estas reglas simples. Son pocas.</p>
        <div class="legal">
          <h3>Qué podés hacer</h3>
          <p>Usar, copiar y mejorar Suisō según los términos de su licencia de código abierto (Apache-2.0).</p>
          <h3>Qué no se permite</h3>
          <p>Usar la aplicación para distribuir malware, engaños para robar datos o contenido ilegal.</p>
          <h3>Tu responsabilidad</h3>
          <p>Vos decidís qué carpetas compartís y con quién. Revisá los permisos y la privacidad antes de publicar.</p>
          <h3>Privacidad y seguridad</h3>
          <p>Suisō funciona primero de forma local en 127.0.0.1 y sin telemetría. Las conexiones externas solo se usan cuando elegís una función que las necesita.</p>
          <h3>Licencia</h3>
          <p>El proyecto se distribuye bajo Apache License 2.0, tal cual, sin garantía ni soporte.</p>
        </div>
        <label class="checkrow">
          <input id="opt-accept" type="checkbox">
          <span><b>Entiendo y acepto estas condiciones.</b><br><small style="color:#6c8598">Necesitás aceptar para continuar.</small></span>
        </label>
      </section>

      <!-- Paso 3: Opciones -->
      <section class="page" id="st-3">
        <h1>Elegí cómo instalarlo</h1>
        <p class="lead">Lo recomendado ya viene marcado. Podés cambiarlo.</p>
        <div class="pathrow">
          <input id="dir-input" type="text" aria-label="Carpeta de instalación">
          <button type="button" id="btn-browse">Cambiar…</button>
        </div>
        <div class="options">
          <label class="option">
            <input id="opt-desktop" type="checkbox" checked>
            <span><b>Crear acceso directo en el escritorio</b><small>Para abrir Suisō con un doble clic.</small></span>
          </label>
          <label class="option">
            <input id="opt-openwith-master" type="checkbox">
            <span><b>Agregar “Abrir con Suisō” al menú contextual</b><small>Integración opcional para tu cuenta (HKCU). No cambia la aplicación predeterminada.</small></span>
          </label>
          <div id="openwith-groups-wrap" class="extra-details hidden">
            <div style="font-size:11.5px;color:#546f85;margin-bottom:4px">Elegí los grupos de formatos (sin tocar <code>UserChoice</code>):</div>
            <div id="openwith-groups" class="ow-groups"></div>
          </div>
          <label class="option">
            <input id="opt-autostart" type="checkbox">
            <span><b>Abrir Suisō al iniciar sesión</b><small>Desactivado por defecto. Podés cambiarlo más adelante.</small></span>
          </label>
          <label class="option">
            <input id="opt-terminal" type="checkbox" checked>
            <span><b>Instalar comandos de terminal</b><small>Permite usar <code>fischglas</code> y el alias <code>Click2Site</code> desde la terminal.</small></span>
          </label>
        </div>
        <details class="extra-details">
          <summary>Opciones adicionales de publicación web (opcionales)</summary>
          <div class="options" style="margin-top:8px">
            <label class="option">
              <input id="opt-tunnel" type="checkbox" checked>
              <span><b>Descargar herramienta para enlaces temporales</b><small>Descarga <code>cloudflared</code> de github.com si querés publicar carpetas rápido.</small></span>
            </label>
            <label class="option">
              <input id="opt-ai" type="checkbox">
              <span><b>Instalar skills locales de asistente</b><small>Desactivado por defecto. No hace falta para usar Suisō.</small></span>
            </label>
          </div>
        </details>
        <p class="smallnote">Estas opciones se pueden modificar después desde Configuración.</p>
      </section>

      <!-- Paso 4: Resumen -->
      <section class="page" id="st-4">
        <h1>Todo listo para instalar</h1>
        <p class="lead">Revisá el resumen. Si algo no te cierra, podés volver atrás.</p>
        <div class="summary" id="summary"></div>
        <div class="callout">Al tocar <b>Instalar</b>, se copiará Suisō y se aplicarán únicamente las opciones que elegiste. No se publicará ninguna carpeta.</div>
      </section>

      <!-- Paso 5: Instalar -->
      <section class="page" id="st-5">
        <h1>Instalando Suisō…</h1>
        <p class="lead">Estamos preparando todo. Podés seguir el avance aquí.</p>
        <div style="font-size:12px;color:#5d7d95" id="prog-pct">12 % completado</div>
        <div class="progress"><i id="pbar"></i></div>
        <div id="prog-list">
          <div class="task active"><span class="dot">1</span>Preparando copia de archivos de Suisō…</div>
        </div>
        <div id="prog-err" class="callout-err hidden"></div>
      </section>

      <!-- Paso 6: Listo -->
      <section class="page" id="st-6">
        <h1>¡Suisō está listo!</h1>
        <p class="lead">La instalación terminó correctamente.</p>
        <div class="finish">
          <span class="bigcheck">✓</span>
          <div><b>Todo está preparado.</b><br><span style="font-size:12px;color:#5c7d67">Ya podés abrir el explorador y elegir una carpeta.</span></div>
        </div>
        <div class="options" style="margin-top:14px">
          <label class="option">
            <input type="checkbox" id="opt-launch" checked>
            <span><b>Abrir Suisō ahora</b><small>Iniciar la aplicación al cerrar el asistente.</small></span>
          </label>
          <label class="option">
            <input type="checkbox" id="opt-guide" checked>
            <span><b>Ver la guía de inicio rápido</b><small>Conocé cómo explorar y compartir de forma segura.</small></span>
          </label>
        </div>
        <div id="default-apps-wrap" class="hidden" style="margin-top:10px">
          <button id="btn-default-apps" class="btn" type="button">Abrir Configuración › Aplicaciones predeterminadas</button>
        </div>
        <div class="callout">Para desinstalarlo más adelante, usá “Desinstalar Suisō” desde Configuración o Aplicaciones instaladas.</div>
        <p class="smallnote"><b>¿Windows muestra una advertencia?</b> En compilaciones comunitarias sin firma paga puede aparecer SmartScreen. Antes de abrir, verificá siempre que el SHA-256 coincida con el publicado junto a la descarga.</p>
      </section>

      <div class="footer">
        <button class="btn" id="btn-cancel" type="button">Cancelar</button>
        <div class="spacer"></div>
        <button class="btn" id="btn-back" type="button" disabled>‹ Atrás</button>
        <button class="btn primary" id="btn-next" type="button">Siguiente ›</button>
        <button class="btn green hidden" id="btn-install" type="button">Instalar</button>
        <button class="btn green hidden" id="btn-finish" type="button">Finalizar</button>
      </div>
    </main>
  </div>

  <!-- ===== MODO DESINSTALAR (SUISŌ UNINSTALLER BRAND KIT) ===== -->
  <div id="mode-uninstall" class="hidden" style="display:flex;flex-direction:column;flex:1">
    <main id="un-1" class="un-main">
      <div class="un-hero">
        <img src="/icon-256.png" alt="Desinstalar Suisō">
        <div>
          <h1>¿Querés desinstalar Suisō?</h1>
          <p>Podés volver a instalarlo cuando quieras.</p>
        </div>
      </div>
      <div class="callout"><strong>Importante:</strong> desinstalar Suisō no debe borrar tus carpetas, webs publicadas ni archivos originales.</div>
      <div class="options">
        <label class="option">
          <input type="checkbox" id="opt-keep-data" checked>
          <span><b>Conservar configuración y sitios guardados</b><small>Recomendado. Mantiene preferencias, conexiones y el estado local para una futura reinstalación.</small></span>
        </label>
        <label class="option">
          <input type="checkbox" id="opt-remove-data">
          <span><b>Eliminar también los datos locales de Suisō</b><small>Solo se aplica a los datos propios de la aplicación. No elimina tus carpetas personales.</small></span>
        </label>
      </div>
      <p class="smallnote">La integración “Abrir con Suisō” y los accesos directos creados por el instalador se quitarán al desinstalar.</p>
      <div id="un-err" class="callout-err hidden"></div>
    </main>
    <main id="un-2" class="un-done hidden">
      <div class="finish" style="width:100%;max-width:480px;text-align:left">
        <span class="bigcheck">✓</span>
        <div><b>Suisō fue desinstalado</b><br><span style="font-size:12px;color:#5c7d67">Ya podés cerrar esta ventana. Tus carpetas y archivos personales quedaron intactos.</span></div>
      </div>
    </main>
    <footer class="un-footer">
      <button id="btn-un-cancel" class="btn" type="button">Cancelar</button>
      <button id="btn-un-confirm" class="btn red" type="button">Desinstalar Suisō</button>
      <button id="btn-un-close" class="btn primary hidden" type="button">Cerrar</button>
    </footer>
  </div>
</div>

<!-- Modal confirmación cancelar instalación -->
<div class="modal" id="cancel-modal" role="dialog" aria-modal="true" aria-labelledby="cancel-modal-title">
  <div class="modalbox">
    <h2 id="cancel-modal-title">Cancelar instalación</h2>
    <p>¿Querés salir del asistente? Todavía no se instaló nada.</p>
    <div style="display:flex;justify-content:flex-end;gap:8px">
      <button class="btn" id="btn-stay" type="button">Seguir aquí</button>
      <button class="btn primary" id="btn-leave" type="button">Salir</button>
    </div>
  </div>
</div>

<script>
(function(){
  const cfg = window.__SETUP_CFG__ || {};
  const $ = (id) => document.getElementById(id);
  const esc = (s) => String(s == null ? '' : s).replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;');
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

  if (cfg.mode === 'uninstall') {
    document.title = 'Desinstalación de Suisō';
    $('win').classList.add('compact');
    $('hdr-icon').src = '/icon-256.png';
    $('hdr-title').textContent = 'Desinstalación de Suisō';
    $('hdr-sub').textContent = '';
    $('mode-uninstall').classList.remove('hidden');
    $('btn-win-close').onclick = closeWin;
    $('btn-un-cancel').onclick = closeWin;
    $('btn-un-close').onclick = closeWin;

    const keepEl = $('opt-keep-data');
    const remEl = $('opt-remove-data');
    keepEl.onchange = () => { if (keepEl.checked) remEl.checked = false; else remEl.checked = true; };
    remEl.onchange = () => { if (remEl.checked) keepEl.checked = false; else keepEl.checked = true; };

    $('btn-un-confirm').onclick = async () => {
      const btn = $('btn-un-confirm');
      btn.disabled = true; btn.textContent = 'Desinstalando…';
      const r = await api('/api/uninstall', { removeUserData: remEl.checked });
      if (!r.ok || r.data.error) {
        const er = $('un-err');
        er.textContent = r.data.error || 'No se pudo desinstalar.';
        er.classList.remove('hidden');
        btn.disabled = false; btn.textContent = 'Desinstalar Suisō';
        return;
      }
      $('un-1').classList.add('hidden');
      $('un-2').classList.remove('hidden');
      $('btn-un-cancel').classList.add('hidden');
      btn.classList.add('hidden');
      $('btn-un-close').classList.remove('hidden');
    };
    return;
  }

  // Modo instalar (6 pasos Suisō Brand Kit)
  $('mode-install').classList.remove('hidden');
  $('dir-input').value = cfg.defaultDir || '';

  const owBox = $('openwith-groups');
  const owWrap = $('openwith-groups-wrap');
  const owMaster = $('opt-openwith-master');
  if (owBox && Array.isArray(cfg.openWithGroups)) {
    owBox.innerHTML = cfg.openWithGroups.map(g =>
      '<label><input type="checkbox" class="opt-ow" value="' + esc(g.id) + '"><span>' + esc(g.label) + '</span></label>'
    ).join('');
  }
  owMaster.onchange = () => {
    owWrap.classList.toggle('hidden', !owMaster.checked);
    document.querySelectorAll('.opt-ow').forEach(el => { el.checked = owMaster.checked; });
  };
  function selectedOpenWith() {
    if (!owMaster.checked) return [];
    return Array.from(document.querySelectorAll('.opt-ow:checked')).map(el => el.value);
  }
  if (cfg.os === 'windows') {
    $('default-apps-wrap').classList.remove('hidden');
    $('btn-default-apps').onclick = () => api('/api/open-default-apps', {});
  }

  let step = 1; // 1..6
  function fillSummary() {
    const owSel = selectedOpenWith();
    const rows = [
      ['Ubicación', $('dir-input').value.trim() || cfg.defaultDir || ''],
      ['Acceso directo', $('opt-desktop').checked ? 'Sí' : 'No'],
      ['Menú “Abrir con”', owSel.length ? ('Sí (' + owSel.length + ' grupos)') : 'No'],
      ['Abrir al iniciar sesión', $('opt-autostart').checked ? 'Sí' : 'No'],
      ['Comandos de terminal', $('opt-terminal').checked ? 'Sí (fischglas / click2site)' : 'No'],
      ['Herramienta de enlaces temporales', $('opt-tunnel').checked ? 'Sí (github.com)' : 'No']
    ];
    $('summary').innerHTML = rows.map(([a, b]) =>
      '<div class="summary-row"><span>' + esc(a) + '</span><strong>' + esc(b) + '</strong></div>'
    ).join('');
  }

  function syncAccept() {
    if (step === 2) $('btn-next').disabled = !$('opt-accept').checked;
    else $('btn-next').disabled = false;
  }
  $('opt-accept').onchange = syncAccept;

  function showStep(n) {
    step = n;
    for (let i = 1; i <= 6; i++) {
      $('st-' + i).classList.toggle('active', i === n);
    }
    document.querySelectorAll('#side-steps .step').forEach(el => {
      const k = Number(el.getAttribute('data-s'));
      el.classList.toggle('active', k === n);
      el.classList.toggle('done', k < n);
      el.querySelector('.n').textContent = k < n ? '✓' : String(k);
    });
    $('btn-cancel').classList.toggle('hidden', n === 6);
    $('btn-back').disabled = (n === 1 || n === 5);
    $('btn-back').classList.toggle('hidden', n === 5);
    $('btn-next').classList.toggle('hidden', !(n >= 1 && n <= 3));
    $('btn-install').classList.toggle('hidden', n !== 4);
    $('btn-finish').classList.toggle('hidden', n !== 6);
    if (n === 4) fillSummary();
    syncAccept();
  }
  showStep(1);

  const openCancelModal = () => {
    if (step === 6) { closeWin(); return; }
    $('cancel-modal').classList.add('open');
  };
  $('btn-win-close').onclick = openCancelModal;
  $('btn-cancel').onclick = openCancelModal;
  $('btn-stay').onclick = () => $('cancel-modal').classList.remove('open');
  $('btn-leave').onclick = closeWin;

  $('btn-next').onclick = () => {
    if (step === 2 && !$('opt-accept').checked) return;
    if (step < 4) showStep(step + 1);
  };
  $('btn-back').onclick = () => {
    if (step > 1 && step !== 5) showStep(step === 6 ? 4 : step - 1);
  };
  $('btn-browse').onclick = async () => {
    const r = await api('/api/pick-folder', {});
    if (r.data && r.data.folder) $('dir-input').value = r.data.folder;
  };

  $('btn-install').onclick = async () => {
    showStep(5);
    const r = await api('/api/install', {
      targetDir: $('dir-input').value.trim(),
      desktopShortcut: $('opt-desktop').checked,
      startMenu: true,
      addToPath: $('opt-terminal').checked,
      downloadTunnelTool: $('opt-tunnel').checked,
      enableAutostart: $('opt-autostart').checked,
      installAiSkills: $('opt-ai').checked,
      openWithGroups: selectedOpenWith()
    });
    if (!r.ok || r.data.error) {
      const er = $('prog-err');
      er.textContent = r.data.error || 'Error iniciando la instalación.';
      er.classList.remove('hidden');
      return;
    }
    const poll = setInterval(async () => {
      const p = await api('/api/progress');
      const d = p.data || {};
      const all = d.events || [];
      const evs = all.filter(e => e.step !== 'done');
      if (all.length) {
        const last = all[all.length - 1];
        const pct = Math.max(12, last.percent || 12);
        $('pbar').style.width = pct + '%';
        $('prog-pct').textContent = pct + ' % completado';
        $('prog-list').innerHTML = evs.map((e, idx) => {
          const isOk = e.status === 'ok';
          const cls = isOk ? 'done' : 'active';
          const sym = isOk ? '✓' : (e.status === 'warn' ? '!' : String(idx + 1));
          return '<div class="task ' + cls + '"><span class="dot">' + sym + '</span><span>' + esc(e.message) + '</span></div>';
        }).join('');
      }
      if (d.error) {
        clearInterval(poll);
        const er = $('prog-err');
        er.textContent = d.error;
        er.classList.remove('hidden');
      } else if (d.done) {
        clearInterval(poll);
        $('pbar').style.width = '100%';
        $('prog-pct').textContent = '100 % completado';
        setTimeout(() => showStep(6), 300);
      }
    }, 180);
  };

  $('btn-finish').onclick = async () => {
    await api('/api/finish', {
      launch: $('opt-launch').checked,
      openGuide: $('opt-guide').checked
    });
    window.close();
  };
})();
</script>
</body>
</html>`
