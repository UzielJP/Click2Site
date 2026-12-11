//go:build windows

package app

import "testing"

func TestWindowsFileOpenDialogCOMAvailable(t *testing.T) {
	if err := verifyFileOpenDialogAvailable(); err != nil {
		t.Fatalf("IFileOpenDialog (FOS_PICKFOLDERS) no se pudo instanciar vía COM: %v", err)
	}
	hwnd := newTopMostOwnerHWND()
	if hwnd == 0 {
		t.Fatalf("newTopMostOwnerHWND devolvió HWND 0")
	}
	_, _, _ = procDestroyWindow.Call(hwnd)
}
