package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// SiteConfig es el contenido de .prompt2site.json. Todos los campos son
// opcionales; las claves desconocidas se rechazan (PLAN.md, sección 6).
type SiteConfig struct {
	Version   int               `json:"version"`
	SPA       bool              `json:"spa"`
	CleanURLs bool              `json:"cleanUrls"`
	Headers   map[string]string `json:"headers"`
}

// forbiddenHeaders son cabeceras que el usuario no puede fijar desde
// .prompt2site.json (hop-by-hop o gestionadas por el servidor).
var forbiddenHeaders = map[string]bool{
	"content-length":    true,
	"transfer-encoding": true,
	"connection":        true,
	"host":              true,
}

// LoadSiteConfig lee y valida de forma estricta un .prompt2site.json.
func LoadSiteConfig(path string) (SiteConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return SiteConfig{}, err
	}
	return ParseSiteConfig(data)
}

// ParseSiteConfig valida de forma estricta el contenido JSON de .prompt2site.json.
func ParseSiteConfig(data []byte) (SiteConfig, error) {
	var cfg SiteConfig
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return cfg, fmt.Errorf(".prompt2site.json inválido: %w", err)
	}
	if cfg.Version != 0 && cfg.Version != 1 {
		return cfg, fmt.Errorf(".prompt2site.json: versión no soportada %d (solo se admite 1)", cfg.Version)
	}
	for name, value := range cfg.Headers {
		if !validHeaderName(name) {
			return cfg, fmt.Errorf(".prompt2site.json: nombre de cabecera no válido %q", name)
		}
		if forbiddenHeaders[strings.ToLower(name)] {
			return cfg, fmt.Errorf(".prompt2site.json: la cabecera %q no puede fijarse desde la configuración", name)
		}
		if strings.ContainsAny(value, "\r\n") {
			return cfg, fmt.Errorf(".prompt2site.json: la cabecera %q contiene un salto de línea", name)
		}
	}
	return cfg, nil
}

// validHeaderName aplica la regla "token" de RFC 7230 a los nombres de
// cabecera.
func validHeaderName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		if !isTokenChar(name[i]) {
			return false
		}
	}
	return true
}

func isTokenChar(c byte) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	}
	switch c {
	case '!', '#', '$', '%', '&', '\'', '*', '+', '-', '.', '^', '_', '`', '|', '~':
		return true
	}
	return false
}
