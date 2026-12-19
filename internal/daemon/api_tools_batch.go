package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"click2site/internal/explorer"
)

var (
	tagsStoreRegistryMu sync.Mutex
	tagsStoreRegistry   = map[string]*explorer.TagsStore{}
)

// registerToolsBatchRoutes monta las rutas del bloque Etapa 2B (renombrado
// masivo con preview/undo, buscador de duplicados solo lectura y etiquetas/favoritos).
// Todas quedan protegidas por d.auth(mux) (token constante + Host/Origin loopback).
func (d *Daemon) registerToolsBatchRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/explorer/tools/batch-rename/preview", d.handleExplorerBatchRenamePreview)
	mux.HandleFunc("/explorer/tools/batch-rename/apply", d.handleExplorerBatchRenameApply)
	mux.HandleFunc("/explorer/tools/batch-rename/undo", d.handleExplorerBatchRenameUndo)
	mux.HandleFunc("/explorer/tools/duplicates", d.handleExplorerDuplicates)
	mux.HandleFunc("/explorer/tags", d.handleExplorerTags)
}

func (d *Daemon) openTagsStore() (*explorer.TagsStore, error) {
	if strings.TrimSpace(d.stateDir) == "" {
		return nil, errors.New("directorio de estado del demonio no configurado")
	}
	key := filepath.Clean(d.stateDir)
	tagsStoreRegistryMu.Lock()
	defer tagsStoreRegistryMu.Unlock()
	if existing, ok := tagsStoreRegistry[key]; ok {
		return existing, nil
	}
	ts, err := explorer.OpenTagsStore(key)
	if err != nil {
		return nil, err
	}
	tagsStoreRegistry[key] = ts
	return ts, nil
}

func (d *Daemon) handleExplorerBatchRenamePreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root  string                   `json:"root"`
		Paths []string                 `json:"paths"`
		Rule  explorer.BatchRenameRule `json:"rule"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	st, err := d.openExplorer(req.Root)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	res, err := st.BatchRenamePreview(explorer.BatchRenameRequest{
		Paths: req.Paths,
		Rule:  req.Rule,
	})
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) handleExplorerBatchRenameApply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root  string                   `json:"root"`
		Paths []string                 `json:"paths"`
		Rule  explorer.BatchRenameRule `json:"rule"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	st, err := d.openExplorer(req.Root)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	res, err := st.BatchRenameApply(explorer.BatchRenameRequest{
		Paths: req.Paths,
		Rule:  req.Rule,
	})
	if errors.Is(err, explorer.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":     err.Error(),
			"code":      "conflict",
			"items":     res.Items,
			"conflicts": res.Conflicts,
		})
		return
	}
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) handleExplorerBatchRenameUndo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root    string `json:"root"`
		BatchID string `json:"batchId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	st, err := d.openExplorer(req.Root)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	res, err := st.BatchRenameUndo(strings.TrimSpace(req.BatchID))
	if errors.Is(err, explorer.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":     err.Error(),
			"code":      "conflict",
			"batchId":   res.BatchID,
			"items":     res.Items,
			"conflicts": res.Conflicts,
		})
		return
	}
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) handleExplorerDuplicates(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	st, err := d.openExplorer(q.Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	maxFiles, _ := strconv.Atoi(q.Get("maxFiles"))
	minSize, _ := strconv.ParseInt(q.Get("minSize"), 10, 64)
	includeEmpty := q.Get("includeEmpty") == "1" || strings.EqualFold(q.Get("includeEmpty"), "true")
	timeoutSec, _ := strconv.Atoi(q.Get("timeoutSec"))
	if timeoutSec <= 0 {
		timeoutSec = 30
	}
	if timeoutSec > 120 {
		timeoutSec = 120
	}

	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(timeoutSec)*time.Second)
	defer cancel()

	res, err := st.FindDuplicates(ctx, explorer.DuplicateOptions{
		RelDir:       q.Get("dir"),
		MaxFiles:     maxFiles,
		MinSize:      minSize,
		IncludeEmpty: includeEmpty,
	})
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			writeJSON(w, http.StatusRequestTimeout, map[string]any{"error": "el escaneo de duplicados excedió el tiempo límite", "code": "timeout"})
			return
		}
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) handleExplorerTags(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		d.handleExplorerTagsGet(w, r)
	case http.MethodPost:
		d.handleExplorerTagsPost(w, r)
	default:
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
	}
}

func (d *Daemon) handleExplorerTagsGet(w http.ResponseWriter, r *http.Request) {
	ts, err := d.openTagsStore()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	q := r.URL.Query()
	rawRoot := strings.TrimSpace(q.Get("root"))
	var resolvedRoot string
	if rawRoot != "" {
		st, err := d.openExplorer(rawRoot)
		if err != nil {
			writeExplorerStatus(w, err)
			return
		}
		resolvedRoot = st.Root()
	}

	rawRel := q.Get("path")
	var cleanRel string
	if rawRel != "" {
		var err error
		cleanRel, err = explorer.CleanRelPath(rawRel)
		if err != nil {
			writeExplorerStatus(w, err)
			return
		}
	}

	favOnly := q.Get("favorites") == "1" || strings.EqualFold(q.Get("favorites"), "true")
	list, err := ts.List(explorer.TagsFilter{
		Root:          resolvedRoot,
		Tag:           q.Get("tag"),
		FavoritesOnly: favOnly,
	})
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}

	resp := map[string]any{
		"items":          list.Items,
		"allTags":        list.AllTags,
		"favoritesCount": list.FavoritesCount,
	}
	if resolvedRoot != "" && rawRel != "" {
		item, err := ts.Get(resolvedRoot, cleanRel)
		if err != nil {
			writeExplorerStatus(w, err)
			return
		}
		resp["item"] = item
	}
	writeJSON(w, http.StatusOK, resp)
}

func (d *Daemon) handleExplorerTagsPost(w http.ResponseWriter, r *http.Request) {
	ts, err := d.openTagsStore()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	var req struct {
		Root     string   `json:"root"`
		RelPath  string   `json:"relPath"`
		Action   string   `json:"action"` // add_tag, remove_tag, set_tags, toggle_favorite, set_favorite
		Tag      string   `json:"tag"`
		Tags     []string `json:"tags"`
		Favorite *bool    `json:"favorite"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	st, err := d.openExplorer(req.Root)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	cleanRel, err := explorer.CleanRelPath(req.RelPath)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}

	action := strings.ToLower(strings.TrimSpace(req.Action))
	// Para acciones que etiquetan o marcan favorito verificamos que la ruta exista dentro de la cárcel.
	needsResolve := cleanRel != "" && (action == "add_tag" || action == "set_tags" || action == "toggle_favorite" || (action == "set_favorite" && req.Favorite != nil && *req.Favorite))
	if needsResolve {
		if _, _, rerr := st.Resolve(cleanRel); rerr != nil {
			writeExplorerStatus(w, rerr)
			return
		}
	}

	var item explorer.TagItem
	switch action {
	case "add_tag":
		item, err = ts.AddTag(st.Root(), cleanRel, req.Tag)
	case "remove_tag":
		item, err = ts.RemoveTag(st.Root(), cleanRel, req.Tag)
	case "set_tags":
		item, err = ts.SetTags(st.Root(), cleanRel, req.Tags)
	case "toggle_favorite":
		item, err = ts.ToggleFavorite(st.Root(), cleanRel)
	case "set_favorite":
		if req.Favorite == nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "campo favorite obligatorio"})
			return
		}
		item, err = ts.SetFavorite(st.Root(), cleanRel, *req.Favorite)
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "acción inválida (use add_tag, remove_tag, set_tags, toggle_favorite o set_favorite)"})
		return
	}
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}

	list, _ := ts.List(explorer.TagsFilter{Root: st.Root()})
	writeJSON(w, http.StatusOK, map[string]any{
		"item":           item,
		"allTags":        list.AllTags,
		"favoritesCount": list.FavoritesCount,
	})
}
