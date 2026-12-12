# AGENTS.md

Instrucciones para agentes que trabajen en este repositorio.

## Reglas del proyecto

- Go, con stdlib únicamente (sin dependencias externas en la v1).
- Todo servidor escucha solo en `127.0.0.1`. Nunca en `0.0.0.0`.
- Sin telemetría. Sin tokens de suscripción de proveedores de IA.
- Nada se publica a internet sin aprobación explícita del usuario.
- No inventar flags, URLs ni comandos: verificar con `--help` y la
  documentación oficial antes de usarlos.

## Calidad

- Un hito cierra con `go vet ./...` limpio, `gofmt -l .` vacío y
  `go test ./...` en verde.
- Actualizar `docs/PROGRESS.md` al cerrar cada hito.
- Decisiones en `docs/DECISIONS.md`; bloqueos en `docs/BLOCKERS.md`.

## Estructura

- `internal/` con un paquete por responsabilidad (ver PLAN.md, sección 5).
- Las skills viven en `skills/click2site-publish/SKILL.md` y `skills/click2site-make-page/SKILL.md`.
- La carpeta `prompts/` es material de trabajo del usuario: ignorarla.

## Seguridad

- La release excluye `node_modules`, `.git`, `.env*`, `.click2site*`, `.prompt2site*`,
  dotfiles, symlinks y archivos sobre el límite de tamaño.
- El escáner de secretos bloquea la publicación salvo bandera explícita.
- El token del demonio y los tokens de `named` se guardan con permisos
  restrictivos (0600) y nunca se loguean.
