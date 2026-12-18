# Estrategia y Especificación Android — Fischglas

Este documento define qué funciones corren en Android, cómo degradan las que no aplican (siempre con mensaje claro, nunca falla silenciosa), el presupuesto de memoria para carpetas de 1.000+ archivos y la arquitectura objetivo de motor compartido con PC.

---

## 1. Matriz de Funciones en Android y Degradación Explícita

| Área / Función | En Android (v1 sobre motor Go, Plan A) | Degradación / Mensaje al usuario |
|---|---|---|
| **Explorador local** (navegar, buscar, ordenar, paginar 1.000+ archivos) | ✅ Soportada (con permiso de almacenamiento explicado) | Si el usuario niega acceso global (`MANAGE_EXTERNAL_STORAGE`), activa **modo reducido** (solo carpetas elegidas) con aviso visible: *"Modo reducido activo: solo vemos las carpetas que elegiste."* |
| **Operaciones CRUD + Papelera externa + Historial** | ✅ Soportada en el motor Go local (`127.0.0.1`) | Ante conflicto de nombre/versión muestra aviso y conserva copia paralela; nunca pisa silenciosamente. |
| **Visores de imagen, texto, MD, JSON, CSV, audio, video (+`.srt`/`.vtt`), HTML/SVG sandbox, VCF/ICS, fuentes, GPX, `unsupported`** | ✅ Soportados (mismos módulos JS que PC) | Códec de video no soportado por el teléfono → aviso claro + botón *Abrir con otra app*. |
| **ZIP/TAR/GZ, APK (AXML), EPUB, CBZ, OOXML (`.xlsx`/`.docx`/`.pptx`), EML, ID3, hashes, split/join, strip-meta, PDF ops** | ✅ Soportados con Plan A (motor Go empaquetado) | Si el motor Go aún no está activo (modo WebView puro), muestra aviso explícito: *"Esta función requiere el motor local de Fischglas (disponible en PC o compilación nativa Android)."* |
| **Visor PDF embebido en WebView** | 🟡 Degradación controlada hasta Paso 9 (`pdf.js`) | Android WebView no trae visor PDF nativo en todos los fabricantes → muestra metadatos + botones de operación (rotar/separar) + aviso claro *"Tu WebView no renderiza PDF embebido; podés abrirlo externamente o esperar el visor offline integrado."* |
| **"Abrir con Fischglas" / "Compartir con Fischglas" (`content://`)** | ✅ Soportada sin `MANAGE_EXTERNAL_STORAGE` | Abre el recurso suelto vía `openStandalone()` en solo lectura dentro de caché privada, sin exponer el resto del disco. |
| **Modo Música en segundo plano (`MediaSession`)** | ✅ Soportada con servicio en primer plano + notificación | Si el sistema revoca audio en segundo plano, muestra aviso para reanudar al volver a la app. |
| **Compartir: rol Invitado (escanear QR, seguir al presentador, editar/subir)** | ✅ Soportada (WebView/navegador) | Sin red → aviso *"Sin conexión con la sala"*. |
| **Compartir: crear salas públicas / túneles desde el teléfono** | ⛔ No en v1 (solo desde PC) | El botón de crear sala en Android muestra mensaje explícito: *"Las salas compartidas se crean desde PC; desde el teléfono podés explorar tus archivos o unirte como invitado por QR."* |
| **Publicación estática (Netlify/Vercel/Cloudflare/VPS) y Editor Visual de sitios** | ⛔ Solo en PC | Oculto en móvil; si se accede por ruta directa muestra aviso *"La publicación de sitios web está disponible en la versión de escritorio."* |
| **OCR local (`Tesseract.js`) y conversión video (`ffmpeg.wasm`)** | ⛔ Postergado a Paso 9 | No se ofrece hasta empaquetado offline aprobado. |

---

## 2. Presupuesto de Memoria y Rendimiento (1.000+ Archivos / Fotos)

| Recurso | Presupuesto objetivo en Android | Mecanismo implementado |
|---|---:|---|
| Tamaño de página API (`/explorer/list`) | **≤ 200 entradas / solicitud** | Paginación `offset`/`limit` en `internal/explorer` |
| Nodos DOM simultáneos en lista | **≤ 30 filas activas** | Virtualización con `FischglasCore.computeVisibleWindow(total, scrollTop, rowHeight, viewportHeight, overscan=6)` |
| Miniaturas cargadas a la vez | **≤ 24 visibles** | `loading="lazy"` + `decoding="async"` + liberación `URL.revokeObjectURL` al cerrar visor |
| Lectura máxima en memoria en visor texto/editor | **≤ 4 MiB en móvil** (32 MiB en PC) | Aviso explícito si supera el tope, ofreciendo descarga o apertura externa |
| Memoria WebView JS objetivo | **< 90 MiB** en carpeta de 1.000+ fotos | Sin precarga de blobs completos; solo metadatos livianos en memoria |
| Arranque en frío objetivo (Plan A) | **< 1.5 s** hasta primera lista | Binario Go único sin dependencias ni runtime JVM adicional |
| Objetivos táctiles (WCAG / Material) | **≥ 44 × 44 px** | Reglas CSS en `mobile/www/mobile.css` y media query táctil en `ui/app/frontend/style.css` |

---

## 3. Contrato Único `FileAdapter` (Sin Rutas Absolutas de PC)

El contrato definido en `ui/app/frontend/file-adapter-contract.js` (y validado con `node --test` en `ui/app/frontend/file-adapter.contract.test.js`) desacopla la UI del sistema operativo:

- Toda operación trabaja sobre **`relPath` relativo normalizado** (nunca rutas absolutas `C:\...` ni `/storage/emulated/0/...` en la interfaz pública de la UI).
- Incluye **`openStandalone(resourceRef)`** para abrir archivos sueltos recibidos por "Abrir con" (`click2site-ui <archivo>` en PC o `content://...` en Android) en **modo solo lectura**, con cárcel de rutas restringida y sin dar acceso al resto del disco.
- En el Paso 7 se unificaron los adaptadores: `mobile/www/mobile-adapter.js` (SAF) fue eliminado y `mobile/www/index.html` consume el mismo adaptador HTTP compartido (`shared/file-adapter.js`, sincronizado desde `ui/app/frontend/file-adapter.js`) + la capa nativa Kotlin en `mobile/android-app/`.

---

## 4. Implementación Android Completa sobre Motor Go (Paso 7) y Estado de Compilación

- **Adaptador unificado:** `mobile-adapter.js` (SAF) eliminado; PC y Android usan exactamente `file-adapter.js` + `file-adapter-contract.js` (validados por `file-adapter.contract.test.js`, incluyendo test de paginación + virtualización con 1.500 fotos).
- **Capa nativa Kotlin (`mobile/android-app/`):**
  - `FischglasEngineService.kt`: `ForegroundService` con notificación persistente, supervisión/reinicio con backoff si Android cierra el motor, y almacenamiento del token exclusivamente en `filesDir/fischglas-state/daemon.json` (`0600`, jamás logueado).
  - `StoragePermissionHelper.kt` + pantalla explicativa previa en `mobile/www/index.html`: explica por qué se solicita `MANAGE_EXTERNAL_STORAGE` solo para el explorador completo y ofrece **modo reducido** (`OpenDocumentTree` / carpeta privada) si se niega.
  - `StandaloneIntentHandler.kt`: recibe `content://` (`ACTION_VIEW`, `ACTION_SEND`, `ACTION_SEND_MULTIPLE`), solicita permiso persistente cuando el proveedor lo ofrece y copia solo ese archivo (tope 128 MiB) a `cacheDir/standalone/<uuid>/` en solo lectura sin exponer el resto del disco.
  - `FischglasMediaController.kt` + `MainActivity.kt`: `MediaSessionCompat` para música en segundo plano, botón atrás (`OnBackPressedCallback` → `__FG_ON_BACK__`), preservación al rotar (`configChanges` + `sessionStorage`) e inyección de cabecera de token en loopback `WebViewClient` (sin exponer el token en URLs).
  - `network_security_config.xml`: cleartext HTTP deshabilitado globalmente y permitido únicamente en `127.0.0.1` y `localhost`.
- **Compilación real verificada en Windows y CI (`scripts/build-android-apk.ps1` y `scripts/build-android-apk.sh`):**
  - Cross-compilación `GOOS=android GOARCH=arm64 CGO_ENABLED=1` con NDK `27.2.12479018` (`aarch64-linux-android24-clang`, alineación 16 KB `-Wl,-z,max-page-size=16384`): **`libfischglas.so` = 10,89 MB**.
  - Compilación Gradle `8.10.2` (`AGP 8.7.2`, Android SDK 35, JDK 21) `gradle assembleDebug --no-daemon`: **`dist/Fischglas-android-arm64-debug.apk` = 13,36 MB** (verificadas las entradas `lib/arm64-v8a/libfischglas.so`, `assets/index.html`, `assets/icon-256.png`, `AndroidManifest.xml` y `classes.dex`, con checksum SHA-256 en `dist/android-checksums.txt`).
  - Estabilidad en tiempo de ejecución: `GOMEMLIMIT=64MiB`/`GOGC=50`/`TMPDIR`/`HOME`, drenaje de `stdout/stderr`, verificación `/health` + limpieza de `daemon.json` obsoleto, miniaturas JPEG ≤160×160 (`?thumb=1`), CORS loopback-only para reconexión multi-puerto, reescritura de medios al puerto vivo con cierre seguro de `HttpURLConnection`, `onTimeout` API 35 y recuperación `onRenderProcessGone`.
- **Estado honesto de verificación:** el binario nativo `libfischglas.so` y el APK instalable `dist/Fischglas-android-arm64-debug.apk` están compilados y cubiertos por tests Go `-race` y `node --test` (18/18); la prueba física en tu teléfono Android con este APK actualizado queda lista para validar.
