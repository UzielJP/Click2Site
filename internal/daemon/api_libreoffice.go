package daemon

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"

	"click2site/internal/explorer"
)

// registerLibreOfficeRoutes monta los endpoints del puente local LibreOffice en PC
// (protegidos por d.auth: Host/Origin loopback + token constante).
func (d *Daemon) registerLibreOfficeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/explorer/docs/office-capabilities", d.handleExplorerOfficeCapabilities)
	mux.HandleFunc("/explorer/docs/office-pdf", d.handleExplorerOfficePDF)
}

func (d *Daemon) handleExplorerOfficeCapabilities(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	caps := explorer.DetectLibreOffice()
	writeJSON(w, http.StatusOK, caps)
}

func (d *Daemon) handleExplorerOfficePDF(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	st, err := d.openExplorer(r.URL.Query().Get("root"))
	if err != nil {
		writeExplorerStatus(w, err)
		return
	}
	cacheDir := filepath.Join(d.stateDir, "explorer-meta", "office-cache")
	pdfPath, cached, err := st.ConvertOfficeToPDF(r.Context(), r.URL.Query().Get("path"), cacheDir)
	if err != nil {
		switch {
		case errors.Is(err, explorer.ErrLibreOfficeUnavailable):
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{
				"error":     err.Error(),
				"code":      "libreoffice_unavailable",
				"available": false,
			})
		case errors.Is(err, explorer.ErrLibreOfficeUnsupported):
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": err.Error(),
				"code":  "unsupported_format",
			})
		case errors.Is(err, explorer.ErrOutsideRoot), errors.Is(err, explorer.ErrNotFound):
			writeExplorerStatus(w, err)
		default:
			writeJSON(w, http.StatusBadGateway, map[string]any{
				"error": err.Error(),
				"code":  "conversion_failed",
			})
		}
		return
	}

	f, err := os.Open(pdfPath)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "PDF temporal no disponible", "code": "cache_miss"})
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "error leyendo PDF convertido"})
		return
	}

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	if cached {
		w.Header().Set("X-Suiso-Office-Cache", "hit")
	} else {
		w.Header().Set("X-Suiso-Office-Cache", "miss")
	}
	http.ServeContent(w, r, "preview.pdf", fi.ModTime(), f)
}
