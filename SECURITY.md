# Política de seguridad (Security Policy)

## Modelo de seguridad de `prompt2site`

- **Solo loopback:** tanto el servidor estático por sitio como la API local del demonio escuchan exclusivamente en `127.0.0.1` (nunca en `0.0.0.0`).
- **Autenticación local:** la API del demonio exige un token aleatorio por sesión almacenado en `daemon.json` con permisos restrictivos (`0600`).
- **Confirmación explícita:** revisar una publicación (`publish` sin `--yes` o `publish_site` con `confirm: false`) prepara la release en un área aparte (`pending/`) y nunca modifica lo publicado.
- **Exclusiones y escáner:** se excluyen `.git`, `node_modules`, `.env*`, `.prompt2site*`, dotfiles y symlinks; el escáner de secretos bloquea la publicación por defecto y redacta los valores como `[OCULTO]`.
- **Protección de credenciales:** los tokens de túneles `named` se reciben por `--token-file` o `--token-stdin` y se pasan a `cloudflared` mediante archivo temporal `0600` (`--token-file`), nunca como argumento ni en logs.

## Cómo reportar una vulnerabilidad

Si encontrás una vulnerabilidad de seguridad en `prompt2site`:

1. **No abras un issue público** con detalles explotables.
2. Reportala de forma privada mediante **GitHub Security Advisories** en el repositorio oficial (`https://github.com/UzielJP/prompt2site/security/advisories/new`).
3. Incluí pasos claros para reproducirla, versión afectada, sistema operativo y el impacto estimado.

Revisaremos el reporte a la mayor brevedad posible (teniendo en cuenta que se trata de un proyecto open source mantenido sin garantía ni SLA comercial).
