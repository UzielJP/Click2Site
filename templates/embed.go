// Package templates contiene los archivos estáticos de los templates embebidos
// en el binario de prompt2site.
package templates

import "embed"

// FS expone el árbol completo de templates (_shared y cada template).
//
//go:embed all:_shared all:static all:file-gallery all:photo-wall all:landing all:docs all:wasm-games all:audio-player all:data-explorer all:slides all:changelog all:kanban all:link-hub all:notebook-viewer all:code-viewer all:before-after all:api-docs all:3d-viewer all:sqlite-studio all:retro-emulator all:app-bundle
var FS embed.FS
