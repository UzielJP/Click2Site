package cli

import (
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"

	"click2site/internal/release"
	"click2site/internal/state"
)

// cmdRollback implementa `click2site rollback <sitio> [--release <id>] [--yes] [--json]` (EX-2).
// Sin --yes lista las releases archivadas e indica cuál se activará (código 2).
// Con --yes activa la release elegida sin reiniciar el túnel y conservando la URL (código 0).
func (c *ctx) cmdRollback(args []string) int {
	fs := c.newFlagSet("rollback")
	var (
		releaseID string
		yes       bool
	)
	fs.StringVar(&releaseID, "release", "", "identificador de la release archivada a activar (por defecto, la anterior más reciente)")
	fs.BoolVar(&yes, "yes", false, "confirmar el rollback y activar la release elegida")

	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	pos := fs.Args()
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		return c.fail("invalid_args", "uso: click2site rollback <sitio> [--release <id>] [--yes] [--json]")
	}
	siteName := strings.TrimSpace(pos[0])

	// Cargar lista de releases (desde demonio si corre, o directo desde stateDir).
	var (
		releases  []release.ReleaseRecord
		publicURL string
		localURL  string
		siteState string
	)
	if info, err := loadDaemonInfo(); err == nil && info.alive() {
		client := newDaemonClient(info)
		var resp struct {
			Site      string                  `json:"site"`
			Status    string                  `json:"status"`
			LocalURL  string                  `json:"localUrl"`
			PublicURL string                  `json:"publicUrl"`
			Releases  []release.ReleaseRecord `json:"releases"`
		}
		status, callErr := client.do(http.MethodGet, "/releases?name="+url.QueryEscape(siteName), nil, &resp)
		if callErr != nil {
			if status == http.StatusNotFound {
				return c.fail("site_not_found", "sitio %q no encontrado", siteName)
			}
			return c.fail("daemon_error", "%v", callErr)
		}
		releases = resp.Releases
		publicURL = resp.PublicURL
		localURL = resp.LocalURL
		siteState = resp.Status
	} else {
		st, err := state.Load()
		if err != nil {
			return c.fail("state_error", "%v", err)
		}
		cfg, ok := st.Get(siteName)
		if !ok {
			return c.fail("site_not_found", "sitio %q no encontrado", siteName)
		}
		dir, err := state.Dir()
		if err != nil {
			return c.fail("state_error", "%v", err)
		}
		store := &release.Store{Dir: filepath.Join(dir, "releases", siteName)}
		list, err := store.ListReleases()
		if err != nil {
			return c.fail("release_error", "%v", err)
		}
		releases = list
		publicURL = cfg.PublicURL
		localURL = fmt.Sprintf("http://127.0.0.1:%d", cfg.Port)
		siteState = cfg.Status
	}

	targetID := strings.TrimSpace(releaseID)
	activeID := ""
	foundTarget := false
	for _, rec := range releases {
		if rec.Active {
			activeID = rec.ID
		} else if targetID == "" {
			targetID = rec.ID
			foundTarget = true
		}
		if targetID != "" && rec.ID == targetID {
			foundTarget = true
		}
	}

	if targetID == "" {
		return c.fail("no_previous_release", "el sitio %q no tiene releases anteriores archivadas para volver atrás", siteName)
	}
	if !foundTarget {
		return c.fail("release_not_found", "release %q no encontrada para el sitio %q", targetID, siteName)
	}

	// Sin --yes: mostrar releases archivadas + resumen y salir con código 2.
	if !yes {
		if c.json {
			c.outputJSON(map[string]any{
				"site":                 siteName,
				"activeRelease":        activeID,
				"targetRelease":        targetID,
				"status":               siteState,
				"localUrl":             localURL,
				"publicUrl":            publicURL,
				"preservesUrl":         true,
				"requiresConfirmation": true,
				"releases":             releases,
			})
			return ExitNeedConfirm
		}
		fmt.Fprintf(c.out, "Releases archivadas de %q:\n", siteName)
		for _, rec := range releases {
			mark := " "
			if rec.Active {
				mark = "*"
			}
			fmt.Fprintf(c.out, "  %s %s  (%s · %d archivos · %s)\n", mark, rec.ID, rec.CreatedAt, rec.Files, formatHumanBytes(rec.Bytes))
		}
		fmt.Fprintf(c.out, "\nSe activará %s sin reiniciar el túnel (conserva la URL).\n", targetID)
		fmt.Fprintf(c.out, "Confirmá con: click2site rollback %s --release %s --yes\n", siteName, targetID)
		return ExitNeedConfirm
	}

	// Con --yes: aplicar en caliente vía demonio si corre, o directo sobre el almacén local si está apagado.
	if info, err := loadDaemonInfo(); err == nil && info.alive() {
		client := newDaemonClient(info)
		var resp map[string]any
		if _, err := client.do(http.MethodPost, "/rollback", map[string]any{
			"name":      siteName,
			"releaseId": targetID,
		}, &resp); err != nil {
			return c.fail("rollback_failed", "%v", err)
		}
		if c.json {
			c.outputJSON(resp)
			return ExitOK
		}
		fmt.Fprintf(c.out, "✓ Sitio %q restaurado a la release %s (misma URL: %s).\n", siteName, targetID, stringVal(resp["publicUrl"], localURL))
		return ExitOK
	}

	// Demonio apagado: actualizar puntero activo y state.json de forma segura.
	dir, err := state.Dir()
	if err != nil {
		return c.fail("state_error", "%v", err)
	}
	store := &release.Store{Dir: filepath.Join(dir, "releases", siteName)}
	rec, err := store.ActivateExisting(targetID)
	if err != nil {
		return c.fail("rollback_failed", "%v", err)
	}
	st, err := state.Load()
	if err != nil {
		return c.fail("state_error", "%v", err)
	}
	if cfg, ok := st.Get(siteName); ok {
		cfg.ReleaseDir = rec.Path
		st.Upsert(cfg)
		_ = st.Save()
	}
	if c.json {
		c.outputJSON(map[string]any{
			"site":              siteName,
			"releaseId":         rec.ID,
			"previousReleaseId": activeID,
			"files":             rec.Files,
			"bytes":             rec.Bytes,
			"status":            siteState,
			"localUrl":          localURL,
			"publicUrl":         publicURL,
			"hotSwapped":        false,
		})
		return ExitOK
	}
	fmt.Fprintf(c.out, "✓ Sitio %q restaurado a la release %s (encendelo con `click2site start %s`).\n", siteName, rec.ID, siteName)
	return ExitOK
}

func stringVal(v any, fallback string) string {
	if s, ok := v.(string); ok && s != "" {
		return s
	}
	return fallback
}

func formatHumanBytes(b int64) string {
	switch {
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(b)/(1<<10))
	default:
		return fmt.Sprintf("%d B", b)
	}
}
