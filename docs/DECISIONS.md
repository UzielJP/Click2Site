# Decisiones

Decisiones tomadas durante la implementación. Regla (PLAN.md): ante dudas
menores, decidir y registrar acá.

## H0

- **Módulo Go: `prompt2site`** (aún no hay URL de repositorio; no se inventa una).
- **Stdlib únicamente**: sin dependencias externas en la v1 (más fácil de
  auditar, compilar y mantener; binario pequeño).
- **Códigos de salida**: 0 éxito, 1 error, 2 requiere confirmación (plan §4).
- **Idioma de la interfaz**: mensajes de la CLI en español (usuario objetivo);
  identificadores y comentarios de código en inglés con explicaciones en
  español.
- **Go portable para el desarrollo local**: Go no estaba instalado; se bajó
  el zip oficial de go.dev (sha256 verificado contra go.dev/dl/?mode=json)
  a `%USERPROFILE%\sdk\go`, sin requerir permisos de administrador.

## H1

- **Referrer-Policy: `no-referrer`** como valor por defecto (el plan nombra
  la cabecera pero no el valor; es el más restrictivo y razonable).
- **Tamaño máximo por archivo: 64 MiB** por defecto; configurable con
  `--max-file-size`.
- **Escáner de secretos**: solo archivos de texto ≤ 1 MiB (los binarios se
  detectan por byte NUL y se saltean); incluye un patrón genérico de
  asignación (`clave = valor`) para secretos no estándar. Los hallazgos
  bloquean salvo `--allow-secrets`.
- **Los `.env*` y demás dotfiles nunca se copian** (regla de exclusión); el
  escáner igualmente los informa como aviso si existen en `site/`. No
  bloquean porque jamás se publican.
- **La config de `.prompt2site.json` se lee del source en `publish`** y se pasa
  al servidor en memoria: el archivo queda excluido de la release y el
  servidor nunca lo sirve.
- **Swap atómico con renombrado** (`current` → `r-<fecha>`, staging →
  `current`) en lugar de symlinks, que en Windows requieren privilegios.
- **Retención: últimas 3 releases** archivadas (`r-*`).
- **Estado en H1**: el directorio de releases ya vive bajo el directorio de
  estado (`state.Dir()`); el `state.json` completo llega en H3.

## H2

- **[V] Checksums de cloudflared**: Cloudflare publica los SHA256 en las
  notas de cada release de GitHub (formato `<asset>: <sha256>`, sección
  "SHA256 Checksums"; verificado el 2026-11-03 en la release 2026.10.7).
  La descarga consulta la API oficial de releases y verifica contra esas
  notas; sin checksum publicado se rechaza la descarga.
- **[V] Flag `--protocol`**: verificado con el binario real 2026.10.7
  (descargado y con checksum verificado). No aparece en `--help` (flag
  oculto), pero se acepta: un flag inventado da "flag provided but not
  defined" y `--protocol http2` no. Corroborado por el commit TUN-6938 de
  cloudflared y la opción `services.cloudflared.tunnels.<name>.protocol` de
  nixpkgs (valores: auto, http2, h2mux, quic). quick.go intenta QUIC y, si
  el proceso muere sin URL, reintenta con http2.
- **[V] `--no-autoupdate`**: verificado con `--help` del binario real.
- **[V] `--token` y `--token-file`**: verificados con `--help` (H4 usa
  `--token-file` para no exponer el token en la línea de comandos).
- **No hay asset windows-arm64** en las releases (verificado en 2026.10.7):
  esa plataforma recibe un error claro que indica instalación manual.
- **cloudflared se descarga a `<estado>/bin`** y se busca primero en el PATH
  y luego en ese cache.
- **Readiness**: quick.go sondea la URL pública hasta 60 s y emite
  `EventReady`; el supervisor también la verifica en cada ciclo.
- **Prueba manual con el binario real** (sin red en tests): `prompt2site doctor
  --fix` descarga cloudflared verificado; la exposición real se prueba con
  `prompt2site publish <carpeta> --yes` (pide confirmación antes) una vez que
  H3 conecta el túnel a `publish`.

## H3

- **Demonio**: API HTTP solo en 127.0.0.1 con token aleatorio (32 hex) en
  `daemon.json` (0600); la CLI lo lanza despegado (sin consola en Windows) y
  habla por `X-Prompt2site-Token`. Nunca se loguea el token.
- **Puerto del demonio**: efímero (0), se persiste en `daemon.json`.
- **Un solo demonio**: si `daemon.json` está vivo, el segundo arranque se
  rechaza.
- **Huérfanos**: se matan por PID con el árbol completo (taskkill /T /F en
  Windows —documentado por Microsoft—, kill del grupo de procesos en Unix);
  por nombre solo se detecta otro demonio propio (no se matan cloudflared
  ajenos).
- **Reconciliación**: los sitios con `status: running` se relanzan al
  arrancar; al cerrar el demonio NO se cambia el estado, así los sitios
  vuelven solos (autostart/reinicio).
- **Parámetros del supervisor**: los valores de PLAN.md §7 (20 s, 3 s/8 s,
  3 reinicios en 5 min, 3 fallos públicos, 60 s esperando URL, backoff
  5 s × 2^n tope 5 min, jitter ±20 %). Detección de suspensión: salto de
  reloj > 1 min → chequeo inmediato + reinicio del túnel.
- **Respaldo**: tras N=3 fallos de túnel se rota al modo siguiente del orden
  configurable (por defecto quick→ssh, named→ssh); si es el último modo se
  sigue reintentando con backoff.
- **Puerto del sitio**: se asigna al publicar y se conserva en las
  republicaciones; el servidor se reinicia en el mismo puerto.
- **Logs**: anillo de 500 eventos por sitio en memoria + archivo JSONL en
  `<estado>/logs/`; nunca incluyen tokens.
- **`stop`**: marca el sitio `stopped` (no vuelve en la reconciliación);
  el cierre del demonio no cambia estados.

## H4

- **`named` con `--token-file`**: para no exponer el token del túnel en la
  línea de comandos ni en la tabla de procesos del sistema (`ps` / Process
  Explorer), `named.go` escribe el token en un archivo temporal con permisos
  `0600` que se pasa mediante `--token-file` a `cloudflared tunnel run` y se
  elimina inmediatamente al terminar.
- **Puerto fijo obligatorio en `named`**: el panel de Cloudflare Zero Trust
  requiere mapear `hostname -> http://127.0.0.1:PUERTO`, por lo que `publish`
  en modo `named` exige `--port` explícito y `--public-url`.
- **`ssh` (localhost.run) como respaldo**: utiliza el binario nativo `ssh` con
  flags `-o StrictHostKeyChecking=accept-new` y `-o ServerAliveInterval=30`.
  Se parsea la URL `https://*.lhr.life` desde stdout. Si el servicio rota el
  dominio tras unas horas, se emite un nuevo `EventURLReady` que el supervisor
  trata como reconexión y actualiza `state.json`.
- **Orden de respaldo configurable**: cada sitio almacena su lista de modos
  (`FallbackModes`, por defecto `quick,ssh` o `named,ssh`), y el supervisor
  avanza de modo tras N=3 fallos consecutivos en el túnel.
- **Guía paso a paso**: se documentó todo el flujo en `docs/NAMED-TUNNEL.md`.

## H5

- **Skill embebida en el binario**: `skills/prompt2site-publish/SKILL.md` se
  empaqueta directamente en el ejecutable usando `//go:embed` en el paquete
  `skills`. De esta forma, el comando `prompt2site install-skill` es completamente
  autónomo y puede instalar la skill en cualquier equipo a partir únicamente
  del binario compilado.
- **Detección inteligente de agentes**: `install-skill` inspecciona el home del
  usuario buscando carpetas de configuración activas de Claude Code (`.claude`),
  Codex CLI (`.codex`), Gemini CLI (`.gemini`), Cursor (`.cursor`) o agentes
  estándar (`.agents`). Si no detecta ninguna en particular, instala por defecto
  en `.claude` y `.agents`.
- **Modo `--project`**: cuando se invoca sobre un proyecto, genera un `AGENTS.md`
  en la raíz con instrucciones claras y copia la skill en las rutas locales
  del proyecto (`.agents/skills/` y `.claude/skills/`).
- **Empaquetado multiplataforma**: `.goreleaser.yaml` genera binarios para
  Linux, macOS y Windows en arquitecturas amd64 y arm64, con checksums SHA256.
- **Instaladores `install.sh` e `install.ps1`**: soportan instalación en un solo
  paso desde la terminal o compilación directa si se ejecutan desde el código
  fuente.
- **Documentación bilingüe y guía E2E**: se documentó la instalación en 3 pasos,
  las políticas de uso y descargos en `README.md` (es) y `README.en.md` (en),
  y la guía de prueba con agentes reales en `docs/E2E-TESTING.md`.

## Paso 0 — Templates + MCP (Preparación)

- **Motor de templates + MCP**: se implementa como extensión del binario existente, no como repo separado.
- **Templates embebidos**: con `go:embed` en el binario.
- **Protocolo MCP**: usa protocolo stdio JSON-RPC 2.0 (estándar MCP SDK-less, solo stdlib).
- **5 templates iniciales**: `file-gallery`, `photo-wall`, `landing`, `docs`, `wasm-games`.

## Paso 1 — Contrato `content.json` + Paquete `internal/inspect`

- **Validación estricta de `content.json`**: se utiliza `json.Decoder.DisallowUnknownFields()` al igual que en `.prompt2site.json`. Los metadatos adicionales de cada archivo (`size`, `extension`, rutas auxiliares) se alojan dentro del mapa libre `items[].extra`.
- **Exclusión de `site/` en `inspect`**: además de `.git/`, `node_modules/`, dotfiles y symlinks, `inspect` ignora la carpeta `site/` en la raíz inspeccionada para evitar auto-inspeccionar salidas previas de `scaffold`.
- **Rutas multiplataforma**: todas las rutas relativas en `Result.Items` y `Content.Items` se normalizan con `filepath.ToSlash()` para garantizar compatibilidad en Windows, Linux y macOS.

## Paso 2 — Templates embebidos + Paquete `internal/templates`

- **Embed en la raíz de `templates/`**: dado que Go no admite `..` en directivas `//go:embed`, se colocó `templates/embed.go` en la carpeta raíz `templates/` (siguiendo el mismo patrón de `skills/embed.go`) y `internal/templates` consume dicho `embed.FS`.
- **Combinación con `_shared/` via `fs.FS`**: `templates.Files(name)` devuelve un `overlayFS` que unifica los archivos del template con `_shared/reset.css` y `_shared/utils.js`.
- **Parser Markdown y utilidades compartidas**: `_shared/utils.js` incluye carga de `content.json`, conmutación de tema (`prefers-color-scheme` + toggle manual persistido) y un parser Markdown vanilla libre de dependencias externas.

## Paso 3 — Scaffold: de carpeta → `site/`

- **Subcarpetas de assets**: `scaffold.Run` copia los archivos del usuario sin tocar los originales fuera de `site/`, ubicándolos en `site/games/` para `wasm-games` y en `site/assets/` para el resto de los templates.
- **Validador post-scaffold (`scaffold.Validate`)**: verifica la existencia y validez de `index.html`, `content.json` y `.prompt2site.json`, comprueba que cada `item.entry` e `item.thumb` exista dentro de `site/` (sin traversal `..`), y escanea atributos `src`/`href` locales en `index.html`.
- **Warnings de discrepancia**: si el usuario fuerza un template que no coincide con los tipos de archivo detectados (p. ej. `--template wasm-games` sin `.wasm`), se emite un warning informativo sin bloquear la ejecución.

## Paso 4 — Servidor MCP (`internal/mcp`)

- **Transporte stdio JSON-RPC 2.0 puro**: se implementó el servidor MCP usando `bufio.Reader` y `encoding/json` sobre `stdin`/`stdout`, con logs de diagnóstico hacia `stderr`, sin ningún SDK externo.
- **Confirmación humana en `publish_site`**: cuando `confirm` es `false` u omitido, `publish_site` ejecuta únicamente la preparación de la release local y devuelve el resumen (`requiresConfirmation: true`, `published: false`). Solo con `confirm: true` contacta al demonio y expone el sitio.
- **6 tools expuestas**: `inspect_directory`, `list_templates`, `scaffold_site`, `publish_site`, `site_status` y `stop_site`.

## Paso 5 y Paso 6 — Skill `prompt2site-make-page` y Documentación

- **Instalación conjunta de skills**: `prompt2site install-skill` instala tanto `prompt2site-publish` como la nueva `prompt2site-make-page` en los agentes detectados, dando prioridad imperativa al uso de templates sobre la generación libre de HTML.
- **Documentación dedicada**: se documentó el contrato `content.json` y el catálogo de templates en `docs/TEMPLATES.md`, y la especificación de tools y clientes MCP en `docs/MCP.md`.

## Unificación de identidad bajo `prompt2site`

- **Nombre único de extremo a extremo**: el módulo Go, el binario CLI (`cmd/prompt2site`), el archivo de configuración por sitio (`.prompt2site.json`), las skills (`prompt2site-publish` y `prompt2site-make-page`), el servidor MCP y los instaladores se unificaron bajo el nombre `prompt2site` para coincidir con el repositorio `UzielJP/prompt2site`.

## Hito 0 — MS-1: Revisar sin tocar lo publicado

- **Área aparte `pending/<releaseId>`**: `Store.Prepare` congela y escanea la release en `<releases>/<sitio>/pending/<releaseId>/` con metadatos en `<releaseId>.json` (hermano fuera del directorio para no filtrar metadatos en `current/`). Nunca modifica `current/` ni crea/poda archivos `r-*`. Se conservan hasta 10 revisiones pendientes sin afectar el historial de publicaciones.
- **Lista de archivos y hashes**: `Summary` mantiene `files` (conteo entero) por compatibilidad y suma `releaseId` y `fileList` (`path`, `size`, `sha256` en hexadecimal). `Store.Activate` verifica todos los hashes SHA-256 antes de hacer el swap atómico a `current/`.
- **Congelado de `.prompt2site.json`**: los bytes crudos de `.prompt2site.json` (si existía al preparar) se guardan en los metadatos de `pending/<releaseId>.json` y el demonio los valida con `server.ParseSiteConfig`, asegurando que `--yes --release <id>` publique exactamente lo revisado incluso si la carpeta cambia después.
- **Sin doble archivado**: en `publish --yes` sin `--release`, la CLI prepara la release en `pending/<id>` (validando secretos antes de iniciar el demonio) y envía ese `releaseId` al demonio para una única activación (`Activate`), dejando una sola release archivada por publicación confirmada.
- **MCP `publish_site` exige `releaseId`**: con `confirm: false` llama a `Prepare`; con `confirm: true` exige `releaseId` de la revisión previa y aclara que la confirmación humana final depende del cliente MCP.

## Hito 0 — MS-2: Escáner de secretos confiable

- **Reglas ampliadas sin falsos positivos**: la regla de asignación reconoce identificadores con prefijo o camelCase (`DB_PASSWORD`, `client_secret`, `dbPassword`) y claves entre comillas simples/dobles en JSON y YAML, filtrando llamadas a función (`getPassword()`), referencias de entorno (`process.env.*`, `${...}`), URLs sin credenciales y placeholders conocidos (`changeme`, `YOUR_API_KEY`, `****`, etc.).
- **Escaneo en streaming sin tope de 1 MiB**: `ScanDirDetailed` inspecciona los primeros 8 KiB para detectar binarios (byte NUL) y lee archivos de texto de cualquier tamaño (dentro de `MaxFileSize`) línea por línea con ventanas de 256 KiB y solapamiento de 256 bytes para líneas minificadas.
- **Archivos sin revisar**: los binarios presentes en la release se reportan en `Summary.Unreviewed` (`unreviewed` en JSON/MCP y `Sin revisar (binario): ...` en texto CLI).
- **Redacción obligatoria de valores**: `Finding.Snippet` reemplaza toda coincidencia de secreto por `[OCULTO]` antes de salir del escáner, garantizando que el valor crudo nunca aparezca en texto, JSON, API del demonio ni errores MCP.

## Hito 0 — MS-3: Republicar sin cambiar la URL

- **Releases inmutables + archivo puntero `active`**: en Windows no es posible renombrar un directorio (`current/`) mientras existe un descriptor de archivo abierto por una descarga HTTP en curso. `Store.Activate` promueve cada release a un directorio inmutable `r-YYYYMMDD-HHMMSS.000000` (nunca renombrado una vez vivo) y actualiza el puntero `active`, manteniendo la release activa más las últimas 3 archivadas. `Store.ActiveDir()` mantiene compatibilidad con directorios heredados `current/`.
- **Cambio de root en caliente en `internal/server`**: `Server.SetRoot` intercambia el directorio raíz bajo `sync.RWMutex` y cada petición captura el root una sola vez al inicio, permitiendo que las descargas en curso terminen íntegras mientras las nuevas peticiones sirven la release actualizada sin reiniciar el servidor ni el túnel.
- **Republicación sin corte en el demonio**: `POST /publish` valida y prepara la release antes de tocar el sitio activo; si el sitio ya corre con modo/puerto/respaldo compatibles, conserva el túnel (y la URL quick). Si cambian cabeceras, SPA o cleanUrls, reinicia únicamente el servidor local en el mismo puerto (con `Server.Listen()` síncrono antes de servir).

## Hito 0 — MS-4: Token fuera de la línea de comandos

- **Fuentes seguras de token (`--token-file` y `--token-stdin`)**: `publish` lee el token con tope de 64 KiB y recorte de espacios/saltos de línea sin exponerlo jamás en argumentos, logs ni salidas. Se agregó `cli.RunWithInput` para inyectar `stdin` en pruebas manteniendo `cli.Run` compatible.
- **Deprecación temporal de `--tunnel-token`**: sigue operativo durante una versión emitiendo una advertencia clara en `stderr` que dirige a `--token-file`/`--token-stdin`; se rechaza combinar más de una fuente de token.
- **Transparencia sobre persistencia**: hasta implementar el llavero del sistema en CS-1, la documentación (`docs/NAMED-TUNNEL.md`) y la skill explican explícitamente que el token queda almacenado en `state.json` (`0600`).

## Hito 0 — MS-5: Arranque automático solo si lo pido

- **Sin activación silenciosa**: `publish --yes` ya no registra `autostart` automáticamente. En `install.sh` e `install.ps1`, los pasos opcionales (`install-skill`, `doctor --fix`, `autostart on`) preguntan explícitamente y toman "No" por defecto en ejecuciones no interactivas.
- **Visibilidad en `status`**: `prompt2site status` informa en texto si el inicio automático está activo junto con el comando exacto para desactivarlo (`prompt2site autostart off`), y expone `"autostart": bool` en `--json`.

## Hito 0 — MS-6: Actualizar el sitio sin perder cambios

- **Sincronización no destructiva (`scaffold --update`)**: `scaffold.Sync` compara por SHA-256 la carpeta origen contra `site/assets/` (o `site/games/`) y mezcla `content.json` preservando título, descripción, tema, `extra` y nombres/descripciones editados por elemento, sin tocar jamás `index.html`, `style.css`, `app.js` ni `.prompt2site.json`. Sin `--yes` muestra el diff y sale con código `2`; con `--yes` aplica los cambios y valida el sitio.
- **Respaldo previo en `scaffold --force`**: antes de borrar un `site/` existente se guarda una copia completa en `<estado>/backups/<sitio>-<timestamp>` (fuera de `site/` y de la carpeta del proyecto para que nunca se publique ni ensucie los archivos originales).
- **Aviso de desincronización en `publish`**: `scaffold.DetectUnsyncedSourceFiles` detecta archivos en la carpeta origen que faltan en `site/` y los reporta como advertencia en el resumen de `publish`.

## Hito 0 — MS-7: Archivos grandes coherentes

- **Límite coherente en `inspect`, `scaffold` y `publish`**: `inspect.DefaultMaxFileSize` (64 MiB) y el flag `--max-file-size` se aplican ya desde `inspect` y `scaffold`. Los archivos que superan el límite no se copian a `site/` ni se enlazan en `content.json` (evitando enlaces rotos), y aparecen en `excluded`/`warnings` junto con la indicación de cómo subir el límite con `--max-file-size`.
- **Sugerencia en el resumen de `publish`**: cuando `release.Store` excluye archivos por tamaño, `publish` añade una sugerencia explícita con `--max-file-size` tanto en texto como en JSON (`hint`).

## Hito 1 — BA-1 a BA-4: Base legal, CI, módulo `ui/` y empaquetado

- **Licencia unificada en Apache-2.0 (BA-1)**: se reemplazó `LICENSE` por Apache License 2.0 (coincidiendo con `NOTICE`, `README.md`, `README.es.md` y `CITATION.cff`, según la decisión base del plan; reversible si el mantenedor decide otra licencia) y se crearon `ACCEPTABLE_USE.md`, `PRIVACY.md` y `SECURITY.md`.
- **Separación estricta motor/interfaz (BA-3)**: la interfaz de escritorio vive en el módulo Go independiente `ui/` (`module prompt2site-ui`) que se comunica exclusivamente mediante CLI `--json` y la API local `127.0.0.1` del demonio (`ui/bridge`), sin importar jamás `prompt2site/internal/` (asegurado por prueba automática y CI).
- **CI multi-módulo (BA-2)**: `.github/workflows/ci.yml` compila, verifica `vet`/`gofmt` y ejecuta las pruebas de ambos módulos (`.` y `ui/`) en Linux, macOS y Windows.
- **Empaquetado y verificación de checksums (BA-4)**: `.goreleaser.yaml` usa `name_template: "{{ .ProjectName }}_{{ .Os }}_{{ .Arch }}"` para coincidir con `install.sh` e `install.ps1`, ambos descargan `checksums.txt` y validan SHA-256 antes de extraer, y `.github/workflows/release.yml` automatiza la publicación al crear etiquetas `v*`.

## Hito 1 — MC-1 a MC-4: Contrato JSON, API del demonio, `preview` y `--json-stream`

- **Contrato JSON v1 (MC-1)**: todos los subcomandos con `--json` incluyen `"schemaVersion": 1` y devuelven errores estructurados `{"schemaVersion":1,"error":{"code","message"}}` en `stdout` con códigos estables documentados en `docs/CLI-JSON.md`. `scaffold` suma `--title`, `--description` y `--theme`.
- **Salud cacheada y versión del demonio (MC-2)**: `GET /status` lee la salud ya medida por `supervisor.Site.Healthy()` sin disparar sondeos públicos en cada petición; se agregó `GET /version` y la especificación completa en `docs/DAEMON-API.md`.
- **Vista previa aislada (MC-3)**: `prompt2site preview <carpeta>` y `POST /preview` + `POST /preview/stop` usan `release.StagePreview` en un directorio temporal servido en `127.0.0.1:0` con las mismas cabeceras y exclusiones, sin abrir túnel ni tocar sitios publicados.
- **Progreso en streaming y timeout real (MC-4)**: `publish` y `doctor --fix` aceptan `--json-stream` (NDJSON con `step`, `status`, `message`). Si en 60 s no hay URL pública, `publish` informa `tunnel_timeout` y termina con código `1` en lugar de reportar éxito completo.

## Hito 3 — PL-1 a PL-8: Registro de plantillas y ola 1

- **Registro declarativo de plantillas (PL-1)**: `internal/inspect/registry.go` centraliza prioridad, detección con lectura de encabezado (`DetectContext.PeekHead`), motivo legible (`Result.Reason`), carpeta de assets, armado de items y avisos de discrepancia. Reemplaza los `switch` fijos de `inspect` y `scaffold` sin alterar el contrato `content.json` versión 1.
- **Markdown compartido seguro (PL-1)**: `templates/_shared/utils.js` añade soporte de tablas GFM y saneamiento `sanitizeUrl` que bloquea enlaces/imágenes `javascript:`, `vbscript:` y `data:text/html`.
- **Plantilla `static` (PL-2)**: prioridad 1 (`index.html` en raíz sin `.wasm`), copia directa sin envolver, soporte `--spa`/`--clean-urls` y aviso si detecta `package.json`.
- **Plantillas ola 1 (PL-3 a PL-8)**: `audio-player`, `data-explorer`, `slides`, `changelog`, `kanban` y `link-hub` implementadas en HTML/CSS/JS vanilla embebido (cero dependencias externas, tema claro/oscuro, accesibilidad por teclado, aviso de privacidad en `data-explorer` y notas públicas en `slides`).

## Hito 4 — CS-1: Almacén de secretos en el llavero del sistema

- **Sin dependencias externas ni secretos en argumentos (`internal/secrets`)**: Windows usa la API nativa `advapi32.dll` (`CredWriteW`/`CredReadW`/`CredDeleteW`/`CredEnumerateW` vía `syscall`), macOS usa `security -i` leyendo el comando por `stdin` y Linux usa `secret-tool` entregando el secreto por `stdin`. Ningún backend recibe valores secretos en `argv`.
- **Fallback `0600` solo con consentimiento explícito**: sin llavero disponible, `Store` devuelve `ErrConsentRequired` salvo que `AllowFileFallback` (o `<estado>/secrets-file-consent`) esté habilitado explícitamente. En pruebas con `PROMPT2SITE_DIR` definido se usa un almacén aislado en ese directorio temporal para no ensuciar el llavero real del sistema.
- **Migración automática y llavero bloqueado**: al arrancar el demonio, `secrets.MigrateStateTokens` mueve tokens heredados de `state.json` al almacén seguro y los borra de `state.json` dejando únicamente `tunnelTokenRef`. Si el llavero está bloqueado al arrancar, el sitio queda en estado `waiting_keychain` con `statusReason` explicativo.

## Hito 4 — CS-2 a CS-6: Conexiones, Cloudflare, verificación y respaldo

- **Gestión transparente de conexiones (`prompt2site connections` y `/connections`)**: solo expone nombre, tipo, fecha de actualización y sitios afectados (`secrets.AffectedSites`); eliminar exige confirmación (`--yes` / `confirm: true`) e informa qué sitios dejarán de funcionar.
- **Validación y verificación Cloudflare (`internal/cloudflare`)**: rechaza explícitamente el formato de Global API Key (37 caracteres hexadecimales) y comandos completos pegados por error; valida tokens de túnel (base64 JSON `{a, t, s}`); muestra el mapeo exacto `hostname -> HTTP -> 127.0.0.1:PUERTO` y al verificar distingue entre `token`, `panel_route`, `dns` y `ok`.
- **Orden de respaldo configurable (CS-5)**: admite `--fallback none` o lista ordenada y advierte antes de confirmar cuando pasar de `named` a `ssh`/`quick` cambiará la URL pública o enrutará tráfico por `localhost.run`.
- **Creación por API acotada (CS-6)**: muestra el plan exacto de recursos (túnel, ingreso, CNAME) antes de pedir confirmación, verifica el API Token antes de operar y devuelve los recursos creados parcialmente junto a `cleanup-tunnel` si falla a mitad de camino.

## Hito 6 — PL-9 a PL-12: Plantillas ola 2

- **Aislamiento de contenido de terceros**: `notebook-viewer` renderiza salidas `text/html` exclusivamente dentro de `<iframe sandbox="">` con CSP `default-src 'none'` (cero scripts); `code-viewer` renderiza vistas previas HTML/CSS/JS dentro de `<iframe sandbox="allow-scripts">` sin `allow-same-origin`; `api-docs` trae "Probar endpoint" apagado por defecto con aviso CORS y sin persistir credenciales en `localStorage`/`sessionStorage`.
- **Escáner en colecciones Postman**: `internal/release/scanner.go` añade detección de tokens `Bearer` y pares JSON `{"key": "token|Authorization|apikey|...", "value": "..."}` con redacción `[OCULTO]` y filtrado de placeholders (`{{var}}`, `YOUR_...`).

## Hito 5 — VP-1 a VP-11 y DN-1 a DN-4: VPS y DNS

- **Pure Go stdlib + utilidades nativas SSH**: `internal/dns` (guía A/AAAA/CNAME + proxy Cloudflare, propagación con resolver de sistema y público configurable bajo consentimiento explícito, diagnóstico de 5 fallas comunes) e `internal/vps` (perfiles sin secretos, claves `ed25519` en CS-1, `vps_known_hosts` propio que bloquea ante cambios de huella sin botón de ignorar, bootstrap idempotente con usuario `deploy` y sudo acotado a validar/recargar Caddy, UFW opt-in manteniendo SSH abierto, Caddyfile resistente a inyección validado con `caddy validate`, subida por `rsync` o `tar` sobre SSH para Windows con verificación SHA-256, swap atómico `ln -sfn` + `mv -T`, conservación de últimas 3 releases, rollback, comprobación HTTPS/TLS, retiro exigiendo escribir el nombre exacto del sitio y auditoría `vps-audit.jsonl`).

## Hito 2 — AP-1 a AP-10 y LA-1 a LA-6: App de escritorio sin IA y lanzamiento

- **App de escritorio sin IA en módulo independiente `ui/`**: para cumplir simultáneamente con BA-3 (módulo separado sin importar `internal/`), R6 (cero IA, dirigida a personas sin terminal), R1 (estrictamente `127.0.0.1` con token aleatorio de sesión) y compilación limpia sin CGo en Windows, macOS y Linux en este entorno (donde `wails3` y toolchains nativos GTK/WebView2 no están instalados; ver `docs/BLOCKERS.md`), `ui/cmd/prompt2site-ui` implementa la interfaz completa embebida (`ui/app/frontend/` con textos externalizados en `i18n/es.json`), selector nativo de carpetas por SO (`picker_*.go`), instalación estable del motor (`<estado>/bin/prompt2site`), chequeo `doctor` con confirmación, vista previa, resumen + doble confirmación de secretos, gestión de sitios/conexiones y botón manual de búsqueda de actualizaciones (LA-5, sin actualizador automático).
- **Empaquetado y comunidad (LA-1 a LA-6)**: `.goreleaser.yaml` genera paquetes CLI y paquetes completos de app de escritorio (`prompt2site-app_<os>_<arch>`) con `checksums.txt`; `README.md` y `README.es.md` incorporan guía de SmartScreen/Gatekeeper + verificación SHA-256, tabla de modos y limitaciones honestas; se crearon `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md` y plantillas de issues/PR.

## Hito 7 — PL-13: Política sobre código JS/WASM de terceros

- **Política decidida ANTES de implementar PL-14 a PL-17**:
  1. **Nunca se carga código desde un CDN.** Todo recurso debe ser local, versionado y verificado.
  2. **Binario del motor libre de dependencias externas y de núcleos copyleft**: las librerías pesadas o con licencias copyleft (como núcleos emuladores GPL/MPL para `retro-emulator` o el runtime `sql.js` WASM para consultas SQL completas en `sqlite-studio`) **no se incrustan** en el binario principal; se distribuyen como **paquetes opcionales descargados solo a pedido del usuario** en `<estado>/packs/<nombre>@<versión>/` con verificación obligatoria de **checksum SHA-256** (`internal/packs`).
  3. **Licencias aceptadas y atribución**: en el binario principal solo entra código propio Apache-2.0 o dependencias compatibles permisivas (Apache-2.0, MIT, BSD-2/3-Clause, ISC) con atribución explícita en `NOTICE`. Los paquetes opcionales copyleft (GPL/MPL) permanecen estrictamente fuera del binario y se documentan con su licencia original.
  4. **Versión fija y tamaño máximo**: cada paquete opcional declara versión exacta (inmutable), hash SHA-256 por archivo, licencia, atribución y un **tamaño máximo de 15 MiB** por paquete.
  5. **Plantillas avanzadas sin bloat**: `3d-viewer` (OBJ/STL/GLTF/GLB con renderizador 3D propio en Canvas/JS) y `app-bundle` (manifiesto explícito `app-bundle.json` + bus `window.P2SBundle`) funcionan sin binarios de terceros; `sqlite-studio` exige confirmación separada (`--allow-public-db`) al publicar porque la base completa queda pública y los binarios no se escanean; `retro-emulator` excluye explícitamente `.md`, limita a NES/GB/GBC/GBA y exige paquete opcional verificado según PL-13.


