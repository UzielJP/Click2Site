//go:build !windows && !darwin && !linux

package app

import (
	"context"
	"errors"
)

func PickFolder(_ context.Context) (string, error) {
	return "", errors.New("selector nativo no disponible en esta plataforma")
}

func OpenURL(_ string) error {
	return errors.New("apertura de navegador no soportada en esta plataforma")
}
