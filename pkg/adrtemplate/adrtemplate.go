//go:generate go run gen.go

// Package adrtemplate embeds and renders the default ADR Markdown template.
package adrtemplate

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
)

//go:embed adr-template.md

// Content is the embedded default ADR template Markdown.
var Content []byte

// WriteDefaultTemplate writes the embedded default template into orgDir's
// templates directory if it does not already exist.
func WriteDefaultTemplate(orgDir string) error {
	target := filepath.Join(orgDir, filepath.FromSlash(DefaultTemplatePath))
	templatesDir := filepath.Dir(target)

	if _, err := os.Stat(target); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat template: %w", err)
	}

	if err := os.MkdirAll(templatesDir, 0755); err != nil {
		return fmt.Errorf("create templates dir: %w", err)
	}

	if err := os.WriteFile(target, Content, 0644); err != nil {
		return fmt.Errorf("write template: %w", err)
	}

	return nil
}
