package scaffold

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"click2site/internal/inspect"
	"click2site/internal/server"
	"click2site/internal/state"
	"click2site/internal/templates"
)

// Options configura la generación de site/.
type Options struct {
	SourceDir   string // carpeta del usuario con assets
	Template    string // nombre del template (vacío = auto-detectar)
	ContentJSON string // path a content.json ya existente (vacío = generar)
	OutputDir   string // default: <SourceDir>/site
	Force       bool   // sobrescribir site/ existente (creando copia de respaldo previa)
	MaxFileSize int64  // límite de tamaño por archivo (0 = 64 MiB)
	Title       string // sobrescribir título en content.json generado
	Description string // sobrescribir descripción en content.json generado
	Theme       string // sobrescribir tema ("auto", "dark" o "light") en content.json generado
	SPA         bool   // habilitar modo SPA en .prompt2site.json (especialmente útil en static)
	CleanURLs   bool   // habilitar cleanUrls en .prompt2site.json
}

// Result describe el sitio generado por scaffold.Run.
type Result struct {
	Template    string   `json:"template"`
	OutputDir   string   `json:"outputDir"`
	BackupDir   string   `json:"backupDir,omitempty"`
	Files       int      `json:"files"`
	Bytes       int64    `json:"bytes"`
	ContentPath string   `json:"contentPath"` // ruta al content.json generado
	ConfigPath  string   `json:"configPath"`  // ruta al .prompt2site.json generado
	Warnings    []string `json:"warnings,omitempty"`
}

// Run genera el directorio site/ listo para publicar a partir de opts.
func Run(opts Options) (*Result, error) {
	if opts.SourceDir == "" {
		return nil, fmt.Errorf("scaffold: SourceDir es obligatorio")
	}
	absSource, err := filepath.Abs(opts.SourceDir)
	if err != nil {
		return nil, fmt.Errorf("scaffold: %w", err)
	}

	inspectRes, err := inspect.InspectWithOptions(absSource, inspect.Options{MaxFileSize: opts.MaxFileSize})
	if err != nil {
		return nil, fmt.Errorf("scaffold: %w", err)
	}

	tmplName := strings.TrimSpace(opts.Template)
	if tmplName == "" {
		tmplName = inspectRes.SuggestedTemplate
	}

	meta, err := templates.Get(tmplName)
	if err != nil {
		return nil, fmt.Errorf("scaffold: %w", err)
	}
	tmplFS, err := templates.Files(tmplName)
	if err != nil {
		return nil, fmt.Errorf("scaffold: %w", err)
	}

	spec, hasSpec := inspect.LookupTemplate(tmplName)
	var warnings []string
	warnings = append(warnings, inspectRes.Warnings...)
	if hasSpec && spec.MismatchWarning != nil {
		if w := spec.MismatchWarning(inspectRes.Items); w != "" {
			warnings = append(warnings, w)
		}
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

	var backupDir string
	if _, err := os.Stat(outDir); err == nil {
		// Si site/ ya existe, guardamos automáticamente una copia de respaldo
		// fuera de la carpeta del proyecto (cuando contiene index.html) y
		// regeneramos limpiamente sin bloquear al usuario con "site/ ya existe".
		if _, idxErr := os.Stat(filepath.Join(outDir, "index.html")); idxErr == nil {
			backupDir, err = backupSiteDir(outDir, filepath.Base(absSource))
			if err != nil {
				return nil, fmt.Errorf("scaffold: no se pudo guardar copia de respaldo de %s antes de sobrescribir: %w", outDir, err)
			}
		}
		if err := os.RemoveAll(outDir); err != nil {
			return nil, fmt.Errorf("scaffold: no se pudo limpiar %s: %w", outDir, err)
		}
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, fmt.Errorf("scaffold: %w", err)
	}

	res := &Result{
		Template:  tmplName,
		OutputDir: outDir,
		BackupDir: backupDir,
		Warnings:  warnings,
	}

	if hasSpec && spec.RawCopy {
		// PL-2 (static): copiar la estructura exacta de la web sin envolverla.
		for _, it := range inspectRes.Items {
			srcFile := filepath.Join(absSource, filepath.FromSlash(it.RelPath))
			dstFile := filepath.Join(outDir, filepath.FromSlash(it.RelPath))
			if err := os.MkdirAll(filepath.Dir(dstFile), 0o755); err != nil {
				return nil, fmt.Errorf("scaffold: %w", err)
			}
			n, err := copyFile(srcFile, dstFile)
			if err != nil {
				return nil, fmt.Errorf("scaffold: copiando %s: %w", it.RelPath, err)
			}
			res.Files++
			res.Bytes += n
		}
		cfg := meta.Prompt2siteConfig
		if srcCfg, err := server.LoadSiteConfig(filepath.Join(absSource, ".prompt2site.json")); err == nil {
			cfg = srcCfg
		}
		if cfg.Version == 0 {
			cfg.Version = 1
		}
		if opts.SPA {
			cfg.SPA = true
		}
		if opts.CleanURLs {
			cfg.CleanURLs = true
		}
		cfgBytes, err := json.MarshalIndent(cfg, "", "  ")
		if err != nil {
			return nil, fmt.Errorf("scaffold: serializando .prompt2site.json: %w", err)
		}
		cfgBytes = append(cfgBytes, '\n')
		configPath := filepath.Join(outDir, ".prompt2site.json")
		if err := os.WriteFile(configPath, cfgBytes, 0o644); err != nil {
			return nil, fmt.Errorf("scaffold: escribiendo .prompt2site.json: %w", err)
		}
		res.ConfigPath = configPath
		res.Files++
		res.Bytes += int64(len(cfgBytes))

		valErrs, err := ValidateWithOptions(outDir, false)
		if err != nil {
			return nil, fmt.Errorf("scaffold: %w", err)
		}
		if len(valErrs) > 0 {
			var msgs []string
			for _, ve := range valErrs {
				msgs = append(msgs, ve.Error())
			}
			return res, fmt.Errorf("scaffold: validación post-scaffold falló:\n  - %s", strings.Join(msgs, "\n  - "))
		}
		return res, nil
	}

	// 5. Copiar archivos del template (index.html, style.css, app.js y _shared/) a OutputDir.
	entries, err := fs.ReadDir(tmplFS, ".")
	if err != nil {
		return nil, fmt.Errorf("scaffold: %w", err)
	}
	for _, e := range entries {
		if e.IsDir() || e.Name() == "template.json" {
			continue
		}
		data, err := fs.ReadFile(tmplFS, e.Name())
		if err != nil {
			return nil, fmt.Errorf("scaffold: leyendo %s: %w", e.Name(), err)
		}
		dst := filepath.Join(outDir, e.Name())
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return nil, fmt.Errorf("scaffold: escribiendo %s: %w", dst, err)
		}
		res.Files++
		res.Bytes += int64(len(data))
	}

	// 6. Copiar assets del usuario a la subcarpeta declarada en el registro de plantillas.
	assetSubdir := "assets"
	if hasSpec && spec.AssetSubdir != "" {
		assetSubdir = spec.AssetSubdir
	}
	for _, it := range inspectRes.Items {
		srcFile := filepath.Join(absSource, filepath.FromSlash(it.RelPath))
		dstFile := filepath.Join(outDir, assetSubdir, filepath.FromSlash(it.RelPath))
		if err := os.MkdirAll(filepath.Dir(dstFile), 0o755); err != nil {
			return nil, fmt.Errorf("scaffold: %w", err)
		}
		n, err := copyFile(srcFile, dstFile)
		if err != nil {
			return nil, fmt.Errorf("scaffold: copiando %s: %w", it.RelPath, err)
		}
		res.Files++
		res.Bytes += n
	}

	// 7. Generar o cargar content.json y escribirlo en OutputDir/content.json.
	var content inspect.Content
	if opts.ContentJSON != "" {
		loaded, err := inspect.LoadContent(opts.ContentJSON)
		if err != nil {
			return nil, fmt.Errorf("scaffold: %w", err)
		}
		content = *loaded
	} else {
		title := inspectRes.Content.Title
		content = inspect.BuildContentWithRoot(title, inspectRes.Items, tmplName, absSource)
	}
	if strings.TrimSpace(opts.Title) != "" {
		content.Title = strings.TrimSpace(opts.Title)
	}
	if strings.TrimSpace(opts.Description) != "" {
		content.Description = strings.TrimSpace(opts.Description)
	}
	if strings.TrimSpace(opts.Theme) != "" {
		content.Theme = strings.TrimSpace(opts.Theme)
	}

	// 7b. Extraer páginas legibles y portada real para cómics (.cbz / .cbr).
	if assetSubdir != "" {
		prefix := assetSubdir + "/"
		for i := range content.Items {
			it := &content.Items[i]
			if it.Type != "comic" || !strings.HasPrefix(it.Entry, prefix) {
				continue
			}
			rel := strings.TrimPrefix(it.Entry, prefix)
			srcComic := filepath.Join(absSource, filepath.FromSlash(rel))
			pages, written, cErr := extractComicPages(srcComic, outDir, it.ID)
			if cErr != nil || len(pages) == 0 {
				continue
			}
			if it.Thumb == "" {
				it.Thumb = pages[0]
			}
			if it.Extra == nil {
				it.Extra = map[string]any{}
			}
			it.Extra["pages"] = pages
			it.Extra["pageCount"] = len(pages)
			res.Files += len(pages)
			res.Bytes += written
		}
	}

	if err := inspect.ValidateContent(&content); err != nil {
		return nil, fmt.Errorf("scaffold: %w", err)
	}

	contentBytes, err := json.MarshalIndent(content, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("scaffold: serializando content.json: %w", err)
	}
	contentBytes = append(contentBytes, '\n')
	contentPath := filepath.Join(outDir, "content.json")
	if err := os.WriteFile(contentPath, contentBytes, 0o644); err != nil {
		return nil, fmt.Errorf("scaffold: escribiendo content.json: %w", err)
	}
	res.ContentPath = contentPath
	res.Files++
	res.Bytes += int64(len(contentBytes))

	if idxBytes, err := writeSearchIndex(outDir, &content); err != nil {
		return nil, fmt.Errorf("scaffold: escribiendo search-index.json: %w", err)
	} else if idxBytes > 0 {
		res.Files++
		res.Bytes += idxBytes
	}

	// 8. Generar .prompt2site.json desde template.json.prompt2siteConfig.
	cfg := meta.Prompt2siteConfig
	if cfg.Version == 0 {
		cfg.Version = 1
	}
	if opts.SPA {
		cfg.SPA = true
	}
	if opts.CleanURLs {
		cfg.CleanURLs = true
	}
	cfgBytes, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("scaffold: serializando .prompt2site.json: %w", err)
	}
	cfgBytes = append(cfgBytes, '\n')
	configPath := filepath.Join(outDir, ".prompt2site.json")
	if err := os.WriteFile(configPath, cfgBytes, 0o644); err != nil {
		return nil, fmt.Errorf("scaffold: escribiendo .prompt2site.json: %w", err)
	}
	res.ConfigPath = configPath
	res.Files++
	res.Bytes += int64(len(cfgBytes))

	// 9. Validar el resultado post-scaffold.
	valErrs, err := Validate(outDir)
	if err != nil {
		return nil, fmt.Errorf("scaffold: %w", err)
	}
	if len(valErrs) > 0 {
		var msgs []string
		for _, ve := range valErrs {
			msgs = append(msgs, ve.Error())
		}
		return res, fmt.Errorf("scaffold: validación post-scaffold falló:\n  - %s", strings.Join(msgs, "\n  - "))
	}

	return res, nil
}

func copyFile(src, dst string) (int64, error) {
	in, err := os.Open(src)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, err
	}
	defer out.Close()
	return io.Copy(out, in)
}

// backupSiteDir guarda una copia completa de site/ en el directorio de backups
// dentro del estado local (fuera de site/ y de la carpeta del proyecto para no
// publicarse nunca).
func backupSiteDir(siteDir, siteName string) (string, error) {
	stateDir, err := state.Dir()
	if err != nil {
		return "", err
	}
	safeName := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, siteName)
	safeName = strings.Trim(safeName, "-")
	if safeName == "" {
		safeName = "sitio"
	}
	dstRoot := filepath.Join(stateDir, "backups", fmt.Sprintf("%s-%s", safeName, time.Now().UTC().Format("20060102-150405.000000")))
	if err := state.Ensure(filepath.Dir(dstRoot)); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dstRoot, 0o755); err != nil {
		return "", err
	}
	err = filepath.WalkDir(siteDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(siteDir, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		dst := filepath.Join(dstRoot, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		if d.Type()&fs.ModeSymlink != 0 || !d.Type().IsRegular() {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		_, err = copyFile(p, dst)
		return err
	})
	if err != nil {
		_ = os.RemoveAll(dstRoot)
		return "", err
	}
	return dstRoot, nil
}
