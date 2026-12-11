package cli

import (
	"fmt"

	"prompt2site/internal/scaffold"
)

// cmdScaffold implementa `prompt2site scaffold <carpeta> [--template T] [--title ...] [--description ...] [--theme ...] [--update [--yes]] [--force] [--json]`.
func (c *ctx) cmdScaffold(args []string) int {
	var (
		tmpl        string
		contentPath string
		title       string
		description string
		theme       string
		force       bool
		update      bool
		yes         bool
		spa         bool
		cleanURLs   bool
		maxFileSize int64
	)
	fs := c.newFlagSet("scaffold")
	fs.StringVar(&tmpl, "template", "", "nombre del template (vacío = auto-detectar)")
	fs.StringVar(&contentPath, "content", "", "ruta a un content.json personalizado (opcional)")
	fs.StringVar(&title, "title", "", "título del sitio en content.json")
	fs.StringVar(&description, "description", "", "descripción del sitio en content.json")
	fs.StringVar(&theme, "theme", "", "tema visual del sitio: auto, dark o light")
	fs.BoolVar(&force, "force", false, "sobrescribir site/ guardando antes una copia de respaldo")
	fs.BoolVar(&update, "update", false, "sincronizar archivos y content.json sin perder cambios en HTML/CSS/JS ni textos")
	fs.BoolVar(&yes, "yes", false, "aplicar cambios de --update sin pedir confirmación")
	fs.BoolVar(&spa, "spa", false, "activar modo SPA en .prompt2site.json (útil en static)")
	fs.BoolVar(&cleanURLs, "clean-urls", false, "activar URLs limpias en .prompt2site.json")
	fs.Int64Var(&maxFileSize, "max-file-size", 0, "tamaño máximo de archivo en bytes (0 = 64 MiB)")

	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		return c.fail("invalid_args", "prompt2site scaffold: se espera exactamente una carpeta")
	}

	dir := fs.Arg(0)
	if update {
		if force {
			return c.fail("invalid_args", "prompt2site scaffold: --update y --force no pueden combinarse")
		}
		res, err := scaffold.Sync(scaffold.SyncOptions{
			SourceDir:   dir,
			Apply:       yes,
			MaxFileSize: maxFileSize,
		})
		if err != nil {
			return c.fail("scaffold_error", "prompt2site scaffold: %v", err)
		}
		needConfirm := !yes && res.HasChanges()
		if c.json {
			_ = c.outputJSON(map[string]any{
				"template":             res.Template,
				"outputDir":            res.OutputDir,
				"applied":              res.Applied,
				"requiresConfirmation": needConfirm,
				"added":                res.Added,
				"modified":             res.Modified,
				"removed":              res.Removed,
				"warnings":             res.Warnings,
			})
			if needConfirm {
				return ExitNeedConfirm
			}
			return ExitOK
		}
		if !res.HasChanges() {
			fmt.Fprintln(c.out, "site/ ya está sincronizado con la carpeta origen (sin cambios).")
			return ExitOK
		}
		for _, a := range res.Added {
			fmt.Fprintf(c.out, "  + agregado: %s\n", a)
		}
		for _, m := range res.Modified {
			fmt.Fprintf(c.out, "  ~ modificado: %s\n", m)
		}
		for _, r := range res.Removed {
			fmt.Fprintf(c.out, "  - quitado: %s\n", r)
		}
		if needConfirm {
			fmt.Fprintf(c.errOut, "prompt2site scaffold: ejecutá con --update --yes para aplicar estos cambios (código de salida 2).\n")
			return ExitNeedConfirm
		}
		fmt.Fprintf(c.out, "Sitio actualizado en: %s (HTML, CSS, JS y textos editados conservados)\n", res.OutputDir)
		return ExitOK
	}

	res, err := scaffold.Run(scaffold.Options{
		SourceDir:   dir,
		Template:    tmpl,
		ContentJSON: contentPath,
		Force:       force,
		MaxFileSize: maxFileSize,
		Title:       title,
		Description: description,
		Theme:       theme,
		SPA:         spa,
		CleanURLs:   cleanURLs,
	})
	if err != nil {
		return c.fail("scaffold_error", "prompt2site scaffold: %v", err)
	}

	if c.json {
		if err := c.outputJSON(res); err != nil {
			return c.fail("internal_error", "prompt2site scaffold: %v", err)
		}
		return ExitOK
	}

	fmt.Fprintf(c.out, "Sitio generado en: %s\n", res.OutputDir)
	if res.BackupDir != "" {
		fmt.Fprintf(c.out, "Copia de respaldo de site/ anterior: %s\n", res.BackupDir)
	}
	fmt.Fprintf(c.out, "Template: %s\n", res.Template)
	fmt.Fprintf(c.out, "Archivos generados: %d (%d bytes)\n", res.Files, res.Bytes)
	fmt.Fprintf(c.out, "Contrato: %s\n", res.ContentPath)
	fmt.Fprintf(c.out, "Configuración: %s\n", res.ConfigPath)
	for _, w := range res.Warnings {
		fmt.Fprintf(c.out, "Aviso: %s\n", w)
	}
	return ExitOK
}
