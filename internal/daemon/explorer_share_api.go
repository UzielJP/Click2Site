package daemon

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"click2site/internal/explorer"
	"click2site/internal/share"
)

func (d *Daemon) registerExplorerAndShareRoutes(mux *http.ServeMux) {
	// Explorador local (H1, H2, H5, H7)
	mux.HandleFunc("/explorer/list", d.handleExplorerList)
	mux.HandleFunc("/explorer/search", d.handleExplorerSearch)
	mux.HandleFunc("/explorer/stat", d.handleExplorerStat)
	mux.HandleFunc("/explorer/file", d.handleExplorerFile)
	mux.HandleFunc("/explorer/mkdir", d.handleExplorerMkdir)
	mux.HandleFunc("/explorer/copy", d.handleExplorerCopy)
	mux.HandleFunc("/explorer/move", d.handleExplorerMove)
	mux.HandleFunc("/explorer/rename", d.handleExplorerRename)
	mux.HandleFunc("/explorer/trash", d.handleExplorerTrash)
	mux.HandleFunc("/explorer/trash/restore", d.handleExplorerTrashRestore)
	mux.HandleFunc("/explorer/trash/purge", d.handleExplorerTrashPurge)
	mux.HandleFunc("/explorer/save", d.handleExplorerSave)
	mux.HandleFunc("/explorer/save-binary", d.handleExplorerSaveBinary)
	mux.HandleFunc("/explorer/history", d.handleExplorerHistory)
	mux.HandleFunc("/explorer/history/restore", d.handleExplorerHistoryRestore)
	mux.HandleFunc("/explorer/archive/list", d.handleExplorerArchiveList)
	mux.HandleFunc("/explorer/archive/extract", d.handleExplorerArchiveExtract)
	mux.HandleFunc("/explorer/archive/create", d.handleExplorerArchiveCreate)
	mux.HandleFunc("/explorer/ooxml/xlsx", d.handleExplorerReadXLSX)
	mux.HandleFunc("/explorer/ooxml/xlsx/edit", d.handleExplorerEditXLSX)
	mux.HandleFunc("/explorer/ooxml/docx", d.handleExplorerReadDOCX)
	mux.HandleFunc("/explorer/ooxml/docx/edit", d.handleExplorerEditDOCX)
	mux.HandleFunc("/explorer/ooxml/pptx", d.handleExplorerReadPPTX)
	mux.HandleFunc("/explorer/ooxml/pptx/edit", d.handleExplorerEditPPTX)
	mux.HandleFunc("/explorer/tools/hash", d.handleExplorerHash)
	mux.HandleFunc("/explorer/tools/split", d.handleExplorerSplit)
	mux.HandleFunc("/explorer/tools/join", d.handleExplorerJoin)
	mux.HandleFunc("/explorer/tools/eml", d.handleExplorerEML)
	mux.HandleFunc("/explorer/tools/eml/save-attachment", d.handleExplorerEMLSaveAtt)
	mux.HandleFunc("/explorer/tools/image-meta", d.handleExplorerImageMeta)
	mux.HandleFunc("/explorer/tools/strip-meta", d.handleExplorerStripMeta)
	mux.HandleFunc("/explorer/tools/diff", d.handleExplorerDiff)

	// Compartir carpetas (H3 y H4) + generador QR (H3-02, H8-02)
	mux.HandleFunc("/share/scan", d.handleShareScan)
	mux.HandleFunc("/share/create", d.handleShareCreate)
	mux.HandleFunc("/share/list", d.handleShareList)
	mux.HandleFunc("/share/presenter", d.handleSharePresenter)
	mux.HandleFunc("/share/kick", d.handleShareKick)
	mux.HandleFunc("/share/close", d.handleShareClose)
	mux.HandleFunc("/share/close-all", d.handleShareCloseAll)
	mux.HandleFunc("/share/history", d.handleShareHistory)
	mux.HandleFunc("/share/history/restore", d.handleShareHistoryRestore)
	mux.HandleFunc("/qr", d.handleQR)
}

func (d *Daemon) openExplorer(root string) (*explorer.Store, error) {
	abs, err := filepath.Abs(strings.TrimSpace(root))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(abs))
	metaDir := filepath.Join(d.stateDir, "explorer-meta", hex.EncodeToString(sum[:8]))
	return explorer.Open(explorer.Options{Root: abs, MetaDir: metaDir})
}

func writeExplorerStatus(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, explorer.ErrOutsideRoot):
		writeJSON(w, http.StatusForbidden, map[string]any{"error": err.Error()})
	case errors.Is(err, explorer.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
	case errors.Is(err, explorer.ErrConflict), errors.Is(err, explorer.ErrVersionConflict):
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
}

func (d *Daemon) handleExplorerList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	st, err := d.openExplorer(r.URL.Query().Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	res, err := st.List(r.URL.Query().Get("dir"), explorer.ListOptions{
		SortBy: r.URL.Query().Get("sort"),
		Desc:   r.URL.Query().Get("desc") == "1",
		Offset: offset,
		Limit:  limit,
	})
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) handleExplorerSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	st, err := d.openExplorer(r.URL.Query().Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	res, err := st.Search(r.Context(), explorer.SearchOptions{
		Query:    r.URL.Query().Get("q"),
		Ext:      r.URL.Query().Get("ext"),
		Category: r.URL.Query().Get("category"),
		RelDir:   r.URL.Query().Get("dir"),
		SortBy:   r.URL.Query().Get("sort"),
		Desc:     r.URL.Query().Get("desc") == "1",
		Offset:   offset,
		Limit:    limit,
	})
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) handleExplorerStat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	st, err := d.openExplorer(r.URL.Query().Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	e, err := st.Stat(r.URL.Query().Get("path"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func (d *Daemon) handleExplorerFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	st, err := d.openExplorer(r.URL.Query().Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	f, entry, err := st.OpenRead(r.URL.Query().Get("path"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		http.Error(w, "error leyendo archivo", http.StatusInternalServerError)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	if entry.Isolated {
		w.Header().Set("Content-Security-Policy", "sandbox")
	}
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", entry.Name))
	} else if entry.Mime != "" {
		w.Header().Set("Content-Type", entry.Mime)
	}
	http.ServeContent(w, r, entry.Name, fi.ModTime(), f)
}

func (d *Daemon) handleExplorerMkdir(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root    string `json:"root"`
		RelPath string `json:"relPath"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	st, err := d.openExplorer(req.Root)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	e, err := st.Mkdir(req.RelPath)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func (d *Daemon) handleExplorerCopy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root      string `json:"root"`
		Src       string `json:"src"`
		Dst       string `json:"dst"`
		Overwrite bool   `json:"overwrite"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	st, err := d.openExplorer(req.Root)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	ci, err := st.Copy(req.Src, req.Dst, req.Overwrite)
	if errors.Is(err, explorer.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "conflict": ci})
		return
	}
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (d *Daemon) handleExplorerMove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root      string `json:"root"`
		Src       string `json:"src"`
		Dst       string `json:"dst"`
		Overwrite bool   `json:"overwrite"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	st, err := d.openExplorer(req.Root)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	ci, err := st.Move(req.Src, req.Dst, req.Overwrite)
	if errors.Is(err, explorer.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "conflict": ci})
		return
	}
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (d *Daemon) handleExplorerRename(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root      string `json:"root"`
		Src       string `json:"src"`
		NewName   string `json:"newName"`
		Overwrite bool   `json:"overwrite"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	st, err := d.openExplorer(req.Root)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	ci, err := st.Rename(req.Src, req.NewName, req.Overwrite)
	if errors.Is(err, explorer.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "conflict": ci})
		return
	}
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (d *Daemon) handleExplorerTrash(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		st, err := d.openExplorer(r.URL.Query().Get("root"))
		if err != nil {
			writeExplorerStatus(w, err)
			return
		}
		items, err := st.ListTrash()
		if err != nil {
			writeExplorerStatus(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	case http.MethodPost:
		var req struct {
			Root    string `json:"root"`
			RelPath string `json:"relPath"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
			return
		}
		st, err := d.openExplorer(req.Root)
		if err != nil {
			writeExplorerStatus(w, err)
			return
		}
		item, err := st.Trash(req.RelPath)
		if err != nil {
			writeExplorerStatus(w, err)
			return
		}
		writeJSON(w, http.StatusOK, item)
	default:
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
	}
}

func (d *Daemon) handleExplorerTrashRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root      string `json:"root"`
		ID        string `json:"id"`
		Overwrite bool   `json:"overwrite"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	st, err := d.openExplorer(req.Root)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	item, ci, err := st.RestoreTrash(req.ID, req.Overwrite)
	if errors.Is(err, explorer.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "conflict": ci, "item": item})
		return
	}
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (d *Daemon) handleExplorerTrashPurge(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root string `json:"root"`
		ID   string `json:"id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	st, err := d.openExplorer(req.Root)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	if err := st.PurgeTrash(req.ID); err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (d *Daemon) handleExplorerSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root             string `json:"root"`
		RelPath          string `json:"relPath"`
		Content          string `json:"content"`
		ExpectedVersion  string `json:"expectedVersion"`
		KeepConflictCopy bool   `json:"keepConflictCopy"`
		Note             string `json:"note"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	st, err := d.openExplorer(req.Root)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	res, err := st.SaveFile(req.RelPath, []byte(req.Content), explorer.SaveOptions{
		ExpectedVersion:  req.ExpectedVersion,
		KeepConflictCopy: req.KeepConflictCopy,
		Author:           "dueño",
		Note:             req.Note,
	})
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) handleExplorerSaveBinary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root            string `json:"root"`
		RelPath         string `json:"relPath"`
		DataBase64      string `json:"dataBase64"`
		ExpectedVersion string `json:"expectedVersion"`
		Note            string `json:"note"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 48<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	rawStr := req.DataBase64
	if idx := strings.Index(rawStr, ","); idx > 0 && strings.HasPrefix(rawStr, "data:") {
		rawStr = rawStr[idx+1:]
	}
	data, err := base64.StdEncoding.DecodeString(rawStr)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "base64 inválido"})
		return
	}
	st, err := d.openExplorer(req.Root)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	res, err := st.SaveFile(req.RelPath, data, explorer.SaveOptions{
		ExpectedVersion: req.ExpectedVersion,
		Author:          "dueño",
		Note:            req.Note,
	})
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) handleExplorerHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	st, err := d.openExplorer(r.URL.Query().Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	items, err := st.ListHistory(r.URL.Query().Get("path"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"history": items})
}

func (d *Daemon) handleExplorerHistoryRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root      string `json:"root"`
		RelPath   string `json:"relPath"`
		VersionID string `json:"versionId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	st, err := d.openExplorer(req.Root)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	res, err := st.RestoreHistory(req.RelPath, req.VersionID, "dueño")
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) handleExplorerArchiveList(w http.ResponseWriter, r *http.Request) {
	st, err := d.openExplorer(r.URL.Query().Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	res, err := st.ListArchive(r.URL.Query().Get("path"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) handleExplorerArchiveExtract(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root      string `json:"root"`
		ZipPath   string `json:"zipPath"`
		DestDir   string `json:"destDir"`
		Overwrite bool   `json:"overwrite"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	st, err := d.openExplorer(req.Root)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	res, err := st.ExtractZip(req.ZipPath, req.DestDir, explorer.ExtractOptions{Overwrite: req.Overwrite})
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) handleExplorerArchiveCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root      string   `json:"root"`
		Paths     []string `json:"paths"`
		DestZip   string   `json:"destZip"`
		Overwrite bool     `json:"overwrite"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	st, err := d.openExplorer(req.Root)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	e, err := st.CreateZip(req.Paths, req.DestZip, req.Overwrite)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func (d *Daemon) handleExplorerReadXLSX(w http.ResponseWriter, r *http.Request) {
	st, err := d.openExplorer(r.URL.Query().Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	wb, err := st.ReadXLSX(r.URL.Query().Get("path"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wb)
}

func (d *Daemon) handleExplorerEditXLSX(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root            string                  `json:"root"`
		RelPath         string                  `json:"relPath"`
		ExpectedVersion string                  `json:"expectedVersion"`
		Edits           []explorer.XLSXCellEdit `json:"edits"`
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
	res, err := st.EditXLSXCells(req.RelPath, req.Edits, req.ExpectedVersion, "dueño")
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) handleExplorerReadDOCX(w http.ResponseWriter, r *http.Request) {
	st, err := d.openExplorer(r.URL.Query().Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	doc, err := st.ReadDOCX(r.URL.Query().Get("path"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (d *Daemon) handleExplorerEditDOCX(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root            string                       `json:"root"`
		RelPath         string                       `json:"relPath"`
		ExpectedVersion string                       `json:"expectedVersion"`
		Edits           []explorer.DOCXParagraphEdit `json:"edits"`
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
	res, err := st.EditDOCXParagraphs(req.RelPath, req.Edits, req.ExpectedVersion, "dueño")
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) handleExplorerReadPPTX(w http.ResponseWriter, r *http.Request) {
	st, err := d.openExplorer(r.URL.Query().Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	pres, err := st.ReadPPTX(r.URL.Query().Get("path"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pres)
}

func (d *Daemon) handleExplorerEditPPTX(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root            string                  `json:"root"`
		RelPath         string                  `json:"relPath"`
		ExpectedVersion string                  `json:"expectedVersion"`
		Edits           []explorer.PPTXTextEdit `json:"edits"`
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
	res, err := st.EditPPTXTexts(req.RelPath, req.Edits, req.ExpectedVersion, "dueño")
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) handleExplorerHash(w http.ResponseWriter, r *http.Request) {
	st, err := d.openExplorer(r.URL.Query().Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	res, err := st.HashFile(r.URL.Query().Get("path"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) handleExplorerSplit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root     string `json:"root"`
		RelPath  string `json:"relPath"`
		PartSize int64  `json:"partSize"`
		DestDir  string `json:"destDir"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	st, err := d.openExplorer(req.Root)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	res, err := st.SplitFile(req.RelPath, req.PartSize, req.DestDir)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) handleExplorerJoin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root           string   `json:"root"`
		Parts          []string `json:"parts"`
		DestPath       string   `json:"destPath"`
		ExpectedSHA256 string   `json:"expectedSha256"`
		Overwrite      bool     `json:"overwrite"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	st, err := d.openExplorer(req.Root)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	entry, sha, err := st.JoinFiles(req.Parts, req.DestPath, req.ExpectedSHA256, req.Overwrite)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entry": entry, "sha256": sha})
}

func (d *Daemon) handleExplorerEML(w http.ResponseWriter, r *http.Request) {
	st, err := d.openExplorer(r.URL.Query().Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	msg, _, err := st.ParseEML(r.URL.Query().Get("path"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, msg)
}

func (d *Daemon) handleExplorerEMLSaveAtt(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root    string `json:"root"`
		RelPath string `json:"relPath"`
		Index   int    `json:"index"`
		DestDir string `json:"destDir"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	st, err := d.openExplorer(req.Root)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	res, err := st.SaveEMLAttachment(req.RelPath, req.Index, req.DestDir)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) handleExplorerImageMeta(w http.ResponseWriter, r *http.Request) {
	st, err := d.openExplorer(r.URL.Query().Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	rep, err := st.InspectImageMetadata(r.URL.Query().Get("path"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (d *Daemon) handleExplorerStripMeta(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root     string `json:"root"`
		RelPath  string `json:"relPath"`
		DestPath string `json:"destPath"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	st, err := d.openExplorer(req.Root)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	rep, err := st.StripImageMetadata(req.RelPath, req.DestPath)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (d *Daemon) handleExplorerDiff(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root  string `json:"root"`
		PathA string `json:"pathA"`
		PathB string `json:"pathB"`
		TextA string `json:"textA"`
		TextB string `json:"textB"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	a, b := req.TextA, req.TextB
	if req.Root != "" && req.PathA != "" && req.PathB != "" {
		st, err := d.openExplorer(req.Root)
		if err != nil {
			writeExplorerStatus(w, err)
			return
		}
		da, _, err := st.ReadBytes(req.PathA, 2<<20)
		if err != nil {
			writeExplorerStatus(w, err)
			return
		}
		db, _, err := st.ReadBytes(req.PathB, 2<<20)
		if err != nil {
			writeExplorerStatus(w, err)
			return
		}
		a, b = string(da), string(db)
	}
	writeJSON(w, http.StatusOK, map[string]any{"lines": explorer.DiffTexts(a, b)})
}

// ---- Salas compartidas (H3 y H4) + QR ----

func (d *Daemon) handleShareScan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root string `json:"root"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	rep, err := share.ScanBeforeShare(req.Root)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (d *Daemon) handleShareCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root          string `json:"root"`
		AllowDownload bool   `json:"allowDownload"`
		AllowEditLink bool   `json:"allowEditLink"`
		ForceFollow   bool   `json:"forceFollow"`
		Password      string `json:"password"`
		TTLMinutes    int    `json:"ttlMinutes"`
		AllowSecrets  bool   `json:"allowSecrets"`
		MaxUploadMB   int64  `json:"maxUploadMb"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	abs, err := filepath.Abs(strings.TrimSpace(req.Root))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	sum := sha256.Sum256([]byte(abs))
	metaDir := filepath.Join(d.stateDir, "explorer-meta", hex.EncodeToString(sum[:8]))
	ttl := time.Duration(req.TTLMinutes) * time.Minute
	res, err := d.shares.Create(share.CreateOptions{
		Root:           abs,
		MetaDir:        metaDir,
		AllowDownload:  req.AllowDownload,
		AllowEditLink:  req.AllowEditLink,
		ForceFollow:    req.ForceFollow,
		Password:       req.Password,
		TTL:            ttl,
		AllowSecrets:   req.AllowSecrets,
		MaxUploadBytes: req.MaxUploadMB << 20,
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	d.logs.add("", fmt.Sprintf("sala compartida abierta (%s) en 127.0.0.1:%d", res.Summary.ID, res.Summary.GuestPort))
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) handleShareList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rooms": d.shares.List()})
}

func (d *Daemon) handleSharePresenter(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		RoomID      string             `json:"roomId"`
		RelDir      string             `json:"relDir"`
		RelPath     string             `json:"relPath"`
		Position    string             `json:"position"`
		Pointer     *share.PointerMark `json:"pointer"`
		ForceFollow *bool              `json:"forceFollow"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	room, ok := d.shares.Get(req.RoomID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sala no encontrada"})
		return
	}
	ps, err := room.UpdatePresenter(req.RelDir, req.RelPath, req.Position, req.Pointer, req.ForceFollow)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"presenter": ps})
}

func (d *Daemon) handleShareKick(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		RoomID  string `json:"roomId"`
		GuestID string `json:"guestId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	room, ok := d.shares.Get(req.RoomID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sala no encontrada"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"kicked": room.KickGuest(req.GuestID)})
}

func (d *Daemon) handleShareClose(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		RoomID string `json:"roomId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	if err := d.shares.Close(req.RoomID); err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (d *Daemon) handleShareCloseAll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	n := d.shares.CloseAll()
	writeJSON(w, http.StatusOK, map[string]any{"closed": n})
}

func (d *Daemon) handleShareHistory(w http.ResponseWriter, r *http.Request) {
	room, ok := d.shares.Get(r.URL.Query().Get("roomId"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sala no encontrada"})
		return
	}
	hist, err := room.History(r.URL.Query().Get("path"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"history": hist})
}

func (d *Daemon) handleShareHistoryRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		RoomID    string `json:"roomId"`
		RelPath   string `json:"relPath"`
		VersionID string `json:"versionId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	room, ok := d.shares.Get(req.RoomID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sala no encontrada"})
		return
	}
	res, err := room.RestoreHistory(req.RelPath, req.VersionID)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) handleQR(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	text := strings.TrimSpace(r.URL.Query().Get("text"))
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format == "" {
		format = "svg"
	}
	qr, err := share.EncodeQR(text)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if format == "png" {
		data, err := qr.PNG(8)
		if err != nil {
			http.Error(w, "error generando PNG", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Content-Disposition", `attachment; filename="qr.png"`)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(qr.SVG(6)))
}
