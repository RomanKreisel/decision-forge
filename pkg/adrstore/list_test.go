package adrstore

import (
	adrdom "github.com/romankreisel/decision-forge/pkg/adr"
	"os"
	"path/filepath"
	"testing"
)

func TestList_RealisticDir(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	adrs, err := repo.All()
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	summaries := adrdom.Summarize(adrs)

	if len(summaries) != 4 {
		t.Fatalf("len(summaries) = %d, want 4 (README.md and templates/ should be excluded)", len(summaries))
	}

	for _, s := range summaries {
		if s.Title == "" {
			t.Errorf("summary for %s has empty title", s.UUID)
		}
		if s.UUID == "" {
			t.Errorf("summary for %s has empty UUID", s.UUID)
		}
		if s.ShortID == "" {
			t.Errorf("summary for %s has empty ShortID", s.UUID)
		}
	}
}

func TestList_SortedByDateDescending(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	adrs, err := repo.All()
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	summaries := adrdom.Summarize(adrs)

	if len(summaries) < 2 {
		t.Fatalf("need at least 2 summaries, got %d", len(summaries))
	}

	for i := 1; i < len(summaries); i++ {
		if summaries[i-1].Date < summaries[i].Date {
			t.Errorf("not sorted by date desc: %q (index %d) < %q (index %d)",
				summaries[i-1].Date, i-1, summaries[i].Date, i)
		}
	}
}

func TestList_NewestFirst(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	adrs, err := repo.All()
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	summaries := adrdom.Summarize(adrs)

	if len(summaries) == 0 {
		t.Fatal("no summaries")
	}

	newest := summaries[0]
	if newest.Title != "CLI Scope and Local Server Pattern" {
		t.Errorf("newest ADR = %q (date %s), want 'CLI Scope and Local Server Pattern' (date 2026-06-12)",
			newest.Title, newest.Date)
	}
}

func TestList_PrefixesAreUnique(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	adrs, err := repo.All()
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	summaries := adrdom.Summarize(adrs)

	seen := map[string]bool{}
	for _, s := range summaries {
		if seen[s.ShortID] {
			t.Errorf("duplicate ShortID %q for %s", s.ShortID, s.UUID)
		}
		seen[s.ShortID] = true
	}
}

func TestList_PrefixIsSubstringOfUUID(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	adrs, err := repo.All()
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	summaries := adrdom.Summarize(adrs)

	for _, s := range summaries {
		if len(s.ShortID) > len(s.UUID) {
			t.Errorf("ShortID %q longer than UUID %q", s.ShortID, s.UUID)
		}
		if s.UUID[:len(s.ShortID)] != s.ShortID {
			t.Errorf("ShortID %q is not a prefix of UUID %q", s.ShortID, s.UUID)
		}
	}
}

func TestList_SkipsNonParseableFiles(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)

	os.WriteFile(filepath.Join(dir, "broken.md"), []byte("not valid frontmatter\n---\n"), 0644)

	adrs, err := repo.All()
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	summaries := adrdom.Summarize(adrs)

	for _, s := range summaries {
		filename, _ := repo.Filename(s.UUID)
		if filename == "broken.md" {
			t.Error("broken.md should be skipped, not included in list")
		}
	}
}

func TestList_EmptyDir(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)

	adrs, err := repo.All()
	if err != nil {
		t.Fatalf("All on empty dir: %v", err)
	}
	summaries := adrdom.Summarize(adrs)

	if len(summaries) != 0 {
		t.Errorf("len(summaries) = %d, want 0", len(summaries))
	}
}

func TestShortestUniquePrefix_AllUnique(t *testing.T) {
	uuids := []string{
		"1b44c84e-f70e-4d73-8d91-bbc97dca6e9b",
		"8a0de2ea-df9c-42b1-9d8f-a018989b425f",
		"1ca8b748-a82e-4a23-8366-1e787956989d",
	}

	p1 := adrdom.ShortestUniquePrefix(uuids[0], uuids)
	p2 := adrdom.ShortestUniquePrefix(uuids[1], uuids)
	p3 := adrdom.ShortestUniquePrefix(uuids[2], uuids)

	if p1 == p2 || p1 == p3 || p2 == p3 {
		t.Errorf("prefixes should all differ: %q, %q, %q", p1, p2, p3)
	}
}

func TestShortestUniquePrefix_SharedPrefix(t *testing.T) {
	uuids := []string{
		"1b44c84e-f70e-4d73-8d91-bbc97dca6e9b",
		"1ca8b748-a82e-4a23-8366-1e787956989d",
	}

	p1 := adrdom.ShortestUniquePrefix(uuids[0], uuids)
	p2 := adrdom.ShortestUniquePrefix(uuids[1], uuids)

	if p1 == p2 {
		t.Errorf("prefixes should differ for UUIDs sharing first char: %q == %q", p1, p2)
	}

	if len(p1) < 2 {
		t.Errorf("prefix %q should be at least 2 chars (UUIDs share first char '1')", p1)
	}
}

func TestShortestUniquePrefix_SingleUUID(t *testing.T) {
	uuids := []string{"1b44c84e-f70e-4d73-8d91-bbc97dca6e9b"}

	p := adrdom.ShortestUniquePrefix(uuids[0], uuids)

	if p != "1" {
		t.Errorf("single UUID prefix = %q, want '1'", p)
	}
}

func TestShortestUniquePrefix_CaseInsensitive(t *testing.T) {
	uuids := []string{
		"1B44C84E-f70e-4d73-8d91-bbc97dca6e9b",
		"8a0de2ea-df9c-42b1-9d8f-a018989b425f",
	}

	p := adrdom.ShortestUniquePrefix(uuids[0], uuids)

	if p != "1" {
		t.Errorf("prefix = %q, want '1' (case-insensitive uniqueness)", p)
	}
}
