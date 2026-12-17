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

## Plan de Ejecución · Paso 6 y Paso 7 (Android NDK / SDK y dispositivo físico)

- **Qué ocurrió:** En este equipo no están instalados Android SDK (`ANDROID_HOME`/`ANDROID_SDK_ROOT`), Android NDK (`ANDROID_NDK_HOME`, `aarch64-linux-android24-clang`), `gradle` ni `adb` (solo JDK 21). Al ejecutar `GOOS=android GOARCH=arm64 CGO_ENABLED=1 go build ./cmd/click2site` falló con `cgo: C compiler "gcc" not found`.
- **Qué sí se verificó:** `GOOS=android GOARCH=arm64 CGO_ENABLED=0 go build ./cmd/click2site` compiló sin errores de código (`11.206.950 B` ≈ 10,69 MiB con `-ldflags="-s -w"`), demostrando compatibilidad de código Go del motor.
- **Cómo quedó registrado:** En la rama sin mergear `proto/android-engine` (`add8c06`) quedaron documentados el procedimiento exacto de instalación/compilación NDK (`docs/ANDROID.md` §4), la comparación Plan A/B/C, la plantilla de mediciones y el esqueleto mínimo Kotlin (`mobile/android-proto/`). El Paso 7 queda bloqueado hasta compilar y medir el prototipo en un teléfono Android físico y recibir confirmación del usuario.

## Plan de Ejecución · Pasos 8 y 9 (Requieren aprobación explícita)

- **Paso 8 (Release / renombre definitivo a Fischglas + tag):** retenido hasta aprobación explícita del usuario.
- **Paso 9 (Dependencias JS/WASM de terceros: `pdf.js` → `SheetJS` → `Tesseract.js` → `ffmpeg.wasm`):** prohibidas sin aprobación individual y verificación de versión fija, hash, licencia en `NOTICE`, cero CDN e impacto en memoria Android.
