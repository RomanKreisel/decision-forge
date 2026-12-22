package changes

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestKeepGroupAndDeleteGroup(t *testing.T) {
	store := NewStore(t.TempDir())
	targets := newTargets()
	refA := adrRef("a", "a.md")
	refB := adrRef("b", "b.md")
	addRecord(t, store, targets, refA, "A\n", "A2\n", OpUpdate, "ra", "g1")
	addRecord(t, store, targets, refB, "B\n", "B2\n", OpUpdate, "rb", "g1")
	if err := store.SaveGroup(Group{ID: "g1", Summary: "group", RecordIDs: []string{"ra", "rb"}, Timestamp: time.Now().UTC()}); err != nil {
		t.Fatalf("SaveGroup: %v", err)
	}

	result, err := store.KeepGroup("g1")
	if err != nil {
		t.Fatalf("KeepGroup: %v", err)
	}
	if len(result.Kept) != 2 {
		t.Fatalf("KeepGroup result = %+v, want both records", result)
	}
	if _, err := store.KeepGroup("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("KeepGroup(missing) error = %v, want ErrNotFound", err)
	}
	if err := store.DeleteGroup("missing"); err != nil {
		t.Fatalf("DeleteGroup(missing) error = %v, want idempotent delete", err)
	}

	// KeepGroup tolerates a group referencing a record that is no longer present.
	if err := store.SaveGroup(Group{ID: "g-partial", Summary: "partial", RecordIDs: []string{"missing-record"}, Timestamp: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	partial, err := store.KeepGroup("g-partial")
	if err != nil || len(partial.Kept) != 0 {
		t.Fatalf("KeepGroup(partial) = %+v, err=%v", partial, err)
	}
	if err := store.DeleteGroup("g-partial"); err != nil {
		t.Fatalf("DeleteGroup(g-partial): %v", err)
	}
	if _, err := store.GetGroup("g-partial"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetGroup after delete = %v, want ErrNotFound", err)
	}
}

func TestReverseDiffHelpers(t *testing.T) {
	store := NewStore(t.TempDir())
	targets := newTargets()
	ref := adrRef("u1", "one.md")
	base := "A\nB\nC\nD\n"
	next := "A\nB2\nC\nD2\n"
	record := addRecord(t, store, targets, ref, base, next, OpUpdate, "r1", "")
	if len(record.Blocks) != 2 {
		t.Fatalf("blocks = %d, want 2", len(record.Blocks))
	}
	chain := chainFor(t, store, ref)

	reverse, err := ReverseDiff(chain, record.ID)
	if err != nil || reverse == "" {
		t.Fatalf("ReverseDiff = %q, err=%v", reverse, err)
	}
	if !strings.Contains(reverse, "B2") || !strings.Contains(reverse, "D2") {
		t.Errorf("ReverseDiff = %q, want both block reversals", reverse)
	}
	blockDiff, err := ReverseBlockDiff(chain, record.ID, record.Blocks[0].ID)
	if err != nil || blockDiff == "" {
		t.Fatalf("ReverseBlockDiff = %q, err=%v", blockDiff, err)
	}
	if strings.Contains(blockDiff, "-D2") || strings.Contains(blockDiff, "+D2") {
		t.Errorf("ReverseBlockDiff changed the second block: %q", blockDiff)
	}
}

func TestStoreRecordLifecycleAndBlockedError(t *testing.T) {
	store := NewStoreAt(t.TempDir())
	ref := adrRef("u1", "one.md")
	blocks, err := ComputeBlocks(ref.Path, "A\n", "B\n")
	if err != nil {
		t.Fatal(err)
	}
	record := Record{
		ID: "r1", ChainID: ChainID(ref), Timestamp: time.Now().UTC(),
		Operation: OpUpdate, Target: TargetADR, Path: "one.md", ADRUUID: "u1",
		PreContent: "A\n", PostContent: "B\n", Blocks: blocks,
	}
	if err := store.AppendRecord(record); err != nil {
		t.Fatalf("AppendRecord: %v", err)
	}
	if err := store.SaveRecord(&record); err != nil {
		t.Fatalf("SaveRecord pending: %v", err)
	}
	if err := store.DeleteRecord("r1"); err != nil {
		t.Fatalf("DeleteRecord: %v", err)
	}
	if chains, err := store.ListChains(); err != nil || len(chains) != 0 {
		t.Fatalf("chains after DeleteRecord = %+v, err=%v", chains, err)
	}
	if err := store.SaveRecord(&record); !errors.Is(err, ErrNotFound) {
		t.Fatalf("SaveRecord missing = %v, want ErrNotFound", err)
	}
	if err := store.DeleteRecord("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("DeleteRecord missing = %v, want ErrNotFound", err)
	}

	blocked := &BlockedError{Reason: "conflict"}
	if blocked.Error() != "conflict" || !errors.Is(blocked, ErrBlocked) {
		t.Fatalf("BlockedError = %q, unwrap %v", blocked.Error(), blocked.Unwrap())
	}
}
