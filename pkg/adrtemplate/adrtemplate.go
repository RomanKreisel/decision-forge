//go:generate go run gen.go

// Package adrtemplate embeds and renders the default ADR Markdown template.
package adrtemplate

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

//go:embed adr-template.md

// Content is the embedded default ADR template Markdown.
var Content []byte

// WriteDefaultTemplate writes the embedded default template into orgDir's
// templates directory if it does not already exist.
func WriteDefaultTemplate(orgDir string) error {
	lock := templateStoreLock(orgDir)
	lock.Lock()
	defer lock.Unlock()

	absOrgDir, err := filepath.Abs(orgDir)
	if err != nil {
		return fmt.Errorf("resolve ADR directory: %w", err)
	}
	if err := fsutil.ValidateDirNotLinked(absOrgDir); err != nil {
		return fmt.Errorf("ADR directory: %w", err)
	}
	target := filepath.Join(absOrgDir, filepath.FromSlash(DefaultTemplatePath))
	templatesDir := filepath.Dir(target)

	resolved, err := fsutil.CheckPathWithinRoot(absOrgDir, target)
	if err != nil {
		return fmt.Errorf("template path: %w", err)
	}
	_ = resolved
	if info, statErr := fsutil.StatWithinRoot(absOrgDir, target); statErr == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("template path is not a regular file")
		}
		return nil
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return fmt.Errorf("stat template: %w", statErr)
	}

	if err := fsutil.MkdirAllWithinRoot(absOrgDir, templatesDir, 0o755); err != nil {
		return fmt.Errorf("create templates dir: %w", err)
	}
	if _, _, err := fsutil.ResolveDirWithinRoot(absOrgDir, templatesDir); err != nil {
		return fmt.Errorf("templates dir: %w", err)
	}
	if _, err := fsutil.CheckPathWithinRoot(absOrgDir, target); err != nil {
		return fmt.Errorf("template path: %w", err)
	}
	if err := fsutil.WriteFileExclusiveWithinRoot(absOrgDir, target, Content, 0o644); err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil
		}
		return fmt.Errorf("write template: %w", err)
	}
	return nil
}
