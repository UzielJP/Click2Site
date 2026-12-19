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

## 3. Paquetes Opcionales Pesados (PL-13, bajo demanda en `<stateDir>/packs/`)

| ID (`internal/packs`) | Librería | Versión fija | Licencia | Función | Presupuesto instalador | Presupuesto RAM Android | Estado |
|---|---|---:|---|---|---:|---:|---|
| `tesseractjs` | **Tesseract.js** | `5.1.1` | `Apache-2.0` | OCR local sin nube ni IA | ≤ 14 MiB *(con `spa`/`eng`)* | ≤ 95 MiB | Framework + verificador SHA-256 listo; descarga externa bajo demanda |
| `ffmpegwasm` | **ffmpeg.wasm** | `0.12.10` | `LGPL-2.1` *(externo)* | Conversión local de video/audio en WebAssembly | ≤ 15 MiB | ≤ 140 MiB | Framework + verificador SHA-256 listo; descarga externa bajo demanda |
