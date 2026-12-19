package daemon

import (
	"context"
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
	"sync"
	"time"

	"click2site/internal/explorer"
	"click2site/internal/packs"
	"click2site/internal/share"
	"click2site/internal/tunnel"
)

type shareTunnel struct {
	mu        sync.Mutex
	roomID    string
	mode      string
	publicURL string
	lastErr   string
	cancel    context.CancelFunc
	done      chan struct{}
}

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
	mux.HandleFunc("/explorer/pdf/inspect", d.handleExplorerPDFInspect)
	mux.HandleFunc("/explorer/pdf/rotate", d.handleExplorerPDFRotate)
	mux.HandleFunc("/explorer/pdf/split", d.handleExplorerPDFSplit)
	mux.HandleFunc("/explorer/pdf/merge", d.handleExplorerPDFMerge)
	mux.HandleFunc("/explorer/audio/meta", d.handleExplorerAudioMeta)
	mux.HandleFunc("/explorer/ebook/epub", d.handleExplorerReadEPUB)
	mux.HandleFunc("/explorer/ebook/cbz", d.handleExplorerListCBZ)
	mux.HandleFunc("/explorer/ebook/cbz/page", d.handleExplorerCBZPage)
	mux.HandleFunc("/explorer/docs/odt", d.handleExplorerReadODT)
	mux.HandleFunc("/explorer/docs/odp", d.handleExplorerReadODP)
	mux.HandleFunc("/explorer/docs/rtf", d.handleExplorerReadRTF)
	mux.HandleFunc("/explorer/docs/legacy", d.handleExplorerReadLegacyDoc)
	mux.HandleFunc("/explorer/builder/list", d.handleExplorerBuilderList)
	mux.HandleFunc("/explorer/builder/save", d.handleExplorerBuilderSave)
	mux.HandleFunc("/explorer/builder/export-html", d.handleExplorerBuilderExportHTML)
	mux.HandleFunc("/explorer/packs", d.handleExplorerPacksList)
	mux.HandleFunc("/explorer/packs/file", d.handleExplorerPacksFile)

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
	mux.HandleFunc("/share/tunnel/start", d.handleShareTunnelStart)
	mux.HandleFunc("/share/tunnel/stop", d.handleShareTunnelStop)
	mux.HandleFunc("/share/tunnel/status", d.handleShareTunnelStatus)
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
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "code": "conflict"})
	case errors.Is(err, explorer.ErrUnsupportedPDF):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error(), "code": "unsupported_pdf"})
	case errors.Is(err, explorer.ErrFormulaProtected):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error(), "code": "formula_protected"})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "code": "bad_request"})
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
	if r.URL.Query().Get("thumb") == "1" && entry.Category == "image" {
		serveImageThumbnail(w, r, f, fi.Size())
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
	scanCtx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	rep, err := share.ScanBeforeShareContext(scanCtx, req.Root)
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
		InboxBaseDir:   filepath.Join(d.stateDir, "share-inbox"),
		YjsLogDir:      filepath.Join(d.stateDir, "share-yjs"),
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
	d.stopShareTunnel(req.RoomID)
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
	d.stopAllShareTunnels()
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

// ---- PDF (H5-05), Audio ID3 (H9-02), EPUB/CBZ (H9-05) y Constructor Modular (H10-04) ----

func (d *Daemon) handleExplorerPDFInspect(w http.ResponseWriter, r *http.Request) {
	st, err := d.openExplorer(r.URL.Query().Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	info, err := st.InspectPDF(r.URL.Query().Get("path"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (d *Daemon) handleExplorerPDFRotate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root     string `json:"root"`
		RelPath  string `json:"relPath"`
		DestPath string `json:"destPath"`
		Degrees  int    `json:"degrees"`
		Pages    []int  `json:"pages"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	st, err := d.openExplorer(req.Root)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	res, err := st.RotatePDF(req.RelPath, req.DestPath, req.Degrees, req.Pages)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) handleExplorerPDFSplit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root     string `json:"root"`
		RelPath  string `json:"relPath"`
		DestPath string `json:"destPath"`
		Pages    []int  `json:"pages"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	st, err := d.openExplorer(req.Root)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	res, err := st.SplitPDF(req.RelPath, req.Pages, req.DestPath)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) handleExplorerPDFMerge(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root     string   `json:"root"`
		Paths    []string `json:"paths"`
		DestPath string   `json:"destPath"`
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
	res, err := st.MergePDFs(req.Paths, req.DestPath)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) handleExplorerAudioMeta(w http.ResponseWriter, r *http.Request) {
	st, err := d.openExplorer(r.URL.Query().Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	meta, err := st.ReadAudioMeta(r.URL.Query().Get("path"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, meta)
}

func (d *Daemon) handleExplorerReadEPUB(w http.ResponseWriter, r *http.Request) {
	st, err := d.openExplorer(r.URL.Query().Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	book, err := st.ReadEPUB(r.URL.Query().Get("path"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, book)
}

func (d *Daemon) handleExplorerReadODT(w http.ResponseWriter, r *http.Request) {
	st, err := d.openExplorer(r.URL.Query().Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	doc, err := st.ReadODT(r.URL.Query().Get("path"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (d *Daemon) handleExplorerReadODP(w http.ResponseWriter, r *http.Request) {
	st, err := d.openExplorer(r.URL.Query().Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	pres, err := st.ReadODP(r.URL.Query().Get("path"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pres)
}

func (d *Daemon) handleExplorerReadRTF(w http.ResponseWriter, r *http.Request) {
	st, err := d.openExplorer(r.URL.Query().Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	doc, err := st.ReadRTF(r.URL.Query().Get("path"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (d *Daemon) handleExplorerReadLegacyDoc(w http.ResponseWriter, r *http.Request) {
	st, err := d.openExplorer(r.URL.Query().Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	doc, err := st.ReadLegacyOLE2(r.URL.Query().Get("path"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (d *Daemon) handleExplorerListCBZ(w http.ResponseWriter, r *http.Request) {
	st, err := d.openExplorer(r.URL.Query().Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	cb, err := st.ListComic(r.URL.Query().Get("path"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cb)
}

func (d *Daemon) handleExplorerCBZPage(w http.ResponseWriter, r *http.Request) {
	st, err := d.openExplorer(r.URL.Query().Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	pageIdx, _ := strconv.Atoi(r.URL.Query().Get("page"))
	data, mimeType, err := st.ReadComicPage(r.URL.Query().Get("path"), pageIdx)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}

func (d *Daemon) handleExplorerBuilderList(w http.ResponseWriter, r *http.Request) {
	st, err := d.openExplorer(r.URL.Query().Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	list, err := st.ListModularTemplates()
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": list})
}

func (d *Daemon) handleExplorerBuilderSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root          string                   `json:"root"`
		Template      explorer.ModularTemplate `json:"template"`
		ExportRelPath string                   `json:"exportRelPath"`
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
	tpl, exp, err := st.SaveModularTemplate(req.Template, req.ExportRelPath)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"template": tpl, "exportedPath": exp})
}

func (d *Daemon) handleExplorerBuilderExportHTML(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Root        string                   `json:"root"`
		Template    explorer.ModularTemplate `json:"template"`
		DestRelHTML string                   `json:"destRelHtml"`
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
	res, err := st.ExportModularPageHTML(req.Template, req.DestRelHTML)
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// ---- Túnel opcional por sala compartida (siempre exige confirm:true explícito) ----

func (d *Daemon) handleShareTunnelStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		RoomID  string `json:"roomId"`
		Mode    string `json:"mode"` // quick | pinggy | tunnl | ssh
		Confirm bool   `json:"confirm"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return
	}
	if !req.Confirm {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "se requiere confirmación humana explícita (confirm: true) antes de abrir un túnel a internet"})
		return
	}
	room, ok := d.shares.Get(req.RoomID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sala no encontrada"})
		return
	}
	mode := strings.TrimSpace(req.Mode)
	if mode == "" {
		mode = "quick"
	}
	switch mode {
	case "quick", "pinggy", "tunnl", "ssh":
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "modo inválido para túnel de sala (quick, pinggy, tunnl o ssh)"})
		return
	}

	buildShareTunnel := func(m string) (tunnel.Tunnel, error) {
		if d.opts.TunnelFactory != nil {
			return d.opts.TunnelFactory(m)
		}
		switch m {
		case "pinggy":
			return &tunnel.Pinggy{}, nil
		case "tunnl":
			return &tunnel.Tunnl{}, nil
		case "ssh":
			return &tunnel.SSH{}, nil
		default:
			return &tunnel.Quick{}, nil
		}
	}

	modes := []string{mode}
	if mode == "quick" && d.opts.TunnelFactory == nil {
		modes = []string{"quick", "pinggy", "tunnl", "ssh"}
	}

	// Validar que el modo principal pueda construirse antes de lanzar goroutines.
	firstTun, err := buildShareTunnel(modes[0])
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}

	d.stopShareTunnel(req.RoomID)
	sum := room.Summary()
	parentCtx := d.ctx
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	tCtx, tCancel := context.WithCancel(parentCtx)
	st := &shareTunnel{roomID: req.RoomID, mode: modes[0], cancel: tCancel, done: make(chan struct{})}
	readyCh := make(chan string, 1)

	d.mu.Lock()
	d.shareTunnels[req.RoomID] = st
	d.mu.Unlock()

	go func() {
		defer close(st.done)
		sent := false
		for i, m := range modes {
			if tCtx.Err() != nil {
				return
			}
			var tun tunnel.Tunnel
			var bErr error
			if i == 0 {
				tun = firstTun
			} else {
				tun, bErr = buildShareTunnel(m)
				if bErr != nil {
					st.mu.Lock()
					st.lastErr = bErr.Error()
					st.mu.Unlock()
					continue
				}
			}
			st.mu.Lock()
			st.mode = m
			st.mu.Unlock()

			events := make(chan tunnel.Event, 16)
			gotURL := false
			evDone := make(chan struct{})
			go func() {
				defer close(evDone)
				for ev := range events {
					if ev.URL != "" {
						gotURL = true
						st.mu.Lock()
						st.publicURL = ev.URL
						st.lastErr = ""
						st.mu.Unlock()
						if !sent {
							sent = true
							readyCh <- ev.URL
						}
					}
					if ev.Err != nil {
						st.mu.Lock()
						st.lastErr = ev.Err.Error()
						st.mu.Unlock()
					}
				}
			}()
			runErr := tun.Run(tCtx, sum.GuestPort, events)
			close(events)
			<-evDone
			if runErr != nil && tCtx.Err() == nil {
				st.mu.Lock()
				st.lastErr = runErr.Error()
				st.mu.Unlock()
			}
			if gotURL || tCtx.Err() != nil {
				return
			}
		}
	}()

	var pubURL string
	select {
	case pubURL = <-readyCh:
	case <-time.After(25 * time.Second):
	case <-r.Context().Done():
	}

	st.mu.Lock()
	if pubURL == "" {
		pubURL = st.publicURL
	}
	activeMode := st.mode
	lastErr := st.lastErr
	st.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"roomId":    req.RoomID,
		"mode":      activeMode,
		"guestPort": sum.GuestPort,
		"publicUrl": pubURL,
		"error":     lastErr,
	})
}

func (d *Daemon) handleShareTunnelStop(w http.ResponseWriter, r *http.Request) {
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
	d.stopShareTunnel(req.RoomID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (d *Daemon) handleShareTunnelStatus(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("roomId")
	d.mu.Lock()
	st, ok := d.shareTunnels[id]
	d.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"active": false})
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"active":    true,
		"roomId":    st.roomID,
		"mode":      st.mode,
		"publicUrl": st.publicURL,
		"error":     st.lastErr,
	})
}

func (d *Daemon) stopShareTunnel(roomID string) {
	d.mu.Lock()
	st, ok := d.shareTunnels[roomID]
	if ok {
		delete(d.shareTunnels, roomID)
	}
	d.mu.Unlock()
	if ok {
		st.cancel()
		select {
		case <-st.done:
		case <-time.After(2 * time.Second):
		}
	}
}

func (d *Daemon) stopAllShareTunnels() {
	d.mu.Lock()
	list := make([]*shareTunnel, 0, len(d.shareTunnels))
	for id, st := range d.shareTunnels {
		list = append(list, st)
		delete(d.shareTunnels, id)
	}
	d.mu.Unlock()
	for _, st := range list {
		st.cancel()
		select {
		case <-st.done:
		case <-time.After(2 * time.Second):
		}
	}
}

// handleExplorerPacksList informa el estado verificado en disco de los 4 paquetes
// opcionales PL-13 (pdf.js, SheetJS, Tesseract.js, ffmpeg.wasm) sin usar CDN (Paso 9).
func (d *Daemon) handleExplorerPacksList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"packs": packs.InspectInstalledPacks(d.stateDir),
	})
}

// handleExplorerPacksFile sirve únicamente un archivo perteneciente a un paquete
// opcional verificado criptográficamente por SHA-256 en <stateDir>/packs/ (Paso 9).
func (d *Daemon) handleExplorerPacksFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	packID := r.URL.Query().Get("id")
	relFile := r.URL.Query().Get("path")
	abs, err := packs.ResolveVerifiedPackFile(d.stateDir, packID, relFile)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": err.Error(), "code": "pack_unverified"})
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	switch strings.ToLower(filepath.Ext(abs)) {
	case ".js", ".mjs":
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	case ".wasm":
		w.Header().Set("Content-Type", "application/wasm")
	}
	http.ServeFile(w, r, abs)
}
