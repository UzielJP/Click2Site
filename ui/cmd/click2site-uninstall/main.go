// prompt2site-uninstall es el desinstalador visual de prompt2site (IN-5).
// Se invoca desde "Aplicaciones instaladas" de Windows o el menú del sistema sin consola CMD.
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

var Version = "1.0.0"

//go:embed icon-256.png
var embeddedIconPNG []byte

//go:embed icon.ico
var embeddedIconICO []byte

func main() {
	var (
		dirFlag string
		noOpen  bool
	)
	flag.StringVar(&dirFlag, "dir", "", "carpeta de instalación a quitar")
	flag.BoolVar(&noOpen, "no-open", false, "no abrir la ventana gráfica")
	flag.Parse()

	targetDir := dirFlag
	if targetDir == "" {
		if exe, err := os.Executable(); err == nil {
			targetDir = filepath.Dir(exe)
		} else {
			targetDir = installer.DefaultInstallDir()
		}
	}

	srv, err := installer.NewWizardServer("uninstall", Version, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "click2site-uninstall: %v\n", err)
		os.Exit(1)
	}
	srv.DefaultDir = targetDir
	srv.IconPNG = embeddedIconPNG
	srv.IconICO = embeddedIconICO

	url, err := srv.Listen()
	if err != nil {
		fmt.Fprintf(os.Stderr, "click2site-uninstall: %v\n", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv.OnQuit = stop

	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve() }()

	if !noOpen {
		profDir := filepath.Join(os.TempDir(), fmt.Sprintf("click2site-uninstall-ui-%d", os.Getpid()))
		defer os.RemoveAll(profDir)
		if win, werr := app.OpenDesktopWindow(app.DesktopWindowOptions{
			URL:        url,
			ProfileDir: profDir,
			Width:      820,
			Height:     560,
			AppClass:   "Suiso-uninstall",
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
			fmt.Fprintf(os.Stderr, "click2site-uninstall: %v\n", err)
			os.Exit(1)
		}
	}
}
