# Configuración de Cloudflare Named Tunnel (URL estable)

El modo `named` es el modo recomendado para sitios estables y permanentes.
A diferencia de `quick` (que genera una URL temporal `*.trycloudflare.com` pensada solo para pruebas), `named` conecta tu máquina a la red de Cloudflare usando un túnel administrado en la nube con tu propio dominio o subdominio.

---

## Requisitos previos

1. Una **cuenta gratuita en Cloudflare** (https://dash.cloudflare.com/sign-up).
2. Un **dominio activo** configurado en Cloudflare (la zona DNS debe apuntar a los nameservers de Cloudflare).
3. `cloudflared` instalado en tu sistema o descargado mediante `prompt2site doctor --fix`.

---

## Paso a paso

### Paso 1: Crear el túnel en el panel de Cloudflare Zero Trust

1. Ingresá a [Cloudflare Zero Trust](https://one.dash.cloudflare.com/).
2. En el menú lateral izquierdo, andá a **Networks** > **Tunnels**.
3. Hacé clic en **Add a tunnel**.
4. Elegí **Cloudflare** (Connector type) y hacé clic en **Next**.
5. Asignale un nombre al túnel (por ejemplo, `mi-pc` o `juegos`) y hacé clic en **Save tunnel**.

---

### Paso 2: Obtener el token del túnel

1. En la pantalla siguiente (**Install and run a connector**), seleccioná tu sistema operativo (Windows, macOS o Linux).
2. Vas a ver un comando de ejemplo que incluye un parámetro `--token <TOKEN_LARGO>`.
3. Copiá únicamente el valor del token (es una cadena alfanumérica larga en base64).
4. **Importante:** Guardá este token en un archivo privado (por ejemplo `~/.cf-tunnel.token` con permisos `0600`) en lugar de pegarlo como argumento en la terminal para evitar que quede en el historial de comandos. `prompt2site` guarda el token en el **llavero del sistema operativo** (Credential Manager en Windows, Keychain en macOS, `secret-tool`/libsecret en Linux; o archivo `0600` únicamente con consentimiento explícito si no hay llavero), **nunca** lo deja en `state.json`, ni lo muestra en pantalla, logs ni argumentos de `cloudflared` (utiliza `--token-file`).

---

### Paso 3: Configurar la ruta pública (Public Hostname)

1. En la pestaña **Public Hostnames** del mismo túnel en el panel:
2. Hacé clic en **Add a public hostname**.
3. Completá los campos:
   - **Subdomain:** El subdominio que quieras (ej: `app` o dejalo vacío para la raíz).
   - **Domain:** Seleccioná tu dominio (ej: `tudominio.com`).
   - **Path:** Dejalo vacío.
   - **Service Type:** Seleccioná `HTTP`.
   - **URL:** Escribí `127.0.0.1:PUERTO` (donde `PUERTO` es el puerto fijo que vas a elegir para el sitio, por ejemplo `8080`).
4. Hacé clic en **Save hostname**.

> **Nota:** El modo `named` requiere un puerto fijo obligatorio (`--port`) porque Cloudflare necesita saber de antemano a qué puerto local dirigir el tráfico entrante.

---

### Paso 4: Publicar el sitio con `prompt2site`

Entregá el token mediante un archivo (`--token-file`) o por entrada estándar (`--token-stdin`) para que nunca quede registrado en el historial de tu terminal:

**Opción A — desde archivo (`--token-file`):**

```bash
prompt2site publish ./mi-proyecto \
  --mode named \
  --port 8080 \
  --public-url https://app.tudominio.com \
  --token-file ~/.cf-tunnel.token \
  --yes
```

**Opción B — desde entrada estándar (`--token-stdin`):**

```bash
cat ~/.cf-tunnel.token | prompt2site publish ./mi-proyecto \
  --mode named \
  --port 8080 \
  --public-url https://app.tudominio.com \
  --token-stdin \
  --yes
```

`prompt2site`:
1. Validará y escaneará los archivos en `./mi-proyecto/site/`.
2. Creará la release congelada en disco.
3. Guardará el token en el llavero del sistema operativo (`internal/secrets`) y guardará solo la referencia en `state.json` (migrando y borrando automáticamente cualquier token heredado en texto plano).
4. Levantará el servidor en `127.0.0.1:8080`.
5. Ejecutará `cloudflared tunnel run --token-file <archivo_temporal>` (limpiando el archivo de inmediato tras iniciar).
6. El supervisor monitoreará la salud local y remota, reiniciando o cayendo al respaldo si el túnel falla.

---

## Verificación

Podés consultar el estado y la URL activa en cualquier momento con:

```bash
prompt2site status
```

O ver los registros de eventos con:

```bash
prompt2site logs mi-proyecto
```

