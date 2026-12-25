package adr

import (
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"testing"
)

type spyRepo struct {
	adrs     []*ADR
	allCalls int
}

type indexedFixtureRepo struct{ spyRepo }

func (r *indexedFixtureRepo) AllIndexed() ([]*ADR, map[string]bool, error) {
	return r.adrs, map[string]bool{}, nil
}

func fixtureADRs() []*ADR {
	return []*ADR{
		makeADR("1b44c84e-f70e-4d73-8d91-bbc97dca6e9b", "Go for Backend and CLI"),
		makeADR("8a0de2ea-df9c-42b1-9d8f-a018989b425f", "Angular with Signals for Frontend"),
		makeADR("1ca8b748-a82e-4a23-8366-1e787956989d", "CLI Scope and Local Server Pattern"),
		makeADR("00000000-0000-4000-8000-000000000000", "Some ADR"),
	}
}

func (s *spyRepo) All() ([]*ADR, error) {
	s.allCalls++
	return s.adrs, nil
}

func (s *spyRepo) GetByUUID(uuid string) (*ADR, ETag, error) {
	return nil, "", fmt.Errorf("not implemented")
}

func (s *spyRepo) Create(adr *ADR) (*ADR, error) {
	return nil, fmt.Errorf("not implemented")
}

func (s *spyRepo) Update(uuid string, adr *ADR, ifMatch ETag) (*ADR, ETag, error) {
	return nil, "", fmt.Errorf("not implemented")
}

func (s *spyRepo) Delete(uuid string, ifMatch ETag) error {
	return fmt.Errorf("not implemented")
}

func makeADR(id, title string) *ADR {
	return &ADR{
		Frontmatter: Frontmatter{
			ID: id,
		},
		Title: title,
	}
}

func TestNewCorpus(t *testing.T) {
	repo := &indexedFixtureRepo{spyRepo{adrs: fixtureADRs()}}

	c, err := NewCorpus(repo)
	if err != nil {
		t.Fatalf("NewCorpus: %v", err)
	}

	adrs := c.ADRs()
	if len(adrs) != 4 {
		t.Errorf("len(ADRs()) = %d, want 4", len(adrs))
	}

	expectedIDs := map[string]bool{
		"1b44c84e-f70e-4d73-8d91-bbc97dca6e9b": true,
		"8a0de2ea-df9c-42b1-9d8f-a018989b425f": true,
		"1ca8b748-a82e-4a23-8366-1e787956989d": true,
		"00000000-0000-4000-8000-000000000000": true,
	}
	for _, a := range adrs {
		if !expectedIDs[a.Frontmatter.ID] {
			t.Errorf("unexpected ADR ID %q", a.Frontmatter.ID)
		}
	}
}

func TestNewCorpus_SkipsEmptyIDs(t *testing.T) {
	repo := &spyRepo{
		adrs: []*ADR{
			makeADR("11111111-1111-4111-8111-111111111111", "A"),
			makeADR("", "No ID"),
			makeADR("22222222-2222-4222-8222-222222222222", "B"),
		},
	}

	c, err := NewCorpus(repo)
	if err != nil {
		t.Fatalf("NewCorpus: %v", err)
	}

	if len(c.byUUID) != 2 {
		t.Errorf("byUUID len = %d, want 2 (empty-ID ADR skipped)", len(c.byUUID))
	}

	if len(c.sortedUUIDs) != 2 {
		t.Errorf("sortedUUIDs len = %d, want 2", len(c.sortedUUIDs))
	}
}

func TestCorpus_ResolveByUUIDPrefix(t *testing.T) {
	repo := &indexedFixtureRepo{spyRepo{adrs: fixtureADRs()}}

	c, err := NewCorpus(repo)
	if err != nil {
		t.Fatalf("NewCorpus: %v", err)
	}

	t.Run("unique prefix", func(t *testing.T) {
		adrObj, err := c.ResolveByUUIDPrefix("8a")
		if err != nil {
			t.Fatalf("ResolveByUUIDPrefix: %v", err)
		}
		if adrObj.Frontmatter.ID != "8a0de2ea-df9c-42b1-9d8f-a018989b425f" {
			t.Errorf("ID = %q", adrObj.Frontmatter.ID)
		}
	})

	t.Run("full UUID", func(t *testing.T) {
		adrObj, err := c.ResolveByUUIDPrefix("1b44c84e-f70e-4d73-8d91-bbc97dca6e9b")
		if err != nil {
			t.Fatalf("ResolveByUUIDPrefix: %v", err)
		}
		if adrObj.Frontmatter.ID != "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b" {
			t.Errorf("ID = %q", adrObj.Frontmatter.ID)
		}
	})

	t.Run("case insensitive", func(t *testing.T) {
		adrObj, err := c.ResolveByUUIDPrefix("8A")
		if err != nil {
			t.Fatalf("ResolveByUUIDPrefix: %v", err)
		}
		if adrObj.Frontmatter.ID != "8a0de2ea-df9c-42b1-9d8f-a018989b425f" {
			t.Errorf("ID = %q", adrObj.Frontmatter.ID)
		}
	})

	t.Run("ambiguous", func(t *testing.T) {
		_, err := c.ResolveByUUIDPrefix("1")
		if err == nil {
			t.Fatal("expected error for ambiguous prefix")
		}
		if !strings.Contains(err.Error(), "ambiguous") {
			t.Errorf("error = %q, want 'ambiguous'", err.Error())
		}
	})

	t.Run("not found", func(t *testing.T) {
		_, err := c.ResolveByUUIDPrefix("zzz")
		if err == nil {
			t.Fatal("expected error for non-matching prefix")
		}
		if !strings.Contains(err.Error(), "no ADR") {
			t.Errorf("error = %q, want 'no ADR'", err.Error())
		}
	})
}

func TestCorpus_ShortID(t *testing.T) {
	repo := &spyRepo{
		adrs: []*ADR{
			makeADR("1b44c84e-f70e-4d73-8d91-bbc97dca6e9b", "A"),
			makeADR("1ca8b748-a82e-4a23-8366-1e787956989d", "B"),
			makeADR("8a0de2ea-df9c-42b1-9d8f-a018989b425f", "C"),
		},
	}

	c, err := NewCorpus(repo)
	if err != nil {
		t.Fatalf("NewCorpus: %v", err)
	}

	tests := []struct {
		uuid string
		want string
	}{
		{"1b44c84e-f70e-4d73-8d91-bbc97dca6e9b", "1b"},
		{"1ca8b748-a82e-4a23-8366-1e787956989d", "1c"},
		{"8a0de2ea-df9c-42b1-9d8f-a018989b425f", "8"},
	}

	for _, tt := range tests {
		got := c.ShortID(tt.uuid)
		if got != tt.want {
			t.Errorf("ShortID(%q) = %q, want %q", tt.uuid, got, tt.want)
		}
		if !strings.HasPrefix(tt.uuid, got) {
			t.Errorf("ShortID %q is not a prefix of UUID %q", got, tt.uuid)
		}
	}

	t.Run("unknown UUID returns unchanged", func(t *testing.T) {
		unknown := "ffffffff-ffff-4fff-ffff-ffffffffffff"
		got := c.ShortID(unknown)
		if got != unknown {
			t.Errorf("ShortID(unknown) = %q, want %q", got, unknown)
		}
	})
}

func TestCorpus_ShortIDs_AreUnique(t *testing.T) {
	repo := &indexedFixtureRepo{spyRepo{adrs: fixtureADRs()}}

	c, err := NewCorpus(repo)
	if err != nil {
		t.Fatalf("NewCorpus: %v", err)
	}

	seen := map[string]bool{}
	for _, a := range c.ADRs() {
		sid := c.ShortID(a.Frontmatter.ID)
		if seen[sid] {
			t.Errorf("duplicate ShortID %q", sid)
		}
		seen[sid] = true
	}
}

func TestShortestUniquePrefixes(t *testing.T) {
	t.Run("basic", func(t *testing.T) {
		sorted := []string{
			"1b44c84e-f70e-4d73-8d91-bbc97dca6e9b",
			"1ca8b748-a82e-4a23-8366-1e787956989d",
			"8a0de2ea-df9c-42b1-9d8f-a018989b425f",
		}

		result := shortestUniquePrefixes(sorted)

		if result["1b44c84e-f70e-4d73-8d91-bbc97dca6e9b"] != "1b" {
			t.Errorf("prefix for 1b... = %q, want '1b'", result["1b44c84e-f70e-4d73-8d91-bbc97dca6e9b"])
		}
		if result["1ca8b748-a82e-4a23-8366-1e787956989d"] != "1c" {
			t.Errorf("prefix for 1c... = %q, want '1c'", result["1ca8b748-a82e-4a23-8366-1e787956989d"])
		}
		if result["8a0de2ea-df9c-42b1-9d8f-a018989b425f"] != "8" {
			t.Errorf("prefix for 8a... = %q, want '8'", result["8a0de2ea-df9c-42b1-9d8f-a018989b425f"])
		}
	})

	t.Run("single element", func(t *testing.T) {
		sorted := []string{"abcdef12-3456-7890-abcd-ef1234567890"}
		result := shortestUniquePrefixes(sorted)
		if result["abcdef12-3456-7890-abcd-ef1234567890"] != "a" {
			t.Errorf("single element prefix = %q, want 'a'", result["abcdef12-3456-7890-abcd-ef1234567890"])
		}
	})

	t.Run("empty", func(t *testing.T) {
		result := shortestUniquePrefixes(nil)
		if len(result) != 0 {
			t.Errorf("empty input produced %d results", len(result))
		}
	})

	t.Run("shared long prefix", func(t *testing.T) {
		sorted := []string{
			"aaaa1111-0000-0000-0000-000000000000",
			"aaaa2222-0000-0000-0000-000000000000",
		}
		result := shortestUniquePrefixes(sorted)
		if result["aaaa1111-0000-0000-0000-000000000000"] != "aaaa1" {
			t.Errorf("prefix = %q, want 'aaaa1'", result["aaaa1111-0000-0000-0000-000000000000"])
		}
		if result["aaaa2222-0000-0000-0000-000000000000"] != "aaaa2" {
			t.Errorf("prefix = %q, want 'aaaa2'", result["aaaa2222-0000-0000-0000-000000000000"])
		}
	})
}

func TestCorpus_NoFilesystemAccess(t *testing.T) {
	repo := &spyRepo{
		adrs: []*ADR{
			makeADR("11111111-1111-4111-8111-111111111111", "A"),
			makeADR("22222222-2222-4222-8222-222222222222", "B"),
			makeADR("33333333-3333-4333-8333-333333333333", "C"),
		},
	}

	c, err := NewCorpus(repo)
	if err != nil {
		t.Fatalf("NewCorpus: %v", err)
	}

	if repo.allCalls != 1 {
		t.Errorf("after NewCorpus: allCalls = %d, want 1", repo.allCalls)
	}

	_, _ = c.ResolveByUUIDPrefix("11")
	_ = c.ShortID("11111111-1111-4111-8111-111111111111")
	_ = c.ADRs()

	if repo.allCalls != 1 {
		t.Errorf("after Resolve+ShortID+ADRs: allCalls = %d, want 1", repo.allCalls)
	}
}

func TestCommonPrefixLen(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"abc", "abd", 2},
		{"abc", "abc", 3},
		{"abc", "xyz", 0},
		{"", "abc", 0},
		{"abc", "", 0},
		{"ab", "abcd", 2},
	}
	for _, tt := range tests {
		got := commonPrefixLen(tt.a, tt.b)
		if got != tt.want {
			t.Errorf("commonPrefixLen(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func BenchmarkShortestUniquePrefixes(b *testing.B) {
	rng := rand.New(rand.NewSource(42))
	uuids := make([]string, 1000)
	for i := range uuids {
		uuids[i] = fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
			rng.Uint32(), rng.Uint32()&0xffff, rng.Uint32()&0xffff,
			rng.Uint32()&0xffff, rng.Uint64()&0xffffffffffff)
	}
	sort.Strings(uuids)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		shortestUniquePrefixes(uuids)
	}
}

func BenchmarkShortestUniquePrefix_Old(b *testing.B) {
	rng := rand.New(rand.NewSource(42))
	uuids := make([]string, 1000)
	for i := range uuids {
		uuids[i] = fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
			rng.Uint32(), rng.Uint32()&0xffff, rng.Uint32()&0xffff,
			rng.Uint32()&0xffff, rng.Uint64()&0xffffffffffff)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, u := range uuids {
			ShortestUniquePrefix(u, uuids)
		}
	}
}

func TestShortestUniquePrefixesParityWithLegacy(t *testing.T) {
	cases := [][]string{
		{"8a0de2ea-df9c-42b1-9d8f-a018989b425f"},
		{"1b44c84e-f70e-4d73-8d91-bbc97dca6e9b", "1ca8b748-a82e-4a23-8366-1e787956989d", "8a0de2ea-df9c-42b1-9d8f-a018989b425f"},
		{"aaaa1111-0000-4000-8000-000000000000", "aaaa2222-0000-4000-8000-000000000000", "aaab0000-0000-4000-8000-000000000000"},
	}
	for _, sorted := range cases {
		got := ShortestUniquePrefixes(sorted)
		for _, id := range sorted {
			want := ShortestUniquePrefix(id, sorted)
			if got[id] != want {
				t.Errorf("ShortestUniquePrefixes(%v)[%s] = %q, legacy = %q", sorted, id, got[id], want)
			}
		}
	}
}

func TestMetadataCorpusUsesCachedAttachmentRefs(t *testing.T) {
	const owner = "11111111-1111-4111-8111-111111111111"
	existing := &ADR{Frontmatter: Frontmatter{ID: owner, Status: "accepted", Date: "2026-01-01", DecisionMakers: []RoleMember{{Name: "Example", Email: "example@example.com"}}}, Title: "Existing"}
	metadata := NewMetadataCorpus([]CorpusMetadataEntry{{
		ADR:            existing,
		AttachmentRefs: []string{owner + "/pic.png"},
	}}, map[string]bool{"existing_" + owner + ".md": true})
	inventory := AttachmentInventory{Owners: map[string]map[string]bool{owner: {"pic.png": true}}}
	if findings := metadata.LintAllWithAttachments(inventory); len(findings) != 0 {
		t.Fatalf("metadata corpus LintAll reported %+v, want cached ref to satisfy inventory", findings)
	}
	without := NewMetadataCorpus([]CorpusMetadataEntry{{ADR: existing}}, map[string]bool{"existing_" + owner + ".md": true})
	findings := without.LintAllWithAttachments(inventory)
	found := false
	for _, af := range findings {
		for _, f := range af.Findings {
			if f.Code == "attachmentUnreferenced" {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("metadata corpus without cached refs reported %+v, want attachmentUnreferenced", findings)
	}
}
