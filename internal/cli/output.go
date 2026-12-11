package cli

import (
	"encoding/json"
	"fmt"

	"prompt2site/internal/release"
)

// JSONSchemaVersion es la versión del contrato JSON de la CLI (MC-1).
const JSONSchemaVersion = 1

type cliErrorBody struct {
	Code     string            `json:"code"`
	Message  string            `json:"message"`
	Findings []release.Finding `json:"findings,omitempty"`
}

// outputJSON imprime v como JSON estable (indentado para lectura humana),
// garantizando que siempre incluya "schemaVersion": 1 (MC-1).
func (c *ctx) outputJSON(v any) error {
	payload := withSchemaVersion(v)
	enc := json.NewEncoder(c.out)
	enc.SetIndent("", "  ")
	return enc.Encode(payload)
}

func withSchemaVersion(v any) any {
	if m, ok := v.(map[string]any); ok {
		cp := make(map[string]any, len(m)+1)
		for k, val := range m {
			cp[k] = val
		}
		if _, exists := cp["schemaVersion"]; !exists {
			cp["schemaVersion"] = JSONSchemaVersion
		}
		return cp
	}
	// Para structs, re-codificar a mapa para inyectar schemaVersion en el nivel raíz.
	raw, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return v
	}
	if _, exists := m["schemaVersion"]; !exists {
		m["schemaVersion"] = JSONSchemaVersion
	}
	return m
}

// fail informa un error: en modo --json emite {"schemaVersion":1,"error":{"code","message"}}
// en stdout; en modo texto escribe en stderr. Siempre devuelve ExitError (1).
func (c *ctx) fail(code, format string, args ...any) int {
	msg := fmt.Sprintf(format, args...)
	if c.json {
		_ = c.outputJSON(map[string]any{
			"schemaVersion": JSONSchemaVersion,
			"error": cliErrorBody{
				Code:    code,
				Message: msg,
			},
		})
		return ExitError
	}
	fmt.Fprintln(c.errOut, msg)
	return ExitError
}

// streamEvent es una línea NDJSON emitida con --json-stream (MC-4).
type streamEvent struct {
	SchemaVersion int            `json:"schemaVersion"`
	Step          string         `json:"step"`
	Status        string         `json:"status"`
	Message       string         `json:"message"`
	Data          map[string]any `json:"data,omitempty"`
	Error         *cliErrorBody  `json:"error,omitempty"`
}

// emitStream escribe un evento JSON por línea cuando --json-stream está activo.
func (c *ctx) emitStream(step, status, message string, data map[string]any, errBody *cliErrorBody) {
	ev := streamEvent{
		SchemaVersion: JSONSchemaVersion,
		Step:          step,
		Status:        status,
		Message:       message,
		Data:          data,
		Error:         errBody,
	}
	_ = json.NewEncoder(c.out).Encode(ev)
}
