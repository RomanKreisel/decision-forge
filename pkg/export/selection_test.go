package export

import (
	"errors"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adr"
)

func testADR(id, title, status string) *adr.ADR {
	return &adr.ADR{Frontmatter: adr.Frontmatter{ID: id, Status: status, Date: "2026-01-01"}, Title: title}
}

func TestResolveSelectionDefaultsToAcceptedAndClosesReferences(t *testing.T) {
	a := testADR("11111111-1111-4111-8111-111111111111", "A", "accepted")
	b := testADR("22222222-2222-4222-8222-222222222222", "B", "proposed")
	c := testADR("33333333-3333-4333-8333-333333333333", "C", "accepted")
	graph := &adr.ReferenceGraph{
		Out: map[string][]adr.RefEdge{a.Frontmatter.ID: {{From: a.Frontmatter.ID, To: b.Frontmatter.ID}}},
		In:  map[string][]adr.RefEdge{b.Frontmatter.ID: {{From: a.Frontmatter.ID, To: b.Frontmatter.ID}}},
	}
	got, err := ResolveSelection([]*adr.ADR{a, b, c}, graph, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Included[a.Frontmatter.ID] || !got.Included[c.Frontmatter.ID] {
		t.Fatal("accepted seeds missing")
	}
	if !got.Included[b.Frontmatter.ID] {
		t.Fatal("referenced proposed ADR must be included by closure")
	}
	if len(got.Locked[b.Frontmatter.ID]) != 1 {
		t.Fatalf("lockedBy = %v", got.Locked[b.Frontmatter.ID])
	}
}

func TestResolveSelectionRejectsLockedExclusion(t *testing.T) {
	a := testADR("11111111-1111-4111-8111-111111111111", "A", "accepted")
	b := testADR("22222222-2222-4222-8222-222222222222", "B", "accepted")
	graph := &adr.ReferenceGraph{
		Out: map[string][]adr.RefEdge{a.Frontmatter.ID: {{From: a.Frontmatter.ID, To: b.Frontmatter.ID}}},
		In:  map[string][]adr.RefEdge{b.Frontmatter.ID: {{From: a.Frontmatter.ID, To: b.Frontmatter.ID}}},
	}
	_, err := ResolveSelection([]*adr.ADR{a, b}, graph, Options{Exclude: []string{b.Frontmatter.ID}})
	if !errors.Is(err, ErrSelectionLocked) {
		t.Fatalf("err = %v, want ErrSelectionLocked", err)
	}
}

func TestResolveSelectionExactSkipsReferenceClosure(t *testing.T) {
	a := testADR("11111111-1111-4111-8111-111111111111", "A", "accepted")
	b := testADR("22222222-2222-4222-8222-222222222222", "B", "proposed")
	graph := &adr.ReferenceGraph{
		Out: map[string][]adr.RefEdge{a.Frontmatter.ID: {{From: a.Frontmatter.ID, To: b.Frontmatter.ID}}},
		In:  map[string][]adr.RefEdge{b.Frontmatter.ID: {{From: a.Frontmatter.ID, To: b.Frontmatter.ID}}},
	}
	got, err := ResolveSelection([]*adr.ADR{a, b}, graph, Options{
		Statuses: []string{}, Include: []string{a.Frontmatter.ID}, Exact: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Included[a.Frontmatter.ID] || got.Included[b.Frontmatter.ID] {
		t.Fatalf("exact selection = %v, want only the explicit seed", got.Included)
	}
}

func TestResolveSelectionOnlyIncludesExplicitSet(t *testing.T) {
	a := testADR("11111111-1111-4111-8111-111111111111", "A", "accepted")
	b := testADR("22222222-2222-4222-8222-222222222222", "B", "proposed")
	got, err := ResolveSelection([]*adr.ADR{a, b}, &adr.ReferenceGraph{}, Options{Statuses: []string{}, Include: []string{b.Frontmatter.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Included[a.Frontmatter.ID] || !got.Included[b.Frontmatter.ID] {
		t.Fatalf("unexpected selection: %v", got.Included)
	}
}
