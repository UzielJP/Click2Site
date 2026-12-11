# API HTTP local del demonio (`prompt2site daemon`)

El demonio escucha **exclusivamente en `127.0.0.1`** sobre un puerto efímero y publica su dirección y token aleatorio en `<estado>/daemon.json` (permisos `0600`).

## Autenticación

Todas las rutas exigen el token de `daemon.json` mediante una de estas cabeceras:
- `X-Prompt2site-Token: <token>`
- `Authorization: Bearer <token>`

Sin token válido, el demonio responde `401 Unauthorized` con `{"error": "no autorizado"}`. El token nunca se registra en logs ni respuestas.

---

## Rutas

### `GET /health`
Comprueba que el demonio está vivo.
- **200 OK:** `{"ok": true}`

### `GET /version`
Permite a la CLI y a la app de escritorio (`ui/`) verificar compatibilidad con el motor.
- **200 OK:**
  ```json
  {
    "version": "dev",
    "apiVersion": 1,
    "schemaVersion": 1
  }
  ```

### `GET /status`
Devuelve todos los sitios registrados junto con la salud medida en caché por el supervisor (no ejecuta sondeos HTTP públicos síncronos en cada consulta).
- **200 OK:**
  ```json
  {
    "sites": [
      {
        "name": "demo",
        "mode": "quick",
        "port": 54321,
        "localUrl": "http://127.0.0.1:54321",
        "publicUrl": "https://ejemplo.trycloudflare.com",
        "status": "running",
        "healthy": true,
        "createdAt": "2026-12-10T12:00:00Z",
        "lastRecovery": ""
      }
    ]
  }
  ```

### `POST /publish`
Activa una release preparada (`releaseId`) o prepara y activa una carpeta `siteDir`. Si el sitio ya está activo con modo/puerto/respaldo compatibles, realiza cambio en caliente sin reiniciar el túnel (y si cambian cabeceras/SPA/cleanUrls, reinicia solo el servidor local en el mismo puerto).
- **Cuerpo JSON:**
  ```json
  {
    "name": "demo",
    "folder": "/ruta/al/proyecto",
    "siteDir": "/ruta/al/proyecto/site",
    "releaseId": "rel-20261210-120000-abcd1234",
    "mode": "quick",
    "port": 0,
    "allowSecrets": false,
    "maxFileSize": 0,
    "publicURL": "",
    "tunnelToken": "",
    "modes": ["quick", "ssh"]
  }
  ```
- **200 OK:** `{"site": "demo", "releaseId": "rel-...", "mode": "quick", "localUrl": "http://127.0.0.1:54321", "files": 4, "bytes": 1200}`
- **400 Bad Request:** parámetros inválidos, `.prompt2site.json` inválido, `releaseId` no encontrado o `{"error": "secretos encontrados", "findings": [...]}` (con valores redactados `[OCULTO]`).
- **500 Internal Server Error:** `{"error": "..."}`

### `GET /logs?name=<sitio>`
Devuelve los últimos eventos en memoria (anillo de 500 eventos; si `name` está vacío devuelve todos). Nunca contiene secretos ni tokens.
- **200 OK:** `{"events": [{"ts": "...", "site": "demo", "msg": "..."}]}`

### `POST /stop`
Detiene uno o todos los sitios y los marca `stopped` en `state.json`.
- **Cuerpo JSON:** `{"name": "demo"}` o `{"all": true}`
- **200 OK:** `{"stopped": ["demo"]}`
- **400 Bad Request:** `{"error": "se espera un nombre de sitio"}`

### `GET /preview`
Lista las vistas previas locales activas (sin túnel).
- **200 OK:** `{"previews": [{"id": "prev-...", "folder": "...", "url": "http://127.0.0.1:..."}]}`

### `POST /preview`
Construye en un directorio temporal la release exacta que se publicaría (mismas exclusiones, escáner y `.prompt2site.json`) y la sirve en un puerto libre de `127.0.0.1`, sin abrir túnel ni modificar sitios publicados.
- **Cuerpo JSON:** `{"folder": "/ruta/proyecto", "siteDir": "/ruta/proyecto/site", "maxFileSize": 0, "allowSecrets": false}`
- **200 OK:** `{"id": "prev-...", "url": "http://127.0.0.1:...", "folder": "...", "files": 3, "bytes": 1024, "excluded": [...], "unreviewed": [...]}`
- **400 Bad Request:** configuración inválida o `{"error": "secretos encontrados", "findings": [...]}`.

### `POST /preview/stop`
Detiene una o todas las vistas previas locales y limpia sus directorios temporales.
- **Cuerpo JSON:** `{"id": "prev-..."}` o `{"all": true}`
- **200 OK:** `{"stopped": ["prev-..."]}`
- **404 Not Found:** `{"error": "vista previa no encontrada"}`

### `GET /connections`
Lista las credenciales guardadas (nombre, tipo, fecha de actualización y sitios afectados; **nunca** devuelve valores).
- **200 OK:** `{"backend": "windows-credman", "fileConsent": false, "connections": [{"name": "named:demo", "type": "cloudflare-named-tunnel", "updatedAt": "...", "affectedSites": ["demo"]}]}`

### `POST /connections/save`
Guarda una credencial en el almacén seguro (`internal/secrets`). Rechaza formatos de Global API Key de Cloudflare y valida tokens de túnel `cloudflare-named-tunnel`.
- **Cuerpo JSON:** `{"name": "named:demo", "type": "cloudflare-named-tunnel", "value": "<secreto>"}`
- **200 OK:** `{"saved": "named:demo", "type": "cloudflare-named-tunnel", "backend": "..."}`

### `POST /connections/delete`
Elimina una credencial previa confirmación. Sin `"confirm": true` responde `409 Conflict` indicando `affectedSites`.
- **Cuerpo JSON:** `{"name": "named:demo", "confirm": true}`
- **200 OK:** `{"deleted": "named:demo", "affectedSites": ["demo"]}`

### `POST /connections/consent-file`
Registra o revoca el consentimiento explícito para archivo `0600` cuando el llavero del sistema no está disponible.
- **Cuerpo JSON:** `{"allow": true}`

### `POST /sites/fallback`
Actualiza el orden de respaldo (`modes`) de un sitio y devuelve `urlChangeWarning` si pasar de `named` a `ssh`/`quick` cambiará la URL.
- **Cuerpo JSON:** `{"name": "demo", "modes": ["named", "ssh"]}`

### `POST /cloudflare/verify`
Verifica un sitio en modo `named` (DNS, respuesta HTTP y comparación con el servidor local) y distingue entre `token`, `panel_route`, `dns` y `ok`.
- **Cuerpo JSON:** `{"name": "demo", "publicUrl": "https://app.ejemplo.com", "port": 8080}`
