// Package secrets implementa el almacén seguro de credenciales en el llavero
// del sistema operativo (Keychain en macOS, Credential Manager en Windows y
// secret-tool/libsecret en Linux) sin dependencias externas de Go ni secretos
// en argumentos de procesos. Si el llavero no está disponible, solo utiliza un
// archivo 0600 con consentimiento explícito (Hito 4 · CS-1).
package secrets

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	// ErrNotFound indica que la credencial pedida no existe.
	ErrNotFound = errors.New("secreto no encontrado")
	// ErrUnavailable indica que el llavero del sistema no está disponible.
	ErrUnavailable = errors.New("llavero del sistema no disponible")
	// ErrLocked indica que el llavero del sistema está bloqueado.
	ErrLocked = errors.New("el llavero del sistema está bloqueado; desbloquealo para continuar")
	// ErrConsentRequired indica que sin llavero hace falta consentimiento explícito para usar archivo 0600.
	ErrConsentRequired = errors.New("el llavero del sistema no está disponible y no hay consentimiento explícito para guardar secretos en archivo 0600")
)

var secretNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,127}$`)

// EntryMeta describe una credencial almacenada sin exponer jamás su valor.
type EntryMeta struct {
	Name      string `json:"name"`
	Type      string `json:"type,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

// Backend es la interfaz interna de almacenamiento de secretos.
// Ninguna implementación puede pasar el secreto como argumento de un proceso.
type Backend interface {
	Name() string
	Available() bool
	Set(name, value string) error
	Get(name string) (string, error)
	Delete(name string) error
	List() ([]string, error)
}

// Options configura un Store de secretos.
type Options struct {
	StateDir          string
	Backend           Backend // nil => llavero nativo del SO
	AllowFileFallback bool    // true solo con consentimiento explícito del usuario
}

// Store coordina el backend activo (llavero del SO o archivo 0600 opt-in) y un
// índice local de metadatos sin valores (nombre, tipo y fecha).
type Store struct {
	mu                sync.Mutex
	stateDir          string
	primary           Backend
	fileFallback      *fileBackend
	allowFileFallback bool
}

// New crea un Store configurado con el backend del SO (o el inyectado en opts).
func New(opts Options) *Store {
	primary := opts.Backend
	if primary == nil {
		primary = newOSBackend()
	}
	var fb *fileBackend
	if opts.StateDir != "" {
		fb = newFileBackend(filepath.Join(opts.StateDir, "secrets.json"))
	}
	return &Store{
		stateDir:          opts.StateDir,
		primary:           primary,
		fileFallback:      fb,
		allowFileFallback: opts.AllowFileFallback,
	}
}

// OpenForStateDir abre el Store estándar para stateDir. Si SUISO_DIR,
// FISCHGLAS_DIR, CLICK2SITE_DIR o PROMPT2SITE_DIR están definidos (entorno de
// pruebas aislado), utiliza el archivo 0600 dentro de stateDir para no
// contaminar el llavero real.
func OpenForStateDir(stateDir string) *Store {
	if os.Getenv("SUISO_DIR") != "" || os.Getenv("FISCHGLAS_DIR") != "" || os.Getenv("CLICK2SITE_DIR") != "" || os.Getenv("PROMPT2SITE_DIR") != "" {
		unavail := NewMemoryBackend()
		unavail.Unavailable = true
		return New(Options{
			StateDir:          stateDir,
			Backend:           unavail,
			AllowFileFallback: true,
		})
	}
	return New(Options{
		StateDir:          stateDir,
		AllowFileFallback: HasFileFallbackConsent(stateDir),
	})
}

// HasFileFallbackConsent indica si el usuario dio consentimiento explícito para
// usar el archivo 0600 cuando el llavero del sistema no está disponible.
func HasFileFallbackConsent(stateDir string) bool {
	if stateDir == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(stateDir, "secrets-file-consent"))
	return err == nil
}

// SetFileFallbackConsent registra o revoca el consentimiento explícito para el
// archivo 0600 de respaldo.
func SetFileFallbackConsent(stateDir string, allow bool) error {
	if stateDir == "" {
		return fmt.Errorf("secrets: stateDir vacío")
	}
	p := filepath.Join(stateDir, "secrets-file-consent")
	if !allow {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return writeFile0600(p, []byte("consent-file-0600=true\n"))
}

// SetAllowFileFallback actualiza en memoria si el Store puede usar archivo 0600.
func (s *Store) SetAllowFileFallback(allow bool) {
	s.mu.Lock()
	s.allowFileFallback = allow
	s.mu.Unlock()
}

func (s *Store) activeBackend() (Backend, error) {
	if s.primary != nil && s.primary.Available() {
		return s.primary, nil
	}
	if s.allowFileFallback && s.fileFallback != nil {
		return s.fileFallback, nil
	}
	return nil, ErrConsentRequired
}

// BackendName devuelve el nombre del backend activo ("windows-credman",
// "macos-keychain", "linux-secret-tool", "file-0600" o "unavailable").
func (s *Store) BackendName() string {
	b, err := s.activeBackend()
	if err != nil {
		return "unavailable"
	}
	return b.Name()
}

// Set guarda o actualiza una credencial. Nunca loguea ni devuelve el valor.
func (s *Store) Set(name, secretType, value string) error {
	if !secretNameRe.MatchString(name) {
		return fmt.Errorf("secrets: nombre de credencial inválido %q", name)
	}
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("secrets: el valor del secreto %q no puede estar vacío", name)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	b, err := s.activeBackend()
	if err != nil {
		return err
	}
	if err := b.Set(name, value); err != nil {
		return err
	}
	_ = s.upsertMetaLocked(EntryMeta{
		Name:      name,
		Type:      secretType,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	})
	return nil
}

// Get recupera el valor de una credencial por nombre.
func (s *Store) Get(name string) (string, error) {
	if !secretNameRe.MatchString(name) {
		return "", fmt.Errorf("secrets: nombre de credencial inválido %q", name)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	b, err := s.activeBackend()
	if err != nil {
		return "", err
	}
	return b.Get(name)
}

// Delete elimina una credencial y su metadato del índice.
func (s *Store) Delete(name string) error {
	if !secretNameRe.MatchString(name) {
		return fmt.Errorf("secrets: nombre de credencial inválido %q", name)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	b, err := s.activeBackend()
	if err != nil {
		return err
	}
	err = b.Delete(name)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	_ = s.removeMetaLocked(name)
	return nil
}

// List devuelve los nombres de las credenciales guardadas (nunca sus valores).
func (s *Store) List() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	b, err := s.activeBackend()
	if err != nil {
		return nil, err
	}
	names, err := b.List()
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	return names, nil
}

// ListMeta devuelve nombre, tipo y fecha de cada credencial (sin valores).
func (s *Store) ListMeta() ([]EntryMeta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := s.loadIndexLocked()
	names, err := s.listUnlocked()
	if err != nil {
		return nil, err
	}
	byName := make(map[string]EntryMeta, len(idx))
	for _, m := range idx {
		byName[m.Name] = m
	}
	out := make([]EntryMeta, 0, len(names))
	for _, n := range names {
		if m, ok := byName[n]; ok {
			out = append(out, m)
		} else {
			out = append(out, EntryMeta{Name: n})
		}
	}
	return out, nil
}

func (s *Store) listUnlocked() ([]string, error) {
	b, err := s.activeBackend()
	if err != nil {
		return nil, err
	}
	names, err := b.List()
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	return names, nil
}

func (s *Store) indexPath() string {
	if s.stateDir == "" {
		return ""
	}
	return filepath.Join(s.stateDir, "secrets-index.json")
}

func (s *Store) loadIndexLocked() []EntryMeta {
	p := s.indexPath()
	if p == "" {
		return nil
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var out []EntryMeta
	if err := json.Unmarshal(data, &out); err != nil {
		return nil
	}
	return out
}

func (s *Store) saveIndexLocked(entries []EntryMeta) error {
	p := s.indexPath()
	if p == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	return writeFile0600(p, data)
}

func (s *Store) upsertMetaLocked(m EntryMeta) error {
	entries := s.loadIndexLocked()
	updated := false
	for i := range entries {
		if entries[i].Name == m.Name {
			entries[i] = m
			updated = true
			break
		}
	}
	if !updated {
		entries = append(entries, m)
	}
	return s.saveIndexLocked(entries)
}

func (s *Store) removeMetaLocked(name string) error {
	entries := s.loadIndexLocked()
	out := entries[:0]
	for _, e := range entries {
		if e.Name != name {
			out = append(out, e)
		}
	}
	return s.saveIndexLocked(out)
}

func writeFile0600(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "sec-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if runtime.GOOS != "windows" {
		if err := tmp.Chmod(0o600); err != nil {
			tmp.Close()
			return err
		}
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		_ = os.Remove(path)
	}
	return os.Rename(tmpName, path)
}
