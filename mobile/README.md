# Click2Site Móvil — Prototipo Android (H6) e iPhone (H8-03)

Esta carpeta implementa la capa móvil sobre **Capacitor**, compartiendo exactamente los mismos módulos de visores (`ui/app/frontend/viewers.js`) mediante la interfaz `FileAdapter` (`www/mobile-adapter.js`).

## Dónde entra en la hoja de ruta
- **H6 — Android:** después de consolidar el explorador en PC, visores y compartir (`H1–H4/H5`). Arranca por el prototipo `H6-01` probado en un teléfono físico real para validar velocidad con carpetas grandes antes de comprometer la arquitectura definitiva.
- **H8 (`H8-03`) — iPhone:** en iOS el sistema no permite reemplazar el explorador global; la app trabaja sobre las carpetas/documentos a los que el usuario da acceso vía *Archivos* (`Files` / Document Picker).

## Qué está listo en este repo (sin descargar paquetes todavía)
- `package.json` y `capacitor.config.json` con versiones fijas de `@capacitor/*`.
- `scripts/sync-shared-web.js`: sincroniza `viewers.js` e `icons.js` desde `ui/app/frontend/` a `mobile/www/shared/`.
- `www/mobile-adapter.js`: adaptador `FileAdapter` con permisos explicados (`H6-02`), botón atrás físico de Android (`H6-05`), hooks para "Abrir con" / "Compartir" (`H6-03`/`H6-04`) y controles de notificación `MediaSession` (`H9-03`).
- `android/AndroidManifest.intents.xml`: filtros `ACTION_VIEW` y `ACTION_SEND` listos para integrar.
- `ios/Info.plist.additions.xml`: claves `UIFileSharingEnabled`, `LSSupportsOpeningDocumentsInPlace` y `UIBackgroundModes` (`audio`).

## Cómo compilar cuando quieras probar en dispositivos reales (no ejecutado aquí)
1. **Sincronizar módulos compartidos:**
   ```bash
   cd mobile
   node scripts/sync-shared-web.js
   ```
2. **Android (requiere Node + Android Studio / SDK + teléfono físico para H6-01):**
   ```bash
   npm install
   npx cap add android
   # Fusionar mobile/android/AndroidManifest.intents.xml en android/app/src/main/AndroidManifest.xml
   npx cap sync android
   npx cap open android
   ```
3. **iPhone (requiere macOS + Xcode + iPhone físico para H8-03):**
   ```bash
   npx cap add ios
   # Fusionar mobile/ios/Info.plist.additions.xml en ios/App/App/Info.plist
   npx cap sync ios
   npx cap open ios
   ```
