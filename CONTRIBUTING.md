# Contribuir a prompt2site

¡Gracias por tu interés en mejorar `prompt2site`!

## Reglas del proyecto

Antes de enviar un Pull Request, revisá que tu cambio respete estas reglas:

1. **Solo biblioteca estándar de Go en el motor (`go.mod` raíz):** no agregues dependencias externas al módulo del motor.
2. **Separación estricta entre motor e interfaz:** todo código de interfaz vive en `ui/` (`ui/go.mod`) y nunca importa paquetes de `internal/`.
3. **Solo `127.0.0.1`:** ningún servidor local puede escuchar en `0.0.0.0`.
4. **Confirmación explícita:** nada se publica ni se ejecuta en remoto sin mostrar un resumen y recibir confirmación; revisar nunca modifica lo publicado.
5. **Sin IA obligatoria ni telemetría:** ninguna función principal puede requerir IA ni enviar datos de uso.
6. **Secretos protegidos:** nunca pases secretos por argumentos de CLI ni los imprimas en salidas o logs.

## Cómo verificar tus cambios

```bash
gofmt -l .
go vet ./...
go test -count=1 ./...

cd ui
go vet ./...
go test -count=1 ./...
```

## Convenciones

- Textos orientados al usuario en español (y externalizados en `ui/app/frontend/i18n/` para la app).
- Código, paquetes e identificadores en inglés.
- Si agregás una nueva plantilla, registrala en `internal/inspect/` (usando `RegisterTemplate`) y asegurate de que pase `scaffold.Validate` y el escáner de secretos sin falsos positivos.
- Respetá la licencia Apache-2.0 (`LICENSE` y `NOTICE`) y nuestro [Código de Conducta](CODE_OF_CONDUCT.md).
