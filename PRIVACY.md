# Política de privacidad (Privacy Policy)

`prompt2site` está diseñado bajo el principio de privacidad por defecto: **cero telemetría y ningún servidor central del proyecto**.

## Qué hace en tu equipo

- Todo el procesamiento (inspección de carpetas, generación de plantillas, escáner de secretos y servidor web) se ejecuta localmente en tu equipo.
- El servidor local escucha exclusivamente en `127.0.0.1` (loopback).
- Los archivos de estado, copias de respaldo y logs se guardan únicamente en tu carpeta local de estado (`~/.prompt2site` en Linux/macOS o `%APPDATA%\prompt2site` en Windows).
- No se recopilan métricas de uso, analíticas, identificadores de dispositivo ni reportes automáticos de errores.

## Conexiones de red iniciadas por el usuario

`prompt2site` no realiza llamadas de red en segundo plano sin tu acción explícita. Las conexiones externas ocurren solo cuando vos lo solicitás:

1. **Publicar un sitio con túnel (`quick`, `named` o `ssh`):** el tráfico HTTP del sitio publicado pasa por el proveedor de túnel que elegiste (Cloudflare o `localhost.run`), sujeto a la política de privacidad de ese proveedor.
2. **Descargar `cloudflared` (`doctor --fix`):** consulta el API público de releases de GitHub de Cloudflare y descarga el binario oficial verificando su checksum SHA-256.
3. **Despliegue en VPS propio o consultas DNS (cuando se usen):** se conecta únicamente al servidor o resolver que configuraste.

## Datos sensibles y credenciales

- Las releases excluyen automáticamente `.git`, `node_modules`, `.env*`, `.prompt2site*`, archivos ocultos y symlinks.
- El escáner de secretos bloquea la publicación por defecto y oculta los valores detectados en todas las salidas.
- Los tokens del demonio y de túneles `named` nunca se imprimen ni se guardan en los logs.
