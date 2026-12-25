package adrstore

import (
	adrdom "github.com/romankreisel/decision-forge/pkg/adr"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadWithDiagnosticsRejectsSymlinkedADRFile(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.md")
	content := "---\nid: 11111111-1111-4111-8111-111111111111\nstatus: accepted\ndate: 2026-01-01\n---\n\n# Outside\n\nSecret.\n"
	if err := os.WriteFile(outside, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "linked_11111111-1111-4111-8111-111111111111.md")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("file symlinks are unavailable: %v", err)
	}
	repo := NewFSAdrRepository(dir)
	adrs, diagnostics, err := repo.LoadWithDiagnostics()
	if err != nil {
		t.Fatalf("LoadWithDiagnostics: %v", err)
	}
	if len(adrs) != 0 {
		t.Fatalf("adrs = %d, want 0 for a symlinked ADR file", len(adrs))
	}
	if len(diagnostics) != 1 || diagnostics[0].Kind != adrdom.DiagnosticSymlink || !strings.Contains(diagnostics[0].Message, "symlink") {
		t.Fatalf("diagnostics = %+v, want one symlink diagnostic", diagnostics)
	}
}

func TestLoadWithDiagnosticsRejectsOversizedADRFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "huge_11111111-1111-4111-8111-111111111111.md")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(maxADRFileBytes + 1); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	repo := NewFSAdrRepository(dir)
	adrs, diagnostics, err := repo.LoadWithDiagnostics()
	if err != nil {
		t.Fatalf("LoadWithDiagnostics: %v", err)
	}
	if len(adrs) != 0 {
		t.Fatalf("adrs = %d, want 0 for an oversized ADR file", len(adrs))
	}
	if len(diagnostics) != 1 || diagnostics[0].Kind != adrdom.DiagnosticTooLarge {
		t.Fatalf("diagnostics = %+v, want one file-too-large diagnostic", diagnostics)
	}
}

func TestLoadWithDiagnosticsReportsUppercaseMarkdownExtension(t *testing.T) {
	dir := t.TempDir()
	const id = "22222222-2222-4222-8222-222222222222"
	content := "---\nid: " + id + "\nstatus: accepted\ndate: 2026-01-01\n---\n\n# Uppercase\n\nBody.\n"
	path := filepath.Join(dir, "upper_"+id+".MD")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	repo := NewFSAdrRepository(dir)
	adrs, diagnostics, err := repo.LoadWithDiagnostics()
	if err != nil {
		t.Fatalf("LoadWithDiagnostics: %v", err)
	}
	if len(adrs) != 0 {
		t.Fatalf("adrs = %d, want uppercase .MD left unloaded until renamed", len(adrs))
	}
	found := false
	for _, diagnostic := range diagnostics {
		if diagnostic.Path == path && diagnostic.Kind == adrdom.DiagnosticUppercaseExtension {
			found = true
		}
	}
	if !found {
		t.Fatalf("diagnostics = %+v, want an uppercase-extension diagnostic for %s", diagnostics, path)
	}
	if _, _, err := readFileStable(path); err != nil {
		t.Fatalf("readFileStable on regular uppercase file: %v", err)
	}
}
