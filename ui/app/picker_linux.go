//go:build linux

package app

import (
	"context"
	"errors"
	"os/exec"
	"strings"
)

// PickFolder abre el selector nativo de carpetas en Linux (zenity o kdialog, AP-3).
func PickFolder(ctx context.Context) (string, error) {
	if p, err := exec.LookPath("zenity"); err == nil {
		out, err := exec.CommandContext(ctx, p, "--file-selection", "--directory", "--title=Elegí una carpeta").Output()
		if err != nil {
			return "", err
		}
		if chosen := strings.TrimSpace(string(out)); chosen != "" {
			return chosen, nil
		}
		return "", errors.New("selección cancelada")
	}
	if p, err := exec.LookPath("kdialog"); err == nil {
		out, err := exec.CommandContext(ctx, p, "--getexistingdirectory").Output()
		if err != nil {
			return "", err
		}
		if chosen := strings.TrimSpace(string(out)); chosen != "" {
			return chosen, nil
		}
		return "", errors.New("selección cancelada")
	}
	return "", errors.New("no se encontró zenity ni kdialog; escribí o arrastrá la ruta de la carpeta")
}

// OpenURL abre una URL en el navegador predeterminado en Linux.
func OpenURL(url string) error {
	return exec.Command("xdg-open", url).Start()
}
