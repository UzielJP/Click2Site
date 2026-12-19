# Política de Paquetes Opcionales y Dependencias de Terceros (PL-13 / Paso 9)

Esta política regula la inclusión de librerías JavaScript o módulos WebAssembly de terceros en **Suiso** (Regla R7, Hito 7 · PL-13 y Paso 9).

---

## 1. Reglas obligatorias

1. **Cero CDN:** Ninguna plantilla, visor ni pantalla carga scripts, estilos ni módulos WASM desde URLs externas.
2. **Motor Go 100 % stdlib:** El motor (`cmd/suiso`, `internal/*`) y el servidor UI (`ui/*`) siguen sin dependencias externas en `go.mod`.
3. **Librerías frontend vendoreadas bajo aprobación explícita (`ui/app/frontend/vendor/` + `mobile/www/shared/vendor/`):**
   - Versiones fijas con licencia permisiva (Apache-2.0 / MIT), carga perezosa (`vendor-loader.js`) solo al abrir el formato correspondiente y hashes SHA-256 registrados en `ui/app/frontend/vendor/MANIFEST.json`.
4. **Paquetes pesados opcionales incluidos de fábrica (`packs/` + `internal/packs`):**
   - Los 8 paquetes pesados vienen preempaquetados fuera del binario Go en `packs/<id>@<version>/` (y admiten actualizaciones/overrides en `<stateDir>/packs/<id>@<version>/`), **desactivados por defecto (`enabled: false`, 0 MB de RAM al iniciar)** y autenticados criptográficamente con **Ed25519** (`packs/factory-pubkey.txt`) + **SHA-256** de cada archivo antes de habilitarse o servirse (`403 pack_disabled` si están desactivados).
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
| **Chart.js** (`chart.js`) | `chart.umd.min.js` | `4.6.3` | `MIT` | `217 KiB` | Gráficos embebidos en diapositivas `.pptx` requeridos por `PptxViewJS` |
| **PptxViewJS** (`pptxviewjs`) | `PptxViewJS.min.js` | `1.2.0` | `MIT` | `685 KiB` | Renderizado Canvas fiel de `.pptx` (masters, layouts, formas, degradados, tablas, gráficos). Se removió el fallback `cdnjs` para política cero-CDN |
| **libarchive.js** | `libarchive.js`, `worker-bundle.js`, `libarchive.wasm` | `2.0.2` | `MIT` / `BSD-2-Clause` | `1,02 MiB` | Lectura y extracción offline en WASM de `.cbr` (RAR/7z), `.cb7`, `.rar`, `.7z`, `.xz` en PC y Android sin `unrar`/`7z` del sistema |
| **pdf-lib** | `pdf-lib.min.js` | `1.17.1` | `MIT` | `513 KiB` | Reordenar páginas, extraer selección, rotar, agregar anotaciones/notas y guardar copia nueva de `.pdf` sin sobrescribir el original |
| **epub.js** (`epubjs`) | `epub.min.js` | `0.3.93` | `BSD-2-Clause` | `218 KiB` | Lectura real de `.epub` con CSS, tipografía, capítulos, índice (TOC), temas Claro/Sepia/Oscuro y aislamiento sin scripts (`allowScriptedContent: false`) |
| **Three.js** (`three`) | `three.min.js`, `three-orbit-controls.js`, `three-gltf-loader.js`, `three-stl-loader.js`, `three-obj-loader.js` | `0.147.0` | `MIT` | `751 KiB` | Visor WebGL 3D real para `.glb`/`.gltf`/`.stl`/`.obj` con PBR, luces, sombras, malla y OrbitControls. Se fijó `0.147.0` por ser la última serie oficial con bundle clásico minificado sin bundler ni importmap (3× más liviano que ESM sin minificar) |
| **heic2any** | `heic2any.min.js` | `0.0.4` | `MIT` | `1,29 MiB` | Decodificación offline de fotos `.heic`/`.heif` en Web Worker local |
| **pako** | `pako_inflate.min.js` | `2.1.0` | `MIT AND Zlib` | `21 KiB` | Descompresión Deflate requerida por `utif2` para archivos TIFF comprimidos |
| **utif2** (`UTIF.js`) | `utif.js` | `4.1.0` | `MIT` | `93 KiB` | Decodificación offline multipágina de imágenes `.tif`/`.tiff` |
| **ag-psd** | `ag-psd.bundle.js` | `34.2.8` | `MIT` | `988 KiB` | Decodificación offline de documentos Photoshop `.psd` con vista compuesta y listado de capas |

**Total combinado vendoreado:** `~8,80 MiB` sin comprimir (`~2,9 MiB` comprimido dentro del instalador/APK). Carga 100 % perezosa bajo demanda en `vendor-loader.js`.

---

## 3. Paquetes Opcionales Pesados Incluidos de Fábrica (`packs/`, desactivados por defecto, firmados Ed25519)

Todos los paquetes pesados viven **fuera del binario principal Go** en `packs/<id>@<version>/` (instalador de PC y APK Android comparten la misma carpeta, nunca `go:embed`), arrancan **desactivados por defecto (`enabled: false`, 0 MB de RAM al iniciar)** y se activan/desactivan desde el *Centro de Packs* sin descargas externas ni CDN. Cada paquete incluye `manifest.json` firmado con **Ed25519** (`packs/factory-pubkey.txt`), compatibilidad `minEngine: "1.0.0"`, lista de revocación `revokedVersions` y checksum **SHA-256** exacto de cada archivo, con aislamiento HTTP (`X-Content-Type-Options: nosniff`, `Content-Security-Policy` sin orígenes externos y `COOP`/`COEP` cuando `needsCrossOriginIsolation: true`). Siguen soportándose actualizaciones firmadas e importación de `.zip` offline con rollback en `<stateDir>/packs/`.

| ID (`packs/`) | Librería(s) y versiones fijas | Versión pack | Licencia | Archivos | Tamaño real en disco | RAM Android est. | COOP/COEP |
|---|---|---:|---|---|---:|---:|---|
| `ocr-studio` | **tesseract.js** `5.1.1` + **tesseract.js-core** `5.1.1` + **@tesseract.js-data/spa** & **eng** `1.0.0` (`4.0.0_best_int`; sin fallback `jsdelivr`) | `5.1.1` | `Apache-2.0` | `tesseract.min.js`, `worker.min.js`, `tesseract-core-simd-lstm.wasm.js`, `tesseract-core-lstm.wasm.js`, `lang-data/spa.traineddata.gz`, `lang-data/eng.traineddata.gz` | `12,51 MiB` (`13,12 MB`) | `~120 MB` | No |
| `media-studio` | **@ffmpeg/ffmpeg** `0.12.10` + **@ffmpeg/util** `0.12.1` + **@ffmpeg/core** `0.12.6` monohilo (sin fallback `unpkg`) + puente PC `ffmpeg` | `0.12.10` | `MIT AND LGPL-2.1` *(externo)* | `ffmpeg.min.js`, `ffmpeg-worker.js`, `ffmpeg-core.js`, `ffmpeg-core.wasm` | `30,76 MiB` (`32,25 MB`) | `~256 MB` | Sí |
| `audio-studio` | **wavesurfer.js** `7.8.11` (core + plugin Regions) | `7.8.11` | `BSD-3-Clause` | `wavesurfer.min.js`, `regions.min.js` | `40 KiB` (`0,04 MiB`) | `~64 MB` | No |
| `code-studio` | **CodeMirror 6** (`codemirror@6.0.1` + 11 modos de lenguaje incl. JS/TS/HTML/CSS/JSON/MD/Python/SQL/XML/C++/Go + `theme-one-dark`) | `6.0.1` | `MIT` | `codemirror.bundle.js` | `831 KiB` (`0,81 MiB`) | `~55 MB` | No |
| `web-studio` | **GrapesJS** `0.22.5` (sin fallback `cdnjs` Font Awesome) | `0.22.5` | `BSD-3-Clause` | `grapes.min.js`, `grapes.min.css` | `1,06 MiB` (`1,12 MB`) | `~110 MB` | No |
| `diagram-studio` | **Mermaid** `11.4.1` + **Fabric.js** `6.5.4` + **Rough.js** `4.6.6` *(bocetos estilo Excalidraw con import/export `.excalidraw` JSON sin React 18)* | `11.4.1` | `MIT` | `mermaid.min.js`, `fabric.min.js`, `rough.min.js` | `2,78 MiB` (`2,91 MB`) | `~150 MB` | No |
| `collab-yjs` | **Yjs** `13.6.20` | `13.6.20` | `MIT` | `yjs.bundle.js` | `83 KiB` (`0,08 MiB`) | `~48 MB` | No |
| `office-wasm` | **zetajs** `1.1.0` (`MIT`) + **LibreOffice WebAssembly / ZetaOffice** (`soffice.wasm.br` `34,60 MiB` + `soffice.data.br` `15,15 MiB` precomprimidos Brotli) | `1.1.0` | `MPL-2.0` *(externo)* | `host.html`, `host.js`, `office_thread.js`, `zeta.js`, `soffice.js`, `soffice.data.js.metadata`, `soffice.wasm.br`, `soffice.data.br` | `50,83 MiB` (`53,30 MB`) | `~384 MB` | Sí |

**Total combinado de los 8 packs de fábrica en `packs/`:** `98,87 MiB` en disco (`~72,8 MB` comprimidos en el instalador/APK; **0 MB de RAM al iniciar** porque todos vienen desactivados por defecto).

Clave pública Ed25519 de fábrica: `packs/factory-pubkey.txt`. Herramienta offline de empaquetado y firma Ed25519: `scripts/build-pack.go` (`go run scripts/build-pack.go -mode keygen|build|verify`).
