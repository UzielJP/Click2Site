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
- Si el Paso 6 confirma el **Plan A** (motor Go en Android en `127.0.0.1` con token privado), el adaptador HTTP de PC (`createHTTPFileAdapter`) pasa a ser **el mismo adaptador de Android**, eliminando `mobile-adapter.js` (SAF) y evitando duplicar lógica.
