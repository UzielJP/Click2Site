package templates

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"click2site/internal/server"
	rootTemplates "click2site/templates"
)

// TemplateMeta modela los metadatos declarados en template.json.
type TemplateMeta struct {
	Name               string            `json:"name"`
	Version            int               `json:"version"`
	DisplayName        string            `json:"displayName"`
	Description        string            `json:"description"`
	Triggers           []string          `json:"triggers"`
	RequiredItemFields []string          `json:"requiredItemFields"`
	Prompt2siteConfig  server.SiteConfig `json:"prompt2siteConfig"`
}

// List devuelve la lista de templates disponibles ordenados por nombre.
func List() ([]TemplateMeta, error) {
	entries, err := fs.ReadDir(rootTemplates.FS, ".")
	if err != nil {
		return nil, fmt.Errorf("templates: %w", err)
	}
	var out []TemplateMeta
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), "_") {
			continue
		}
		meta, err := Get(e.Name())
		if err != nil {
			return nil, err
		}
		out = append(out, *meta)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// Get devuelve los metadatos de un template por nombre.
func Get(name string) (*TemplateMeta, error) {
	if name == "" || strings.HasPrefix(name, "_") || strings.ContainsAny(name, `/\`) {
		return nil, fmt.Errorf("templates: template %q no encontrado", name)
	}
	data, err := fs.ReadFile(rootTemplates.FS, name+"/template.json")
	if err != nil {
		return nil, fmt.Errorf("templates: template %q no encontrado: %w", name, err)
	}
	var meta TemplateMeta
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&meta); err != nil {
		return nil, fmt.Errorf("templates: %s/template.json inválido: %w", name, err)
	}
	if meta.Name != name {
		return nil, fmt.Errorf("templates: %s/template.json tiene name=%q que no coincide con la carpeta", name, meta.Name)
	}
	if meta.Version != 1 {
		return nil, fmt.Errorf("templates: %s/template.json versión no soportada %d", name, meta.Version)
	}
	return &meta, nil
}

// Files devuelve todos los archivos de un template (incluyendo los recursos
// compartidos de _shared/) como un fs.FS de solo lectura.
func Files(name string) (fs.FS, error) {
	if _, err := Get(name); err != nil {
		return nil, err
	}
	tmplFS, err := fs.Sub(rootTemplates.FS, name)
	if err != nil {
		return nil, fmt.Errorf("templates: %w", err)
	}
	sharedFS, err := fs.Sub(rootTemplates.FS, "_shared")
	if err != nil {
		return nil, fmt.Errorf("templates: %w", err)
	}
	return &overlayFS{primary: tmplFS, fallback: sharedFS}, nil
}

// overlayFS combina el directorio del template con _shared/ como fs.FS.
type overlayFS struct {
	primary  fs.FS
	fallback fs.FS
}

func (o *overlayFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if name == "." {
		entries, err := o.ReadDir(".")
		if err != nil {
			return nil, err
		}
		return &dirFile{entries: entries}, nil
	}
	if f, err := o.primary.Open(name); err == nil {
		return f, nil
	}
	return o.fallback.Open(name)
}

func (o *overlayFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if name != "." {
		return fs.ReadDir(o.primary, name)
	}
	pEntries, err := fs.ReadDir(o.primary, ".")
	if err != nil {
		return nil, err
	}
	fEntries, err := fs.ReadDir(o.fallback, ".")
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(pEntries)+len(fEntries))
	var merged []fs.DirEntry
	for _, e := range pEntries {
		seen[e.Name()] = true
		merged = append(merged, e)
	}
	for _, e := range fEntries {
		if !seen[e.Name()] {
			merged = append(merged, e)
		}
	}
	sort.Slice(merged, func(i, j int) bool {
		return merged[i].Name() < merged[j].Name()
	})
	return merged, nil
}

type dirFile struct {
	entries []fs.DirEntry
	offset  int
}

func (d *dirFile) Stat() (fs.FileInfo, error) { return dirInfo{}, nil }
func (d *dirFile) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: ".", Err: fs.ErrInvalid}
}
func (d *dirFile) Close() error { return nil }
func (d *dirFile) ReadDir(n int) ([]fs.DirEntry, error) {
	if n <= 0 {
		rem := d.entries[d.offset:]
		d.offset = len(d.entries)
		return rem, nil
	}
	if d.offset >= len(d.entries) {
		return nil, nil
	}
	end := d.offset + n
	if end > len(d.entries) {
		end = len(d.entries)
	}
	out := d.entries[d.offset:end]
	d.offset = end
	return out, nil
}

type dirInfo struct{}

func (dirInfo) Name() string       { return "." }
func (dirInfo) Size() int64        { return 0 }
func (dirInfo) Mode() fs.FileMode  { return fs.ModeDir | 0o555 }
func (dirInfo) ModTime() time.Time { return time.Time{} }
func (dirInfo) IsDir() bool        { return true }
func (dirInfo) Sys() any           { return nil }
