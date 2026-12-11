package secrets

import (
	"encoding/json"
	"errors"
	"os"
	"sort"
	"sync"
)

// fileBackend almacena credenciales en un archivo JSON 0600 únicamente cuando
// no hay llavero del sistema disponible y el usuario dio consentimiento explícito.
type fileBackend struct {
	mu   sync.Mutex
	path string
}

func newFileBackend(path string) *fileBackend {
	return &fileBackend{path: path}
}

func (f *fileBackend) Name() string    { return "file-0600" }
func (f *fileBackend) Available() bool { return f.path != "" }

func (f *fileBackend) loadLocked() (map[string]string, error) {
	data, err := os.ReadFile(f.path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (f *fileBackend) Set(name, value string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, err := f.loadLocked()
	if err != nil {
		return err
	}
	m[name] = value
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return writeFile0600(f.path, data)
}

func (f *fileBackend) Get(name string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, err := f.loadLocked()
	if err != nil {
		return "", err
	}
	v, ok := m[name]
	if !ok {
		return "", ErrNotFound
	}
	return v, nil
}

func (f *fileBackend) Delete(name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, err := f.loadLocked()
	if err != nil {
		return err
	}
	if _, ok := m[name]; !ok {
		return ErrNotFound
	}
	delete(m, name)
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return writeFile0600(f.path, data)
}

func (f *fileBackend) List() ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, err := f.loadLocked()
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out, nil
}

// MemoryBackend es un backend en memoria para pruebas unitarias y aislamiento.
type MemoryBackend struct {
	mu          sync.Mutex
	Unavailable bool
	Locked      bool
	items       map[string]string
}

func NewMemoryBackend() *MemoryBackend {
	return &MemoryBackend{items: map[string]string{}}
}

func (m *MemoryBackend) Name() string { return "memory-mock" }
func (m *MemoryBackend) Available() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return !m.Unavailable
}

func (m *MemoryBackend) Set(name, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Locked {
		return ErrLocked
	}
	m.items[name] = value
	return nil
}

func (m *MemoryBackend) Get(name string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Locked {
		return "", ErrLocked
	}
	v, ok := m.items[name]
	if !ok {
		return "", ErrNotFound
	}
	return v, nil
}

func (m *MemoryBackend) Delete(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Locked {
		return ErrLocked
	}
	if _, ok := m.items[name]; !ok {
		return ErrNotFound
	}
	delete(m.items, name)
	return nil
}

func (m *MemoryBackend) List() ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Locked {
		return nil, ErrLocked
	}
	out := make([]string, 0, len(m.items))
	for k := range m.items {
		out = append(out, k)
	}
	sort.Strings(out)
	return out, nil
}
