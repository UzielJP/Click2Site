# Click2Site

<p align="left">
  <b>English</b> | <a href="README.es.md">Leer en Español</a>
</p>

> Turn any folder on your computer into a live, safe website in a few clicks — no coding, no terminal, no AI, and no cloud account required.

**Click2Site** is an open-source, zero-telemetry cross-platform desktop application and single-binary Go CLI (zero external Go dependencies in the engine):
1. **Works without AI or terminal:** Pick any folder from the Frutiger Aero desktop app (`click2site-ui`) or CLI (`click2site`), preview locally on `127.0.0.1`, review what will be shared, and publish with one confirmation.
2. **20 built-in templates:** Automatically detects and renders static HTML (`static`), photo galleries (`photo-wall`), documents (`docs`), presentations (`slides`), audio players (`audio-player`), CSV/TSV/JSON tables (`data-explorer`), blogs/changelogs (`changelog`), Kanban boards (`kanban`), bio links (`link-hub`), Jupyter notebooks (`notebook-viewer`), source code (`code-viewer`), before/after & diffs (`before-after`), OpenAPI/Postman docs (`api-docs`), WebAssembly games (`wasm-games`), 3D models (`3d-viewer`), SQLite databases (`sqlite-studio`), retro ROMs (`retro-emulator`), app bundles (`app-bundle`), landing pages (`landing`), and general file libraries (`file-gallery` with built-in `.cbr`/`.cbz` comic reader, PDF/Markdown/media previews, and downloads).
3. **Simple site management (*My sites*):** Turn published sites **ON/OFF** anytime without recreating them, automatically detect added/modified/removed files in your source folder, and **update your live site in one click** while preserving the same URL.
4. **Safety first:** Reviewing never alters live sites (`pending/<releaseId>`), automatic secret scanning blocks leaks by default with `[OCULTO]` redaction, all local servers bind strictly to `127.0.0.1`, and tokens live in your OS keychain.
5. **Optional AI agent integrations:** Agent skills (`click2site install-skill`) and the stdio MCP server (`click2site mcp-serve`) remain fully supported if you choose to use them.

> **30-second walkthrough (desktop app):** Open `click2site-ui` → Check requirements → Pick folder → Pick style → Preview locally (`127.0.0.1`) → Review files & confirm → Copy live link.

---

## ⬇️ Download & Installation

### Visual Installer & Desktop App (recommended — no terminal)
Download the installer or desktop bundle from [GitHub Releases](https://github.com/UzielJP/Click2Site/releases), verify its SHA-256 checksum against `checksums.txt`, and run:
- **Windows:** `Click2Site-setup-windows-amd64.exe` (guided visual installer) or portable `click2site-app_windows_amd64.zip` (`click2site-ui.exe`).
- **macOS:** `Click2Site-app_macos_arm64.tar.gz` (`Instalar Click2Site.app` or `Click2Site.app`) / `click2site-app_darwin_arm64.tar.gz`.
- **Linux:** `Click2Site-setup-linux-amd64` or `click2site-app_linux_amd64.tar.gz` (`click2site-ui`).

### CLI One-Command Installer (verifies SHA-256 checksums)

**Linux / macOS:**
```bash
curl -fsSL https://raw.githubusercontent.com/UzielJP/Click2Site/main/install.sh | sh
```

**Windows (PowerShell):**
```powershell
irm https://raw.githubusercontent.com/UzielJP/Click2Site/main/install.ps1 | iex
```

*(Installers always ask before downloading `cloudflared`, installing agent skills, or enabling autostart — all default to **No**.)*

### Verify Checksums & OS Security Warnings (SmartScreen / Gatekeeper)

Until binaries are code-signed with commercial certificates, Windows and macOS may display an unknown-publisher warning. Always verify the SHA-256 checksum against `checksums.txt` from the release first:

**Windows (PowerShell):**
```powershell
Get-FileHash .\Click2Site-setup-windows-amd64.exe -Algorithm SHA256
# Compare with the matching line in checksums.txt
```
If **Windows SmartScreen** ("Windows protected your PC") appears after verifying the hash: click **More info** → **Run anyway**.

**macOS (Terminal):**
```bash
shasum -a 256 Click2Site-app_macos_arm64.tar.gz
# Compare with checksums.txt
```
If **macOS Gatekeeper** blocks the app after verifying the hash: right-click the app → **Open** → **Open** (or go to **System Settings → Privacy & Security → Open Anyway**).

**Linux:**
```bash
sha256sum Click2Site-app_linux_amd64.tar.gz
```

---

## 🌐 Publishing Modes Comparison

| Mode | URL stability | Requirements | Best for | Key limitation |
|---|---|---|---|---|
| **`quick`** *(default)* | Temporary (`*.trycloudflare.com`, changes on tunnel restart) | Free, no account (`cloudflared`) | Quick demos & testing | **Testing only:** no SLA, up to 200 concurrent requests, PC must stay on. |
| **`named`** | Permanent custom domain (`https://app.yourdomain.com`) | Free Cloudflare account + your domain | Personal sites from your PC | PC must stay powered on; tunnel token stored in OS keychain. |
| **`ssh`** *(optional fallback)* | Temporary (`*.lhr.life`) | Native `ssh` client | Automatic fallback (opt-out with `--fallback none`) | Traffic passes through `localhost.run`; URL rotates. |
| **`vps`** | Permanent custom domain with automatic HTTPS (`Caddy`) | Your own Ubuntu/Debian LTS VPS | 24/7 production hosting | You own and maintain the VPS; zero billing/cloud lock-in. |
| **`netlify`** | Permanent (`*.netlify.app` or custom domain) | Free Netlify account + PAT in OS keychain | 24/7 static hosting without a VPS | **Third-party servers (R11):** subject to Netlify terms/quotas; PAT grants broad account access; password protection is Pro/Enterprise only. |
| **`vercel`** | Permanent (`*.vercel.app` or custom domain) | Vercel account + Team-scoped token | 24/7 static hosting without a VPS | **Third-party servers (R11):** **Hobby free plan is strictly personal, non-commercial use**; password protection requires paid Pro add-on or Enterprise. |
| **`cloudflare-workers`** *(alias `cloudflare-pages`)* | Permanent (`*.workers.dev` or custom domain) | Free Cloudflare account + scoped API Token (`Workers Scripts: Edit`) | 24/7 static hosting alongside Cloudflare DNS | **Third-party servers (R11):** uses Cloudflare Workers Static Assets (recommended successor to Pages direct upload); Global API Key is rejected; password protection requires external Cloudflare Zero Trust Access. |

---

## 🔐 Basic Password Protection by Mode (PV-3 / R13)

> **Important (R13):** Password protection is always labeled **basic protection**, never strong security — anyone who has the shared password can forward it. Click2Site **never simulates** password protection on third-party hosting providers that restrict it to paid plans: trying to publish with a password on an unsupported mode **blocks the publish** instead of exposing the site unprotected.

| Mode / Provider | Basic password protection? | Details |
|---|---|---|
| **`quick`** *(Temporary link)* | **Yes** *(basic protection)* | Enforced by your local server before serving any bytes (salted PBKDF2-SHA256 hash, per-IP rate limiting, `HttpOnly` session cookie). Works with zero-downtime updates and rollback. |
| **`named`** *(Custom domain tunnel)* | **Yes** *(basic protection)* | Enforced by your local server before serving any content. |
| **`ssh`** *(SSH fallback)* | **Yes** *(basic protection)* | Enforced by your local server before exposing content through the tunnel. |
| **`vps`** *(VPS + Caddy)* | **Yes** *(basic protection)* | Translated into Caddy `basic_auth` with a locally generated `$2a$` bcrypt hash and validated with `caddy validate` before reload (automatic rollback on error). |
| **`netlify`** | **No** *(blocked if password set)* | Netlify password protection requires a paid Pro/Enterprise plan. Click2Site does not simulate it. |
| **`vercel`** | **No** *(blocked if password set)* | Vercel password protection requires a paid Pro add-on or Enterprise (not available on Hobby). Click2Site does not simulate it. |
| **`cloudflare-workers`** | **No** *(blocked if password set)* | Direct static uploads have no built-in shared password; configured separately via Cloudflare Zero Trust Access. Click2Site does not simulate it. |

---

## ⚖️ Honest Limitations

- **Your PC must stay on** for `quick`, `named`, and `ssh` modes. For 24/7 availability, use `click2site vps`.
- **Quick tunnels are for testing only:** Cloudflare Quick Tunnels have no uptime guarantee, cap concurrent requests (~200), and assign a new URL whenever a tunnel restarts (hot updates preserve the URL while the tunnel stays alive).
- **Large files:** Files over `64 MiB` are excluded by default (configurable in the app or with `--max-file-size`) and never linked as broken references.
- **No central service, no telemetry:** Click2Site never phones home or checks for updates automatically (the "Check for updates" button in the app only queries GitHub Releases when you click and confirm).
- **No warranty / no support:** Distributed under **Apache-2.0** **"as is", without warranty or support of any kind**. Each user is solely responsible for what they publish. See [ACCEPTABLE_USE.md](ACCEPTABLE_USE.md), [PRIVACY.md](PRIVACY.md), and [SECURITY.md](SECURITY.md).

---

## 📖 Quick CLI Reference

| Command | Purpose |
|---|---|
| `click2site inspect <folder> [--json]` | Inspect files and suggest a template with reason. |
| `click2site templates [--json]` | List all 20 embedded templates from the engine. |
| `click2site scaffold <folder> [--template T] [--update [--yes]] [--force]` | Generate or non-destructively update `<folder>/site/`. |
| `click2site preview <folder> [--json]` | Serve an exact local preview on `127.0.0.1` (no tunnel). |
| `click2site publish <folder> [--mode quick\|named\|ssh\|netlify\|vercel\|cloudflare-workers] [--password-stdin\|--password-file F] [--yes] [--release ID]` | Prepare/scan release (exit 2 without `--yes`) with deterministic metadata and publish. |
| `click2site rollback <site> [--release ID] [--yes] [--json]` | Roll back a site to an archived release while preserving the tunnel and URL. |
| `click2site provider list\|guide\|connect\|oauth\|deploys\|rollback\|capabilities` | Guided static-hosting setup (or optional OAuth PKCE), deploys, rollback, and capability table. |
| `click2site status [--json]` | Show active and stopped sites, cached health, and autostart state. |
| `click2site logs <site> [--json]` | View secret-free site logs. |
| `click2site start <site> [--json]` | Turn a previously published, stopped site back on without recreating it. |
| `click2site stop <site> \| --all` | Stop and turn off sites (without deleting your files). |
| `click2site connections list\|save\|delete` | Manage credentials in the OS keychain (never prints values). |
| `click2site cloudflare guide\|validate-token\|verify\|create-tunnel` | Guided Cloudflare Named Tunnel setup & verification. |
| `click2site dns guide\|check\|diagnose\|cf-create\|cf-delete` | DNS record instructions, propagation check & diagnostics. |
| `click2site vps add\|keygen\|trust\|bootstrap\|deploy\|rollback\|status\|remove\|audit` | 24/7 VPS deployment with Caddy, HTTPS, rollback & audit log. |
| `click2site doctor [--fix] [--json-stream]` | Verify local requirements and optionally download verified `cloudflared`. |
| `click2site autostart on\|off` | Opt-in session autostart (off by default). |
| `click2site install-skill` / `mcp-serve` | Optional AI coding agent integration (see [docs/MCP.md](docs/MCP.md)). |

---

## 📄 License & Community

Licensed under **Apache-2.0** ([LICENSE](LICENSE), [NOTICE](NOTICE)). Contributions welcome — see [CONTRIBUTING.md](CONTRIBUTING.md) and [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).
Documentación en español disponible en [README.es.md](README.es.md).
