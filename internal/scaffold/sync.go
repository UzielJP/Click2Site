package scaffold

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"click2site/internal/inspect"
)

// SyncOptions configura la sincronización segura de archivos y content.json en site/.
type SyncOptions struct {
	SourceDir   string // carpeta del usuario con los assets originales
	OutputDir   string // default: <SourceDir>/site
	Apply       bool   // false = solo calcula y devuelve diferencias sin modificar nada
	MaxFileSize int64  // límite de tamaño por archivo (0 = 64 MiB)
}

// SyncResult describe las diferencias detectadas y si fueron aplicadas.
type SyncResult struct {
	Template  string   `json:"template"`
	OutputDir string   `json:"outputDir"`
	Applied   bool     `json:"applied"`
	Added     []string `json:"added,omitempty"`
	Modified  []string `json:"modified,omitempty"`
	Removed   []string `json:"removed,omitempty"`
	Warnings  []string `json:"warnings,omitempty"`
}

// HasChanges indica si existen archivos por agregar, modificar o quitar.
func (r *SyncResult) HasChanges() bool {
	return len(r.Added) > 0 || len(r.Modified) > 0 || len(r.Removed) > 0
}

// Sync compara la carpeta fuente contra site/ y, cuando Apply es true,
// sincroniza los assets y content.json preservando HTML, CSS, JS, títulos y
// descripciones editados por el usuario.
func Sync(opts SyncOptions) (*SyncResult, error) {
	if opts.SourceDir == "" {
		return nil, fmt.Errorf("scaffold: SourceDir es obligatorio")
	}
	absSource, err := filepath.Abs(opts.SourceDir)
	if err != nil {
		return nil, fmt.Errorf("scaffold: %w", err)
	}
	outDir := opts.OutputDir
	if outDir == "" {
		outDir = filepath.Join(absSource, "site")
	} else {
		outDir, err = filepath.Abs(outDir)
		if err != nil {
			return nil, fmt.Errorf("scaffold: %w", err)
		}
	}

	contentPath := filepath.Join(outDir, "content.json")
	existing, err := inspect.LoadContent(contentPath)
	if err != nil {
		return nil, fmt.Errorf("scaffold: no se puede actualizar sin un site/content.json válido (%w)", err)
	}

	inspectRes, err := inspect.InspectWithOptions(absSource, inspect.Options{MaxFileSize: opts.MaxFileSize})
	if err != nil {
		return nil, fmt.Errorf("scaffold: %w", err)
	}

	tmplName := existing.Template
	if tmplName == "" {
		tmplName = inspectRes.SuggestedTemplate
	}
	assetSubdir := "assets"
	if spec, ok := inspect.LookupTemplate(tmplName); ok && spec.AssetSubdir != "" {
		assetSubdir = spec.AssetSubdir
	}
	assetRoot := filepath.Join(outDir, assetSubdir)

	sourceMap := make(map[string]inspect.Item, len(inspectRes.Items))
	for _, it := range inspectRes.Items {
		sourceMap[it.RelPath] = it
	}

	var added, modified, removed []string
	for _, it := range inspectRes.Items {
		srcFile := filepath.Join(absSource, filepath.FromSlash(it.RelPath))
		dstFile := filepath.Join(assetRoot, filepath.FromSlash(it.RelPath))
		if _, err := os.Stat(dstFile); errors.Is(err, os.ErrNotExist) {
			added = append(added, it.RelPath)
			continue
		}
		same, err := filesEqual(srcFile, dstFile)
		if err != nil {
			return nil, fmt.Errorf("scaffold: comparando %s: %w", it.RelPath, err)
		}
		if !same {
			modified = append(modified, it.RelPath)
		}
	}

	if fi, err := os.Stat(assetRoot); err == nil && fi.IsDir() {
		err = filepath.WalkDir(assetRoot, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(assetRoot, p)
			if err != nil {
				return err
			}
			relSlash := filepath.ToSlash(rel)
			if isEditorManagedRel(relSlash) {
				return nil
			}
			if _, ok := sourceMap[relSlash]; !ok {
				removed = append(removed, relSlash)
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("scaffold: escaneando %s: %w", assetRoot, err)
		}
	}

	sort.Strings(added)
	sort.Strings(modified)
	sort.Strings(removed)

	res := &SyncResult{
		Template:  tmplName,
		OutputDir: outDir,
		Applied:   false,
		Added:     added,
		Modified:  modified,
		Removed:   removed,
		Warnings:  inspectRes.Warnings,
	}
	if !opts.Apply {
		return res, nil
	}

	// Aplicar cambios solo en site/<assetSubdir>/ (nunca tocar HTML/CSS/JS).
	for _, rel := range append(append([]string{}, added...), modified...) {
		srcFile := filepath.Join(absSource, filepath.FromSlash(rel))
		dstFile := filepath.Join(assetRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dstFile), 0o755); err != nil {
			return nil, fmt.Errorf("scaffold: %w", err)
		}
		if _, err := copyFile(srcFile, dstFile); err != nil {
			return nil, fmt.Errorf("scaffold: copiando %s: %w", rel, err)
		}
	}
	for _, rel := range removed {
		dstFile := filepath.Join(assetRoot, filepath.FromSlash(rel))
		if err := os.Remove(dstFile); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("scaffold: quitando %s: %w", rel, err)
		}
		pruneEmptyParents(filepath.Dir(dstFile), assetRoot)
	}

	// Mezclar content.json preservando título, descripción, tema y
	// textos editados por item.
	merged := mergeContent(*existing, inspectRes.Items, tmplName, absSource, outDir)

	// Extraer páginas legibles y portada para cómics (.cbz / .cbr) nuevos o modificados.
	if assetSubdir != "" {
		changedSet := make(map[string]bool, len(added)+len(modified))
		for _, r := range added {
			changedSet[r] = true
		}
		for _, r := range modified {
			changedSet[r] = true
		}
		prefix := assetSubdir + "/"
		for i := range merged.Items {
			it := &merged.Items[i]
			if it.Type != "comic" || !strings.HasPrefix(it.Entry, prefix) {
				continue
			}
			rel := strings.TrimPrefix(it.Entry, prefix)
			hasPages := false
			if it.Extra != nil {
				if p, ok := it.Extra["pages"].([]any); ok && len(p) > 0 {
					hasPages = true
				} else if p2, ok := it.Extra["pages"].([]string); ok && len(p2) > 0 {
					hasPages = true
				}
			}
			if hasPages && !changedSet[rel] {
				continue
			}
			srcComic := filepath.Join(absSource, filepath.FromSlash(rel))
			if pages, _, cErr := extractComicPages(srcComic, outDir, it.ID); cErr == nil && len(pages) > 0 {
				it.Thumb = pages[0]
				if it.Extra == nil {
					it.Extra = map[string]any{}
				}
				it.Extra["pages"] = pages
				it.Extra["pageCount"] = len(pages)
			}
		}
	}

	contentBytes, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("scaffold: serializando content.json: %w", err)
	}
	contentBytes = append(contentBytes, '\n')
	if err := os.WriteFile(contentPath, contentBytes, 0o644); err != nil {
		return nil, fmt.Errorf("scaffold: escribiendo content.json: %w", err)
	}

	if _, err := writeSearchIndex(outDir, &merged); err != nil {
		return nil, fmt.Errorf("scaffold: actualizando search-index.json: %w", err)
	}

	valErrs, err := Validate(outDir)
	if err != nil {
		return nil, fmt.Errorf("scaffold: %w", err)
	}
	if len(valErrs) > 0 {
		var msgs []string
		for _, ve := range valErrs {
			msgs = append(msgs, ve.Error())
		}
		return nil, fmt.Errorf("scaffold: validación post-actualización falló:\n  - %s", strings.Join(msgs, "\n  - "))
	}

	res.Applied = true
	return res, nil
}

// FolderDiff resume diferencias rápidas entre la carpeta fuente y site/ sin
// leer el contenido completo de los archivos (ideal para consultas periódicas).
type FolderDiff struct {
	Added     []string `json:"added,omitempty"`
	Modified  []string `json:"modified,omitempty"`
	Removed   []string `json:"removed,omitempty"`
	Oversized []string `json:"oversized,omitempty"`
}

// Count devuelve la cantidad total de cambios detectados (agregados, modificados y quitados).
func (d FolderDiff) Count() int {
	return len(d.Added) + len(d.Modified) + len(d.Removed)
}

// QuickDiff detecta de forma rápida (por presencia, tamaño y mtime) qué archivos
// fueron agregados, modificados o quitados en sourceDir respecto de siteDir.
func QuickDiff(sourceDir, siteDir string, maxFileSize int64) FolderDiff {
	var diff FolderDiff
	if sourceDir == "" {
		return diff
	}
	absSource, err := filepath.Abs(sourceDir)
	if err != nil {
		return diff
	}
	if siteDir == "" {
		siteDir = filepath.Join(absSource, "site")
	}
	if fi, err := os.Stat(absSource); err != nil || !fi.IsDir() {
		return diff
	}

	inspectRes, err := inspect.InspectWithOptions(absSource, inspect.Options{MaxFileSize: maxFileSize})
	if err != nil {
		return diff
	}
	diff.Oversized = inspectRes.Excluded

	// Determinar dónde viven los assets dentro de site/ (assets/, games/ o raíz en static).
	assetRoot := filepath.Join(siteDir, "assets")
	isRawStatic := false
	if existing, err := inspect.LoadContent(filepath.Join(siteDir, "content.json")); err == nil && existing.Template != "" {
		if spec, ok := inspect.LookupTemplate(existing.Template); ok {
			if spec.RawCopy {
				assetRoot = siteDir
				isRawStatic = true
			} else if spec.AssetSubdir != "" {
				assetRoot = filepath.Join(siteDir, spec.AssetSubdir)
			}
		}
	} else if _, err := os.Stat(assetRoot); os.IsNotExist(err) {
		if _, gErr := os.Stat(filepath.Join(siteDir, "games")); gErr == nil {
			assetRoot = filepath.Join(siteDir, "games")
		} else if _, iErr := os.Stat(filepath.Join(siteDir, "index.html")); iErr == nil {
			assetRoot = siteDir
			isRawStatic = true
		}
	}

	sourceMap := make(map[string]bool, len(inspectRes.Items))
	for _, it := range inspectRes.Items {
		sourceMap[it.RelPath] = true
		srcPath := filepath.Join(absSource, filepath.FromSlash(it.RelPath))
		dstPath := filepath.Join(assetRoot, filepath.FromSlash(it.RelPath))
		dstInfo, err := os.Stat(dstPath)
		if err != nil {
			diff.Added = append(diff.Added, it.RelPath)
			continue
		}
		srcInfo, err := os.Stat(srcPath)
		if err != nil {
			continue
		}
		if srcInfo.Size() != dstInfo.Size() || srcInfo.ModTime().After(dstInfo.ModTime().Add(2*time.Second)) {
			diff.Modified = append(diff.Modified, it.RelPath)
		}
	}

	if fi, err := os.Stat(assetRoot); err == nil && fi.IsDir() {
		_ = filepath.WalkDir(assetRoot, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(assetRoot, p)
			if err != nil {
				return nil
			}
			relSlash := filepath.ToSlash(rel)
			if isEditorManagedRel(relSlash) {
				return nil
			}
			if isRawStatic && strings.HasPrefix(filepath.Base(relSlash), ".") {
				return nil
			}
			if !sourceMap[relSlash] {
				diff.Removed = append(diff.Removed, relSlash)
			}
			return nil
		})
	}

	sort.Strings(diff.Added)
	sort.Strings(diff.Modified)
	sort.Strings(diff.Removed)
	return diff
}

// DetectUnsyncedSourceFiles devuelve los archivos válidos (dentro del límite
// de tamaño) presentes en sourceDir que todavía no existen dentro de site/.
func DetectUnsyncedSourceFiles(sourceDir, siteDir string, maxFileSize int64) []string {
	inspectRes, err := inspect.InspectWithOptions(sourceDir, inspect.Options{MaxFileSize: maxFileSize})
	if err != nil {
		return nil
	}
	var missing []string
	for _, it := range inspectRes.Items {
		relOS := filepath.FromSlash(it.RelPath)
		candidates := []string{
			filepath.Join(siteDir, "assets", relOS),
			filepath.Join(siteDir, "games", relOS),
			filepath.Join(siteDir, relOS),
		}
		found := false
		for _, c := range candidates {
			if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, it.RelPath)
		}
	}
	sort.Strings(missing)
	return missing
}

func mergeContent(existing inspect.Content, items []inspect.Item, tmplName, sourceDir, outDir string) inspect.Content {
	fresh := inspect.BuildContentWithRoot(existing.Title, items, tmplName, sourceDir)
	fresh.Version = existing.Version
	if fresh.Version == 0 {
		fresh.Version = 1
	}
	fresh.Template = tmplName
	if strings.TrimSpace(existing.Title) != "" {
		fresh.Title = existing.Title
	}
	if strings.TrimSpace(existing.Description) != "" {
		fresh.Description = existing.Description
	}
	if strings.TrimSpace(existing.Theme) != "" {
		fresh.Theme = existing.Theme
	}

	byEntry := make(map[string]inspect.ContentItem, len(existing.Items))
	byID := make(map[string]inspect.ContentItem, len(existing.Items))
	for _, it := range existing.Items {
		byEntry[it.Entry] = it
		byID[it.ID] = it
	}

	for i := range fresh.Items {
		prev, ok := byEntry[fresh.Items[i].Entry]
		if !ok {
			prev, ok = byID[fresh.Items[i].ID]
		}
		if !ok {
			continue
		}
		if strings.TrimSpace(prev.Name) != "" {
			fresh.Items[i].Name = prev.Name
		}
		if strings.TrimSpace(prev.Description) != "" {
			fresh.Items[i].Description = prev.Description
		}
		if prev.Thumb != "" {
			if _, err := os.Stat(filepath.Join(outDir, filepath.FromSlash(prev.Thumb))); err == nil {
				fresh.Items[i].Thumb = prev.Thumb
			}
		}
		if len(prev.Extra) > 0 {
			if fresh.Items[i].Extra == nil {
				fresh.Items[i].Extra = make(map[string]any, len(prev.Extra))
			}
			for k, v := range prev.Extra {
				if _, exists := fresh.Items[i].Extra[k]; !exists {
					fresh.Items[i].Extra[k] = v
				}
			}
		}
	}
	return fresh
}

func filesEqual(a, b string) (bool, error) {
	ia, err := os.Stat(a)
	if err != nil {
		return false, err
	}
	ib, err := os.Stat(b)
	if err != nil {
		return false, err
	}
	if ia.Size() != ib.Size() {
		return false, nil
	}
	ha, err := sha256File(a)
	if err != nil {
		return false, err
	}
	hb, err := sha256File(b)
	if err != nil {
		return false, err
	}
	return ha == hb, nil
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func isEditorManagedRel(relSlash string) bool {
	return relSlash == "custom.json" ||
		relSlash == "custom.css" ||
		strings.HasPrefix(relSlash, "custom-assets/")
}

func pruneEmptyParents(dir, stopAt string) {
	for dir != stopAt && strings.HasPrefix(dir, stopAt+string(os.PathSeparator)) {
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) > 0 {
			return
		}
		_ = os.Remove(dir)
		dir = filepath.Dir(dir)
	}
}
