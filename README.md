# prompt2site

<p align="left">
  <b>English</b> | <a href="README.es.md">Leer en Español</a>
</p>

> Turn any folder on your computer into a live, safe website in under 2 minutes — no terminal, no AI, and no cloud account required.

`prompt2site` is an open-source, zero-telemetry desktop app and single-binary Go CLI (zero external Go dependencies in the engine):
1. **Works without AI or terminal:** Pick any folder from the desktop app (`prompt2site-ui`) or CLI, preview locally on `127.0.0.1`, inspect what will be shared, and publish with one confirmation.
2. **16 built-in templates:** Automatically detects and renders static HTML (`static`), photos (`photo-wall`), documents (`docs`), presentations (`slides`), audio (`audio-player`), CSV/TSV/JSON tables (`data-explorer`), blogs/changelogs (`changelog`), Kanban boards (`kanban`), bio links (`link-hub`), Jupyter notebooks (`notebook-viewer`), source code (`code-viewer`), before/after & diffs (`before-after`), OpenAPI/Postman docs (`api-docs`), WebAssembly (`wasm-games`), landings (`landing`), and general files (`file-gallery`).
3. **Safety first:** Reviewing never alters live sites (`pending/<releaseId>`), automatic secret scanning blocks leaks by default with `[OCULTO]` redaction, all local servers bind strictly to `127.0.0.1`, and tokens live in your OS keychain.
4. **Optional AI agent integrations:** Existing skills (`prompt2site-publish`, `prompt2site-make-page`) and the stdio MCP server (`prompt2site mcp-serve`) remain fully supported if you choose to use them.

> **30-second walkthrough (desktop app):** Open `prompt2site-ui` → Check requirements → Pick folder → Pick style → Preview locally (`127.0.0.1`) → Review files & confirm → Copy live link. *(Record/embed `docs/demo-30s.gif` when tagging the public release.)*

---

## ⬇️ Download & Installation

### Desktop App (recommended — no terminal)
Download `prompt2site-app_<os>_<arch>.zip` (Windows) or `.tar.gz` (macOS / Linux) from [GitHub Releases](https://github.com/UzielJP/prompt2site/releases), verify its SHA-256 checksum, extract, and launch `prompt2site-ui`.

### CLI One-Command Installer (verifies SHA-256 checksums)

**Linux / macOS:**
```bash
curl -fsSL https://raw.githubusercontent.com/UzielJP/prompt2site/main/install.sh | sh
```

**Windows (PowerShell):**
```powershell
irm https://raw.githubusercontent.com/UzielJP/prompt2site/main/install.ps1 | iex
```

*(Installers always ask before downloading `cloudflared`, installing agent skills, or enabling autostart — all default to **No**.)*

### Verify Checksums & OS Security Warnings (SmartScreen / Gatekeeper)

Until binaries are code-signed with commercial certificates, Windows and macOS may display an unknown-publisher warning. Always verify the SHA-256 checksum against `checksums.txt` from the release first:

**Windows (PowerShell):**
```powershell
Get-FileHash .\prompt2site-app_windows_amd64.zip -Algorithm SHA256
# Compare with the matching line in checksums.txt
```
If **Windows SmartScreen** ("Windows protected your PC") appears after verifying the hash: click **More info** → **Run anyway**.

**macOS (Terminal):**
```bash
shasum -a 256 prompt2site-app_darwin_arm64.tar.gz
# Compare with checksums.txt
```
If **macOS Gatekeeper** blocks the app after verifying the hash: right-click the binary → **Open** → **Open** (or go to **System Settings → Privacy & Security → Open Anyway**).

**Linux:**
```bash
sha256sum prompt2site-app_linux_amd64.tar.gz
```

---

## 🌐 Publishing Modes Comparison

| Mode | URL stability | Requirements | Best for | Key limitation |
|---|---|---|---|---|
| **`quick`** *(default)* | Temporary (`*.trycloudflare.com`, changes on tunnel restart) | Free, no account (`cloudflared`) | Quick demos & testing | **Testing only:** no SLA, up to 200 concurrent requests, PC must stay on. |
| **`named`** | Permanent custom domain (`https://app.yourdomain.com`) | Free Cloudflare account + your domain | Personal sites from your PC | PC must stay powered on; tunnel token stored in OS keychain. |
| **`ssh`** *(optional fallback)* | Temporary (`*.lhr.life`) | Native `ssh` client | Automatic fallback (opt-out with `--fallback none`) | Traffic passes through `localhost.run`; URL rotates. |
| **`vps`** | Permanent custom domain with automatic HTTPS (`Caddy`) | Your own Ubuntu/Debian LTS VPS | 24/7 production hosting | You own and maintain the VPS; zero billing/cloud lock-in. |

---

## ⚖️ Honest Limitations

- **Your PC must stay on** for `quick`, `named`, and `ssh` modes. For 24/7 availability, use `prompt2site vps`.
- **Quick tunnels are for testing only:** Cloudflare Quick Tunnels have no uptime guarantee, cap concurrent requests (~200), and assign a new URL whenever a tunnel restarts (hot republishes preserve the URL while the tunnel stays alive).
- **Large files:** Files over `64 MiB` are excluded by default (configurable with `--max-file-size`) and never linked as broken references.
- **No central service, no telemetry:** `prompt2site` never phones home or checks for updates automatically (the "Check for updates" button in the app only queries GitHub Releases when you click and confirm).
- **No warranty / no support:** Distributed under **Apache-2.0** **"as is", without warranty or support of any kind**. Each user is solely responsible for what they publish. See [ACCEPTABLE_USE.md](ACCEPTABLE_USE.md), [PRIVACY.md](PRIVACY.md), and [SECURITY.md](SECURITY.md).

---

## 📖 Quick CLI Reference

| Command | Purpose |
|---|---|
| `prompt2site inspect <folder> [--json]` | Inspect files and suggest a template with reason. |
| `prompt2site templates [--json]` | List all 16 embedded templates from the engine. |
| `prompt2site scaffold <folder> [--template T] [--update [--yes]] [--force]` | Generate or non-destructively update `<folder>/site/`. |
| `prompt2site preview <folder> [--json]` | Serve an exact local preview on `127.0.0.1` (no tunnel). |
| `prompt2site publish <folder> [--yes] [--release ID] [--json-stream]` | Prepare/scan release (exit 2 without `--yes`) and publish. |
| `prompt2site status [--json]` | Show active sites, cached health, and autostart state. |
| `prompt2site logs <site> [--json]` | View secret-free site logs. |
| `prompt2site stop <site> \| --all` | Stop and unpublish sites. |
| `prompt2site connections list\|save\|delete` | Manage credentials in the OS keychain (never prints values). |
| `prompt2site cloudflare guide\|validate-token\|verify\|create-tunnel` | Guided Cloudflare Named Tunnel setup & verification. |
| `prompt2site dns guide\|check\|diagnose\|cf-create\|cf-delete` | DNS record instructions, propagation check & diagnostics. |
| `prompt2site vps add\|keygen\|trust\|bootstrap\|deploy\|rollback\|status\|remove\|audit` | 24/7 VPS deployment with Caddy, HTTPS, rollback & audit log. |
| `prompt2site doctor [--fix] [--json-stream]` | Verify local requirements and optionally download verified `cloudflared`. |
| `prompt2site autostart on\|off` | Opt-in session autostart (off by default). |
| `prompt2site install-skill` / `mcp-serve` | Optional AI coding agent integration (see [docs/MCP.md](docs/MCP.md)). |

---

## 📄 License & Community

Licensed under **Apache-2.0** ([LICENSE](LICENSE), [NOTICE](NOTICE)). Contributions welcome — see [CONTRIBUTING.md](CONTRIBUTING.md) and [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).
Documentación en español disponible en [README.es.md](README.es.md).
