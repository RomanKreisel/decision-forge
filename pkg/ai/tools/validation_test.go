package tools

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"uuid"

	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/changes"
	"github.com/romankreisel/decision-forge/pkg/config"
)

func writeToolDeps(
	t *testing.T,
	repo *adrstore.FSAdrRepository,
	cfg *config.Config,
	attachments func() (*adrstore.AttachmentStore, error),
) (Deps, *changes.Store) {
	t.Helper()
	root := filepath.Dir(repo.Dir())
	store := changes.NewStore(root)
	return Deps{
		Repo:        func() (*adrstore.FSAdrRepository, error) { return repo, nil },
		Attachments: attachments,
		Config:      func() (*config.Config, error) { return cfg, nil },
		ProjectRoot: func() (string, error) { return root, nil },
		Changes:     store,
		Targets:     changes.NewRepositoryTargets(repo, nil),
		Run:         RunInfo{Mode: "edit"},
		NewUUID:     func() string { return uuid.New().String() },
	}, store
}

func TestUpdateAdrToolRefusesLabelsOutsideProjectTaxonomy(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"
	repo, _ := toolRepo(t)
	cfg := &config.Config{Version: 1, AdrDir: "docs/adr"}
	cfg.SetLabels([]string{"Security"})
	deps, store := writeToolDeps(t, repo, cfg, nil)
	tool, ok := NewRegistry(deps).Get(Namespace + "update_adr")
	if !ok {
		t.Fatal("update_adr tool is not registered")
	}

	_, err := tool.Run(context.Background(),
		`{"reference":"`+id+`","labels":["Bogus"],"summary":"apply an undefined label"}`)
	if err == nil ||
		!strings.Contains(err.Error(), "unknownLabel") ||
		!strings.Contains(err.Error(), `label "Bogus" is not defined for this project`) {
		t.Fatalf("error = %v, want an unknownLabel validation refusal", err)
	}
	if groups, listErr := store.ListGroups(); listErr != nil || len(groups) != 0 {
		t.Fatalf("groups = %+v, err = %v; want no recorded change", groups, listErr)
	}
	current, _, getErr := repo.GetByUUID(id)
	if getErr != nil {
		t.Fatalf("get ADR: %v", getErr)
	}
	if len(current.Frontmatter.Labels) != 0 {
		t.Fatalf("labels = %v, want unchanged", current.Frontmatter.Labels)
	}
}

func TestUpdateAdrToolChecksProjectAttachmentInventory(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"
	repo, _ := toolRepo(t)
	store := adrstore.NewAttachmentStore(repo.Dir(), 0)
	deps, changesStore := writeToolDeps(t, repo, nil, func() (*adrstore.AttachmentStore, error) { return store, nil })
	tool, ok := NewRegistry(deps).Get(Namespace + "update_adr")
	if !ok {
		t.Fatal("update_adr tool is not registered")
	}

	body := "## Context\n\nSee [missing](attachments/" + id + "/missing.png).\n"
	_, err := tool.Run(context.Background(),
		`{"reference":"`+id+`","body":"`+strings.ReplaceAll(body, "\n", `\n`)+`","summary":"link a missing attachment"}`)
	if err == nil || !strings.Contains(err.Error(), "attachmentTargetNotFound") {
		t.Fatalf("error = %v, want an attachmentTargetNotFound validation refusal", err)
	}
	if groups, listErr := changesStore.ListGroups(); listErr != nil || len(groups) != 0 {
		t.Fatalf("groups = %+v, err = %v; want no recorded change", groups, listErr)
	}
	current, _, getErr := repo.GetByUUID(id)
	if getErr != nil {
		t.Fatalf("get ADR: %v", getErr)
	}
	if strings.Contains(current.Body, "missing.png") {
		t.Fatalf("body = %q, want the refused write not to change the ADR", current.Body)
	}
}
