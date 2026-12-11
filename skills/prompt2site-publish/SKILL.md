---
name: prompt2site-publish
description: Crear, personalizar y publicar una página web con el contenido de una carpeta en internet desde esta PC usando el comando `prompt2site`. Usar cuando el usuario pida hacer, publicar, actualizar o ver el estado de una página o sitio web.
---

# Publicar un sitio con prompt2site

Esta skill te permite tomar los archivos de una carpeta, armar un sitio web (aprovechando la estructura de templates o diseñándolo a medida), personalizar su estética y exponerlo a internet directamente desde la computadora del usuario usando `prompt2site`.

---

## 1. Verificación inicial de requisitos

Antes de hacer nada, verificá que el entorno cuente con lo necesario:

```bash
prompt2site doctor --json
```

- Si falta `cloudflared`, ejecutá `prompt2site doctor --fix` para descargarlo automáticamente desde la release oficial de Cloudflare.
- Si falta `ssh`, avisale al usuario (el modo `quick` funciona igualmente sin `ssh`, pero `ssh` sirve de respaldo).
- Si algún puerto o permiso está bloqueado, revisá el detalle del JSON devuelto.

---

## 2. Armar y diseñar el sitio en `<carpeta>/site/`

> **FILOSOFÍA DE DISEÑO (Estructura rápida + Libertad creativa):**
> Los templates (`wasm-games`, `photo-wall`, `docs`, `landing`, `file-gallery`) son una **base estructural funcional**, no un límite visual. Usalos para resolver rápido la copia de archivos, el contrato `content.json` y los visores interactivos, y luego **personalizá libremente el CSS y el HTML** para que la página se vea única y profesional; o diseñá `site/` desde cero si el pedido lo amerita.

1. **Inspeccioná la carpeta con `prompt2site inspect`:**
   ```bash
   prompt2site inspect <carpeta> --json
   ```
2. **Generá la base en `site/` con `prompt2site scaffold` (o creá un diseño a medida):**
   ```bash
   prompt2site scaffold <carpeta> [--template X] [--force] --json
   ```
   > **REGLA CRÍTICA:** Nunca modifiques, renombres ni borres los archivos originales del usuario fuera de `site/`.
3. **Personalizá contenido y estética (`content.json`, `style.css`, `index.html`):**
   - Ajustá `title`, `description`, `theme` (`"dark"`, `"light"`, `"auto"`) y las descripciones de `items` en `site/content.json`.
   - Mejorá libremente `site/style.css` y `site/index.html` (colores, fuentes, hero, tarjetas, animaciones, layout) para adaptarlo al estilo que busca el usuario, cuidando mantener funcionales los selectores de `app.js` y las rutas locales.
4. **Seguridad y privacidad:**
   - **NUNCA** coloques claves de API, contraseñas, tokens ni archivos `.env` dentro de `site/`.
   - `prompt2site` cuenta con un escáner estricto de secretos: si encuentra un patrón de clave privada o token, **bloqueará** la publicación.
5. **Configuración opcional (`site/.prompt2site.json`):**
   `prompt2site scaffold` ya genera `site/.prompt2site.json` automáticamente (incluyendo cabeceras COOP/COEP para `wasm-games`). Si creaste un sitio a medida o necesitás ajustarlo:
   - Para Single Page Applications (SPA):
     ```json
     {
       "version": 1,
       "spa": true
     }
     ```
   - Para URLs limpias (ej. `/acerca` sirve `/acerca.html`):
     ```json
     {
       "version": 1,
       "cleanUrls": true
     }
     ```
   - Para juegos o módulos WebAssembly (WASM) multihilo (requieren SharedArrayBuffer):
     ```json
     {
       "version": 1,
       "headers": {
         "Cross-Origin-Opener-Policy": "same-origin",
         "Cross-Origin-Embedder-Policy": "require-corp"
       }
     }
     ```

---

## 3. Publicar el sitio

### Paso 3.1: Previsualización y confirmación (código de salida 2)
Ejecutá `publish` sin `--yes`:

```bash
prompt2site publish <carpeta> --name <nombre-del-sitio> --json
```

- Este paso escanea secretos, prepara la release congelada en un área aparte (sin tocar el sitio publicado) y devuelve un `releaseId` junto con la lista de archivos y hashes SHA-256.
- **Sin `--yes`, el comando saldrá siempre con código de salida 2.**
- Mostrale al usuario el resumen exacto (cantidad de archivos, tamaño total, modo de túnel) y **pedí su confirmación explícita** antes de continuar.

### Paso 3.2: Exposición efectiva a internet (con `--yes --release <id>`)
Una vez que el usuario dé su aprobación, publicá exactamente la revisión aprobada usando su `releaseId`:

```bash
prompt2site publish <carpeta> --name <nombre-del-sitio> --yes --release <releaseId> --json
```

- `prompt2site` iniciará y desacoplará automáticamente el demonio en segundo plano, levantará el servidor local en `127.0.0.1`, activará el túnel, esperará la URL pública y finalizará el comando.
- **IMPORTANTE:** **NO ejecutes `prompt2site daemon` manualmente** ni ejecutes `prompt2site stop` después de publicar (salvo que el usuario pida explícitamente detener el sitio).
- Obtené la `publicUrl` de la respuesta JSON.
- Verificá de inmediato la disponibilidad con una solicitud HEAD:
  ```bash
  curl -I <publicUrl>
  ```
- Entregale al usuario la URL pública, el modo utilizado y las recomendaciones correspondientes.

---

## 4. Reglas sobre los modos de túnel

1. **Modo `quick` (por defecto):**
   - Utiliza Quick Tunnels de Cloudflare (`*.trycloudflare.com`).
   - **La URL es temporal y pensada exclusivamente para pruebas o demostraciones.**
   - Aclará siempre esto al usuario.
2. **Modo `named` (producción / permanente):**
   - Requiere un dominio propio en Cloudflare y configurar el túnel previamente (ver `docs/NAMED-TUNNEL.md`).
   - Entregá el token mediante `--token-file` o `--token-stdin` (nunca como argumento en la línea de comandos; mientras no llegue el llavero del sistema en CS-1, se guarda en `state.json` con permisos `0600`):
     ```bash
     prompt2site publish <carpeta> --name <nombre> --mode named --port <puerto> --public-url https://tudominio.com --token-file <archivo-token> --yes
     ```
     O por entrada estándar:
     ```bash
     prompt2site publish <carpeta> --name <nombre> --mode named --port <puerto> --public-url https://tudominio.com --token-stdin --yes < <archivo-token>
     ```
3. **Modo `ssh` (respaldo):**
   - Utiliza `localhost.run` mediante el cliente SSH del sistema. Es automático como respaldo si `cloudflared` falla.

---

## 5. Operaciones posteriores

- **Ver sitios activos y salud:**
  ```bash
  prompt2site status --json
  ```
- **Ver registros y eventos de recuperación:**
  ```bash
  prompt2site logs <nombre-del-sitio> --json
  ```
- **Actualizar el contenido:**
  Modificá los archivos en `site/` y ejecutá nuevamente `prompt2site publish <carpeta> --name <nombre-del-sitio> --yes`. El reemplazo de la release es atómico y sin corte de servicio.
- **Detener un sitio:**
  ```bash
  prompt2site stop <nombre-del-sitio>
  ```
- **Detener todo el demonio:**
  ```bash
  prompt2site stop --all
  ```
