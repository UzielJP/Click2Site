package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallSkillDefault(t *testing.T) {
	fakeHome := t.TempDir()
	res, err := runInstallSkill(fakeHome, "")
	if err != nil {
		t.Fatalf("runInstallSkill err: %v", err)
	}

	if len(res.InstalledPaths) == 0 {
		t.Fatal("no se instaló ninguna skill")
	}

	foundPublish := false
	foundMakePage := false
	for _, p := range res.InstalledPaths {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("no se pudo leer %s: %v", p, err)
		}
		s := string(data)
		if strings.Contains(s, "name: prompt2site-publish") {
			foundPublish = true
		} else if strings.Contains(s, "name: prompt2site-make-page") {
			foundMakePage = true
		} else {
			t.Fatalf("archivo no contiene frontmatter conocido: %s", p)
		}
	}
	if !foundPublish || !foundMakePage {
		t.Fatalf("esperaba ambas skills instaladas (publish=%v, make-page=%v)", foundPublish, foundMakePage)
	}
}

func TestInstallSkillDetectedAgents(t *testing.T) {
	fakeHome := t.TempDir()
	// Simulamos la presencia de carpetas de agentes
	if err := os.MkdirAll(filepath.Join(fakeHome, ".cursor"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(fakeHome, ".gemini"), 0o755); err != nil {
		t.Fatal(err)
	}

	res, err := runInstallSkill(fakeHome, "")
	if err != nil {
		t.Fatalf("runInstallSkill err: %v", err)
	}

	foundCursor := false
	foundGemini := false
	for _, p := range res.InstalledPaths {
		if strings.Contains(p, ".cursor") {
			foundCursor = true
		}
		if strings.Contains(p, ".gemini") {
			foundGemini = true
		}
	}

	if !foundCursor {
		t.Fatal("no se instaló en .cursor")
	}
	if !foundGemini {
		t.Fatal("no se instaló en .gemini")
	}
}

func TestInstallSkillWithProject(t *testing.T) {
	fakeHome := t.TempDir()
	projectDir := filepath.Join(t.TempDir(), "mi-proyecto")

	res, err := runInstallSkill(fakeHome, projectDir)
	if err != nil {
		t.Fatalf("runInstallSkill err: %v", err)
	}

	if res.ProjectAgentMD == "" {
		t.Fatal("esperaba ruta de AGENTS.md en el proyecto")
	}

	agentsData, err := os.ReadFile(res.ProjectAgentMD)
	if err != nil {
		t.Fatalf("no se pudo leer %s: %v", res.ProjectAgentMD, err)
	}
	if !strings.Contains(string(agentsData), "click2site publish") {
		t.Fatalf("AGENTS.md no menciona click2site publish: %s", string(agentsData))
	}

	// Comprobar la CLI
	var stdout, stderr bytes.Buffer
	t.Setenv("USERPROFILE", fakeHome)
	t.Setenv("HOME", fakeHome)
	code := Run([]string{"install-skill", "--project", projectDir}, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run install-skill = %d, stderr: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "instaladas correctamente") {
		t.Fatalf("stdout inesperado: %s", stdout.String())
	}
}
