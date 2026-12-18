package packs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// OfficialPackSpec define un módulo opcional oficial del Paso 9 en orden de prioridad,
// con versión fija pineada, licencia PL-13, atribución para NOTICE y presupuestos de
// tamaño en instalador y memoria RSS en Android. Jamás carga código desde un CDN.
type OfficialPackSpec struct {
	Order                int    `json:"order"`
	ID                   string `json:"id"`
	DisplayName          string `json:"displayName"`
	Purpose              string `json:"purpose"`
	PinnedVersion        string `json:"pinnedVersion"`
	License              string `json:"license"`
	Attribution          string `json:"attribution"`
	Optional             bool   `json:"optional"`
	EntryFile            string `json:"entryFile"`
	MaxInstallerBudgetMB int    `json:"maxInstallerBudgetMb"`
	MaxAndroidRAMMB      int    `json:"maxAndroidRamMb"`
}

// PackStatus informa el estado verificado en disco de un paquete opcional en <stateDir>/packs/.
type PackStatus struct {
	OfficialPackSpec
	PackDir     string `json:"packDir"`
	Installed   bool   `json:"installed"`
	Verified    bool   `json:"verified"`
	TotalBytes  int64  `json:"totalBytes,omitempty"`
	FileCount   int    `json:"fileCount,omitempty"`
	VerifyError string `json:"verifyError,omitempty"`
	OfflineNote string `json:"offlineNote,omitempty"`
}

// OfficialOptionalPacks devuelve los 4 paquetes opcionales del Paso 9 en el orden exacto:
// 1) pdf.js -> 2) SheetJS -> 3) Tesseract.js -> 4) ffmpeg.wasm.
func OfficialOptionalPacks() []OfficialPackSpec {
	return []OfficialPackSpec{
		{
			Order:                1,
			ID:                   "pdfjs",
			DisplayName:          "PDF.js (visor PDF offline)",
			Purpose:              "Renderizado PDF completo dentro de WebView Android y PC sin visor del navegador",
			PinnedVersion:        "4.8.69",
			License:              "Apache-2.0",
			Attribution:          "PDF.js — Mozilla Foundation and contributors (Apache-2.0)",
			Optional:             true,
			EntryFile:            "pdf.min.mjs",
			MaxInstallerBudgetMB: 3,
			MaxAndroidRAMMB:      45,
		},
		{
			Order:                2,
			ID:                   "sheetjs",
			DisplayName:          "SheetJS Community (fórmulas Excel)",
			Purpose:              "Evaluación y recálculo local de fórmulas en hojas .xlsx/.xls sin internet",
			PinnedVersion:        "0.20.3",
			License:              "Apache-2.0",
			Attribution:          "SheetJS Community Edition — SheetJS LLC (Apache-2.0)",
			Optional:             true,
			EntryFile:            "xlsx.full.min.js",
			MaxInstallerBudgetMB: 2,
			MaxAndroidRAMMB:      25,
		},
		{
			Order:                3,
			ID:                   "tesseractjs",
			DisplayName:          "Tesseract.js (OCR local)",
			Purpose:              "Reconocimiento óptico de texto offline sobre imágenes y PDFs escaneados",
			PinnedVersion:        "5.1.1",
			License:              "Apache-2.0",
			Attribution:          "Tesseract.js & Tesseract OCR — Apache-2.0",
			Optional:             true,
			EntryFile:            "tesseract.min.js",
			MaxInstallerBudgetMB: 14,
			MaxAndroidRAMMB:      95,
		},
		{
			Order:                4,
			ID:                   "ffmpegwasm",
			DisplayName:          "ffmpeg.wasm (conversión video/audio local)",
			Purpose:              "Conversión y recodificación multimedia local en navegador/WebView (núcleo externo)",
			PinnedVersion:        "0.12.10",
			License:              "LGPL-2.1",
			Attribution:          "ffmpeg.wasm (MIT wrapper) + FFmpeg WebAssembly core (LGPL-2.1, paquete externo opcional)",
			Optional:             true,
			EntryFile:            "ffmpeg.min.js",
			MaxInstallerBudgetMB: 15,
			MaxAndroidRAMMB:      140,
		},
	}
}

// FindOfficialPack busca una especificación del catálogo por su ID.
func FindOfficialPack(id string) (OfficialPackSpec, bool) {
	id = strings.TrimSpace(strings.ToLower(id))
	for _, spec := range OfficialOptionalPacks() {
		if spec.ID == id {
			return spec, true
		}
	}
	return OfficialPackSpec{}, false
}

// PackDirPath devuelve la ruta esperada <stateDir>/packs/<id>@<pinnedVersion>.
func PackDirPath(stateDir string, spec OfficialPackSpec) string {
	return filepath.Join(stateDir, "packs", spec.ID+"@"+spec.PinnedVersion)
}

// InspectInstalledPacks verifica en disco cada uno de los 4 paquetes oficiales sin red.
func InspectInstalledPacks(stateDir string) []PackStatus {
	specs := OfficialOptionalPacks()
	out := make([]PackStatus, 0, len(specs))
	for _, spec := range specs {
		dir := PackDirPath(stateDir, spec)
		st := PackStatus{
			OfficialPackSpec: spec,
			PackDir:          dir,
		}
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			st.OfflineNote = fmt.Sprintf("Módulo opcional %s no instalado. Colocá el paquete offline verificado por SHA-256 en %s (cero CDN).", spec.DisplayName, dir)
			out = append(out, st)
			continue
		}
		st.Installed = true
		m, err := VerifyPackDir(dir)
		if err != nil {
			st.VerifyError = err.Error()
			out = append(out, st)
			continue
		}
		if m.ID != spec.ID || m.Version != spec.PinnedVersion {
			st.VerifyError = fmt.Sprintf("pack.json (%s@%s) no coincide con la versión fija esperada (%s@%s)", m.ID, m.Version, spec.ID, spec.PinnedVersion)
			out = append(out, st)
			continue
		}
		var total int64
		for _, fd := range m.Files {
			if fi, serr := os.Stat(filepath.Join(dir, filepath.FromSlash(fd.Path))); serr == nil {
				total += fi.Size()
			}
		}
		st.Verified = true
		st.TotalBytes = total
		st.FileCount = len(m.Files)
		out = append(out, st)
	}
	return out
}

// ResolveVerifiedPackFile verifica criptográficamente el paquete completo en stateDir
// y devuelve la ruta absoluta en disco del archivo solicitado solo si figura en pack.json.
func ResolveVerifiedPackFile(stateDir, packID, relFile string) (string, error) {
	spec, ok := FindOfficialPack(packID)
	if !ok {
		return "", fmt.Errorf("packs: paquete opcional desconocido %q", packID)
	}
	cleanRel := filepath.ToSlash(strings.TrimSpace(relFile))
	if cleanRel == "" || strings.HasPrefix(cleanRel, "/") || strings.Contains(cleanRel, "..") || strings.ContainsRune(cleanRel, 0) {
		return "", errors.New("packs: ruta de archivo inválida")
	}
	dir := PackDirPath(stateDir, spec)
	m, err := VerifyPackDir(dir)
	if err != nil {
		return "", err
	}
	if m.ID != spec.ID || m.Version != spec.PinnedVersion {
		return "", fmt.Errorf("packs: versión en disco (%s@%s) distinta de la fija (%s@%s)", m.ID, m.Version, spec.ID, spec.PinnedVersion)
	}
	for _, fd := range m.Files {
		if filepath.ToSlash(strings.TrimSpace(fd.Path)) == cleanRel {
			return filepath.Join(dir, filepath.FromSlash(cleanRel)), nil
		}
	}
	return "", fmt.Errorf("packs: archivo %q no declarado en pack.json verificado de %s", cleanRel, spec.ID)
}
