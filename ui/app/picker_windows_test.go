//go:build windows

package app

import (
	"context"
	"runtime"
	"testing"
	"time"
)

func TestWindowsFileOpenDialogCOMAvailable(t *testing.T) {
	if err := verifyFileOpenDialogAvailable(); err != nil {
		t.Fatalf("IFileOpenDialog (FOS_PICKFOLDERS) no se pudo instanciar vía COM: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		for i := 0; i < 10; i++ {
			hwnd := newTopMostOwnerHWND()
			if hwnd == 0 {
				done <- errNilOwnerHWND
				return
			}
			ok, _, _ := procDestroyWindow.Call(hwnd)
			if ok == 0 {
				done <- errDestroyOwnerHWND
				return
			}
		}
		done <- nil
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("newTopMostOwnerHWND se bloqueó (posible deadlock Win32)")
	}
}

func TestPickFolderReturnsImmediatelyOnCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if _, err := PickFolder(ctx); err == nil {
		t.Fatal("PickFolder con contexto cancelado debía devolver error")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("PickFolder tardó demasiado en cancelar: %v", time.Since(start))
	}
}

type staticErr string

func (e staticErr) Error() string { return string(e) }

const (
	errNilOwnerHWND     staticErr = "newTopMostOwnerHWND devolvió HWND 0"
	errDestroyOwnerHWND staticErr = "DestroyWindow devolvió 0 al cerrar owner HWND"
)
