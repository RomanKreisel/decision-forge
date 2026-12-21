package adrtemplate

import (
	"fmt"
	"path/filepath"

	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

// ResolveTemplate looks up the named template in templates, reads it from within
// adrDir, ensuring it stays inside the ADR directory, and returns the absolute
// path and contents.
func ResolveTemplate(adrDir string, templates []config.TemplateRef, name string) (string, []byte, error) {
	var templateRef *config.TemplateRef
	for i := range templates {
		if templates[i].Name == name {
			templateRef = &templates[i]
			break
		}
	}
	if templateRef == nil {
		return "", nil, fmt.Errorf("template %q not found in config.yml", name)
	}

	absAdrDir, err := filepath.Abs(adrDir)
	if err != nil {
		return "", nil, fmt.Errorf("resolve adr dir: %w", err)
	}
	absTemplatePath, err := resolveTemplatePath(absAdrDir, *templateRef)
	if err != nil {
		return "", nil, err
	}

	data, err := fsutil.ReadFileWithinRoot(absAdrDir, absTemplatePath)
	if err != nil {
		return "", nil, fmt.Errorf("read template: %w", err)
	}

	return absTemplatePath, data, nil
}
