// prompt2site-setup es el instalador gráfico autocontenido de prompt2site (IN-1 a IN-6).
// Abre una ventana visual estilo Frutiger Aero sin consola CMD y extrae el motor,
// la aplicación de escritorio, el ícono y el desinstalador visual.
package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"click2site-ui/app"
	"click2site-ui/installer"
)

// Version inyectable vía ldflags al empaquetar.
var Version = "1.0.0"

//go:embed payload.tar.gz
var embeddedPayload []byte

//go:embed app-icon-256.png
var embeddedAppIconPNG []byte

//go:embed icon-256.png
var embeddedIconPNG []byte

//go:embed icon.ico
var embeddedIconICO []byte

func main() {
	var (
		noOpen          bool
		silentDir       string
		skipOSRegister  bool
		desktopShortcut bool
	)
	flag.BoolVar(&noOpen, "no-open", false, "no abrir la ventana gráfica (modo verificación)")
	flag.StringVar(&silentDir, "silent-dir", "", "instalar directamente en esta carpeta sin ventana (solo pruebas)")
	flag.BoolVar(&skipOSRegister, "skip-os-register", false, "no escribir accesos directos ni registro del SO (solo pruebas)")
	flag.BoolVar(&desktopShortcut, "desktop-shortcut", true, "crear acceso directo en el Escritorio al instalar en modo silencioso")
	flag.Parse()

	if silentDir != "" {
		err := installer.RunInstall(embeddedPayload, installer.Options{
			TargetDir:       silentDir,
			DesktopShortcut: desktopShortcut && !skipOSRegister,
			StartMenu:       !skipOSRegister,
			SkipOSRegister:  skipOSRegister,
			Version:         Version,
		}, func(ev installer.ProgressEvent) {
			fmt.Fprintf(os.Stdout, "[%d%%] %s\n", ev.Percent, ev.Message)
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "error de instalación: %v\n", err)
			os.Exit(1)
		}
		return
	}

	srv, err := installer.NewWizardServer("install", Version, embeddedPayload)
	if err != nil {
		fmt.Fprintf(os.Stderr, "click2site-setup: %v\n", err)
		os.Exit(1)
	}
	srv.AppIconPNG = embeddedAppIconPNG
	srv.IconPNG = embeddedIconPNG
	srv.IconICO = embeddedIconICO
	srv.SkipOSRegister = skipOSRegister

	url, err := srv.Listen()
	if err != nil {
		fmt.Fprintf(os.Stderr, "click2site-setup: %v\n", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stdout, "Click2Site-setup escuchando en %s\n", url)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv.OnQuit = stop

	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve() }()

	if !noOpen {
		profDir := filepath.Join(os.TempDir(), fmt.Sprintf("click2site-setup-ui-%d", os.Getpid()))
		defer os.RemoveAll(profDir)
		if win, werr := app.OpenDesktopWindow(app.DesktopWindowOptions{
			URL:        url,
			ProfileDir: profDir,
			Width:      1060,
			Height:     690,
			AppClass:   "Suiso-setup",
		}); werr == nil && win.Dedicated {
			go func() {
				_ = win.Wait()
				for {
					time.Sleep(2 * time.Second)
					if srv.IsBusy() {
						continue
					}
					last := srv.LastActivity()
					if last.IsZero() {
						if time.Since(win.StartedAt) > 30*time.Second {
							stop()
							return
						}
						continue
					}
					if time.Since(last) > 90*time.Second {
						stop()
						return
					}
				}
			}()
		}
	}

	select {
	case <-ctx.Done():
		shCtx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		_ = srv.Shutdown(shCtx)
	case err := <-errCh:
		if err != nil && err.Error() != "http: Server closed" {
			fmt.Fprintf(os.Stderr, "click2site-setup: %v\n", err)
			os.Exit(1)
		}
	}
}
