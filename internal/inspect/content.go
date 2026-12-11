package inspect

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
)

// Content representa el contrato de site/content.json compartido por todos los templates.
type Content struct {
	Version     int           `json:"version"`
	Template    string        `json:"template"`
	Title       string        `json:"title"`
	Description string        `json:"description,omitempty"`
	Theme       string        `json:"theme,omitempty"`
	Items       []ContentItem `json:"items"`
}

// ContentItem representa un elemento dentro de content.json.
type ContentItem struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Entry       string         `json:"entry,omitempty"`
	Thumb       string         `json:"thumb,omitempty"`
	Type        string         `json:"type,omitempty"`
	Extra       map[string]any `json:"extra,omitempty"`
}

var validItemTypes = map[string]bool{
	"wasm":     true,
	"image":    true,
	"pdf":      true,
	"comic":    true,
	"doc":      true,
	"audio":    true,
	"video":    true,
	"markdown": true,
	"data":     true,
	"other":    true,
}

var validThemes = map[string]bool{
	"":      true,
	"auto":  true,
	"dark":  true,
	"light": true,
}

// LoadContent lee y valida estrictamente un archivo content.json.
// Rechaza campos desconocidos mediante json.Decoder.DisallowUnknownFields().
func LoadContent(path string) (*Content, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseContent(data)
}

// ParseContent decodifica y valida estrictamente un JSON de Content.
func ParseContent(data []byte) (*Content, error) {
	var c Content
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("content.json inválido: %w", err)
	}
	if err := ValidateContent(&c); err != nil {
		return nil, err
	}
	return &c, nil
}

// ValidateContent verifica los campos obligatorios y valores permitidos de Content.
func ValidateContent(c *Content) error {
	if c == nil {
		return fmt.Errorf("content.json: contenido nulo")
	}
	if c.Version != 1 {
		return fmt.Errorf("content.json: version no soportada %d (solo se admite 1)", c.Version)
	}
	if c.Template == "" {
		return fmt.Errorf("content.json: el campo 'template' es obligatorio")
	}
	if c.Title == "" {
		return fmt.Errorf("content.json: el campo 'title' es obligatorio")
	}
	if !validThemes[c.Theme] {
		return fmt.Errorf("content.json: tema inválido %q (use 'dark', 'light' o 'auto')", c.Theme)
	}
	if c.Items == nil {
		return fmt.Errorf("content.json: el campo 'items' es obligatorio")
	}
	seenIDs := make(map[string]bool, len(c.Items))
	for i, it := range c.Items {
		if it.ID == "" {
			return fmt.Errorf("content.json: items[%d].id es obligatorio", i)
		}
		if seenIDs[it.ID] {
			return fmt.Errorf("content.json: id duplicado %q en items[%d]", it.ID, i)
		}
		seenIDs[it.ID] = true
		if it.Name == "" {
			return fmt.Errorf("content.json: items[%d].name es obligatorio", i)
		}
		if it.Type != "" && !validItemTypes[it.Type] {
			return fmt.Errorf("content.json: items[%d].type inválido %q", i, it.Type)
		}
	}
	return nil
}
