// Package installer implementa el instalador y desinstalador visual multiplataforma
// de prompt2site (IN-1 a IN-6), sin ventanas CMD, sin dependencias externas y con
// el diseño de 5 pasos + barra lateral azul del PDF de referencia.
package installer

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Options configura una instalación visual ejecutada por el asistente de 5 pasos.
type Options struct {
	TargetDir          string   `json:"targetDir"`
	DesktopShortcut    bool     `json:"desktopShortcut"`
	StartMenu          bool     `json:"startMenu"`
	DownloadTunnelTool bool     `json:"downloadTunnelTool"` // doctor --fix (recomendado, marcado por defecto)
	EnableAutostart    bool     `json:"enableAutostart"`    // autostart on (apagado por defecto)
	InstallAISkills    bool     `json:"installAiSkills"`    // install-skill (apagado por defecto)
	OpenWithGroups     []string `json:"openWithGroups"`     // grupos elegidos para "Abrir con" (vacío por defecto)
	AddToPath          bool     `json:"addToPath"`
	SkipOSRegister     bool     `json:"skipOsRegister"` // usado en tests aislados
	Version            string   `json:"version"`
}

// ProgressEvent informa el avance real paso a paso a la ventana del instalador.
type ProgressEvent struct {
	Step    string `json:"step"`
	Percent int    `json:"percent"`
	Message string `json:"message"`
	Status  string `json:"status"` // "running", "ok", "warn"
	Done    bool   `json:"done"`
}

// ExtractPayload descomprime un archivo tar.gz embebido en destDir de forma segura
// (bloqueando path traversal) y devuelve el tamaño total extraído en bytes.
func ExtractPayload(payloadTarGz []byte, destDir string) (int64, []string, error) {
	if len(payloadTarGz) == 0 {
		return 0, nil, errors.New("paquete de instalación vacío")
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return 0, nil, err
	}
	gr, err := gzip.NewReader(bytes.NewReader(payloadTarGz))
	if err != nil {
		return 0, nil, fmt.Errorf("leyendo paquete comprimido: %w", err)
	}
	defer gr.Close()

	tr := tar.NewReader(gr)
	cleanDest, err := filepath.Abs(destDir)
	if err != nil {
		return 0, nil, err
	}
	cleanDest = filepath.Clean(cleanDest)
	var total int64
	var files []string

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return total, files, fmt.Errorf("leyendo entrada del paquete: %w", err)
		}
		if hdr.Typeflag == tar.TypeSymlink || hdr.Typeflag == tar.TypeLink {
			return total, files, fmt.Errorf("enlace prohibido en paquete: %q", hdr.Name)
		}
		if strings.ContainsRune(hdr.Name, 0) || strings.Contains(hdr.Name, "\\") {
			return total, files, fmt.Errorf("ruta inválida en paquete: %q", hdr.Name)
		}
		if strings.HasPrefix(hdr.Name, "/") {
			return total, files, fmt.Errorf("ruta absoluta prohibida en paquete: %q", hdr.Name)
		}
		for _, seg := range strings.Split(strings.TrimSuffix(hdr.Name, "/"), "/") {
			if seg == ".." || strings.Contains(seg, ":") {
				return total, files, fmt.Errorf("ruta insegura en paquete: %q", hdr.Name)
			}
		}
		rel := filepath.Clean(filepath.FromSlash(hdr.Name))
		if rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
			return total, files, fmt.Errorf("ruta inválida en paquete: %q", hdr.Name)
		}
		dst := filepath.Join(cleanDest, rel)
		relCheck, relErr := filepath.Rel(cleanDest, dst)
		if relErr != nil || relCheck == "." || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(os.PathSeparator)) || filepath.IsAbs(relCheck) {
			return total, files, fmt.Errorf("ruta fuera del destino: %q", hdr.Name)
		}
		if err := rejectSymlinkParent(cleanDest, relCheck); err != nil {
			return total, files, err
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return total, files, err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return total, files, err
			}
			mode := os.FileMode(hdr.Mode) & 0o777
			if mode == 0 {
				mode = 0o644
			}
			mode |= 0o600
			tmp := dst + ".installing"
			out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return total, files, err
			}
			n, copyErr := io.Copy(out, tr)
			closeErr := out.Close()
			if copyErr != nil {
				_ = os.Remove(tmp)
				return total, files, copyErr
			}
			if closeErr != nil {
				_ = os.Remove(tmp)
				return total, files, closeErr
			}
			if err := os.Rename(tmp, dst); err != nil {
				_ = os.Remove(dst)
				if err2 := os.Rename(tmp, dst); err2 != nil {
					_ = os.Remove(tmp)
					return total, files, err2
				}
			}
			total += n
			files = append(files, filepath.ToSlash(rel))
		}
	}
	return total, files, nil
}

func rejectSymlinkParent(cleanDest, relPath string) error {
	cur := cleanDest
	for _, seg := range strings.Split(filepath.ToSlash(relPath), "/") {
		if seg == "" || seg == "." {
			continue
		}
		cur = filepath.Join(cur, seg)
		fi, err := os.Lstat(cur)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("directorio o archivo destino es symlink prohibido: %q", relPath)
		}
	}
	return nil
}

// RunInstall ejecuta la instalación completa paso a paso notificando progreso real.
func RunInstall(payloadTarGz []byte, opts Options, emit func(ProgressEvent)) error {
	if emit == nil {
		emit = func(ProgressEvent) {}
	}
	target := strings.TrimSpace(opts.TargetDir)
	if target == "" {
		target = DefaultInstallDir()
	}
	if opts.Version == "" {
		opts.Version = "1.0.0"
	}

	emit(ProgressEvent{Step: "extract", Percent: 18, Message: "Copiando los archivos del programa", Status: "running"})
	if !opts.SkipOSRegister {
		StopRunningInDir(target)
	}
	totalBytes, files, err := ExtractPayload(payloadTarGz, target)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return errors.New("el instalador no contiene archivos para copiar (compilá con scripts/build-packages.go)")
	}
	emit(ProgressEvent{Step: "extract", Percent: 40, Message: "Copiando los archivos del programa", Status: "ok"})

	if !opts.SkipOSRegister {
		emit(ProgressEvent{Step: "shortcuts", Percent: 52, Message: "Creando el acceso directo", Status: "running"})
		opts.StartMenu = true
		if err := CreateShortcuts(target, opts); err != nil {
			return fmt.Errorf("creando accesos directos: %w", err)
		}
		if opts.AddToPath {
			_ = AddToUserPath(target)
		}
		sizeKB := int(totalBytes / 1024)
		if sizeKB < 1024 {
			sizeKB = 1024
		}
		if err := RegisterUninstall(target, opts.Version, sizeKB); err != nil {
			return fmt.Errorf("registrando desinstalador: %w", err)
		}
		if len(opts.OpenWithGroups) > 0 {
			emit(ProgressEvent{Step: "openwith", Percent: 66, Message: "Registrando opciones de «Abrir con Fischglas» (HKCU)", Status: "running"})
			if err := RegisterOpenWith(target, opts.OpenWithGroups); err != nil {
				emit(ProgressEvent{Step: "openwith", Percent: 68, Message: "«Abrir con» omitido (podés configurarlo luego en Windows)", Status: "warn"})
			} else {
				emit(ProgressEvent{Step: "openwith", Percent: 68, Message: "Opciones de «Abrir con Fischglas» registradas (sin cambiar tus predeterminados)", Status: "ok"})
			}
		}
		emit(ProgressEvent{Step: "shortcuts", Percent: 62, Message: "Creando el acceso directo", Status: "ok"})

		if opts.DownloadTunnelTool {
			emit(ProgressEvent{Step: "cloudflared", Percent: 74, Message: "Descargando la herramienta del enlace (github.com)", Status: "running"})
			if err := RunPostInstallEngine(target, "doctor", "--fix"); err != nil {
				emit(ProgressEvent{Step: "cloudflared", Percent: 82, Message: "Herramienta del enlace pendiente (podés instalarla al abrir la app)", Status: "warn"})
			} else {
				emit(ProgressEvent{Step: "cloudflared", Percent: 82, Message: "Descargando la herramienta del enlace (github.com)", Status: "ok"})
			}
		}

		if opts.EnableAutostart {
			emit(ProgressEvent{Step: "autostart", Percent: 88, Message: "Activando inicio automático al encender la compu", Status: "running"})
			if err := RunPostInstallEngine(target, "autostart", "on"); err != nil {
				emit(ProgressEvent{Step: "autostart", Percent: 90, Message: "Inicio automático (se puede activar en Mis sitios)", Status: "warn"})
			} else {
				emit(ProgressEvent{Step: "autostart", Percent: 90, Message: "Activando inicio automático al encender la compu", Status: "ok"})
			}
		}

		if opts.InstallAISkills {
			emit(ProgressEvent{Step: "skills", Percent: 94, Message: "Conectando con asistentes de IA", Status: "running"})
			if err := RunPostInstallEngine(target, "install-skill"); err != nil {
				emit(ProgressEvent{Step: "skills", Percent: 96, Message: "Asistentes de IA (opcional, sin detectar clientes)", Status: "warn"})
			} else {
				emit(ProgressEvent{Step: "skills", Percent: 96, Message: "Conectando con asistentes de IA", Status: "ok"})
			}
		}
	}

	emit(ProgressEvent{Step: "done", Percent: 100, Message: "La instalación terminó sin problemas.", Status: "ok", Done: true})
	return nil
}
