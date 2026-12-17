//go:build windows

package autostart

import (
	"errors"
	"strings"
	"testing"
)

func TestWindowsAutostartInstallStatusRemoveMocked(t *testing.T) {
	orig := runRegCmd
	t.Cleanup(func() { runRegCmd = orig })

	store := map[string]string{}
	runRegCmd = func(args ...string) ([]byte, error) {
		if len(args) < 4 {
			return nil, errors.New("bad args")
		}
		op := args[0]
		var name, data string
		for i := 0; i < len(args)-1; i++ {
			if args[i] == "/v" {
				name = args[i+1]
			}
			if args[i] == "/d" {
				data = args[i+1]
			}
		}
		switch op {
		case "add":
			store[name] = data
			return []byte("OK"), nil
		case "delete":
			if _, ok := store[name]; !ok {
				return []byte("not found"), errors.New("exit 1")
			}
			delete(store, name)
			return []byte("OK"), nil
		case "query":
			if v, ok := store[name]; ok {
				return []byte(v), nil
			}
			return []byte("not found"), errors.New("exit 1")
		default:
			return nil, errors.New("unknown op")
		}
	}

	m := New()
	if ok, err := m.Status(); err != nil || ok {
		t.Fatalf("Status inicial: ok=%v err=%v", ok, err)
	}
	store[legacyTaskName] = `"old.exe" daemon`
	if ok, err := m.Status(); err != nil || !ok {
		t.Fatalf("Status legacy: ok=%v err=%v", ok, err)
	}
	if err := m.Install(`C:\Apps\click2site.exe`); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if _, hasLegacy := store[legacyTaskName]; hasLegacy {
		t.Fatal("Install debía limpiar el registro legacy")
	}
	if !strings.Contains(store[taskName], "click2site.exe") {
		t.Fatalf("valor inesperado: %q", store[taskName])
	}
	if ok, err := m.Status(); err != nil || !ok {
		t.Fatalf("Status tras Install: ok=%v err=%v", ok, err)
	}
	if err := m.Remove(); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if ok, err := m.Status(); err != nil || ok {
		t.Fatalf("Status tras Remove: ok=%v err=%v", ok, err)
	}
	// Remove idempotente cuando ya no existe.
	if err := m.Remove(); err != nil {
		t.Fatalf("Remove idempotente falló: %v", err)
	}
}
