package chat

import (
	"os"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/config"
)

func TestContextNoteUsesAReferenceWithoutTheBody(t *testing.T) {
	root := t.TempDir()
	cfg, err := config.Parse([]byte("version: 1\nadr_dir: docs/adr\n"), root)
	if err != nil {
		t.Fatalf("parse config: %v", err)
	}
	cfg.AIEnabled = true
	if err := os.MkdirAll(cfg.AdrDirAbs(root), 0o755); err != nil {
		t.Fatalf("mkdir adr dir: %v", err)
	}
	repo := adrstore.NewFSAdrRepository(cfg.AdrDirAbs(root))
	record := &adr.ADR{
		Frontmatter: adr.Frontmatter{
			ID: "11111111-1111-4111-8111-111111111111", Status: "accepted", Date: "2026-01-01",
			DecisionMakers: []adr.RoleMember{{Name: "Roman", Email: "mail@example.com"}},
		},
		Title: "Open decision",
		Body:  "## Context\n\nSECRET BODY.\n",
	}
	if _, err := repo.Create(record); err != nil {
		t.Fatalf("create ADR: %v", err)
	}
	service := &Service{projectRoot: root}
	note := service.contextNote(cfg, &RunContext{View: "editor", AdrID: record.Frontmatter.ID})
	if !strings.Contains(note, "Open decision") || !strings.Contains(note, "read_adr") {
		t.Errorf("note = %q, want the title and read instruction", note)
	}
	if strings.Contains(note, "SECRET BODY") {
		t.Errorf("note leaked the open ADR body: %q", note)
	}
}
