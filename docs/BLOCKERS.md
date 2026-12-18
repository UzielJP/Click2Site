# Bloqueos

Registro de bloqueos (PLAN.md: tras dos intentos fallidos, anotar acá y
seguir con lo demás).

## Hito 2 · AP-1 y AP-9 (Empaquetado nativo Wails v3 e ícono de bandeja del sistema)

- **Qué ocurrió:** El entorno de desarrollo local cuenta con Go 1.27.3 portable y Node 24, pero no dispone del CLI `wails3` ni de toolchains CGo / WebView2 / GTK-WebKit2GTK para compilar contenedores nativos Wails v3 hacia Linux, macOS y Windows desde esta máquina sin internet/SDKs nativos.
- **Cómo se resolvió para no frenar el proyecto:** Se implementó la aplicación de escritorio completa en el módulo independiente `ui/` (`ui/cmd/prompt2site-ui` + `ui/app` + `ui/bridge` + `ui/app/frontend/` embebido), compilando con `CGO_ENABLED=0` en Windows, macOS y Linux, con selector nativo de carpetas por SO (`picker_*.go`), ruta estable del motor, textos externalizados (`i18n/es.json`), tema claro/oscuro, accesibilidad por teclado, cero IA y botón manual de búsqueda de actualizaciones.
- **Pendiente cuando se cuente con entorno Wails v3 en los 3 SO:** Envolver `ui/app/frontend/` y `ui/bridge/` en un host Wails v3 con ícono de bandeja nativo (`systray`), manteniendo desactivado el actualizador automático de Wails (LA-5) y probando WebKit/GTK en las distribuciones Linux objetivo.

## Hito 2 · LA-6 y Hito 5 · VP-10 (Validaciones humanas externas)

- **LA-6 (prueba con persona nueva):** Lista de verificación y tabla de fricciones agregadas en `docs/E2E-TESTING.md`; requiere una sesión real con una persona sin conocimiento previo.
- **VP-10 (revisión por otra persona):** Las pruebas unitarias de inyección, el rastro `vps-audit.jsonl` y el trabajo CI con contenedor SSH en Linux están implementados; requiere revisión manual de código por una segunda persona antes del lanzamiento público.

## Plan de Ejecución · Pasos 6, 7 y 9 (Verificaciones físicas / descargas offline pendientes)

- **Android NDK / SDK y dispositivo físico (Pasos 6 y 7):** En este equipo local no están instalados Android SDK, Android NDK (`aarch64-linux-android24-clang`), `gradle` ni `adb`. El proyecto Android nativo completo (`mobile/android-app/`), la unificación `FileAdapter` y el job CI `android-debug-apk` (`ubuntu-latest`) quedaron implementados y validados por tests de contrato y manifest; la compilación real del APK debug y las mediciones/QA en teléfono Android 10–15 físico quedan pendientes de un entorno con NDK/SDK (ver `docs/ANDROID.md` y `docs/QA-manual.md` §7).
- **Binarios upstream de terceros (Paso 9):** Respetando la restricción offline (no descargar de internet ni inventar hashes), el catálogo oficial PL-13 (`pdf.js` → `SheetJS` → `Tesseract.js` → `ffmpeg.wasm`), la verificación SHA-256, los endpoints locales cero-CDN (`/explorer/packs`), `NOTICE` y los tests de humo quedaron implementados y en verde; los artefactos `.mjs`/`.wasm` upstream y la medición real de RAM en Android se incorporan siguiendo `docs/THIRD-PARTY-PACKS.md` §3 cuando se autorice descarga de red.
