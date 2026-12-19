package packs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// OfficialPackSpec define un módulo pesado opcional oficial en orden de catálogo,
// con versión fija pineada, licencia verificada PL-13, atribución para NOTICE,
// capacidades, aislamiento COOP/COEP y presupuestos honestos de tamaño y RAM Android.
// Jamás carga código desde un CDN.
type OfficialPackSpec struct {
	Order                     int      `json:"order"`
	ID                        string   `json:"id"`
	DisplayName               string   `json:"displayName"`
	Purpose                   string   `json:"purpose"`
	Category                  string   `json:"category"`
	PinnedVersion             string   `json:"pinnedVersion"`
	Packages                  []string `json:"packages,omitempty"`
	License                   string   `json:"license"`
	Attribution               string   `json:"attribution"`
	Optional                  bool     `json:"optional"`
	EntryFile                 string   `json:"entryFile"`
	EstimatedSizeMB           int      `json:"estimatedSizeMb"`
	MaxInstallerBudgetMB      int      `json:"maxInstallerBudgetMb"`
	MaxAndroidRAMMB           int      `json:"maxAndroidRamMb"`
	Capabilities              []string `json:"capabilities,omitempty"`
	NeedsCrossOriginIsolation bool     `json:"needsCrossOriginIsolation"`
	NativeBridge              string   `json:"nativeBridge,omitempty"`
	MinEngine                 string   `json:"minEngine,omitempty"`
	Warnings                  []string `json:"warnings,omitempty"`
}

// PackStatus informa el estado verificado en disco de un paquete opcional
// (ya sea incluido de fábrica en <bundledDir>/ o instalado por el usuario en <stateDir>/packs/).
type PackStatus struct {
	OfficialPackSpec
	PackDir          string `json:"packDir"`
	Installed        bool   `json:"installed"`
	Bundled          bool   `json:"bundled"`
	Enabled          bool   `json:"enabled"`
	Verified         bool   `json:"verified"`
	InstalledVersion string `json:"installedVersion,omitempty"`
	PreviousVersion  string `json:"previousVersion,omitempty"`
	CanRollback      bool   `json:"canRollback,omitempty"`
	TotalBytes       int64  `json:"totalBytes,omitempty"`
	FileCount        int    `json:"fileCount,omitempty"`
	Revoked          bool   `json:"revoked,omitempty"`
	RevokedReason    string `json:"revokedReason,omitempty"`
	VerifyError      string `json:"verifyError,omitempty"`
	OfflineNote      string `json:"offlineNote,omitempty"`
}

// OfficialOptionalPacks devuelve los 8 paquetes pesados opcionales oficiales de Etapa 3
// con versiones pineadas, licencias verificadas y presupuestos honestos de tamaño/RAM.
func OfficialOptionalPacks() []OfficialPackSpec {
	return []OfficialPackSpec{
		{
			Order:                     1,
			ID:                        "ocr-studio",
			DisplayName:               "OCR Studio (Tesseract.js)",
			Purpose:                   "Reconocimiento óptico de texto offline en español e inglés sobre imágenes y PDFs escaneados sin IA ni nube",
			Category:                  "ocr",
			PinnedVersion:             "5.1.1",
			Packages:                  []string{"tesseract.js@5.1.1", "tessdata-spa", "tessdata-eng"},
			License:                   "Apache-2.0",
			Attribution:               "Tesseract.js 5.1.1 & Tesseract OCR (spa/eng) — Apache-2.0",
			Optional:                  true,
			EntryFile:                 "tesseract.min.js",
			EstimatedSizeMB:           13,
			MaxInstallerBudgetMB:      20,
			MaxAndroidRAMMB:           120,
			Capabilities:              []string{"ocr-image", "ocr-pdf", "lang-spa", "lang-eng"},
			NeedsCrossOriginIsolation: false,
			MinEngine:                 "1.0.0",
		},
		{
			Order:                     2,
			ID:                        "media-studio",
			DisplayName:               "Media Studio (FFmpeg WASM + Híbrido PC)",
			Purpose:                   "Recorte, extracción de audio, GIF, compresión y conversión multimedia local con ffmpeg.wasm o FFmpeg nativo en PC",
			Category:                  "media",
			PinnedVersion:             "0.12.10",
			Packages:                  []string{"@ffmpeg/ffmpeg@0.12.10", "@ffmpeg/core@0.12.6"},
			License:                   "MIT AND LGPL-2.1",
			Attribution:               "@ffmpeg/ffmpeg 0.12.10 (MIT) + FFmpeg WebAssembly core (LGPL-2.1, paquete externo opcional)",
			Optional:                  true,
			EntryFile:                 "ffmpeg.min.js",
			EstimatedSizeMB:           31,
			MaxInstallerBudgetMB:      36,
			MaxAndroidRAMMB:           256,
			Capabilities:              []string{"video-trim", "extract-audio", "video-to-gif", "video-compress", "media-convert", "native-pc-ffmpeg"},
			NeedsCrossOriginIsolation: true,
			NativeBridge:              "ffmpeg",
			MinEngine:                 "1.0.0",
			Warnings: []string{
				"Requiere Cross-Origin Isolation (COOP/COEP) para modo WASM multihilo; en PC usa automáticamente FFmpeg nativo si está instalado.",
			},
		},
		{
			Order:                     3,
			ID:                        "audio-studio",
			DisplayName:               "Audio Studio (WaveSurfer.js)",
			Purpose:                   "Visualización de forma de onda, marcadores y recorte preciso de regiones de audio sin subir archivos",
			Category:                  "audio",
			PinnedVersion:             "7.8.11",
			Packages:                  []string{"wavesurfer.js@7.8.11"},
			License:                   "BSD-3-Clause",
			Attribution:               "wavesurfer.js 7.8.11 — katspaugh and contributors (BSD-3-Clause)",
			Optional:                  true,
			EntryFile:                 "wavesurfer.min.js",
			EstimatedSizeMB:           1,
			MaxInstallerBudgetMB:      4,
			MaxAndroidRAMMB:           64,
			Capabilities:              []string{"audio-waveform", "region-cut", "audio-markers", "wav-export"},
			NeedsCrossOriginIsolation: false,
			MinEngine:                 "1.0.0",
		},
		{
			Order:                     4,
			ID:                        "code-studio",
			DisplayName:               "Code Studio (CodeMirror 6)",
			Purpose:                   "Editor de código con resaltado de sintaxis, búsqueda/reemplazo y vista previa aislada en sandbox",
			Category:                  "code",
			PinnedVersion:             "6.0.1",
			Packages:                  []string{"codemirror@6.0.1"},
			License:                   "MIT",
			Attribution:               "CodeMirror 6 (6.0.1) — Marijn Haverbeke and contributors (MIT)",
			Optional:                  true,
			EntryFile:                 "codemirror.bundle.js",
			EstimatedSizeMB:           2,
			MaxInstallerBudgetMB:      6,
			MaxAndroidRAMMB:           55,
			Capabilities:              []string{"syntax-highlight", "search-replace", "code-folding", "isolated-preview"},
			NeedsCrossOriginIsolation: false,
			MinEngine:                 "1.0.0",
		},
		{
			Order:                     5,
			ID:                        "web-studio",
			DisplayName:               "Web Studio Nivel 2 (GrapesJS)",
			Purpose:                   "Editor visual arrastrar y soltar de bloques web sobre sitios Suiso respetando custom.css e historial",
			Category:                  "web",
			PinnedVersion:             "0.22.5",
			Packages:                  []string{"grapesjs@0.22.5"},
			License:                   "BSD-3-Clause",
			Attribution:               "GrapesJS 0.22.5 — Artur Arseniev and contributors (BSD-3-Clause)",
			Optional:                  true,
			EntryFile:                 "grapes.min.js",
			EstimatedSizeMB:           2,
			MaxInstallerBudgetMB:      10,
			MaxAndroidRAMMB:           110,
			Capabilities:              []string{"drag-drop-blocks", "custom-css-safe", "site-history-backup", "responsive-preview"},
			NeedsCrossOriginIsolation: false,
			MinEngine:                 "1.0.0",
		},
		{
			Order:                     6,
			ID:                        "diagram-studio",
			DisplayName:               "Diagram Studio (Mermaid + Fabric + Excalidraw)",
			Purpose:                   "Diagramas técnicos con Mermaid, lienzo vectorial con Fabric.js y bocetos libres con Excalidraw 100% offline",
			Category:                  "diagram",
			PinnedVersion:             "11.4.1",
			Packages:                  []string{"mermaid@11.4.1", "fabric@6.5.4", "roughjs@4.6.6"},
			License:                   "MIT",
			Attribution:               "Mermaid 11.4.1 (MIT) + Fabric.js 6.5.4 (MIT) + Rough.js 4.6.6 (MIT)",
			Optional:                  true,
			EntryFile:                 "mermaid.min.js",
			EstimatedSizeMB:           3,
			MaxInstallerBudgetMB:      18,
			MaxAndroidRAMMB:           150,
			Capabilities:              []string{"mermaid-diagrams", "fabric-canvas", "excalidraw-sketch", "svg-png-export"},
			NeedsCrossOriginIsolation: false,
			MinEngine:                 "1.0.0",
		},
		{
			Order:                     7,
			ID:                        "collab-yjs",
			DisplayName:               "Collab Studio (Yjs CRDT)",
			Purpose:                   "Edición simultánea local de Markdown, Kanban y Pizarra mediante el relé Yjs en Go stdlib sin nube",
			Category:                  "collab",
			PinnedVersion:             "13.6.20",
			Packages:                  []string{"yjs@13.6.20"},
			License:                   "MIT",
			Attribution:               "Yjs 13.6.20 — Kevin Jahns and contributors (MIT)",
			Optional:                  true,
			EntryFile:                 "yjs.bundle.js",
			EstimatedSizeMB:           1,
			MaxInstallerBudgetMB:      4,
			MaxAndroidRAMMB:           48,
			Capabilities:              []string{"collab-markdown", "collab-kanban", "collab-whiteboard", "yjs-relay"},
			NeedsCrossOriginIsolation: false,
			MinEngine:                 "1.0.0",
		},
		{
			Order:                     8,
			ID:                        "office-wasm",
			DisplayName:               "Office WASM (zetajs / LibreOffice WebAssembly)",
			Purpose:                   "Apertura completa de .pub, .doc, .ppt y .odp en WebAssembly sin instalar LibreOffice en el equipo",
			Category:                  "office",
			PinnedVersion:             "1.1.0",
			Packages:                  []string{"zetajs@1.1.0", "libreoffice-wasm"},
			License:                   "MPL-2.0",
			Attribution:               "zetajs / LibreOffice WebAssembly (MPL-2.0, paquete externo opcional)",
			Optional:                  true,
			EntryFile:                 "host.html",
			EstimatedSizeMB:           51,
			MaxInstallerBudgetMB:      95,
			MaxAndroidRAMMB:           384,
			Capabilities:              []string{"office-pub", "office-doc", "office-ppt", "office-odp", "office-wasm"},
			NeedsCrossOriginIsolation: true,
			MinEngine:                 "1.0.0",
			Warnings: []string{
				"Paquete pesado (~51 MB comprimido en Brotli) y alto uso de RAM (~384 MB en teléfonos). En PC preferí LibreOffice local si ya lo tenés instalado; requiere COOP/COEP.",
			},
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

// PackVersionDir devuelve <stateDir>/packs/<id>@<version>.
func PackVersionDir(stateDir, id, version string) string {
	return filepath.Join(stateDir, "packs", id+"@"+version)
}

// InspectInstalledPacks verifica en disco cada uno de los paquetes oficiales sin red.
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
			st.OfflineNote = fmt.Sprintf("Módulo opcional %s no instalado. Instalalo con confirmación o importá su .zip firmado offline (cero CDN).", spec.DisplayName)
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
			st.VerifyError = fmt.Sprintf("manifiesto (%s@%s) no coincide con la versión fija esperada (%s@%s)", m.ID, m.Version, spec.ID, spec.PinnedVersion)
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
		st.InstalledVersion = m.Version
		st.TotalBytes = total
		st.FileCount = len(m.Files)
		out = append(out, st)
	}
	return out
}

// ResolveVerifiedPackFile verifica criptográficamente el paquete completo en stateDir
// y devuelve la ruta absoluta en disco del archivo solicitado solo si figura en el manifiesto.
func ResolveVerifiedPackFile(stateDir, packID, relFile string) (string, error) {
	spec, ok := FindOfficialPack(packID)
	if !ok {
		return "", fmt.Errorf("packs: paquete opcional desconocido %q", packID)
	}
	cleanRel, err := cleanPackRelPath(relFile)
	if err != nil {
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
	return "", fmt.Errorf("packs: archivo %q no declarado en manifiesto verificado de %s", cleanRel, spec.ID)
}
