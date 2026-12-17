# Etapa 1 — Plan de Arquitectura: Explorador Universal y Módulos de Visores

Documento de diseño para la transición de **Click2Site** hacia el explorador universal de archivos con visores precargados, compartir colaborativo y publicación web integrada (siguiendo `plan-de-accion-fischglas.md` y `guiaDelProyecto.txt`).

## 1. Arquitectura en tres piezas

```
┌─────────────────────────────────────────────────────────────────────────┐
│ 1. Interfaz y Módulos Web (visores/editores)                            │
│    Contrato único: abrir(contenedor, archivo, contexto) -> {irA, cerrar}│
│    Reutilizable en: Explorador local · Carpeta compartida · Sitio web   │
└───────────────────────────────────┬─────────────────────────────────────┘
                                    │ FileAdapter (list/stat/read/search/save/trash)
                 ┌──────────────────┴──────────────────┐
                 ▼                                     ▼
┌────────────────────────────────────┐  ┌─────────────────────────────────┐
│ 2A. Capa de archivos PC (Motor Go) │  │ 2B. Capa móvil (Capacitor)      │
│ internal/explorer (stdlib puro)    │  │ mobile/src/file-adapter.js      │
│ API local solo 127.0.0.1 + token   │  │ Android (SAF/Filesystem) · iOS  │
└────────────────┬───────────────────┘  └─────────────────────────────────┘
                 ▼
┌─────────────────────────────────────────────────────────────────────────┐
│ 3. Motor (internal/daemon, internal/share, internal/server, release)    │
│    Sesiones, permisos, puertos separados dueño/invitado, historial,     │
│    túneles, escáner de secretos y publicación estática (20 plantillas)  │
└─────────────────────────────────────────────────────────────────────────┘
```

### Pieza 1 — Contrato único de módulos de visores (`ui/app/frontend/viewers.js`)

Cada formato se registra por extensión en un registro único con el contrato de la Guía:

```js
export default {
  id: 'imagen',
  nombre: 'Imagen',
  extensiones: ['.png', '.jpg', '.jpeg', '.webp', '.gif', '.bmp', '.ico'],
  puedeEditar: true,
  async abrir(contenedor, archivo, contexto) {
    // archivo: { name, relPath, size, mime, ext, modTime, url, readText(), readBlob(), readArrayBuffer() }
    // contexto: { adapter, puedeGuardar, guardar(blobOBuffer, opts), informarPosicion(p), notificar(msg) }
    return { irA(posicion) {}, cerrar() {} };
  }
};
```

- Todo contenido proveniente de archivos del usuario se inserta como texto (`textContent`) o dentro de `<iframe sandbox="">` aislado (HTML/SVG) para impedir XSS y acceso a la sesión o al motor.
- `informarPosicion(p)` e `irA(p)` desacoplan la sincronización "seguir al presentador" (`H3`) de cada visor individual.

### Pieza 2 — Capa de archivos en PC (`internal/explorer`)

- Implementada 100 % en **Go stdlib** sin dependencias externas.
- **Cárcel de rutas (`H1-07`):** toda ruta relativa pasa por normalización estricta, rechazo de NUL / `..` / rutas absolutas y verificación con `filepath.EvalSymlinks` + `filepath.Rel` contra la raíz elegida.
- **Cero contaminación de la carpeta abierta (`FG-101` / `H1-01`):** al abrir, listar o buscar no se crea ningún archivo ni dotfile dentro de la carpeta del usuario. Papelera e historial viven fuera, en el directorio de estado (`<stateDir>/explorer-meta/<hash>/`).
- **Guardado seguro (Guía G):** verificación de raíz → control de versión/conflicto → copia del original al historial → escritura en archivo temporal → re-lectura y validación → reemplazo atómico.
- **Separación de módulos (`BA-3`):** `ui/` continúa sin importar `internal/`; la app de escritorio consume el motor a través de `ui/bridge` contra el demonio local en `127.0.0.1` autenticado por token.

### Pieza 3 — Motor compartido (`internal/share` + `internal/daemon`)

- Puerto del dueño (`ui/app` + API demonio) estrictamente separado del puerto de invitados (`internal/share`, también en `127.0.0.1`).
- Jamás se asume rol de dueño por llegar desde `127.0.0.1`.
- Links de **Ver** y **Editar** separados con claves de 32 bytes (`crypto/rand`, persistiendo solo SHA-256), entrega por `#fragment` → `POST` → cookie `HttpOnly` + `SameSite`, long polling compatible con Cloudflare Quick Tunnels (cero SSE).

---

## 2. Historias FG-101 a FG-104 (y H1-01..H1-07 / H2-01..H2-08) y estrategia de pruebas

| ID | Historia | Criterio de aceptación | Verificación / Test |
|---|---|---|---|
| **FG-101** (`H1-01`) | Abrir una carpeta y navegarla | Muestra carpetas y archivos sin modificar ninguno ni crear dotfiles dentro | `TestExplorerListDoesNotModifyFolder` (verifica árbol y mtimes intactos) |
| **FG-102** (`H2-01`, `H2-03`) | Ver imagen o PDF al tocarlo | Abre dentro de la app y sin internet (sin CDN, sirviendo desde `127.0.0.1`) | `TestExplorerReadAndViewerClassification` + prueba HTTP `Range`/`Content-Type` en `ui/app` |
| **FG-103** (`H1-03`) | Buscar por nombre o extensión | Encuentra archivos en subcarpetas y soporta orden por nombre, fecha, tamaño y tipo | `TestExplorerSearchAndSort` (subcarpetas anidadas + filtro por extensión + 4 criterios de orden) |
| **FG-104** (`H2-08`) | Formato no visible | Muestra sus metadatos reales (nombre, tamaño, tipo, fecha) y un aviso claro, sin fallar | `TestExplorerUnknownFormatMetadata` (archivo `.bin`/`.xyz` devuelve `viewable:false` + metadatos exactos) |
| **H1-04 / H1-05** | Copiar, mover, renombrar y papelera | Avisa conflicto antes de pisar; borrar envía a papelera recuperable | `TestExplorerCopyMoveRenameConflicts` y `TestExplorerTrashAndRestore` |
| **H1-06** | Carpetas grandes sin cuelgues | Paginación estable con 10.000 archivos | `TestExplorerLargeFolder10000Files` |
| **H1-07** | Sin escape de carpeta raíz | Rutas con `..` y symlinks externos rechazados en todas las operaciones | `TestExplorerPathTraversalAndSymlinkEscape` |
| **H2-04 / H2-06 / H2-07** | Edición con historial, ZIP seguro y HTML/SVG aislado | Backup antes de guardar, bloqueo Zip Slip y límites en ZIP, sandbox en HTML/SVG | `TestExplorerAtomicSaveAndHistory`, `TestExplorerZipSafeAndZipSlipBlocked` |
