# Plan de Acción e Historias de Usuario: Instalador Visual, Aplicación de Escritorio Nativa y UI/UX Frutiger Aero

Este plan detalla la arquitectura, las historias de usuario (HU), los criterios de aceptación verificables y la secuencia de implementación para completar tres entregas concretas sobre `prompt2site` —manteniendo intactas todas las reglas del proyecto (**Go stdlib únicamente**, **sin IA**, **sin telemetría**, **solo `127.0.0.1`**, **nada se publica sin confirmación explícita**):

1. **Instalador y Desinstalador Visuales (sin CMD / sin terminal)** para Windows, Linux y macOS.
2. **Aplicación de Escritorio Nativa con ventana propia** (sin barra de direcciones ni pestañas del navegador).
3. **Rediseño exacto de la UI/UX al estilo Frutiger Aero / Aqua** de las 12 pantallas de referencia entregadas por el usuario.

---

## 1. Diagnóstico de la situación actual

| Aspecto | Estado previo | Qué falta / qué se resuelve |
|---|---|---|
| **Instalación** | `Instalar-Windows.bat` abre una ventana negra de `cmd`/PowerShell; `instalar-linux.sh` requiere terminal. | Se reemplaza por un **instalador visual clásico tipo asistente** (doble clic, ventana gráfica, elegir carpeta, barra de progreso real, accesos directos con ícono propio, registro en *Aplicaciones instaladas* y **desinstalador visual**). |
| **Aplicación de escritorio** | `prompt2site-ui.exe` llama a `OpenURL` y abre una pestaña común dentro del navegador con barra de URL, marcadores y pestañas del usuario. | Se convierte en una **verdadera aplicación de escritorio**: ventana propia independiente (`--app=` con perfil aislado dedicado, sin barra de direcciones ni pestañas, con título e ícono propio, icono `.ico` embebido en los `.exe` vía recurso Win32 `.syso`, control de instancia única y cierre coordinado de ventana sin apagar sitios publicados). |
| **UI / UX** | Estética plana oscura/clara estilo dashboard técnico (sidebar lateral con 5 pestañas técnicas). | Se aplica **fielmente el estilo Frutiger Aero / Aqua del PDF**: fondo degradado celeste-cielo con halo verde suave, carcasa de ventana translúcida con barra superior azul cristal, 3 pestañas superiores estilo carpeta (*Inicio*, *Mis sitios*, *Ayuda*), botones píldora 3D glossy (azul, verde, rojo, plata), orbes brillantes, flujo ultraclaro en 4 pasos (*Carpeta → Estilo → Revisar → ¡Listo!*), modal centrado *¿Apagar "..."?* y acceso limpio a *Más cosas* (Conexiones, VPS, DNS, Registros, Ajustes) sin perder funciones. |

---

## 2. Historias de Usuario (HU)

### Bloque A — Instalador y Desinstalador Visuales (`IN-1` a `IN-6`)

- **HU IN-1 — Instalador visual en un solo archivo (sin CMD)**
  - *Como* usuario común en Windows/Linux/macOS, *quiero* hacer doble clic en un único archivo instalador (`prompt2site-setup-windows-amd64.exe` en Windows, `prompt2site-setup-linux-amd64` en Linux, `Instalar prompt2site.app` en macOS) y ver un asistente gráfico amigable sin que aparezca ninguna pantalla negra de comandos.
  - *Criterios de aceptación:*
    1. El instalador de Windows compila con `-H=windowsgui` e ícono `.ico` embebido (`.syso`): jamás abre ventana de consola.
    2. Trae embebidos y comprimidos los binarios (`prompt2site`, `prompt2site-ui`, `prompt2site-uninstall` e ícono): no necesita descomprimir un `.zip` antes ni conexión a internet para instalarse.
    3. Abre una ventana compacta independiente (`700 × 540`) con estética Frutiger Aero coherente con la app.

- **HU IN-2 — Asistente guiado de 4 pasos (Bienvenida → Carpeta y opciones → Progreso → Listo)**
  - *Como* usuario, *quiero* elegir la carpeta de instalación (con selector nativo *Examinar...*) y decidir si quiero accesos directos en Escritorio, Menú Inicio o PATH, igual que cualquier programa tradicional.
  - *Criterios de aceptación:*
    1. Paso 1 (*Bienvenida*): explica en lenguaje llano qué instala, versión y que no requiere permisos de administrador ni agrega telemetría.
    2. Paso 2 (*Ubicación y opciones*): carpeta por defecto `%LocalAppData%\prompt2site` (Windows) / `~/.local/share/prompt2site` (Linux) / `~/Applications/prompt2site.app` (macOS), botón nativo *Examinar...*, checkboxes: *Acceso directo en el Escritorio* (on), *Acceso directo en el Menú Inicio / Aplicaciones* (on), *Agregar `prompt2site` a la terminal (PATH)* (off).
    3. Paso 3 (*Instalando*): barra de progreso visual real en vivo con cada paso marcado con tilde verde.
    4. Paso 4 (*¡Listo!*): checkbox *Abrir prompt2site al finalizar* (on) y botón *Finalizar*.

- **HU IN-3 — Actualización limpia sobre instalación previa**
  - *Como* usuario que ya tenía una versión anterior abierta, *quiero* que el instalador cierre suavemente el proceso previo en esa carpeta antes de reemplazar archivos para evitar errores de "archivo en uso".
  - *Criterios de aceptación:*
    1. Si `prompt2site-ui` o `prompt2site` está corriendo desde el directorio destino, el instalador le envía `/shutdown` o lo cierra suavemente y espera antes de escribir los nuevos binarios.
    2. Conserva la configuración y los sitios del usuario intactos.

- **HU IN-4 — Registro en "Aplicaciones instaladas" de Windows e ícono real en accesos directos**
  - *Como* usuario de Windows, *quiero* ver `prompt2site` con su ícono azul brillante en el Escritorio, el Menú Inicio y en *Configuración → Aplicaciones instaladas* (Agregar o quitar programas).
  - *Criterios de aceptación:*
    1. Se instala `prompt2site.ico` y se vincula a los accesos directos `.lnk` (Escritorio y Menú Inicio) y a `DisplayIcon`.
    2. Se registra la clave de usuario (sin UAC/admin) `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\prompt2site` con `DisplayName`, `DisplayVersion`, `Publisher`, `InstallLocation`, `DisplayIcon`, `UninstallString`, `EstimatedSize`, `NoModify=1`, `NoRepair=1`.

- **HU IN-5 — Desinstalador visual (sin CMD)**
  - *Como* usuario, *quiero* poder desinstalar `prompt2site` desde *Aplicaciones instaladas* o desde su carpeta con una ventana visual clara que me garantice que mis carpetas de fotos/archivos no se borran.
  - *Criterios de aceptación:*
    1. `prompt2site-uninstall.exe` compila con `-H=windowsgui` e ícono embebido (cero consola negra).
    2. Muestra un diálogo visual claro con checkbox desmarcado por defecto: *Borrar también configuración y preferencias guardadas*.
    3. Detiene sitios activos y el demonio, desactiva autostart, elimina accesos directos, limpia el registro de Windows y borra los binarios instalados sin tocar jamás las carpetas del usuario.

- **HU IN-6 — Instaladores equivalentes para Linux y macOS**
  - *Como* usuario de Linux o macOS, *quiero* un paquete e instalador visual coherente que cree el lanzador nativo en el menú de aplicaciones (`.desktop` + ícono SVG en Linux; `prompt2site.app` con `Info.plist` en macOS) y su desinstalador visual.
  - *Criterios de aceptación:*
    1. `scripts/build-packages.go` genera los 3 instaladores visuales + archivos comprimidos + `dist/checksums.txt` (SHA-256) en una sola corrida reproducible.
    2. Compilación cruzada 100% verificada desde Go stdlib (`CGO_ENABLED=0`) para `windows/amd64`, `linux/amd64` y `darwin/arm64`.

---

### Bloque B — Aplicación de Escritorio Nativa (`DK-1` a `DK-5`)

- **HU DK-1 — Ventana independiente de escritorio (sin pestañas ni barra de URL)**
  - *Como* usuario, *quiero* que al abrir `prompt2site` se abra una ventana de programa propia y limpia —sin barra de direcciones, sin marcadores ni pestañas de mi navegador personal.
  - *Criterios de aceptación:*
    1. En Windows, detecta Microsoft Edge (`msedge.exe`, preinstalado en Windows 10/11) o Chrome/Brave y lanza una ventana dedicada en modo aplicación (`--app=http://127.0.0.1:<puerto>`, `--user-data-dir=<estado>/window-profile`, `--window-size=1140,760`, `--no-first-run`, `--no-default-browser-check`).
    2. En macOS y Linux detecta Chrome/Edge/Chromium/Brave en modo `--app=` con perfil aislado y `StartupWMClass=prompt2site`.
    3. Si en un entorno mínimo no existe ningún motor Chromium, cae de forma segura al navegador predeterminado del SO sin fallar.

- **HU DK-2 — Identidad nativa de aplicación (ícono `.ico` embebido + manifiesto web + título)**
  - *Como* usuario, *quiero* reconocer `prompt2site` por su ícono celeste brillante en el Explorador, la barra de tareas y Alt+Tab.
  - *Criterios de aceptación:*
    1. Generador puro en Go (`scripts/gen-win-resources.go`) construye `prompt2site.ico` (multi-resolución 16/32/48/256 px con el cuadrado celeste glossy del PDF) y los archivos COFF `.syso` (`rsrc_windows_amd64.syso`) para `prompt2site-ui`, `prompt2site-setup` y `prompt2site-uninstall`.
    2. La app sirve `/manifest.webmanifest` y `/favicon.svg` / `/icon.png` para que la ventana y la barra de tareas muestren siempre el ícono y el título `prompt2site`.

- **HU DK-3 — Ciclo de vida nativo de ventana (cerrar la ventana cierra la UI, no los sitios)**
  - *Como* usuario, *quiero* que cerrar la ventana con la cruz `X` cierre ordenadamente la aplicación de escritorio sin dejar procesos fantasma, pero manteniendo en línea mis sitios publicados.
  - *Criterios de aceptación:*
    1. Cuando la ventana dedicada `--app=` se cierra (o el navegador envía `/api/window/closed` al descargarse), `prompt2site-ui` apaga su servidor HTTP local limpiamente y borra `ui.json`.
    2. El demonio en segundo plano **no** se detiene (cumple AP-9: *"cerrar la ventana no los apaga"*).

- **HU DK-4 — Instancia única real**
  - *Como* usuario, *quiero* que si hago doble clic de nuevo en el ícono de `prompt2site` cuando ya está abierto, se enfoque o reutilice la instancia activa en lugar de abrir varias copias repetidas.
  - *Criterios de aceptación:*
    1. `ui.json` valida `/healthz` en `127.0.0.1` y evita duplicar servidores.

- **HU DK-5 — Diálogos nativos del sistema y arrastrar carpeta amigable**
  - *Como* usuario, *quiero* usar el selector nativo de carpetas de mi sistema operativo y también poder soltar una carpeta en el recuadro punteado sin mensajes técnicos crípticos.
  - *Criterios de aceptación:*
    1. Botón *Buscar carpeta...* / *Elegir otra* abre el diálogo nativo del SO sin mostrar consola.
    2. Soltar una ruta o carpeta en el recuadro punteado guía al usuario de forma amigable sin errores técnicos.

---

### Bloque C — Rediseño UI/UX Exacto Estilo Frutiger Aero / Aqua (`UX-1` a `UX-8`)

- **HU UX-1 — Sistema visual Frutiger Aero / Aqua fiel al PDF**
  - Fondo degradado cielo azul (`#49a3ec → #9ad2fb`) con halo verde menta suave en la base (`#d4f0d8`), ventana blanca redondeada con marco translúcido cristal, barra superior azul brillo Aqua con ícono cuadrado celeste y 3 pestañas superiores tipo carpeta (*Inicio*, *Mis sitios*, *Ayuda*).
  - Botones píldora 3D con brillo especular superior en 4 variantes exactas: **azul** (primario), **verde** (empezar/publicar/abrir), **rojo** (confirmación destructiva *Sí, apagar*) y **plata perlado** (secundario).
  - Orbes 3D glossy (verde, azul, naranja), cajas de información celestes suaves, avisos amarillos cálidos con degradado, alertas rojas suaves de secretos, y barra de estado inferior con *"Solo escucha en 127.0.0.1"*.

- **HU UX-2 — Pantalla de bienvenida `Inicio` (PDF pág. 5)**
  - Título *"¡Hola! ¿Qué querés hacer hoy?"*, 3 tarjetas con orbes glossy (*Publicar una carpeta → Empezar*, *Ver mis sitios → Abrir*, *Necesito ayuda → Ver ayuda*), y cinta inferior **"Así de simple"** con pasos `① ② ③`.

- **HU UX-3 — Paso 1 de 4: `Carpeta` (PDF págs. 1 y 6)**
  - Stepper superior horizontal (`Paso 1 de 4`: `① Carpeta — ② Estilo — ③ Revisar — ④ ¡Listo!`).
  - Recuadro punteado celeste con ícono de carpeta dorada + botón *Buscar carpeta...* / *Elegir otra* (+ entrada de ruta discreta para pegar ruta), tarjeta *"Esto es lo que encontramos"* en lenguaje cotidiano (*"21 canciones, 1 imagen y 1 documento"* + banner amarillo *"Te recomendamos el estilo..."*), tarjeta lateral celeste *"¿Es seguro?"*, y sección *"Preparando tu compu"* con tildes verdes y botón azul *Instalar* si falta `cloudflared`.

- **HU UX-4 — Paso 2 de 4: `Estilo` (PDF págs. 2 y 7)**
  - Grilla destacada con los 6 estilos principales con nombres simples (*Reproductor de música*, *Galería de fotos*, *Documentos*, *Página de presentación*, *Lista de archivos*, *Mi web ya hecha*) + botón expansible *"Ver más estilos (20 en total)"*.
  - Panel derecho *"Así se va a ver"* con vista previa en vivo + botón plata **`Ver en grande`** (abre la vista previa local completa en ventana/modal) + campo *"Título que verá la gente"* y acordeón de *"Retoques opcionales"* (descripción, tema Claro/Oscuro del sitio, y aviso de actualización sin perder cambios si ya existe `site/`).

- **HU UX-5 — Paso 3 de 4: `Revisar` (PDF págs. 3 y 8)**
  - Checklist claro con íconos glossy: archivos listos (`✓`), archivos excluidos por tamaño con explicación (`!`), binarios sin revisar (`!`), y secretos detectados (`✕`) con botón **`Mostrame dónde`** y doble confirmación **`Publicar igual...`**, más checkbox dedicado para bases SQLite (PL-15).
  - Selector visual *"¿Qué tipo de enlace querés?"*: **Enlace temporal** vs **Enlace propio** (expande campos de dominio/puerto/token y guía Cloudflare).
  - Tarjeta lateral *"¿Por qué revisamos?"*, casilla *"Entiendo qué se publica y quiero seguir"*, botón **`Revisar de nuevo`** y botón verde **`Publicar`**.

- **HU UX-6 — Paso 4 de 4: `¡Listo!` (PDF pág. 9)**
  - Caja con borde verde glossy: `✓ https://...`, **`Copiar enlace`** (plata) y **`Abrir`** (verde).
  - Botones de compartir: **`WhatsApp`** y **`Correo`** (solo se abren cuando el usuario hace clic).
  - Aviso amarillo de enlace temporal con enlace **`Cómo se hace`** (abre guía de enlace propio), tarjeta lateral **"Probalo ahora"** y botones **`Ir a Mis sitios`** y **`Publicar otra carpeta`**.

- **HU UX-7 — Pestaña `Mis sitios` y modal de apagado (PDF págs. 4, 10 y 11)**
  - Lista de tarjetas limpias con punto verde/gris, nombre, subtítulo amigable (*Enlace temporal · En línea*, *Enlace propio · En línea*, *Servidor propio · Apagado*), dirección y botones plata **`Abrir`**, **`Copiar`**, **`Actualizar`** y **`Apagar`**.
  - Al pulsar **`Apagar`**, abre el modal exacto de la pág. 11: *¿Apagar "nombre"?* / *"Dejará de verse para todos hasta que lo vuelvas a publicar. **Tus archivos no se borran.**"* con **`No, cancelar`** y botón rojo glossy **`Sí, apagar`**.
  - Tarjetas inferiores (pág. 4): **Arranque automático** (apagado/prendido con explicación clara) y **Más cosas** (*Conexiones · Servidores (VPS) · Dominio y DNS · Registros · Actualizaciones*) que abren sus paneles completos sin recargar la vista principal.

- **HU UX-8 — Pestaña `Ayuda` (PDF pág. 12)**
  - 4 tarjetas de preguntas frecuentes en lenguaje llano (*¿Qué es un enlace temporal?*, *¿Qué es un enlace propio?*, *¿Qué es un servidor?*, *¿Por qué me avisan de las contraseñas?*), tarjeta lateral celeste *"¿Te trabaste?"* y botón azul **`Volver al inicio`**.

---

## 3. Arquitectura e Hitos de Ejecución

| Fase | Entregables principales | Verificación |
|---|---|---|
| **Fase 1** | Generador puro en Go de ícono glossy `prompt2site.ico` + recursos Win32 `.syso` (`scripts/gen-win-resources.go`) y ventana nativa dedicada de escritorio (`ui/app/window.go`, `ui/app/window_windows.go`, `window_darwin.go`, `window_linux.go`, `/manifest.webmanifest`, `/favicon.svg`, `/api/window/closed`). | `go test ./...` en `ui/`, compilación 3 SO, ventana `--app=` verificada sin barra de URL. |
| **Fase 2** | Rediseño completo de `ui/app/frontend/` (`index.html`, `style.css`, `app.js`, `i18n/es.json`) replicando las 12 pantallas Frutiger Aero / Aqua + panel *Más cosas* (VPS/DNS/Conexiones/Registros/Ajustes). | `node --check`, pruebas de `ui/app`, inspección visual en vivo pantalla por pantalla comparada con el PDF. |
| **Fase 3** | Instalador visual (`ui/cmd/prompt2site-setup`) y desinstalador visual (`ui/cmd/prompt2site-uninstall`) en Go stdlib con `-H=windowsgui`, `.syso`, payload embebido comprimido, registro `HKCU\...\Uninstall\prompt2site`, accesos directos con `.ico` y soporte 3 SO en `scripts/build-packages.go`. | Prueba E2E aislada del instalador y desinstalador + pruebas unitarias de instalación/registro/limpieza. |
| **Fase 4** | Compilación de todos los paquetes en `dist/` (`prompt2site-setup-windows-amd64.exe`, `prompt2site-setup-linux-amd64`, `prompt2site-setup-macos-arm64.tar.gz`, zips portables + `checksums.txt`), `gofmt`, `go vet`, `go test -count=1 ./...` y cierre en `docs/PROGRESS.md`. | Todo en verde sin errores ni procesos colgados. |
