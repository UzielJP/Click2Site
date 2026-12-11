package scaffold

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"prompt2site/internal/inspect"
	"prompt2site/internal/server"
)

// ValidationError describe un problema detectado en el directorio site/ generado.
type ValidationError struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

func (e ValidationError) Error() string {
	return fmt.Sprintf("%s: %s", e.Path, e.Message)
}

var htmlAttrRe = regexp.MustCompile(`(?i)\b(?:src|href)\s*=\s*"([^"]+)"`)

// Validate verifica que siteDir contenga un sitio íntegro con content.json y sin rutas rotas.
func Validate(siteDir string) ([]ValidationError, error) {
	return ValidateWithOptions(siteDir, true)
}

// ValidateWithOptions valida siteDir; cuando requireContent es false (sitios
// static), content.json es opcional pero se validan index.html y .prompt2site.json.
func ValidateWithOptions(siteDir string, requireContent bool) ([]ValidationError, error) {
	absSite, err := filepath.Abs(siteDir)
	if err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	fi, err := os.Stat(absSite)
	if err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("validate: %q no es un directorio", siteDir)
	}

	var errs []ValidationError

	// 1. index.html existe y sus src/href locales apuntan a archivos reales.
	indexPath := filepath.Join(absSite, "index.html")
	indexData, err := os.ReadFile(indexPath)
	if err != nil {
		errs = append(errs, ValidationError{
			Path:    "index.html",
			Message: "no existe index.html en site/",
		})
	} else {
		errs = append(errs, validateHTMLRefs(absSite, string(indexData))...)
	}

	// 2. content.json (obligatorio en templates con contrato; opcional en static).
	contentPath := filepath.Join(absSite, "content.json")
	if requireContent {
		content, err := inspect.LoadContent(contentPath)
		if err != nil {
			errs = append(errs, ValidationError{
				Path:    "content.json",
				Message: err.Error(),
			})
		} else {
			for _, item := range content.Items {
				if item.Entry != "" {
					if vErr := checkLocalTarget(absSite, "content.json (item "+item.ID+" entry)", item.Entry); vErr != nil {
						errs = append(errs, *vErr)
					}
				}
				if item.Thumb != "" {
					if vErr := checkLocalTarget(absSite, "content.json (item "+item.ID+" thumb)", item.Thumb); vErr != nil {
						errs = append(errs, *vErr)
					}
				}
			}
		}
	}

	// 3. .prompt2site.json existe y parsea correctamente.
	configPath := filepath.Join(absSite, ".prompt2site.json")
	if _, err := server.LoadSiteConfig(configPath); err != nil {
		errs = append(errs, ValidationError{
			Path:    ".prompt2site.json",
			Message: err.Error(),
		})
	}

	return errs, nil
}

func validateHTMLRefs(absSite, htmlContent string) []ValidationError {
	var errs []ValidationError
	matches := htmlAttrRe.FindAllStringSubmatch(htmlContent, -1)
	for _, m := range matches {
		ref := strings.TrimSpace(m[1])
		if isIgnoredRef(ref) {
			continue
		}
		// Quitar query string o fragmento si los hubiera.
		if idx := strings.IndexAny(ref, "?#"); idx >= 0 {
			ref = ref[:idx]
		}
		if ref == "" {
			continue
		}
		if vErr := checkLocalTarget(absSite, "index.html", ref); vErr != nil {
			errs = append(errs, *vErr)
		}
	}
	return errs
}

func isIgnoredRef(ref string) bool {
	if ref == "" || strings.HasPrefix(ref, "#") {
		return true
	}
	lower := strings.ToLower(ref)
	for _, prefix := range []string{"http://", "https://", "data:", "mailto:", "tel:", "javascript:", "//"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func checkLocalTarget(absSite, sourceLabel, relRef string) *ValidationError {
	cleaned := filepath.Clean(filepath.FromSlash(relRef))
	target := filepath.Join(absSite, cleaned)

	relToSite, err := filepath.Rel(absSite, target)
	if err != nil || strings.HasPrefix(relToSite, "..") {
		return &ValidationError{
			Path:    sourceLabel,
			Message: fmt.Sprintf("la ruta %q escapa fuera de site/", relRef),
		}
	}
	info, err := os.Stat(target)
	if err != nil || info.IsDir() {
		return &ValidationError{
			Path:    sourceLabel,
			Message: fmt.Sprintf("ruta rota: %q no existe dentro de site/", relRef),
		}
	}
	return nil
}
