package adrstore

import (
	adrdom "github.com/romankreisel/decision-forge/pkg/adr"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRepairBrokenReferences_RewritesLinksByUUID covers the interrupted-rename
// state: the target file exists under a new filename, the referencing files
// still point at the old one.
func TestRepairBrokenReferences_RewritesLinksByUUID(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)
	seedADR(t, repo, "11111111-1111-4111-8111-111111111111", "New Title", "Body.\n")

	oldName := "old-title_11111111-1111-4111-8111-111111111111.md"
	newName := "new-title_11111111-1111-4111-8111-111111111111.md"

	source := &adrdom.ADR{
		Frontmatter: adrdom.Frontmatter{ID: "22222222-2222-4222-8222-222222222222", Status: "superseded", Date: "2026-11-18", SupersededBy: oldName},
		Title:       "Source",
		Body:        "See [the target](" + oldName + ") and [anchor](" + oldName + "#Decision).\n",
	}
	if _, err := repo.Create(source); err != nil {
		t.Fatal(err)
	}

	repaired, err := repo.RepairBrokenReferences()
	if err != nil {
		t.Fatalf("RepairBrokenReferences: %v", err)
	}
	if repaired != 1 {
		t.Errorf("repaired = %d, want 1", repaired)
	}

	path := filepath.Join(dir, "source_22222222-2222-4222-8222-222222222222.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Contains(text, oldName) {
		t.Errorf("old filename still referenced:\n%s", text)
	}
	if !strings.Contains(text, "("+newName+")") || !strings.Contains(text, newName+"#Decision") {
		t.Errorf("links were not repaired to %s:\n%s", newName, text)
	}
	if !strings.Contains(text, "supersededBy: "+newName) {
		t.Errorf("supersededBy was not repaired:\n%s", text)
	}
}

func TestRepairBrokenReferences_LeavesUnresolvableLinksAlone(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)
	source := &adrdom.ADR{
		Frontmatter: adrdom.Frontmatter{ID: "22222222-2222-4222-8222-222222222222", Status: "proposed", Date: "2026-11-18"},
		Title:       "Source",
		Body:        "See [gone](gone_33333333-3333-4333-8333-333333333333.md).\n",
	}
	if _, err := repo.Create(source); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "source_22222222-2222-4222-8222-222222222222.md")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	repaired, err := repo.RepairBrokenReferences()
	if err != nil {
		t.Fatalf("RepairBrokenReferences: %v", err)
	}
	if repaired != 0 {
		t.Errorf("repaired = %d, want 0", repaired)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Errorf("unresolvable link caused a write")
	}
}
