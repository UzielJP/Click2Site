# prompt2site

<p align="left">
  <b>Español</b> | <a href="README.md">Read in English</a>
</p>

> Convertí cualquier carpeta de tu computadora en un sitio web en línea en menos de 2 minutos — sin terminal, sin IA y sin cuentas obligatorias.

`prompt2site` es una aplicación de escritorio y una CLI en Go de código abierto, sin telemetría y sin dependencias externas en el motor:
1. **Pensada para cualquier persona (sin IA ni terminal):** Elegí una carpeta desde la app (`prompt2site-ui`), elegí un estilo, mirá la vista previa local en `127.0.0.1`, revisá qué archivos se van a exponer y publicá con una confirmación.
2. **16 plantillas integradas:** Detecta automáticamente webs ya hechas (`static`), galerías de fotos (`photo-wall`), documentación (`docs`), presentaciones (`slides`), reproductor de audio (`audio-player`), explorador de datos CSV/TSV/JSON (`data-explorer`), blogs/bitácoras (`changelog`), tableros Kanban (`kanban`), páginas de enlaces (`link-hub`), notebooks Jupyter (`notebook-viewer`), visor de código (`code-viewer`), comparador antes/después y diffs (`before-after`), docs OpenAPI/Postman (`api-docs`), juegos WebAssembly (`wasm-games`), páginas de presentación (`landing`) y galerías de archivos (`file-gallery`).
3. **Seguridad por defecto:** Revisar el resumen jamás modifica un sitio en línea (`pending/<releaseId>`), el escáner de secretos bloquea posibles claves ocultando su valor (`[OCULTO]`), todo servidor local escucha solo en `127.0.0.1` y las credenciales se guardan en el llavero del sistema operativo.
4. **Integración opcional con agentes:** Si además usás agentes de código, las skills (`prompt2site-publish`, `prompt2site-make-page`) y el servidor MCP (`prompt2site mcp-serve`) siguen funcionando de forma opcional.

> **Recorrido de 30 segundos (app de escritorio):** Abrí `prompt2site-ui` → Chequeo inicial → Elegí tu carpeta → Elegí un estilo → Vista previa local (`127.0.0.1`) → Revisá el resumen y confirmá → Copiá tu enlace. *(Espacio reservado para `docs/demo-30s.gif` al publicar la primera etiqueta.)*

---

## ⬇️ Descarga e instalación

### App de escritorio (recomendada — sin terminal)
Descargá `prompt2site-app_<sistema>_<arquitectura>.zip` (Windows) o `.tar.gz` (macOS / Linux) desde [GitHub Releases](https://github.com/UzielJP/prompt2site/releases), verificá el checksum SHA-256, descomprimí y abrí `prompt2site-ui`.

### Instalador CLI en un comando (verifica checksum SHA-256)

**En Linux / macOS:**
```bash
curl -fsSL https://raw.githubusercontent.com/UzielJP/prompt2site/main/install.sh | sh
```

**En Windows (PowerShell):**
```powershell
irm https://raw.githubusercontent.com/UzielJP/prompt2site/main/install.ps1 | iex
```

*(Los instaladores siempre preguntan antes de descargar `cloudflared`, instalar skills o activar arranque automático; por defecto todo viene en **No**.)*

### Cómo verificar el checksum y abrir la app si el sistema muestra advertencias (SmartScreen / Gatekeeper)

Mientras los binarios no cuenten con firma de código comercial, Windows y macOS pueden mostrar una advertencia de editor desconocido. Verificá primero el checksum SHA-256 contra `checksums.txt` de la release:

**Windows (PowerShell):**
```powershell
Get-FileHash .\prompt2site-app_windows_amd64.zip -Algorithm SHA256
# Compará el hash con la línea correspondiente en checksums.txt
```
Si aparece **Windows SmartScreen** ("Windows protegió su PC") después de confirmar el checksum: hacé clic en **Más información** → **Ejecutar de todas formas**.

**macOS (Terminal):**
```bash
shasum -a 256 prompt2site-app_darwin_arm64.tar.gz
# Compará con checksums.txt
```
Si **macOS Gatekeeper** bloquea la apertura después de confirmar el checksum: clic derecho sobre el binario → **Abrir** → **Abrir** (o en **Configuración del Sistema → Privacidad y seguridad → Abrir de todos modos**).

**Linux:**
```bash
sha256sum prompt2site-app_linux_amd64.tar.gz
```

---

## 🌐 Tabla de modos de publicación

| Modo | Estabilidad de la URL | Requisitos | Ideal para | Limitación clave |
|---|---|---|---|---|
| **`quick`** *(por defecto)* | Temporal (`*.trycloudflare.com`, cambia si se reinicia el túnel) | Gratis, sin cuenta (`cloudflared`) | Pruebas rápidas y compartir al instante | **Solo para pruebas:** sin garantía de uptime, hasta 200 pedidos simultáneos, la PC debe quedar encendida. |
| **`named`** | Permanente con tu propio dominio (`https://app.tudominio.com`) | Cuenta gratuita de Cloudflare + dominio | Sitios personales desde tu PC | La PC debe quedar encendida; token guardado en el llavero del SO. |
| **`ssh`** *(respaldo opcional)* | Temporal (`*.lhr.life`) | Cliente `ssh` nativo | Respaldo automático (desactivable con `--fallback none`) | El tráfico pasa por `localhost.run`; la URL puede rotar. |
| **`vps`** | Permanente con dominio propio y HTTPS automático (`Caddy`) | Tu propio VPS Ubuntu/Debian LTS | Sitios 24/7 sin dejar tu PC encendida | Vos contratás y administrás tu VPS; el proyecto no toca facturación. |

---

## ⚖️ Limitaciones honestas y responsabilidades

- **Tu PC debe quedar encendida** para los modos `quick`, `named` y `ssh`. Si necesitás disponibilidad 24/7, usá el modo `vps`.
- **Modo `quick` es solo para pruebas:** Cloudflare Quick Tunnels no tiene garantía de disponibilidad, limita a ~200 solicitudes simultáneas y cambia de dirección si el túnel cae (republicar cambios en caliente conserva la URL mientras el túnel siga vivo).
- **Archivos grandes:** Los archivos mayores a `64 MiB` se excluyen por defecto (configurable con `--max-file-size`) y no quedan como enlaces rotos.
- **Cero telemetría y sin servicios centrales:** La app nunca hace llamadas de red sin que se lo pidas (incluso buscar actualizaciones es un botón manual que avisa antes de consultar GitHub).
- **Uso aceptable y descargo:** Prohibidos el phishing, malware y contenido ilegal ([ACCEPTABLE_USE.md](ACCEPTABLE_USE.md), [PRIVACY.md](PRIVACY.md), [SECURITY.md](SECURITY.md)). Este software se distribuye bajo **Apache-2.0** **"tal cual", sin soporte ni garantía de ningún tipo**. **Cada persona responde por lo que publica.**

---

## 📖 Comandos CLI principales

| Comando | Descripción |
|---|---|
| `prompt2site inspect <carpeta> [--json]` | Inspecciona una carpeta y sugiere la plantilla con su motivo. |
| `prompt2site templates [--json]` | Lista las 16 plantillas disponibles en el motor. |
| `prompt2site scaffold <carpeta> [--template T] [--update [--yes]] [--force]` | Genera o actualiza `<carpeta>/site/` sin perder cambios editados. |
| `prompt2site preview <carpeta> [--json]` | Vista previa local exacta en `127.0.0.1` sin abrir túnel. |
| `prompt2site publish <carpeta> [--yes] [--release ID] [--json-stream]` | Prepara y escanea la release (código 2 sin `--yes`) y publica. |
| `prompt2site status [--json]` | Estado de sitios, salud en caché y estado del arranque automático. |
| `prompt2site logs <sitio> [--json]` | Últimos eventos de un sitio (sin secretos). |
| `prompt2site stop <sitio> \| --all` | Detiene y despublica uno o todos los sitios. |
| `prompt2site connections list\|save\|delete` | Gestiona conexiones en el llavero del sistema (nunca muestra valores). |
| `prompt2site cloudflare guide\|validate-token\|verify\|create-tunnel` | Guía, validación y verificación de dominio propio en Cloudflare. |
| `prompt2site dns guide\|check\|diagnose\|cf-create\|cf-delete` | Registros DNS exactos, propagación y diagnóstico de problemas. |
| `prompt2site vps add\|keygen\|trust\|bootstrap\|deploy\|rollback\|status\|remove\|audit` | Despliegue 24/7 en VPS propio con Caddy, HTTPS, rollback y auditoría. |
| `prompt2site doctor [--fix] [--json-stream]` | Verifica requisitos y descarga `cloudflared` con SHA-256 si se pide. |
| `prompt2site autostart on\|off` | Activa o desactiva el inicio automático (apagado por defecto). |
| `prompt2site install-skill` / `mcp-serve` | Integración opcional con agentes de IA (ver [docs/MCP.md](docs/MCP.md)). |

---

## 📄 Licencia y comunidad

Apache-2.0 ([LICENSE](LICENSE), [NOTICE](NOTICE)). Para colaborar consultá [CONTRIBUTING.md](CONTRIBUTING.md) y [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).
English documentation available at [README.md](README.md).
