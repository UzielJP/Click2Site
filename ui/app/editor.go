package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// EditorCustomConfig representa site/custom.json (Editor Visual Nivel 1).
type EditorCustomConfig struct {
	Version   int                 `json:"version"`
	Texts     EditorTextsConfig   `json:"texts"`
	Style     EditorStyleConfig   `json:"style"`
	Images    EditorImagesConfig  `json:"images"`
	Sections  []EditorSectionItem `json:"sections"`
	Blocks    []EditorCustomBlock `json:"blocks"`
	CustomCSS string              `json:"customCSS,omitempty"`
}

type EditorTextsConfig struct {
	Title       string `json:"title"`
	Subtitle    string `json:"subtitle"`
	ButtonText  string `json:"buttonText"`
	TitleBold   *bool  `json:"titleBold,omitempty"`
	TitleItalic bool   `json:"titleItalic,omitempty"`
	TitleScale  int    `json:"titleScale,omitempty"`
}

type EditorStyleConfig struct {
	Theme       string `json:"theme"`                 // cielo, menta, atardecer, uva, grafito, noche
	Font        string `json:"font"`                  // redonda, clasica, moderna
	Radius      int    `json:"radius"`                // 0..20
	Buttons     string `json:"buttons"`               // brillantes, planos
	CustomColor string `json:"customColor,omitempty"` // #rrggbb opcional
}

type EditorImagesConfig struct {
	Cover      string `json:"cover,omitempty"`
	CoverAlt   string `json:"coverAlt,omitempty"`
	Background string `json:"background,omitempty"`
}

type EditorSectionItem struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Visible bool   `json:"visible"`
	Locked  bool   `json:"locked,omitempty"`
}

type EditorBlockLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

type EditorCustomBlock struct {
	ID          string            `json:"id"`
	Type        string            `json:"type"` // text, photo, button, links, divider
	Title       string            `json:"title,omitempty"`
	Body        string            `json:"body,omitempty"`
	Image       string            `json:"image,omitempty"`
	ImageAlt    string            `json:"imageAlt,omitempty"`
	ButtonLabel string            `json:"buttonLabel,omitempty"`
	ButtonURL   string            `json:"buttonUrl,omitempty"`
	Links       []EditorBlockLink `json:"links,omitempty"`
	Visible     bool              `json:"visible"`
}

type editorSession struct {
	ID        string
	Folder    string
	SiteDir   string
	SiteName  string
	CreatedAt time.Time
}

type editorImageItem struct {
	Path       string `json:"path"`
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	Source     string `json:"source"` // site, custom, folder
	PreviewURL string `json:"previewUrl,omitempty"`
}

type editorHistoryEntry struct {
	ID        string             `json:"id"`
	Timestamp string             `json:"timestamp"`
	Summary   string             `json:"summary"`
	Config    EditorCustomConfig `json:"config"`
}

type editorHistoryMeta struct {
	ID        string `json:"id"`
	Timestamp string `json:"timestamp"`
	Summary   string `json:"summary"`
}

type editorMediaIssue struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	Role      string `json:"role"` // cover, background, asset
	CanShrink bool   `json:"canShrink"`
}

const (
	maxEditorUploadBytes = 15 << 20 // 15 MiB
	maxHistorySnapshots  = 25
	heavyImageThreshold  = 800 * 1024 // 800 KB para aviso "puede tardar en cargar"
)

var safeFilenameRe = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func defaultSectionsForTemplate(tmpl string) []EditorSectionItem {
	mainLabel := "Contenido principal"
	actionLabel := "Botón principal"
	switch tmpl {
	case "audio-player":
		mainLabel = "Lista de pistas"
		actionLabel = "Botón descargar"
	case "photo-wall":
		mainLabel = "Galería de fotos"
		actionLabel = "Botón descargar"
	case "file-gallery":
		mainLabel = "Archivos y vista previa"
		actionLabel = "Botón descargar"
	case "docs":
		mainLabel = "Documentación"
		actionLabel = "Acciones rápidas"
	case "changelog":
		mainLabel = "Entradas y artículos"
		actionLabel = "Filtros y etiquetas"
	case "link-hub":
		mainLabel = "Lista de enlaces"
		actionLabel = "Guardar contacto"
	case "data-explorer":
		mainLabel = "Tabla y gráficos"
		actionLabel = "Exportar datos"
	case "kanban":
		mainLabel = "Columnas de tareas"
		actionLabel = "Acciones del tablero"
	case "wasm-games", "retro-emulator":
		mainLabel = "Catálogo de juegos"
		actionLabel = "Botón jugar"
	}
	return []EditorSectionItem{
		{ID: "header", Label: "Encabezado", Visible: true, Locked: true},
		{ID: "cover", Label: "Portada", Visible: true},
		{ID: "main", Label: mainLabel, Visible: true},
		{ID: "action", Label: actionLabel, Visible: true},
		{ID: "footer", Label: "Pie de página", Visible: true},
	}
}

func defaultCustomConfig(tmpl, title, subtitle string) EditorCustomConfig {
	btnText := ""
	switch tmpl {
	case "audio-player":
		btnText = "Descargar álbum"
	case "file-gallery":
		btnText = "Descargar"
	case "landing":
		btnText = "Empezar"
	}
	return EditorCustomConfig{
		Version: 1,
		Texts: EditorTextsConfig{
			Title:      title,
			Subtitle:   subtitle,
			ButtonText: btnText,
			TitleScale: 100,
		},
		Style: EditorStyleConfig{
			Theme:   "cielo",
			Font:    "redonda",
			Radius:  12,
			Buttons: "brillantes",
		},
		Images:   EditorImagesConfig{},
		Sections: defaultSectionsForTemplate(tmpl),
		Blocks:   []EditorCustomBlock{},
	}
}

func normalizeCustomConfig(cfg EditorCustomConfig, tmpl, fallbackTitle, fallbackSub string) EditorCustomConfig {
	def := defaultCustomConfig(tmpl, fallbackTitle, fallbackSub)
	if cfg.Version <= 0 {
		cfg.Version = 1
	}
	if cfg.Style.Theme == "" {
		cfg.Style.Theme = def.Style.Theme
	}
	if cfg.Style.Font == "" {
		cfg.Style.Font = def.Style.Font
	}
	if cfg.Style.Radius < 0 || cfg.Style.Radius > 24 {
		cfg.Style.Radius = def.Style.Radius
	}
	if cfg.Style.Buttons != "planos" {
		cfg.Style.Buttons = "brillantes"
	}
	if cfg.Texts.TitleScale < 70 || cfg.Texts.TitleScale > 160 {
		cfg.Texts.TitleScale = 100
	}
	if len(cfg.Sections) == 0 {
		cfg.Sections = def.Sections
	} else {
		// Asegurar que "header" permanezca siempre visible y bloqueado.
		for i := range cfg.Sections {
			if cfg.Sections[i].ID == "header" {
				cfg.Sections[i].Visible = true
				cfg.Sections[i].Locked = true
			}
		}
	}
	if cfg.Blocks == nil {
		cfg.Blocks = []EditorCustomBlock{}
	}
	return cfg
}

func (s *Server) getEditorSession(id string) (editorSession, bool) {
	s.editorMu.Lock()
	defer s.editorMu.Unlock()
	if s.editorSessions == nil {
		return editorSession{}, false
	}
	sess, ok := s.editorSessions[id]
	return sess, ok
}

func (s *Server) createEditorSession(folder, siteDir, siteName string) editorSession {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	id := hex.EncodeToString(buf)
	sess := editorSession{
		ID:        id,
		Folder:    folder,
		SiteDir:   siteDir,
		SiteName:  siteName,
		CreatedAt: time.Now(),
	}
	s.editorMu.Lock()
	if s.editorSessions == nil {
		s.editorSessions = make(map[string]editorSession)
	}
	// Podar sesiones viejas si se acumulan más de 16.
	if len(s.editorSessions) >= 16 {
		var oldestID string
		var oldestTime time.Time
		for k, v := range s.editorSessions {
			if oldestID == "" || v.CreatedAt.Before(oldestTime) {
				oldestID = k
				oldestTime = v.CreatedAt
			}
		}
		if oldestID != "" {
			delete(s.editorSessions, oldestID)
		}
	}
	s.editorSessions[id] = sess
	s.editorMu.Unlock()
	return sess
}

// handleEditorPreview sirve site/ en vivo para el iframe del Editor Visual en 127.0.0.1.
func (s *Server) handleEditorPreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	trimmed := strings.TrimPrefix(r.URL.Path, "/editor-preview/")
	parts := strings.SplitN(trimmed, "/", 2)
	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	sessID := parts[0]
	sess, ok := s.getEditorSession(sessID)
	if !ok {
		http.NotFound(w, r)
		return
	}
	// Redirigir /editor-preview/<id> -> /editor-preview/<id>/ preservando query string (?editor=1).
	if len(parts) == 1 {
		target := "/editor-preview/" + sessID + "/"
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, target, http.StatusTemporaryRedirect)
		return
	}
	rel := parts[1]
	if rel == "" {
		rel = "index.html"
	}
	cleanRel := filepath.Clean(filepath.FromSlash(rel))
	if strings.HasPrefix(cleanRel, "..") || filepath.IsAbs(cleanRel) {
		http.Error(w, "ruta no permitida", http.StatusForbidden)
		return
	}
	// Bloquear dotfiles (.env, .prompt2site.json, .git, etc.).
	for _, seg := range strings.Split(filepath.ToSlash(cleanRel), "/") {
		if strings.HasPrefix(seg, ".") {
			http.NotFound(w, r)
			return
		}
	}

	absSite, err := filepath.Abs(sess.SiteDir)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	target := filepath.Join(absSite, cleanRel)
	relCheck, err := filepath.Rel(absSite, target)
	if err != nil || strings.HasPrefix(relCheck, "..") {
		http.Error(w, "ruta no permitida", http.StatusForbidden)
		return
	}
	fi, err := os.Lstat(target)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		http.NotFound(w, r)
		return
	}
	if fi.IsDir() {
		target = filepath.Join(target, "index.html")
		if _, err := os.Stat(target); err != nil {
			http.NotFound(w, r)
			return
		}
	}

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, target)
}

func (s *Server) editorHistoryDir(siteDir string) (string, error) {
	base, err := s.Client.StateDirPath()
	if err != nil || strings.TrimSpace(base) == "" {
		base = filepath.Join(os.TempDir(), "click2site-editor")
	}
	absSite, err := filepath.Abs(siteDir)
	if err != nil {
		absSite = siteDir
	}
	sum := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(absSite))))
	dir := filepath.Join(base, "editor-history", hex.EncodeToString(sum[:12]))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

func (s *Server) listEditorHistory(siteDir string) []editorHistoryMeta {
	dir, err := s.editorHistoryDir(siteDir)
	if err != nil {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []editorHistoryMeta
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var snap editorHistoryEntry
		if json.Unmarshal(raw, &snap) == nil && snap.ID != "" {
			out = append(out, editorHistoryMeta{
				ID:        snap.ID,
				Timestamp: snap.Timestamp,
				Summary:   snap.Summary,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Timestamp > out[j].Timestamp
	})
	return out
}

func (s *Server) saveEditorHistorySnapshot(siteDir, summary string, cfg EditorCustomConfig) ([]editorHistoryMeta, error) {
	dir, err := s.editorHistoryDir(siteDir)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if strings.TrimSpace(summary) == "" {
		summary = "Cambios guardados"
	}
	id := "v-" + now.Format("20060102-150405.000000")
	snap := editorHistoryEntry{
		ID:        id,
		Timestamp: now.Format(time.RFC3339),
		Summary:   summary,
		Config:    cfg,
	}
	raw, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, id+".json"), raw, 0o600); err != nil {
		return nil, err
	}

	// Mantener como máximo maxHistorySnapshots versiones.
	all := s.listEditorHistory(siteDir)
	if len(all) > maxHistorySnapshots {
		for _, old := range all[maxHistorySnapshots:] {
			_ = os.Remove(filepath.Join(dir, old.ID+".json"))
		}
		all = all[:maxHistorySnapshots]
	}
	return all, nil
}

func isImageExt(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif":
		return true
	}
	return false
}

func scanEditorImages(folder, siteDir, previewBase string) []editorImageItem {
	seen := make(map[string]bool)
	var out []editorImageItem

	addFrom := func(root, relPrefix, source string) {
		if fi, err := os.Stat(root); err != nil || !fi.IsDir() {
			return
		}
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" {
					return filepath.SkipDir
				}
				return nil
			}
			if !isImageExt(d.Name()) {
				return nil
			}
			rel, rErr := filepath.Rel(root, p)
			if rErr != nil {
				return nil
			}
			relSlash := filepath.ToSlash(rel)
			fullRel := relPrefix + relSlash
			if seen[fullRel] {
				return nil
			}
			seen[fullRel] = true
			info, _ := d.Info()
			var sz int64
			if info != nil {
				sz = info.Size()
			}
			item := editorImageItem{
				Path:   fullRel,
				Name:   filepath.Base(relSlash),
				Size:   sz,
				Source: source,
			}
			if source == "site" || source == "custom" {
				item.PreviewURL = previewBase + fullRel
			}
			out = append(out, item)
			if len(out) >= 60 {
				return fs.SkipAll
			}
			return nil
		})
	}

	addFrom(filepath.Join(siteDir, "custom-assets"), "custom-assets/", "custom")
	addFrom(filepath.Join(siteDir, "assets"), "assets/", "site")
	if len(out) < 30 && folder != "" {
		// También listar fotos sueltas en la carpeta fuente (se copian a custom-assets al elegirlas).
		entries, err := os.ReadDir(folder)
		if err == nil {
			for _, e := range entries {
				if e.IsDir() || !isImageExt(e.Name()) {
					continue
				}
				assetKey := "assets/" + e.Name()
				if seen[assetKey] {
					continue
				}
				info, _ := e.Info()
				var sz int64
				if info != nil {
					sz = info.Size()
				}
				out = append(out, editorImageItem{
					Path:   "folder:" + e.Name(),
					Name:   e.Name(),
					Size:   sz,
					Source: "folder",
				})
			}
		}
	}
	return out
}

func computeMediaAudit(siteDir string, cfg EditorCustomConfig, images []editorImageItem) []editorMediaIssue {
	var issues []editorMediaIssue
	checkPath := func(rel, role string) {
		if rel == "" || strings.HasPrefix(rel, "preset:") || strings.HasPrefix(rel, "http://") || strings.HasPrefix(rel, "https://") {
			return
		}
		target, err := safeJoinInside(siteDir, rel)
		if err != nil {
			return
		}
		fi, err := os.Stat(target)
		if err != nil || fi.IsDir() {
			return
		}
		if fi.Size() >= heavyImageThreshold {
			issues = append(issues, editorMediaIssue{
				Path:      filepath.ToSlash(rel),
				Name:      filepath.Base(rel),
				Size:      fi.Size(),
				Role:      role,
				CanShrink: isCompressibleImage(rel),
			})
		}
	}
	checkPath(cfg.Images.Cover, "cover")
	checkPath(cfg.Images.Background, "background")
	if len(issues) == 0 {
		for _, im := range images {
			if im.Source == "folder" || im.Size < heavyImageThreshold {
				continue
			}
			issues = append(issues, editorMediaIssue{
				Path:      im.Path,
				Name:      im.Name,
				Size:      im.Size,
				Role:      "asset",
				CanShrink: isCompressibleImage(im.Path),
			})
			if len(issues) >= 3 {
				break
			}
		}
	}
	return issues
}

func isCompressibleImage(rel string) bool {
	ext := strings.ToLower(filepath.Ext(rel))
	return ext == ".jpg" || ext == ".jpeg" || ext == ".png" || ext == ".gif"
}

func safeJoinInside(root, rel string) (string, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	clean := filepath.Clean(filepath.FromSlash(strings.TrimSpace(rel)))
	if clean == "." || clean == "" || strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		return "", fmt.Errorf("ruta inválida")
	}
	target := filepath.Join(absRoot, clean)
	r, err := filepath.Rel(absRoot, target)
	if err != nil || strings.HasPrefix(r, "..") {
		return "", fmt.Errorf("ruta fuera del directorio permitido")
	}
	return target, nil
}

func (s *Server) findLiveSiteByFolder(ctx context.Context, folder, hintName string) (name string, running bool, publicURL string) {
	absTarget, _ := filepath.Abs(folder)
	var st struct {
		Sites []struct {
			Name      string `json:"name"`
			Folder    string `json:"folder"`
			Status    string `json:"status"`
			PublicURL string `json:"publicUrl"`
		} `json:"sites"`
	}
	if _, err := s.Client.CallDaemon(ctx, http.MethodGet, "/status", nil, &st); err != nil {
		return hintName, false, ""
	}
	for _, it := range st.Sites {
		if hintName != "" && it.Name == hintName {
			return it.Name, it.Status == "running", it.PublicURL
		}
		if it.Folder != "" {
			if absF, err := filepath.Abs(it.Folder); err == nil && strings.EqualFold(filepath.Clean(absF), filepath.Clean(absTarget)) {
				return it.Name, it.Status == "running", it.PublicURL
			}
		}
	}
	return hintName, false, ""
}

func (s *Server) handleEditorLoad(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Folder      string `json:"folder"`
		SiteName    string `json:"siteName"`
		Template    string `json:"template"`
		Title       string `json:"title"`
		Description string `json:"description"`
		Theme       string `json:"theme"`
		MaxFileSize string `json:"maxFileSize"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "solicitud inválida"})
		return
	}
	folder := cleanUserPath(req.Folder)
	if folder == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "indicá una carpeta válida para editar"})
		return
	}
	fi, err := os.Stat(folder)
	if err != nil || !fi.IsDir() {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "la carpeta seleccionada no existe"})
		return
	}
	siteDir := filepath.Join(folder, "site")
	if _, err := os.Stat(filepath.Join(siteDir, "index.html")); err != nil {
		// Generar site/ automáticamente si aún no existía.
		args := []string{"scaffold", folder}
		if req.Template != "" {
			args = append(args, "--template", req.Template)
		}
		if req.Title != "" {
			args = append(args, "--title", req.Title)
		}
		if req.Description != "" {
			args = append(args, "--description", req.Description)
		}
		if req.Theme != "" {
			args = append(args, "--theme", req.Theme)
		}
		ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
		out, code, runErr := s.Client.RunCLI(ctx, args...)
		cancel()
		if runErr != nil || code != 0 {
			msg := "no se pudo preparar el sitio para editar"
			if runErr != nil {
				msg = runErr.Error()
			} else if len(out) > 0 {
				var e struct {
					Error any `json:"error"`
				}
				if json.Unmarshal(out, &e) == nil && e.Error != nil {
					msg = fmt.Sprintf("%v", e.Error)
				}
			}
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": msg})
			return
		}
	}

	// Leer content.json si existe.
	var contentMeta struct {
		Template    string `json:"template"`
		Title       string `json:"title"`
		Description string `json:"description"`
		Theme       string `json:"theme"`
		Items       []struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Entry string `json:"entry"`
			Thumb string `json:"thumb"`
			Type  string `json:"type"`
		} `json:"items"`
	}
	if raw, err := os.ReadFile(filepath.Join(siteDir, "content.json")); err == nil {
		_ = json.Unmarshal(raw, &contentMeta)
	}
	if contentMeta.Title == "" {
		contentMeta.Title = filepath.Base(folder)
	}
	if contentMeta.Template == "" {
		contentMeta.Template = req.Template
		if contentMeta.Template == "" {
			contentMeta.Template = "static"
		}
	}

	// Leer custom.json si existe, o armar defaults limpios.
	cfg := defaultCustomConfig(contentMeta.Template, contentMeta.Title, contentMeta.Description)
	if raw, err := os.ReadFile(filepath.Join(siteDir, "custom.json")); err == nil {
		var loaded EditorCustomConfig
		if json.Unmarshal(raw, &loaded) == nil {
			cfg = normalizeCustomConfig(loaded, contentMeta.Template, contentMeta.Title, contentMeta.Description)
		}
	}
	if cfg.Texts.Title == "" {
		cfg.Texts.Title = contentMeta.Title
	}
	if cfg.Texts.Subtitle == "" && contentMeta.Description != "" {
		cfg.Texts.Subtitle = contentMeta.Description
	}
	if cfg.CustomCSS == "" {
		if cssRaw, err := os.ReadFile(filepath.Join(siteDir, "custom.css")); err == nil {
			cfg.CustomCSS = string(cssRaw)
		}
	}

	// Comprobar si utils.js del sitio soporta vista previa en vivo.
	supportsLive := false
	if uRaw, err := os.ReadFile(filepath.Join(siteDir, "utils.js")); err == nil {
		supportsLive = bytes.Contains(uRaw, []byte("applyCustomizations"))
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	siteName, isRunning, publicURL := s.findLiveSiteByFolder(ctx, folder, req.SiteName)
	cancel()

	sess := s.createEditorSession(folder, siteDir, siteName)
	previewBase := "/editor-preview/" + sess.ID + "/"
	images := scanEditorImages(folder, siteDir, previewBase)
	history := s.listEditorHistory(siteDir)
	if len(history) == 0 {
		// Guardar "Versión original" inicial para poder volver atrás siempre.
		if h, err := s.saveEditorHistorySnapshot(siteDir, "Versión original", cfg); err == nil {
			history = h
		}
	}
	audit := computeMediaAudit(siteDir, cfg, images)

	writeJSON(w, http.StatusOK, map[string]any{
		"sessionId":    sess.ID,
		"previewUrl":   previewBase + "?editor=1",
		"previewClean": previewBase,
		"folder":       folder,
		"siteDir":      siteDir,
		"siteName":     siteName,
		"isRunning":    isRunning,
		"publicUrl":    publicURL,
		"template":     contentMeta.Template,
		"itemCount":    len(contentMeta.Items),
		"supportsLive": supportsLive,
		"custom":       cfg,
		"images":       images,
		"history":      history,
		"mediaIssues":  audit,
	})
}

func (s *Server) handleEditorUploadImage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		SessionID  string `json:"sessionId"`
		Filename   string `json:"filename"`
		DataBase64 string `json:"dataBase64"`
		FolderFile string `json:"folderFile"` // opcional: copiar imagen desde la carpeta origen a custom-assets/
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxEditorUploadBytes*4/3+65536)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "no se pudo leer la imagen enviada"})
		return
	}
	sess, ok := s.getEditorSession(req.SessionID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sesión de edición expirada; volvé a abrir el editor"})
		return
	}

	var data []byte
	var rawName string

	if strings.TrimSpace(req.FolderFile) != "" {
		cleanName := filepath.Base(strings.TrimPrefix(req.FolderFile, "folder:"))
		src, err := safeJoinInside(sess.Folder, cleanName)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "archivo de carpeta inválido"})
			return
		}
		info, err := os.Stat(src)
		if err != nil || info.IsDir() || info.Size() > maxEditorUploadBytes {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "la imagen supera el tamaño máximo (15 MB) o no existe"})
			return
		}
		data, err = os.ReadFile(src)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		rawName = cleanName
	} else {
		b64 := strings.TrimSpace(req.DataBase64)
		if idx := strings.Index(b64, ","); idx >= 0 && strings.HasPrefix(b64[:idx], "data:") {
			b64 = b64[idx+1:]
		}
		var err error
		data, err = base64.StdEncoding.DecodeString(b64)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "formato base64 inválido"})
			return
		}
		if len(data) == 0 || len(data) > maxEditorUploadBytes {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "la imagen debe pesar menos de 15 MB"})
			return
		}
		rawName = req.Filename
	}

	mime := http.DetectContentType(data)
	ext := ""
	switch mime {
	case "image/jpeg":
		ext = ".jpg"
	case "image/png":
		ext = ".png"
	case "image/gif":
		ext = ".gif"
	case "image/webp":
		ext = ".webp"
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "solo se aceptan imágenes JPG, PNG, WebP o GIF"})
		return
	}

	base := strings.TrimSuffix(filepath.Base(rawName), filepath.Ext(rawName))
	base = strings.Trim(safeFilenameRe.ReplaceAllString(strings.ToLower(base), "-"), "-.")
	if base == "" {
		base = "imagen"
	}
	if len(base) > 40 {
		base = base[:40]
	}

	customDir := filepath.Join(sess.SiteDir, "custom-assets")
	if err := os.MkdirAll(customDir, 0o755); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	finalName := base + ext
	dst := filepath.Join(customDir, finalName)
	if _, err := os.Stat(dst); err == nil {
		finalName = fmt.Sprintf("%s-%s%s", base, time.Now().Format("150405"), ext)
		dst = filepath.Join(customDir, finalName)
	}
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}

	relPath := "custom-assets/" + finalName
	previewBase := "/editor-preview/" + sess.ID + "/"
	writeJSON(w, http.StatusOK, map[string]any{
		"image": editorImageItem{
			Path:       relPath,
			Name:       finalName,
			Size:       int64(len(data)),
			Source:     "custom",
			PreviewURL: previewBase + relPath,
		},
	})
}

// resizeImageBilinear reduce proporcionalmente una imagen en Go puro (sin dependencias externas).
func resizeImageBilinear(src image.Image, maxDim int) image.Image {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 || (sw <= maxDim && sh <= maxDim) {
		return src
	}
	var dw, dh int
	if sw >= sh {
		dw = maxDim
		dh = max(1, int(float64(sh)*float64(maxDim)/float64(sw)))
	} else {
		dh = maxDim
		dw = max(1, int(float64(sw)*float64(maxDim)/float64(sh)))
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	xRatio := float64(sw) / float64(dw)
	yRatio := float64(sh) / float64(dh)
	for y := 0; y < dh; y++ {
		sy := float64(y) * yRatio
		y0 := int(sy)
		y1 := min(y0+1, sh-1)
		fy := sy - float64(y0)
		for x := 0; x < dw; x++ {
			sx := float64(x) * xRatio
			x0 := int(sx)
			x1 := min(x0+1, sw-1)
			fx := sx - float64(x0)

			r00, g00, b00, _ := src.At(b.Min.X+x0, b.Min.Y+y0).RGBA()
			r10, g10, b10, _ := src.At(b.Min.X+x1, b.Min.Y+y0).RGBA()
			r01, g01, b01, _ := src.At(b.Min.X+x0, b.Min.Y+y1).RGBA()
			r11, g11, b11, _ := src.At(b.Min.X+x1, b.Min.Y+y1).RGBA()

			interp := func(c00, c10, c01, c11 uint32) uint8 {
				top := float64(c00)*(1-fx) + float64(c10)*fx
				bot := float64(c01)*(1-fx) + float64(c11)*fx
				val := (top*(1-fy) + bot*fy) / 257.0
				if val < 0 {
					return 0
				}
				if val > 255 {
					return 255
				}
				return uint8(val)
			}
			dst.SetRGBA(x, y, color.RGBA{
				R: interp(r00, r10, r01, r11),
				G: interp(g00, g10, g01, g11),
				B: interp(b00, b10, b01, b11),
				A: 255,
			})
		}
	}
	return dst
}

// handleEditorCompressImage achica una imagen pesada en site/ creando una copia
// optimizada en site/custom-assets/ sin tocar nunca el archivo original del usuario.
func (s *Server) handleEditorCompressImage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		SessionID string `json:"sessionId"`
		ImagePath string `json:"imagePath"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "solicitud inválida"})
		return
	}
	sess, ok := s.getEditorSession(req.SessionID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sesión expirada"})
		return
	}
	srcPath, err := safeJoinInside(sess.SiteDir, req.ImagePath)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "ruta de imagen inválida"})
		return
	}
	fi, err := os.Stat(srcPath)
	if err != nil || fi.IsDir() {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "no se encontró la imagen"})
		return
	}
	f, err := os.Open(srcPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	img, _, decErr := image.Decode(f)
	_ = f.Close()
	if decErr != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "no se pudo optimizar este formato de imagen (usá JPG o PNG)"})
		return
	}

	resized := resizeImageBilinear(img, 1280)
	var bestBytes []byte
	var bestExt = ".jpg"

	tryJPEG := func(im image.Image, q int) {
		var b bytes.Buffer
		if jpeg.Encode(&b, im, &jpeg.Options{Quality: q}) == nil {
			if len(bestBytes) == 0 || b.Len() < len(bestBytes) {
				bestBytes = b.Bytes()
				bestExt = ".jpg"
			}
		}
	}
	tryJPEG(resized, 76)
	if int64(len(bestBytes)) >= fi.Size() {
		smaller := resizeImageBilinear(img, 960)
		tryJPEG(smaller, 70)
	}
	if len(bestBytes) == 0 {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "no se pudo recomprimir la imagen"})
		return
	}

	customDir := filepath.Join(sess.SiteDir, "custom-assets")
	if err := os.MkdirAll(customDir, 0o755); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	stem := strings.TrimSuffix(filepath.Base(srcPath), filepath.Ext(srcPath))
	stem = strings.TrimSuffix(stem, "-opt")
	stem = strings.Trim(safeFilenameRe.ReplaceAllString(strings.ToLower(stem), "-"), "-.")
	if stem == "" {
		stem = "portada"
	}
	newName := stem + "-opt" + bestExt
	dstPath := filepath.Join(customDir, newName)
	if err := os.WriteFile(dstPath, bestBytes, 0o644); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}

	newRel := "custom-assets/" + newName
	previewBase := "/editor-preview/" + sess.ID + "/"
	writeJSON(w, http.StatusOK, map[string]any{
		"oldPath":    filepath.ToSlash(req.ImagePath),
		"newPath":    newRel,
		"name":       newName,
		"oldSize":    fi.Size(),
		"newSize":    int64(len(bestBytes)),
		"savedBytes": max(int64(0), fi.Size()-int64(len(bestBytes))),
		"previewUrl": previewBase + newRel,
	})
}

func writeCustomFiles(siteDir string, cfg EditorCustomConfig) error {
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if err := os.WriteFile(filepath.Join(siteDir, "custom.json"), raw, 0o644); err != nil {
		return err
	}
	cssPath := filepath.Join(siteDir, "custom.css")
	if strings.TrimSpace(cfg.CustomCSS) != "" {
		if err := os.WriteFile(cssPath, []byte(cfg.CustomCSS), 0o644); err != nil {
			return err
		}
	} else {
		_ = os.Remove(cssPath)
	}

	// Sincronizar título y descripción en content.json si existe (preservando items y metadatos).
	contentPath := filepath.Join(siteDir, "content.json")
	if cRaw, err := os.ReadFile(contentPath); err == nil {
		var doc map[string]any
		if json.Unmarshal(cRaw, &doc) == nil && doc != nil {
			changed := false
			if strings.TrimSpace(cfg.Texts.Title) != "" {
				doc["title"] = cfg.Texts.Title
				changed = true
			}
			if cfg.Texts.Subtitle != "" {
				doc["description"] = cfg.Texts.Subtitle
				changed = true
			}
			if cfg.Style.Theme == "noche" {
				doc["theme"] = "dark"
				changed = true
			} else if cfg.Style.Theme != "" {
				doc["theme"] = "light"
				changed = true
			}
			if changed {
				if out, mErr := json.MarshalIndent(doc, "", "  "); mErr == nil {
					out = append(out, '\n')
					_ = os.WriteFile(contentPath, out, 0o644)
				}
			}
		}
	}
	return nil
}

func (s *Server) maybeHotUpdateLiveSite(ctx context.Context, sess editorSession) (hotUpdated bool, publicURL string, warn string) {
	siteName, isRunning, pub := s.findLiveSiteByFolder(ctx, sess.Folder, sess.SiteName)
	if siteName == "" || !isRunning {
		return false, pub, ""
	}
	var resp map[string]any
	_, err := s.Client.CallDaemon(ctx, http.MethodPost, "/update", map[string]any{
		"name": siteName,
	}, &resp)
	if err != nil {
		return false, pub, "Cambios guardados en site/, pero no pudimos refrescar el sitio en línea automáticamente: " + err.Error()
	}
	if u, ok := resp["publicUrl"].(string); ok && u != "" {
		pub = u
	}
	hu, _ := resp["hotUpdated"].(bool)
	return hu, pub, ""
}

func (s *Server) handleEditorSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		SessionID string             `json:"sessionId"`
		Custom    EditorCustomConfig `json:"custom"`
		Summary   string             `json:"summary"`
		HotUpdate bool               `json:"hotUpdate"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "datos de personalización inválidos"})
		return
	}
	sess, ok := s.getEditorSession(req.SessionID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sesión de edición expirada"})
		return
	}
	cfg := normalizeCustomConfig(req.Custom, "", req.Custom.Texts.Title, req.Custom.Texts.Subtitle)
	if err := writeCustomFiles(sess.SiteDir, cfg); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "no se pudieron guardar los cambios: " + err.Error()})
		return
	}
	history, _ := s.saveEditorHistorySnapshot(sess.SiteDir, req.Summary, cfg)

	hotUpdated := false
	publicURL := ""
	warn := ""
	if req.HotUpdate {
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		hotUpdated, publicURL, warn = s.maybeHotUpdateLiveSite(ctx, sess)
		cancel()
	}

	previewBase := "/editor-preview/" + sess.ID + "/"
	images := scanEditorImages(sess.Folder, sess.SiteDir, previewBase)
	audit := computeMediaAudit(sess.SiteDir, cfg, images)

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"custom":      cfg,
		"history":     history,
		"hotUpdated":  hotUpdated,
		"publicUrl":   publicURL,
		"warning":     warn,
		"mediaIssues": audit,
	})
}

func (s *Server) handleEditorRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		SessionID string `json:"sessionId"`
		VersionID string `json:"versionId"`
		HotUpdate bool   `json:"hotUpdate"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "solicitud inválida"})
		return
	}
	sess, ok := s.getEditorSession(req.SessionID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sesión expirada"})
		return
	}
	cleanVer := filepath.Base(strings.TrimSpace(req.VersionID))
	if !strings.HasPrefix(cleanVer, "v-") || strings.Contains(cleanVer, "..") {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "identificador de versión inválido"})
		return
	}
	dir, err := s.editorHistoryDir(sess.SiteDir)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	raw, err := os.ReadFile(filepath.Join(dir, cleanVer+".json"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "versión no encontrada"})
		return
	}
	var snap editorHistoryEntry
	if err := json.Unmarshal(raw, &snap); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "versión dañada"})
		return
	}
	if err := writeCustomFiles(sess.SiteDir, snap.Config); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	history, _ := s.saveEditorHistorySnapshot(sess.SiteDir, "Restaurada: "+snap.Summary, snap.Config)

	hotUpdated := false
	publicURL := ""
	if req.HotUpdate {
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		hotUpdated, publicURL, _ = s.maybeHotUpdateLiveSite(ctx, sess)
		cancel()
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"custom":     snap.Config,
		"history":    history,
		"hotUpdated": hotUpdated,
		"publicUrl":  publicURL,
	})
}

func isAllowedExpertFile(name string) bool {
	return name == "custom.css" || name == "custom.json" || name == "index.html"
}

func (s *Server) handleEditorCode(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		sessID := r.URL.Query().Get("sessionId")
		fileName := r.URL.Query().Get("file")
		if fileName == "" {
			fileName = "custom.css"
		}
		if !isAllowedExpertFile(fileName) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "solo se pueden editar custom.css, custom.json o index.html"})
			return
		}
		sess, ok := s.getEditorSession(sessID)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "sesión expirada"})
			return
		}
		raw, err := os.ReadFile(filepath.Join(sess.SiteDir, fileName))
		if err != nil {
			if os.IsNotExist(err) {
				raw = []byte{}
			} else {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"file": fileName, "content": string(raw)})

	case http.MethodPost:
		var req struct {
			SessionID string `json:"sessionId"`
			File      string `json:"file"`
			Content   string `json:"content"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cuerpo inválido"})
			return
		}
		if !isAllowedExpertFile(req.File) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "archivo no permitido"})
			return
		}
		sess, ok := s.getEditorSession(req.SessionID)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "sesión expirada"})
			return
		}
		if req.File == "custom.json" {
			var check EditorCustomConfig
			if err := json.Unmarshal([]byte(req.Content), &check); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido: " + err.Error()})
				return
			}
		}
		if err := os.WriteFile(filepath.Join(sess.SiteDir, req.File), []byte(req.Content), 0o644); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "file": req.File})

	default:
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
	}
}

// handleEditorCreatePost crea una entrada Markdown (YYYY-MM-DD-slug.md) para
// blogs/bitácoras o documentación y sincroniza site/ de forma segura.
func (s *Server) handleEditorCreatePost(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		SessionID string `json:"sessionId"`
		Title     string `json:"title"`
		Date      string `json:"date"`
		Tags      string `json:"tags"`
		Body      string `json:"body"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "datos inválidos"})
		return
	}
	sess, ok := s.getEditorSession(req.SessionID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sesión expirada"})
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "escribí un título para la entrada"})
		return
	}
	date := strings.TrimSpace(req.Date)
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	slug := strings.Trim(safeFilenameRe.ReplaceAllString(strings.ToLower(title), "-"), "-.")
	if slug == "" {
		slug = "entrada"
	}
	if len(slug) > 48 {
		slug = slug[:48]
	}
	fileName := date + "-" + slug + ".md"
	dst := filepath.Join(sess.Folder, fileName)
	if _, err := os.Stat(dst); err == nil {
		fileName = fmt.Sprintf("%s-%s-%s.md", date, slug, time.Now().Format("150405"))
		dst = filepath.Join(sess.Folder, fileName)
	}

	var md strings.Builder
	md.WriteString("---\n")
	md.WriteString("title: " + title + "\n")
	md.WriteString("date: " + date + "\n")
	if strings.TrimSpace(req.Tags) != "" {
		md.WriteString("tags: " + strings.TrimSpace(req.Tags) + "\n")
	}
	md.WriteString("---\n\n")
	md.WriteString("# " + title + "\n\n")
	md.WriteString(strings.TrimSpace(req.Body) + "\n")

	if err := os.WriteFile(dst, []byte(md.String()), 0o644); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}

	// Sincronizar site/ para que aparezca de inmediato en la vista previa.
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	_, _, _ = s.Client.RunCLI(ctx, "scaffold", sess.Folder, "--update", "--yes")
	cancel()

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"fileName": fileName,
	})
}
