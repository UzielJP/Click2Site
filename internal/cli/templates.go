package cli

import (
	"fmt"

	"prompt2site/internal/templates"
)

// cmdTemplates implementa `prompt2site templates [--json]` para que la app de
// escritorio y scripts obtengan la lista actualizada de plantillas desde el motor (AP-4).
func (c *ctx) cmdTemplates(args []string) int {
	fs := c.newFlagSet("templates")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	list, err := templates.List()
	if err != nil {
		return c.fail("internal_error", "prompt2site templates: %v", err)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{"templates": list})
		return ExitOK
	}
	for _, t := range list {
		fmt.Fprintf(c.out, "- %s: %s — %s\n", t.Name, t.DisplayName, t.Description)
	}
	return ExitOK
}
