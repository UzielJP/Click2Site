# Servidor MCP de `prompt2site`

`prompt2site` incluye un servidor **Model Context Protocol (MCP)** nativo en el subcomando `prompt2site mcp-serve`. Habla JSON-RPC 2.0 sobre `stdin`/`stdout` (transporte `stdio`) usando únicamente la biblioteca estándar de Go.

---

## 1. Configuración en clientes MCP

### Claude Desktop (`claude_desktop_config.json`)

- **macOS:** `~/Library/Application Support/Claude/claude_desktop_config.json`
- **Windows:** `%APPDATA%\Claude\claude_desktop_config.json`
- **Linux:** `~/.config/Claude/claude_desktop_config.json`

```json
{
  "mcpServers": {
    "prompt2site": {
      "command": "prompt2site",
      "args": ["mcp-serve"]
    }
  }
}
```

### Cursor (`.cursor/mcp.json`)

```json
{
  "mcpServers": {
    "prompt2site": {
      "command": "prompt2site",
      "args": ["mcp-serve"]
    }
  }
}
```

### Antigravity / Claude Code / Gemini CLI

Agregá el servidor stdio con el comando `prompt2site` y el argumento `mcp-serve` en la sección `mcpServers` de tu configuración de agente.

---

## 2. Tools expuestas

| Tool | Parámetros | Descripción |
|---|---|---|
| `inspect_directory` | `path` *(string, req)* | Inspecciona una carpeta, clasifica archivos, sugiere el template ideal y devuelve un borrador de `content.json`. |
| `list_templates` | *(ninguno)* | Lista los 5 templates embebidos (`docs`, `file-gallery`, `landing`, `photo-wall`, `wasm-games`) con sus metadatos. |
| `scaffold_site` | `path` *(string, req)*, `template` *(string, opc)*, `content` *(object, opc)*, `force` *(bool, opc)* | Genera `<carpeta>/site/` completo (HTML/CSS/JS, assets copiados, `content.json`, `.prompt2site.json`) y ejecuta la validación post-scaffold. |
| `publish_site` | `path` *(string, req)*, `name` *(string, opc)*, `mode` *(`quick`\|`named`\|`ssh`, opc)*, `confirm` *(bool, opc)*, `releaseId` *(string, req con `confirm: true`)* | **Con `confirm: false` (u omitido):** ejecuta el escáner de secretos y prepara la release en un área aparte sin modificar `current/`, devolviendo `releaseId` y `fileList` con hashes SHA-256 (`requiresConfirmation: true`). **Con `confirm: true`:** exige el `releaseId` de la revisión previa, publica exactamente esa release en el demonio y devuelve `localUrl` y `publicUrl`. |
| `site_status` | *(ninguno)* | Devuelve el estado en vivo de todos los sitios publicados en el demonio (`GET /status`). |
| `stop_site` | `name` *(string, opc)*, `all` *(bool, opc)* | Detiene y despublica un sitio por nombre o todos los sitios (`all: true`). |

---

## 3. Regla de seguridad: Confirmación humana obligatoria

La tool `publish_site` respeta el principio innegociable de `prompt2site`: **nada se expone a internet sin aprobación explícita del usuario**.

1. El agente llama primero a `publish_site` con `confirm: false`. Esto prepara la release aparte sin tocar el sitio en línea y devuelve un `releaseId` junto con los archivos y sus hashes SHA-256.
2. Muestra al usuario la cantidad de archivos, el tamaño total, el modo de túnel y cualquier advertencia.
3. Solo después de que el usuario confirme, el agente invoca `publish_site` con `confirm: true` y el `releaseId` exacto de la revisión (la confirmación humana final depende del cliente MCP).

---

## 4. Prueba rápida desde la terminal

Podés verificar el servidor MCP manualmente enviando mensajes JSON-RPC 2.0 por `stdin`:

```bash
echo '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"0.1"}}}' | prompt2site mcp-serve
```
