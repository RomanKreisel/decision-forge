package adr

import "testing"

func TestKeywordSearchMatchesAllDocumentFields(t *testing.T) {
	entries := []*ADR{
		{
			Frontmatter: Frontmatter{
				ID:     "11111111-1111-4111-8111-111111111111",
				Status: "accepted",
				Date:   "2026-01-02",
				DecisionMakers: []RoleMember{
					{Name: "Ada Lovelace", Email: "ada@example.com"},
				},
			},
			Title: "Use SQLite for analytics",
			Body:  "## Context\n\nSomething about Postgres migration.\n",
		},
		{
			Frontmatter: Frontmatter{
				ID:     "22222222-2222-4222-8222-222222222222",
				Status: "proposed",
				Date:   "2026-01-03",
			},
			Title: "Adopt a migration checklist",
			Body:  "## Context\n\nNo database here.\n",
		},
	}

	byBody := KeywordSearch(entries, "postgres")
	if len(byBody) != 1 || byBody[0].Entry.Frontmatter.ID != entries[0].Frontmatter.ID {
		t.Fatalf("body search hits = %+v, want only the first ADR", byBody)
	}
	if byBody[0].Location != "body:3" {
		t.Fatalf("location = %q, want body:3", byBody[0].Location)
	}

	byRole := KeywordSearch(entries, "lovelace")
	if len(byRole) != 1 || byRole[0].Entry.Frontmatter.ID != entries[0].Frontmatter.ID {
		t.Fatalf("role search = %+v", byRole)
	}
	byStatus := KeywordSearch(entries, "proposed")
	if len(byStatus) != 1 || byStatus[0].Entry.Frontmatter.ID != entries[1].Frontmatter.ID {
		t.Fatalf("status search = %+v", byStatus)
	}
	titleFirst := KeywordSearch(entries, "migration")
	if len(titleFirst) != 2 {
		t.Fatalf("migration hits = %d, want 2", len(titleFirst))
	}
	if !titleFirst[0].Title || titleFirst[0].Entry.Frontmatter.ID != entries[1].Frontmatter.ID {
		t.Fatalf("expected title match first, got %+v", titleFirst)
	}
}
