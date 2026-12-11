# Contrato CLI JSON y códigos de salida (`--json` / `--json-stream`)

Todos los subcomandos de `prompt2site` que emiten salida estructurada con `--json` incluyen el campo entero `"schemaVersion": 1` en el nivel raíz del objeto JSON.

## Códigos de salida (Regla R8)

| Código | Significado | Cuándo ocurre |
|---|---|---|
| `0` | Éxito | La operación se completó normalmente. |
| `1` | Error | Argumentos inválidos, secretos bloqueados, falla del demonio, timeout de túnel (60 s), etc. |
| `2` | Requiere confirmación | `publish` sin `--yes` o `scaffold --update` sin `--yes` cuando hay cambios. |

## Formato estándar de error (`--json`)

Ante cualquier error en modo `--json`, `prompt2site` devuelve un objeto JSON válido por `stdout` y termina con código `1`:

```json
{
  "schemaVersion": 1,
  "error": {
    "code": "invalid_args",
    "message": "prompt2site inspect: se espera exactamente una carpeta"
  }
}
```

Cuando el error es por el escáner de secretos (`code: "secrets_found"`), `error.findings` incluye archivo, línea, tipo (`pattern`) y fragmento redactado con `[OCULTO]`:

```json
{
  "schemaVersion": 1,
  "error": {
    "code": "secrets_found",
    "message": "secretos encontrados",
    "findings": [
      {
        "file": "app.js",
        "pattern": "asignación de secreto",
        "line": 1,
        "snippet": "DB_PASSWORD=[OCULTO]"
      }
    ]
  }
}
```

### Códigos de error estables

- `invalid_args`: falta un parámetro obligatorio, flag desconocido o combinación inválida.
- `unknown_command`: subcomando no reconocido.
- `not_found`: `releaseId` o recurso inexistente.
- `invalid_config`: `.prompt2site.json` inválido.
- `secrets_found`: el escáner de secretos bloqueó la operación.
- `scaffold_error`: fallo generando, validando o sincronizando `site/`.
- `inspect_error`: fallo inspeccionando la carpeta origen.
- `preview_error`: fallo preparando o sirviendo la vista previa local.
- `daemon_error`: fallo conectando o invocando la API local del demonio.
- `tunnel_timeout`: el sitio está en local pero el túnel no entregó URL pública en 60 s.
- `autostart_error`: fallo registrando o quitando el arranque automático.
- `doctor_failed` / `doctor_fix_failed`: faltan requisitos obligatorios del entorno.
- `internal_error`: error interno de E/S o serialización.

---

## Esquemas por subcomando (`--json`)

### `inspect <carpeta> [--max-file-size N] --json`
Devuelve `schemaVersion`, `suggestedTemplate`, `confidence`, `fileCount`, `totalBytes`, `fileTypes`, `items`, `excluded` (opcional), `warnings` (opcional) y `content`.

### `scaffold <carpeta> [--template T] [--title ...] [--description ...] [--theme auto|dark|light] [--force] [--max-file-size N] --json`
Devuelve `schemaVersion`, `template`, `outputDir`, `backupDir` (solo con `--force`), `files`, `bytes`, `contentPath`, `configPath` y `warnings`.

### `scaffold <carpeta> --update [--yes] [--max-file-size N] --json`
Devuelve `schemaVersion`, `template`, `outputDir`, `applied`, `requiresConfirmation`, `added`, `modified`, `removed` y `warnings`. Sin `--yes` y con cambios sale con código `2`.

### `preview <carpeta> [--max-file-size N] [--allow-secrets] --json`
Devuelve `schemaVersion`, `url` (`http://127.0.0.1:<puerto>`), `folder`, `files`, `bytes`, `excluded`, `unreviewed` y `warnings`. Se detiene con `Ctrl+C` (código `0`).

### `publish <carpeta> [flags] --json`
- **Sin `--yes` (código `2`):** devuelve `schemaVersion`, `requiresConfirmation: true`, `releaseId`, `site`, `folder`, `files`, `bytes`, `fileList` (`path`, `size`, `sha256`), `excluded`, `unreviewed`, `warnings`, `mode`, `port` y `hint` (si hubo archivos excluidos por tamaño).
- **Con `--yes` (código `0`):** devuelve `schemaVersion`, `site`, `releaseId`, `mode`, `localUrl` y `publicUrl`.
- **Timeout de túnel a los 60 s (código `1`):** devuelve `schemaVersion`, `site`, `releaseId`, `mode`, `localUrl`, `publicUrl: ""`, `timedOut: true` y `error.code: "tunnel_timeout"`.

### `status --json`
Devuelve `schemaVersion`, `sites` (lista con `name`, `mode`, `port`, `localUrl`, `publicUrl`, `status`, `healthy`, `createdAt`, `lastRecovery`) y `autostart` (`bool`).

### `logs <sitio> --json`
Devuelve `schemaVersion` y `events` (`[{ts, msg}]`).

### `stop <sitio> | --all --json`
Devuelve `schemaVersion` y `stopped` (`[]string`).

### `autostart on|off --json`
Devuelve `schemaVersion` y `autostart` (`bool`).

### `doctor [--fix] --json`
Devuelve `schemaVersion`, `checks` (`[{name, status, detail}]`), `ok` (`bool`) y `error` cuando `ok` es `false` (código `1`).

### `templates --json`
Devuelve `schemaVersion` y `templates` (lista completa de las 20 plantillas registradas en el motor, usada dinámicamente por la app `ui/`).

### `connections list|save|delete|consent-file --json`
Gestiona credenciales en el almacén seguro (`internal/secrets`, nunca imprime valores). `delete` sin `--yes` sale con código `2` e indica `affectedSites`.

### `cloudflare guide|validate-token|verify|create-tunnel|cleanup-tunnel --json`
Guía paso a paso, validación de token (rechaza Global API Key), verificación de dominio propio (`token`/`panel_route`/`dns`/`ok`) y creación/limpieza por API acotada (`code 2` sin `--yes`).

### `dns guide|check|diagnose|cf-create|cf-delete --json`
Registros DNS listos para copiar, comprobación de propagación (sistema + público con `--allow-external`), diagnóstico de problemas y creación/deshacer en Cloudflare (`code 2` sin `--yes`).

### `vps add|list|keygen|trust|test|bootstrap|deploy|releases|rollback|status|remove|audit --json`
Gestión de servidores VPS propios (Ubuntu/Debian LTS + Caddy). `trust`, `bootstrap`, `deploy`, `rollback` y `remove` devuelven código `2` hasta recibir confirmación explícita (`--yes` o `--confirm-name <sitio>`).

### Confirmación aparte para bases SQLite (`publish --allow-public-db`)
Cuando una release contiene una base SQLite (`.sqlite`, `.sqlite3`, `.db`), `publish --yes` sin `--allow-public-db` devuelve código `2` con `"requiresSqliteConfirmation": true` porque se expone la base completa sin escaneo binario (PL-15).

---

## Eventos de progreso (`--json-stream`)

Disponible en `publish` y `doctor --fix`. Emite un objeto JSON compacto por línea (NDJSON):

```json
{"schemaVersion":1,"step":"prepare","status":"started","message":"Preparando y escaneando la release"}
{"schemaVersion":1,"step":"prepare","status":"ok","message":"Release rel-... preparada (3 archivos)","data":{"bytes":1240,"files":3,"releaseId":"rel-..."}}
{"schemaVersion":1,"step":"tunnel","status":"ok","message":"Sitio publicado en https://...","data":{"localUrl":"http://127.0.0.1:...","mode":"quick","publicUrl":"https://...","releaseId":"rel-...","site":"demo"}}
```

Campos garantizados en cada línea: `schemaVersion`, `step`, `status` (`started` | `ok` | `warn` | `error` | `needs_confirmation`) y `message`.
