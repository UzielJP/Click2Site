# Click2Site

<p align="left">
  <b>Español</b> | <a href="README.md">Read in English</a>
</p>

> Convertí cualquier carpeta de tu computadora en un sitio web en línea en pocos clics — sin programar, sin terminal, sin IA y sin cuentas obligatorias.

**Click2Site** es una aplicación de escritorio multiplataforma y una CLI en Go de código abierto, sin telemetría y sin dependencias externas en el motor:
1. **Pensada para cualquier persona (sin IA ni terminal):** Elegí una carpeta desde la app de escritorio con estética Frutiger Aero (`click2site-ui`) o desde la CLI (`click2site`), elegí un estilo, mirá la vista previa local en `127.0.0.1`, revisá qué archivos se van a exponer y publicá con una confirmación.
2. **20 plantillas integradas:** Detecta automáticamente webs ya hechas (`static`), galerías de fotos (`photo-wall`), documentación (`docs`), presentaciones (`slides`), reproductor de audio (`audio-player`), explorador de datos CSV/TSV/JSON (`data-explorer`), blogs/bitácoras (`changelog`), tableros Kanban (`kanban`), páginas de enlaces (`link-hub`), notebooks Jupyter (`notebook-viewer`), visor de código (`code-viewer`), comparador antes/después y diffs (`before-after`), docs OpenAPI/Postman (`api-docs`), juegos WebAssembly (`wasm-games`), visor 3D (`3d-viewer`), bases de datos SQLite (`sqlite-studio`), emulador retro (`retro-emulator`), paquetes de apps (`app-bundle`), páginas de presentación (`landing`) y galerías de archivos (`file-gallery` con lector integrado de cómics `.cbr`/`.cbz`, vista previa de PDF/Markdown/multimedia y descargas).
3. **Gestión simple desde *Mis sitios*:** Podés **encender y apagar** tus sitios publicados cuando quieras sin volver a crearlos, detectar automáticamente archivos nuevos o modificados en tu carpeta y **actualizar la página en un clic** conservando el mismo enlace.
4. **Seguridad por defecto:** Revisar el resumen jamás modifica un sitio en línea (`pending/<releaseId>`), el escáner de secretos bloquea posibles claves ocultando su valor (`[OCULTO]`), todo servidor local escucha solo en `127.0.0.1` y las credenciales se guardan en el llavero del sistema operativo.
5. **Integración opcional con agentes:** Si además usás agentes de código, las skills (`click2site install-skill`) y el servidor MCP (`click2site mcp-serve`) siguen funcionando de forma opcional.

> **Recorrido de 30 segundos (app de escritorio):** Abrí `click2site-ui` → Chequeo inicial → Elegí tu carpeta → Elegí un estilo → Vista previa local (`127.0.0.1`) → Revisá el resumen y confirmá → Copiá tu enlace.

---

## ⬇️ Descarga e instalación

### Instalador visual y App de escritorio (recomendado — sin terminal)
Descargá el instalador o el paquete portable desde [GitHub Releases](https://github.com/UzielJP/Click2Site/releases), verificá el checksum SHA-256 contra `checksums.txt` y ejecutá:
- **Windows:** `Click2Site-setup-windows-amd64.exe` (instalador visual paso a paso) o portable `click2site-app_windows_amd64.zip` (`click2site-ui.exe`).
- **macOS:** `Click2Site-app_macos_arm64.tar.gz` (`Instalar Click2Site.app` o `Click2Site.app`) / `click2site-app_darwin_arm64.tar.gz`.
- **Linux:** `Click2Site-setup-linux-amd64` o `click2site-app_linux_amd64.tar.gz` (`click2site-ui`).

### Instalador CLI en un comando (verifica checksum SHA-256)

**En Linux / macOS:**
```bash
curl -fsSL https://raw.githubusercontent.com/UzielJP/Click2Site/main/install.sh | sh
```

**En Windows (PowerShell):**
```powershell
irm https://raw.githubusercontent.com/UzielJP/Click2Site/main/install.ps1 | iex
```

*(Los instaladores siempre preguntan antes de descargar `cloudflared`, instalar skills o activar arranque automático; por defecto todo viene en **No**.)*

### Cómo verificar el checksum y abrir la app si el sistema muestra advertencias (SmartScreen / Gatekeeper)

Mientras los binarios no cuenten con firma de código comercial, Windows y macOS pueden mostrar una advertencia de editor desconocido. Verificá primero el checksum SHA-256 contra `checksums.txt` de la release:

**Windows (PowerShell):**
```powershell
Get-FileHash .\Click2Site-setup-windows-amd64.exe -Algorithm SHA256
# Compará el hash con la línea correspondiente en checksums.txt
```
Si aparece **Windows SmartScreen** ("Windows protegió su PC") después de confirmar el checksum: hacé clic en **Más información** → **Ejecutar de todas formas**.

**macOS (Terminal):**
```bash
shasum -a 256 Click2Site-app_macos_arm64.tar.gz
# Compará con checksums.txt
```
Si **macOS Gatekeeper** bloquea la apertura después de confirmar el checksum: clic derecho sobre la app → **Abrir** → **Abrir** (o en **Configuración del Sistema → Privacidad y seguridad → Abrir de todos modos**).

**Linux:**
```bash
sha256sum Click2Site-app_linux_amd64.tar.gz
```

---

## 🌐 Tabla de modos de publicación

| Modo | Estabilidad de la URL | Requisitos | Ideal para | Limitación clave |
|---|---|---|---|---|
| **`quick`** *(por defecto)* | Temporal (`*.trycloudflare.com`, cambia si se reinicia el túnel) | Gratis, sin cuenta (`cloudflared`) | Pruebas rápidas y compartir al instante | **Solo para pruebas:** sin garantía de uptime, hasta 200 pedidos simultáneos, la PC debe quedar encendida. |
| **`named`** | Permanente con tu propio dominio (`https://app.tudominio.com`) | Cuenta gratuita de Cloudflare + dominio | Sitios personales desde tu PC | La PC debe quedar encendida; token guardado en el llavero del SO. |
| **`ssh`** *(respaldo opcional)* | Temporal (`*.lhr.life`) | Cliente `ssh` nativo | Respaldo automático (desactivable con `--fallback none`) | El tráfico pasa por `localhost.run`; la URL puede rotar. |
| **`vps`** | Permanente con dominio propio y HTTPS automático (`Caddy`) | Tu propio VPS Ubuntu/Debian LTS | Sitios 24/7 sin dejar tu PC encendida | Vos contratás y administrás tu VPS; el proyecto no toca facturación. |
| **`netlify`** | Permanente (`*.netlify.app` o tu dominio en Netlify) | Cuenta gratuita de Netlify + PAT en llavero | Publicar 24/7 sin terminal ni servidor propio | **Servidor de terceros (R11):** sujeto a términos/cuotas de Netlify; el PAT da acceso amplio a tu cuenta; contraseña solo en plan Pro/Enterprise. |
| **`vercel`** | Permanente (`*.vercel.app` o tu dominio en Vercel) | Cuenta de Vercel + token acotable a Team | Sitios estáticos 24/7 sin servidor propio | **Servidor de terceros (R11):** el plan gratuito **Hobby es estrictamente personal y NO comercial**; contraseña solo en Pro (pago) o Enterprise. |
| **`cloudflare-workers`** *(alias `cloudflare-pages`)* | Permanente (`*.workers.dev` o tu dominio en Cloudflare) | Cuenta gratuita de Cloudflare + API Token (`Workers Scripts: Edit`) | Estáticos 24/7 en la misma cuenta que tu dominio | **Servidor de terceros (R11):** usa Workers Static Assets (producto vigente de Cloudflare); nunca acepta Global API Key; sin contraseña compartida nativa (requiere Zero Trust Access aparte). |

---

## 🔐 Protección básica con contraseña por modo (PV-3 / R13)

> **Importante (R13):** la contraseña ofrece **protección básica**, nunca seguridad fuerte. Quien tenga la contraseña puede reenviarla. Click2Site **no simula** contraseñas en proveedores que no la incluyen en el plan gratuito: si intentás publicar con contraseña en un modo sin soporte, **la publicación se bloquea** en lugar de publicar sin protección.

| Modo / Proveedor | ¿Soporta contraseña básica? | Cómo funciona / Motivo |
|---|---|---|
| **`quick`** *(Enlace temporal)* | **Sí** *(protección básica)* | El servidor local pide contraseña antes de servir nada (hash salado PBKDF2-SHA256, límite de intentos por IP y cookie `HttpOnly`). Funciona con actualización sin caída y rollback. |
| **`named`** *(Enlace propio)* | **Sí** *(protección básica)* | Igual que `quick`: verificación en tu servidor local antes de entregar cualquier archivo. |
| **`ssh`** *(Respaldo SSH)* | **Sí** *(protección básica)* | Verificación en tu servidor local antes de exponer contenido por el túnel. |
| **`vps`** *(VPS + Caddy)* | **Sí** *(protección básica)* | Se traduce a `basic_auth` de Caddy con hash bcrypt (`$2a$`) generado localmente antes de subir y validado con `caddy validate`. |
| **`netlify`** | **No** *(bloqueado si pedís contraseña)* | En Netlify la protección con contraseña requiere plan de pago (Pro/Enterprise). Click2Site no la simula. |
| **`vercel`** | **No** *(bloqueado si pedís contraseña)* | En Vercel requiere plan Pro + complemento de pago o Enterprise (no disponible en Hobby). Click2Site no la simula. |
| **`cloudflare-workers`** | **No** *(bloqueado si pedís contraseña)* | La subida estática directa no incluye contraseña compartida; se configura aparte en Cloudflare Zero Trust Access. Click2Site no la simula. |

---

## ⚖️ Limitaciones honestas y responsabilidades

- **Tu PC debe quedar encendida** para los modos `quick`, `named` y `ssh`. Si necesitás disponibilidad 24/7, usá el modo `vps`.
- **Modo `quick` es solo para pruebas:** Cloudflare Quick Tunnels no tiene garantía de disponibilidad, limita a ~200 solicitudes simultáneas y cambia de dirección si el túnel cae (las actualizaciones en caliente conservan la URL mientras el túnel siga vivo).
- **Archivos grandes:** Los archivos mayores a `64 MiB` se excluyen por defecto (configurable desde la app o con `--max-file-size`) y no quedan como enlaces rotos.
- **Cero telemetría y sin servicios centrales:** Click2Site nunca hace llamadas de red sin que se lo pidas (incluso buscar actualizaciones es un botón manual que avisa antes de consultar GitHub).
- **Uso aceptable y descargo:** Prohibidos el phishing, malware y contenido ilegal ([ACCEPTABLE_USE.md](ACCEPTABLE_USE.md), [PRIVACY.md](PRIVACY.md), [SECURITY.md](SECURITY.md)). Este software se distribuye bajo **Apache-2.0** **"tal cual", sin soporte ni garantía de ningún tipo**. **Cada persona responde por lo que publica.**

---

## 📖 Comandos CLI principales

| Comando | Descripción |
|---|---|
| `click2site inspect <carpeta> [--json]` | Inspecciona una carpeta y sugiere la plantilla con su motivo. |
| `click2site templates [--json]` | Lista las 20 plantillas disponibles en el motor. |
| `click2site scaffold <carpeta> [--template T] [--update [--yes]] [--force]` | Genera o actualiza `<carpeta>/site/` sin perder cambios editados. |
| `click2site preview <carpeta> [--json]` | Vista previa local exacta en `127.0.0.1` sin abrir túnel. |
| `click2site publish <carpeta> [--mode quick\|named\|ssh\|netlify\|vercel\|cloudflare-workers] [--password-stdin\|--password-file F] [--yes] [--release ID]` | Prepara y escanea la release (código 2 sin `--yes`) con metadatos deterministas y publica. |
| `click2site rollback <sitio> [--release ID] [--yes] [--json]` | Vuelve a una versión local archivada conservando exactamente la misma URL sin reiniciar el túnel. |
| `click2site provider list\|guide\|connect\|oauth\|deploys\|rollback\|capabilities` | Gestiona conexiones guiadas (o OAuth PKCE opcional), despliegues y rollback en Netlify, Vercel y Cloudflare Workers. |
| `click2site status [--json]` | Estado de sitios activos/apagados, salud en caché y arranque automático. |
| `click2site logs <sitio> [--json]` | Últimos eventos de un sitio (sin secretos). |
| `click2site start <sitio> [--json]` | Vuelve a encender un sitio ya creado y apagado sin republicarlo de cero. |
| `click2site stop <sitio> \| --all` | Detiene y apaga uno o todos los sitios (sin borrar tus archivos). |
| `click2site connections list\|save\|delete` | Gestiona conexiones en el llavero del sistema (nunca muestra valores). |
| `click2site cloudflare guide\|validate-token\|verify\|create-tunnel` | Guía, validación y verificación de dominio propio en Cloudflare. |
| `click2site dns guide\|check\|diagnose\|cf-create\|cf-delete` | Registros DNS exactos, propagación y diagnóstico de problemas. |
| `click2site vps add\|keygen\|trust\|bootstrap\|deploy\|rollback\|status\|remove\|audit` | Despliegue 24/7 en VPS propio con Caddy, HTTPS, rollback y auditoría. |
| `click2site doctor [--fix] [--json-stream]` | Verifica requisitos y descarga `cloudflared` con SHA-256 si se pide. |
| `click2site autostart on\|off` | Activa o desactiva el inicio automático (apagado por defecto). |
| `click2site install-skill` / `mcp-serve` | Integración opcional con agentes de IA (ver [docs/MCP.md](docs/MCP.md)). |

---

## 📄 Licencia y comunidad

Apache-2.0 ([LICENSE](LICENSE), [NOTICE](NOTICE)). Para colaborar consultá [CONTRIBUTING.md](CONTRIBUTING.md) y [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).
English documentation available at [README.md](README.md).
