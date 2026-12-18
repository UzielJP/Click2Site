# Fischglas *(formerly Click2Site)*

<p align="left">
  <b>English</b> | <a href="README.es.md">Leer en Español</a> &nbsp;•&nbsp;
  <a href="#-download-installers-windows-linux-macos--android">⬇️ Download Installers (Windows, Linux, macOS & Android)</a> &nbsp;•&nbsp;
  <a href="https://github.com/UzielJP/Click2Site/releases">📦 GitHub Releases</a> &nbsp;•&nbsp;
  <a href="https://github.com/UzielJP/Click2Site/actions/workflows/ci.yml">🤖 Latest CI Builds (PC + Android APK)</a>
</p>

> **Your private, offline-first universal file explorer, 21-format viewer/editor, live folder sharing tool, and instant website publisher** — zero telemetry, zero ads, zero AI lock-in, and zero external Go dependencies in the core engine.

**Fischglas** puts the **Universal File Explorer** at the center of your desktop and phone, while preserving the full `click2site` command alias and seamless state/credential migration (`fischglas` → `click2site` → `prompt2site`):

1. **Universal File Explorer (`127.0.0.1` local engine):** Browse, search recursively, sort, copy, move, rename with conflict notices, use an external recoverable Trash + version history without creating dotfiles in your folders (`FG-101`), and scroll 1,000–10,000+ files smoothly with virtualized lists.
2. **21 Built-in Viewers & Safe Editors (zero CDN):**
   - **Media & Images:** PNG/JPG/WebP/GIF/BMP/ICO/AVIF (+ Canvas editor, EXIF/PNG metadata inspection & stripping without overwriting originals), Audio (+ ID3v2/v1 & cover art, persistent Music mode, `.m3u`, `MediaSession`), Video (+ `.srt`/`.vtt` subtitles).
   - **Documents & Office (pure Go stdlib):** PDF (view + rotate, split, merge, including PDF 1.5+ `/ObjStm` and `/XRef` streams via `compress/zlib`; encrypted PDFs return clear `FG-104` without corrupting originals), Excel `.xlsx` (cached formula values displayed & formulas protected), Word `.docx`, PowerPoint `.pptx` (surgical OOXML editing preserving styles & media).
   - **Reading, Archives & Specialized:** EPUB & CBZ readers with page memory, ZIP/TAR/TGZ/GZ safe inspection & Zip-Slip-proof extraction, APK binary `AndroidManifest.xml` (AXML) inspector, isolated HTML/SVG sandbox (`iframe sandbox` + `CSP: sandbox`), Markdown, JSON, CSV/TSV, EML (+ attachment extraction), VCF/ICS, Fonts (`TTF`/`OTF`/`WOFF2`), GPX track SVG viewer, plus metadata-only `unsupported` fallback (executables are **never** executed).
3. **Open With Fischglas (never forces itself as default):** Single-instance file handoff over `127.0.0.1` with token, read-only standalone session jailed to the containing folder, opt-in per-user `HKCU` Windows registration (all groups **No** by default, never touches `UserChoice`, fully reverted on uninstall), Linux `.desktop` (`%F`, never runs `xdg-mime default`), macOS/iOS `LSHandlerRank=Alternate`, and Android `content://` intents without `MANAGE_EXTERNAL_STORAGE`.
4. **Live Folder Sharing & Collaboration Rooms:** Mandatory secret scan before sharing, separate guest port on `127.0.0.1`, 32-byte SHA-256 hashed tokens (`#fragment → POST → HttpOnly cookie`), distinct **View (`403` writes)** and **Edit** roles, presenter follow / force-follow over long polling, chunked uploads with conflict copies, instant kick/close, and built-in ISO/IEC 18004 SVG/PNG QR generator.
5. **One-Click Web Publishing (20 Built-in Templates):** Publish any open folder locally or via `quick`, `named` (Cloudflare Tunnel), `ssh`, `vps` (Caddy + automatic HTTPS + `$2a$` bcrypt `basic_auth`), `netlify`, `vercel`, or `cloudflare-workers`, with Visual Page Editor, live hot-updates preserving URL, and instant rollback.
6. **Android Native App (`mobile/android-app/`):** Shares the exact same HTTP `FileAdapter` and 21 viewer modules over the packaged Go engine (`libfischglas.so` via `ForegroundService` on `127.0.0.1`), with explained storage permissions + reduced mode, isolated `content://` read-only cache, guest room mode, hardware Back navigation, rotation state persistence, and `MediaSession`.

---

## ⬇️ Download Installers (Windows, Linux, macOS & Android)

> **Where are the compiled installers on GitHub?**
> Compiled binaries (`.exe`, `.apk`, `.zip`, `.tar.gz`) are **not** stored inside the Git source tree (`dist/` is listed in `.gitignore` to keep the repository lightweight). On GitHub, download them from **Releases** or **Actions → Artifacts**:

1. **Official Releases (recommended for end users):**
   Open the **[Releases](https://github.com/UzielJP/Click2Site/releases)** page (right sidebar on GitHub) → expand **Assets** on the latest release.
2. **Latest Automatic Build (every push to `main`):**
   Open **[Actions → CI](https://github.com/UzielJP/Click2Site/actions/workflows/ci.yml)** → click the latest green run → scroll down to **Artifacts**:
   - **`Fischglas-desktop-installers`** — Windows, Linux & macOS installers + `checksums.txt`.
   - **`Fischglas-android-apk`** — `Fischglas-android-arm64-debug.apk` + `android-checksums.txt`.

| Platform | Installer / Package | How to install |
|---|---|---|
| **Windows (x64)** | `Fischglas-setup-windows-amd64.exe` *(visual installer)*<br>`Fischglas-app_windows_amd64.zip` *(portable)* | Double-click the `.exe` (per-user `HKCU` install, no admin needed, includes uninstaller & opt-in "Open With") or extract the `.zip`. |
| **Linux (x64)** | `Fischglas-setup-linux-amd64` *(visual installer)*<br>`Fischglas-app_linux_amd64.tar.gz` *(portable)* | Run `chmod +x Fischglas-setup-linux-amd64 && ./Fischglas-setup-linux-amd64` (installs to `~/.local/bin` + `.desktop` launcher). |
| **macOS (arm64)** | `Fischglas-app_macos_arm64.tar.gz` | Extract and run `Instalar Click2Site.app` or `Click2Site.app` directly. |
| **Android (arm64-v8a)** | `Fischglas-android-arm64-debug.apk` | Transfer to your Android phone and open it (allow "Install unknown apps"). Includes the native Go engine (`libfischglas.so`) and all 21 offline viewers. |

> **CLI Compatibility Alias (`fischglas` / `click2site`):** The canonical binary is `fischglas`, and **`click2site` remains bundled as a first-class alias** (`cmd/click2site`). Existing sites, releases (`ReleaseDir` rewritten), and OS keychain / `0600` credentials migrate automatically from `click2site` or `prompt2site` to `~/.fischglas` (`%APPDATA%\fischglas`).

### Verify SHA-256 Checksums & OS Warnings
Always verify SHA-256 hashes before running downloaded packages (`Fischglas-installers-checksums.txt` / `dist/checksums.txt` for desktop, `android-checksums.txt` for Android):
- **Windows:** `Get-FileHash .\Fischglas-setup-windows-amd64.exe -Algorithm SHA256` *(SmartScreen may show "Unknown publisher" because community builds are unsigned — click More info → Run anyway after verifying the hash).*
- **Linux / macOS:** `sha256sum -c checksums.txt` *(macOS Gatekeeper may require Right-click → Open).*

### Build Installers Locally from Source (Go 1.27+ stdlib only)
```bash
# 1) Compile all desktop visual installers & portable packages into dist/
go run scripts/build-packages.go -version 0.1.0-fischglas.1

# 2) Compile Android APK into dist/ (requires JDK 17+, Android SDK/NDK r27+ & Gradle)
bash scripts/build-android-apk.sh                                    # Linux / macOS
powershell -ExecutionPolicy Bypass -File scripts/build-android-apk.ps1  # Windows

# 3) Compile individual binaries & run the full test suite
go build ./cmd/fischglas
go build ./cmd/click2site
(cd ui && go build ./...)
go test -race -count=1 ./...
(cd ui && go test -race -count=1 ./...)
node mobile/scripts/sync-shared-web.js --check
node --test
```

---

## 📖 Quick CLI Reference (`fischglas` or `click2site`)

| Command | Purpose |
|---|---|
| `fischglas explore list <folder> [--json]` | Paginated, sorted directory listing without touching user files (`FG-101`). |
| `fischglas explore search <folder> --q <text> [--ext .pdf]` | Recursive search by name or extension (`FG-103`). |
| `fischglas explore hash\|split\|join\|zip\|unzip\|strip-meta` | Everyday local file tools (SHA-256/SHA-1/MD5, split/join, safe ZIP, EXIF/PNG stripping). |
| `fischglas explore pdf-rotate\|pdf-split\|pdf-merge` | Local PDF operations (classic + PDF 1.5+ `/ObjStm`/`/XRef`) without overwriting originals. |
| `fischglas explore qr <text> --out qr.svg` | Generate ISO/IEC 18004 QR codes (SVG/PNG) completely offline. |
| `fischglas inspect\|templates\|scaffold\|preview\|publish\|rollback` | Full 20-template site publishing, local preview (`127.0.0.1`), and instant rollback. |
| `fischglas provider\|vps\|connections\|status\|start\|stop\|logs` | Manage static providers, VPS Caddy deploys, OS keychain credentials, and live sites. |

---

## 🔐 Security, Privacy & Honest Limitations

- **Loopback-only servers:** Daemon, desktop UI, local preview, and sharing rooms bind strictly to `127.0.0.1` with constant-time token verification and non-loopback `Host`/`Origin` blocking (`403`).
- **Basic password protection (R13):** Always labeled **basic protection** (PBKDF2-SHA256 600k iterations, anti-spoofing IP rate limit behind Caddy/Cloudflare, or Caddy `$2a$` bcrypt on VPS). Never simulated on free tiers of Netlify/Vercel/Cloudflare Workers.
- **Optional third-party JS/WASM modules (`pdf.js`, `SheetJS`, `Tesseract.js`, `ffmpeg.wasm`):** Zero CDN; governed by strict SHA-256 offline verification in `internal/packs` (see [docs/THIRD-PARTY-PACKS.md](docs/THIRD-PARTY-PACKS.md)).
- **Android APK verification:** The Android Go-engine app (`mobile/android-app/`) and CI build job (`android-debug-apk`) are ready for NDK/SDK compilation and physical-device QA ([docs/ANDROID.md](docs/ANDROID.md), [docs/QA-manual.md](docs/QA-manual.md)).
- **No telemetry, no warranty, no support:** Licensed under **Apache-2.0** (see [LICENSE](LICENSE), [NOTICE](NOTICE), [ACCEPTABLE_USE.md](ACCEPTABLE_USE.md), [PRIVACY.md](PRIVACY.md), [SECURITY.md](SECURITY.md)).
