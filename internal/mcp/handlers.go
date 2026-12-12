package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"click2site/internal/inspect"
	"click2site/internal/release"
	"click2site/internal/scaffold"
	"click2site/internal/server"
	"click2site/internal/state"
	"click2site/internal/templates"
)

func toolDefinitions() []ToolDefinition {
	return []ToolDefinition{
		{
			Name:        "inspect_directory",
			Description: "Inspecciona una carpeta y sugiere el template más adecuado para generar un sitio web. Devuelve la lista de archivos detectados, el tipo sugerido y un content.json propuesto.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{
						"type":        "string",
						"description": "Ruta absoluta a la carpeta a inspeccionar",
					},
				},
				"required": []string{"path"},
			},
		},
		{
			Name:        "list_templates",
			Description: "Lista los templates disponibles para generar sitios web, con nombre, descripción y tipo de contenido que esperan.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "scaffold_site",
			Description: "Genera un sitio web completo en <carpeta>/site/ usando un template y los archivos de la carpeta. Opcionalmente recibe un content.json personalizado.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{
						"type":        "string",
						"description": "Ruta absoluta a la carpeta con los assets",
					},
					"template": map[string]any{
						"type":        "string",
						"description": "Nombre del template (vacío = auto-detectar)",
					},
					"content": map[string]any{
						"type":        "object",
						"description": "Contenido del content.json (opcional, se genera automáticamente si no se provee)",
					},
					"force": map[string]any{
						"type":        "boolean",
						"description": "Sobrescribir site/ si ya existe",
					},
				},
				"required": []string{"path"},
			},
		},
		{
			Name:        "publish_site",
			Description: "Publica un sitio web. Con confirm=false prepara la release aparte sin tocar lo publicado y devuelve releaseId + archivos con hashes. Con confirm=true exige ese releaseId y publica exactamente esa revisión.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{
						"type":        "string",
						"description": "Ruta absoluta a la carpeta (debe contener site/)",
					},
					"name": map[string]any{
						"type":        "string",
						"description": "Nombre del sitio",
					},
					"mode": map[string]any{
						"type":        "string",
						"enum":        []string{"quick", "named", "ssh"},
						"description": "Modo de túnel (default: quick)",
					},
					"confirm": map[string]any{
						"type":        "boolean",
						"description": "true = publicar la release revisada (requiere releaseId); false = solo preparar y mostrar resumen",
					},
					"releaseId": map[string]any{
						"type":        "string",
						"description": "ID de release devuelto por confirm=false (obligatorio cuando confirm=true)",
					},
					"allowPublicDb": map[string]any{
						"type":        "boolean",
						"description": "Confirmación aparte obligatoria cuando el sitio contiene bases de datos SQLite (se publican completas sin escaneo binario)",
					},
				},
				"required": []string{"path"},
			},
		},
		{
			Name:        "site_status",
			Description: "Devuelve el estado de todos los sitios publicados: URL, modo, salud, última recuperación.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "preview_site",
			Description: "Inicia o detiene una vista previa local estrictamente en 127.0.0.1 sin abrir túnel ni publicar nada a internet (AG-1, R1).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{
						"type":        "string",
						"description": "Ruta absoluta a la carpeta del proyecto (o a su subcarpeta site/)",
					},
					"stop": map[string]any{
						"type":        "boolean",
						"description": "true = detener la vista previa indicada en previewId",
					},
					"previewId": map[string]any{
						"type":        "string",
						"description": "ID de vista previa devuelto al iniciar (solo si stop=true)",
					},
				},
			},
		},
		{
			Name:        "update_site",
			Description: "Actualiza un sitio ya publicado sin cortar el túnel ni cambiar la URL. Con confirm=false sincroniza y prepara una release congelada aparte y devuelve releaseId. Con confirm=true exige ese releaseId para activar exactamente esa revisión (AG-1).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name": map[string]any{
						"type":        "string",
						"description": "Nombre del sitio ya publicado a actualizar",
					},
					"confirm": map[string]any{
						"type":        "boolean",
						"description": "true = activar la release preparada (requiere releaseId); false = solo preparar resumen sin tocar lo publicado",
					},
					"releaseId": map[string]any{
						"type":        "string",
						"description": "ID de release devuelto por confirm=false (obligatorio cuando confirm=true)",
					},
					"allowPublicDb": map[string]any{
						"type":        "boolean",
						"description": "Confirmación aparte obligatoria cuando hay archivos SQLite",
					},
				},
				"required": []string{"name"},
			},
		},
		{
			Name:        "rollback_site",
			Description: "Revierte un sitio publicado a una release archivada conservando el túnel y la URL. Con confirm=false lista las releases disponibles; con confirm=true exige el releaseId exacto a restaurar (AG-1, EX-2).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name": map[string]any{
						"type":        "string",
						"description": "Nombre del sitio a revertir",
					},
					"releaseId": map[string]any{
						"type":        "string",
						"description": "ID de la release archivada (r-...) devuelta por confirm=false (obligatorio cuando confirm=true)",
					},
					"confirm": map[string]any{
						"type":        "boolean",
						"description": "true = activar la release indicada (requiere releaseId); false = solo listar versiones disponibles",
					},
				},
				"required": []string{"name"},
			},
		},
		{
			Name:        "stop_site",
			Description: "Detiene y despublica un sitio.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name": map[string]any{
						"type":        "string",
						"description": "Nombre del sitio a detener",
					},
					"all": map[string]any{
						"type":        "boolean",
						"description": "Detener todos los sitios",
					},
				},
			},
		},
	}
}

type inspectDirArgs struct {
	Path string `json:"path"`
}

type scaffoldSiteArgs struct {
	Path     string          `json:"path"`
	Template string          `json:"template,omitempty"`
	Content  json.RawMessage `json:"content,omitempty"`
	Force    bool            `json:"force,omitempty"`
}

// PublishSiteParams representa los argumentos de la tool publish_site.
type PublishSiteParams struct {
	Path          string `json:"path"`
	Name          string `json:"name,omitempty"`
	Mode          string `json:"mode,omitempty"`
	Confirm       bool   `json:"confirm,omitempty"`
	ReleaseID     string `json:"releaseId,omitempty"`
	AllowPublicDB bool   `json:"allowPublicDb,omitempty"`
}

// StopSiteParams representa los argumentos de la tool stop_site.
type StopSiteParams struct {
	Name string `json:"name,omitempty"`
	All  bool   `json:"all,omitempty"`
}

// PreviewSiteParams representa los argumentos de preview_site (AG-1).
type PreviewSiteParams struct {
	Path      string `json:"path,omitempty"`
	Stop      bool   `json:"stop,omitempty"`
	PreviewID string `json:"previewId,omitempty"`
}

// UpdateSiteParams representa los argumentos de update_site (AG-1).
type UpdateSiteParams struct {
	Name          string `json:"name"`
	Confirm       bool   `json:"confirm,omitempty"`
	ReleaseID     string `json:"releaseId,omitempty"`
	AllowPublicDB bool   `json:"allowPublicDb,omitempty"`
}

// RollbackSiteParams representa los argumentos de rollback_site (AG-1).
type RollbackSiteParams struct {
	Name      string `json:"name"`
	ReleaseID string `json:"releaseId,omitempty"`
	Confirm   bool   `json:"confirm,omitempty"`
}

func (s *Server) callTool(_ context.Context, params CallToolParams) (*CallToolResult, *RPCError) {
	switch params.Name {
	case "inspect_directory":
		var args inspectDirArgs
		if err := parseArgs(params.Arguments, &args); err != nil || args.Path == "" {
			return nil, &RPCError{Code: ErrCodeInvalidParams, Message: "inspect_directory requiere el parámetro 'path'"}
		}
		res, err := inspect.Inspect(args.Path)
		if err != nil {
			return toolErrorResult(err), nil
		}
		return toolJSONResult(res), nil

	case "list_templates":
		list, err := templates.List()
		if err != nil {
			return toolErrorResult(err), nil
		}
		return toolJSONResult(list), nil

	case "scaffold_site":
		var args scaffoldSiteArgs
		if err := parseArgs(params.Arguments, &args); err != nil || args.Path == "" {
			return nil, &RPCError{Code: ErrCodeInvalidParams, Message: "scaffold_site requiere el parámetro 'path'"}
		}
		contentPath := ""
		if len(bytes.TrimSpace(args.Content)) > 0 && string(bytes.TrimSpace(args.Content)) != "null" {
			tmp, err := os.CreateTemp("", "prompt2site-mcp-content-*.json")
			if err != nil {
				return toolErrorResult(err), nil
			}
			contentPath = tmp.Name()
			defer os.Remove(contentPath)
			if _, err := tmp.Write(args.Content); err != nil {
				tmp.Close()
				return toolErrorResult(err), nil
			}
			tmp.Close()
		}
		res, err := scaffold.Run(scaffold.Options{
			SourceDir:   args.Path,
			Template:    args.Template,
			ContentJSON: contentPath,
			Force:       args.Force,
		})
		if err != nil {
			return toolErrorResult(err), nil
		}
		return toolJSONResult(res), nil

	case "publish_site":
		var args PublishSiteParams
		if err := parseArgs(params.Arguments, &args); err != nil || args.Path == "" {
			return nil, &RPCError{Code: ErrCodeInvalidParams, Message: "publish_site requiere el parámetro 'path'"}
		}
		if args.Mode == "" {
			args.Mode = "quick"
		}
		switch args.Mode {
		case "quick", "named", "ssh":
		default:
			return toolErrorResult(fmt.Errorf("modo inválido %q (use quick, named o ssh)", args.Mode)), nil
		}
		out, err := s.handlePublishSite(args)
		if err != nil {
			return toolErrorResult(err), nil
		}
		return toolJSONResult(out), nil

	case "site_status":
		out, err := s.handleSiteStatus()
		if err != nil {
			return toolErrorResult(err), nil
		}
		return toolJSONResult(out), nil

	case "preview_site":
		var args PreviewSiteParams
		if err := parseArgs(params.Arguments, &args); err != nil {
			return nil, &RPCError{Code: ErrCodeInvalidParams, Message: "parámetros inválidos en preview_site"}
		}
		if args.Stop {
			if strings.TrimSpace(args.PreviewID) == "" {
				return nil, &RPCError{Code: ErrCodeInvalidParams, Message: "preview_site con stop=true requiere 'previewId'"}
			}
		} else if strings.TrimSpace(args.Path) == "" {
			return nil, &RPCError{Code: ErrCodeInvalidParams, Message: "preview_site requiere 'path' (o stop=true con previewId)"}
		}
		out, err := s.handlePreviewSite(args)
		if err != nil {
			return toolErrorResult(err), nil
		}
		return toolJSONResult(out), nil

	case "update_site":
		var args UpdateSiteParams
		if err := parseArgs(params.Arguments, &args); err != nil || strings.TrimSpace(args.Name) == "" {
			return nil, &RPCError{Code: ErrCodeInvalidParams, Message: "update_site requiere el parámetro 'name'"}
		}
		out, err := s.handleUpdateSite(args)
		if err != nil {
			return toolErrorResult(err), nil
		}
		return toolJSONResult(out), nil

	case "rollback_site":
		var args RollbackSiteParams
		if err := parseArgs(params.Arguments, &args); err != nil || strings.TrimSpace(args.Name) == "" {
			return nil, &RPCError{Code: ErrCodeInvalidParams, Message: "rollback_site requiere el parámetro 'name'"}
		}
		out, err := s.handleRollbackSite(args)
		if err != nil {
			return toolErrorResult(err), nil
		}
		return toolJSONResult(out), nil

	case "stop_site":
		var args StopSiteParams
		if err := parseArgs(params.Arguments, &args); err != nil || (!args.All && args.Name == "") {
			return nil, &RPCError{Code: ErrCodeInvalidParams, Message: "stop_site requiere 'name' o 'all: true'"}
		}
		out, err := s.handleStopSite(args)
		if err != nil {
			return toolErrorResult(err), nil
		}
		return toolJSONResult(out), nil

	default:
		return nil, &RPCError{
			Code:    ErrCodeMethodNotFound,
			Message: fmt.Sprintf("tool desconocida: %q", params.Name),
		}
	}
}

func (s *Server) handlePublishSite(args PublishSiteParams) (any, error) {
	abs, err := filepath.Abs(args.Path)
	if err != nil {
		return nil, err
	}
	siteDir := filepath.Join(abs, "site")

	name := args.Name
	if name == "" {
		name = sanitizeSiteName(filepath.Base(abs))
	}
	releasesDir, err := state.ReleasesDir(name)
	if err != nil {
		return nil, err
	}
	if err := state.Ensure(filepath.Dir(releasesDir)); err != nil {
		return nil, err
	}

	// Sin confirm=true: preparamos en pending/ sin tocar current ni el historial.
	if !args.Confirm {
		if fi, err := os.Stat(siteDir); err != nil || !fi.IsDir() {
			if _, scErr := scaffold.Run(scaffold.Options{SourceDir: abs}); scErr != nil {
				return nil, fmt.Errorf("no existe %s y falló el scaffold automático (%w)", siteDir, scErr)
			}
		}
		cfgPath := filepath.Join(siteDir, ".prompt2site.json")
		if _, err := os.Stat(cfgPath); err == nil {
			if _, err := server.LoadSiteConfig(cfgPath); err != nil {
				return nil, err
			}
		}

		sum, err := (&release.Store{Dir: releasesDir}).Prepare(siteDir, release.Options{})
		if err != nil {
			return nil, err
		}

		return map[string]any{
			"requiresConfirmation": true,
			"published":            false,
			"releaseId":            sum.ReleaseID,
			"site":                 sum.Site,
			"folder":               sum.Folder,
			"files":                sum.Files,
			"bytes":                sum.Bytes,
			"fileList":             sum.FileList,
			"excluded":             sum.Excluded,
			"unreviewed":           sum.Unreviewed,
			"warnings":             sum.Warnings,
			"mode":                 args.Mode,
			"message":              "Previsualización lista sin modificar el sitio publicado. Mostrá este resumen al usuario y pedí confirmación explícita antes de volver a llamar con confirm=true y este releaseId (la confirmación final depende del cliente MCP).",
		}, nil
	}

	// Con confirm=true exigimos el releaseId de la revisión previa.
	if strings.TrimSpace(args.ReleaseID) == "" {
		return nil, fmt.Errorf("publish_site con confirm=true requiere el parámetro 'releaseId' obtenido de una revisión previa (confirm=false)")
	}

	// PL-15: exigir confirmación aparte si la release preparada contiene bases SQLite.
	if prep, loadErr := (&release.Store{Dir: releasesDir}).LoadPrepared(args.ReleaseID); loadErr == nil {
		if hasSQLiteInFiles(siteDir, prep.FileList) && !args.AllowPublicDB {
			return map[string]any{
				"requiresConfirmation":       true,
				"requiresSqliteConfirmation": true,
				"published":                  false,
				"releaseId":                  args.ReleaseID,
				"message":                    "Esta publicación incluye una base de datos SQLite completa que quedará pública y el escáner no revisa binarios; confirmá explícitamente con allowPublicDb=true.",
			}, nil
		}
	}

	if s.PublishFunc != nil {
		return s.PublishFunc(args)
	}

	req := map[string]any{
		"name":      name,
		"folder":    abs,
		"siteDir":   siteDir,
		"releaseId": args.ReleaseID,
		"mode":      args.Mode,
		"modes":     defaultFallbackModes(args.Mode),
	}
	var resp struct {
		Site      string `json:"site"`
		ReleaseID string `json:"releaseId,omitempty"`
		Mode      string `json:"mode"`
		LocalURL  string `json:"localUrl"`
	}
	if err := callDaemonAPI(http.MethodPost, "/publish", req, &resp); err != nil {
		return nil, err
	}

	publicURL := waitDaemonPublicURL(name)
	if publicURL == "" {
		return nil, fmt.Errorf("tunnel_timeout: el sitio está activo localmente en %s, pero el túnel no devolvió URL pública en 60 s", resp.LocalURL)
	}
	return map[string]any{
		"published": true,
		"site":      resp.Site,
		"releaseId": resp.ReleaseID,
		"mode":      resp.Mode,
		"localUrl":  resp.LocalURL,
		"publicUrl": publicURL,
	}, nil
}

func (s *Server) handleSiteStatus() (any, error) {
	if s.StatusFunc != nil {
		return s.StatusFunc()
	}
	var st map[string]any
	if err := callDaemonAPI(http.MethodGet, "/status", nil, &st); err != nil {
		return nil, err
	}
	return st, nil
}

func (s *Server) handlePreviewSite(args PreviewSiteParams) (any, error) {
	if s.PreviewFunc != nil {
		return s.PreviewFunc(args)
	}
	if args.Stop {
		var resp map[string]any
		if err := callDaemonAPI(http.MethodPost, "/preview/stop", map[string]any{"previewId": args.PreviewID}, &resp); err != nil {
			return nil, err
		}
		return resp, nil
	}
	abs, err := filepath.Abs(args.Path)
	if err != nil {
		return nil, err
	}
	var resp map[string]any
	if err := callDaemonAPI(http.MethodPost, "/preview", map[string]any{"folder": abs}, &resp); err != nil {
		return nil, err
	}
	resp["localOnly"] = true
	return resp, nil
}

func (s *Server) handleUpdateSite(args UpdateSiteParams) (any, error) {
	st, err := state.Load()
	if err != nil {
		return nil, err
	}
	siteCfg, ok := st.Get(args.Name)
	if !ok {
		return nil, fmt.Errorf("sitio %q no encontrado en state.json", args.Name)
	}
	releasesDir, err := state.ReleasesDir(args.Name)
	if err != nil {
		return nil, err
	}
	if err := state.Ensure(filepath.Dir(releasesDir)); err != nil {
		return nil, err
	}
	store := &release.Store{Dir: releasesDir}

	if !args.Confirm {
		siteDir := siteCfg.SiteDir
		if siteDir == "" && siteCfg.Folder != "" {
			siteDir = filepath.Join(siteCfg.Folder, "site")
		}
		if siteCfg.Folder != "" {
			if _, statErr := os.Stat(filepath.Join(siteDir, "content.json")); statErr == nil {
				if _, err := scaffold.Sync(scaffold.SyncOptions{
					SourceDir:   siteCfg.Folder,
					MaxFileSize: siteCfg.MaxFileSize,
				}); err != nil {
					return nil, fmt.Errorf("sincronizando %s: %w", siteCfg.Name, err)
				}
			}
		}
		sum, err := store.Prepare(siteDir, release.Options{MaxFileSize: siteCfg.MaxFileSize})
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"requiresConfirmation": true,
			"updated":              false,
			"site":                 siteCfg.Name,
			"releaseId":            sum.ReleaseID,
			"files":                sum.Files,
			"bytes":                sum.Bytes,
			"fileList":             sum.FileList,
			"excluded":             sum.Excluded,
			"warnings":             sum.Warnings,
			"publicUrl":            siteCfg.PublicURL,
			"message":              "Actualización preparada sin modificar el sitio publicado. Pedí confirmación explícita al usuario y volvé a llamar a update_site con confirm=true y este releaseId (la confirmación final depende del cliente MCP).",
		}, nil
	}

	// AG-1: toda acción que cambie algo publicado exige releaseId de la revisión previa.
	if strings.TrimSpace(args.ReleaseID) == "" {
		return nil, fmt.Errorf("update_site con confirm=true exige el parámetro 'releaseId' obtenido de una revisión previa (confirm=false)")
	}
	prep, err := store.LoadPrepared(args.ReleaseID)
	if err != nil {
		return nil, err
	}
	siteDir := siteCfg.SiteDir
	if siteDir == "" && siteCfg.Folder != "" {
		siteDir = filepath.Join(siteCfg.Folder, "site")
	}
	if hasSQLiteInFiles(siteDir, prep.FileList) && !args.AllowPublicDB {
		return map[string]any{
			"requiresConfirmation":       true,
			"requiresSqliteConfirmation": true,
			"updated":                    false,
			"releaseId":                  args.ReleaseID,
			"message":                    "Esta actualización incluye una base SQLite completa que quedará pública; confirmá con allowPublicDb=true.",
		}, nil
	}

	if s.UpdateFunc != nil {
		return s.UpdateFunc(args)
	}
	req := map[string]any{
		"name":      siteCfg.Name,
		"folder":    siteCfg.Folder,
		"siteDir":   siteDir,
		"releaseId": args.ReleaseID,
		"mode":      siteCfg.Mode,
		"port":      siteCfg.Port,
		"publicURL": siteCfg.PublicURL,
		"modes":     siteCfg.Modes,
	}
	var resp map[string]any
	if err := callDaemonAPI(http.MethodPost, "/publish", req, &resp); err != nil {
		return nil, err
	}
	resp["updated"] = true
	resp["publicUrl"] = siteCfg.PublicURL
	return resp, nil
}

func (s *Server) handleRollbackSite(args RollbackSiteParams) (any, error) {
	releasesDir, err := state.ReleasesDir(args.Name)
	if err != nil {
		return nil, err
	}
	store := &release.Store{Dir: releasesDir}
	releases, err := store.ListReleases()
	if err != nil {
		return nil, err
	}

	if !args.Confirm {
		suggested := ""
		for _, r := range releases {
			if !r.Active {
				suggested = r.ID
				break
			}
		}
		return map[string]any{
			"requiresConfirmation": true,
			"rolledBack":           false,
			"site":                 args.Name,
			"releases":             releases,
			"suggestedReleaseId":   suggested,
			"message":              "Mostrá las versiones disponibles al usuario y pedí confirmación explícita antes de volver a llamar a rollback_site con confirm=true y el releaseId elegido (la confirmación final depende del cliente MCP).",
		}, nil
	}

	// AG-1: toda acción que cambie algo publicado exige releaseId de la revisión previa.
	if strings.TrimSpace(args.ReleaseID) == "" {
		return nil, fmt.Errorf("rollback_site con confirm=true exige el parámetro 'releaseId' obtenido de la revisión previa (confirm=false)")
	}
	found := false
	for _, r := range releases {
		if r.ID == args.ReleaseID {
			found = true
			break
		}
	}
	if !found && s.RollbackFunc == nil {
		return nil, fmt.Errorf("la release archivada %q no existe para el sitio %q", args.ReleaseID, args.Name)
	}

	if s.RollbackFunc != nil {
		return s.RollbackFunc(args)
	}
	var resp map[string]any
	if err := callDaemonAPI(http.MethodPost, "/rollback", map[string]any{
		"name":      args.Name,
		"releaseId": args.ReleaseID,
	}, &resp); err != nil {
		return nil, err
	}
	resp["rolledBack"] = true
	return resp, nil
}

func (s *Server) handleStopSite(args StopSiteParams) (any, error) {
	if s.StopFunc != nil {
		return s.StopFunc(args)
	}
	var resp map[string]any
	req := map[string]any{
		"name": args.Name,
		"all":  args.All,
	}
	if err := callDaemonAPI(http.MethodPost, "/stop", req, &resp); err != nil {
		return nil, err
	}
	return resp, nil
}

func hasSQLiteInFiles(siteDir string, files []release.FileEntry) bool {
	if data, err := os.ReadFile(filepath.Join(siteDir, "content.json")); err == nil {
		if strings.Contains(string(data), `"template": "sqlite-studio"`) {
			return true
		}
	}
	for _, f := range files {
		ext := strings.ToLower(filepath.Ext(f.Path))
		if ext == ".sqlite" || ext == ".sqlite3" || ext == ".db" {
			return true
		}
	}
	return false
}

func callDaemonAPI(method, path string, reqBody, respBody any) error {
	if err := callDaemonOnce(method, path, reqBody, respBody); err == nil {
		return nil
	}
	// Si el demonio estaba detenido, intentar arrancarlo vía el mismo binario (`status --json`).
	if exe, err := os.Executable(); err == nil {
		base := filepath.Base(exe)
		if !strings.HasSuffix(base, ".test") && !strings.HasSuffix(base, ".test.exe") {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			_ = exec.CommandContext(ctx, exe, "--json", "status").Run()
			cancel()
		}
	}
	return callDaemonOnce(method, path, reqBody, respBody)
}

func callDaemonOnce(method, path string, reqBody, respBody any) error {
	dir, err := state.Dir()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(dir, "daemon.json"))
	if err != nil {
		return fmt.Errorf("el demonio de Click2Site no está activo (%w)", err)
	}
	var info struct {
		Port  int    `json:"port"`
		Token string `json:"token"`
	}
	if err := json.Unmarshal(data, &info); err != nil {
		return err
	}

	var body io.Reader
	if reqBody != nil {
		raw, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	url := fmt.Sprintf("http://127.0.0.1:%d%s", info.Port, path)
	hr, err := http.NewRequest(method, url, body)
	if err != nil {
		return err
	}
	hr.Header.Set("X-Click2Site-Token", info.Token)
	if reqBody != nil {
		hr.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{Timeout: 30 * time.Second}
	res, err := client.Do(hr)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	respData, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		return fmt.Errorf("demonio HTTP %d: %s", res.StatusCode, strings.TrimSpace(string(respData)))
	}
	if respBody != nil && len(respData) > 0 {
		return json.Unmarshal(respData, respBody)
	}
	return nil
}

func waitDaemonPublicURL(name string) string {
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		var st struct {
			Sites []struct {
				Name      string `json:"name"`
				PublicURL string `json:"publicUrl"`
			} `json:"sites"`
		}
		if err := callDaemonAPI(http.MethodGet, "/status", nil, &st); err == nil {
			for _, s := range st.Sites {
				if s.Name == name && s.PublicURL != "" {
					return s.PublicURL
				}
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	return ""
}

func defaultFallbackModes(mode string) []string {
	switch mode {
	case "named":
		return []string{"named", "ssh"}
	case "ssh":
		return []string{"ssh"}
	default:
		return []string{"quick", "ssh"}
	}
}

func sanitizeSiteName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = "sitio"
	}
	return out
}

func parseArgs(raw json.RawMessage, dst any) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	return json.Unmarshal(raw, dst)
}

func toolJSONResult(v any) *CallToolResult {
	data, _ := json.MarshalIndent(v, "", "  ")
	return &CallToolResult{
		Content: []ToolContent{
			{
				Type: "text",
				Text: string(data),
			},
		},
	}
}

func toolErrorResult(err error) *CallToolResult {
	return &CallToolResult{
		IsError: true,
		Content: []ToolContent{
			{
				Type: "text",
				Text: err.Error(),
			},
		},
	}
}
