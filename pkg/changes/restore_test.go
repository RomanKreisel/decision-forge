package changes

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
	"uuid"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/adrtemplate"
)

const (
	mergeSurvivorID  = "55555555-5555-4555-8555-555555555555"
	mergeSuccessorID = "66666666-6666-4666-8666-666666666666"
)

func newRestoreTargets(t *testing.T) (*Store, *RepositoryTargets) {
	t.Helper()
	root := t.TempDir()
	adrDir := filepath.Join(root, "docs", "adr")
	if err := os.MkdirAll(adrDir, 0o755); err != nil {
		t.Fatal(err)
	}
	repo := adrstore.NewFSAdrRepository(adrDir)
	return NewStore(root), NewRepositoryTargets(repo, adrtemplate.NewStore(adrDir, nil))
}

func createRestoreADR(t *testing.T, repo *adrstore.FSAdrRepository, id, title, status, supersededBy, body string) *adr.ADR {
	t.Helper()
	created, err := repo.Create(&adr.ADR{
		Frontmatter: adr.Frontmatter{
			ID: id, Status: status, SupersededBy: supersededBy, Date: "2026-11-01",
			DecisionMakers: []adr.RoleMember{{Name: "A", Email: "a@example.com"}},
		},
		Title: title,
		Body:  body,
	})
	if err != nil {
		t.Fatalf("create ADR %s: %v", id, err)
	}
	return created
}

func restoreADRFiles(t *testing.T, repo *adrstore.FSAdrRepository, id string) (string, string) {
	t.Helper()
	path, err := repo.FilePath(id)
	if err != nil {
		t.Fatalf("FilePath %s: %v", id, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read ADR %s: %v", id, err)
	}
	return filepath.Base(path), string(data)
}

// recordUpdate applies a real ETag-guarded repository update and journals it as
// an agent write so the undo chain sees the same pre/post content.
func recordUpdate(t *testing.T, store *Store, repo *adrstore.FSAdrRepository, id string, mutate func(*adr.ADR)) string {
	t.Helper()
	path, preContent := restoreADRFiles(t, repo, id)
	current, etag, err := repo.GetByUUID(id)
	if err != nil {
		t.Fatalf("GetByUUID %s: %v", id, err)
	}
	mutate(current)
	postBytes, err := adrstore.Marshal(current)
	if err != nil {
		t.Fatalf("marshal ADR %s: %v", id, err)
	}
	record := Record{
		ID: uuid.New().String(), ChainID: ChainID(TargetRef{Target: TargetADR, ADRUUID: id, Path: path}),
		Timestamp: time.Now().UTC(), Operation: OpUpdate, Target: TargetADR, Path: path, ADRUUID: id,
		PreContent: preContent, PostContent: string(postBytes),
		PreETag: string(adr.ComputeETag([]byte(preContent))), PostETag: string(adr.ComputeETag(postBytes)),
	}
	blocks, err := ComputeBlocks(record.Path, record.PreContent, record.PostContent)
	if err != nil {
		t.Fatalf("ComputeBlocks: %v", err)
	}
	record.Blocks = blocks
	record.Diff, record.Added, record.Removed = BuildDiff(record.Path, record.Path, record.PreContent, record.PostContent)
	if err := store.AppendRecord(record); err != nil {
		t.Fatalf("AppendRecord: %v", err)
	}
	if _, _, err := repo.Update(id, current, etag); err != nil {
		t.Fatalf("Update %s: %v", id, err)
	}
	if err := store.MarkApplied(record.ID); err != nil {
		t.Fatalf("MarkApplied: %v", err)
	}
	return record.ID
}

func recordDelete(t *testing.T, store *Store, repo *adrstore.FSAdrRepository, id string) string {
	t.Helper()
	path, preContent := restoreADRFiles(t, repo, id)
	blocks, err := ComputeBlocks(path, preContent, "")
	if err != nil {
		t.Fatalf("ComputeBlocks: %v", err)
	}
	record := Record{
		ID: uuid.New().String(), ChainID: ChainID(TargetRef{Target: TargetADR, ADRUUID: id, Path: path}),
		Timestamp: time.Now().UTC(), Operation: OpDelete, Target: TargetADR, Path: path, ADRUUID: id,
		PreContent: preContent, PreETag: string(adr.ComputeETag([]byte(preContent))), Blocks: blocks,
	}
	record.Diff, record.Added, record.Removed = BuildDiff(record.Path, record.Path, record.PreContent, "")
	if err := store.AppendRecord(record); err != nil {
		t.Fatalf("AppendRecord: %v", err)
	}
	if err := repo.Delete(id, adr.ETag(record.PreETag)); err != nil {
		t.Fatalf("Delete %s: %v", id, err)
	}
	if err := store.MarkApplied(record.ID); err != nil {
		t.Fatalf("MarkApplied: %v", err)
	}
	return record.ID
}

// mergeFixture builds the live failure: a survivor adopts the successor's title
// and clears supersession, then the successor is deleted. The survivor's
// accepted baseline is still the original superseded record.
func mergeFixture(t *testing.T) (*Store, *RepositoryTargets, string, string) {
	t.Helper()
	store, targets := newRestoreTargets(t)
	repo := targets.repo

	successor := createRestoreADR(t, repo, mergeSuccessorID, "Use SQLite for embedded analytics", "accepted", "", "## Context\n\nAnalytics.\n")
	createRestoreADR(t, repo, mergeSurvivorID, "Use SQLite for local storage", "superseded", adr.CanonicalFilename(successor), "## Context\n\nOriginal.\n")

	// Merge the successor's content into the survivor and clear supersession.
	recordUpdate(t, store, repo, mergeSurvivorID, func(a *adr.ADR) {
		a.Frontmatter.Status = "accepted"
		a.Frontmatter.SupersededBy = ""
		a.Body = "## Context\n\nMerged content.\n"
	})
	deleteID := recordDelete(t, store, repo, mergeSuccessorID)
	// Adopt the successor's title now that it is gone.
	recordUpdate(t, store, repo, mergeSurvivorID, func(a *adr.ADR) {
		a.Title = "Use SQLite for embedded analytics"
	})

	chain, err := store.FindChain(TargetRef{Target: TargetADR, ADRUUID: mergeSurvivorID})
	if err != nil || chain == nil {
		t.Fatalf("FindChain survivor: chain=%v err=%v", chain, err)
	}
	return store, targets, chain.Records[0].ID, deleteID
}

func TestDeleteRevertIsBlockedWhileAnotherADRKeepsTheTitle(t *testing.T) {
	store, targets, _, deleteID := mergeFixture(t)

	_, err := store.Revert(deleteID, targets)
	var blocked *BlockedError
	if !errors.As(err, &blocked) {
		t.Fatalf("Revert delete error = %v, want *BlockedError", err)
	}
	if blocked.Reason == "" {
		t.Fatal("BlockedError has no reason")
	}
	if _, _, getErr := targets.repo.GetByUUID(mergeSuccessorID); !errors.Is(getErr, adr.ErrNotFound) {
		t.Fatalf("successor exists after a blocked revert: %v", getErr)
	}
	if chains, err := store.ListChains(); err != nil || len(chains) != 2 {
		t.Fatalf("chains = %d (%v), want both change sets untouched", len(chains), err)
	}
}

func TestRevertAllRestoresTheMergeAndTheDeletedSuccessor(t *testing.T) {
	store, targets, _, _ := mergeFixture(t)

	result, err := store.RevertAll(targets)
	if err != nil {
		t.Fatalf("RevertAll: %v", err)
	}
	if len(result.Reverted) != 2 {
		t.Fatalf("reverted = %v, want survivor and successor", result.Reverted)
	}
	if len(result.Failed) != 0 {
		t.Fatalf("failed = %v, want none", result.Failed)
	}

	survivor, _, err := targets.repo.GetByUUID(mergeSurvivorID)
	if err != nil {
		t.Fatalf("survivor after revert: %v", err)
	}
	if survivor.Title != "Use SQLite for local storage" {
		t.Errorf("survivor title = %q, want the pre-merge title", survivor.Title)
	}
	if survivor.Frontmatter.Status != "superseded" {
		t.Errorf("survivor status = %q, want superseded", survivor.Frontmatter.Status)
	}
	if survivor.Frontmatter.SupersededBy != adr.CanonicalFilename(&adr.ADR{Title: "Use SQLite for embedded analytics", Frontmatter: adr.Frontmatter{ID: mergeSuccessorID}}) {
		t.Errorf("survivor supersededBy = %q, want the restored successor", survivor.Frontmatter.SupersededBy)
	}

	successor, _, err := targets.repo.GetByUUID(mergeSuccessorID)
	if err != nil {
		t.Fatalf("successor after revert: %v", err)
	}
	if successor.Title != "Use SQLite for embedded analytics" {
		t.Errorf("successor title = %q, want the deleted title", successor.Title)
	}
	if chains, err := store.ListChains(); err != nil || len(chains) != 0 {
		t.Fatalf("chains = %d (%v), want the store cleared", len(chains), err)
	}
}

func TestRevertUpdateMayLeaveADanglingSupersededByForThePairedDelete(t *testing.T) {
	store, targets, updateID, deleteID := mergeFixture(t)

	record, chain, err := store.FindRecord(updateID)
	if err != nil {
		t.Fatalf("FindRecord: %v", err)
	}
	ops := []RestoreOp{RestoreOpForChain(chain, record)}
	if errs := targets.ValidateRestores(ops); len(errs) != 1 || errs[0] != nil {
		t.Fatalf("single update revert errors = %v, want the dangling pointer to be allowed", errs)
	}
	if warnings := targets.RestoreWarnings(ops); len(warnings) != 1 || warnings[0] == "" {
		t.Fatalf("warnings = %v, want a dangling supersededBy warning", warnings)
	}

	result, err := store.Revert(updateID, targets)
	if err != nil {
		t.Fatalf("Revert update: %v", err)
	}
	if len(result.Reverted) != 1 {
		t.Fatalf("reverted = %v, want the survivor update", result.Reverted)
	}

	// The exact pre-image points at the still-deleted successor; undo restores
	// the bytes instead of rewriting the reference. Lint reports it until the
	// paired delete is restored.
	survivor, _, err := targets.repo.GetByUUID(mergeSurvivorID)
	if err != nil {
		t.Fatalf("survivor: %v", err)
	}
	if survivor.Frontmatter.SupersededBy == "" {
		t.Fatal("restored survivor lost its supersededBy pointer")
	}
	if _, _, err := targets.repo.GetByUUID(mergeSuccessorID); !errors.Is(err, adr.ErrNotFound) {
		t.Fatalf("successor exists before its delete revert: %v", err)
	}

	if _, err := store.Revert(deleteID, targets); err != nil {
		t.Fatalf("Revert delete after the title was freed: %v", err)
	}
	if _, _, err := targets.repo.GetByUUID(mergeSuccessorID); err != nil {
		t.Fatalf("successor after paired revert: %v", err)
	}
}
