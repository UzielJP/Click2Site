# Política de paquetes opcionales y código de terceros (PL-13)

Esta política regula la inclusión de librerías JavaScript o módulos WebAssembly de terceros en `prompt2site` (Regla R7 y Hito 7 · PL-13).

## Reglas obligatorias

1. **Prohibido cargar desde CDN:** Ninguna plantilla ni pantalla puede cargar scripts, estilos o módulos WASM desde URLs externas.
2. **Paquetes opcionales verificados con SHA-256:**
   - El binario principal (`prompt2site`) se mantiene liviano y 100 % en Apache-2.0.
   - Los motores pesados o bajo licencias copyleft (por ejemplo, núcleos de emulación GPL/MPL en `retro-emulator` o el runtime `sql.js` WASM para ejecutar consultas SQL completas en `sqlite-studio`) se instalan únicamente como paquetes opcionales en `<estado>/packs/<id>@<version>/`.
   - Cada paquete exige un manifiesto con: `id`, `version` fija, `license`, `attribution`, `maxBytes` (tope global **15 MiB**), y el hash **SHA-256** exacto de cada archivo.
3. **Licencias aceptadas:**
   - **Núcleo embebido:** únicamente código propio Apache-2.0 (o permisivas Apache-2.0 / MIT / BSD-2-Clause / BSD-3-Clause / ISC con atribución obligatoria en `NOTICE`).
   - **Paquetes opcionales externos al binario:** pueden usar licencias permisivas, MPL-2.0 o GPLv2/GPLv3 siempre que se instalen por separado, nunca se enlacen en el binario principal y conserven su texto de licencia y atribución.
   - **Prohibidos:** núcleos o librerías con licencia no comercial (por ejemplo, núcleos habituales de SNES o Mega Drive de uso no comercial).
4. **Verificación automática (`internal/packs`):** Antes de habilitar o copiar cualquier paquete opcional a un sitio, `internal/packs.VerifyPack` comprueba licencia, tope de 15 MiB, prohibición de URLs de CDN, ausencia de path traversal y coincidencia exacta de cada SHA-256.
