# Matriz de Estado Real — Fischglas (Línea Base Paso 0)

> **Regla de honestidad:** ninguna fila se marca `ok` sin test automatizado real que verifique el comportamiento completo. Si solo el motor Go tiene test y la interfaz JS o el endpoint HTTP no lo tienen, se marca `parcial` o `sin test` explícitamente.
>
> **Nota de fuente:** el archivo `docs/fischglas/guia-de-ruta.md` no existe en este repositorio; la referencia vigente utilizada es el documento de ruta `plan-de-accion-fischglas.md` junto con `AGENTS.md` y `NOTAS.md`.
>
> **Leyenda de `Estado`:**
> - `ok`: implementado y cubierto por tests automatizados vigentes en verde con `-race`.
> - `parcial`: parte implementada y probada (p. ej. motor Go), pero faltan tests de UI/JS, cobertura de casos borde, fuzzing o soporte Android real.
> - `sin test`: código presente (generalmente UI JS, endpoints del demonio o capa móvil) sin test automatizado que lo verifique.
> - `no soportada`: todavía no implementada o fuera de alcance en esa plataforma.

---

## 1. Seguridad, Cimientos y Calidad (`H0`)

| Función / Visor | PC | Android | Test que la cubre | Estado |
|---|---|---|---|---|
| Rate limit de contraseña anti-spoofing de IP (`FG-001` / B1) | Implementado (`127.0.0.1` + túnel CF) | No aplica (invitado en móvil) | `internal/server/auth_test.go` (`TestAuthRateLimitIgnoresSpoofedIPHeaders`, `TestAuthRateLimitTrustsCloudflareOnlyWhenEnabledAndLoopback`, `TestAuthGlobalSlowdownAcrossRotatingIPs`), `internal/daemon/password_test.go` | `ok` |
| Contraseñas ≥ 8 chars + PBKDF2 600k + rehash desde 100k (`FG-002` / B2) | Implementado (`auth.go`, `bcrypt.go`, UI) | No aplica | `internal/server/auth_test.go` (`TestHashPasswordPolicyFG002`, `TestAuthLegacy100kPBKDF2HashStillWorks`), `internal/vps/bcrypt_test.go` | `ok` |
| Rate limit detrás de Caddy en modo VPS (Paso 2) | Solo `basic_auth` en Caddyfile (sin rate limit / sin revisar IP cliente) | No aplica | — | `sin test` |
| Carreras de datos en `server` y `daemon` (`H0-03` / B3, B4) | Corregido | Pendiente compilación Android | `go test -race ./...` (`server_test.go`, `password_test.go`) | `ok` |
| Separación de módulo `ui/` sin importar `internal/` (`BA-3`) | Implementado | Reutiliza misma separación | `ui/bridge/client_test.go` (`TestUINeverImportsEngineInternal`) | `ok` |
| Bloqueo sin token en los 56 endpoints nuevos del demonio | Implementado en router del demonio | Igual si usa motor Go | Solo `/status` probado en `daemon_test.go`; **falta tabla de los 56 endpoints** | `sin test` |
| Bloqueo de escrituras con `Origin`/`Host` ajeno (CSRF local) | Parcial (`ui/app` verifica loopback; falta auditoría + test en los 56 endpoints de `daemon`) | Igual si usa motor Go | `ui/app/server_test.go` (solo UI base); **falta test en endpoints de escritura del demonio** | `sin test` |
| Proxy UI BA-3 (`/api/explorer/*`, `/api/share/*`, `/explorer-file`, `/qr-image`, `/explorer-cbz-page`) | Implementado | No aplica | `ui/app/explorer_proxy_test.go` (solo 4 rutas; faltan `/api/share/*` y escrituras) | `parcial` |
| Fuzzing nativo de parsers (PDF, OOXML, ZIP, AXML, ID3, EPUB/CBZ, QR) | Sin fuzz tests | Igual | — | `sin test` |
| Sincronización automática `ui/app/frontend/` ↔ `mobile/www/shared/` en CI | Script manual (`sync-shared-web.js`), sin chequeo en CI | Afecta directamente | — | `sin test` |

---

## 2. Explorador de Archivos (`H1` y `H6`)

| Función / Visor | PC | Android | Test que la cubre | Estado |
|---|---|---|---|---|
| Abrir carpeta y listar sin modificar ni crear dotfiles (`FG-101` / `H1-01`) | Implementado (Go + UI) | Prototipo JS (`mobile-adapter.js`, no compilado en APK) | `internal/explorer/explorer_test.go` (`TestExplorerListDoesNotModifyFolder`), `internal/daemon/explorer_share_test.go`; **UI JS sin test** | `parcial` |
| Vistas Lista / Cuadrícula + breadcrumbs (`H1-02`) | Implementado en `explorer.js` | Base CSS/HTML en `mobile/www/` | — | `sin test` |
| Búsqueda recursiva por nombre/extensión y 4 ordenamientos (`FG-103` / `H1-03`) | Implementado (Go + UI) | Parcial en memoria (`mobile-adapter.js`, sin nativo) | `internal/explorer/explorer_test.go` (`TestExplorerSearchAndSort`), `internal/daemon/explorer_share_test.go`; **UI JS sin test** | `parcial` |
| Crear carpeta, copiar, mover y renombrar con aviso de conflicto (`H1-04`) | Implementado (Go + UI) | No implementado en `mobile-adapter.js` | `internal/explorer/explorer_test.go` (`TestExplorerCopyMoveRenameConflicts`); **endpoints daemon y UI JS sin test** | `parcial` |
| Papelera recuperable externa, restaurar y vaciar (`H1-05`) | Implementado (Go + UI) | No implementado en `mobile-adapter.js` | `internal/explorer/explorer_test.go` (`TestExplorerTrashAndRestore`); **endpoints daemon y UI JS sin test** | `parcial` |
| Carpetas grandes (10.000 archivos paginados) (`H1-06`) | Paginación en Go + "Cargar más" en UI (sin virtualización DOM aún) | Sin lista virtualizada ni prueba real en teléfono | `internal/explorer/explorer_test.go` (`TestExplorerLargeFolder10000Files`); **UI JS y Android sin test** | `parcial` |
| Cárcel de rutas: `..`, symlinks, absolutas, NUL, Windows `\\?\` / `C:\` (`H1-07`) | Implementado en `explorer.go` | Depende de motor Go / SAF | `TestExplorerPathTraversalAndSymlinkEscape` (cubre `..` y symlink; **faltan NUL, `\\?\`, `C:\`**) | `parcial` |
| Guardado atómico + copia de respaldo en historial + copia de conflicto (Guía G / `H2-04`) | Implementado (Go + UI) | `saveText` básico sin historial ni conflictos | `TestExplorerAtomicSaveConflictAndHistory`, `TestDaemonExplorerAndShareEndToEnd`; **restore historial vía daemon y UI sin test** | `parcial` |
| Selector nativo de carpetas Windows (`IFileOpenDialog` COM) | Implementado (`picker_windows.go`) | No aplica | `ui/app/picker_windows_test.go` (`TestWindowsFileOpenDialogCOMAvailable`) | `ok` |
| Contrato común `FileAdapter` (PC ↔ móvil) | Implementado (`file-adapter.js`) | `mobile-adapter.js` incompleto (sin método recurso suelto) | — | `sin test` |

---

## 3. Los 21 Visores y Editores Integrados (`H2`, `H5`, `H7`, `H9`)

> **Nota común:** actualmente existen **0 tests JS (`node --test`)** en el repositorio. Por eso ningún visor tiene cobertura automatizada de su render/interacción en `viewers.js`.

| Visor (`id` en `viewers.js`) | PC | Android | Test que la cubre | Estado |
|---|---|---|---|---|
| `image` (`.png`, `.jpg`, `.jpeg`, `.webp`, `.gif`, `.bmp`, `.ico`, `.avif`) + zoom/rotación/Canvas + EXIF | Visor + editor Canvas + metadatos/limpieza EXIF/PNG en Go | Visor JS compartido (sin EXIF/limpieza sin motor Go) | Backend: `TestExplorerViewerClassificationAndUnsupportedFormat`, `TestExplorerSplitJoinEMLHashesAndStripMetadata`; **UI/Canvas sin test** | `parcial` |
| `text` (`.txt`, `.log`, código fuente) | Visor + editor + guardado con historial | Visor/editor JS compartido | Backend: `TestExplorerAtomicSaveConflictAndHistory`; **UI JS sin test** | `parcial` |
| `markdown` (`.md`, `.markdown`) | Vista previa + editor | Visor/editor JS compartido | Backend: clasificación + guardado; **render/editor JS sin test** | `parcial` |
| `json` (`.json`, `.jsonl`) | Visor formateado + validación + editor | Visor/editor JS compartido | Backend: clasificación + guardado; **UI JS sin test** | `parcial` |
| `csv` (`.csv`, `.tsv`) | Tabla + filtro + editor | Visor/editor JS compartido | Backend: clasificación + guardado; **parser/UI JS sin test** | `parcial` |
| `pdf` (`.pdf`) — ver + rotar/separar/unir (`H5-05`) | Visor `<iframe/embed>` nativo + `pdf_ops.go` (xref clásico; **sin encriptados ni xref streams/ObjStm aún**) | WebView Android no siempre renderiza PDF nativo (requiere motor/pdf.js en paso 9) | Backend: `TestPDFInspectRotateSplitAndMergeNeverOverwritesOriginal`, `TestCLIExplorePDFOps`; **faltan tests PDF encriptado/ObjStm y UI JS** | `parcial` |
| `audio` (`.mp3`, `.wav`, `.ogg`, `.oga`, `.m4a`, `.flac`, `.aac`, `.opus`) + ID3/carátula (`H9-02`) | Reproductor HTML5 + lector ID3v2/v1/`APIC` en Go | Reproductor HTML5 compartido (sin ID3 sin motor Go) | Backend: `TestAudioID3AndCoverReader`; **endpoint `/explorer/audio/meta` y UI JS sin test** | `parcial` |
| `video` (`.mp4`, `.webm`, `.ogv`, `.mov`, `.mkv`) + subtítulos `.srt`/`.vtt` (`H9-06`) | Reproductor HTML5 + carga `.srt`/`.vtt` en JS | Reproductor HTML5 compartido (códecs dependen del dispositivo) | — | `sin test` |
| `isolated-web` (`.html`, `.htm`, `.svg`) (`H2-07`) | `<iframe sandbox="">` + `CSP: sandbox` en `/explorer-file` | `<iframe sandbox="">` en JS (sin CSP server sin motor Go) | Proxy: `TestExplorerAndShareProxyRespectsAuthAndLoopback` (`CSP: sandbox`); **UI JS sin test** | `parcial` |
| `archive` (`.zip`, `.tar`, `.gz`, `.tgz`) (`H2-06`) | Listado, extracción segura (anti Zip Slip/symlinks/bomba) y creación en Go | No soportado sin motor Go | Backend: `TestExplorerZipSafeExtractAndZipSlipBlocked`; **TAR/GZ, endpoints daemon y UI JS sin test** | `parcial` |
| `apk` (`.apk`) (`H7-06`) | Inspector de entradas + decodificador binario `AndroidManifest.xml` (AXML) en Go | No soportado sin motor Go | Backend: `TestAPKBinaryAXMLDecoder`; **UI JS sin test** | `parcial` |
| `epub` (`.epub`) (`H9-05`) | Lector de capítulos en Go + memoria de lectura `localStorage` | No soportado sin motor Go | Backend: `TestEPUBCBZAndModularBuilder`; **endpoint daemon y UI JS sin test** | `parcial` |
| `cbz` (`.cbz`) (`H9-05`) | Lector por páginas en Go + `/explorer-cbz-page` con token | No soportado sin motor Go | Backend: `TestEPUBCBZAndModularBuilder`, proxy: `TestExplorerAndShareProxyRespectsAuthAndLoopback`; **UI JS sin test** | `parcial` |
| `xlsx` (`.xlsx`) (`H5-01`/`H5-02`) | Lectura y edición quirúrgica OOXML (preserva estilos/medios; **no recalcula fórmulas ni avisa todavía en UI**) | No soportado sin motor Go | Backend: `TestExplorerOOXMLReadAndSurgicalEditPreservesStylesAndMedia`; **fórmulas/aviso UI y endpoints daemon sin test** | `parcial` |
| `docx` (`.docx`) (`H5-03`) | Lectura y edición quirúrgica de párrafos OOXML (preserva medios/estilos) | No soportado sin motor Go | Backend: `TestExplorerOOXMLReadAndSurgicalEditPreservesStylesAndMedia`; **endpoints daemon y UI JS sin test** | `parcial` |
| `pptx` (`.pptx`) (`H5-04`) | Lectura y edición quirúrgica de textos por diapositiva OOXML | No soportado sin motor Go | Backend: `TestExplorerOOXMLReadAndSurgicalEditPreservesStylesAndMedia`; **endpoints daemon y UI JS sin test** | `parcial` |
| `contact-cal` (`.vcf`, `.ics`) (`H7-03`) | Parser/visor en `viewers.js` | Visor JS compartido | — | `sin test` |
| `eml` (`.eml`) (`H7-02`) | Parser MIME + guardar adjunto en Go + visor JS | No soportado sin motor Go | Backend: `TestExplorerSplitJoinEMLHashesAndStripMetadata`; **endpoints daemon y UI JS sin test** | `parcial` |
| `font` (`.ttf`, `.otf`, `.woff`, `.woff2`) (`H7-04`) | Vista previa con `FontFace` API en `viewers.js` | Visor JS compartido | — | `sin test` |
| `gpx` (`.gpx`) (`H7-04`) | Parser XML + trazado SVG en `viewers.js` | Visor JS compartido | — | `sin test` |
| `unsupported` (cualquier otra extensión, `FG-104`) | Metadatos reales + aviso claro sin fallar (nunca ejecuta binarios) | Fallback JS compartido | Backend: `TestExplorerViewerClassificationAndUnsupportedFormat`; **UI JS sin test** | `parcial` |

---

## 4. Compartir y Colaborar (`H3` y `H4`)

| Función / Visor | PC | Android | Test que la cubre | Estado |
|---|---|---|---|---|
| Escaneo de secretos obligatorio previo a compartir (`H3-01`) | Implementado (`ScanBeforeShare`) | No crea salas (solo invitado) | `internal/share/share_test.go` (`TestShareSecretsScanBlocksUnlessConfirmed`) | `ok` |
| Puerto separado dueño vs invitados en `127.0.0.1` + tokens 32B/SHA-256 + `#fragment → POST → cookie HttpOnly` | Implementado (`share.go`) | Invitado vía navegador/WebView | `TestShareViewEditRolesForceFollowKickAndRevoke`, `TestDaemonExplorerAndShareEndToEnd` | `ok` |
| Generador QR ISO/IEC 18004 stdlib (SVG y PNG) (`H3-02`, `H8-02`) | Implementado (`qr.go`, `/qr`, `/qr-image`, Paso 4 y *Mis sitios*) | Puede mostrar SVG/PNG vía motor | `TestQREncoderSpecVectorsAndOutputs`, `TestDaemonExplorerAndShareEndToEnd`, `TestCLIExploreListSearchHashAndQR`, `TestExplorerAndShareProxyRespectsAuthAndLoopback` | `ok` |
| Contraseña opcional, vencimiento, expulsión y cierre instantáneo (`H3-03`, `H3-07`, `H3-08`) | Implementado (`share.go`) | Invitado recibe corte | `TestShareViewEditRolesForceFollowKickAndRevoke` (con `-race`) | `ok` |
| Long polling presentador + modo libre + "obligar a seguir" en servidor (`H3-04..H3-06`) | Implementado (cero SSE) | Invitado web | `TestShareViewEditRolesForceFollowKickAndRevoke`; **UI invitado (`guest_ui.go`) sin test JS** | `parcial` |
| Roles separados Ver (`403` escritura) y Editar + subida por partes + conflictos + historial (`H4-01..H4-04`) | Implementado | Invitado web | `TestShareViewEditRolesForceFollowKickAndRevoke`, `TestShareChunkedUploadConflictPreservationAndHistory` | `ok` |
| Túnel público opcional de sala con `confirm: true` y cierre automático | Implementado en demonio (mock probado; **túnel real no verificado offline**) | No crea salas | `TestDaemonExplorerAndShareEndToEnd` (solo túnel simulado) | `parcial` |
| Interfaz web del dueño para crear/gestionar salas (`explorer.js`) | Implementado | No aplica en v1 Android | — | `sin test` |

---

## 5. Herramientas Cotidianas y CLI (`H7` y `PEC-809`)

| Función / Visor | PC | Android | Test que la cubre | Estado |
|---|---|---|---|---|
| Hashes de archivo (SHA-256, SHA-1, MD5) (`H7-07`) | Go + daemon + CLI + UI | No soportado sin motor Go | `TestExplorerSplitJoinEMLHashesAndStripMetadata`, `TestCLIExploreListSearchHashAndQR` | `ok` |
| Partir y unir archivos con verificación SHA-256 (`H7-05`) | Go + daemon + CLI | No soportado sin motor Go | `TestExplorerSplitJoinEMLHashesAndStripMetadata`; **CLI `split`/`join` y endpoints daemon sin test** | `parcial` |
| Limpieza de metadatos EXIF/PNG sin pisar original (`PEC-807`) | Go + daemon + CLI + UI | No soportado sin motor Go | `TestExplorerSplitJoinEMLHashesAndStripMetadata`; **CLI `strip-meta` y endpoints daemon sin test** | `parcial` |
| Diff de dos archivos de texto (`H7-07`) | Go + daemon + UI | No soportado sin motor Go | — | `sin test` |
| CLI `click2site explore` (12 subcomandos + JSON + códigos `0/1/2`) | Implementado (`explore.go`) | No aplica | `explore_test.go` cubre 7 subcomandos (`list`, `search`, `hash`, `qr`, `pdf-*`); **faltan `split`, `join`, `zip`, `unzip`, `strip-meta` y contrato de códigos `0/1/2` en errores** | `parcial` |
| OCR local (`Tesseract.js`) y conversión video/audio (`ffmpeg.wasm`) | Postergado al Paso 9 (requiere dependencias) | Postergado al Paso 9 | — | `no soportada` |

---

## 6. Modos Especializados, Pizarra, Temas y Constructor Modular (`H9` y `H10`)

| Función / Visor | PC | Android | Test que la cubre | Estado |
|---|---|---|---|---|
| Modo Música persistente + listas `.m3u` + `MediaSession` (`H9-01..H9-03`) | Implementado en `explorer.js` + `audio_meta.go` | `MediaSession` en `mobile-adapter.js` (no verificado en teléfono) | Solo lector ID3 Go (`TestAudioID3AndCoverReader`); **cola/barra/`.m3u`/UI sin test** | `sin test` |
| Modo Fotos (galería/presentación) (`H9-04`) | Implementado en `explorer.js` | Compartible tras unificar UI | — | `sin test` |
| Modo Lectura (libros/cómics/MD con memoria) (`H9-05`) | Backend `ebook.go` + UI `explorer.js`/`viewers.js` | Sin motor Go todavía | Backend `TestEPUBCBZAndModularBuilder`; **UI JS sin test** | `parcial` |
| Modo Video (`H9-06`) | Implementado en `explorer.js`/`viewers.js` | Compartible | — | `sin test` |
| Pizarra propia en Canvas (`H10-02`) | Implementado en `explorer.js` | Sin prueba táctil | — | `sin test` |
| Temas (Claro/Oscuro/Aero/Sepia) y densidad (`H10-01`) | Implementado en `explorer.js`/`style.css` | Base parcial en `mobile.css` | — | `sin test` |
| Constructor Modular de Plantillas `.fg-template.json` + export HTML cero-CDN (`H10-04`) | Backend `builder.go` + pestaña `🧩 Plantilla` | No prioritario en móvil | Backend `TestEPUBCBZAndModularBuilder`; **endpoints daemon y UI JS sin test** | `parcial` |

---

## 7. Publicación Web, Editor Visual y Proveedores (Base Click2Site)

| Función / Visor | PC | Android | Test que la cubre | Estado |
|---|---|---|---|---|
| 20 plantillas embebidas + scaffold + sin CDN (`H0-06`) | Implementado | No aplica (publicación PC) | `TestAll20TemplatesScaffoldServeAndZeroCDN`, `scaffold_test.go`, `wave2_test.go`, `wave3_test.go` | `ok` |
| Editor Visual de Páginas (Nivel 1, `editor.go` + `editor.js`) | Implementado | No aplica | Backend: `ui/app/editor_test.go`; **frontend `editor.js` sin test JS** | `parcial` |
| Publicación local + túneles (`quick`/`named`/`ssh`) + hot-update + rollback | Implementado | No aplica | `internal/daemon/*_test.go`, `internal/tunnel/*_test.go`, `internal/cli/rollback_test.go` | `ok` |
| Proveedores estáticos (Netlify, Vercel, Cloudflare Workers + OAuth PKCE) | Implementado | No aplica | `internal/provider/provider_test.go`, `internal/cli/provider_test.go` (APIs simuladas; **red real no verificada**) | `parcial` |
| Despliegue VPS por SSH + Caddy + `basic_auth` + rollback | Implementado | No aplica | `internal/vps/vps_test.go` (incluye `TestLocalProbeBasicAuthFallbackNoConcatenation`); **Docker E2E pendiente de CI Linux** | `parcial` |

---

## 8. Integración SO, "Abrir con Fischglas" (Paso 4B) y Plataforma Móvil (Pasos 6–7)

| Función / Visor | PC | Android | Test que la cubre | Estado |
|---|---|---|---|---|
| Argumento `click2site-ui <archivo>...` + instancia única + sesión archivo suelto (Paso 4B-A) | No implementado aún | No aplica (usa Intent) | — | `no soportada` |
| Registro "Abrir con" Windows `HKCU` + desinstalación completa (Paso 4B-B) | No implementado aún (instalador base sí probado) | No aplica | Instalador base: `ui/installer/installer_test.go`; **"Abrir con" aún no existe** | `no soportada` |
| Archivo `.desktop` Linux con 21 MIME types sin `xdg-mime default` (Paso 4B-C) | No implementado aún | No aplica | — | `no soportada` |
| `Info.plist` macOS (`CFBundleDocumentTypes` + `Alternate`) (Paso 4B-D) | No implementado aún | No aplica | — | `no soportada` |
| Manifest Android 21 MIME types + `content://` sin `MANAGE_EXTERNAL_STORAGE` (Paso 4B-E) | No aplica | Esqueleto inicial (`AndroidManifest.intents.xml` parcial, sin validador ni `content://` real) | — | `sin test` |
| Motor Go compilado para Android (`GOOS=android GOARCH=arm64`, Paso 6–7) | No aplica | No iniciado aún | — | `no soportada` |
| UI táctil móvil (objetivos ≥ 44 px, responsive, botón atrás, rotación, listas virtualizadas) | No aplica | Base inicial sin virtualización ni tests | — | `sin test` |

---

## 9. Resumen de Celdas `sin test` (visibles para atacar en Pasos 1–4)

1. **Seguridad / Demonio:** tabla de rechazo sin token de los 56 endpoints nuevos; bloqueo de escrituras con `Origin`/`Host` ajeno; rate limit en modo VPS detrás de Caddy; fuzz tests de los 7 parsers (PDF, OOXML, ZIP, AXML, ID3, EPUB/CBZ, QR); chequeo en CI de sincronización `mobile/www`.
2. **Frontend JS (0 archivos `node --test` hoy):** contrato `FileAdapter`, lógica de los 21 visores (`viewers.js`), `video` + `.srt`/`.vtt`, `contact-cal`, `font`, `gpx`, vistas lista/cuadrícula (`explorer.js`), panel de compartir del dueño, modos (Música, Fotos, Video), Pizarra Canvas, temas/densidad, UI táctil móvil.
3. **Backend / CLI sin cobertura directa:** `DiffTexts` (`internal/explorer/tools.go`), subcomandos CLI `split`/`join`/`zip`/`unzip`/`strip-meta` y códigos de salida `0/1/2` de `explore`, y los endpoints daemon no ejercitados en `explorer_share_test.go`.
4. **Móvil:** validación XML de `AndroidManifest.intents.xml` y contrato `FileAdapter` móvil.
