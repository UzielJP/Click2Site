# Sistema de Templates en `prompt2site`

`prompt2site` incluye un motor de inspección y scaffolding determinista con **20 templates embebidos** (`go:embed`) en el binario, organizados en orden de prioridad declarativo (`internal/inspect/registry*.go`). Permite generar un sitio web completo dentro de `<carpeta>/site/` sin conexión a internet, sin pasos de compilación (`npm`/`node`) y sin requerir IA.

---

## 1. Flujo de trabajo

```bash
# 1. Inspeccionar la carpeta y ver el template sugerido con su motivo
prompt2site inspect ./mis-archivos

# 2. Listar todas las plantillas disponibles en el motor
prompt2site templates

# 3. Generar site/ con el template auto-detectado (o forzar uno con --template)
prompt2site scaffold ./mis-archivos
# o actualizar sin perder ediciones manuales:
prompt2site scaffold ./mis-archivos --update --yes

# 4. Previsualizar localmente en 127.0.0.1 o preparar publicación (código 2 sin --yes)
prompt2site preview ./mis-archivos
prompt2site publish ./mis-archivos --name mi-sitio
prompt2site publish ./mis-archivos --name mi-sitio --yes
```

---

## 2. Catálogo de templates (orden de detección)

| Orden | Template | Cuándo se sugiere (`inspect`) | Qué genera y cómo funciona |
|---|---|---|---|
| 1 | `static` | `index.html` en raíz y ningún `.wasm` | Copia tu web tal cual sin envolverla (`--spa`, `--clean-urls`); avisa si detecta `package.json` sin compilar. |
| 1b | `app-bundle` | Manifiesto explícito `app-bundle.json` | Aplicación multipanel (texto Markdown, tablas y módulos WASM) con bus documentado `window.P2SBundle`. |
| 2 | `link-hub` | `links.json` y pocos archivos más | Página personal de enlaces (solo `https`, `http`, `mailto`), íconos SVG y tarjeta `.vcf` en el navegador. |
| 3 | `api-docs` | `openapi.json`, `swagger.json` o colección Postman JSON | Endpoints por etiqueta, esquemas desplegables, ejemplos `curl`/`fetch`; "Probar endpoint" apagado por defecto con aviso CORS. |
| 4 | `slides` | `slides.md`, `*.slides.md`, `slides: true` o `01-*.md` | Presentación con flechas, progreso, cuadrícula (`Esc`) y notas de presentador aclarando que son públicas. |
| 5 | `kanban` | `TODO.md`, `ROADMAP.md` o `BOARD.md` con columnas | Tablero de solo lectura por columnas `##`, filtro por etiqueta, porcentaje y línea de tiempo si hay fechas. |
| 6 | `wasm-games` | ≥1 archivo `.wasm` | Catálogo WebAssembly con cabeceras `COOP`/`COEP` para `SharedArrayBuffer` (`site/games/`). |
| 7 | `notebook-viewer` | ≥50 % `.ipynb` | Markdown, código, tablas, imágenes base64, índice, copiar celda y salidas HTML aisladas en `<iframe sandbox="">` sin scripts. |
| 8 | `3d-viewer` | ≥50 % modelos `.glb`, `.gltf`, `.stl`, `.obj` | Visor 3D interactivo con rotación táctil/ratón, zoom, luz, malla y aviso para modelos >10 MiB. |
| 9 | `retro-emulator` | ≥70 % ROMs `.nes`, `.gb`, `.gbc`, `.gba` (`.md` nunca cuenta) | Controles táctiles, teclado, guardado en navegador y núcleos solo por paquete opcional verificado (PL-13). |
| 10 | `sqlite-studio` | ≥50 % bases SQLite (`.sqlite`, `.sqlite3`, `.db`) | Copia en memoria, esquema/relaciones/paginación/consola; exige confirmación aparte `--allow-public-db` al publicar (PL-15). |
| 11 | `audio-player` | ≥70 % archivos de audio | Lista con portada, atajos (espacio/flechas), onda Web Audio por pista elegida y descarga desactivable. |
| 12 | `data-explorer` | ≥60 % CSV, TSV o JSON tabular | Tabla fluida (50.000 filas paginadas), búsqueda, filtros, estadísticas, gráficos SVG y aviso de datos públicos. |
| 13 | `changelog` | ≥3 `.md` con fecha (≥70 %) | Feed cronológico con etiquetas, tiempo de lectura, búsqueda, anterior/siguiente y enlace por entrada. |
| 14 | `before-after` | Pares `-v1`/`-v2` o `antes`/`despues`, o `.diff`/`.patch` | Cortina deslizable accesible por teclado, lupa, diferencia de píxeles y diffs unificados/divididos. |
| 15 | `code-viewer` | ≥60 % código fuente | Árbol de archivos, resaltado propio, copiar y vista previa HTML/CSS/JS en `<iframe sandbox="allow-scripts">` sin `allow-same-origin`. |
| 16 | `photo-wall`, `docs`, `landing`, `file-gallery` | Reglas base originales | Galería fotográfica, visor de documentación, presentación y galería universal de archivos. |

Todos los templates comparten `_shared/reset.css` y `_shared/utils.js`, son **responsivos (mobile-first)**, accesibles por teclado y soportan **modo oscuro/claro** automático (`prefers-color-scheme`) más botón de cambio manual.

---

## 3. Contrato `site/content.json`

Todos los templates consumen `./content.json` al cargar en el navegador. El esquema se valida de forma estricta con `json.Decoder.DisallowUnknownFields()` (cualquier clave desconocida en el nivel raíz o en un item produce un error de validación).

```json
{
  "version": 1,
  "template": "wasm-games",
  "title": "Mis juegos WebAssembly",
  "description": "Colección personal de demos WASM",
  "theme": "dark",
  "items": [
    {
      "id": "doom",
      "name": "Doom",
      "description": "FPS clásico",
      "entry": "games/doom/index.html",
      "thumb": "games/doom.png",
      "type": "wasm",
      "extra": {
        "size": 4194304,
        "extension": ".wasm"
      }
    }
  ]
}
```

### Campos de `content.json`

| Campo | Tipo | Obligatorio | Descripción |
|---|---|---|---|
| `version` | `int` | Sí | Siempre `1`. |
| `template` | `string` | Sí | Nombre del template (`wasm-games`, `photo-wall`, `docs`, `landing`, `file-gallery`). |
| `title` | `string` | Sí | Título principal del sitio. |
| `description` | `string` | No | Subtítulo o descripción general. |
| `theme` | `string` | No | `"dark"`, `"light"` o `"auto"` (por defecto `"auto"`). |
| `items` | `array` | Sí | Lista de elementos del sitio (puede ser `[]` en `landing`). |
| `items[].id` | `string` | Sí | Identificador único (slug). |
| `items[].name` | `string` | Sí | Nombre visible del elemento. |
| `items[].entry` | `string` | No* | Ruta relativa dentro de `site/` al archivo principal (obligatorio en `wasm-games`, `photo-wall`, `docs`, `file-gallery`). |
| `items[].thumb` | `string` | No | Ruta relativa dentro de `site/` a la miniatura. |
| `items[].type` | `string` | No | Uno de: `"wasm"`, `"image"`, `"pdf"`, `"doc"`, `"audio"`, `"video"`, `"markdown"`, `"data"`, `"other"`. |
| `items[].extra` | `object` | No | Mapa libre de metadatos adicionales (`size`, `extension`, `html`, etc.). |

---

## 4. Cómo agregar o modificar un template

1. Creá una carpeta bajo `templates/<nombre-del-template>/` con:
   - `template.json` (metadatos: `name`, `version: 1`, `displayName`, `description`, `triggers`, `requiredItemFields`, `prompt2siteConfig`).
   - `index.html` (debe enlazar `./reset.css`, `./style.css`, `./utils.js` y `./app.js`).
   - `style.css` (estilos específicos usando las variables CSS de `reset.css`).
   - `app.js` (consume `Prompt2siteUtils.loadContent()`).
2. Agregá el directorio a la directiva `//go:embed` en `templates/embed.go`.
3. Ejecutá `go test ./internal/templates/... ./internal/scaffold/...` para verificar que el contrato y el validador post-scaffold pasen en verde.
