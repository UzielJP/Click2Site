//go:build darwin

package app

import (
	"context"
	"errors"
	"os/exec"
	"strings"
)

// PickFolder abre el selector nativo de carpetas de macOS (AP-3).
func PickFolder(ctx context.Context) (string, error) {
	out, err := exec.CommandContext(ctx, "osascript", "-e", `POSIX path of (choose folder with prompt "Elegí la carpeta para publicar")`).Output()
	if err != nil {
		return "", err
	}
	chosen := strings.TrimSpace(string(out))
	if chosen == "" {
		return "", errors.New("selección cancelada")
	}
	return chosen, nil
}

// OpenURL abre una URL en el navegador predeterminado de macOS.
func OpenURL(url string) error {
	return exec.Command("open", url).Start()
}
