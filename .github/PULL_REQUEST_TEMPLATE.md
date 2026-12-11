## Resumen
Describí qué cambia este Pull Request y qué historia o problema resuelve.

## Lista de verificación
- [ ] `gofmt -l .` vacío.
- [ ] `go vet ./...` y `go test -count=1 ./...` en verde en raíz y en `ui/`.
- [ ] Sin nuevas dependencias externas en `go.mod` raíz y sin imports de `internal/` desde `ui/`.
- [ ] Sin secretos en argumentos, logs ni salidas.
- [ ] Documentación (`README`, `docs/PROGRESS.md`, `docs/DECISIONS.md`) actualizada si corresponde.
