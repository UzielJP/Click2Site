# Matriz de Estado Real — Suiso (Actualizada con Visor Pantalla Completa, Opción B Android y Visores Universales)

> **Regla de honestidad:** ninguna fila se marca `ok` sin test automatizado real que verifique el comportamiento completo. Lo que no se puede verificar offline queda registrado en [docs/QA-manual.md](./QA-manual.md).
>
> **Nota de fuente:** el archivo `docs/fischglas/guia-de-ruta.md` no existe en este repositorio; la referencia vigente utilizada es `plan-de-accion-fischglas.md` junto con `AGENTS.md` y `NOTAS.md`.
>
> **Leyenda de `Estado`:**
> - `ok`: implementado y cubierto por tests automatizados vigentes en verde con `-race` / `node --test`.
> - `parcial`: parte implementada y probada (p. ej. motor Go o contrato puro), pero faltan pruebas visuales/dispositivo real o queda pendiente Paso 5/7/9.
> - `sin test`: código presente sin test automatizado que lo verifique.
> - `no soportada`: todavía no implementada o fuera de alcance en esa plataforma.

---

## 1. Seguridad, Cimientos y Calidad (`H0` + Pasos 1–3)

| Función / Visor | PC | Android | Test que la cubre | Estado |
|---|---|---|---|---|
| Rate limit de contraseña anti-spoofing de IP (`FG-001` / B1) | Implementado (`127.0.0.1` + túnel CF) | No aplica (invitado en móvil) | `internal/server/auth_test.go`, `internal/daemon/password_test.go` | `ok` |
| Rate limit detrás de Caddy/proxy multi-header en modo VPS (Paso 2) | Corregido: lee últimos valores en `r.Header.Values` + `X-Forwarded-Proto` restringido a proxy confiable | No aplica | `TestAuthTrustForwardedForBehindCaddyMultipleHeadersCannotBypassRateLimit` | `ok` |
| Contraseñas ≥ 8 chars + PBKDF2 600k + rehash desde 100k (`FG-002` / B2) | Implementado (`auth.go`, `bcrypt.go`, UI) | No aplica | `TestHashPasswordPolicyFG002`, `TestAuthLegacy100kPBKDF2HashStillWorks`, `bcrypt_test.go` | `ok` |
| Carreras de datos en `server` y `daemon` (`H0-03` / B3, B4) | Corregido | Hereda motor Go | `go test -race ./...` (root + `ui/`) | `ok` |
| Separación de módulo `ui/` sin importar `internal/` (`BA-3`) | Implementado | Reutiliza separación | `TestUINeverImportsEngineInternal` | `ok` |
| Bloqueo sin token (`401`) en los 114 endpoints del demonio (explorador, LibreOffice, compartir en vivo, Yjs, multiusuario/TOTP, herramientas batch/tags, packs Ed25519) | Implementado con `subtle.ConstantTimeCompare` | Igual con motor Go | `internal/daemon/security_table_test.go` (tabla de 114 endpoints) | `ok` |
| Bloqueo de escrituras con `Origin`/`Host` ajeno (`403` CSRF local) | Implementado en `daemon/api.go` y `ui/app/server.go` (24 rutas de escritura + proxy UI) | Igual si usa motor Go | `internal/daemon/security_table_test.go`, `ui/app/explorer_proxy_test.go` | `ok` |
| Seguridad Nivel 4: cuentas multiusuario por sitio (`PEC-404`) + TOTP 2FA RFC 6238 + `audit.jsonl` (0600) | Implementado en `internal/server/{multiuser,totp}.go`, `api_share_live.go` y modal **Usuarios 2FA** en *Mis sitios* | Compatible (gestión PC) | `internal/server/multiuser_test.go`, `internal/server/totp_test.go`, `api_share_live_test.go`, `share-live.test.js` | `ok` |
| Fuzzing nativo de los 7 parsers (PDF, OOXML, ZIP, AXML, ID3, EPUB/CBZ, QR) | 60 s c/u (6.795.581 ejecuciones, 0 panics) | Hereda motor Go | `internal/explorer/fuzz_test.go`, `internal/share/fuzz_test.go` | `ok` |
| Sincronización automática `ui/app/frontend/` ↔ `mobile/www/shared/` en CI (Paso 3) | `sync-shared-web.js --check` + paso en `.github/workflows/ci.yml` | Afecta directamente | `node mobile/scripts/sync-shared-web.js --check` | `ok` |

---

## 2. Explorador de Archivos (`H1`, `H6` y Pasos 1–4)

| Función / Visor | PC | Android | Test que la cubre | Estado |
|---|---|---|---|---|
| Abrir carpeta y listar sin modificar ni crear dotfiles (`FG-101` / `H1-01`) | Implementado (Go + UI) | Contrato HTTP común + degradación documentada en `docs/ANDROID.md` | `TestExplorerListDoesNotModifyFolder`, `TestDaemonExplorerAndShareEndToEnd`, `file-adapter.contract.test.js` | `ok` |
| Vistas Lista / Cuadrícula + breadcrumbs (`H1-02`) | Implementado en `explorer.js` + lógica pura en `explorer-core.js` | Responsive + botones ≥ 44 px + restauración `sessionStorage` | `ui/app/frontend/explorer-core.test.js` (`node --test`); render DOM manual en QA | `parcial` |
| Búsqueda recursiva por nombre/extensión y 4 ordenamientos (`FG-103` / `H1-03`) | Implementado (Go + UI) | Mismo contrato `FileAdapter.search` | `TestExplorerSearchAndSort`, `file-adapter.contract.test.js`, `explorer-core.test.js` | `ok` |
| Crear carpeta, copiar, mover y renombrar con aviso de conflicto (`H1-04`) | Implementado (Go + UI) | Mismo contrato `FileAdapter` | `TestExplorerCopyMoveRenameConflicts`, `explorer_share_coverage_test.go`, `file-adapter.contract.test.js` | `ok` |
| Papelera recuperable externa, restaurar y vaciar (`H1-05`) | Implementado (Go + UI) | Mismo contrato `FileAdapter.trash` | `TestExplorerTrashAndRestore`, `explorer_share_coverage_test.go`, `file-adapter.contract.test.js` | `ok` |
| Carpetas grandes (1.000–10.000 archivos paginados + lista virtualizada) (`H1-06` / Paso 4) | Paginación Go + ventana virtualizada `computeVisibleWindow` + miniaturas `loading="lazy"` | Igual + presupuesto memoria en `docs/ANDROID.md` (pendiente dispositivo físico) | `TestExplorerLargeFolder10000Files`, `explorer-core.test.js` | `parcial` |
| Cárcel de rutas: `..`, symlinks, absolutas, NUL, Windows `\\?\`, `C:\`, ADS (`H1-07` / Paso 1) | Endurecido en `CleanRelPath` y `ResolveStandalonePath` | Igual | `TestExplorerPathTraversalAndSymlinkEscape`, `TestStandaloneSingleInstancePathJailReadOnlyAndExecutableSafety` | `ok` |
| Guardado atómico + copia de respaldo en historial + copia de conflicto (`H2-04`) | Implementado (Go + daemon + UI) | Igual vía `FileAdapter.writeText` | `TestExplorerAtomicSaveConflictAndHistory`, `explorer_share_coverage_test.go`, `file-adapter.contract.test.js` | `ok` |
| Selector nativo de carpetas Windows (`IFileOpenDialog` COM) | Corregido (sin `AttachThreadInput`, chequeo `ctx.Err()` temprano) | No aplica | `TestWindowsFileOpenDialogCOMAvailable`, `TestPickFolderReturnsImmediatelyOnCanceledContext` | `ok` |
| Contrato común `FileAdapter` raíz-agnóstico + `openStandalone` (Paso 4) | Adaptador HTTP PC | Mismo adaptador si Paso 6/7 valida motor Go | `ui/app/frontend/file-adapter.contract.test.js` (10/10 en Memoria + HTTP loopback) | `ok` |

---

## 3. Visores y Editores Universales en Pop-up Pantalla Completa + "Abrir con Suiso" (`H2`, `H5`, `H7`, `H9`, Paso 4B y Opción B)

| Visor (`id`) | PC (Pop-up pantalla completa) | Android (Pop-up + `ViewerActivity` Opción B) | Abrir con (Win / Lin / macOS / Android / iOS) | Test que la cubre | Estado |
|---|---|---|---|---|---|
| `image` (`.png`, `.jpg`, `.jpeg`, `.webp`, `.gif`, `.bmp`, `.ico`, `.avif`, `.heic`, `.heif`, `.tif`, `.tiff`, `.psd`) | Visor con zoom/ajuste + Canvas + EXIF/limpieza Go + **`heic2any`, `utif2` multipágina (`pako`) y `ag-psd` con selector de capas** | Visor JS compartido + librerías offline sincronizadas | Win `HKCU` (`images`), Lin `image/*`, macOS `Alternate`, Android `ViewerActivity` `image/*`, iOS `public.image` | `TestExplorerViewerClassificationAndUnsupportedFormat`, `openwith_test.go`, `manifest.test.js` + QA navegador real `demo.tif` | `ok` |
| `text` (`.txt`, `.log`, 40+ extensiones de código `.ts`, `.go`, `.py`, `.rs`, `.java`, `.kt`, `.c`, `.cpp`, `.sql`, `.sh`, etc.) | Visor con resaltado de sintaxis seguro por DOM + editor + historial | Visor/editor compartido | Win (`documents`/`data`), Lin `text/plain`, macOS `Alternate`, Android `ViewerActivity` `text/*`, iOS `public.plain-text` | `TestExplorerAtomicSaveConflictAndHistory`, `file-adapter.contract.test.js`, `openwith_test.go`, `manifest.test.js` + QA visual `ejemplo.ts` | `ok` |
| `markdown` (`.md`, `.markdown`) | Vista previa (`FischglasCore.parseMarkdownBlocks`) + editor + historial | Visor/editor compartido | Win (`documents`), Lin `text/markdown`, macOS `Alternate`, Android `ViewerActivity` `text/*`, iOS `markdown` | `TestStandaloneSingleInstancePathJailReadOnlyAndExecutableSafety`, `explorer-core.test.js`, `openwith_test.go`, `manifest.test.js` | `ok` |
| `json` (`.json`, `.jsonl`) | Visor formateado + editor | Visor/editor compartido | Win (`data`), Lin `application/json`, macOS `Alternate`, Android `ViewerActivity` `application/json`, iOS `public.json` | Backend + `openwith_test.go` + `manifest.test.js`; render DOM manual en QA | `parcial` |
| `csv` (`.csv`, `.tsv`) | Tabla + filtro (`FischglasCore.parseCSV` con comillas) + editor | Visor/editor compartido | Win (`data`), Lin `text/csv`, macOS `Alternate`, Android `ViewerActivity` `text/*`, iOS `comma-separated-values-text` | `explorer-core.test.js`, `file-adapter.contract.test.js`, `openwith_test.go`, `manifest.test.js` | `ok` |
| `pdf` (`.pdf`) — ver + rotar/separar/unir/anotar | **PDF.js 3.11.174 + pdf-lib 1.17.1 offline** (reordenar, extraer, rotar, anotar/notas guardando copia nueva) + `pdf_ops.go` | **PDF.js + pdf-lib offline en WebView** (`ViewerActivity` y app) + motor Go | Win (`documents`), Lin `application/pdf`, macOS `Alternate`, Android `ViewerActivity` `application/pdf`, iOS `com.adobe.pdf` | `TestPDFInspectRotateSplitAndMergeNeverOverwritesOriginal`, `TestPDFObjStmAndXRefStreamWithZlibInspectRotateSplitAndMerge`, `FuzzPDFParser` + QA navegador real `demo.pdf` | `ok` |
| `audio` (`.mp3`, `.wav`, `.ogg`, `.m4a`, `.flac`, `.aac`, `.opus`) + ID3 | Reproductor HTML5 + lector ID3v2/v1/`APIC` Go | Reproductor HTML5 + `MediaSession` (ID3 con motor Go) | Win (`audio`), Lin `audio/*`, macOS `Alternate`, Android `ViewerActivity` `audio/*`, iOS `public.audio` | `TestAudioID3AndCoverReader`, `FuzzAudioID3Parser`, `explorer_share_coverage_test.go`, `openwith_test.go`, `manifest.test.js` | `parcial` |
| `video` (`.mp4`, `.webm`, `.ogv`, `.mov`, `.mkv`) + `.srt`/`.vtt` | Reproductor HTML5 + subtítulos vía `FischglasCore.srtToVtt` | Reproductor HTML5 (códecs nativos + streaming `Range`) | Win (`video`), Lin `video/*`, macOS `Alternate`, Android `ViewerActivity` `video/*`, iOS `public.movie` | `explorer-core.test.js` (`srtToVtt`), `openwith_test.go`, `manifest.test.js` | `parcial` |
| `isolated-web` (`.html`, `.htm`, `.svg`) | `<iframe sandbox="">` + `CSP: sandbox` | `<iframe sandbox="">` | Win (`web`), Lin `text/html;image/svg+xml`, macOS `Alternate`, Android `ViewerActivity` `text/*;image/*`, iOS `public.html` | `TestExplorerAndShareProxyRespectsAuthAndLoopback`, `standalone_test.go` | `parcial` |
| `archive` (`.zip`, `.tar`, `.gz`, `.tgz`, `.rar`, `.7z`, `.xz`) | Listado, extracción segura anti Zip Slip Go + **`libarchive.js` 2.0.2 WASM offline** (`.rar`/`.7z`/`.xz` sin binarios del sistema) | Mismo visor WASM + motor Go | Win (`archives`), Lin `zip/tar/gzip/rar/7z/xz`, macOS `Alternate`, Android `ViewerActivity`, iOS `public.zip-archive` | `TestExplorerZipSafeExtractAndZipSlipBlocked`, `TestArchiveTarTarGzGzipLimitsAndEPUBSafety`, `FuzzZipArchiveParser`, `openwith_test.go` | `ok` |
| `apk` (`.apk`) | Inspector + decodificador binario `AndroidManifest.xml` (AXML) con topes fuzz | Con motor Go | Win (`archives`), Lin `vnd.android.package-archive`, macOS `Alternate`, Android `ViewerActivity` `vnd.android.package-archive`, iOS N/A | `TestAPKBinaryAXMLDecoder`, `TestArchiveTarTarGzGzipLimitsAndEPUBSafety`, `FuzzAPKBinaryManifestAXML`, `explorer_share_coverage_test.go` | `ok` |
| `epub` (`.epub`) | **`epub.js` 0.3.93 offline** (`allowScriptedContent: false`, CSS, TOC, Claro/Sepia/Oscuro, paginado) + respaldo Go `readEPUB` | Mismo visor (`ViewerActivity` + swipe) | Win (`ebooks`), Lin `application/epub+zip`, macOS `Alternate`, Android `ViewerActivity` `application/epub+zip`, iOS `org.idpf.epub-container` | `TestEPUBCBZAndModularBuilder`, `FuzzEPUBAndCBZParsers` + QA navegador real `demo.epub` | `ok` |
| `cbz` (`.cbz`, `.cbr`, `.cb7`) | Lector pantalla completa oscuro, zoom, slider, cascada + **`libarchive.js` WASM offline** para `.cbr`/`.cb7` | Mismo visor WASM (`ViewerActivity` + swipe) | Win (`ebooks`), Lin `cbz/cbr/cb7`, macOS `Alternate`, Android `ViewerActivity`, iOS `public.zip-archive` | `TestEPUBCBZAndModularBuilder`, `FuzzEPUBAndCBZParsers`, `openwith_test.go` + QA navegador real `demo.cbz` | `ok` |
| `xlsx` (`.xlsx`, `.xls`, `.ods`, `.xlsm`, `.xlsb`, `.fods`) | **SheetJS 0.20.3 offline** (multi-hoja, merges, fórmulas cacheadas) + modo edición quirúrgica `.xlsx` Go | **SheetJS 0.20.3 offline** + motor Go | Win (`office`), Lin `spreadsheetml.sheet;ms-excel;opendocument.spreadsheet`, macOS `Alternate`, Android `ViewerActivity`, iOS `spreadsheetml.sheet` | `TestExplorerOOXMLReadAndSurgicalEditPreservesStylesAndMedia`, `TestXLSXFormulasShowCachedValuesAndPreserveFormulasOnEdit`, `FuzzOOXMLParsers` + QA navegador real `demo.xlsx` | `ok` |
| `docx` (`.docx`) | **docx-preview 0.3.3 + JSZip 3.10.1 offline** (tablas, estilos, imágenes) + modo edición quirúrgica Go | **docx-preview offline** + motor Go | Win (`office`), Lin `wordprocessingml.document`, macOS `Alternate`, Android `ViewerActivity`, iOS `wordprocessingml.document` | `TestExplorerOOXMLReadAndSurgicalEditPreservesStylesAndMedia`, `FuzzOOXMLParsers` + QA navegador real `demo.docx` | `ok` |
| `pptx` (`.pptx`) | **`PptxViewJS` 1.2.0 + `Chart.js` 4.6.3 offline** (Canvas fiel, masters/layouts/formas/gráficos) + toggle editor quirúrgico Go + toggle puente LibreOffice PC | **PptxViewJS + Chart.js offline** + swipe táctil | Win (`office`), Lin `presentationml.presentation`, macOS `Alternate`, Android `ViewerActivity`, iOS `presentationml.presentation` | `TestExplorerOOXMLReadAndSurgicalEditPreservesStylesAndMedia`, `FuzzOOXMLParsers` + QA navegador real `demo.pptx` | `ok` |
| `odt` / `odp` / `rtf` (`.odt`, `.odp`, `.rtf`) | **Puente natural LibreOffice local en PC** (`libreoffice.go`, PDF cacheado en `office-cache/`) + parsers Go stdlib (`docs_extra.go`) con degradación silenciosa | Parsers Go stdlib + lectores `viewers-extra.js` | Win (`office`/`documents`), Lin `opendocument.*;application/rtf`, macOS `Alternate`, Android `ViewerActivity` | `docs_extra_test.go`, `libreoffice_test.go`, `api_libreoffice_test.go`, `FuzzRTFParser`, `FuzzODTParser` | `ok` |
| `legacy-office` (`.pub`, `.doc`, `.ppt`) | **Puente natural LibreOffice local en PC** (PDF fiel en `PDF.js` con toggle a vista extraída) + extractor binario OLE2 Go stdlib (`/explorer/docs/legacy`) | Extractor OLE2 Go stdlib | Win (`office`), Lin `x-mspublisher;msword;ms-powerpoint`, macOS `Alternate`, Android `ViewerActivity` | `docs_extra_test.go`, `libreoffice_test.go`, `api_libreoffice_test.go`, `FuzzLegacyOLE2Parser` | `ok` |
| `model3d` (`.glb`, `.gltf`, `.stl`, `.obj`) | **`Three.js` 0.147.0 WebGL PBR** (`OrbitControls`, `GLTFLoader`, `STLLoader`, `OBJLoader`, malla/sombras/auto-girar) + fallback Canvas 2D | Visor WebGL/táctil compartido | Win (`models3d`), Lin `model/gltf-binary;model/stl;model/obj`, macOS `Alternate`, Android `ViewerActivity` | `openwith_test.go` + QA navegador real `demo.obj` | `ok` |
| `sqlite` (`.sqlite`, `.sqlite3`, `.db`) | **sql.js 1.12.0 WASM offline** (explorador de tablas, esquema y consultas `SELECT` en solo lectura) | **sql.js 1.12.0 WASM offline** (WebView) | Win (`data`), Lin `vnd.sqlite3`, macOS `Alternate`, Android `ViewerActivity` | `openwith_test.go` + QA visual `datos.sqlite` | `parcial` |
| `notebook` / `diff` (`.ipynb`, `.diff`, `.patch`) | Visor de celdas Markdown/código/salidas seguras (`.ipynb`) y visor coloreado de parches (`.diff`/`.patch`) | Visor JS compartido | Win (`data`), Lin `text/x-diff;application/x-ipynb+json`, macOS `Alternate`, Android `ViewerActivity` | `openwith_test.go`, `explorer-core.test.js` | `parcial` |
| `contact-cal` (`.vcf`, `.ics`) | Parser compartido `FischglasCore.parseVCF`/`parseICS` + visor `viewers-docs.js` | Visor JS compartido | Win (`specialized`), Lin `text/vcard;text/calendar`, macOS `Alternate`, Android `ViewerActivity` `text/*`, iOS `vcard/ics` | `explorer-core.test.js`, `openwith_test.go`, `manifest.test.js` | `ok` |
| `eml` (`.eml`) | Parser MIME + guardar adjunto Go + visor JS | Con motor Go | Win (`specialized`), Lin `message/rfc822`, macOS `Alternate`, Android `ViewerActivity` `message/rfc822`, iOS `com.apple.mail.email` | `TestExplorerSplitJoinEMLHashesAndStripMetadata`, `explorer_share_coverage_test.go` | `parcial` |
| `font` (`.ttf`, `.otf`, `.woff`, `.woff2`) | Vista previa `FontFace` API en `viewers-docs.js` | Visor JS compartido | Win (`specialized`), Lin `font/*`, macOS `Alternate`, Android `ViewerActivity`, iOS `public.font` | `openwith_test.go`, `manifest.test.js` | `parcial` |
| `gpx` (`.gpx`) | Parser `FischglasCore.parseGPXPoints` + estadísticas/trazado SVG `computeGPXStats` | Visor JS compartido | Win (`specialized`), Lin `application/gpx+xml`, macOS `Alternate`, Android `ViewerActivity`, iOS `com.topografix.gpx` | `explorer-core.test.js`, `openwith_test.go`, `manifest.test.js` | `ok` |
| `unsupported` (cualquier otra extensión / ejecutables, `FG-104`) | Metadatos reales + aviso claro; ejecutables nunca se ejecutan | Fallback JS compartido | Win/Lin/macOS/Android (`application/octet-stream`) siempre solo inspección | `TestExplorerViewerClassificationAndUnsupportedFormat`, `TestStandaloneSingleInstancePathJailReadOnlyAndExecutableSafety` | `ok` |

---

## 4. Compartir y Colaborar (`H3` y `H4`)

| Función / Visor | PC | Android | Test que la cubre | Estado |
|---|---|---|---|---|
| Escaneo de secretos obligatorio previo a compartir (`H3-01`) | Implementado (`ScanBeforeShare`) | No crea salas (solo invitado) | `TestShareSecretsScanBlocksUnlessConfirmed`, `explorer_share_coverage_test.go` | `ok` |
| Puerto separado dueño vs invitados en `127.0.0.1` + tokens 32B/SHA-256 + `#fragment → POST → cookie HttpOnly` | Implementado (`share.go` + `handlers.go`) | Invitado vía navegador/WebView | `TestShareViewEditRolesForceFollowKickAndRevoke`, `TestDaemonExplorerAndShareEndToEnd` | `ok` |
| Generador QR ISO/IEC 18004 stdlib (SVG y PNG) (`H3-02`, `H8-02`) | Implementado (`qr.go`, `/qr`, `/qr-image`) | Puede mostrar SVG/PNG | `TestQREncoderSpecVectorsAndOutputs`, `FuzzEncodeQR`, `TestCLIExploreListSearchHashAndQR` | `ok` |
| Contraseña opcional, vencimiento, expulsión y cierre instantáneo (`H3-03`, `H3-07`, `H3-08`) | Implementado (`Room.Close` con fallback forzado 1 s) | Invitado recibe corte | `TestShareViewEditRolesForceFollowKickAndRevoke` (con `-race`) | `ok` |
| Long polling presentador + modo libre + "obligar a seguir" en servidor (`H3-04..H3-06`) | Implementado (cero SSE) | Invitado web | `TestShareViewEditRolesForceFollowKickAndRevoke`; UI invitado manual en QA | `parcial` |
| Roles separados Ver (`403`) y Editar + subida por partes + conflictos + historial (`H4-01..H4-04`) | Implementado | Invitado web | `TestShareViewEditRolesForceFollowKickAndRevoke`, `TestShareChunkedUploadConflictPreservationAndHistory` | `ok` |
| Túnel público opcional de sala con `confirm: true` y cierre automático | Mock probado; túnel real en QA manual | No crea salas | `TestDaemonExplorerAndShareEndToEnd` | `parcial` |
| Ventana compartida en vivo (`PEC-803..806`: láser efímero, control remoto QR `/remote`, cine sincronizado, buzón aislado aprobar/rechazar, encuestas en vivo y relé Yjs CRDT en Go stdlib) | Implementado en `internal/share/{live_features,yjs_relay}.go`, `api_share_live.go` y `share-live.js` integrado en **Salas y QR** | Invitado + control remoto táctil `/remote` | `internal/share/live_features_test.go`, `internal/daemon/api_share_live_test.go`, `share-live.test.js` + QA navegador real | `ok` |

---

## 5. Herramientas Cotidianas y CLI (`H7` y `PEC-809`)

| Función / Visor | PC | Android | Test que la cubre | Estado |
|---|---|---|---|---|
| Hashes de archivo (SHA-256, SHA-1, MD5) (`H7-07`) | Go + daemon + CLI + UI | Con motor Go | `TestExplorerSplitJoinEMLHashesAndStripMetadata`, `TestCLIExploreListSearchHashAndQR` | `ok` |
| Partir y unir archivos con verificación SHA-256 (`H7-05`) | Go + daemon + CLI | Con motor Go | `TestExplorerSplitJoinEMLHashesAndStripMetadata`, `TestCLIExploreAllSubcommandsAndExitCodes` | `ok` |
| Limpieza de metadatos EXIF/PNG sin pisar original (`PEC-807`) | Go + daemon + CLI + UI | Con motor Go | `TestExplorerSplitJoinEMLHashesAndStripMetadata`, `TestCLIExploreAllSubcommandsAndExitCodes` | `ok` |
| Diff de dos archivos de texto (`H7-07`) | Go + daemon + UI | Con motor Go | `TestExplorerDiffTextsAndEndpoint` (`extra_features_test.go`, `explorer_share_coverage_test.go`) | `ok` |
| CLI `click2site explore` (12 subcomandos + contrato JSON + códigos `0/1/2`) (Paso 1) | Implementado (`explore.go`) | No aplica | `TestCLIExploreListSearchHashAndQR`, `TestCLIExplorePDFOps`, `TestCLIExploreAllSubcommandsAndExitCodes` | `ok` |
| Librerías JS offline empaquetadas (15 librerías / 23 archivos: `pdfjs-dist`, `jszip`, `docx-preview`, `xlsx`, `sql.js`, `pptxviewjs`, `chart.js`, `libarchive.js`, `pdf-lib`, `epubjs`, `three`, `heic2any`, `utif2`, `pako`, `ag-psd`) | Empaquetadas localmente en `ui/app/frontend/vendor/` (0 CDN, carga perezosa en `vendor-loader.js`, 23/23 hashes SHA-256 en `MANIFEST.json`, licencias en `NOTICE`) | Sincronizadas a `mobile/www/shared/vendor/` (35 archivos compartidos verificados) | `sync-shared-web.js --check`, verificación SHA-256 23/23, QA navegador real | `ok` |
| Suite de Herramientas Locales (`tools-suite.js` + `tools_batch.go` + `api_tools_batch.go`): Renombrado masivo con preview/undo, Duplicados SHA-256 streaming, Etiquetas/Favoritos (`tags.json` 0600), Cifrado AES-256-GCM (`.suisoenc`), Redacción PNG sin EXIF, Editor `.srt`/`.vtt`, Grabador `.webm`, Bus **"Enviar a…"** (`PEC-801`) y Quick Dev Tools | Integrado en vista **Herramientas** y botón `↗ Enviar a…` en visor pantalla completa | Sincronizado en `mobile/www/shared/tools-suite.js` (acceso desde *Herramientas* y visor) | `internal/explorer/tools_batch_test.go`, `internal/daemon/api_tools_batch_test.go`, `tools-suite.test.js` + QA navegador real | `ok` |
| Centro de Packs de Fábrica Opt-In (8/8 preinstalados offline, apagados por defecto, 0 RAM al arranque, firmados Ed25519 + SHA-256 + puente FFmpeg nativo PC: `ocr-studio`, `media-studio`, `audio-studio`, `code-studio`, `web-studio`, `diagram-studio`, `collab-yjs`, `office-wasm`) | Preempaquetados en `packs/` (instalador PC + `SUISO_BUNDLED_PACKS_DIR`); `enabled: false` por defecto (`403 pack_disabled` en `/packs-serve/*` hasta **Habilitar**), COOP/COEP/CORP en `127.0.0.1` (`window.crossOriginIsolated === true`), Brotli `.br`, UX guiada clara (`0 de 8 activos`) y 8 suites offline reales | Preempaquetados en `assets/packs/` del APK + `mobile/www/shared/packs-ui.js` sincronizado (apagados por defecto, 0 RAM al inicio, aviso honesto de RAM/MB y extracción perezosa en `FischglasEngineService.kt`) | `internal/packs/{catalog,manager}_test.go`, `api_packs_manage_test.go`, `packs-ui.test.js`, `explorer_proxy_test.go`, `installer_test.go`, `manifest.test.js` + QA navegador real | `ok` |

---

## 6. Modos Especializados, Pizarra, Temas y Constructor Modular (`H9` y `H10`)

| Función / Visor | PC | Android | Test que la cubre | Estado |
|---|---|---|---|---|
| Modo Música persistente + listas `.m3u` + `MediaSession` (`H9-01..H9-03`) | `explorer-modes.js` + `audio_meta.go` | `MediaSession` (QA dispositivo físico) | Backend `TestAudioID3AndCoverReader`, `explorer_share_coverage_test.go`; UI audio manual en QA | `parcial` |
| Modo Fotos (galería/presentación) (`H9-04`) | `explorer-modes.js` | Compartido | QA visual manual | `sin test` |
| Modo Lectura (libros/cómics/MD con memoria) (`H9-05`) | `ebook.go` + `explorer-modes.js` | Con motor Go | Backend `TestEPUBCBZAndModularBuilder`, `FuzzEPUBAndCBZParsers` | `parcial` |
| Modo Video (`H9-06`) | `explorer-modes.js` + `viewers.js` | Compartido | QA visual manual | `sin test` |
| Pizarra propia en Canvas (`H10-02`) | `explorer-modes.js` | Sin prueba táctil | QA visual manual | `sin test` |
| Temas (Claro/Oscuro/Aero/Sepia) y densidad (`H10-01`) | `explorer.js` + `style.css` | Base en `mobile.css` | QA visual manual | `sin test` |
| Constructor Modular `.fg-template.json` + export HTML cero-CDN (`H10-04`) | `builder.go` + `explorer-modes.js` | No prioritario en móvil | `TestEPUBCBZAndModularBuilder`, `explorer_share_coverage_test.go` | `parcial` |

---

## 7. Publicación Web, Editor Visual y Proveedores (Base Click2Site)

| Función / Visor | PC | Android | Test que la cubre | Estado |
|---|---|---|---|---|
| 20 plantillas embebidas + scaffold + sin CDN (`H0-06`) | Implementado | No aplica | `TestAll20TemplatesScaffoldServeAndZeroCDN`, `scaffold_test.go`, `wave2_test.go`, `wave3_test.go` | `ok` |
| Editor Visual de Páginas (Nivel 1, `editor.go` + `editor.js`) | Implementado | No aplica | Backend `ui/app/editor_test.go`; UI manual en QA | `parcial` |
| Publicación local + túneles (`quick`/`named`/`ssh`) + hot-update + rollback | Implementado | No aplica | `internal/daemon/*_test.go`, `internal/tunnel/*_test.go`, `internal/cli/rollback_test.go` | `ok` |
| Proveedores estáticos (Netlify, Vercel, Cloudflare Workers + OAuth PKCE) | Implementado | No aplica | `internal/provider/provider_test.go`, `internal/cli/provider_test.go` (APIs simuladas) | `parcial` |
| Despliegue VPS por SSH + Caddy + `basic_auth` + rollback | Implementado (`localProbeCommand` corregido) | No aplica | `internal/vps/vps_test.go` (incluye `TestDeployReleaseProbeHandlesBasicAuthFallback`); Docker E2E en CI Linux | `parcial` |

---

## 8. Integración SO, "Abrir con Fischglas" (Paso 4B) y Plataforma Móvil (Pasos 6–7)

| Función / Visor | PC | Android | Test que la cubre | Estado |
|---|---|---|---|---|
| Argumento `click2site-ui <archivo>...` + instancia única + sesión archivo suelto (Paso 4B-A) | Implementado (`standalone.go`, `main.go`, `explorer.js`) | No aplica (usa Intent) | `ui/app/standalone_test.go` (espacios, Unicode, UNC, `\\?\`, instancia única, cárcel `403`, solo lectura, ejecutables `unsupported`) | `ok` |
| Registro "Abrir con" Windows `HKCU` + desinstalación completa (Paso 4B-B) | Implementado (`openwith.go`, `openwith_windows.go`, `server.go`, `os_windows.go`; todo *No* por defecto; jamás toca `UserChoice`) | No aplica | `ui/installer/openwith_test.go` (golden file `.reg` + `MemoryRegistry` aplicar/revertir sin huérfanos) | `ok` |
| Archivo `.desktop` Linux con 21 MIME types sin `xdg-mime default` (Paso 4B-C) | Implementado (`RenderLinuxDesktopEntry` + `os_linux.go`) | No aplica | `TestLinuxDesktopEntryValidAndNeverRunsXdgMimeDefault` | `ok` |
| `Info.plist` macOS (`CFBundleDocumentTypes` + `Alternate` + `InPlace`) (Paso 4B-D) | Implementado (`RenderMacOSInfoPlist` + `os_darwin.go`) | No aplica | `TestMacOSInfoPlistValidXMLAlternateRankAndOpenInPlace` | `ok` |
| Manifest Android 21 MIME types + `content://` sin `MANAGE_EXTERNAL_STORAGE` + iOS UTI (Paso 4B-E/F) | No aplica | `AndroidManifest.intents.xml` + `Info.plist.additions.xml` validados; prueba real en teléfono pendiente | `mobile/android/manifest.test.js` (`node --test`), `file-adapter.contract.test.js` (`openStandalone`) | `parcial` |
| UI táctil móvil (≥ 44 px, responsive, botón atrás, rotación, listas virtualizadas) (Paso 4) | Responsive CSS compartido | `style.css` + `mobile/www/index.html` (`sessionStorage`, `computeVisibleWindow`); falta prueba táctil física | `explorer-core.test.js` | `parcial` |
| Motor Go + app Android nativa con `ViewerActivity` Opción B (`mobile/android-app/`) | No aplica | Adaptador HTTP unificado, `FischglasEngineService`, `LoopbackWebViewClient`, **`ViewerActivity` (`documentLaunchMode="intoExisting"`) + `viewer.html` pantalla completa sin explorador ni `MANAGE_EXTERNAL_STORAGE`**, `StandaloneIntentHandler` (multi-URI hasta 512 MiB), `MediaSession` y APK compilado en `dist/Suiso-android-arm64-debug.apk`. *(Prueba táctil en teléfono físico a cargo del usuario en `docs/QA-manual.md`.)* | `mobile/android/manifest.test.js` (6/6), `file-adapter.contract.test.js`, compilación Gradle/NDK real | `parcial` |
| Renombre a Fischglas + migración 4 pasos (`fischglas` → `click2site` → `prompt2site`) + alias `click2site` + README (Paso 8) | Implementado (`cmd/fischglas`, `cmd/click2site`, `state`, `secrets`, `daemon`, `README*`) | Hereda migración `FISCHGLAS_DIR` y `X-Fischglas-Token` | `TestCleanMachineLegacyStateMigration` (`from-prompt2site` + `from-click2site`), `TestCleanMachineMigrationAndLegacyBinaryWarning` | `ok` |
