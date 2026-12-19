package explorer

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBatchRenamePreviewApplyAndUndo(t *testing.T) {
	root := t.TempDir()
	meta := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, "IMG_Photo One.JPG"), []byte("uno"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "img_photo Two.jpg"), []byte("dos"), 0o644)
	_ = os.MkdirAll(filepath.Join(root, "sub"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "sub", "Draft Report.txt"), []byte("tres"), 0o644)

	st, err := Open(Options{Root: root, MetaDir: meta})
	if err != nil {
		t.Fatal(err)
	}

	req := BatchRenameRequest{
		Paths: []string{"IMG_Photo One.JPG", "img_photo Two.jpg", "sub/Draft Report.txt"},
		Rule: BatchRenameRule{
			Find:            "img_",
			Replace:         "viaje-",
			CaseInsensitive: true,
			CaseTransform:   "kebab",
			Prefix:          "2026_",
			Suffix:          "_ok",
			LowerExt:        true,
			Numbering: BatchNumberingRule{
				Enabled:   true,
				Start:     1,
				Step:      1,
				Padding:   3,
				Position:  "suffix",
				Separator: "-",
			},
		},
	}

	// 1. Preview no toca el disco.
	prev, err := st.BatchRenamePreview(req)
	if err != nil {
		t.Fatalf("BatchRenamePreview falló: %v", err)
	}
	if !prev.CanApply || prev.ChangeCount != 3 || len(prev.Conflicts) != 0 {
		t.Fatalf("preview inesperado: %+v", prev)
	}
	wantNames := []string{
		"2026_viaje-photo-one_ok-001.jpg",
		"2026_viaje-photo-two_ok-002.jpg",
		"2026_draft-report_ok-003.txt",
	}
	for i, w := range wantNames {
		if prev.Items[i].NewName != w {
			t.Fatalf("item[%d] NewName=%q, esperaba %q", i, prev.Items[i].NewName, w)
		}
	}
	// Verificar que el archivo original sigue intacto tras Preview.
	if _, err := os.Stat(filepath.Join(root, "IMG_Photo One.JPG")); err != nil {
		t.Fatalf("Preview modificó disco inesperadamente: %v", err)
	}

	// 2. Apply ejecuta el lote y genera batchId para Undo.
	applied, err := st.BatchRenameApply(req)
	if err != nil {
		t.Fatalf("BatchRenameApply falló: %v", err)
	}
	if applied.BatchID == "" || applied.RenamedCount != 3 {
		t.Fatalf("resultado Apply inesperado: %+v", applied)
	}
	if data, err := os.ReadFile(filepath.Join(root, wantNames[0])); err != nil || string(data) != "uno" {
		t.Fatalf("archivo renombrado 0 inválido: err=%v data=%q", err, string(data))
	}
	if data, err := os.ReadFile(filepath.Join(root, "sub", wantNames[2])); err != nil || string(data) != "tres" {
		t.Fatalf("archivo renombrado 2 inválido: err=%v data=%q", err, string(data))
	}

	// Verificar que no quedó ningún dotfile ni archivo temporal en la carpeta del usuario.
	entries, _ := os.ReadDir(root)
	for _, de := range entries {
		if strings.HasPrefix(de.Name(), ".") || strings.Contains(de.Name(), "suiso-ren-") {
			t.Fatalf("quedó archivo residual en carpeta del usuario: %s", de.Name())
		}
	}

	// 3. Undo revierte todos los nombres originales limpiamente.
	undone, err := st.BatchRenameUndo(applied.BatchID)
	if err != nil {
		t.Fatalf("BatchRenameUndo falló: %v", err)
	}
	if undone.RevertedCount != 3 {
		t.Fatalf("RevertedCount=%d, esperaba 3", undone.RevertedCount)
	}
	if data, err := os.ReadFile(filepath.Join(root, "IMG_Photo One.JPG")); err != nil || string(data) != "uno" {
		t.Fatalf("archivo original 0 no restaurado: err=%v data=%q", err, string(data))
	}
	if data, err := os.ReadFile(filepath.Join(root, "sub", "Draft Report.txt")); err != nil || string(data) != "tres" {
		t.Fatalf("archivo original 2 no restaurado: err=%v data=%q", err, string(data))
	}

	// 4. Undo repetido del mismo lote debe fallar limpiamente.
	if _, err := st.BatchRenameUndo(applied.BatchID); err == nil {
		t.Fatal("esperaba error al deshacer dos veces el mismo lote")
	}
}

func TestBatchRenameDetectsConflictsSwapAndPathJail(t *testing.T) {
	root := t.TempDir()
	meta := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, "a.txt"), []byte("A"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "b.txt"), []byte("B"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "ocupado.txt"), []byte("NO_PISAR"), 0o644)

	st, err := Open(Options{Root: root, MetaDir: meta})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Conflicto contra archivo existente en disco: nunca pisa ocupado.txt.
	conflictReq := BatchRenameRequest{
		Paths: []string{"a.txt"},
		Rule:  BatchRenameRule{Find: "a", Replace: "ocupado"},
	}
	prev, err := st.BatchRenamePreview(conflictReq)
	if err != nil {
		t.Fatal(err)
	}
	if prev.CanApply || len(prev.Conflicts) != 1 {
		t.Fatalf("esperaba 1 conflicto, obtuve: %+v", prev)
	}
	if _, err := st.BatchRenameApply(conflictReq); !errors.Is(err, ErrConflict) {
		t.Fatalf("esperaba ErrConflict al aplicar con conflicto, obtuve %v", err)
	}
	if raw, _ := os.ReadFile(filepath.Join(root, "ocupado.txt")); string(raw) != "NO_PISAR" {
		t.Fatalf("ocupado.txt fue modificado: %q", string(raw))
	}

	// 2. Conflicto por colisión entre dos elementos del lote (ambos -> mismo.txt).
	dupReq := BatchRenameRequest{
		Paths: []string{"a.txt", "b.txt"},
		Rule:  BatchRenameRule{Find: "a", Replace: "b"},
	}
	prevDup, err := st.BatchRenamePreview(dupReq)
	if err != nil {
		t.Fatal(err)
	}
	if prevDup.CanApply || len(prevDup.Conflicts) < 2 {
		t.Fatalf("esperaba conflicto por destino duplicado en lote, obtuve: %+v", prevDup)
	}

	// 3. Path traversal bloqueado en origen y en prefijo destino.
	if _, err := st.BatchRenamePreview(BatchRenameRequest{
		Paths: []string{"../fuera.txt"},
		Rule:  BatchRenameRule{Prefix: "x_"},
	}); !errors.Is(err, ErrOutsideRoot) {
		t.Fatalf("esperaba ErrOutsideRoot en origen traversal, obtuve %v", err)
	}
	prevBadPrefix, err := st.BatchRenamePreview(BatchRenameRequest{
		Paths: []string{"a.txt"},
		Rule:  BatchRenameRule{Prefix: "../escape/"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if prevBadPrefix.CanApply || len(prevBadPrefix.Conflicts) == 0 {
		t.Fatalf("prefijo con traversal debía quedar bloqueado como conflicto: %+v", prevBadPrefix)
	}

	// 4. Encadenamiento real (c.txt -> c_1.txt y c_1.txt -> c_1_1.txt) sin pisar datos + Undo limpio.
	_ = os.WriteFile(filepath.Join(root, "c.txt"), []byte("CONTENIDO_C"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "c_1.txt"), []byte("CONTENIDO_C1"), 0o644)
	chainRes, err := st.BatchRenameApply(BatchRenameRequest{
		Paths: []string{"c.txt", "c_1.txt"},
		Rule:  BatchRenameRule{Suffix: "_1"},
	})
	if err != nil {
		t.Fatalf("renombrado encadenado falló: %v", err)
	}
	if chainRes.RenamedCount != 2 {
		t.Fatalf("esperaba 2 renombrados encadenados, obtuve %d", chainRes.RenamedCount)
	}
	if d1, _ := os.ReadFile(filepath.Join(root, "c_1.txt")); string(d1) != "CONTENIDO_C" {
		t.Fatalf("c_1.txt esperado CONTENIDO_C, obtuve %q", string(d1))
	}
	if d2, _ := os.ReadFile(filepath.Join(root, "c_1_1.txt")); string(d2) != "CONTENIDO_C1" {
		t.Fatalf("c_1_1.txt esperado CONTENIDO_C1, obtuve %q", string(d2))
	}
	// Si aparece un archivo nuevo ocupando c.txt, Undo debe bloquear con ErrConflict sin sobrescribirlo.
	_ = os.WriteFile(filepath.Join(root, "c.txt"), []byte("EXTERNO"), 0o644)
	if _, err := st.BatchRenameUndo(chainRes.BatchID); !errors.Is(err, ErrConflict) {
		t.Fatalf("Undo debía rechazar con ErrConflict si c.txt fue recreado externamente, obtuve %v", err)
	}
	if raw, _ := os.ReadFile(filepath.Join(root, "c.txt")); string(raw) != "EXTERNO" {
		t.Fatalf("Undo sobrescribió c.txt externo: %q", string(raw))
	}
	_ = os.Remove(filepath.Join(root, "c.txt"))
	if _, err := st.BatchRenameUndo(chainRes.BatchID); err != nil {
		t.Fatalf("Undo tras quitar bloqueo falló: %v", err)
	}
	if d1, _ := os.ReadFile(filepath.Join(root, "c.txt")); string(d1) != "CONTENIDO_C" {
		t.Fatalf("c.txt tras Undo=%q", string(d1))
	}
	if d2, _ := os.ReadFile(filepath.Join(root, "c_1.txt")); string(d2) != "CONTENIDO_C1" {
		t.Fatalf("c_1.txt tras Undo=%q", string(d2))
	}

	// 5. Renombrado solo de mayúsculas (funciona también en Windows gracias a dos fases).
	_ = os.WriteFile(filepath.Join(root, "x_01.txt"), []byte("primero"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "x_02.txt"), []byte("segundo"), 0o644)
	caseReq := BatchRenameRequest{
		Paths: []string{"x_01.txt", "x_02.txt"},
		Rule:  BatchRenameRule{CaseTransform: "upper"},
	}
	caseRes, err := st.BatchRenameApply(caseReq)
	if err != nil {
		t.Fatalf("renombrado de mayúsculas falló: %v", err)
	}
	if caseRes.RenamedCount != 2 {
		t.Fatalf("esperaba 2 renombrados de mayúsculas, obtuve %d", caseRes.RenamedCount)
	}
	if _, err := st.BatchRenameUndo(caseRes.BatchID); err != nil {
		t.Fatalf("undo de mayúsculas falló: %v", err)
	}

	// BatchID traversal en Undo debe rechazarse con ErrInvalidName.
	if _, err := st.BatchRenameUndo("../otro"); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("Undo con traversal debía dar ErrInvalidName, obtuve %v", err)
	}
}

func TestBatchRenameTransformCases(t *testing.T) {
	cases := []struct {
		in   string
		mode string
		want string
	}{
		{"hola mundo_prueba", "title", "Hola Mundo_Prueba"},
		{"miArchivoNuevo", "kebab", "mi-archivo-nuevo"},
		{"Mi Archivo Nuevo", "snake", "mi_archivo_nuevo"},
		{"ABC_def", "lower", "abc_def"},
		{"abc_def", "upper", "ABC_DEF"},
	}
	for _, tc := range cases {
		if got := transformCase(tc.in, tc.mode); got != tc.want {
			t.Errorf("transformCase(%q, %q) = %q, want %q", tc.in, tc.mode, got, tc.want)
		}
	}
}

func TestFindDuplicatesGroupsBySizeThenSHA256ReadOnly(t *testing.T) {
	root := t.TempDir()
	meta := t.TempDir()

	dupA := bytes.Repeat([]byte("contenido-duplicado-A-"), 4000) // ~88 KB (múltiples lecturas de buffer 32 KB)
	dupB := []byte("mismo-tamano-distinto-hash-1111")
	diffSameSize := []byte("mismo-tamano-distinto-hash-2222")
	unique := []byte("unico")

	_ = os.WriteFile(filepath.Join(root, "a1.bin"), dupA, 0o644)
	_ = os.MkdirAll(filepath.Join(root, "nested", "deep"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "nested", "a2.bin"), dupA, 0o644)
	_ = os.WriteFile(filepath.Join(root, "nested", "deep", "a3.bin"), dupA, 0o644)

	_ = os.WriteFile(filepath.Join(root, "same1.txt"), dupB, 0o644)
	_ = os.WriteFile(filepath.Join(root, "same2.txt"), diffSameSize, 0o644)
	_ = os.WriteFile(filepath.Join(root, "unique.txt"), unique, 0o644)
	_ = os.WriteFile(filepath.Join(root, "empty1.txt"), nil, 0o644)
	_ = os.WriteFile(filepath.Join(root, "empty2.txt"), nil, 0o644)

	st, err := Open(Options{Root: root, MetaDir: meta})
	if err != nil {
		t.Fatal(err)
	}

	rep, err := st.FindDuplicates(context.Background(), DuplicateOptions{})
	if err != nil {
		t.Fatalf("FindDuplicates falló: %v", err)
	}
	if rep.ScannedFiles != 8 {
		t.Fatalf("ScannedFiles=%d, esperaba 8", rep.ScannedFiles)
	}
	// Solo deben haberse hasheado los 3 dupA + los 2 same-size = 5 (unique y empties no se hashean).
	if rep.HashedFiles != 5 {
		t.Fatalf("HashedFiles=%d, esperaba 5 (debe descartar tamaños únicos antes de SHA-256)", rep.HashedFiles)
	}
	if rep.TotalGroups != 1 || rep.DuplicateFiles != 2 {
		t.Fatalf("grupos/copias inesperados: %+v", rep)
	}
	wantWasted := int64(len(dupA) * 2)
	if rep.ReclaimableBytes != wantWasted {
		t.Fatalf("ReclaimableBytes=%d, esperaba %d", rep.ReclaimableBytes, wantWasted)
	}
	if len(rep.Groups[0].Files) != 3 || rep.Groups[0].Files[0].RelPath != "a1.bin" {
		t.Fatalf("archivos del grupo inesperados: %+v", rep.Groups[0].Files)
	}

	// Verificar estrictamente solo lectura: los 3 archivos siguen intactos.
	for _, rel := range []string{"a1.bin", filepath.Join("nested", "a2.bin"), filepath.Join("nested", "deep", "a3.bin")} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Fatalf("FindDuplicates alteró o borró %s: %v", rel, err)
		}
	}

	// Verificar límite de archivos (MaxFiles).
	repCap, err := st.FindDuplicates(context.Background(), DuplicateOptions{MaxFiles: 3})
	if err != nil {
		t.Fatal(err)
	}
	if !repCap.Truncated || repCap.ScannedFiles != 3 {
		t.Fatalf("esperaba Truncated=true con MaxFiles=3, obtuve %+v", repCap)
	}

	// Verificar cancelación de contexto.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := st.FindDuplicates(ctx, DuplicateOptions{}); err == nil {
		t.Fatal("esperaba error por contexto cancelado")
	}

	// Verificar path jail.
	if _, err := st.FindDuplicates(context.Background(), DuplicateOptions{RelDir: "../fuera"}); !errors.Is(err, ErrOutsideRoot) {
		t.Fatalf("esperaba ErrOutsideRoot en RelDir traversal, obtuve %v", err)
	}
}

func TestTagsStorePersistsOnlyInStateDirAndSupportsFavoritesAndFilters(t *testing.T) {
	stateDir := t.TempDir()
	userFolder := t.TempDir()
	_ = os.WriteFile(filepath.Join(userFolder, "factura.pdf"), []byte("%PDF"), 0o644)
	_ = os.WriteFile(filepath.Join(userFolder, "foto.jpg"), []byte("JPG"), 0o644)

	ts, err := OpenTagsStore(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	wantPath := filepath.Join(stateDir, "explorer-meta", "tags.json")
	if ts.Path() != wantPath {
		t.Fatalf("TagsStore.Path()=%q, esperaba %q", ts.Path(), wantPath)
	}

	// Agregar etiquetas (con deduplicación insensible a mayúsculas).
	it, err := ts.AddTag(userFolder, "factura.pdf", "Finanzas")
	if err != nil {
		t.Fatal(err)
	}
	it, err = ts.AddTag(userFolder, "factura.pdf", "finanzas")
	if err != nil {
		t.Fatal(err)
	}
	it, err = ts.AddTag(userFolder, "factura.pdf", "Urgente")
	if err != nil {
		t.Fatal(err)
	}
	if len(it.Tags) != 2 {
		t.Fatalf("esperaba 2 etiquetas sin duplicados, obtuve %v", it.Tags)
	}

	// Toggle favorito.
	it, err = ts.ToggleFavorite(userFolder, "factura.pdf")
	if err != nil || !it.Favorite {
		t.Fatalf("ToggleFavorite ON falló: err=%v item=%+v", err, it)
	}
	if _, err := ts.AddTag(userFolder, "foto.jpg", "Vacaciones"); err != nil {
		t.Fatal(err)
	}

	// Verificar que NO creó ningún dotfile ni metadata dentro de la carpeta del usuario.
	userEntries, _ := os.ReadDir(userFolder)
	if len(userEntries) != 2 {
		t.Fatalf("TagsStore escribió dentro de la carpeta del usuario: %v", userEntries)
	}

	// Verificar permisos 0600 en POSIX y existencia en stateDir/explorer-meta/tags.json.
	fi, err := os.Stat(wantPath)
	if err != nil {
		t.Fatalf("tags.json no fue creado en stateDir: %v", err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("permisos de tags.json=%o, esperaba 0600", fi.Mode().Perm())
	}

	// Filtrar por etiqueta y por favoritos.
	byTag, err := ts.List(TagsFilter{Root: userFolder, Tag: "FINANZAS"})
	if err != nil || len(byTag.Items) != 1 || byTag.Items[0].RelPath != "factura.pdf" {
		t.Fatalf("List por etiqueta falló: err=%v res=%+v", err, byTag)
	}
	byFav, err := ts.List(TagsFilter{Root: userFolder, FavoritesOnly: true})
	if err != nil || len(byFav.Items) != 1 || byFav.FavoritesCount != 1 {
		t.Fatalf("List por favoritos falló: err=%v res=%+v", err, byFav)
	}

	// Quitar etiqueta y desmarcar favorito debe podar el registro vacío.
	_, err = ts.RemoveTag(userFolder, "factura.pdf", "urgente")
	if err != nil {
		t.Fatal(err)
	}
	_, err = ts.RemoveTag(userFolder, "factura.pdf", "finanzas")
	if err != nil {
		t.Fatal(err)
	}
	it, err = ts.ToggleFavorite(userFolder, "factura.pdf")
	if err != nil || it.Favorite || len(it.Tags) != 0 {
		t.Fatalf("limpieza de item falló: err=%v item=%+v", err, it)
	}
	after, err := ts.List(TagsFilter{Root: userFolder})
	if err != nil || len(after.Items) != 1 || after.Items[0].RelPath != "foto.jpg" {
		t.Fatalf("esperaba que factura.pdf se podara de tags.json: %+v", after)
	}

	// Path traversal rechazado.
	if _, err := ts.AddTag(userFolder, "../../etc/passwd", "x"); !errors.Is(err, ErrOutsideRoot) {
		t.Fatalf("esperaba ErrOutsideRoot en TagsStore, obtuve %v", err)
	}
}
