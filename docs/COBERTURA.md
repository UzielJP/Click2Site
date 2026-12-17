# Cobertura de Tests y Resultados de Fuzzing — Paso 1

Medición real tomada con `go test -cover -count=1 ./internal/...` y `(cd ui && go test -cover -count=1 ./...)` en Windows (`go1.27.3`), más fuzzing nativo de Go (`-fuzztime=60s` por parser).

## 1. Cobertura por paquete (`internal/` y `ui/`)

| Paquete | Línea base (Paso 0) | Después de Paso 1 | Meta 70 % | Nota técnica |
|---|---:|---:|---|---|
| `internal/autostart` | 0.0 % | **85.0 %** | ✅ | Mock de `reg` en Windows sin tocar `HKCU` real |
| `internal/cli` | 46.9 % | **49.4 %** | 🟡 | 12 subcomandos `explore` + contrato JSON y códigos `0/1/2` cubiertos; el resto son flujos interactivos/texto de subcomandos heredados |
| `internal/cloudflare` | 71.4 % | **71.4 %** | ✅ | — |
| `internal/daemon` | 39.9 % | **53.9 %** | 🟡 | +14.0 pp; cubiertos los 56 endpoints sin token, bloqueo `Origin`/`Host` y flujo completo explorer/share; el resto son rutas OS/túneles/proveedores |
| `internal/dns` | 84.2 % | **84.2 %** | ✅ | — |
| `internal/doctor` | 60.0 % | **71.4 %** | ✅ | — |
| `internal/explorer` | 69.1 % | **70.9 %** | ✅ | + rutas hostiles, `DiffTexts`, PNG strip-meta y 6 fuzzers |
| `internal/inspect` | 71.0 % | **71.0 %** | ✅ | — |
| `internal/mcp` | 48.8 % | **48.8 %** | 🟡 | Pendiente de decisión en rama `chore/remove-mcp` |
| `internal/packs` | 74.2 % | **74.2 %** | ✅ | — |
| `internal/provider` | 71.4 % | **71.4 %** | ✅ | — |
| `internal/release` | 60.4 % | **72.9 %** | ✅ | + `ListReleases`, `ActivateExisting`, `StagePreview`, `ScanFilePath` |
| `internal/scaffold` | 68.7 % | **70.8 %** | ✅ | + `HasChanges`, `DetectUnsyncedSourceFiles` |
| `internal/secrets` | 46.4 % | **51.5 %** | 🟡 | ~25 % son llamadas directas a `advapi32.dll` (CredMan Windows) que no se mutan en tests |
| `internal/server` | 85.0 % | **85.0 %** | ✅ | — |
| `internal/share` | 74.0 % | **74.4 %** | ✅ | + `FuzzEncodeQR` |
| `internal/state` | 68.9 % | **72.7 %** | ✅ | + BOM UTF-8, JSON corrupto, `Upsert` |
| `internal/supervisor` | 87.8 % | **87.8 %** | ✅ | — |
| `internal/templates` | 38.6 % | **86.4 %** | ✅ | + `overlayFS`, `dirFile`, nombres inválidos |
| `internal/tunnel` | 65.7 % | **74.2 %** | ✅ | + modos y `extractCloudflaredTgz` |
| `internal/vps` | 74.7 % | **74.7 %** | ✅ | — |
| `ui/app` | — | **33.7 %** | *(UI)* | + bloqueo `Origin`/`Host` en proxy y tests COM Windows |
| `ui/bridge` | — | **11.3 %** | *(UI)* | Aislamiento `BA-3` + loopback con token |
| `ui/installer` | — | **36.2 %** | *(UI)* | Extracción anti-traversal y wizard HTTP |

**Resumen `internal/`:** **17 de 21 paquetes** superan el 70 % de cobertura de sentencias (subimos 6 paquetes que estaban por debajo: `autostart`, `doctor`, `explorer`, `release`, `scaffold`, `state`, `templates`, `tunnel` — 8 paquetes llevados por encima de 70 %).

## 2. Fuzz Tests Nativos de Go (`-fuzztime=60s` por parser)

| Fuzzer | Archivo | Duración | Ejecuciones | Nuevos casos interesantes | Panics / Corrupción |
|---|---|---:|---:|---:|---|
| `FuzzPDFParser` | `internal/explorer/fuzz_test.go` | 60 s | 755.108 | 75 | **0 (PASS)** |
| `FuzzOOXMLParsers` | `internal/explorer/fuzz_test.go` | 60 s | 26.886 | 46 | **0 (PASS)** |
| `FuzzZipArchiveParser` | `internal/explorer/fuzz_test.go` | 60 s | 43.393 | 5 | **0 (PASS)** |
| `FuzzAPKBinaryManifestAXML` | `internal/explorer/fuzz_test.go` | 60 s | 2.525.028 | 82 | **0 (PASS)** |
| `FuzzAudioID3Parser` | `internal/explorer/fuzz_test.go` | 60 s | 2.125.337 | 136 | **0 (PASS)** |
| `FuzzEPUBAndCBZParsers` | `internal/explorer/fuzz_test.go` | 60 s | 1.313.010 | 101 | **0 (PASS)** |
| `FuzzEncodeQR` | `internal/share/fuzz_test.go` | 60 s | 6.819 | 7 | **0 (PASS)** |
| **Total** | **7 parsers** | **7 × 60 s** | **6.795.581** | **452** | **0 (PASS)** |
