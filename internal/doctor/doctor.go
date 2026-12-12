// Package doctor revisa el entorno que prompt2site necesita: cloudflared, ssh,
// puertos y permisos del directorio de estado. Fix corrige lo corregible
// (descarga cloudflared verificado).
package doctor

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"click2site/internal/state"
	"click2site/internal/tunnel"
)

// Check es el resultado de una revisión.
type Check struct {
	Name   string `json:"name"`
	Status string `json:"status"` // "ok" | "warn" | "error"
	Detail string `json:"detail,omitempty"`
}

// Run revisa cloudflared, ssh, puertos y permisos.
func Run() []Check {
	checks := make([]Check, 0, 5)

	if p, ok := tunnel.FindBinary(); ok {
		checks = append(checks, Check{Name: "cloudflared", Status: "ok", Detail: p})
	} else {
		checks = append(checks, Check{Name: "cloudflared", Status: "error", Detail: "no encontrado; ejecutá `prompt2site doctor --fix` para descargarlo"})
	}

	if p, err := exec.LookPath("ssh"); err == nil {
		checks = append(checks, Check{Name: "ssh", Status: "ok", Detail: p})
	} else {
		checks = append(checks, Check{Name: "ssh", Status: "warn", Detail: "no encontrado; el respaldo ssh (localhost.run) no estará disponible"})
	}

	if ln, err := net.Listen("tcp", "127.0.0.1:0"); err == nil {
		ln.Close()
		checks = append(checks, Check{Name: "puertos", Status: "ok", Detail: "se puede escuchar en 127.0.0.1"})
	} else {
		checks = append(checks, Check{Name: "puertos", Status: "error", Detail: err.Error()})
	}

	dir, err := state.Dir()
	if err != nil {
		checks = append(checks, Check{Name: "directorio de estado", Status: "error", Detail: err.Error()})
		return checks
	}
	if err := state.Ensure(dir); err != nil {
		checks = append(checks, Check{Name: "directorio de estado", Status: "error", Detail: err.Error()})
		return checks
	}
	probe := filepath.Join(dir, ".write-test")
	if err := os.WriteFile(probe, []byte("x"), 0o600); err != nil {
		checks = append(checks, Check{Name: "directorio de estado", Status: "error", Detail: "no se puede escribir: " + err.Error()})
		return checks
	}
	os.Remove(probe)
	switch {
	case runtime.GOOS == "windows":
		checks = append(checks, Check{Name: "directorio de estado", Status: "ok", Detail: dir})
	default:
		if fi, err := os.Stat(dir); err == nil && fi.Mode().Perm() == 0o700 {
			checks = append(checks, Check{Name: "directorio de estado", Status: "ok", Detail: dir + " (0700)"})
		} else {
			checks = append(checks, Check{Name: "directorio de estado", Status: "warn", Detail: dir + " (permisos no restrictivos)"})
		}
	}
	return checks
}

// Fix corrige lo corregible: descarga cloudflared verificado si falta.
func Fix() (Check, error) {
	if p, ok := tunnel.FindBinary(); ok {
		return Check{Name: "cloudflared", Status: "ok", Detail: p}, nil
	}
	p, err := tunnel.EnsureBinary()
	if err != nil {
		return Check{Name: "cloudflared", Status: "error", Detail: err.Error()}, err
	}
	return Check{Name: "cloudflared", Status: "ok", Detail: p}, nil
}
