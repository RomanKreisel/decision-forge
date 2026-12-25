package chat

import (
	"os"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/config"
)

func TestBuildRunNotesCarriesReadsChangesChainsAndBlockers(t *testing.T) {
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
	replacement := &adr.ADR{
		Frontmatter: adr.Frontmatter{
			ID: "22222222-2222-4222-8222-222222222222", Status: "accepted", Date: "2026-01-02",
			DecisionMakers: []adr.RoleMember{{Name: "Roman", Email: "mail@example.com"}},
		},
		Title: "Replacement decision",
		Body:  "## Context\n\nReplacement.\n",
	}
	old := &adr.ADR{
		Frontmatter: adr.Frontmatter{
			ID: "11111111-1111-4111-8111-111111111111", Status: "superseded",
			SupersededBy: adr.CanonicalFilename(replacement), Date: "2026-01-01",
			DecisionMakers: []adr.RoleMember{{Name: "Roman", Email: "mail@example.com"}},
		},
		Title: "Old decision",
		Body:  "## Context\n\nOld.\n",
	}
	if _, err := repo.Create(replacement); err != nil {
		t.Fatalf("create replacement: %v", err)
	}
	if _, err := repo.Create(old); err != nil {
		t.Fatalf("create old: %v", err)
	}
	notes := buildRunNotes(cfg, root, []TurnTool{
		{Name: "decision-forge.read_adr", OK: true, Summary: `read "Old decision"`, Reference: adr.AdrRef{UUID: old.Frontmatter.ID, Slug: "old-decision"}.String(), Title: old.Title, Kind: "read"},
		{Name: "decision-forge.update_adr", OK: true, Summary: "install the replacement", Reference: adr.AdrRef{UUID: replacement.Frontmatter.ID, Slug: "replacement-decision"}.String(), Title: replacement.Title, Kind: "update"},
		{Name: "decision-forge.update_adr", OK: false, Error: "re-read required", Reference: adr.AdrRef{UUID: old.Frontmatter.ID, Slug: "old-decision"}.String(), Title: old.Title, Kind: "update"},
	})
	if notes == nil {
		t.Fatal("buildRunNotes returned nil")
	}
	if len(notes.Read) != 1 || notes.Read[0].Title != "Old decision" {
		t.Errorf("read notes = %+v, want the read ADR", notes.Read)
	}
	if len(notes.Changed) != 2 {
		t.Errorf("changed notes = %+v, want both writes", notes.Changed)
	}
	if len(notes.Chains) == 0 || !strings.Contains(strings.Join(notes.Chains, " "), "Old decision -> Replacement decision") {
		t.Errorf("chains = %v, want the direct supersession relation", notes.Chains)
	}
	if len(notes.Pending) != 1 || !strings.Contains(notes.Pending[0], "re-read required") {
		t.Errorf("pending = %v, want the failed write", notes.Pending)
	}
}

func TestBuildRunNotesIsEmptyWithoutStructuredTargets(t *testing.T) {
	if notes := buildRunNotes(nil, "", nil); notes != nil {
		t.Fatalf("notes = %+v, want nil without config", notes)
	}
	if notes := buildRunNotes(&config.Config{}, "", []TurnTool{{Name: "decision-forge.read_adr"}}); notes != nil {
		t.Fatalf("notes = %+v, want nil without a project root", notes)
	}
}
