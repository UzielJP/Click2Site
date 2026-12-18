# Checklist de QA Manual — Fischglas (PC y Teléfono)

Este documento reúne **todo lo que no puede verificarse automáticamente en modo offline** (interacción visual real en escritorio, túneles en internet, VPS real, instaladores en SO limpios y pruebas en teléfonos físicos Android/iPhone). Cada prueba marca explícitamente cómo ejecutarla y qué resultado exige.

---

## 1. Registro de Ítems "No Verificados" Offline (Estado Actual)

| Área | Ítem no verificado | Motivo | Cuándo se verifica |
|---|---|---|---|
| **CI Linux / Docker** | Ejecución completa de `scripts/ci-vps-ssh-e2e.sh` contra contenedor Debian tras el fix `HTTP 000200` (`35158a5`) | Requiere Docker/Linux runner en GitHub Actions | Al hacer `git push` y revisar job `VPS SSH deploy + rollback E2E (Linux)` |
| **CI Windows** | Ejecución de `TestWindowsFileOpenDialogCOMAvailable` en `windows-latest` (Windows Server 2025 headless) tras `35158a5` | Localmente se probó en Windows desktop (5×10 iteraciones OK) | Al hacer `git push` y revisar job `build + tests (windows-latest)` |
| **Red real (H3/H4)** | Compartir carpeta por Quick Tunnel real (`POST /share/tunnel/start`) entre 2 dispositivos distintos, long polling, subidas y corte instantáneo | Sin túneles reales ni internet durante desarrollo | Prueba manual PC + teléfono en §3 |
| **Publicación real** | Publicación real en Cloudflare Quick/Named, Netlify, Vercel, Cloudflare Workers y VPS real con HTTPS Let's Encrypt | Prohibido publicar o abrir túneles sin confirmación | Prueba manual en §5 |
| **UI Desktop interactiva** | QA visual clic-por-clic de la pestaña **Explorador**, los 21 visores, Modos, Pizarra y Constructor Modular en Edge/Chrome real | Sin suite E2E de navegador sobre la nueva UI Explorador | Prueba manual en §2 |
| **Instaladores 3 SO** | Instalación limpia y desinstalación en Windows (SmartScreen / `HKCU`), Linux y macOS (`Click2Site.app` / Gatekeeper) | Requiere máquinas limpias de cada SO | Prueba manual en §6 |
| **Android físico (H6 / Paso 7)** | Compilación APK (`mobile/android-app/`, job CI `android-debug-apk`), ejecución real de `libfischglas.so` en Android 10–15, permisos/modo reducido, 1.000+ fotos, rotación, botón atrás, `MediaSession` y "Abrir con" `content://` | Requiere Android NDK/SDK (no instalados localmente) y teléfono físico | Prueba manual en §7 + runner `ubuntu-latest` en CI |
| **Paquetes opcionales Paso 9** | Descarga de binarios upstream (`pdf.js` 4.8.69, `SheetJS` 0.20.3, `Tesseract.js` 5.1.1, `ffmpeg.wasm` 0.12.10), cálculo de SHA-256 reales y medición de RAM en Android físico | Trabajo en modo estrictamente offline sin descargas de internet | Al autorizar descarga offline siguiendo `docs/THIRD-PARTY-PACKS.md` §3 |
| **iPhone físico (H8-03)** | Compilación Xcode, `Files` / Document Picker, `CFBundleDocumentTypes` y audio en segundo plano | Requiere macOS + Xcode + iPhone físico | Prueba manual en §8 |

---

## 2. QA Manual en PC — Explorador, 21 Visores, Modos y Herramientas

**Preparación:** ejecutar `dist/windows-amd64/click2site-ui.exe` (o `go run ./cmd/click2site-ui` desde `ui/`). Confirmar que:
- [ ] No aparece ninguna ventana negra de consola al abrir la app.
- [ ] El servidor local escucha solo en `127.0.0.1` (verificable con `netstat -ano` / `ss -tlnp`).

### 2.1 Explorador (`H1`)
- [ ] Tocar **Elegir carpeta** en la vista *Explorador*: el selector nativo aparece **por delante** de la ventana de la app.
- [ ] Abrir una carpeta de prueba y comprobar que **no se crea ningún archivo ni dotfile** dentro de ella (`FG-101`).
- [ ] Alternar vista **Lista / Cuadrícula** y navegar subcarpetas con breadcrumbs.
- [ ] Buscar por texto y por extensión en subcarpetas (`FG-103`) y ordenar por nombre, fecha, tamaño y tipo.
- [ ] Crear carpeta, renombrar, copiar y mover; verificar que ante un nombre existente avisa el conflicto sin pisar silenciosamente.
- [ ] Borrar un archivo, abrir **Papelera**, restaurarlo y comprobar que vuelve intacto; luego vaciar papelera.
- [ ] Abrir una carpeta con **1.000+ archivos** y comprobar desplazamiento fluido sin congelar la ventana.

### 2.2 Los 21 Visores y Casos Borde (`H2`, `H5`, `H7`, `H9`)
Probar abrir al menos un archivo real de cada grupo:
- [ ] **Imagen** (`.png`/`.jpg`/`.webp`): zoom, rotación, editor Canvas (guardar genera respaldo en historial), ver metadatos EXIF y limpiar metadatos **sin modificar el original**.
- [ ] **Texto / Markdown / JSON / CSV:** abrir, editar, guardar y comprobar que aparece versión previa en historial y se puede restaurar.
- [ ] **PDF clásico:** se visualiza sin internet; rotar, separar páginas y unir 2 PDFs crean archivos nuevos **sin pisar el original**.
- [ ] **PDF no soportado (encriptado / ObjStm complejo):** muestra mensaje claro sin corromper ni pisar el original.
- [ ] **OOXML (`.xlsx`, `.docx`, `.pptx`):** leer y editar una celda/párrafo/diapositiva; abrir el archivo resultante en LibreOffice/Office y verificar que estilos, imágenes y gráficos originales se conservaron intactos. En `.xlsx` con fórmulas, comprobar que se avisa que no se recalculan y se conservan las fórmulas.
- [ ] **Audio** (`.mp3` con etiquetas ID3 y carátula): muestra título, artista, álbum y portada en la barra persistente; crear/reproducir `.m3u`.
- [ ] **Video** (`.mp4`/`.webm`): reproducción fluida + cargar subtítulos `.srt` y `.vtt` sincronizados.
- [ ] **HTML / SVG aislado:** abrir un `.html` con `<script>alert(1)</script>` y comprobar que **no ejecuta JS ni accede a cookies/token** (`iframe sandbox` + `CSP: sandbox`).
- [ ] **ZIP / TAR / GZ:** listar contenido, extraer a subcarpeta nueva y crear un ZIP nuevo.
- [ ] **APK:** abrir un `.apk` real y comprobar que muestra paquete, versión y permisos decodificados del `AndroidManifest.xml`.
- [ ] **EPUB y CBZ:** avanzar capítulos/páginas, cerrar y volver a abrir verificando que recuerda la última posición.
- [ ] **EML, VCF, ICS, TTF/WOFF2, GPX:** previsualizar cada formato; en `.eml`, extraer un adjunto a la carpeta.
- [ ] **Formato no soportado (`.bin` o `.exe`):** muestra metadatos reales (nombre, tamaño, fecha, tipo) y aviso claro sin intentar ejecutarlo (`FG-104`).

### 2.3 Modos, Pizarra, Temas y Constructor Modular (`H9`, `H10`)
- [ ] **Modo Música:** reproducir una pista y cambiar de carpeta/pestaña comprobando que la barra inferior sigue sonando sin cortarse.
- [ ] **Modo Fotos / Lectura / Video:** probar navegación dedicada en cada modo.
- [ ] **Pizarra Canvas:** dibujar trazos, rectángulo, texto, deshacer y guardar como PNG dentro de la carpeta.
- [ ] **Temas y densidad:** alternar Claro / Oscuro / Aero / Sepia y Compacta / Cómoda / Amplia; recargar y verificar persistencia.
- [ ] **Constructor Modular (`🧩 Plantilla`):** armar una plantilla combinando módulos, guardar `.fg-template.json` y exportar HTML autónomo; abrir el HTML exportado **sin internet** (DevTools → Red: 0 peticiones externas).

---

## 3. QA Manual en Red Real — Compartir y Colaborar (`H3` y `H4`)

**Requisitos:** PC con Click2Site + teléfono o segunda PC en otra red (p. ej. datos móviles).
- [ ] Intentar compartir una carpeta que contenga un `.env` falso con `API_KEY=sk-...`: **debe bloquear** hasta confirmación explícita.
- [ ] Crear sala con contraseña (≥ 8 caracteres), link de **Ver** y link de **Editar**, y activar túnel público tras la pantalla de confirmación.
- [ ] Escanear el **QR** desde el teléfono:
  - [ ] Sin contraseña correcta → rechazado (`401`).
  - [ ] Tras varios intentos fallidos → bloqueo `429`.
  - [ ] Con link de **Ver**: puede ver archivos; cualquier intento de editar/subir devuelve `403`.
  - [ ] Con **"Obligar a seguir"** activo: al cambiar de archivo en la PC, el teléfono actualiza en `< 2 s`; intentar abrir otro archivo por URL directa devuelve `403`.
  - [ ] Con link de **Editar**: editar texto y subir un archivo en partes; provocar conflicto editando simultáneamente y comprobar que **se conservan ambas versiones** y existe historial.
- [ ] Pulsar **Expulsar** sobre un invitado: su siguiente acción falla al instante (`401`).
- [ ] Pulsar **Cerrar sala**: el túnel se detiene y los invitados pierden acceso al instante.

---

## 4. QA Manual — "Abrir con Fischglas" (Paso 4B)

- [ ] **Windows (instalador `HKCU` + desinstalador):**
  - [ ] En el Paso 3 del instalador, desplegar *Opción «Abrir con Fischglas»* y confirmar que **todos los grupos vienen desactivados por defecto (No)**.
  - [ ] Marcar solo 1 grupo (p. ej. *Imágenes*), instalar sin privilegios de administrador y comprobar en el Paso 5 que el botón **Abrir Configuración › Aplicaciones predeterminadas** abre `ms-settings:defaultapps`.
  - [ ] Clic derecho en un `.png` → *Abrir con* → aparece Fischglas sin haberse vuelto predeterminado.
  - [ ] Al abrirlo, se carga directo en el visor en **modo solo lectura** con aviso y botón explícito *Habilitar edición…*; intentar escapar de la carpeta contenedora es rechazado (`403`).
  - [ ] Abrir un `.exe` con *Abrir con* → muestra solo metadatos (`FG-104`) y jamás lo ejecuta.
  - [ ] Ejecutar `click2site-uninstall.exe` y verificar con `reg query HKCU\Software\Classes\Fischglas.File` y `reg query HKCU\Software\RegisteredApplications` que **no queda ninguna clave huérfana** y que `UserChoice` no fue modificada.
- [ ] **Linux:** instalar `.desktop`, comprobar `Exec="…" %F` y `MimeType=` de los 21 visores, y verificar que aparece en "Abrir con" del gestor de archivos sin cambiar la app predeterminada del usuario.
- [ ] **macOS:** clic derecho → *Abrir con* muestra la app como opción secundaria (`LSHandlerRank=Alternate`) y soporta documentos en sitio (`LSSupportsOpeningDocumentsInPlace`).
- [ ] **Instancia única PC:** con la app abierta, ejecutar `click2site-ui "ruta con espacios/foto.png"`: reutiliza la ventana existente mediante `127.0.0.1` + token sin abrir una segunda instancia.
- [ ] **Android (`content://`):** abrir un `.png`, un `.pdf` y un archivo desconocido desde *Archivos* / *WhatsApp* eligiendo Fischglas; verificar que no solicita `MANAGE_EXTERNAL_STORAGE`, solicita permiso persistente cuando el proveedor lo ofrece y no expone el resto del almacenamiento.

---

## 5. QA Manual — Publicación Web, QR y Proveedores

- [ ] Desde el Explorador, tocar **Publicar carpeta**: el asistente carga la carpeta elegida, genera vista previa en `127.0.0.1` y publica solo tras confirmación explícita.
- [ ] En Paso 4 y en **Mis sitios**, tocar el botón **QR** de un sitio encendido y escanearlo desde el teléfono.
- [ ] Probar al menos 1 publicación estática real (Netlify, Vercel o Cloudflare Workers) y verificar rollback local/remoto.
- [ ] Probar **Editor Visual de Páginas** (cambiar tema, guardar, actualizar en caliente conservando URL).

---

## 6. QA Manual — Instaladores Limpios (3 SO)

- [ ] **Windows (`dist/Click2Site-setup-windows-amd64.exe`):** instalar en usuario estándar (sin admin), comprobar acceso directo, entrada en *Aplicaciones instaladas* (`HKCU`) y desinstalación limpia con `click2site-uninstall.exe`.
- [ ] **Linux (`dist/Click2Site-setup-linux-amd64`):** instalar y lanzar desde menú/terminal.
- [ ] **macOS (`dist/Click2Site-app_macos_arm64.tar.gz`):** abrir `Click2Site.app` y verificar funcionamiento.

---

## 7. QA Manual — Teléfono Android Físico (tras Pasos 6 y 7)

- [ ] **Arranque en frío y tamaño APK (Paso 6):** anotar tamaño del APK, tiempo hasta primera pantalla y consumo de RAM en dispositivo real.
- [ ] **Permisos explicados (`H6-02`):** primero aparece explicación clara; si el usuario niega acceso global, funciona el modo reducido (solo carpetas elegidas) sin cerrarse.
- [ ] **Rendimiento 1.000+ fotos (`H6-01`):** abrir carpeta de cámara real con >1.000 imágenes; verificar scroll fluido, miniaturas perezosas y sin OOM.
- [ ] **Usabilidad táctil:** botones con área táctil ≥ 44 px, rotación vertical/horizontal sin perder estado, botón **Atrás** físico navega dentro de carpetas/visores antes de salir (`H6-05`).
- [ ] **Audio en segundo plano:** reproducir MP3, bloquear pantalla y controlar pausa/siguiente desde notificación (`MediaSession`).
- [ ] **"Abrir con" / "Compartir con" (`content://`):** abrir imagen, PDF y archivo no soportado desde WhatsApp/Archivos/Descargas; verificar que abre sin pedir `MANAGE_EXTERNAL_STORAGE` y sin exponer el resto del disco.
- [ ] **Modo invitado en sala:** escanear QR de sala creada en PC y navegar/seguir al presentador desde Android.

---

## 8. QA Manual — iPhone Físico (cuando haya macOS + Xcode, `H8-03`)

- [ ] Compilar desde `mobile/` con `npx cap add ios` + fusión de `Info.plist.additions.xml`.
- [ ] Abrir carpeta/archivos mediante la app *Archivos* (`Files` / Document Picker) y verificar visores.
- [ ] Probar reproducción de audio en segundo plano y "Abrir en..." desde otra app con los UTI declarados.
