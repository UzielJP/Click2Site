package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"prompt2site/skills"
)

// InstallResult resume los archivos creados o actualizados por install-skill.
type InstallResult struct {
	InstalledPaths []string `json:"installedPaths"`
	ProjectAgentMD string   `json:"projectAgentsMd,omitempty"`
}

// cmdInstallSkill implementa `click2site install-skill [--project <carpeta>]`.
func (c *ctx) cmdInstallSkill(args []string) int {
	var projectDir string
	fs := c.newFlagSet("install-skill")
	fs.StringVar(&projectDir, "project", "", "carpeta del proyecto donde escribir AGENTS.md y la skill local")

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return ExitOK
		}
		return ExitError
	}

	res, err := runInstallSkill("", projectDir)
	if err != nil {
		fmt.Fprintf(c.errOut, "click2site install-skill: %v\n", err)
		return ExitError
	}

	if c.json {
		c.outputJSON(res)
		return ExitOK
	}

	fmt.Fprintln(c.out, "Skills `prompt2site-publish` y `prompt2site-make-page` instaladas correctamente:")
	for _, p := range res.InstalledPaths {
		fmt.Fprintf(c.out, "  ✓ %s\n", p)
	}
	if res.ProjectAgentMD != "" {
		fmt.Fprintf(c.out, "  ✓ Creado: %s\n", res.ProjectAgentMD)
	}
	return ExitOK
}

// runInstallSkill instala las skills en los directorios de agentes detectados.
// Si homeDir es vacío, se usa el directorio de usuario del sistema.
func runInstallSkill(homeDir, projectDir string) (*InstallResult, error) {
	if homeDir == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("no se pudo determinar el directorio de usuario: %w", err)
		}
		homeDir = h
	}

	res := &InstallResult{}

	agentHomes := []string{
		filepath.Join(homeDir, ".claude"),
		filepath.Join(homeDir, ".codex"),
		filepath.Join(homeDir, ".gemini"),
		filepath.Join(homeDir, ".cursor"),
		filepath.Join(homeDir, ".agents"),
	}

	installedCount := 0
	for _, agentDir := range agentHomes {
		if fi, err := os.Stat(agentDir); err == nil && fi.IsDir() {
			paths, err := installAllSkillsInBase(filepath.Join(agentDir, "skills"))
			if err != nil {
				return nil, err
			}
			res.InstalledPaths = append(res.InstalledPaths, paths...)
			installedCount++
		}
	}

	// Si no se detectó ningún directorio previo de agentes, instalamos en .claude y .agents por defecto.
	if installedCount == 0 {
		for _, base := range []string{
			filepath.Join(homeDir, ".claude", "skills"),
			filepath.Join(homeDir, ".agents", "skills"),
		} {
			paths, err := installAllSkillsInBase(base)
			if err != nil {
				return nil, err
			}
			res.InstalledPaths = append(res.InstalledPaths, paths...)
		}
	}

	// Si se especificó --project, escribimos las skills locales y AGENTS.md en el proyecto.
	if projectDir != "" {
		projAbs, err := filepath.Abs(projectDir)
		if err != nil {
			return nil, fmt.Errorf("ruta de proyecto inválida: %w", err)
		}
		if err := os.MkdirAll(projAbs, 0o755); err != nil {
			return nil, fmt.Errorf("no se pudo crear la carpeta del proyecto: %w", err)
		}

		for _, base := range []string{
			filepath.Join(projAbs, ".agents", "skills"),
			filepath.Join(projAbs, ".claude", "skills"),
		} {
			paths, err := installAllSkillsInBase(base)
			if err != nil {
				return nil, err
			}
			res.InstalledPaths = append(res.InstalledPaths, paths...)
		}

		agentsFile := filepath.Join(projAbs, "AGENTS.md")
		agentsContent := `# Instrucciones para agentes de IA

Este proyecto utiliza ` + "`Click2Site`" + ` (` + "`click2site`" + `) para generar, personalizar y exponer sitios web a internet desde esta PC.

## Flujo de creación y publicación
1. Inspeccioná la carpeta y el template sugerido:
   ` + "```bash\n   click2site inspect . --json\n   ```" + `
2. Generá la base funcional en ` + "`site/`" + ` usando ` + "`scaffold`" + ` (y luego personalizá libremente ` + "`site/style.css`" + ` y ` + "`site/index.html`" + ` para elevar el diseño, o creá un diseño a medida):
   ` + "```bash\n   click2site scaffold . --json\n   ```" + `
3. Mostrá el resumen al usuario antes de publicar (código de salida 2) y, tras su confirmación, ejecutá:
   ` + "```bash\n   click2site publish . --yes\n   ```" + `
4. Para consultar el estado del sitio:
   ` + "```bash\n   click2site status\n   ```" + `
`
		if err := os.WriteFile(agentsFile, []byte(agentsContent), 0o644); err != nil {
			return nil, fmt.Errorf("no se pudo escribir %s: %w", agentsFile, err)
		}
		res.ProjectAgentMD = agentsFile
	}

	return res, nil
}

func installAllSkillsInBase(skillsBaseDir string) ([]string, error) {
	items := []struct {
		name string
		data []byte
	}{
		{"prompt2site-publish", skills.PublishSkill},
		{"prompt2site-make-page", skills.MakePageSkill},
	}
	var out []string
	for _, it := range items {
		dst := filepath.Join(skillsBaseDir, it.name, "SKILL.md")
		if err := writeSkillBytes(dst, it.data); err != nil {
			return nil, err
		}
		out = append(out, dst)
	}
	return out, nil
}

func writeSkillBytes(dst string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("no se pudo crear directorio %s: %w", filepath.Dir(dst), err)
	}
	if err := os.WriteFile(dst, content, 0o644); err != nil {
		return fmt.Errorf("no se pudo escribir skill en %s: %w", dst, err)
	}
	return nil
}
