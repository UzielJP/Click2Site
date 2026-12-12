---
name: click2site-make-page
description: Inspeccionar una carpeta, generar un sitio web usando la estructura de templates (`click2site scaffold`) o diseño a medida, personalizar su estética (CSS/HTML/JS) y publicarlo en internet desde esta PC usando `click2site`. Usar cuando el usuario pida armar, diseñar, generar o publicar una página web.
---

# Crear, diseñar y publicar una página con click2site (`click2site-make-page`)

Esta skill te permite inspeccionar cualquier carpeta del usuario, armar una base funcional con `click2site scaffold` (o diseñar un sitio a medida), elevar la calidad visual personalizando el CSS/HTML y publicarlo a internet desde su propia PC.

> **FILOSOFÍA DE DISEÑO (Piso estructural, Libertad creativa):**
> Los templates integrados (`file-gallery`, `photo-wall`, `landing`, `docs`, `wasm-games`) son un **acelerador estructural**, no una cárcel estética:
> 1. **Usá `click2site scaffold` como base funcional** cuando haya archivos en la carpeta: copia automáticamente los assets a `site/assets/` o `site/games/`, genera el contrato `site/content.json`, configura `site/.prompt2site.json` (incluyendo cabeceras `COOP`/`COEP` para WebAssembly) y provee la lógica de visores, búsqueda, lightbox o reproductor WASM.
> 2. **Personalizá y elevá el diseño:** Una vez ejecutado `scaffold`, **tenés total libertad para mejorar `site/style.css`, `site/index.html` y `site/app.js`** (paletas de colores a medida, tipografías expresivas, hero sections, animaciones sutiles, mejores tarjetas o layouts adaptados a la temática del usuario), cuidando no romper los IDs ni enlaces de los scripts existentes.
> 3. **Modo 100% a medida (Custom UI):** Si el usuario pide una landing creativa, portafolio, dashboard o experiencia interactiva donde ningún template aporta valor estructural, diseñá directamente `site/index.html`, CSS y JS desde cero con tu mejor criterio de diseño frontend.

---

## Flujo paso a paso

### Paso 1: Verificar requisitos del entorno
```bash
click2site doctor --json
```
- Si falta `cloudflared`, ejecutá `click2site doctor --fix` para descargarlo automáticamente con verificación SHA256.
- Si el usuario tiene el servidor MCP configurado (`click2site mcp-serve`), también podés usar las tools MCP equivalentes (`inspect_directory`, `list_templates`, `scaffold_site`, `publish_site`, `site_status`, `stop_site`).

### Paso 2: Inspeccionar la carpeta
```bash
click2site inspect <carpeta> --json
```
- Analiza los archivos sin modificar nada y devuelve `suggestedTemplate`, `confidence`, `fileCount`, `totalBytes`, `items` y un borrador de `content.json`.
- Templates estructurales disponibles:
  - `wasm-games`: catálogo y reproductor de juegos/demos WebAssembly (`.wasm`) con cabeceras COOP/COEP automáticas.
  - `photo-wall`: galería fotográfica estilo masonry con visor lightbox y navegación por teclado.
  - `docs`: visor de documentación con barra lateral para Markdown (`.md`), texto (`.txt`) y PDFs (`.pdf`).
  - `landing`: estructura de presentación con hero, tarjetas destacadas y CTA.
  - `file-gallery`: explorador universal de archivos con búsqueda, filtro por tipo, vista previa y descarga.

### Paso 3: Generar la estructura base con `scaffold` (o crear `site/` a medida)
```bash
click2site scaffold <carpeta> [--template <T>] [--force] --json
```
- `scaffold` crea `<carpeta>/site/` copiando los archivos del template, los assets del usuario (`site/assets/` o `site/games/`), el contrato `site/content.json` y la configuración `site/.prompt2site.json`.
- **REGLA CRÍTICA:** Nunca modifiques, renombres ni borres los archivos originales del usuario fuera de `site/`.

### Paso 4: Personalizar contenido y estética (Libertad creativa)
- **Datos (`site/content.json`):** Mejorá `title`, `description`, `theme` (`"dark"`, `"light"`, `"auto"`) y las descripciones de cada elemento en `items` (no agregues claves desconocidas en la raíz; usá `items[].extra` para metadatos adicionales).
- **Estética y UI (`site/style.css`, `site/index.html`, `site/app.js`):**
  - Adaptá las variables CSS (`--bg`, `--surface`, `--text`, `--accent`, etc. en `reset.css` o `style.css`), tipografías, gradientes, bordes, sombras y espaciados para que el sitio tenga identidad propia acorde al pedido del usuario.
  - Podés enriquecer `site/index.html` con secciones adicionales, encabezados personalizados, íconos SVG o mejoras visuales, manteniendo válidas las rutas locales a los assets copiados.

### Paso 5: Previsualización de publicación (sin `--yes`, código 2)
```bash
click2site publish <carpeta> --name <nombre-del-sitio> --json
```
- Sin `--yes`, `click2site publish` congela la release, ejecuta el escáner de secretos y devuelve el resumen saliendo con **código 2**.

### Paso 6: Pedir confirmación humana explícita
- Mostrale al usuario el resumen exacto (archivos, tamaño total, modo de túnel, advertencias) y **esperá su aprobación explícita** antes de exponer el sitio a internet.

### Paso 7: Publicar efectivamente (con `--yes`)
Una vez aprobado por el usuario:
```bash
click2site publish <carpeta> --name <nombre-del-sitio> --yes --json
```
- **IMPORTANTE:** `click2site publish --yes` inicia y desacopla automáticamente el demonio en segundo plano, levanta el túnel, espera la URL pública y termina solo. **NO ejecutes `click2site daemon` manualmente** ni ejecutes `click2site stop` después de publicar (salvo que el usuario pida explícitamente dar de baja el sitio).

### Paso 8: Verificar disponibilidad e informar
- Verificá que la URL pública responda:
  ```bash
  curl -I <publicUrl>
  ```
- Entregale al usuario la `publicUrl`, la `localUrl` y recordale que el modo `quick` utiliza una URL temporal de Cloudflare pensada para pruebas.
