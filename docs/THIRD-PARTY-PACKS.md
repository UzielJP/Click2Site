# Política de Paquetes Opcionales y Dependencias de Terceros (PL-13 / Paso 9)

Esta política regula la inclusión de librerías JavaScript o módulos WebAssembly de terceros en **Suiso** (Regla R7, Hito 7 · PL-13 y Paso 9).

---

## 1. Reglas obligatorias

1. **Cero CDN:** Ninguna plantilla, visor ni pantalla carga scripts, estilos ni módulos WASM desde URLs externas.
2. **Motor Go 100 % stdlib:** El motor (`cmd/suiso`, `internal/*`) y el servidor UI (`ui/*`) siguen sin dependencias externas en `go.mod`.
3. **Librerías frontend vendoreadas bajo aprobación explícita (`ui/app/frontend/vendor/` + `mobile/www/shared/vendor/`):**
   - Versiones fijas con licencia permisiva (Apache-2.0 / MIT), carga perezosa (`vendor-loader.js`) solo al abrir el formato correspondiente y hashes SHA-256 registrados en `ui/app/frontend/vendor/MANIFEST.json`.
4. **Paquetes pesados opcionales (`internal/packs`):**
   - Los paquetes pesados (`Tesseract.js` OCR y `ffmpeg.wasm`) siguen viviendo fuera del binario en `<stateDir>/packs/<id>@<version>/` con verificación criptográfica SHA-256 (`packs.VerifyPackDir()`) antes de servirse en `GET /explorer/packs/file`.
5. **Licencias y atribución:** Todas las atribuciones constan en [NOTICE](../NOTICE).

---

## 2. Librerías de Visores Empaquetadas Offline (Aprobadas)

| Librería | Archivo(s) | Versión fija | Licencia | Tamaño crudo | Función |
|---|---|---:|---|---:|---|
| **PDF.js** (`pdfjs-dist`) | `pdf.min.js`, `pdf.worker.min.js` | `3.11.174` | `Apache-2.0` | `1,34 MiB` | Renderizado PDF real en Canvas en Android WebView y PC con zoom, páginas y búsqueda |
| **JSZip** | `jszip.min.js` | `3.10.1` | `MIT` | `95 KiB` | Descompresión en navegador requerida por `docx-preview` |
| **docx-preview** | `docx-preview.min.js` | `0.3.3` | `Apache-2.0` | `71 KiB` | Renderizado fiel de documentos Word `.docx` (tablas, estilos, imágenes, márgenes) |
| **SheetJS Community** (`xlsx`) | `xlsx.full.min.js` | `0.20.3` | `Apache-2.0` | `930 KiB` | Lectura completa de `.xlsx`, `.xls`, `.ods`, `.xlsm`, `.xlsb` con fechas, fusiones y pestañas |
| **sql.js** | `sql-wasm.js`, `sql-wasm.wasm` | `1.12.0` | `MIT` | `685 KiB` | Exploración real de tablas y consultas SQL de solo lectura sobre `.sqlite`/`.sqlite3`/`.db` |

**Total combinado vendoreado:** `~3,08 MiB` sin comprimir (`~1,1 MiB` comprimido dentro del instalador/APK).

---

## 3. Paquetes Opcionales Pesados (PL-13 / Etapa 3, firmados Ed25519 bajo demanda en `<stateDir>/packs/`)

Todos los paquetes pesados viven **fuera del binario principal**, se instalan únicamente con confirmación explícita del usuario (`confirm: true`) o mediante importación offline de un `.zip` firmado, verifican firma **Ed25519** (`packs-index.json` + `manifest.json`), compatibilidad `minEngine`, lista de revocación `revokedVersions` y checksum **SHA-256** de cada archivo antes de activar la versión side-by-side (`<stateDir>/packs/<id>@<version>/`) con rollback instantáneo y aislamiento HTTP (`X-Content-Type-Options: nosniff`, `Content-Security-Policy` sin orígenes externos y `COOP`/`COEP` cuando `needsCrossOriginIsolation: true`).

| ID (`internal/packs`) | Librería(s) | Versión fija | Licencia | Función | Tamaño est. | RAM Android est. | COOP/COEP |
|---|---|---:|---|---|---:|---:|---|
| `ocr-studio` | **Tesseract.js** (`spa` + `eng`) | `5.1.1` | `Apache-2.0` | OCR local sobre imágenes y PDFs sin IA ni nube | `~14 MB` | `~120 MB` | No |
| `media-studio` | **@ffmpeg/ffmpeg** + **@ffmpeg/core** + puente PC `ffmpeg` | `0.12.10` | `MIT AND LGPL-2.1` *(externo)* | Recorte, audio, GIF, compresión y conversión local (híbrido WASM/nativo PC) | `~31 MB` | `~256 MB` | Sí |
| `audio-studio` | **wavesurfer.js** | `7.8.11` | `BSD-3-Clause` | Forma de onda y recorte de regiones de audio | `~1 MB` | `~64 MB` | No |
| `code-studio` | **CodeMirror 6** | `6.0.1` | `MIT` | Resaltado de sintaxis, búsqueda y vista previa aislada | `~2 MB` | `~55 MB` | No |
| `web-studio` | **GrapesJS** | `0.22.5` | `BSD-3-Clause` | Editor visual drag & drop sobre sitios Suiso respetando `custom.css` e historial | `~4 MB` | `~110 MB` | No |
| `diagram-studio` | **Mermaid** + **Fabric.js** + **Excalidraw** | `11.4.1` / `6.5.4` / `0.17.6` | `MIT` | Diagramas técnicos, lienzo vectorial y bocetos offline | `~12 MB` | `~150 MB` | No |
| `collab-yjs` | **Yjs** | `13.6.20` | `MIT` | Markdown, Kanban y Pizarra simultáneos vía relé Yjs en Go stdlib | `~1 MB` | `~48 MB` | No |
| `office-wasm` | **zetajs** (LibreOffice WASM) | `1.1.0` | `MPL-2.0` *(externo)* | Apertura completa de `.pub`/`.doc`/`.ppt`/`.odp` sin LibreOffice local *(advierte ~70 MB y alta RAM en teléfonos)* | `~70 MB` | `~384 MB` | Sí |

Herramienta offline de empaquetado y firma Ed25519: `scripts/build-pack.go` (`go run scripts/build-pack.go -mode keygen|build|verify`).
