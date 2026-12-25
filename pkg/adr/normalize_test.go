package adr

import (
	"errors"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adr/bodylinks"
)

func TestRelativizeReferencesRewritesAndReportsUnresolved(t *testing.T) {
	targetID := "11111111-1111-4111-8111-111111111111"
	draftID := "22222222-2222-4222-8222-222222222222"
	unknownID := "99999999-9999-4999-8999-999999999999"
	lookup := NewSlugLookup([]*ADR{
		{Frontmatter: Frontmatter{ID: targetID}, Title: "Target Decision"},
		{Frontmatter: Frontmatter{ID: draftID}, Title: "Draft"},
	})

	a := &ADR{
		Frontmatter: Frontmatter{SupersededBy: "adr://" + targetID + "/target-decision.md"},
		Title:       "Draft",
		Body: "See [target](adr://" + targetID + "/target-decision.md), " +
			"[self](adr://" + draftID + "/draft.md), and ![pic](adr://attachment/" + draftID + "/pic.png).\n",
	}
	unresolved := RelativizeReferences(a, lookup, bodylinks.Adapter{})
	if err := unresolved.Err(); err != nil {
		t.Fatalf("Err = %v, want nil", err)
	}
	wantTarget := "target-decision_" + targetID + ".md"
	wantSelf := "draft_" + draftID + ".md"
	wantAttachment := "attachments/" + draftID + "/pic.png"
	for _, want := range []string{"](" + wantTarget + ")", "](" + wantSelf + ")", "](" + wantAttachment + ")"} {
		if !strings.Contains(a.Body, want) {
			t.Errorf("body = %q, want %q", a.Body, want)
		}
	}
	if a.Frontmatter.SupersededBy != wantTarget {
		t.Errorf("supersededBy = %q, want %q", a.Frontmatter.SupersededBy, wantTarget)
	}

	brokenBody := &ADR{Title: "Broken", Body: "See [gone](adr://" + unknownID + "/gone.md).\n"}
	unresolved = RelativizeReferences(brokenBody, lookup, bodylinks.Adapter{})
	if !errors.Is(unresolved.Err(), ErrUnresolvedBodyLink) {
		t.Fatalf("Err = %v, want ErrUnresolvedBodyLink", unresolved.Err())
	}
	if len(unresolved.BodyLinks) != 1 || !strings.Contains(unresolved.BodyLinks[0], unknownID) {
		t.Fatalf("unresolved body links = %v, want the unknown destination", unresolved.BodyLinks)
	}
	if !strings.Contains(brokenBody.Body, "adr://"+unknownID+"/gone.md") {
		t.Errorf("body = %q, want the unresolved link left in place", brokenBody.Body)
	}
	if err := NormalizeReferences(brokenBody, lookup, bodylinks.Adapter{}); !errors.Is(err, ErrUnresolvedBodyLink) {
		t.Fatalf("NormalizeReferences err = %v, want ErrUnresolvedBodyLink", err)
	}

	brokenSupersession := &ADR{Frontmatter: Frontmatter{SupersededBy: "adr://" + unknownID + "/gone.md"}}
	unresolved = RelativizeReferences(brokenSupersession, lookup, bodylinks.Adapter{})
	if !errors.Is(unresolved.Err(), ErrUnresolvedSupersededBy) {
		t.Fatalf("Err = %v, want ErrUnresolvedSupersededBy", unresolved.Err())
	}
	if unresolved.SupersededBy != brokenSupersession.Frontmatter.SupersededBy {
		t.Errorf("unresolved supersededBy = %q, want the original value", unresolved.SupersededBy)
	}
	if err := NormalizeReferences(brokenSupersession, lookup, bodylinks.Adapter{}); !errors.Is(err, ErrUnresolvedSupersededBy) {
		t.Fatalf("NormalizeReferences err = %v, want ErrUnresolvedSupersededBy", err)
	}
}
