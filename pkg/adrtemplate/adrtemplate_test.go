package adrtemplate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContentIsNotEmpty(t *testing.T) {
	if len(Content) == 0 {
		t.Fatal("embedded Content is empty")
	}
}

func TestContentContainsExpectedFrontmatter(t *testing.T) {
	if !strings.Contains(string(Content), "uuid-v4") {
		t.Error("embedded Content missing uuid-v4 placeholder")
	}
	if !strings.Contains(string(Content), "Architecture Decision Record") {
		t.Error("embedded Content missing ADR title")
	}
	if !strings.Contains(string(Content), "## Context") {
		t.Error("embedded Content missing Context section")
	}
	if !strings.Contains(string(Content), "## Decision") {
		t.Error("embedded Content missing Decision section")
	}
	if !strings.Contains(string(Content), "## Alternatives Considered") {
		t.Error("embedded Content missing Alternatives section")
	}
	if !strings.Contains(string(Content), "## Consequences") {
		t.Error("embedded Content missing Consequences section")
	}
}

func TestContentStartsWithFrontmatter(t *testing.T) {
	if !strings.HasPrefix(string(Content), "---") {
		t.Error("embedded Content does not start with YAML frontmatter delimiter")
	}
}

func TestWriteDefaultTemplate_CreatesFile(t *testing.T) {
	dir := t.TempDir()

	if err := WriteDefaultTemplate(dir); err != nil {
		t.Fatalf("WriteDefaultTemplate: %v", err)
	}

	target := filepath.Join(dir, "templates", "adr-template.md")
	if _, err := os.Stat(target); os.IsNotExist(err) {
		t.Fatal("templates/adr-template.md not created")
	}

	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}

	if string(data) != string(Content) {
		t.Error("written template content differs from embedded Content")
	}
}

func TestWriteDefaultTemplate_CreatesTemplatesDir(t *testing.T) {
	dir := t.TempDir()

	if err := WriteDefaultTemplate(dir); err != nil {
		t.Fatalf("WriteDefaultTemplate: %v", err)
	}

	templatesDir := filepath.Join(dir, "templates")
	info, err := os.Stat(templatesDir)
	if err != nil {
		t.Fatalf("Stat templates dir: %v", err)
	}
	if !info.IsDir() {
		t.Error("templates is not a directory")
	}
}

func TestWriteDefaultTemplate_Idempotent(t *testing.T) {
	dir := t.TempDir()

	if err := WriteDefaultTemplate(dir); err != nil {
		t.Fatalf("first WriteDefaultTemplate: %v", err)
	}

	target := filepath.Join(dir, "templates", "adr-template.md")
	modTime := func() int64 {
		info, _ := os.Stat(target)
		return info.ModTime().UnixNano()
	}

	firstModTime := modTime()

	if err := WriteDefaultTemplate(dir); err != nil {
		t.Fatalf("second WriteDefaultTemplate: %v", err)
	}

	secondModTime := modTime()
	if secondModTime != firstModTime {
		t.Error("WriteDefaultTemplate modified existing file; expected idempotent behavior")
	}
}

func TestWriteDefaultTemplate_PreservesExistingFile(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "templates", "adr-template.md")
	os.MkdirAll(filepath.Join(dir, "templates"), 0755)
	existingContent := []byte("# Custom content that should be preserved")
	if err := os.WriteFile(target, existingContent, 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	if err := WriteDefaultTemplate(dir); err != nil {
		t.Fatalf("WriteDefaultTemplate: %v", err)
	}

	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(data) != string(existingContent) {
		t.Errorf("existing content overwritten:\ngot: %q\nwant: %q", string(data), string(existingContent))
	}
}

func TestWriteDefaultTemplate_MatchesSourceFile(t *testing.T) {
	dir := t.TempDir()

	if err := WriteDefaultTemplate(dir); err != nil {
		t.Fatalf("WriteDefaultTemplate: %v", err)
	}

	target := filepath.Join(dir, "templates", "adr-template.md")
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}

	lines := strings.Split(string(data), "\n")
	contentLines := strings.Split(string(Content), "\n")

	if len(lines) != len(contentLines) {
		t.Errorf("line count mismatch: written=%d, embedded=%d", len(lines), len(contentLines))
	}

	for i := 0; i < len(lines) && i < len(contentLines); i++ {
		if lines[i] != contentLines[i] {
			t.Errorf("line %d mismatch:\n  written:  %q\n  embedded: %q", i+1, lines[i], contentLines[i])
		}
	}
}
