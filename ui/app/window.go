package app

import (
	"os/exec"
	"time"
)

// DesktopWindowOptions configura el lanzamiento de la ventana propia de escritorio
// (modo aplicación independiente sin pestañas ni barra de direcciones del navegador).
type DesktopWindowOptions struct {
	URL        string
	ProfileDir string
	Width      int
	Height     int
	AppClass   string // usado en Linux (StartupWMClass)
}

// DesktopWindow representa una ventana de escritorio lanzada por la app o el instalador.
type DesktopWindow struct {
	Dedicated bool // true si abrió una ventana propia dedicada (no pestaña de navegador)
	Browser   string
	StartedAt time.Time
	cmd       *exec.Cmd
}

// Wait espera a que el usuario cierre la ventana dedicada.
// Si no fue una ventana dedicada (fallback al navegador), vuelve inmediatamente.
func (w *DesktopWindow) Wait() error {
	if w == nil || !w.Dedicated || w.cmd == nil {
		return nil
	}
	return w.cmd.Wait()
}
