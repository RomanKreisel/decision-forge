package tools

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"uuid"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/ai/agent"
	"github.com/romankreisel/decision-forge/pkg/changes"
	"github.com/romankreisel/decision-forge/pkg/config"
)

func toolRepo(t *testing.T) (*adrstore.FSAdrRepository, string) {
	t.Helper()
	dir := t.TempDir()
	repo := adrstore.NewFSAdrRepository(dir)
	a := &adr.ADR{
		Frontmatter: adr.Frontmatter{
			ID:     "11111111-1111-4111-8111-111111111111",
			Status: "proposed",
			Date:   "2026-01-01",
			DecisionMakers: []adr.RoleMember{
				{Name: "Roman", Email: "mail@example.com"},
			},
		},
		Title: "Existing",
		Body:  "## Context\n\nOld.\n",
	}
	if _, err := repo.Create(a); err != nil {
		t.Fatal(err)
	}
	return repo, dir
}

func newEditTool(t *testing.T, repo *adrstore.FSAdrRepository, name string) (agent.Tool, *changes.Store) {
	t.Helper()
	root := filepath.Dir(repo.Dir())
	store := changes.NewStore(root)
	registry := NewRegistry(Deps{
		Repo:        func() (*adrstore.FSAdrRepository, error) { return repo, nil },
		Config:      func() (*config.Config, error) { return nil, nil },
		ProjectRoot: func() (string, error) { return root, nil },
		Changes:     store,
		Targets:     changes.NewRepositoryTargets(repo, nil),
		Run:         RunInfo{Mode: "edit"},
		NewUUID:     func() string { return uuid.New().String() },
	})
	tool, ok := registry.Get(Namespace + name)
	if !ok {
		t.Fatalf("%s is not registered in edit mode", name)
	}
	return tool, store
}

func runToolJSON(t *testing.T, tool agent.Tool, args map[string]any) agent.ToolResult {
	t.Helper()
	encoded, err := json.Marshal(args)
	if err != nil {
		t.Fatalf("marshal args: %v", err)
	}
	result, err := tool.Run(context.Background(), string(encoded))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return result
}

func TestUpdateAdrRejectsSummaryOnlyCall(t *testing.T) {
	repo, _ := toolRepo(t)
	tool, store := newEditTool(t, repo, "update_adr")
	encoded, err := json.Marshal(map[string]any{
		"reference": "11111111-1111-4111-8111-111111111111",
		"summary":   "Merge the other record",
	})
	if err != nil {
		t.Fatalf("marshal args: %v", err)
	}
	if _, err := tool.Run(context.Background(), string(encoded)); err == nil ||
		!strings.Contains(err.Error(), "needs at least one changed field") ||
		!strings.Contains(err.Error(), "complete Markdown body") {
		t.Fatalf("update error = %v, want the no-field guidance and body instruction", err)
	}
	if groups, listErr := store.ListGroups(); listErr != nil || len(groups) != 0 {
		t.Fatalf("groups = %+v, err = %v; want no recorded change", groups, listErr)
	}
}

func TestUpdateAdrRejectsWhitespaceOnlyBodyWithoutWriting(t *testing.T) {
	repo, _ := toolRepo(t)
	tool, store := newEditTool(t, repo, "update_adr")
	before, _, err := repo.GetByUUID("11111111-1111-4111-8111-111111111111")
	if err != nil {
		t.Fatalf("get current ADR: %v", err)
	}
	encoded, err := json.Marshal(map[string]any{
		"reference": "11111111-1111-4111-8111-111111111111",
		"body":      "  \n\t\n",
		"summary":   "Attempt to wipe the body",
	})
	if err != nil {
		t.Fatalf("marshal args: %v", err)
	}
	if _, err := tool.Run(context.Background(), string(encoded)); err == nil ||
		!strings.Contains(err.Error(), "whitespace-only") {
		t.Fatalf("update error = %v, want a whitespace-only body refusal", err)
	}
	after, _, err := repo.GetByUUID("11111111-1111-4111-8111-111111111111")
	if err != nil {
		t.Fatalf("get ADR after rejected update: %v", err)
	}
	if after.Body != before.Body {
		t.Fatalf("body changed from %q to %q after rejected update", before.Body, after.Body)
	}
	if groups, listErr := store.ListGroups(); listErr != nil || len(groups) != 0 {
		t.Fatalf("groups = %+v, err = %v; want no recorded change", groups, listErr)
	}
}

func TestUpdateAdrRejectsUnchangedBody(t *testing.T) {
	repo, _ := toolRepo(t)
	tool, store := newEditTool(t, repo, "update_adr")
	current, _, err := repo.GetByUUID("11111111-1111-4111-8111-111111111111")
	if err != nil {
		t.Fatalf("get current ADR: %v", err)
	}
	encoded, err := json.Marshal(map[string]any{
		"reference": current.Frontmatter.ID,
		"body":      current.Body,
		"summary":   "Rewrite the same body",
	})
	if err != nil {
		t.Fatalf("marshal args: %v", err)
	}
	if _, err := tool.Run(context.Background(), string(encoded)); err == nil ||
		!strings.Contains(err.Error(), "nothing changed") ||
		!strings.Contains(err.Error(), "complete Markdown body") {
		t.Fatalf("update error = %v, want the unchanged-content guidance", err)
	}
	if groups, listErr := store.ListGroups(); listErr != nil || len(groups) != 0 {
		t.Fatalf("groups = %+v, err = %v; want no recorded change", groups, listErr)
	}
}

// TestUpdateAdrToolWritesOneAdr pins the singular update contract: one tool
// call touches one file and records one pending group.
func TestUpdateAdrToolWritesOneAdr(t *testing.T) {
	repo, _ := toolRepo(t)
	tool, store := newEditTool(t, repo, "update_adr")
	result := runToolJSON(t, tool, map[string]any{
		"reference": "11111111-1111-4111-8111-111111111111",
		"title":     "Renamed",
		"body":      "## Context\n\nNew.\n",
		"summary":   "Rename the existing decision",
	})
	if !strings.Contains(result.Content, "Applied change group") {
		t.Errorf("result = %q, want an applied-change recap", result.Content)
	}
	if result.Target == nil || result.Target.Kind != "update" || result.Target.Reference == "" {
		t.Errorf("target = %+v, want the updated ADR", result.Target)
	}
	updated, _, err := repo.GetByUUID("11111111-1111-4111-8111-111111111111")
	if err != nil {
		t.Fatalf("get updated ADR: %v", err)
	}
	if updated.Title != "Renamed" {
		t.Errorf("title = %q, want the immediate update", updated.Title)
	}
	groups, err := store.ListGroups()
	if err != nil {
		t.Fatalf("ListGroups: %v", err)
	}
	if len(groups) != 1 || len(groups[0].RecordIDs) != 1 {
		t.Fatalf("groups = %+v, want one group with one record", groups)
	}
	record, _, err := store.FindRecord(groups[0].RecordIDs[0])
	if err != nil {
		t.Fatalf("FindRecord: %v", err)
	}
	if record.Operation != changes.OpUpdate || !record.Pending() || !record.Applied {
		t.Errorf("record = %+v, want one applied pending update", record)
	}
}

func TestUpdateAdrToolUnsupersedesAndClearsFields(t *testing.T) {
	repo, _ := toolRepo(t)
	tool, _ := newEditTool(t, repo, "update_adr")
	const firstID = "11111111-1111-4111-8111-111111111111"
	const targetID = "22222222-2222-4222-8222-222222222222"
	target := &adr.ADR{
		Frontmatter: adr.Frontmatter{
			ID:     targetID,
			Status: "accepted",
			Date:   "2026-01-02",
			DecisionMakers: []adr.RoleMember{
				{Name: "Roman", Email: "mail@example.com"},
			},
		},
		Title: "Replacement decision",
		Body:  "## Context\n\nReplacement.\n",
	}
	if _, err := repo.Create(target); err != nil {
		t.Fatalf("create target: %v", err)
	}
	first, et, err := repo.GetByUUID(firstID)
	if err != nil {
		t.Fatalf("get first: %v", err)
	}
	first.Frontmatter.Status = "superseded"
	first.Frontmatter.SupersededBy = adr.CanonicalFilename(target)
	first.Frontmatter.Notes = "old notes"
	if _, _, err := repo.Update(firstID, first, et); err != nil {
		t.Fatalf("mark superseded: %v", err)
	}

	runToolJSON(t, tool, map[string]any{
		"reference":    firstID,
		"status":       "accepted",
		"supersededBy": "",
		"notes":        "",
		"summary":      "Un-supersede the decision and clear the stale fields",
	})

	updated, _, err := repo.GetByUUID(firstID)
	if err != nil {
		t.Fatalf("get updated ADR: %v", err)
	}
	if updated.Frontmatter.Status != "accepted" {
		t.Errorf("status = %q, want accepted", updated.Frontmatter.Status)
	}
	if updated.Frontmatter.SupersededBy != "" {
		t.Errorf("supersededBy = %q, want empty", updated.Frontmatter.SupersededBy)
	}
	if updated.Frontmatter.Notes != "" {
		t.Errorf("notes = %q, want empty", updated.Frontmatter.Notes)
	}
}

func TestUpdateAdrToolEditsSupersededRecordWithoutChangingPointer(t *testing.T) {
	repo, _ := toolRepo(t)
	tool, _ := newEditTool(t, repo, "update_adr")
	const firstID = "11111111-1111-4111-8111-111111111111"
	const targetID = "22222222-2222-4222-8222-222222222222"
	target := &adr.ADR{
		Frontmatter: adr.Frontmatter{
			ID:     targetID,
			Status: "accepted",
			Date:   "2026-01-02",
			DecisionMakers: []adr.RoleMember{
				{Name: "Roman", Email: "mail@example.com"},
			},
		},
		Title: "Replacement decision",
		Body:  "## Context\n\nReplacement.\n",
	}
	if _, err := repo.Create(target); err != nil {
		t.Fatalf("create target: %v", err)
	}
	first, et, err := repo.GetByUUID(firstID)
	if err != nil {
		t.Fatalf("get first: %v", err)
	}
	first.Frontmatter.Status = "superseded"
	first.Frontmatter.SupersededBy = adr.CanonicalFilename(target)
	if _, _, err := repo.Update(firstID, first, et); err != nil {
		t.Fatalf("mark superseded: %v", err)
	}

	runToolJSON(t, tool, map[string]any{
		"reference": firstID,
		"body":      "## Context\n\nRepaired link only.\n",
		"summary":   "Repair the superseded record body",
	})

	updated, _, err := repo.GetByUUID(firstID)
	if err != nil {
		t.Fatalf("get updated ADR: %v", err)
	}
	if updated.Frontmatter.Status != "superseded" {
		t.Errorf("status = %q, want superseded", updated.Frontmatter.Status)
	}
	if updated.Frontmatter.SupersededBy != adr.CanonicalFilename(target) {
		t.Errorf("supersededBy = %q, want the preserved pointer", updated.Frontmatter.SupersededBy)
	}
	if !strings.Contains(updated.Body, "Repaired link only") {
		t.Errorf("body was not updated: %q", updated.Body)
	}
}

func TestUpdateAdrToolSetsSupersededStatusWithExistingSuccessor(t *testing.T) {
	repo, _ := toolRepo(t)
	tool, _ := newEditTool(t, repo, "update_adr")
	const firstID = "11111111-1111-4111-8111-111111111111"
	const successorID = "22222222-2222-4222-8222-222222222222"
	successor := &adr.ADR{
		Frontmatter: adr.Frontmatter{
			ID: successorID, Status: "accepted", Date: "2026-01-02",
			DecisionMakers: []adr.RoleMember{{Name: "Roman", Email: "mail@example.com"}},
		},
		Title: "Successor decision",
		Body:  "## Context\n\nSuccessor.\n",
	}
	if _, err := repo.Create(successor); err != nil {
		t.Fatalf("create successor: %v", err)
	}
	runToolJSON(t, tool, map[string]any{
		"reference":    firstID,
		"status":       "superseded",
		"supersededBy": adr.CanonicalFilename(successor),
		"summary":      "Mark the decision superseded by an existing record",
	})
	updated, _, err := repo.GetByUUID(firstID)
	if err != nil {
		t.Fatalf("get updated ADR: %v", err)
	}
	if updated.Frontmatter.Status != "superseded" {
		t.Errorf("status = %q, want superseded", updated.Frontmatter.Status)
	}
	if updated.Frontmatter.SupersededBy != adr.CanonicalFilename(successor) {
		t.Errorf("supersededBy = %q, want the successor", updated.Frontmatter.SupersededBy)
	}
}

func TestUpdateAdrToolRequiresSuccessorForSupersededStatus(t *testing.T) {
	repo, _ := toolRepo(t)
	tool, _ := newEditTool(t, repo, "update_adr")
	encoded, _ := json.Marshal(map[string]any{
		"reference": "11111111-1111-4111-8111-111111111111",
		"status":    "superseded",
		"summary":   "Supersede without naming a successor",
	})
	if _, err := tool.Run(context.Background(), string(encoded)); err == nil ||
		!strings.Contains(err.Error(), "requires supersededBy") {
		t.Fatalf("supersede status error = %v, want a required-successor error", err)
	}
}

func TestUpdateAdrToolClearsStalePointerWhenReverting(t *testing.T) {
	repo, _ := toolRepo(t)
	tool, _ := newEditTool(t, repo, "update_adr")
	const firstID = "11111111-1111-4111-8111-111111111111"
	const successorID = "22222222-2222-4222-8222-222222222222"
	successor := &adr.ADR{
		Frontmatter: adr.Frontmatter{
			ID: successorID, Status: "accepted", Date: "2026-01-02",
			DecisionMakers: []adr.RoleMember{{Name: "Roman", Email: "mail@example.com"}},
		},
		Title: "Successor decision",
		Body:  "## Context\n\nSuccessor.\n",
	}
	if _, err := repo.Create(successor); err != nil {
		t.Fatalf("create successor: %v", err)
	}
	first, et, err := repo.GetByUUID(firstID)
	if err != nil {
		t.Fatalf("get first: %v", err)
	}
	first.Frontmatter.Status = "superseded"
	first.Frontmatter.SupersededBy = adr.CanonicalFilename(successor)
	if _, _, err := repo.Update(firstID, first, et); err != nil {
		t.Fatalf("mark superseded: %v", err)
	}

	// A stale pointer copied from the current frontmatter must not block the
	// revert; the tool clears it silently.
	runToolJSON(t, tool, map[string]any{
		"reference":    firstID,
		"status":       "accepted",
		"supersededBy": adr.CanonicalFilename(successor),
		"summary":      "Revert the decision to accepted",
	})
	updated, _, err := repo.GetByUUID(firstID)
	if err != nil {
		t.Fatalf("get updated ADR: %v", err)
	}
	if updated.Frontmatter.Status != "accepted" {
		t.Errorf("status = %q, want accepted", updated.Frontmatter.Status)
	}
	if updated.Frontmatter.SupersededBy != "" {
		t.Errorf("supersededBy = %q, want cleared", updated.Frontmatter.SupersededBy)
	}
}

func TestUpdateAdrToolRejectsSelfSupersession(t *testing.T) {
	repo, _ := toolRepo(t)
	tool, _ := newEditTool(t, repo, "update_adr")
	encoded, _ := json.Marshal(map[string]any{
		"reference":    "11111111-1111-4111-8111-111111111111",
		"status":       "superseded",
		"supersededBy": "11111111-1111-4111-8111-111111111111",
		"summary":      "Point the decision at itself",
	})
	if _, err := tool.Run(context.Background(), string(encoded)); err == nil ||
		!strings.Contains(err.Error(), "cannot point to the ADR itself") {
		t.Fatalf("self supersession error = %v, want a self-reference error", err)
	}
}

func TestUpdateAdrToolRejectsSupersessionCycle(t *testing.T) {
	repo, _ := toolRepo(t)
	tool, _ := newEditTool(t, repo, "update_adr")
	const firstID = "11111111-1111-4111-8111-111111111111"
	const secondID = "22222222-2222-4222-8222-222222222222"
	second := &adr.ADR{
		Frontmatter: adr.Frontmatter{
			ID: secondID, Status: "superseded", SupersededBy: "existing_11111111-1111-4111-8111-111111111111.md",
			Date:           "2026-01-02",
			DecisionMakers: []adr.RoleMember{{Name: "Roman", Email: "mail@example.com"}},
		},
		Title: "Second decision",
		Body:  "## Context\n\nSecond.\n",
	}
	if _, err := repo.Create(second); err != nil {
		t.Fatalf("create second: %v", err)
	}
	encoded, _ := json.Marshal(map[string]any{
		"reference":    firstID,
		"status":       "superseded",
		"supersededBy": adr.CanonicalFilename(second),
		"summary":      "Close a supersession loop",
	})
	if _, err := tool.Run(context.Background(), string(encoded)); err == nil ||
		!strings.Contains(err.Error(), "supersession cycle") {
		t.Fatalf("cycle error = %v, want a cycle error", err)
	}
}

func TestCreateAdrToolCreatesOneAdr(t *testing.T) {
	repo, _ := toolRepo(t)
	tool, store := newEditTool(t, repo, "create_adr")
	createID := "22222222-2222-4222-8222-222222222222"
	runToolJSON(t, tool, map[string]any{
		"id":      createID,
		"title":   "Also New",
		"status":  "proposed",
		"body":    "## Context\n\nCreated.\n",
		"summary": "Create one new decision",
		"decision-makers": []map[string]any{
			{"name": "A", "email": "a@example.com"},
		},
	})
	created, _, err := repo.GetByUUID(createID)
	if err != nil {
		t.Fatalf("get created ADR: %v", err)
	}
	if created.Title != "Also New" {
		t.Errorf("created title = %q", created.Title)
	}
	groups, err := store.ListGroups()
	if err != nil {
		t.Fatalf("ListGroups: %v", err)
	}
	if len(groups) != 1 || len(groups[0].RecordIDs) != 1 {
		t.Fatalf("groups = %+v, want one group with one record", groups)
	}
	record, _, err := store.FindRecord(groups[0].RecordIDs[0])
	if err != nil {
		t.Fatalf("FindRecord: %v", err)
	}
	if record.Operation != changes.OpCreate {
		t.Errorf("operation = %q, want create", record.Operation)
	}
}

func TestSupersedeAdrToolWritesReplacementAndOldStatusInOneGroup(t *testing.T) {
	repo, _ := toolRepo(t)
	tool, store := newEditTool(t, repo, "supersede_adr")
	newID := "88888888-8888-4888-8888-888888888888"
	runToolJSON(t, tool, map[string]any{
		"reference": "11111111-1111-4111-8111-111111111111",
		"id":        newID,
		"title":     "Replacement decision",
		"status":    "accepted",
		"body":      "## Context\n\nReplacement.\n",
		"summary":   "Supersede the existing decision",
		"decision-makers": []map[string]any{
			{"name": "A", "email": "a@example.com"},
		},
	})
	replacement, _, err := repo.GetByUUID(newID)
	if err != nil {
		t.Fatalf("get replacement ADR: %v", err)
	}
	if replacement.Title != "Replacement decision" {
		t.Errorf("replacement title = %q", replacement.Title)
	}
	old, _, err := repo.GetByUUID("11111111-1111-4111-8111-111111111111")
	if err != nil {
		t.Fatalf("get old ADR: %v", err)
	}
	if old.Frontmatter.Status != "superseded" || old.Frontmatter.SupersededBy != adr.CanonicalFilename(replacement) {
		t.Errorf("old frontmatter = %+v, want superseded by the replacement", old.Frontmatter)
	}
	groups, err := store.ListGroups()
	if err != nil {
		t.Fatalf("ListGroups: %v", err)
	}
	if len(groups) != 1 || len(groups[0].RecordIDs) != 2 {
		t.Fatalf("groups = %+v, want one group with the create and the status update", groups)
	}
}

func TestCreateAdrToolRejectsCorpusIDCollision(t *testing.T) {
	repo, _ := toolRepo(t)
	tool, _ := newEditTool(t, repo, "create_adr")
	encoded, _ := json.Marshal(map[string]any{
		"id":      "11111111-1111-4111-8111-111111111111",
		"title":   "Collision",
		"status":  "proposed",
		"body":    "## Context\n\nX.\n",
		"summary": "collision",
		"decision-makers": []map[string]any{
			{"name": "A", "email": "a@example.com"},
		},
	})
	if _, err := tool.Run(context.Background(), string(encoded)); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("corpus id collision error = %v", err)
	}
}

func TestLegacyChangeAdrsToolIsNotRegistered(t *testing.T) {
	repo, _ := toolRepo(t)
	root := filepath.Dir(repo.Dir())
	registry := NewRegistry(Deps{
		Repo:    func() (*adrstore.FSAdrRepository, error) { return repo, nil },
		Changes: changes.NewStore(root),
		Targets: changes.NewRepositoryTargets(repo, nil),
		Run:     RunInfo{Mode: "edit"},
	})
	if registry.Has(Namespace + "change_adrs") {
		t.Fatal("the legacy batch tool must not be registered")
	}
	for _, name := range []string{"create_adr", "update_adr", "supersede_adr", "delete_adr", "change_template"} {
		if !registry.Has(Namespace + name) {
			t.Errorf("%s is not registered in edit mode", name)
		}
	}
}

func TestDeleteAdrToolRecordsFullRemovalAndUndo(t *testing.T) {
	repo, _ := toolRepo(t)
	root := filepath.Dir(repo.Dir())
	store := changes.NewStore(root)
	targets := changes.NewRepositoryTargets(repo, nil)
	registry := NewRegistry(Deps{
		Repo:        func() (*adrstore.FSAdrRepository, error) { return repo, nil },
		Config:      func() (*config.Config, error) { return nil, nil },
		ProjectRoot: func() (string, error) { return root, nil },
		Changes:     store,
		Targets:     targets,
		Run:         RunInfo{Mode: "edit"},
		NewUUID:     func() string { return uuid.New().String() },
	})
	tool, ok := registry.Get(Namespace + "delete_adr")
	if !ok {
		t.Fatal("delete_adr is not registered in edit mode")
	}
	uuidValue := "11111111-1111-4111-8111-111111111111"
	path, err := repo.FilePath(uuidValue)
	if err != nil {
		t.Fatalf("FilePath: %v", err)
	}
	preBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read seeded ADR: %v", err)
	}

	args, _ := json.Marshal(map[string]any{
		"reference": uuidValue,
		"summary":   "Delete the existing decision",
	})
	result, err := tool.Run(context.Background(), string(args))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(result.Content, "Applied change group") {
		t.Errorf("result = %q, want an applied-change recap", result.Content)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted ADR still exists or stat failed: %v", err)
	}

	groups, err := store.ListGroups()
	if err != nil {
		t.Fatalf("ListGroups: %v", err)
	}
	if len(groups) != 1 || len(groups[0].RecordIDs) != 1 {
		t.Fatalf("groups = %+v, want one group with one record", groups)
	}
	record, _, err := store.FindRecord(groups[0].RecordIDs[0])
	if err != nil {
		t.Fatalf("FindRecord: %v", err)
	}
	if record.Operation != changes.OpDelete {
		t.Errorf("operation = %q, want %q", record.Operation, changes.OpDelete)
	}
	if record.PreContent != string(preBytes) || record.PostContent != "" {
		t.Errorf("record content does not describe a full removal")
	}
	if record.Added != 0 || record.Removed == 0 {
		t.Errorf("stats = +%d/-%d, want a pure removal", record.Added, record.Removed)
	}
	if !strings.Contains(record.Diff, "-# Existing") || !strings.Contains(record.Diff, "-## Context") {
		t.Errorf("diff does not show the removed file:\n%s", record.Diff)
	}
	if len(record.Blocks) != 1 || record.Blocks[0].NewText != "" || !strings.Contains(record.Blocks[0].OldText, "# Existing") {
		t.Errorf("blocks = %+v, want one full-file removal block", record.Blocks)
	}

	chain, err := store.GetChain(record.ChainID)
	if err != nil {
		t.Fatalf("GetChain: %v", err)
	}
	if _, err := store.Reconcile(chain.ID, "", false); err != nil {
		t.Fatalf("Reconcile after delete: %v", err)
	}
	if _, err := store.Revert(record.ID, targets); err != nil {
		t.Fatalf("Revert: %v", err)
	}
	restored, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read restored ADR: %v", err)
	}
	if string(restored) != string(preBytes) {
		t.Errorf("restored bytes differ:\nwant %q\ngot  %q", preBytes, restored)
	}
	if _, _, err := store.FindRecord(record.ID); !errors.Is(err, changes.ErrNotFound) {
		t.Errorf("record after revert = %v, want ErrNotFound", err)
	}
}

func TestDeleteAdrToolRefusesWhenInboundReferencesExist(t *testing.T) {
	repo, _ := toolRepo(t)
	tool, _ := newEditTool(t, repo, "delete_adr")
	const firstID = "11111111-1111-4111-8111-111111111111"
	first, _, err := repo.GetByUUID(firstID)
	if err != nil {
		t.Fatalf("get first: %v", err)
	}
	referrer := &adr.ADR{
		Frontmatter: adr.Frontmatter{
			ID:     "22222222-2222-4222-8222-222222222222",
			Status: "accepted",
			Date:   "2026-01-02",
			DecisionMakers: []adr.RoleMember{
				{Name: "Roman", Email: "mail@example.com"},
			},
		},
		Title: "Referrer decision",
		Body:  "## Context\n\nSee [Existing](" + adr.CanonicalFilename(first) + ").\n",
	}
	if _, err := repo.Create(referrer); err != nil {
		t.Fatalf("create referrer: %v", err)
	}
	encoded, _ := json.Marshal(map[string]any{
		"reference": firstID,
		"summary":   "Delete the referenced decision",
	})
	if _, err := tool.Run(context.Background(), string(encoded)); err == nil || !strings.Contains(err.Error(), "Referrer decision") {
		t.Fatalf("delete error = %v, want the inbound referrer named", err)
	}
	if _, _, err := repo.GetByUUID(firstID); err != nil {
		t.Fatalf("referenced ADR was deleted: %v", err)
	}
}

// TestReadModeRegistersNoWriteTool pins D12's server-side gate.
func TestReadModeRegistersNoWriteTool(t *testing.T) {
	repo, _ := toolRepo(t)
	root := filepath.Dir(repo.Dir())
	registry := NewRegistry(Deps{
		Repo:    func() (*adrstore.FSAdrRepository, error) { return repo, nil },
		Changes: changes.NewStore(root),
		Targets: changes.NewRepositoryTargets(repo, nil),
		Run:     RunInfo{Mode: "read"},
	})
	for _, name := range []string{"create_adr", "update_adr", "supersede_adr", "delete_adr", "change_template"} {
		if registry.Has(Namespace + name) {
			t.Errorf("%s must not be registered in read mode", name)
		}
	}
}

// TestNoProposalToolIsRegistered pins D11: the proposal vocabulary is gone.
func TestNoProposalToolIsRegistered(t *testing.T) {
	repo, _ := toolRepo(t)
	registry := NewRegistry(Deps{
		Repo:    func() (*adrstore.FSAdrRepository, error) { return repo, nil },
		Changes: changes.NewStore(filepath.Dir(repo.Dir())),
		Targets: changes.NewRepositoryTargets(repo, nil),
		Run:     RunInfo{Mode: "edit"},
	})
	for _, name := range registry.Names() {
		if strings.Contains(name, "propose_") {
			t.Errorf("proposal tool %q is still registered", name)
		}
	}
}
