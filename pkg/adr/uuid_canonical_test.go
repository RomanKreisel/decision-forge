package adr

import (
	"strings"
	"testing"
)

func validCanonicalTestADR() *ADR {
	return &ADR{
		Frontmatter: Frontmatter{
			ID:     "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b",
			Status: "accepted",
			Date:   "2026-01-01",
			DecisionMakers: []RoleMember{
				{Name: "Ada Example", Email: "ada@example.com"},
			},
		},
		Title: "Use canonical test identifiers",
		Body:  "## Context\n\nTest body.\n",
	}
}

func TestValidateRejectsNonCanonicalUUIDv4(t *testing.T) {
	cases := []string{
		"1B44C84E-F70E-4D73-8D91-BBC97DCA6E9B", // uppercase
		"1b44c84ef70e4d738d91bbc97dca6e9b",     // unhyphenated
		"{1b44c84e-f70e-4d73-8d91-bbc97dca6e9b}",
		"urn:uuid:1b44c84e-f70e-4d73-8d91-bbc97dca6e9b",
	}
	for _, id := range cases {
		a := validCanonicalTestADR()
		a.Frontmatter.ID = id
		findings := Validate(a)
		found := false
		for _, f := range findings {
			if f.Code == "uuidNotCanonical" {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("id %q: expected uuidNotCanonical finding, got %+v", id, findings)
		}
	}
}

func TestCreateRejectsNonCanonicalUUID(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)
	a := validCanonicalTestADR()
	a.Frontmatter.ID = strings.ToUpper(a.Frontmatter.ID)
	if _, err := repo.Create(a); err == nil {
		t.Fatal("Create accepted an uppercase UUID")
	}
}

func TestPlanChangeSetRejectsNonCanonicalCreateUUID(t *testing.T) {
	dir := t.TempDir()
	repo := NewFSAdrRepository(dir)
	a := validCanonicalTestADR()
	a.Frontmatter.ID = strings.ReplaceAll(a.Frontmatter.ID, "-", "")
	if _, err := repo.PlanChangeSet([]Change{{Operation: OpCreate, ADR: a}}); err == nil {
		t.Fatal("PlanChangeSet accepted a non-canonical UUID create")
	}
}
