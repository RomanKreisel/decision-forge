package changes

import (
	"errors"
	"testing"
	"time"
)

func TestCreateThenUpdateRevertDeletesTheCreatedFile(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	targets := newTargets()
	ref := adrRef("u1", "one.md")
	addRecord(t, store, targets, ref, "", "created\n", OpCreate, "r1", "")
	updated := addRecord(t, store, targets, ref, "created\n", "created\nupdated\n", OpUpdate, "r2", "")

	chain := chainFor(t, store, ref)
	if chain.OriginOperation != OpCreate {
		t.Fatalf("chain origin = %q, want %q", chain.OriginOperation, OpCreate)
	}
	if chain.AcceptedContent != "" {
		t.Fatalf("accepted baseline = %q, want empty create origin", chain.AcceptedContent)
	}
	if _, err := store.Revert(updated.ID, targets); err != nil {
		t.Fatalf("Revert create-then-update: %v", err)
	}
	if content, exists := targets.adrs["u1"]; exists {
		t.Fatalf("revert left content %q, want the created file deleted", content)
	}
	if _, err := store.GetChain(ChainID(ref)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("chain error = %v, want it removed", err)
	}
}

func TestCreateThenDeleteRevertRecreatesTheCreatedContent(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	targets := newTargets()
	ref := adrRef("u1", "one.md")
	addRecord(t, store, targets, ref, "", "created\n", OpCreate, "r1", "")
	if err := store.AppendRecord(Record{
		ID: "r2", ChainID: ChainID(ref), Timestamp: time.Now().UTC(),
		Operation: OpDelete, Target: TargetADR, Path: ref.Path, ADRUUID: ref.ADRUUID,
		PreContent: "created\n", PostContent: "",
	}); err != nil {
		t.Fatalf("AppendRecord delete: %v", err)
	}
	delete(targets.adrs, "u1") // model the repository delete landing
	if err := store.MarkApplied("r2"); err != nil {
		t.Fatalf("MarkApplied delete: %v", err)
	}

	chain := chainFor(t, store, ref)
	if chain.OriginOperation != OpCreate {
		t.Fatalf("chain origin = %q, want %q", chain.OriginOperation, OpCreate)
	}
	record := chain.aggregateRecord()
	if record == nil || record.Operation != OpDelete || len(record.Blocks) == 0 {
		t.Fatalf("aggregate = %+v, want a revertible delete change set", record)
	}
	if _, err := store.Revert("r2", targets); err != nil {
		t.Fatalf("Revert create-then-delete: %v", err)
	}
	if got := targets.adrs["u1"]; got != "created\n" {
		t.Fatalf("recreated content = %q, want the created content", got)
	}
}

func TestAttachmentCreateThenUpdateRevertDeletesInsteadOfWritingZeroBytes(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	targets := newTargets()
	path := "attachments/11111111-1111-4111-8111-111111111111/diagram.png"
	ref := TargetRef{Target: TargetAttachment, ADRUUID: "11111111-1111-4111-8111-111111111111", Path: path}
	addRecord(t, store, targets, ref, "", "cHJl", OpCreate, "att-c", "")
	targets.attachments[path] = "cHJl"
	addRecord(t, store, targets, ref, "cHJl", "cG9zdA==", OpUpdate, "att-u", "")
	targets.attachments[path] = "cG9zdA=="

	if _, err := store.Revert("att-u", targets); err != nil {
		t.Fatalf("Revert attachment create-then-update: %v", err)
	}
	if content, exists := targets.attachments[path]; exists {
		t.Fatalf("attachment content = %q, still present; want it removed, not zeroed", content)
	}
}

func TestManualSaveKeepsPendingDeletionAtItsShiftedAnchor(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	targets := newTargets()
	ref := adrRef("u1", "one.md")
	base := "A\nB\nC\nD\nE\n"
	post := "A\nC\nD\nE\n"
	addRecord(t, store, targets, ref, base, post, OpUpdate, "r1", "")

	newContent := "X\nY\nA\nC\nD\nE\n"
	targets.adrs["u1"] = newContent
	if err := store.RebaseAfterWrite(ref, newContent, true); err != nil {
		t.Fatalf("RebaseAfterWrite: %v", err)
	}
	chain := chainFor(t, store, ref)
	wantAccepted := "X\nY\nA\nB\nC\nD\nE\n"
	if chain.AcceptedContent != wantAccepted {
		t.Fatalf("accepted baseline = %q, want the pending deletion reinserted at its shifted anchor %q", chain.AcceptedContent, wantAccepted)
	}
	replay, err := Replay(chain, nil)
	if err != nil || replay != newContent {
		t.Fatalf("Replay = %q, err = %v; want the saved content %q", replay, err, newContent)
	}
	if _, err := store.Revert("r1", targets); err != nil {
		t.Fatalf("Revert after rebase: %v", err)
	}
	if targets.adrs["u1"] != wantAccepted {
		t.Fatalf("reverted content = %q, want the manual edit plus the undeleted line", targets.adrs["u1"])
	}
}

func TestManualSaveAppendingAtEOFKeepsPendingBlockRevertible(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	targets := newTargets()
	ref := adrRef("u1", "one.md")
	base := "A\nB\nC\n"
	post := "A\nB\nC2\n"
	addRecord(t, store, targets, ref, base, post, OpUpdate, "r1", "")

	newContent := post + "\n## Manual note\n\nAdded after the agent write.\n"
	targets.adrs["u1"] = newContent
	if err := store.RebaseAfterWrite(ref, newContent, true); err != nil {
		t.Fatalf("RebaseAfterWrite: %v", err)
	}
	chain, err := store.GetChain(ChainID(ref))
	if err != nil {
		t.Fatalf("pending chain disappeared after EOF append: %v", err)
	}
	if chain.Stale {
		t.Fatalf("chain became stale after EOF append: %s", chain.StaleReason)
	}
	if record := chain.aggregateRecord(); record == nil || len(record.Blocks) == 0 {
		t.Fatalf("pending change blocks disappeared after EOF append: %+v", record)
	}
	if _, err := store.Revert("r1", targets); err != nil {
		t.Fatalf("Revert after EOF append: %v", err)
	}
	if got := targets.adrs["u1"]; got != base+"\n## Manual note\n\nAdded after the agent write.\n" {
		t.Fatalf("reverted content = %q, want the manual note preserved", got)
	}
}

func TestManualSaveAppendAtEOFWithoutTrailingNewlineKeepsPendingBlock(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	targets := newTargets()
	ref := adrRef("u1", "one.md")
	base := "## Context\n\nOriginal context.\n\n## Decision\n\nKeep the original text."
	post := "## Context\n\nLocal storage must survive offline usage.\n\n## Decision\n\nWe use SQLite for embedded analytics, with WAL mode enabled.\n\n## Consequences\n\nQueries stay local and fast; backups are single-file copies."
	addRecord(t, store, targets, ref, base, post, OpUpdate, "r1", "")

	newContent := post + "\n\n## Manual note\n\nAdded by the user after the agent write."
	targets.adrs["u1"] = newContent
	if err := store.RebaseAfterWrite(ref, newContent, true); err != nil {
		t.Fatalf("RebaseAfterWrite: %v", err)
	}
	chain, err := store.GetChain(ChainID(ref))
	if err != nil {
		t.Fatalf("pending chain disappeared: %v", err)
	}
	if record := chain.aggregateRecord(); record == nil || len(record.Blocks) == 0 {
		t.Fatalf("pending blocks disappeared: %+v", record)
	}
	if _, err := store.Revert("r1", targets); err != nil {
		t.Fatalf("Revert: %v", err)
	}
	if got := targets.adrs["u1"]; got != base+"\n\n## Manual note\n\nAdded by the user after the agent write." {
		t.Fatalf("reverted content = %q", got)
	}
}

func TestApplyBlockRefusesAmbiguousEmptyContextInsertion(t *testing.T) {
	t.Parallel()
	if _, err := ApplyBlock("A\nB\n", Block{
		ID: "ambiguous", OldText: "", NewText: "C\n", NewStartLine: 0, NewLineCount: 1,
	}); err == nil {
		t.Fatal("insertion with no text and no context appended at EOF instead of failing")
	}
	got, err := ApplyBlock("A\nB\n", Block{
		ID: "eof", OldText: "", NewText: "C\n", NewStartLine: 3, NewLineCount: 1,
	})
	if err != nil || got != "A\nB\nC\n" {
		t.Fatalf("explicit EOF insertion = %q, err = %v", got, err)
	}
}
