//go:build windows

package app

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	modOle32    = syscall.NewLazyDLL("ole32.dll")
	modUser32   = syscall.NewLazyDLL("user32.dll")
	modShell32  = syscall.NewLazyDLL("shell32.dll")
	modKernel32 = syscall.NewLazyDLL("kernel32.dll")

	procCoInitializeEx             = modOle32.NewProc("CoInitializeEx")
	procCoUninitialize             = modOle32.NewProc("CoUninitialize")
	procCoCreateInstance           = modOle32.NewProc("CoCreateInstance")
	procCoTaskMemFree              = modOle32.NewProc("CoTaskMemFree")
	procCreateWindowExW            = modUser32.NewProc("CreateWindowExW")
	procDestroyWindow              = modUser32.NewProc("DestroyWindow")
	procShowWindow                 = modUser32.NewProc("ShowWindow")
	procSetLayeredWindowAttributes = modUser32.NewProc("SetLayeredWindowAttributes")
	procGetForegroundWindow        = modUser32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcessId   = modUser32.NewProc("GetWindowThreadProcessId")
	procAttachThreadInput          = modUser32.NewProc("AttachThreadInput")
	procSetForegroundWindow        = modUser32.NewProc("SetForegroundWindow")
	procBringWindowToTop           = modUser32.NewProc("BringWindowToTop")
	procGetCurrentThreadId         = modKernel32.NewProc("GetCurrentThreadId")
	procSHBrowseForFolderW         = modShell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDList        = modShell32.NewProc("SHGetPathFromIDListW")
)

const (
	wsExTopMost    = 0x00000008
	wsExToolWindow = 0x00000080
	wsExLayered    = 0x00080000
	wsPopup        = 0x80000000
	lwaAlpha       = 0x00000002
	swShow         = 5
)

// newTopMostOwnerHWND crea una ventana propietaria transparente WS_EX_TOPMOST en el
// hilo STA actual y enlaza brevemente el input al hilo de la ventana en primer plano
// para que IFileOpenDialog aparezca SIEMPRE superpuesto por delante de prompt2site.
func newTopMostOwnerHWND() uintptr {
	cls, _ := syscall.UTF16PtrFromString("STATIC")
	hwnd, _, _ := procCreateWindowExW.Call(
		wsExTopMost|wsExToolWindow|wsExLayered,
		uintptr(unsafe.Pointer(cls)),
		0,
		wsPopup,
		0, 0, 1, 1,
		0, 0, 0, 0,
	)
	if hwnd == 0 {
		return 0
	}
	_, _, _ = procSetLayeredWindowAttributes.Call(hwnd, 0, 0, lwaAlpha)
	_, _, _ = procShowWindow.Call(hwnd, swShow)

	fg, _, _ := procGetForegroundWindow.Call()
	curTid, _, _ := procGetCurrentThreadId.Call()
	var fgTid uintptr
	if fg != 0 {
		fgTid, _, _ = procGetWindowThreadProcessId.Call(fg, 0)
	}
	attached := fgTid != 0 && fgTid != curTid
	if attached {
		_, _, _ = procAttachThreadInput.Call(curTid, fgTid, 1)
	}
	_, _, _ = procBringWindowToTop.Call(hwnd)
	_, _, _ = procSetForegroundWindow.Call(hwnd)
	if attached {
		_, _, _ = procAttachThreadInput.Call(curTid, fgTid, 0)
	}
	return hwnd
}

type comGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	// CLSID_FileOpenDialog = {DC1C5A9C-E88A-4DDE-A5A1-60F82A20AEF7}
	clsidFileOpenDialog = comGUID{0xDC1C5A9C, 0xE88A, 0x4DDE, [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}}
	// IID_IFileOpenDialog = {D57C7288-D4AD-4768-BE02-9D969532D960}
	iidIFileOpenDialog = comGUID{0xD57C7288, 0xD4AD, 0x4768, [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60}}
)

const (
	coinitApartmentThreaded = 0x2
	coinitDisableOle1DDE    = 0x4
	clsctxInprocServer      = 0x1

	fosPickFolders     = 0x00000020
	fosForceFileSystem = 0x00000040
	fosPathMustExist   = 0x00000800
	fosNoChangeDir     = 0x00000008

	sigdnFileSysPath = 0x80058000

	hrCancelled = 0x800704C7 // HRESULT_FROM_WIN32(ERROR_CANCELLED)
)

// vtable offsets de IFileOpenDialog (hereda de IFileDialog -> IModalWindow -> IUnknown):
//
//	0: QueryInterface, 1: AddRef, 2: Release, 3: Show(hwnd)
//	9: SetOptions(fos), 10: GetOptions(*fos), 17: SetTitle(pszTitle), 20: GetResult(**IShellItem)
//
// vtable offsets de IShellItem (hereda de IUnknown):
//
//	2: Release, 5: GetDisplayName(sigdnName, **ppszName)
type comObject struct {
	vtbl *[32]uintptr
}

func comRelease(obj *comObject) {
	if obj != nil {
		_, _, _ = syscall.SyscallN(obj.vtbl[2], uintptr(unsafe.Pointer(obj)))
	}
}

// PickFolder abre el selector moderno nativo de carpetas de Windows (IFileOpenDialog
// con FOS_PICKFOLDERS) directamente en proceso, sin PowerShell y siempre al frente
// de la ventana activa de prompt2site (AP-3, DK-5).
func PickFolder(ctx context.Context) (string, error) {
	type result struct {
		path string
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		p, err := pickFolderCOM("Elegí la carpeta que querés convertir en sitio web")
		if err != nil && !errors.Is(err, errPickerCancelled) {
			// Respaldo Win32 directo (SHBrowseForFolderW) si COM IFileOpenDialog no está disponible.
			if p2, err2 := pickFolderSHBrowse("Elegí la carpeta que querés convertir en sitio web"); err2 == nil {
				ch <- result{path: p2}
				return
			}
		}
		ch <- result{path: p, err: err}
	}()

	select {
	case r := <-ch:
		return r.path, r.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

var errPickerCancelled = errors.New("selección cancelada")

func pickFolderCOM(title string) (string, error) {
	hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded|coinitDisableOle1DDE)
	if int32(hr) >= 0 {
		defer procCoUninitialize.Call()
	}

	var dlg *comObject
	hr, _, _ = procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidFileOpenDialog)),
		0,
		clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidIFileOpenDialog)),
		uintptr(unsafe.Pointer(&dlg)),
	)
	if int32(hr) < 0 || dlg == nil {
		return "", fmt.Errorf("CoCreateInstance(FileOpenDialog): 0x%08x", uint32(hr))
	}
	defer comRelease(dlg)

	var opts uint32
	hr, _, _ = syscall.SyscallN(dlg.vtbl[10], uintptr(unsafe.Pointer(dlg)), uintptr(unsafe.Pointer(&opts)))
	if int32(hr) >= 0 {
		opts |= fosPickFolders | fosForceFileSystem | fosPathMustExist | fosNoChangeDir
		_, _, _ = syscall.SyscallN(dlg.vtbl[9], uintptr(unsafe.Pointer(dlg)), uintptr(opts))
	}

	if titleUTF16, err := syscall.UTF16PtrFromString(title); err == nil {
		_, _, _ = syscall.SyscallN(dlg.vtbl[17], uintptr(unsafe.Pointer(dlg)), uintptr(unsafe.Pointer(titleUTF16)))
	}
	if okLabel, err := syscall.UTF16PtrFromString("Seleccionar carpeta"); err == nil {
		_, _, _ = syscall.SyscallN(dlg.vtbl[18], uintptr(unsafe.Pointer(dlg)), uintptr(unsafe.Pointer(okLabel)))
	}
	if nameLabel, err := syscall.UTF16PtrFromString("Carpeta:"); err == nil {
		_, _, _ = syscall.SyscallN(dlg.vtbl[19], uintptr(unsafe.Pointer(dlg)), uintptr(unsafe.Pointer(nameLabel)))
	}

	owner := newTopMostOwnerHWND()
	if owner != 0 {
		defer procDestroyWindow.Call(owner)
	}
	hr, _, _ = syscall.SyscallN(dlg.vtbl[3], uintptr(unsafe.Pointer(dlg)), owner)
	if uint32(hr) == hrCancelled {
		return "", errPickerCancelled
	}
	if int32(hr) < 0 {
		return "", fmt.Errorf("IFileOpenDialog.Show: 0x%08x", uint32(hr))
	}

	var item *comObject
	hr, _, _ = syscall.SyscallN(dlg.vtbl[20], uintptr(unsafe.Pointer(dlg)), uintptr(unsafe.Pointer(&item)))
	if int32(hr) < 0 || item == nil {
		return "", fmt.Errorf("IFileOpenDialog.GetResult: 0x%08x", uint32(hr))
	}
	defer comRelease(item)

	var psz *uint16
	hr, _, _ = syscall.SyscallN(item.vtbl[5], uintptr(unsafe.Pointer(item)), sigdnFileSysPath, uintptr(unsafe.Pointer(&psz)))
	if int32(hr) < 0 || psz == nil {
		return "", fmt.Errorf("IShellItem.GetDisplayName: 0x%08x", uint32(hr))
	}
	defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(psz)))

	return utf16PtrToString(psz), nil
}

// verifyFileOpenDialogAvailable comprueba en tests que IFileOpenDialog se instancia
// y configura correctamente con FOS_PICKFOLDERS sin abrir ninguna ventana modal.
func verifyFileOpenDialogAvailable() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded|coinitDisableOle1DDE)
	if int32(hr) >= 0 {
		defer procCoUninitialize.Call()
	}

	var dlg *comObject
	hr, _, _ = procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidFileOpenDialog)),
		0,
		clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidIFileOpenDialog)),
		uintptr(unsafe.Pointer(&dlg)),
	)
	if int32(hr) < 0 || dlg == nil {
		return fmt.Errorf("CoCreateInstance falló: 0x%08x", uint32(hr))
	}
	defer comRelease(dlg)

	var opts uint32
	hr, _, _ = syscall.SyscallN(dlg.vtbl[10], uintptr(unsafe.Pointer(dlg)), uintptr(unsafe.Pointer(&opts)))
	if int32(hr) < 0 {
		return fmt.Errorf("GetOptions falló: 0x%08x", uint32(hr))
	}
	opts |= fosPickFolders | fosForceFileSystem | fosPathMustExist
	hr, _, _ = syscall.SyscallN(dlg.vtbl[9], uintptr(unsafe.Pointer(dlg)), uintptr(opts))
	if int32(hr) < 0 {
		return fmt.Errorf("SetOptions falló: 0x%08x", uint32(hr))
	}
	return nil
}

type browseInfoW struct {
	hwndOwner      uintptr
	pidlRoot       uintptr
	pszDisplayName *uint16
	lpszTitle      *uint16
	ulFlags        uint32
	lpfn           uintptr
	lParam         uintptr
	iImage         int32
}

func pickFolderSHBrowse(title string) (string, error) {
	owner := newTopMostOwnerHWND()
	if owner != 0 {
		defer procDestroyWindow.Call(owner)
	}
	titlePtr, _ := syscall.UTF16PtrFromString(title)
	var display [260]uint16
	bi := browseInfoW{
		hwndOwner:      owner,
		pszDisplayName: &display[0],
		lpszTitle:      titlePtr,
		ulFlags:        0x00000001 | 0x00000040, // BIF_RETURNONLYFSDIRS | BIF_NEWDIALOGSTYLE
	}
	pidl, _, _ := procSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return "", errPickerCancelled
	}
	defer procCoTaskMemFree.Call(pidl)
	var pathBuf [4096]uint16
	ok, _, _ := procSHGetPathFromIDList.Call(pidl, uintptr(unsafe.Pointer(&pathBuf[0])))
	if ok == 0 {
		return "", errors.New("no se pudo obtener la ruta elegida")
	}
	return syscall.UTF16ToString(pathBuf[:]), nil
}

func utf16PtrToString(p *uint16) string {
	if p == nil {
		return ""
	}
	raw := unsafe.Slice(p, 32768)
	n := 0
	for n < len(raw) && raw[n] != 0 {
		n++
	}
	return syscall.UTF16ToString(raw[:n])
}

// OpenURL abre una URL en el navegador predeterminado de Windows (AP-1, AP-5).
func OpenURL(url string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}
