// Package state resuelve el directorio de estado de Click2Site (~/.click2site o
// el directorio de configuración del usuario en Windows), migra sin pérdida el
// directorio heredado de prompt2site, resuelve las rutas de releases por sitio
// y persiste state.json con permisos restrictivos.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// Site describe un sitio publicado.
type Site struct {
	Name              string            `json:"name"`
	Folder            string            `json:"folder"`
	SiteDir           string            `json:"siteDir"`
	Mode              string            `json:"mode"`
	Port              int               `json:"port"`
	PublicURL         string            `json:"publicURL,omitempty"`
	TunnelToken       string            `json:"tunnelToken,omitempty"`    // heredado; CS-1 lo migra al llavero y lo borra de aquí
	TunnelTokenRef    string            `json:"tunnelTokenRef,omitempty"` // referencia en internal/secrets (sin valor)
	Status            string            `json:"status"`                   // "running" | "stopped" | "waiting_keychain"
	StatusReason      string            `json:"statusReason,omitempty"`
	ReleaseDir        string            `json:"releaseDir,omitempty"`
	CreatedAt         string            `json:"createdAt,omitempty"`
	LastRecovery      string            `json:"lastRecovery,omitempty"`
	TunnelPID         int               `json:"tunnelPID,omitempty"`
	SPA               bool              `json:"spa,omitempty"`
	CleanURLs         bool              `json:"cleanUrls,omitempty"`
	Headers           map[string]string `json:"headers,omitempty"`
	Modes             []string          `json:"modes,omitempty"` // orden de respaldo
	FixedURL          bool              `json:"fixedURL,omitempty"`
	MaxFileSize       int64             `json:"maxFileSize,omitempty"`
	Provider          string            `json:"provider,omitempty"` // "netlify", "vercel", "cloudflare-workers"
	ProviderSiteID    string            `json:"providerSiteId,omitempty"`
	ProviderDeployID  string            `json:"providerDeployId,omitempty"`
	ProviderAccountID string            `json:"providerAccountId,omitempty"`
	ProviderTeamID    string            `json:"providerTeamId,omitempty"`
	PasswordProtected bool              `json:"passwordProtected,omitempty"` // PV-1 / PV-2
	PasswordHash      string            `json:"passwordHash,omitempty"`      // PV-1: hash salado PBKDF2-SHA256, nunca texto plano
}

// File es el contenido de state.json.
type File struct {
	Version int    `json:"version"`
	Sites   []Site `json:"sites"`

	path string
}

// Dir devuelve el directorio de estado de Suiso: ~/.suiso en Unix y
// %APPDATA%\suiso en Windows. SUISO_DIR (o los alias heredados FISCHGLAS_DIR,
// CLICK2SITE_DIR y PROMPT2SITE_DIR) lo sobrescriben para entornos aislados y pruebas.
// Si existe un estado heredado (fischglas, click2site o prompt2site) y aún no
// se migró, lo migra automáticamente sin perder sitios, releases ni credenciales.
func Dir() (string, error) {
	if d := os.Getenv("SUISO_DIR"); d != "" {
		return d, nil
	}
	if d := os.Getenv("FISCHGLAS_DIR"); d != "" {
		return d, nil
	}
	if d := os.Getenv("CLICK2SITE_DIR"); d != "" {
		return d, nil
	}
	if d := os.Getenv("PROMPT2SITE_DIR"); d != "" {
		return d, nil
	}
	target, legacies, err := DefaultDirsAll()
	if err != nil {
		return "", err
	}
	for _, legacy := range legacies {
		migrated, _ := MigrateLegacyDir(legacy, target)
		if migrated {
			break
		}
	}
	return target, nil
}

// DefaultDirs devuelve el directorio de estado canónico (suiso) y el
// heredado principal (fischglas) para compatibilidad de firma.
func DefaultDirs() (target, legacy string, err error) {
	t, legs, err := DefaultDirsAll()
	if err != nil {
		return "", "", err
	}
	if len(legs) > 0 {
		return t, legs[0], nil
	}
	return t, "", nil
}

// DefaultDirsAll devuelve el directorio canónico (suiso) y la lista ordenada
// de directorios heredados a migrar (fischglas, click2site, prompt2site).
func DefaultDirsAll() (target string, legacies []string, err error) {
	if runtime.GOOS == "windows" {
		base, err := os.UserConfigDir()
		if err != nil {
			return "", nil, err
		}
		return filepath.Join(base, "suiso"), []string{
			filepath.Join(base, "fischglas"),
			filepath.Join(base, "click2site"),
			filepath.Join(base, "prompt2site"),
		}, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", nil, err
	}
	return filepath.Join(home, ".suiso"), []string{
		filepath.Join(home, ".fischglas"),
		filepath.Join(home, ".click2site"),
		filepath.Join(home, ".prompt2site"),
	}, nil
}

// Ensure crea dir con permisos restrictivos (0700 en Unix).
func Ensure(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		return os.Chmod(dir, 0o700)
	}
	return nil
}

// ReleasesDir devuelve el directorio de releases de un sitio.
func ReleasesDir(site string) (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "releases", filepath.Base(site)), nil
}

// Path devuelve la ruta de state.json.
func Path() (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "state.json"), nil
}

// Load lee state.json; si no existe devuelve un File vacío.
func Load() (*File, error) {
	p, err := Path()
	if err != nil {
		return nil, err
	}
	f := &File{Version: 1, path: p}
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return nil, err
	}
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		data = data[3:]
	}
	if err := json.Unmarshal(data, f); err != nil {
		return nil, fmt.Errorf("state.json inválido: %w", err)
	}
	if f.Version == 0 {
		f.Version = 1
	}
	return f, nil
}

// Save escribe state.json de forma atómica con permisos 0600.
func (f *File) Save() error {
	if f.path == "" {
		p, err := Path()
		if err != nil {
			return err
		}
		f.path = p
	}
	if err := Ensure(filepath.Dir(f.path)); err != nil {
		return err
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(f.path), "state-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil && runtime.GOOS != "windows" {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		os.Remove(f.path)
	}
	return os.Rename(tmpName, f.path)
}

// Get devuelve un sitio por nombre.
func (f *File) Get(name string) (Site, bool) {
	for _, s := range f.Sites {
		if s.Name == name {
			return s, true
		}
	}
	return Site{}, false
}

// Upsert reemplaza el sitio por nombre o lo agrega.
func (f *File) Upsert(s Site) {
	for i, old := range f.Sites {
		if old.Name == s.Name {
			f.Sites[i] = s
			return
		}
	}
	f.Sites = append(f.Sites, s)
}

// Remove elimina un sitio por nombre.
func (f *File) Remove(name string) {
	out := f.Sites[:0]
	for _, s := range f.Sites {
		if s.Name != name {
			out = append(out, s)
		}
	}
	f.Sites = out
}
