package explorer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// ---- Batch Rename con vista previa, validación de conflictos y deshacer ----

const (
	DefaultMaxBatchRenameItems = 5000
	DefaultMaxDuplicateFiles   = 50000
	HardMaxDuplicateFiles      = 200000
	maxTagLength               = 48
	maxTagsPerItem             = 32
)

// BatchNumberingRule configura la numeración secuencial en el renombrado masivo.
type BatchNumberingRule struct {
	Enabled   bool   `json:"enabled"`
	Start     int    `json:"start"`
	Step      int    `json:"step"`
	Padding   int    `json:"padding"`
	Position  string `json:"position"`  // "prefix" o "suffix" (por defecto "suffix")
	Separator string `json:"separator"` // separador opcional entre texto y número
}

// BatchRenameRule describe las reglas deterministas de transformación de nombres.
type BatchRenameRule struct {
	Prefix          string             `json:"prefix"`
	Suffix          string             `json:"suffix"`
	Find            string             `json:"find"`
	Replace         string             `json:"replace"`
	CaseInsensitive bool               `json:"caseInsensitive"`
	CaseTransform   string             `json:"caseTransform"` // "", "lower", "upper", "title", "kebab", "snake"
	LowerExt        bool               `json:"lowerExt"`
	IncludeExt      bool               `json:"includeExt"`
	Numbering       BatchNumberingRule `json:"numbering"`
}

// BatchRenameRequest agrupa las rutas relativas a renombrar y la regla a aplicar.
type BatchRenameRequest struct {
	Paths []string        `json:"paths"`
	Rule  BatchRenameRule `json:"rule"`
}

// BatchRenameItem representa la transformación prevista o aplicada para una ruta.
type BatchRenameItem struct {
	OldRelPath string `json:"oldRelPath"`
	NewRelPath string `json:"newRelPath"`
	OldName    string `json:"oldName"`
	NewName    string `json:"newName"`
	IsDir      bool   `json:"isDir"`
	Changed    bool   `json:"changed"`
	Conflict   string `json:"conflict,omitempty"`
}

// BatchRenameConflict detalla una colisión o nombre inválido que impide aplicar.
type BatchRenameConflict struct {
	OldRelPath string `json:"oldRelPath"`
	NewRelPath string `json:"newRelPath"`
	Reason     string `json:"reason"`
}

// BatchRenamePreviewResult devuelve el diff previo y la lista de conflictos sin tocar disco.
type BatchRenamePreviewResult struct {
	Items       []BatchRenameItem     `json:"items"`
	Conflicts   []BatchRenameConflict `json:"conflicts"`
	TotalCount  int                   `json:"totalCount"`
	ChangeCount int                   `json:"changeCount"`
	CanApply    bool                  `json:"canApply"`
}

// BatchRenameApplyResult resume un renombrado masivo ejecutado y su token para deshacer.
type BatchRenameApplyResult struct {
	BatchID      string                `json:"batchId,omitempty"`
	RenamedCount int                   `json:"renamedCount"`
	Items        []BatchRenameItem     `json:"items"`
	Conflicts    []BatchRenameConflict `json:"conflicts"`
}

// BatchRenameUndoResult resume la reversión de un lote de renombrado masivo.
type BatchRenameUndoResult struct {
	BatchID       string                `json:"batchId"`
	RevertedCount int                   `json:"revertedCount"`
	Items         []BatchRenameItem     `json:"items"`
	Conflicts     []BatchRenameConflict `json:"conflicts"`
}

type batchRenamePair struct {
	OldRelPath string `json:"oldRelPath"`
	NewRelPath string `json:"newRelPath"`
	IsDir      bool   `json:"isDir"`
}

type batchRenameRecord struct {
	BatchID   string            `json:"batchId"`
	CreatedAt string            `json:"createdAt"`
	Root      string            `json:"root"`
	Undone    bool              `json:"undone"`
	UndoneAt  string            `json:"undoneAt,omitempty"`
	Pairs     []batchRenamePair `json:"pairs"`
}

// BatchRenamePreview calcula el resultado y conflictos de un renombrado masivo
// sin modificar ningún archivo en disco.
func (s *Store) BatchRenamePreview(req BatchRenameRequest) (BatchRenamePreviewResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.batchRenamePreviewLocked(req)
}

func (s *Store) batchRenamePreviewLocked(req BatchRenameRequest) (BatchRenamePreviewResult, error) {
	if len(req.Paths) == 0 {
		return BatchRenamePreviewResult{Items: []BatchRenameItem{}, Conflicts: []BatchRenameConflict{}}, errors.New("se requiere al menos una ruta para renombrar")
	}
	if len(req.Paths) > DefaultMaxBatchRenameItems {
		return BatchRenamePreviewResult{}, fmt.Errorf("el lote supera el máximo permitido de %d elementos", DefaultMaxBatchRenameItems)
	}

	// Validar y deduplicar rutas origen dentro de la cárcel de rutas.
	type srcEntry struct {
		absPath  string
		cleanRel string
		name     string
		parent   string
		isDir    bool
	}
	sources := make([]srcEntry, 0, len(req.Paths))
	seenSrc := make(map[string]bool, len(req.Paths))
	for _, raw := range req.Paths {
		absPath, cleanRel, err := s.Resolve(raw)
		if err != nil {
			return BatchRenamePreviewResult{}, err
		}
		if cleanRel == "" {
			return BatchRenamePreviewResult{}, ErrInvalidName
		}
		key := pathKeyForOS(cleanRel)
		if seenSrc[key] {
			continue
		}
		seenSrc[key] = true
		info, err := os.Stat(absPath)
		if err != nil {
			if os.IsNotExist(err) {
				return BatchRenamePreviewResult{}, ErrNotFound
			}
			return BatchRenamePreviewResult{}, err
		}
		parent := path.Dir(cleanRel)
		if parent == "." || parent == "/" {
			parent = ""
		}
		sources = append(sources, srcEntry{
			absPath:  absPath,
			cleanRel: cleanRel,
			name:     path.Base(cleanRel),
			parent:   parent,
			isDir:    info.IsDir(),
		})
	}

	// Precompilar expresión literal case-insensitive si corresponde.
	var ciFinder *regexp.Regexp
	if req.Rule.Find != "" && req.Rule.CaseInsensitive {
		var err error
		ciFinder, err = regexp.Compile("(?i)" + regexp.QuoteMeta(req.Rule.Find))
		if err != nil {
			return BatchRenamePreviewResult{}, fmt.Errorf("patrón de búsqueda inválido: %w", err)
		}
	}

	items := make([]BatchRenameItem, len(sources))
	conflicts := make([]BatchRenameConflict, 0)
	addConflict := func(idx int, reason string) {
		if items[idx].Conflict == "" {
			items[idx].Conflict = reason
		}
		conflicts = append(conflicts, BatchRenameConflict{
			OldRelPath: items[idx].OldRelPath,
			NewRelPath: items[idx].NewRelPath,
			Reason:     reason,
		})
	}

	// Calcular nombres nuevos y detectar destinos duplicados dentro del lote.
	targetOwners := make(map[string][]int, len(sources))
	vacatedKeys := make(map[string]bool, len(sources))
	changeCount := 0

	for i, src := range sources {
		newName := applyBatchRenameRule(src.name, src.isDir, i, req.Rule, ciFinder)
		newRel := joinRel(src.parent, newName)
		changed := newRel != src.cleanRel
		items[i] = BatchRenameItem{
			OldRelPath: src.cleanRel,
			NewRelPath: newRel,
			OldName:    src.name,
			NewName:    newName,
			IsDir:      src.isDir,
			Changed:    changed,
		}
		if changed {
			changeCount++
		}
		if err := validateBatchFileName(newName); err != nil {
			addConflict(i, err.Error())
			continue
		}
		// Verificar también que el destino permanezca dentro de la cárcel.
		if _, _, err := s.ResolveNew(newRel); err != nil {
			addConflict(i, err.Error())
			continue
		}
		dstKey := pathKeyForOS(newRel)
		targetOwners[dstKey] = append(targetOwners[dstKey], i)
		if changed {
			vacatedKeys[pathKeyForOS(src.cleanRel)] = true
		}
	}

	// Marcar conflicto si se renombra una carpeta y además elementos dentro de ella.
	for i := range sources {
		if !sources[i].isDir || !items[i].Changed {
			continue
		}
		prefix := pathKeyForOS(sources[i].cleanRel) + "/"
		for j := range sources {
			if i == j {
				continue
			}
			if strings.HasPrefix(pathKeyForOS(sources[j].cleanRel), prefix) {
				addConflict(j, "no se puede renombrar una carpeta y sus elementos internos en el mismo lote")
			}
		}
	}

	// Conflictos por colisión entre dos elementos del propio lote.
	for _, owners := range targetOwners {
		if len(owners) > 1 {
			for _, idx := range owners {
				addConflict(idx, "destino duplicado dentro del mismo lote")
			}
		}
	}

	// Conflictos contra archivos/carpetas ya existentes en disco fuera del conjunto vaciado.
	for i, it := range items {
		if !it.Changed || it.Conflict != "" {
			continue
		}
		dstAbs, _, err := s.ResolveNew(it.NewRelPath)
		if err != nil {
			addConflict(i, err.Error())
			continue
		}
		if _, lerr := os.Lstat(dstAbs); lerr == nil {
			srcKey := pathKeyForOS(it.OldRelPath)
			dstKey := pathKeyForOS(it.NewRelPath)
			// Cambio solo de mayúsculas/minúsculas del mismo archivo en Windows o destino vaciado por otro elemento del lote.
			if dstKey != srcKey && !vacatedKeys[dstKey] {
				addConflict(i, "ya existe un archivo o carpeta en el destino")
			}
		}
	}

	return BatchRenamePreviewResult{
		Items:       items,
		Conflicts:   conflicts,
		TotalCount:  len(items),
		ChangeCount: changeCount,
		CanApply:    len(conflicts) == 0 && changeCount > 0,
	}, nil
}

// BatchRenameApply ejecuta un renombrado masivo seguro en dos fases dentro de la
// cárcel de rutas, rechaza conflictos sin pisar nada y persiste un lote para Undo.
func (s *Store) BatchRenameApply(req BatchRenameRequest) (BatchRenameApplyResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	preview, err := s.batchRenamePreviewLocked(req)
	if err != nil {
		return BatchRenameApplyResult{}, err
	}
	if len(preview.Conflicts) > 0 {
		return BatchRenameApplyResult{
			Items:     preview.Items,
			Conflicts: preview.Conflicts,
		}, ErrConflict
	}
	if preview.ChangeCount == 0 {
		return BatchRenameApplyResult{
			RenamedCount: 0,
			Items:        preview.Items,
			Conflicts:    []BatchRenameConflict{},
		}, nil
	}

	batchID := newRandomID("br")
	batchDir := filepath.Join(s.metaDir, "batch-rename")
	if err := os.MkdirAll(batchDir, 0o700); err != nil {
		return BatchRenameApplyResult{}, fmt.Errorf("no se pudo preparar registro de deshacer: %w", err)
	}

	pairs := make([]batchRenamePair, 0, preview.ChangeCount)
	for _, it := range preview.Items {
		if !it.Changed {
			continue
		}
		pairs = append(pairs, batchRenamePair{
			OldRelPath: it.OldRelPath,
			NewRelPath: it.NewRelPath,
			IsDir:      it.IsDir,
		})
	}

	if err := s.executeTwoPhaseRenamesLocked(batchID, pairs); err != nil {
		return BatchRenameApplyResult{Items: preview.Items, Conflicts: []BatchRenameConflict{}}, err
	}

	rec := batchRenameRecord{
		BatchID:   batchID,
		CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Root:      s.root,
		Undone:    false,
		Pairs:     pairs,
	}
	if err := writeJSONAtomic0600(filepath.Join(batchDir, batchID+".json"), rec); err != nil {
		return BatchRenameApplyResult{
			BatchID:      batchID,
			RenamedCount: len(pairs),
			Items:        preview.Items,
			Conflicts:    []BatchRenameConflict{},
		}, fmt.Errorf("renombrado aplicado pero no se pudo guardar registro undo: %w", err)
	}

	return BatchRenameApplyResult{
		BatchID:      batchID,
		RenamedCount: len(pairs),
		Items:        preview.Items,
		Conflicts:    []BatchRenameConflict{},
	}, nil
}

// BatchRenameUndo revierte limpiamente un lote previamente aplicado por su batchID.
func (s *Store) BatchRenameUndo(batchID string) (BatchRenameUndoResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !isSafeID(batchID) {
		return BatchRenameUndoResult{}, ErrInvalidName
	}
	recPath := filepath.Join(s.metaDir, "batch-rename", batchID+".json")
	raw, err := os.ReadFile(recPath)
	if err != nil {
		if os.IsNotExist(err) {
			return BatchRenameUndoResult{}, ErrNotFound
		}
		return BatchRenameUndoResult{}, err
	}
	var rec batchRenameRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return BatchRenameUndoResult{}, fmt.Errorf("registro de lote corrupto: %w", err)
	}
	if rec.Undone {
		return BatchRenameUndoResult{}, errors.New("este lote de renombrado ya fue deshecho")
	}

	reversePairs := make([]batchRenamePair, len(rec.Pairs))
	vacated := make(map[string]bool, len(rec.Pairs))
	for i, p := range rec.Pairs {
		reversePairs[i] = batchRenamePair{
			OldRelPath: p.NewRelPath,
			NewRelPath: p.OldRelPath,
			IsDir:      p.IsDir,
		}
		vacated[pathKeyForOS(p.NewRelPath)] = true
	}

	items := make([]BatchRenameItem, len(reversePairs))
	conflicts := make([]BatchRenameConflict, 0)

	for i, p := range reversePairs {
		items[i] = BatchRenameItem{
			OldRelPath: p.OldRelPath,
			NewRelPath: p.NewRelPath,
			OldName:    path.Base(p.OldRelPath),
			NewName:    path.Base(p.NewRelPath),
			IsDir:      p.IsDir,
			Changed:    true,
		}
		if _, _, rerr := s.Resolve(p.OldRelPath); rerr != nil {
			reason := "el archivo renombrado ya no existe en su ubicación esperada"
			if errors.Is(rerr, ErrOutsideRoot) {
				return BatchRenameUndoResult{}, ErrOutsideRoot
			}
			items[i].Conflict = reason
			conflicts = append(conflicts, BatchRenameConflict{
				OldRelPath: p.OldRelPath,
				NewRelPath: p.NewRelPath,
				Reason:     reason,
			})
			continue
		}
		dstAbs, _, derr := s.ResolveNew(p.NewRelPath)
		if derr != nil {
			if errors.Is(derr, ErrOutsideRoot) {
				return BatchRenameUndoResult{}, ErrOutsideRoot
			}
			items[i].Conflict = derr.Error()
			conflicts = append(conflicts, BatchRenameConflict{
				OldRelPath: p.OldRelPath,
				NewRelPath: p.NewRelPath,
				Reason:     derr.Error(),
			})
			continue
		}
		if _, lerr := os.Lstat(dstAbs); lerr == nil {
			srcKey := pathKeyForOS(p.OldRelPath)
			dstKey := pathKeyForOS(p.NewRelPath)
			if dstKey != srcKey && !vacated[dstKey] {
				reason := "ya existe otro archivo o carpeta en la ruta original"
				items[i].Conflict = reason
				conflicts = append(conflicts, BatchRenameConflict{
					OldRelPath: p.OldRelPath,
					NewRelPath: p.NewRelPath,
					Reason:     reason,
				})
			}
		}
	}

	if len(conflicts) > 0 {
		return BatchRenameUndoResult{
			BatchID:   batchID,
			Items:     items,
			Conflicts: conflicts,
		}, ErrConflict
	}

	if err := s.executeTwoPhaseRenamesLocked(batchID+"-undo", reversePairs); err != nil {
		return BatchRenameUndoResult{BatchID: batchID, Items: items, Conflicts: []BatchRenameConflict{}}, err
	}

	rec.Undone = true
	rec.UndoneAt = time.Now().UTC().Format(time.RFC3339Nano)
	if err := writeJSONAtomic0600(recPath, rec); err != nil {
		return BatchRenameUndoResult{
			BatchID:       batchID,
			RevertedCount: len(reversePairs),
			Items:         items,
			Conflicts:     []BatchRenameConflict{},
		}, err
	}

	return BatchRenameUndoResult{
		BatchID:       batchID,
		RevertedCount: len(reversePairs),
		Items:         items,
		Conflicts:     []BatchRenameConflict{},
	}, nil
}

// executeTwoPhaseRenamesLocked renombra todos los pares pasando por nombres
// temporales únicos en la misma carpeta padre; revierte todo si algún paso falla.
func (s *Store) executeTwoPhaseRenamesLocked(tag string, pairs []batchRenamePair) error {
	type staged struct {
		oldAbs string
		tmpAbs string
		dstAbs string
	}
	plan := make([]staged, len(pairs))
	for i, p := range pairs {
		oldAbs, _, err := s.Resolve(p.OldRelPath)
		if err != nil {
			return err
		}
		dstAbs, _, err := s.ResolveNew(p.NewRelPath)
		if err != nil {
			return err
		}
		parentDir := filepath.Dir(oldAbs)
		tmpName := fmt.Sprintf("suiso-ren-%s-%d.tmp", tag, i)
		tmpAbs := filepath.Join(parentDir, tmpName)
		for attempt := 0; attempt < 16; attempt++ {
			if _, lerr := os.Lstat(tmpAbs); os.IsNotExist(lerr) {
				break
			}
			tmpAbs = filepath.Join(parentDir, fmt.Sprintf("suiso-ren-%s-%d-%d.tmp", tag, i, attempt+1))
		}
		plan[i] = staged{oldAbs: oldAbs, tmpAbs: tmpAbs, dstAbs: dstAbs}
	}

	// Fase 1: origen -> temporal único.
	stagedCount := 0
	for i, step := range plan {
		if err := os.Rename(step.oldAbs, step.tmpAbs); err != nil {
			for j := stagedCount - 1; j >= 0; j-- {
				_ = os.Rename(plan[j].tmpAbs, plan[j].oldAbs)
			}
			return fmt.Errorf("error preparando renombrado (%s): %w", pairs[i].OldRelPath, err)
		}
		stagedCount++
	}

	// Fase 2: temporal -> destino final (verificando que nadie lo haya ocupado en paralelo).
	finalizedCount := 0
	for i, step := range plan {
		if _, lerr := os.Lstat(step.dstAbs); lerr == nil {
			for j := finalizedCount - 1; j >= 0; j-- {
				_ = os.Rename(plan[j].dstAbs, plan[j].tmpAbs)
			}
			for j := stagedCount - 1; j >= 0; j-- {
				_ = os.Rename(plan[j].tmpAbs, plan[j].oldAbs)
			}
			return ErrConflict
		}
		if err := os.Rename(step.tmpAbs, step.dstAbs); err != nil {
			for j := finalizedCount - 1; j >= 0; j-- {
				_ = os.Rename(plan[j].dstAbs, plan[j].tmpAbs)
			}
			for j := stagedCount - 1; j >= 0; j-- {
				_ = os.Rename(plan[j].tmpAbs, plan[j].oldAbs)
			}
			return fmt.Errorf("error aplicando renombrado (%s -> %s): %w", pairs[i].OldRelPath, pairs[i].NewRelPath, err)
		}
		finalizedCount++
	}
	return nil
}

func applyBatchRenameRule(name string, isDir bool, idx int, rule BatchRenameRule, ciFinder *regexp.Regexp) string {
	var stem, ext string
	if isDir || rule.IncludeExt {
		stem = name
		ext = ""
	} else {
		ext = path.Ext(name)
		// Dotfiles sin extensión real (p. ej. ".gitignore") conservan el nombre completo como stem.
		if ext == name {
			stem = name
			ext = ""
		} else {
			stem = strings.TrimSuffix(name, ext)
		}
	}

	if rule.Find != "" {
		if rule.CaseInsensitive && ciFinder != nil {
			stem = ciFinder.ReplaceAllLiteralString(stem, rule.Replace)
		} else {
			stem = strings.ReplaceAll(stem, rule.Find, rule.Replace)
		}
	}

	stem = transformCase(stem, rule.CaseTransform)
	stem = rule.Prefix + stem + rule.Suffix

	if rule.Numbering.Enabled {
		step := rule.Numbering.Step
		if step <= 0 {
			step = 1
		}
		start := rule.Numbering.Start
		if start < 0 {
			start = 0
		}
		padding := rule.Numbering.Padding
		if padding <= 0 {
			padding = 1
		}
		if padding > 12 {
			padding = 12
		}
		num := start + idx*step
		numStr := fmt.Sprintf("%0*d", padding, num)
		sep := rule.Numbering.Separator
		if strings.ToLower(strings.TrimSpace(rule.Numbering.Position)) == "prefix" {
			stem = numStr + sep + stem
		} else {
			stem = stem + sep + numStr
		}
	}

	if rule.LowerExt && ext != "" {
		ext = strings.ToLower(ext)
	}
	return stem + ext
}

func transformCase(s, mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "none":
		return s
	case "lower":
		return strings.ToLower(s)
	case "upper":
		return strings.ToUpper(s)
	case "title":
		var b strings.Builder
		b.Grow(len(s))
		newWord := true
		for _, r := range s {
			if unicode.IsSpace(r) || r == '-' || r == '_' || r == '.' {
				b.WriteRune(r)
				newWord = true
				continue
			}
			if newWord {
				b.WriteRune(unicode.ToTitle(r))
				newWord = false
			} else {
				b.WriteRune(unicode.ToLower(r))
			}
		}
		return b.String()
	case "kebab":
		return joinSlugWords(s, '-')
	case "snake":
		return joinSlugWords(s, '_')
	default:
		return s
	}
}

func joinSlugWords(s string, sep rune) string {
	runes := []rune(s)
	var b strings.Builder
	prevSep := true
	for i, r := range runes {
		if unicode.IsSpace(r) || r == '-' || r == '_' {
			if !prevSep {
				b.WriteRune(sep)
				prevSep = true
			}
			continue
		}
		if i > 0 && unicode.IsUpper(r) && !prevSep {
			prev := runes[i-1]
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower) {
				b.WriteRune(sep)
			}
		}
		b.WriteRune(unicode.ToLower(r))
		prevSep = false
	}
	return strings.Trim(b.String(), string(sep))
}

var windowsReservedNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true,
	"COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true,
	"LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

func validateBatchFileName(name string) error {
	if name == "" || name == "." || name == ".." {
		return errors.New("nombre de archivo inválido")
	}
	if len(name) > 255 {
		return errors.New("nombre de archivo demasiado largo")
	}
	if strings.ContainsAny(name, `/\:*?"<>|`+"\x00") {
		return errors.New("el nombre contiene caracteres prohibidos")
	}
	for _, r := range name {
		if r < 0x20 {
			return errors.New("el nombre contiene caracteres de control")
		}
	}
	if strings.HasSuffix(name, " ") || strings.HasSuffix(name, ".") {
		return errors.New("el nombre no puede terminar en espacio ni punto")
	}
	base := name
	if dot := strings.IndexByte(base, '.'); dot >= 0 {
		base = base[:dot]
	}
	if windowsReservedNames[strings.ToUpper(base)] {
		return errors.New("nombre reservado del sistema")
	}
	return nil
}

func pathKeyForOS(rel string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(rel)
	}
	return rel
}

// ---- Buscador de duplicados (solo lectura, tamaño exacto -> SHA-256 en streaming) ----

// DuplicateOptions configura el escaneo de duplicados dentro de la carpeta raíz.
type DuplicateOptions struct {
	RelDir       string `json:"relDir"`
	MaxFiles     int    `json:"maxFiles"`
	MinSize      int64  `json:"minSize"`
	IncludeEmpty bool   `json:"includeEmpty"`
}

// DuplicateFile describe una copia encontrada dentro de un grupo de duplicados.
type DuplicateFile struct {
	Name     string `json:"name"`
	RelPath  string `json:"relPath"`
	Size     int64  `json:"size"`
	ModTime  string `json:"modTime"`
	Ext      string `json:"ext,omitempty"`
	Category string `json:"category"`
}

// DuplicateGroup agrupa archivos idénticos por tamaño exacto y SHA-256.
type DuplicateGroup struct {
	SHA256      string          `json:"sha256"`
	Size        int64           `json:"size"`
	Count       int             `json:"count"`
	WastedBytes int64           `json:"wastedBytes"`
	Files       []DuplicateFile `json:"files"`
}

// DuplicateReport resume los duplicados detectados sin modificar ni borrar nada.
type DuplicateReport struct {
	Root             string           `json:"root"`
	RelDir           string           `json:"relDir"`
	ScannedFiles     int              `json:"scannedFiles"`
	HashedFiles      int              `json:"hashedFiles"`
	TotalGroups      int              `json:"totalGroups"`
	DuplicateFiles   int              `json:"duplicateFiles"`
	ReclaimableBytes int64            `json:"reclaimableBytes"`
	Truncated        bool             `json:"truncated"`
	ElapsedMs        int64            `json:"elapsedMs"`
	Groups           []DuplicateGroup `json:"groups"`
}

// FindDuplicates escanea recursivamente dentro de la cárcel de rutas agrupando
// primero por tamaño exacto y luego por SHA-256 en streaming (estrictamente solo lectura).
func (s *Store) FindDuplicates(ctx context.Context, opts DuplicateOptions) (DuplicateReport, error) {
	started := time.Now()
	startAbs, startRel, err := s.Resolve(opts.RelDir)
	if err != nil {
		return DuplicateReport{}, err
	}
	startInfo, err := os.Stat(startAbs)
	if err != nil {
		return DuplicateReport{}, err
	}
	if !startInfo.IsDir() {
		return DuplicateReport{}, errors.New("explorer: la ruta a escanear no es una carpeta")
	}

	maxFiles := opts.MaxFiles
	if maxFiles <= 0 {
		maxFiles = DefaultMaxDuplicateFiles
	}
	if maxFiles > HardMaxDuplicateFiles {
		maxFiles = HardMaxDuplicateFiles
	}
	minSize := opts.MinSize
	if minSize < 0 {
		minSize = 0
	}
	if minSize == 0 && !opts.IncludeEmpty {
		minSize = 1
	}

	type dupCandidate struct {
		absPath string
		file    DuplicateFile
	}
	bySize := make(map[int64][]dupCandidate)
	scanned := 0
	truncated := false

	var walk func(curAbs, curRel string) error
	walk = func(curAbs, curRel string) error {
		if ctx != nil && ctx.Err() != nil {
			return ctx.Err()
		}
		entries, rerr := os.ReadDir(curAbs)
		if rerr != nil {
			return nil
		}
		for _, de := range entries {
			if ctx != nil && ctx.Err() != nil {
				return ctx.Err()
			}
			// Nunca seguir symlinks: previene escape de cárcel, ciclos y falsos duplicados.
			if de.Type()&os.ModeSymlink != 0 {
				continue
			}
			name := de.Name()
			childRel := joinRel(curRel, name)
			childAbs := filepath.Join(curAbs, name)

			if de.IsDir() {
				if err := walk(childAbs, childRel); err != nil {
					return err
				}
				if truncated {
					return nil
				}
				continue
			}

			info, ierr := de.Info()
			if ierr != nil || !info.Mode().IsRegular() {
				continue
			}
			scanned++
			if scanned > maxFiles {
				scanned = maxFiles
				truncated = true
				return nil
			}
			if info.Size() < minSize {
				continue
			}
			ext := strings.ToLower(filepath.Ext(name))
			cat, _, _, _, _, _ := classifyFile(ext, name)
			bySize[info.Size()] = append(bySize[info.Size()], dupCandidate{
				absPath: childAbs,
				file: DuplicateFile{
					Name:     name,
					RelPath:  childRel,
					Size:     info.Size(),
					ModTime:  info.ModTime().UTC().Format(time.RFC3339),
					Ext:      ext,
					Category: cat,
				},
			})
		}
		return nil
	}

	if err := walk(startAbs, startRel); err != nil {
		return DuplicateReport{}, err
	}

	// Segunda fase: calcular SHA-256 en streaming solo para archivos que comparten tamaño exacto.
	buf := make([]byte, 32*1024)
	hashedFiles := 0
	groups := make([]DuplicateGroup, 0)
	var reclaimable int64
	duplicateCopies := 0

	for size, bucket := range bySize {
		if len(bucket) < 2 {
			continue
		}
		byHash := make(map[string][]DuplicateFile, len(bucket))
		for _, cand := range bucket {
			if ctx != nil && ctx.Err() != nil {
				return DuplicateReport{}, ctx.Err()
			}
			sum, herr := streamSHA256(ctx, cand.absPath, buf)
			if herr != nil {
				if ctx != nil && ctx.Err() != nil {
					return DuplicateReport{}, ctx.Err()
				}
				continue
			}
			hashedFiles++
			byHash[sum] = append(byHash[sum], cand.file)
		}
		for digest, files := range byHash {
			if len(files) < 2 {
				continue
			}
			sort.Slice(files, func(i, j int) bool {
				return files[i].RelPath < files[j].RelPath
			})
			wasted := size * int64(len(files)-1)
			reclaimable += wasted
			duplicateCopies += len(files) - 1
			groups = append(groups, DuplicateGroup{
				SHA256:      digest,
				Size:        size,
				Count:       len(files),
				WastedBytes: wasted,
				Files:       files,
			})
		}
	}

	sort.Slice(groups, func(i, j int) bool {
		if groups[i].WastedBytes != groups[j].WastedBytes {
			return groups[i].WastedBytes > groups[j].WastedBytes
		}
		if groups[i].Size != groups[j].Size {
			return groups[i].Size > groups[j].Size
		}
		return groups[i].SHA256 < groups[j].SHA256
	})

	return DuplicateReport{
		Root:             s.root,
		RelDir:           startRel,
		ScannedFiles:     scanned,
		HashedFiles:      hashedFiles,
		TotalGroups:      len(groups),
		DuplicateFiles:   duplicateCopies,
		ReclaimableBytes: reclaimable,
		Truncated:        truncated,
		ElapsedMs:        time.Since(started).Milliseconds(),
		Groups:           groups,
	}, nil
}

func streamSHA256(ctx context.Context, absPath string, buf []byte) (string, error) {
	f, err := os.Open(absPath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	for {
		if ctx != nil && ctx.Err() != nil {
			return "", ctx.Err()
		}
		n, rerr := f.Read(buf)
		if n > 0 {
			_, _ = h.Write(buf[:n])
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return "", rerr
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ---- Etiquetas y Favoritos (almacenados solo en <stateDir>/explorer-meta/tags.json) ----

// TagItem guarda etiquetas y favorito para una ruta dentro de una carpeta raíz.
type TagItem struct {
	Root      string   `json:"root"`
	RelPath   string   `json:"relPath"`
	Tags      []string `json:"tags"`
	Favorite  bool     `json:"favorite"`
	UpdatedAt string   `json:"updatedAt,omitempty"`
}

// TagSummary resume la cantidad de elementos asociados a cada etiqueta.
type TagSummary struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// TagsFilter filtra el listado de etiquetas y favoritos.
type TagsFilter struct {
	Root          string
	Tag           string
	FavoritesOnly bool
}

// TagsListResult devuelve elementos filtrados junto al índice global de etiquetas.
type TagsListResult struct {
	Items          []TagItem    `json:"items"`
	AllTags        []TagSummary `json:"allTags"`
	FavoritesCount int          `json:"favoritesCount"`
}

type tagsFileData struct {
	Version int       `json:"version"`
	Items   []TagItem `json:"items"`
}

// TagsStore persiste etiquetas y favoritos exclusivamente fuera de las carpetas
// del usuario (<stateDir>/explorer-meta/tags.json), con escritura atómica 0600.
type TagsStore struct {
	mu   sync.Mutex
	path string
}

// OpenTagsStore abre el almacén de etiquetas en <stateDir>/explorer-meta/tags.json.
func OpenTagsStore(stateDir string) (*TagsStore, error) {
	if strings.TrimSpace(stateDir) == "" {
		return nil, errors.New("explorer: stateDir obligatorio para TagsStore")
	}
	absState, err := filepath.Abs(stateDir)
	if err != nil {
		return nil, err
	}
	return OpenTagsStoreFile(filepath.Join(absState, "explorer-meta", "tags.json"))
}

// OpenTagsStoreFile abre un TagsStore apuntando a un archivo JSON específico.
func OpenTagsStoreFile(jsonPath string) (*TagsStore, error) {
	if strings.TrimSpace(jsonPath) == "" {
		return nil, errors.New("explorer: ruta de tags.json obligatoria")
	}
	abs, err := filepath.Abs(jsonPath)
	if err != nil {
		return nil, err
	}
	return &TagsStore{path: abs}, nil
}

// Path devuelve la ruta absoluta del archivo tags.json.
func (t *TagsStore) Path() string { return t.path }

// Get devuelve las etiquetas y estado favorito de un elemento.
func (t *TagsStore) Get(root, relPath string) (TagItem, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	cleanRoot, cleanRel, err := normalizeTagTarget(root, relPath)
	if err != nil {
		return TagItem{}, err
	}
	data, err := t.loadLocked()
	if err != nil {
		return TagItem{}, err
	}
	for _, it := range data.Items {
		if sameRootPath(it.Root, cleanRoot) && it.RelPath == cleanRel {
			return cloneTagItem(it), nil
		}
	}
	return TagItem{Root: cleanRoot, RelPath: cleanRel, Tags: []string{}, Favorite: false}, nil
}

// AddTag añade una etiqueta normalizada al elemento indicado.
func (t *TagsStore) AddTag(root, relPath, rawTag string) (TagItem, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	cleanRoot, cleanRel, err := normalizeTagTarget(root, relPath)
	if err != nil {
		return TagItem{}, err
	}
	tag, err := normalizeTag(rawTag)
	if err != nil {
		return TagItem{}, err
	}
	data, err := t.loadLocked()
	if err != nil {
		return TagItem{}, err
	}
	idx := findTagItemIndex(data.Items, cleanRoot, cleanRel)
	var item TagItem
	if idx >= 0 {
		item = cloneTagItem(data.Items[idx])
	} else {
		item = TagItem{Root: cleanRoot, RelPath: cleanRel, Tags: []string{}}
	}
	for _, existing := range item.Tags {
		if strings.EqualFold(existing, tag) {
			return item, nil
		}
	}
	if len(item.Tags) >= maxTagsPerItem {
		return TagItem{}, fmt.Errorf("se alcanzó el límite de %d etiquetas por elemento", maxTagsPerItem)
	}
	item.Tags = append(item.Tags, tag)
	sort.Slice(item.Tags, func(i, j int) bool { return strings.ToLower(item.Tags[i]) < strings.ToLower(item.Tags[j]) })
	item.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	data.Items = upsertTagItem(data.Items, idx, item)
	if err := t.saveLocked(data); err != nil {
		return TagItem{}, err
	}
	return item, nil
}

// RemoveTag quita una etiqueta (coincidencia insensible a mayúsculas) de un elemento.
func (t *TagsStore) RemoveTag(root, relPath, rawTag string) (TagItem, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	cleanRoot, cleanRel, err := normalizeTagTarget(root, relPath)
	if err != nil {
		return TagItem{}, err
	}
	tag := strings.TrimSpace(rawTag)
	if tag == "" {
		return TagItem{}, errors.New("la etiqueta no puede estar vacía")
	}
	data, err := t.loadLocked()
	if err != nil {
		return TagItem{}, err
	}
	idx := findTagItemIndex(data.Items, cleanRoot, cleanRel)
	if idx < 0 {
		return TagItem{Root: cleanRoot, RelPath: cleanRel, Tags: []string{}, Favorite: false}, nil
	}
	item := cloneTagItem(data.Items[idx])
	filtered := make([]string, 0, len(item.Tags))
	for _, existing := range item.Tags {
		if !strings.EqualFold(existing, tag) {
			filtered = append(filtered, existing)
		}
	}
	item.Tags = filtered
	item.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	data.Items = upsertTagItem(data.Items, idx, item)
	if err := t.saveLocked(data); err != nil {
		return TagItem{}, err
	}
	return item, nil
}

// SetTags reemplaza el conjunto de etiquetas de un elemento preservando su estado favorito.
func (t *TagsStore) SetTags(root, relPath string, rawTags []string) (TagItem, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	cleanRoot, cleanRel, err := normalizeTagTarget(root, relPath)
	if err != nil {
		return TagItem{}, err
	}
	seen := make(map[string]bool, len(rawTags))
	tags := make([]string, 0, len(rawTags))
	for _, rt := range rawTags {
		nt, nerr := normalizeTag(rt)
		if nerr != nil {
			return TagItem{}, nerr
		}
		k := strings.ToLower(nt)
		if seen[k] {
			continue
		}
		seen[k] = true
		tags = append(tags, nt)
		if len(tags) > maxTagsPerItem {
			return TagItem{}, fmt.Errorf("se alcanzó el límite de %d etiquetas por elemento", maxTagsPerItem)
		}
	}
	sort.Slice(tags, func(i, j int) bool { return strings.ToLower(tags[i]) < strings.ToLower(tags[j]) })

	data, err := t.loadLocked()
	if err != nil {
		return TagItem{}, err
	}
	idx := findTagItemIndex(data.Items, cleanRoot, cleanRel)
	var item TagItem
	if idx >= 0 {
		item = cloneTagItem(data.Items[idx])
	} else {
		item = TagItem{Root: cleanRoot, RelPath: cleanRel}
	}
	item.Tags = tags
	item.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	data.Items = upsertTagItem(data.Items, idx, item)
	if err := t.saveLocked(data); err != nil {
		return TagItem{}, err
	}
	return item, nil
}

// ToggleFavorite invierte el estado de favorito de un elemento.
func (t *TagsStore) ToggleFavorite(root, relPath string) (TagItem, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	cleanRoot, cleanRel, err := normalizeTagTarget(root, relPath)
	if err != nil {
		return TagItem{}, err
	}
	data, err := t.loadLocked()
	if err != nil {
		return TagItem{}, err
	}
	idx := findTagItemIndex(data.Items, cleanRoot, cleanRel)
	var item TagItem
	if idx >= 0 {
		item = cloneTagItem(data.Items[idx])
		item.Favorite = !item.Favorite
	} else {
		item = TagItem{Root: cleanRoot, RelPath: cleanRel, Tags: []string{}, Favorite: true}
	}
	item.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	data.Items = upsertTagItem(data.Items, idx, item)
	if err := t.saveLocked(data); err != nil {
		return TagItem{}, err
	}
	return item, nil
}

// SetFavorite establece explícitamente el estado de favorito de un elemento.
func (t *TagsStore) SetFavorite(root, relPath string, favorite bool) (TagItem, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	cleanRoot, cleanRel, err := normalizeTagTarget(root, relPath)
	if err != nil {
		return TagItem{}, err
	}
	data, err := t.loadLocked()
	if err != nil {
		return TagItem{}, err
	}
	idx := findTagItemIndex(data.Items, cleanRoot, cleanRel)
	var item TagItem
	if idx >= 0 {
		item = cloneTagItem(data.Items[idx])
	} else {
		item = TagItem{Root: cleanRoot, RelPath: cleanRel, Tags: []string{}}
	}
	item.Favorite = favorite
	item.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	data.Items = upsertTagItem(data.Items, idx, item)
	if err := t.saveLocked(data); err != nil {
		return TagItem{}, err
	}
	return item, nil
}

// List devuelve elementos filtrados por carpeta raíz, etiqueta y/o favoritos.
func (t *TagsStore) List(filter TagsFilter) (TagsListResult, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	var cleanRoot string
	if strings.TrimSpace(filter.Root) != "" {
		var err error
		cleanRoot, err = canonicalizeRoot(filter.Root)
		if err != nil {
			return TagsListResult{}, err
		}
	}
	tagFilter := strings.TrimSpace(filter.Tag)

	data, err := t.loadLocked()
	if err != nil {
		return TagsListResult{}, err
	}

	items := make([]TagItem, 0)
	tagCounts := make(map[string]int)
	tagDisplay := make(map[string]string)
	favCount := 0

	for _, it := range data.Items {
		if cleanRoot != "" && !sameRootPath(it.Root, cleanRoot) {
			continue
		}
		if it.Favorite {
			favCount++
		}
		for _, tg := range it.Tags {
			lk := strings.ToLower(tg)
			tagCounts[lk]++
			if _, ok := tagDisplay[lk]; !ok {
				tagDisplay[lk] = tg
			}
		}
		if filter.FavoritesOnly && !it.Favorite {
			continue
		}
		if tagFilter != "" && !hasTagFold(it.Tags, tagFilter) {
			continue
		}
		items = append(items, cloneTagItem(it))
	}

	allTags := make([]TagSummary, 0, len(tagCounts))
	for lk, cnt := range tagCounts {
		allTags = append(allTags, TagSummary{Name: tagDisplay[lk], Count: cnt})
	}
	sort.Slice(allTags, func(i, j int) bool {
		if allTags[i].Count != allTags[j].Count {
			return allTags[i].Count > allTags[j].Count
		}
		return strings.ToLower(allTags[i].Name) < strings.ToLower(allTags[j].Name)
	})

	return TagsListResult{
		Items:          items,
		AllTags:        allTags,
		FavoritesCount: favCount,
	}, nil
}

func (t *TagsStore) loadLocked() (tagsFileData, error) {
	raw, err := os.ReadFile(t.path)
	if err != nil {
		if os.IsNotExist(err) {
			return tagsFileData{Version: 1, Items: []TagItem{}}, nil
		}
		return tagsFileData{}, err
	}
	var data tagsFileData
	if err := json.Unmarshal(raw, &data); err != nil {
		return tagsFileData{}, fmt.Errorf("explorer: tags.json inválido: %w", err)
	}
	if data.Version == 0 {
		data.Version = 1
	}
	if data.Items == nil {
		data.Items = []TagItem{}
	}
	return data, nil
}

func (t *TagsStore) saveLocked(data tagsFileData) error {
	data.Version = 1
	sort.Slice(data.Items, func(i, j int) bool {
		if data.Items[i].Root != data.Items[j].Root {
			return data.Items[i].Root < data.Items[j].Root
		}
		return data.Items[i].RelPath < data.Items[j].RelPath
	})
	return writeJSONAtomic0600(t.path, data)
}

func normalizeTagTarget(root, relPath string) (string, string, error) {
	cleanRoot, err := canonicalizeRoot(root)
	if err != nil {
		return "", "", err
	}
	cleanRel, err := CleanRelPath(relPath)
	if err != nil {
		return "", "", err
	}
	return cleanRoot, cleanRel, nil
}

func canonicalizeRoot(root string) (string, error) {
	if strings.TrimSpace(root) == "" {
		return "", errors.New("explorer: carpeta raíz obligatoria")
	}
	abs, err := filepath.Abs(strings.TrimSpace(root))
	if err != nil {
		return "", err
	}
	if resolved, rerr := filepath.EvalSymlinks(abs); rerr == nil {
		return filepath.Clean(resolved), nil
	}
	return filepath.Clean(abs), nil
}

func sameRootPath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

func normalizeTag(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("la etiqueta no puede estar vacía")
	}
	// Colapsar espacios internos repetidos y rechazar caracteres de control.
	var b strings.Builder
	prevSpace := false
	for _, r := range trimmed {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("la etiqueta contiene caracteres no permitidos")
		}
		if unicode.IsSpace(r) {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		b.WriteRune(r)
		prevSpace = false
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return "", errors.New("la etiqueta no puede estar vacía")
	}
	if utf8.RuneCountInString(out) > maxTagLength {
		return "", fmt.Errorf("la etiqueta supera el máximo de %d caracteres", maxTagLength)
	}
	return out, nil
}

func findTagItemIndex(items []TagItem, root, relPath string) int {
	for i, it := range items {
		if sameRootPath(it.Root, root) && it.RelPath == relPath {
			return i
		}
	}
	return -1
}

func upsertTagItem(items []TagItem, idx int, item TagItem) []TagItem {
	// Si ya no tiene etiquetas ni favorito, quitar del índice para mantener tags.json limpio.
	if len(item.Tags) == 0 && !item.Favorite {
		if idx >= 0 {
			return append(items[:idx], items[idx+1:]...)
		}
		return items
	}
	if idx >= 0 {
		items[idx] = item
		return items
	}
	return append(items, item)
}

func cloneTagItem(it TagItem) TagItem {
	cp := it
	cp.Tags = make([]string, len(it.Tags))
	copy(cp.Tags, it.Tags)
	return cp
}

func hasTagFold(tags []string, want string) bool {
	for _, tg := range tags {
		if strings.EqualFold(tg, want) {
			return true
		}
	}
	return false
}

func writeJSONAtomic0600(dstPath string, v any) error {
	dir := filepath.Dir(dstPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')

	tmp, err := os.CreateTemp(dir, ".suiso-meta-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	_ = tmp.Chmod(0o600)
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, dstPath); err != nil {
		if _, serr := os.Stat(dstPath); serr == nil {
			if rerr := os.Remove(dstPath); rerr != nil {
				return rerr
			}
			if err2 := os.Rename(tmpName, dstPath); err2 != nil {
				return err2
			}
		} else {
			return err
		}
	}
	_ = os.Chmod(dstPath, 0o600)
	cleanup = false
	return nil
}

// FormatBatchNumber ayuda a los callers/tests a verificar el formato numérico aplicado.
func FormatBatchNumber(start, step, padding, idx int) string {
	if step <= 0 {
		step = 1
	}
	if start < 0 {
		start = 0
	}
	if padding <= 0 {
		padding = 1
	}
	if padding > 12 {
		padding = 12
	}
	return fmt.Sprintf("%0"+strconv.Itoa(padding)+"d", start+idx*step)
}
