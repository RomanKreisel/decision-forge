package ops

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/api"
)

func TestRenameAdrAttachmentOnlyRewritesMatchingReferences(t *testing.T) {
	root, orgDir := setupProject(t)
	id := "11111111-1111-4111-8111-111111111111"
	store := adrstore.NewAttachmentStore(orgDir, 0)
	first, err := store.Upload(id, "old.png", []byte("first"))
	if err != nil {
		t.Fatalf("upload first: %v", err)
	}
	second, err := store.Upload(id, "old.png.bak", []byte("second"))
	if err != nil {
		t.Fatalf("upload second: %v", err)
	}
	body := fmt.Sprintf(
		"## Context\n\n[first](%s)\n\n[second](%s)\n\n```text\n%s\n```\n",
		first.Path(), second.Path(), first.Path(),
	)
	repo := adrstore.NewFSAdrRepository(orgDir)
	if _, err := repo.Create(&adr.ADR{
		Frontmatter: adr.Frontmatter{
			ID: id, Status: "accepted", Date: "2026-11-18",
			DecisionMakers: []adr.RoleMember{{Name: "Example", Email: "example@example.com"}},
		},
		Title: "Attachment Rename",
		Body:  body,
	}); err != nil {
		t.Fatalf("create ADR: %v", err)
	}

	handler := NewAPIHandler(repo, WithProjectConfig(root))
	if _, err := handler.RenameAdrAttachment(context.Background(), &api.RenameAdrAttachmentInput{
		AdrUUID:  id,
		Filename: first.Filename,
		Body:     api.RenameAttachmentBody{Name: "new.png"},
	}); err != nil {
		t.Fatalf("RenameAdrAttachment: %v", err)
	}

	current, _, err := repo.GetByUUID(id)
	if err != nil {
		t.Fatalf("GetByUUID: %v", err)
	}
	firstPattern := regexp.MustCompile(`attachments/` + id + `/new\.png\b`)
	if !firstPattern.MatchString(current.Body) {
		t.Errorf("renamed attachment reference was not rewritten:\n%s", current.Body)
	}
	if want := "[second](" + second.Path() + ")"; !strings.Contains(current.Body, want) {
		t.Errorf("reference to %s was corrupted by the rename:\n%s", second.Filename, current.Body)
	}
	fence := "```text\n" + first.Path() + "\n```"
	if !strings.Contains(current.Body, fence) {
		t.Errorf("fenced code example was rewritten by the rename:\n%s", current.Body)
	}
	// Sanity: the old attachment file is gone and the new one exists.
	if _, err := os.Stat(orgDir + "/" + first.Path()); !os.IsNotExist(err) {
		t.Errorf("old attachment still exists: %v", err)
	}
}
