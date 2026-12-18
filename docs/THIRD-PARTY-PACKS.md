# Política de Paquetes Opcionales y Dependencias de Terceros (PL-13 / Paso 9)

Esta política regula la inclusión de librerías JavaScript o módulos WebAssembly de terceros en **Fischglas** (Regla R7, Hito 7 · PL-13 y Paso 9).

---

## 1. Reglas obligatorias

1. **Cero CDN:** Ninguna plantilla, visor ni pantalla puede cargar scripts, estilos o módulos WASM desde URLs externas.
2. **Paquetes opcionales verificados con SHA-256 (`internal/packs`):**
   - El binario principal (`fischglas` / `click2site`) se mantiene 100 % Go stdlib bajo **Apache-2.0**.
   - Los 4 motores opcionales del Paso 9 viven fuera del binario, en `<stateDir>/packs/<id>@<version>/` con un archivo `pack.json` que declara `id`, `version` fija, `license`, `attribution` y el hash **SHA-256** exacto de cada archivo.
   - El demonio solo expone archivos mediante `GET /explorer/packs` y `GET /explorer/packs/file` tras ejecutar `packs.VerifyPackDir()` (rechaza CDN, symlinks, path traversal, licencias no permitidas, tamaño > 15 MiB o discrepancia de 1 solo byte en SHA-256).
3. **Licencias y atribución:** Las atribuciones oficiales de los 4 módulos opcionales constan en [NOTICE](../NOTICE).

---

## 2. Catálogo Oficial del Paso 9 (Orden Estricto)

| Orden | ID (`internal/packs`) | Librería | Versión fija | Licencia | Función que aporta | Presupuesto instalador | Presupuesto RAM Android | Estado actual (offline) |
|---:|---|---|---|---|---|---:|---:|---|
| 1 | `pdfjs` | **PDF.js** | `4.8.69` | `Apache-2.0` | Visor PDF completo en WebView Android/PC (suplementa a `pdf_ops.go` stdlib con `/ObjStm`+`/XRef`) | ≤ 3 MiB | ≤ 45 MiB | Framework + verificación SHA-256 + endpoint local + test de humo en verde; **binario upstream no descargado offline** |
| 2 | `sheetjs` | **SheetJS Community** | `0.20.3` | `Apache-2.0` | Evaluación y recálculo local de fórmulas Excel (suplementa protección de fórmulas OOXML) | ≤ 2 MiB | ≤ 25 MiB | Framework + verificación SHA-256 + endpoint local + test de humo en verde; **binario upstream no descargado offline** |
| 3 | `tesseractjs` | **Tesseract.js** | `5.1.1` | `Apache-2.0` | OCR local en navegador/WebView (sin nube ni IA externa) | ≤ 14 MiB *(con `spa`/`eng`)* | ≤ 95 MiB | Framework + verificación SHA-256 + endpoint local + test de humo en verde; **binario upstream no descargado offline** |
| 4 | `ffmpegwasm` | **ffmpeg.wasm** | `0.12.10` | `LGPL-2.1` *(externo)* | Conversión local de video/audio en WebAssembly | ≤ 15 MiB | ≤ 140 MiB | Framework + verificación SHA-256 + endpoint local + test de humo en verde; **binario upstream no descargado offline** |

---

## 3. Cómo instalar y medir cada paquete real (cuando se autorice descarga desde internet)

Para cada paquete en orden (`1 → 2 → 3 → 4`):
1. Descargar el release oficial de la versión fija indicada en la tabla.
2. Copiar los archivos `.js`/`.mjs`/`.wasm` en `<stateDir>/packs/<id>@<version>/` (sin referencias a CDN).
3. Calcular el SHA-256 real de cada archivo (`Get-FileHash -Algorithm SHA256` o `sha256sum`) y generar `pack.json`.
4. Verificar localmente con `GET /explorer/packs` (con `X-Fischglas-Token`) que `verified: true` y anotar el tamaño real (`totalBytes`) y consumo de memoria RSS en Android (`adb shell dumpsys meminfo app.fischglas.android`) en [docs/QA-manual.md](./QA-manual.md).
