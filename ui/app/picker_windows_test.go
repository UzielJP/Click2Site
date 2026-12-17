//go:build windows

package app

import (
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

type staticErr string

func (e staticErr) Error() string { return string(e) }

const (
	errNilOwnerHWND     staticErr = "newTopMostOwnerHWND devolvió HWND 0"
	errDestroyOwnerHWND staticErr = "DestroyWindow devolvió 0 al cerrar owner HWND"
)
