package ops

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/api"
)

func TestValidationWritesUseMetadataSnapshotWithoutFullScan(t *testing.T) {
	root, adrDir := setupProject(t)
	const (
		idA     = "11111111-1111-4111-8111-111111111111"
		idB     = "22222222-2222-4222-8222-222222222222"
		idDraft = "33333333-3333-4333-8333-333333333333"
	)
	pathA := filepath.Join(adrDir, "original-target_"+idA+".md")
	pathB := filepath.Join(adrDir, "other-decision_"+idB+".md")
	writeLabeledADR(t, adrDir, filepath.Base(pathA), idA, "Original Target", "accepted", "  - Data\n", "Original body.")
	writeLabeledADR(t, adrDir, filepath.Base(pathB), idB, "Other Decision", "accepted", "  - Data\n", "Other body.")

	handler := NewAPIHandler(adrstore.NewFSAdrRepository(adrDir), WithProjectConfig(root))
	ctx := context.Background()
	if _, err := handler.ListAdrs(ctx, &api.ListAdrsInput{}); err != nil {
		t.Fatalf("warm ListAdrs: %v", err)
	}

	// Externally change B's title without invalidating the snapshot. A full
	// body scan would see this title and reject both drafts below.
	external := strings.Replace(string(mustReadFile(t, pathB)), "# Other Decision", "# Incoming Title", 1)
	if err := os.WriteFile(pathB, []byte(external), 0o644); err != nil {
		t.Fatal(err)
	}

	repo, err := handler.projectRepo()
	if err != nil {
		t.Fatal(err)
	}
	draftDoc := &adr.ADR{
		Frontmatter: adr.Frontmatter{ID: idDraft, Status: "proposed", Date: "2026-01-01"},
		Title:       "Incoming Title",
		Body:        "See [target](adr://" + idA + "/original-target.md).\n",
	}
	if err := handler.relativizeDraft(repo, draftDoc); err != nil {
		t.Fatalf("relativizeDraft: %v", err)
	}
	wantLink := "original-target_" + idA + ".md"
	if !strings.Contains(draftDoc.Body, "]("+wantLink+")") {
		t.Fatalf("relativized body = %q, want cached slug link %q", draftDoc.Body, wantLink)
	}

	validateInput := &api.ValidateAdrInput{Body: api.ADRBody{
		ID: idDraft, Title: "Incoming Title", Status: "proposed", Date: "2026-01-01",
		DecisionMakers: []api.RoleMemberBody{{Name: "Example", Email: "example@example.com"}},
		Body:           "## Context\n\nSee [target](adr://" + idA + "/original-target.md).\n",
	}}
	validated, err := handler.ValidateAdr(ctx, validateInput)
	if err != nil {
		t.Fatalf("ValidateAdr: %v", err)
	}
	for _, f := range validated.Body {
		if f.Code == "duplicateTitle" {
			t.Fatalf("ValidateAdr saw externally edited title through a full scan: %+v", validated.Body)
		}
	}

	created, err := handler.CreateAdr(ctx, &api.CreateAdrInput{Body: validateInput.Body})
	if err != nil {
		t.Fatalf("CreateAdr used full scan duplicate detection?: %v", err)
	}
	if created.Body.ID != idDraft {
		t.Fatalf("created id = %q, want %q", created.Body.ID, idDraft)
	}

	// Update must also use the cached metadata for duplicate checks and only
	// read the target ADR for its ETag/shape.
	// Externally change B's title again without invalidating the snapshot; a
	// full scan would reject the update draft below as a duplicate title.
	updatedExternal := strings.Replace(string(mustReadFile(t, pathB)), "# Incoming Title", "# Updated Collision", 1)
	if err := os.WriteFile(pathB, []byte(updatedExternal), 0o644); err != nil {
		t.Fatal(err)
	}
	current, err := handler.GetAdr(ctx, &api.GetAdrInput{AdrUUID: idA})
	if err != nil {
		t.Fatalf("GetAdr target: %v", err)
	}
	updated, err := handler.UpdateAdr(ctx, &api.UpdateAdrInput{
		AdrUUID: idA,
		IfMatch: current.ETag,
		Body: api.ADRBody{
			ID: idA, Title: "Updated Collision", Status: "accepted", Date: "2026-01-01",
			DecisionMakers: []api.RoleMemberBody{{Name: "Example", Email: "example@example.com"}},
			Body:           "## Context\n\nUpdated.\n",
		},
	})
	if err != nil {
		t.Fatalf("UpdateAdr used full scan duplicate detection?: %v", err)
	}
	if _, err := handler.DeleteAdr(ctx, &api.DeleteAdrInput{AdrUUID: idA, IfMatch: updated.ETag}); err != nil {
		t.Fatalf("DeleteAdr: %v", err)
	}
	draftCurrent, err := handler.GetAdr(ctx, &api.GetAdrInput{AdrUUID: idDraft})
	if err == nil {
		if _, err := handler.DeleteAdr(ctx, &api.DeleteAdrInput{AdrUUID: idDraft, IfMatch: draftCurrent.ETag}); err != nil {
			t.Fatalf("DeleteAdr draft: %v", err)
		}
	}
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}
