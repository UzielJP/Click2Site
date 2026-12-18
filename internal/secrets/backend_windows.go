//go:build windows

package secrets

import (
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

const (
	credTypeGeneric           = 1
	credPersistLocalMac       = 2
	winErrNotFound            = 1168
	winErrNoLogonSession      = 1312
	windowsTargetPrefix       = "suiso:"
	legacyFischglasWinPrefix  = "fischglas:"
	legacyClick2SiteWinPrefix = "click2site:"
	legacyWindowsTargetPrefix = "prompt2site:"
)

var (
	advapi32       = syscall.NewLazyDLL("advapi32.dll")
	procCredWrite  = advapi32.NewProc("CredWriteW")
	procCredRead   = advapi32.NewProc("CredReadW")
	procCredDelete = advapi32.NewProc("CredDeleteW")
	procCredEnum   = advapi32.NewProc("CredEnumerateW")
	procCredFree   = advapi32.NewProc("CredFree")
)

// credentialW coincide con el layout de CREDENTIALW de wincred.h.
type credentialW struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        syscall.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

type windowsBackend struct{}

func newOSBackend() Backend { return windowsBackend{} }

func (windowsBackend) Name() string { return "windows-credman" }

func (windowsBackend) Available() bool {
	return procCredRead.Find() == nil && procCredWrite.Find() == nil
}

func (windowsBackend) Set(name, value string) error {
	target, err := syscall.UTF16PtrFromString(windowsTargetPrefix + name)
	if err != nil {
		return err
	}
	user, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	blob := []byte(value)
	var blobPtr *byte
	if len(blob) > 0 {
		blobPtr = &blob[0]
	}
	cred := credentialW{
		Type:               credTypeGeneric,
		TargetName:         target,
		CredentialBlobSize: uint32(len(blob)),
		CredentialBlob:     blobPtr,
		Persist:            credPersistLocalMac,
		UserName:           user,
	}
	r1, _, callErr := procCredWrite.Call(uintptr(unsafe.Pointer(&cred)), 0)
	runtime.KeepAlive(target)
	runtime.KeepAlive(user)
	runtime.KeepAlive(blob)
	runtime.KeepAlive(&cred)
	if r1 == 0 {
		return mapWinCredErr("CredWriteW", callErr)
	}
	return nil
}

func (windowsBackend) Get(name string) (string, error) {
	for _, prefix := range []string{windowsTargetPrefix, legacyFischglasWinPrefix, legacyClick2SiteWinPrefix, legacyWindowsTargetPrefix} {
		val, err := readWindowsCred(prefix + name)
		if err == nil {
			return val, nil
		}
		if err != ErrNotFound {
			return "", err
		}
	}
	return "", ErrNotFound
}

func readWindowsCred(fullTarget string) (string, error) {
	target, err := syscall.UTF16PtrFromString(fullTarget)
	if err != nil {
		return "", err
	}
	var credPtr *credentialW
	r1, _, callErr := procCredRead.Call(
		uintptr(unsafe.Pointer(target)),
		uintptr(credTypeGeneric),
		0,
		uintptr(unsafe.Pointer(&credPtr)),
	)
	runtime.KeepAlive(target)
	if r1 == 0 {
		return "", mapWinCredErr("CredReadW", callErr)
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(credPtr)))

	if credPtr.CredentialBlobSize == 0 || credPtr.CredentialBlob == nil {
		return "", nil
	}
	data := unsafe.Slice(credPtr.CredentialBlob, credPtr.CredentialBlobSize)
	return string(data), nil
}

func (windowsBackend) Delete(name string) error {
	var firstErr error
	deletedAny := false
	for _, prefix := range []string{windowsTargetPrefix, legacyFischglasWinPrefix, legacyClick2SiteWinPrefix, legacyWindowsTargetPrefix} {
		err := deleteWindowsCred(prefix + name)
		if err == nil {
			deletedAny = true
		} else if err != ErrNotFound && firstErr == nil {
			firstErr = err
		}
	}
	if deletedAny {
		return nil
	}
	if firstErr != nil {
		return firstErr
	}
	return ErrNotFound
}

func deleteWindowsCred(fullTarget string) error {
	target, err := syscall.UTF16PtrFromString(fullTarget)
	if err != nil {
		return err
	}
	r1, _, callErr := procCredDelete.Call(
		uintptr(unsafe.Pointer(target)),
		uintptr(credTypeGeneric),
		0,
	)
	runtime.KeepAlive(target)
	if r1 == 0 {
		return mapWinCredErr("CredDeleteW", callErr)
	}
	return nil
}

func (windowsBackend) List() ([]string, error) {
	seen := make(map[string]bool)
	var out []string
	for _, prefix := range []string{windowsTargetPrefix, legacyFischglasWinPrefix, legacyClick2SiteWinPrefix, legacyWindowsTargetPrefix} {
		items, err := listWindowsCredPrefix(prefix)
		if err != nil {
			return nil, err
		}
		for _, n := range items {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	return out, nil
}

func listWindowsCredPrefix(prefix string) ([]string, error) {
	filter, err := syscall.UTF16PtrFromString(prefix + "*")
	if err != nil {
		return nil, err
	}
	var count uint32
	var credsPtr **credentialW
	r1, _, callErr := procCredEnum.Call(
		uintptr(unsafe.Pointer(filter)),
		0,
		uintptr(unsafe.Pointer(&count)),
		uintptr(unsafe.Pointer(&credsPtr)),
	)
	runtime.KeepAlive(filter)
	if r1 == 0 {
		if errno, ok := callErr.(syscall.Errno); ok && errno == winErrNotFound {
			return nil, nil
		}
		return nil, mapWinCredErr("CredEnumerateW", callErr)
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(credsPtr)))

	ptrs := unsafe.Slice(credsPtr, count)
	out := make([]string, 0, len(ptrs))
	for _, cp := range ptrs {
		if cp == nil || cp.TargetName == nil {
			continue
		}
		t := utf16PtrToString(cp.TargetName)
		if strings.HasPrefix(t, prefix) {
			out = append(out, strings.TrimPrefix(t, prefix))
		}
	}
	return out, nil
}

func utf16PtrToString(p *uint16) string {
	if p == nil {
		return ""
	}
	var buf []uint16
	for ptr := p; *ptr != 0; ptr = (*uint16)(unsafe.Add(unsafe.Pointer(ptr), unsafe.Sizeof(*ptr))) {
		buf = append(buf, *ptr)
		if len(buf) > 4096 {
			break
		}
	}
	return syscall.UTF16ToString(buf)
}

func mapWinCredErr(op string, err error) error {
	if errno, ok := err.(syscall.Errno); ok {
		switch errno {
		case winErrNotFound:
			return ErrNotFound
		case winErrNoLogonSession:
			return ErrLocked
		}
	}
	return fmt.Errorf("windows credman %s: %w", op, err)
}
