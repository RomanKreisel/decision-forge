package tools

import (
	"context"
	"strings"
	"testing"
	"uuid"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
)

func seedSampleADR(t *testing.T, repo *adrstore.FSAdrRepository, title, date string) *adr.ADR {
	t.Helper()
	a := &adr.ADR{
		Frontmatter: adr.Frontmatter{
			ID:     uuid.New().String(),
			Status: "accepted",
			Date:   date,
			DecisionMakers: []adr.RoleMember{
				{Name: "Sample", Email: "sample@example.com", Stance: "agree"},
			},
		},
		Title: title,
		Body:  "## Context\n\nContext for " + title + ".\n\n## Decision\n\nDecision for " + title + ".\n",
	}
	if _, err := repo.Create(a); err != nil {
		t.Fatalf("seed %s: %v", title, err)
	}
	return a
}

func TestReadAdrSamplesReturnsLatestAndRandomWithoutDuplicates(t *testing.T) {
	repo, _ := toolRepo(t)
	for day := 2; day <= 7; day++ {
		seedSampleADR(t, repo, "Sample "+string(rune('A'+day)), "2026-01-0"+string(rune('0'+day)))
	}
	tool := readAdrSamplesTool(Deps{Repo: func() (*adrstore.FSAdrRepository, error) { return repo, nil }})
	result, err := tool.Run(context.Background(), "{}")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(result.Summary, "6 ADR samples") {
		t.Fatalf("summary = %q, want six samples", result.Summary)
	}
	if got := strings.Count(result.Content, "\n### "); got != 6 {
		t.Fatalf("sample count = %d, want 6\n%s", got, result.Content)
	}
	if !strings.Contains(result.Content, "Sample H") || !strings.Contains(result.Content, "Sample G") || !strings.Contains(result.Content, "Sample F") {
		t.Errorf("content missing one of the three newest ADRs:\n%s", result.Content)
	}

	if !strings.Contains(result.Content, "Randomly chosen") {
		t.Errorf("content missing the random-sample section:\n%s", result.Content)
	}
}

func TestReadAdrSamplesReturnsEveryRecordWhenCorpusIsSmall(t *testing.T) {
	repo, _ := toolRepo(t)
	tool := readAdrSamplesTool(Deps{Repo: func() (*adrstore.FSAdrRepository, error) { return repo, nil }})
	result, err := tool.Run(context.Background(), "{}")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := strings.Count(result.Content, "\n### "); got != 1 {
		t.Fatalf("sample count = %d, want 1\n%s", got, result.Content)
	}
	if !strings.Contains(result.Content, "no random sample was added") {
		t.Errorf("content missing the small-corpus notice:\n%s", result.Content)
	}
}

func TestReadAdrSamplesHandlesEmptyCorpus(t *testing.T) {
	repo := adrstore.NewFSAdrRepository(t.TempDir())
	tool := readAdrSamplesTool(Deps{Repo: func() (*adrstore.FSAdrRepository, error) { return repo, nil }})
	result, err := tool.Run(context.Background(), "{}")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(result.Content, "no ADRs yet") {
		t.Errorf("content = %q, want the empty-corpus notice", result.Content)
	}
}

func TestSelectAdrSamplesNeverDuplicates(t *testing.T) {
	entries := make([]*adrstore.FSAdr, 7)
	for i := range entries {
		a := seedSampleADR(t, adrstore.NewFSAdrRepository(t.TempDir()), "Unused", "2026-01-01")
		entries[i] = &adrstore.FSAdr{ADR: *a, Path: "unused.md"}
		entries[i].Frontmatter.Date = "2026-01-0" + string(rune('1'+i))
	}
	latest, random := selectAdrSamples(entries)
	if len(latest) != 3 || len(random) != 3 {
		t.Fatalf("latest/random = %d/%d, want 3/3", len(latest), len(random))
	}
	seen := map[string]bool{}
	for _, entry := range append(latest, random...) {
		if seen[entry.Frontmatter.ID] {
			t.Errorf("sample %s appears twice", entry.Frontmatter.ID)
		}
		seen[entry.Frontmatter.ID] = true
	}
}
