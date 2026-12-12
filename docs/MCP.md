# Servidor MCP de `Click2Site` (`click2site`)

`Click2Site` incluye un servidor **Model Context Protocol (MCP)** nativo en el subcomando `click2site mcp-serve`. Habla JSON-RPC 2.0 sobre `stdin`/`stdout` (transporte `stdio`) usando únicamente la biblioteca estándar de Go y se comunica con el demonio local estrictamente en `127.0.0.1` (R1 — nunca abre APIs de red externas).

---

## 1. Configuración en clientes MCP

### Claude Desktop (`claude_desktop_config.json`)

- **macOS:** `~/Library/Application Support/Claude/claude_desktop_config.json`
- **Windows:** `%APPDATA%\Claude\claude_desktop_config.json`
- **Linux:** `~/.config/Claude/claude_desktop_config.json`

```json
{
  "mcpServers": {
    "click2site": {
      "command": "click2site",
      "args": ["mcp-serve"]
    }
  }
}
```

### Cursor (`.cursor/mcp.json`)

```json
{
  "mcpServers": {
    "click2site": {
      "command": "click2site",
      "args": ["mcp-serve"]
    }
  }
}
```

### Antigravity / Claude Code / Gemini CLI

Agregá el servidor stdio con el comando `click2site` y el argumento `mcp-serve` en la sección `mcpServers` de tu configuración de agente.

---

## 2. Tools expuestas (9 herramientas)

| Tool | Parámetros | Descripción |
|---|---|---|
| `inspect_directory` | `path` *(string, req)* | Inspecciona una carpeta, clasifica archivos con metadatos deterministas (tipo, tamaño, fecha), sugiere el template ideal y devuelve un borrador de `content.json`. |
| `list_templates` | *(ninguno)* | Lista las 20 plantillas embebidas con sus metadatos. |
| `scaffold_site` | `path` *(string, req)*, `template` *(string, opc)*, `content` *(object, opc)*, `force` *(bool, opc)* | Genera `<carpeta>/site/` completo (HTML/CSS/JS, assets, índice de búsqueda en `docs`/`file-gallery`, `content.json`, `.prompt2site.json`) y valida el resultado. |
| `preview_site` | `path` *(string, opc)*, `stop` *(bool, opc)*, `previewId` *(string, opc)* | Inicia o detiene una vista previa local aislada estrictamente en `127.0.0.1` sin abrir túnel ni publicar nada a internet (AG-1, R1). |
| `publish_site` | `path` *(string, req)*, `name` *(opc)*, `mode` *(`quick`\|`named`\|`ssh`, opc)*, `confirm` *(bool, opc)*, `releaseId` *(req con `confirm: true`)*, `allowPublicDb` *(bool, opc)* | **Con `confirm: false`:** escanea secretos y prepara una release congelada en `pending/` sin tocar lo publicado, devolviendo `releaseId` y `fileList` con hashes SHA-256. **Con `confirm: true`:** exige ese `releaseId` exacto para publicar. |
| `update_site` | `name` *(string, req)*, `confirm` *(bool, opc)*, `releaseId` *(req con `confirm: true`)*, `allowPublicDb` *(bool, opc)* | **Con `confirm: false`:** sincroniza cambios nuevos y prepara una release congelada aparte devolviendo `releaseId` sin tocar el sitio en línea. **Con `confirm: true`:** exige ese `releaseId` y actualiza en caliente conservando túnel y URL (AG-1). |
| `rollback_site` | `name` *(string, req)*, `confirm` *(bool, opc)*, `releaseId` *(req con `confirm: true`)* | **Con `confirm: false`:** lista las releases archivadas (`r-*`) con fecha, archivos y tamaño. **Con `confirm: true`:** exige el `releaseId` exacto y lo activa sin reiniciar el túnel (conserva la URL, AG-1 / EX-2). |
| `site_status` | *(ninguno)* | Devuelve el estado en vivo de todos los sitios publicados en el demonio (`GET /status` en `127.0.0.1`). |
| `stop_site` | `name` *(string, opc)*, `all` *(bool, opc)* | Detiene y apaga un sitio por nombre o todos los sitios (`all: true`). |

---

## 3. Regla de seguridad: `releaseId` obligatorio y rol del cliente MCP

Toda acción mutante sobre contenido publicado (`publish_site`, `update_site` y `rollback_site`) exige un flujo en dos pasos:

1. **Revisión previa (`confirm: false`):** el servidor prepara o lista la versión sin tocar el sitio activo y devuelve `requiresConfirmation: true` junto con el `releaseId` exacto (y archivos/hashes cuando corresponde).
2. **Activación (`confirm: true` + `releaseId`):** el servidor rechaza cualquier intento con `confirm: true` sin el `releaseId` exacto de la revisión previa.
3. **Responsabilidad del cliente MCP:** el servidor MCP valida el `releaseId` técnico y el escáner de secretos, pero **la confirmación humana final depende del cliente MCP** (configurá tu cliente para pedir aprobación antes de ejecutar tools con `confirm: true`).
4. **Sin API de red nueva (R1):** el transporte es exclusivamente `stdio` y la API del demonio sigue escuchando solo en `127.0.0.1`.

---

## 4. Prueba rápida desde la terminal

```bash
echo '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"0.1"}}}' | click2site mcp-serve
```
