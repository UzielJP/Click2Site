# Fischglas *(antes Click2Site)*

<p align="left">
  <a href="README.md">Read in English</a> | <b>Español</b> &nbsp;•&nbsp;
  <a href="#-descargar-instaladores-windows-linux-macos-y-android">⬇️ Descargar Instaladores (Windows, Linux, macOS y Android)</a> &nbsp;•&nbsp;
  <a href="https://github.com/UzielJP/Click2Site/releases">📦 Releases en GitHub</a> &nbsp;•&nbsp;
  <a href="https://github.com/UzielJP/Click2Site/actions/workflows/ci.yml">🤖 Últimas Builds CI (PC + APK Android)</a>
</p>

> **Explorador universal de archivos local, 21 visores y editores sin internet, salas para compartir carpetas y publicación web en un clic** — sin telemetría, sin publicidad, sin dependencia de IA y con motor Go 100 % stdlib.

**Fischglas** pone al **Explorador Universal de Archivos** en el centro (PC y Android), conservando el alias `click2site` y la migración automática sin pérdida de sitios, releases ni credenciales (`fischglas` → `click2site` → `prompt2site`):

1. **Explorador Universal (`127.0.0.1`):** Abrir carpetas sin crear archivos ni dotfiles (`FG-101`), búsqueda recursiva (`FG-103`), ordenamiento, copiar/mover/renombrar con aviso de conflicto, papelera recuperable externa, historial de versiones y listas virtualizadas para 1.000–10.000+ archivos.
2. **21 Visores y Editores Integrados (cero CDN):**
   - **Imágenes y multimedia:** PNG/JPG/WebP/GIF/BMP/ICO/AVIF (editor Canvas + inspección/limpieza EXIF/PNG sin pisar originales), Audio (ID3v2/v1 y carátula, Modo Música persistente, `.m3u`, `MediaSession`), Video (subtítulos `.srt`/`.vtt`).
   - **Documentos y Oficina (Go stdlib):** PDF (ver + rotar, separar, unir con soporte PDF 1.5+ `/ObjStm` y `/XRef` vía `compress/zlib`; los cifrados devuelven error claro `FG-104` sin romper ni pisar originales), Excel `.xlsx` (muestra valores cacheados y protege fórmulas), Word `.docx` y PowerPoint `.pptx` (edición quirúrgica preservando estilos y medios).
   - **Lectura, comprimidos y especializados:** EPUB y CBZ con memoria de página, ZIP/TAR/TGZ/GZ con extracción anti Zip Slip y topes tipados, inspector APK con decodificador binario AXML, HTML/SVG aislado (`iframe sandbox` + `CSP: sandbox`), Markdown, JSON, CSV/TSV, EML (extraer adjuntos), VCF/ICS, Fuentes, GPX en SVG y visor `unsupported` de metadatos (los ejecutables **nunca** se ejecutan).
3. **"Abrir con Fischglas" (opción elegible, nunca predeterminado forzado):** Instancia única por `127.0.0.1` con token, sesión de archivo suelto en solo lectura limitada a la carpeta contenedora, registro `HKCU` reversible en Windows (todos los grupos en **No** por defecto, sin tocar `UserChoice`), `.desktop` en Linux (sin `xdg-mime default`), `LSHandlerRank=Alternate` en macOS/iOS e intents `content://` en Android sin `MANAGE_EXTERNAL_STORAGE`.
4. **Compartir y Colaborar en Salas:** Escaneo obligatorio de secretos previo, puerto independiente para invitados en `127.0.0.1`, tokens de 32 bytes guardados como hash SHA-256 (`#fragment → POST → cookie HttpOnly`), roles **Ver (`403` escritura)** y **Editar**, seguir al presentador / obligar a seguir por long polling, subida por partes con copias de conflicto, expulsión/cierre instantáneo y generador QR ISO/IEC 18004 (SVG/PNG).
5. **Publicación Web (20 Plantillas Embebidas):** Publicá cualquier carpeta con `quick`, `named`, `ssh`, `vps` (Caddy + HTTPS automático + `basic_auth` bcrypt `$2a$`), `netlify`, `vercel` o `cloudflare-workers`, con Editor Visual de Páginas, actualización en caliente conservando URL y rollback instantáneo.
6. **App Android sobre Motor Go (`mobile/android-app/`):** Usa el mismo adaptador HTTP de PC y los mismos 21 visores sobre `libfischglas.so` (`ForegroundService` en `127.0.0.1`), con pantalla explicativa de permisos + modo reducido, caché aislada de solo lectura para `content://`, modo invitado para salas (creación solo desde PC), botón atrás, rotación y `MediaSession`.

---

## ⬇️ Descargar Instaladores (Windows, Linux, macOS y Android)

> **¿Dónde están los instaladores compilados en GitHub?**
> Los ejecutables compilados (`.exe`, `.apk`, `.zip`, `.tar.gz`) **no** se guardan adentro de las carpetas del código fuente (`dist/` está en `.gitignore` para no llenar el repositorio de binarios pesados). En GitHub los descargás desde **Releases** o desde **Actions → Artifacts**:

1. **Releases oficiales (recomendado para cualquier usuario):**
   Entrá a **[Releases](https://github.com/UzielJP/Click2Site/releases)** (columna derecha del repositorio en GitHub) → abrí **Assets** en la última versión publicada.
2. **Última compilación automática (cada `push` a `main`):**
   Entrá a **[Actions → CI](https://github.com/UzielJP/Click2Site/actions/workflows/ci.yml)** → abrí la última corrida en verde → bajá hasta el final en la sección **Artifacts**:
   - **`Fischglas-desktop-installers`** — Instaladores de Windows, Linux y macOS + `checksums.txt`.
   - **`Fischglas-android-apk`** — `Fischglas-android-arm64-debug.apk` + `android-checksums.txt`.

| Plataforma | Instalador / Paquete | Cómo instalar |
|---|---|---|
| **Windows (64-bit)** | `Fischglas-setup-windows-amd64.exe` *(instalador visual)*<br>`Fischglas-app_windows_amd64.zip` *(portable)* | Doble clic al `.exe` (instala solo para tu usuario en `HKCU`, sin pedir administrador, incluye desinstalador y "Abrir con" opcional) o descomprimí el `.zip`. |
| **Linux (64-bit)** | `Fischglas-setup-linux-amd64` *(instalador visual)*<br>`Fischglas-app_linux_amd64.tar.gz` *(portable)* | Ejecutá `chmod +x Fischglas-setup-linux-amd64 && ./Fischglas-setup-linux-amd64` (instala en `~/.local/bin` y crea el lanzador `.desktop`). |
| **macOS (Apple Silicon)** | `Fischglas-app_macos_arm64.tar.gz` | Descomprimí y abrí `Instalar Click2Site.app` o `Click2Site.app`. |
| **Android (arm64-v8a)** | `Fischglas-android-arm64-debug.apk` | Pasá el `.apk` al teléfono y abrilo (permití "Instalar apps desconocidas"). Trae el motor Go nativo (`libfischglas.so`) y los 21 visores offline. |

> **Alias compatible y migración (`fischglas` / `click2site`):** El binario canónico es `fischglas` y **`click2site` viene incluido como alias compatible** (`cmd/click2site`). Al iniciar, los sitios, releases (con `ReleaseDir` reescrito) y credenciales guardadas en `click2site` o `prompt2site` se migran automáticamente a `~/.fischglas` (`%APPDATA%\fischglas`) sin borrar el origen.

### Verificar hashes SHA-256 y avisos del sistema
Verificá siempre el hash SHA-256 antes de ejecutar los paquetes (`Fischglas-installers-checksums.txt` / `dist/checksums.txt` para PC y `android-checksums.txt` para Android):
- **Windows:** `Get-FileHash .\Fischglas-setup-windows-amd64.exe -Algorithm SHA256` *(SmartScreen puede avisar "editor desconocido" porque los binarios abiertos no tienen firma paga: tras validar el hash, elegí Más información → Ejecutar de todas formas).*
- **Linux / macOS:** `sha256sum -c checksums.txt` *(en macOS, Gatekeeper puede pedir Clic derecho → Abrir).*

### Compilar instaladores localmente desde el código fuente (Go 1.27+ stdlib)
```bash
# 1) Generar todos los instaladores de PC (Windows, Linux y macOS) en dist/
go run scripts/build-packages.go -version 0.1.0-fischglas.1

# 2) Generar el APK de Android en dist/ (requiere JDK 17+, Android SDK/NDK r27+ y Gradle)
bash scripts/build-android-apk.sh                                    # Linux / macOS
powershell -ExecutionPolicy Bypass -File scripts/build-android-apk.ps1  # Windows

# 3) Compilar binarios individuales y correr toda la suite de tests
go build ./cmd/fischglas
go build ./cmd/click2site
(cd ui && go build ./...)
go test -race -count=1 ./...
(cd ui && go test -race -count=1 ./...)
node mobile/scripts/sync-shared-web.js --check
node --test
```

---

## 📚 Documentación del Proyecto

- [docs/MATRIZ.md](docs/MATRIZ.md) — Matriz real de estado por función, visor y plataforma (incluye columna *Abrir con*).
- [docs/ARQUITECTURA.md](docs/ARQUITECTURA.md) — Paquetes, límites `BA-3`, errores tipados y flujo PC/Android.
- [docs/ANDROID.md](docs/ANDROID.md) — Capacidades Android, degradaciones, presupuesto de memoria y motor Go.
- [docs/THIRD-PARTY-PACKS.md](docs/THIRD-PARTY-PACKS.md) — Política PL-13 y catálogo verificado de paquetes opcionales (`pdf.js`, `SheetJS`, `Tesseract.js`, `ffmpeg.wasm`).
- [docs/QA-manual.md](docs/QA-manual.md) — Checklist manual PC y teléfono físico.
- [docs/COBERTURA.md](docs/COBERTURA.md) — Cobertura por paquete y resultados de fuzzing nativo Go.

---

## ⚖️ Licencia y Limitaciones Honestas

Distribuido bajo licencia **Apache-2.0** tal cual, **sin garantía ni soporte** ([LICENSE](LICENSE), [NOTICE](NOTICE), [ACCEPTABLE_USE.md](ACCEPTABLE_USE.md), [PRIVACY.md](PRIVACY.md), [SECURITY.md](SECURITY.md)). Sin telemetría ni cargas desde CDN.
