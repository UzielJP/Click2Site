package server

import (
	"mime"
	"path/filepath"
	"strings"
)

// extraMIME corrige y completa la tabla de tipos MIME de Go. Lo crítico es
// .wasm: Go la devuelve como application/octet-stream y los navegadores
// rechazan módulos WASM sin application/wasm.
var extraMIME = map[string]string{
	".wasm":        "application/wasm",
	".js":          "text/javascript; charset=utf-8",
	".mjs":         "text/javascript; charset=utf-8",
	".map":         "application/json",
	".avif":        "image/avif",
	".webmanifest": "application/manifest+json",
	".md":          "text/markdown; charset=utf-8",
	".woff2":       "font/woff2",
	".apk":         "application/vnd.android.package-archive",
	".zip":         "application/zip",
	".epub":        "application/epub+zip",
	".cbz":         "application/vnd.comicbook+zip",
}

// contentTypeFor devuelve el Content-Type para un nombre de archivo.
func contentTypeFor(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if ct, ok := extraMIME[ext]; ok {
		return ct
	}
	if ct := mime.TypeByExtension(ext); ct != "" {
		return ct
	}
	return "application/octet-stream"
}
