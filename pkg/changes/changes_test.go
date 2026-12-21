package changes

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/romankreisel/decision-forge/pkg/adrtemplate"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/etag"
)

// memTargets is an in-memory TargetStore with the same ETag CAS contract as the
// repository and template store.
type memTargets struct {
	adrs        map[string]string
	templates   map[string]string
	attachments map[string]string
	writes      int
}

func newTargets() *memTargets {
	return &memTargets{adrs: map[string]string{}, templates: map[string]string{}, attachments: map[string]string{}}
}

func (m *memTargets) ReadAttachment(path string) (string, string, bool, error) {
	content, ok := m.attachments[path]
	if !ok {
		return "", "", false, nil
	}
	return content, etag.Compute([]byte(content)), true, nil
}

func (m *memTargets) RestoreAttachment(path, content, ifMatch string, exists bool) (string, error) {
	if exists {
		current, ok := m.attachments[path]
		if !ok || etag.Compute([]byte(current)) != ifMatch {
			return "", ErrConflict
		}
	} else if _, ok := m.attachments[path]; ok {
		return "", ErrConflict
	}
	m.attachments[path] = content
	m.writes++
	return etag.Compute([]byte(content)), nil
}

func (m *memTargets) DeleteAttachment(path, ifMatch string) error {
	current, ok := m.attachments[path]
	if !ok {
		return nil
	}
	if ifMatch != "" && etag.Compute([]byte(current)) != ifMatch {
		return ErrConflict
	}
	delete(m.attachments, path)
	m.writes++
	return nil
}

func (m *memTargets) ReadADR(uuid string) (string, string, bool, error) {
	content, ok := m.adrs[uuid]
	if !ok {
		return "", "", false, nil
	}
	return content, etag.Compute([]byte(content)), true, nil
}

func (m *memTargets) RestoreADR(uuid, _ string, content, ifMatch string, exists bool) (string, error) {
	if exists {
		current, ok := m.adrs[uuid]
		if !ok || etag.Compute([]byte(current)) != ifMatch {
			return "", ErrConflict
		}
	} else if _, ok := m.adrs[uuid]; ok {
		return "", ErrConflict
	}
	m.adrs[uuid] = content
	m.writes++
	return etag.Compute([]byte(content)), nil
}

func (m *memTargets) ValidateRestores(ops []RestoreOp) []error {
	return make([]error, len(ops))
}

func (m *memTargets) ValidateRestoreSet([]RestoreOp) error { return nil }

func (m *memTargets) RestoreWarnings(ops []RestoreOp) []string {
	return make([]string, len(ops))
}

func (m *memTargets) WriteADR(uuid, content, ifMatch string) (string, error) {
	current, ok := m.adrs[uuid]
	if !ok || etag.Compute([]byte(current)) != ifMatch {
		return "", ErrConflict
	}
	m.adrs[uuid] = content
	m.writes++
	return etag.Compute([]byte(content)), nil
}

func (m *memTargets) DeleteADR(uuid, ifMatch string) error {
	current, ok := m.adrs[uuid]
	if !ok {
		return ErrNotFound
	}
	if etag.Compute([]byte(current)) != ifMatch {
		return ErrConflict
	}
	delete(m.adrs, uuid)
	m.writes++
	return nil
}

func (m *memTargets) ReadTemplate(name string) (string, string, bool, error) {
	content, ok := m.templates[name]
	if !ok {
		return "", "", false, nil
	}
	return content, etag.Compute([]byte(content)), true, nil
}

func (m *memTargets) WriteTemplate(name, content, ifMatch string, create bool) (string, error) {
	current, ok := m.templates[name]
	if create {
		if ok {
			return "", ErrConflict
		}
	} else if !ok || etag.Compute([]byte(current)) != ifMatch {
		return "", ErrConflict
	}
	m.templates[name] = content
	m.writes++
	return etag.Compute([]byte(content)), nil
}

func (m *memTargets) DeleteTemplate(name, ifMatch string) error {
	current, ok := m.templates[name]
	if !ok {
		return ErrNotFound
	}
	if etag.Compute([]byte(current)) != ifMatch {
		return ErrConflict
	}
	delete(m.templates, name)
	m.writes++
	return nil
}

func adrRef(uuid, path string) TargetRef {
	return TargetRef{Target: TargetADR, ADRUUID: uuid, Path: path}
}

func addRecord(t *testing.T, store *Store, targets *memTargets, ref TargetRef, oldContent, newContent, operation, recordID, groupID string) *Record {
	t.Helper()
	blocks, err := ComputeBlocks(ref.Path, oldContent, newContent)
	if err != nil {
		t.Fatalf("ComputeBlocks: %v", err)
	}
	diff, added, removed := BuildDiff(ref.Path, ref.Path, oldContent, newContent)
	record := Record{
		ID: recordID, ChainID: ChainID(ref), GroupID: groupID, Timestamp: time.Now().UTC(),
		Operation: operation, Target: ref.Target, Path: ref.Path,
		ADRUUID: ref.ADRUUID, TemplateName: ref.TemplateName,
		PreContent: oldContent, PostContent: newContent,
		PreETag: etag.Compute([]byte(oldContent)), PostETag: etag.Compute([]byte(newContent)),
		Blocks: blocks, Diff: diff, Added: added, Removed: removed,
	}
	if err := store.AppendRecord(record); err != nil {
		t.Fatalf("AppendRecord: %v", err)
	}
	if err := store.MarkApplied(record.ID); err != nil {
		t.Fatalf("MarkApplied: %v", err)
	}
	landed := record
	landed.Applied = true
	writeLanded(targets, ref, newContent)
	return &landed
}

func writeLanded(targets *memTargets, ref TargetRef, content string) {
	if ref.Target == TargetADR {
		targets.adrs[ref.ADRUUID] = content
	} else {
		targets.templates[ref.TemplateName] = content
	}
}

func chainFor(t *testing.T, store *Store, ref TargetRef) *Chain {
	t.Helper()
	chain, err := store.GetChain(ChainID(ref))
	if err != nil {
		t.Fatalf("GetChain: %v", err)
	}
	return chain
}

func TestReplayIsByteExactAndHandlesCRLF(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	targets := newTargets()
	ref := adrRef("u1", "one.md")
	base := "line one\r\nline two\r\nline three\r\n"
	next := "line one\r\nline two changed\r\nline three\r\n"
	addRecord(t, store, targets, ref, base, next, OpUpdate, "r1", "")

	chain := chainFor(t, store, ref)
	replay, err := Replay(chain, nil)
	if err != nil {
		t.Fatalf("Replay: %v", err)
	}
	if replay != next {
		t.Fatalf("replay = %q, want the exact post-change bytes", replay)
	}

	second := next + "line four\r\n"
	addRecord(t, store, targets, ref, next, second, OpUpdate, "r2", "")
	chain = chainFor(t, store, ref)
	if len(chain.Records) != 1 {
		t.Fatalf("records = %d, want one aggregate record", len(chain.Records))
	}
	replay, err = Replay(chain, nil)
	if err != nil {
		t.Fatalf("Replay: %v", err)
	}
	if replay != second {
		t.Fatalf("replay = %q, want the exact second write", replay)
	}
}

func TestOneChangeSetPerFileReplacesTheOlderRecord(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	targets := newTargets()
	ref := adrRef("u1", "one.md")
	base := "A\nB\nC\nD\nE\n"
	first := "A\nB2\nC\nD\nE\n"
	second := "A\nB2\nC\nD2\nE\n"
	firstRecord := addRecord(t, store, targets, ref, base, first, OpUpdate, "r1", "")
	secondRecord := addRecord(t, store, targets, ref, first, second, OpUpdate, "r2", "")

	chain := chainFor(t, store, ref)
	if len(chain.Records) != 1 || chain.Records[0].ID != secondRecord.ID {
		t.Fatalf("chain records = %+v, want only the latest aggregate record", chain.Records)
	}
	if len(chain.Records[0].Blocks) != 2 {
		t.Fatalf("blocks = %d, want both edits in one change set", len(chain.Records[0].Blocks))
	}
	if _, _, err := store.FindRecord(firstRecord.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("older record error = %v, want it folded away", err)
	}

	// Reverting the aggregate restores the pre-agent content in one step.
	if _, err := store.Revert(secondRecord.ID, targets); err != nil {
		t.Fatalf("Revert: %v", err)
	}
	if targets.adrs["u1"] != base {
		t.Fatalf("content = %q, want the pre-agent base", targets.adrs["u1"])
	}
	if _, err := store.GetChain(ChainID(ref)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("chain error = %v, want it removed", err)
	}
}

func TestRevertAttachmentRestoresThePreviousBytes(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	targets := newTargets()
	path := "attachments/11111111-1111-4111-8111-111111111111/diagram.png"
	ref := TargetRef{Target: TargetAttachment, ADRUUID: "11111111-1111-4111-8111-111111111111", Path: path}
	record := addRecord(t, store, targets, ref, "cHJl", "cG9zdA==", OpUpdate, "att-r1", "")
	targets.attachments[path] = "cG9zdA=="

	if _, err := store.Revert(record.ID, targets); err != nil {
		t.Fatalf("Revert: %v", err)
	}
	if targets.attachments[path] != "cHJl" {
		t.Fatalf("attachment content = %q, want the previous bytes", targets.attachments[path])
	}
}

func TestRevertAttachmentCreateRemovesTheFile(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	targets := newTargets()
	path := "attachments/11111111-1111-4111-8111-111111111111/diagram.png"
	ref := TargetRef{Target: TargetAttachment, ADRUUID: "11111111-1111-4111-8111-111111111111", Path: path}
	targets.attachments[path] = "cG9zdA=="
	record := addRecord(t, store, targets, ref, "", "cG9zdA==", OpCreate, "att-r2", "")

	if _, err := store.Revert(record.ID, targets); err != nil {
		t.Fatalf("Revert: %v", err)
	}
	if _, ok := targets.attachments[path]; ok {
		t.Fatalf("attachment %q should have been removed", path)
	}
}

func TestAggregateRevertWritesTheBaselineOnce(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	targets := newTargets()
	ref := adrRef("u1", "one.md")
	base := "A\nB\nC\n"
	first := "A\nX\nC\n"
	second := "A\nY\nC\n"
	addRecord(t, store, targets, ref, base, first, OpUpdate, "r1", "")
	addRecord(t, store, targets, ref, first, second, OpUpdate, "r2", "")
	writesBefore := targets.writes

	// The older record no longer exists; there is nothing to conflict with.
	if _, err := store.Revert("r1", targets); !errors.Is(err, ErrNotFound) {
		t.Fatalf("older revert error = %v, want ErrNotFound", err)
	}
	if targets.writes != writesBefore || targets.adrs["u1"] != second {
		t.Fatalf("content/writes changed on a missing record: %q, %d", targets.adrs["u1"], targets.writes)
	}
	if _, err := store.Revert("r2", targets); err != nil {
		t.Fatalf("aggregate revert: %v", err)
	}
	if targets.adrs["u1"] != base {
		t.Fatalf("content = %q, want the base", targets.adrs["u1"])
	}
}

func TestBlockKeepAndRevert(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	targets := newTargets()
	ref := adrRef("u1", "one.md")
	base := "A\nB\nC\nD\n"
	next := "A\nB2\nC\nD2\n"
	record := addRecord(t, store, targets, ref, base, next, OpUpdate, "r1", "")
	if len(record.Blocks) != 2 {
		t.Fatalf("blocks = %d, want 2", len(record.Blocks))
	}
	first, second := record.Blocks[0].ID, record.Blocks[1].ID

	if _, err := store.KeepBlock("r1", first); err != nil {
		t.Fatalf("KeepBlock: %v", err)
	}
	if targets.writes != 0 {
		t.Fatalf("keep wrote the file (%d writes)", targets.writes)
	}
	if _, err := store.RevertBlock("r1", second, targets); err != nil {
		t.Fatalf("RevertBlock: %v", err)
	}
	if targets.adrs["u1"] != "A\nB2\nC\nD\n" {
		t.Fatalf("content = %q, want the kept block preserved and the second reverted", targets.adrs["u1"])
	}
	// The last decision removed the change set: a second revert is impossible.
	if _, err := store.RevertBlock("r1", second, targets); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second revert error = %v, want ErrNotFound", err)
	}
	if _, _, err := store.FindRecord("r1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("record error = %v, want the fully decided change set removed", err)
	}
}

func TestRevertGroupRefusesWhenOneCurrentRecordIsStale(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	targets := newTargets()
	refA := adrRef("a", "a.md")
	refB := adrRef("b", "b.md")
	addRecord(t, store, targets, refA, "A\n", "A2\n", OpUpdate, "ra", "g1")
	addRecord(t, store, targets, refB, "B\n", "B2\n", OpUpdate, "rb", "g1")
	if err := store.SaveGroup(Group{ID: "g1", Summary: "two files", RecordIDs: []string{"ra", "rb"}, Timestamp: time.Now().UTC()}); err != nil {
		t.Fatalf("SaveGroup: %v", err)
	}
	stale, err := store.GetChain(ChainID(refA))
	if err != nil {
		t.Fatalf("GetChain: %v", err)
	}
	stale.Stale = true
	stale.StaleReason = "external-edit"
	if err := store.SaveChain(stale); err != nil {
		t.Fatalf("SaveChain: %v", err)
	}

	result, err := store.RevertGroup("g1", targets)
	if !errors.Is(err, ErrStale) {
		t.Fatalf("RevertGroup error = %v, want ErrStale", err)
	}
	if len(result.Reverted) != 0 {
		t.Fatalf("reverted = %v, want a group-level refusal", result.Reverted)
	}
	if targets.adrs["a"] != "A2\n" || targets.adrs["b"] != "B2\n" {
		t.Fatalf("contents = (%q, %q), want no partial write", targets.adrs["a"], targets.adrs["b"])
	}
}

func TestGroupRevertInReverseOrder(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	targets := newTargets()
	refA := adrRef("a", "a.md")
	refB := adrRef("b", "b.md")
	addRecord(t, store, targets, refA, "A\n", "A2\n", OpUpdate, "ra", "g1")
	addRecord(t, store, targets, refB, "B\n", "B2\n", OpUpdate, "rb", "g1")
	if err := store.SaveGroup(Group{ID: "g1", Summary: "two files", RecordIDs: []string{"ra", "rb"}, Timestamp: time.Now().UTC()}); err != nil {
		t.Fatalf("SaveGroup: %v", err)
	}

	result, err := store.RevertGroup("g1", targets)
	if err != nil {
		t.Fatalf("RevertGroup: %v", err)
	}
	if len(result.Reverted) != 2 {
		t.Fatalf("reverted = %v, want both records", result.Reverted)
	}
	if targets.adrs["a"] != "A\n" || targets.adrs["b"] != "B\n" {
		t.Fatalf("contents = (%q, %q), want both reverted", targets.adrs["a"], targets.adrs["b"])
	}
}

func TestKeepAllSettlesEveryChange(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	targets := newTargets()
	refA := adrRef("a", "a.md")
	refB := adrRef("b", "b.md")
	addRecord(t, store, targets, refA, "A\n", "A2\n", OpUpdate, "ra", "g1")
	addRecord(t, store, targets, refB, "B\n", "B2\n", OpUpdate, "rb", "g1")
	if err := store.SaveGroup(Group{ID: "g1", Summary: "two files", RecordIDs: []string{"ra", "rb"}, Timestamp: time.Now().UTC()}); err != nil {
		t.Fatalf("SaveGroup: %v", err)
	}

	result, err := store.KeepAll()
	if err != nil {
		t.Fatalf("KeepAll: %v", err)
	}
	if len(result.Kept) != 2 {
		t.Fatalf("kept = %v, want both records", result.Kept)
	}
	if targets.adrs["a"] != "A2\n" || targets.adrs["b"] != "B2\n" {
		t.Fatalf("keep wrote files: (%q, %q)", targets.adrs["a"], targets.adrs["b"])
	}
	if chains, err := store.ListChains(); err != nil || len(chains) != 0 {
		t.Fatalf("chains = %d (%v), want the store cleared", len(chains), err)
	}
}

func TestRevertAllRevertsEveryGroup(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	targets := newTargets()
	refA := adrRef("a", "a.md")
	refB := adrRef("b", "b.md")
	base := time.Now().UTC()
	addRecord(t, store, targets, refA, "A\n", "A2\n", OpUpdate, "ra", "g1")
	addRecord(t, store, targets, refB, "B\n", "B2\n", OpUpdate, "rb", "g2")
	if err := store.SaveGroup(Group{ID: "g1", Summary: "older", RecordIDs: []string{"ra"}, Timestamp: base}); err != nil {
		t.Fatalf("SaveGroup g1: %v", err)
	}
	if err := store.SaveGroup(Group{ID: "g2", Summary: "newer", RecordIDs: []string{"rb"}, Timestamp: base.Add(time.Second)}); err != nil {
		t.Fatalf("SaveGroup g2: %v", err)
	}

	result, err := store.RevertAll(targets)
	if err != nil {
		t.Fatalf("RevertAll: %v", err)
	}
	if len(result.Reverted) != 2 {
		t.Fatalf("reverted = %v, want both records", result.Reverted)
	}
	if targets.adrs["a"] != "A\n" || targets.adrs["b"] != "B\n" {
		t.Fatalf("contents = (%q, %q), want both reverted", targets.adrs["a"], targets.adrs["b"])
	}
}

func TestSettleLeavesFilesUntouched(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	targets := newTargets()
	ref := adrRef("u1", "one.md")
	addRecord(t, store, targets, ref, "A\n", "B\n", OpUpdate, "r1", "")
	beforeRevision, err := store.Revision()
	if err != nil {
		t.Fatalf("Revision: %v", err)
	}
	if err := store.SettleAll(); err != nil {
		t.Fatalf("SettleAll: %v", err)
	}
	afterRevision, err := store.Revision()
	if err != nil {
		t.Fatalf("Revision: %v", err)
	}
	if afterRevision <= beforeRevision {
		t.Fatalf("revision = %d, want it to advance past %d", afterRevision, beforeRevision)
	}
	chains, err := store.ListChains()
	if err != nil {
		t.Fatalf("ListChains: %v", err)
	}
	if len(chains) != 0 {
		t.Fatalf("chains = %d, want the store cleared", len(chains))
	}
	if targets.adrs["u1"] != "B\n" {
		t.Fatalf("content = %q, want settle to leave it", targets.adrs["u1"])
	}
}

func TestPruneNeverDropsPendingRecords(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store := NewStore(root)
	targets := newTargets()
	ref := adrRef("u1", "one.md")
	addRecord(t, store, targets, ref, "A\n", "B\n", OpUpdate, "r1", "")

	chain := chainFor(t, store, ref)
	chain.UpdatedAt = time.Now().Add(-30 * 24 * time.Hour)
	saveChainRaw(t, store, chain)
	if err := store.Prune(time.Now()); err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if _, err := store.GetChain(ChainID(ref)); err != nil {
		t.Fatalf("pending chain was pruned: %v", err)
	}

	// A decided chain is prunable by age; build one directly because normal
	// compaction removes fully decided chains as soon as they are decided.
	decided := &Chain{
		ID: "adr-decided", Target: TargetADR, ADRUUID: "decided", Path: "decided.md",
		BaseContent: "x\n", AcceptedContent: "x\n", LayoutVersion: ChangeSetLayoutVersion, UpdatedAt: time.Now().Add(-30 * 24 * time.Hour),
		Records: []Record{{
			ID: "dr", ChainID: "adr-decided", Timestamp: time.Now().Add(-30 * 24 * time.Hour),
			Operation: OpUpdate, Target: TargetADR, Path: "decided.md",
			PreContent: "x\n", PostContent: "x\n", Applied: true,
		}},
	}
	saveChainRaw(t, store, decided)
	if err := store.Prune(time.Now()); err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if _, err := store.GetChain("adr-decided"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("decided chain error = %v, want it pruned", err)
	}
}

func TestRebaseAfterAppWriteKeepsUndoAliveOutsideTheBlock(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	targets := newTargets()
	ref := adrRef("u1", "one.md")
	addRecord(t, store, targets, ref, "A\nB\nC\n", "A\nB2\nC\n", OpUpdate, "r1", "")

	newContent := "A\nB2\nC\nEXTRA\n"
	// The observer runs after the app write, so the target already holds it.
	targets.adrs["u1"] = newContent
	if err := store.RebaseAfterWrite(ref, newContent, true); err != nil {
		t.Fatalf("RebaseAfterWrite: %v", err)
	}
	chain := chainFor(t, store, ref)
	if chain.Stale {
		t.Fatalf("chain is stale, want it rebased")
	}
	replay, err := Replay(chain, nil)
	if err != nil || replay != newContent {
		t.Fatalf("replay = %q, err = %v, want the new file", replay, err)
	}
	if _, err := store.Revert("r1", targets); err != nil {
		t.Fatalf("Revert after rebase: %v", err)
	}
	if targets.adrs["u1"] != "A\nB\nC\nEXTRA\n" {
		t.Fatalf("content = %q, want the manual append kept and the agent edit reverted", targets.adrs["u1"])
	}
}

func TestRebaseAfterAppWriteInsideTheBlockAcceptsIt(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	targets := newTargets()
	ref := adrRef("u1", "one.md")
	addRecord(t, store, targets, ref, "A\nB\nC\n", "A\nB2\nC\n", OpUpdate, "r1", "")

	// A manual save inside the agent block is the user's decision: the block
	// becomes part of the accepted baseline and is no longer revertible.
	if err := store.RebaseAfterWrite(ref, "A\nB2-edited\nC\n", true); err != nil {
		t.Fatalf("RebaseAfterWrite: %v", err)
	}
	if _, err := store.GetChain(ChainID(ref)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("chain error = %v, want the fully accepted set removed", err)
	}
}

func TestRebaseOutsideBlockKeepsASecondBlockPending(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	targets := newTargets()
	ref := adrRef("u1", "one.md")
	base := "A\nB\nC\nD\n"
	addRecord(t, store, targets, ref, base, "A\nB2\nC\nD2\n", OpUpdate, "r1", "")

	// The edit touches only the context line C; both agent blocks stay pending.
	if err := store.RebaseAfterWrite(ref, "A\nB2\nC-edited\nD2\n", true); err != nil {
		t.Fatalf("RebaseAfterWrite: %v", err)
	}
	chain := chainFor(t, store, ref)
	if len(chain.Records) != 1 || len(chain.Records[0].Blocks) != 2 {
		t.Fatalf("chain = %+v, want both blocks still pending", chain)
	}
	if chain.AcceptedContent != "A\nB\nC-edited\nD\n" {
		t.Fatalf("accepted = %q, want the manual context edit in the baseline", chain.AcceptedContent)
	}
}

func TestReconcileCrashStates(t *testing.T) {
	t.Parallel()
	t.Run("write-ahead record whose write did not land is removed", func(t *testing.T) {
		store := NewStore(t.TempDir())
		ref := adrRef("u1", "one.md")
		chain := &Chain{
			ID: ChainID(ref), Target: TargetADR, ADRUUID: "u1", Path: "one.md",
			BaseContent: "A\n", CurrentETag: etag.Compute([]byte("A\n")), UpdatedAt: time.Now().UTC(),
			Records: []Record{{
				ID: "r1", ChainID: ChainID(ref), Operation: OpUpdate, Target: TargetADR, Path: "one.md",
				PreContent: "A\n", PostContent: "B\n", Applied: false,
				Blocks: []Block{{ID: "b", OldText: "A\n", NewText: "B\n", State: BlockPending}},
			}},
		}
		if err := store.SaveChain(chain); err != nil {
			t.Fatalf("SaveChain: %v", err)
		}
		if _, err := store.Reconcile(chain.ID, "A\n", true); !errors.Is(err, ErrNotFound) {
			t.Fatalf("Reconcile error = %v, want ErrNotFound after dropping the unapplied record", err)
		}
		if _, err := store.ListChains(); err != nil {
			t.Fatalf("ListChains: %v", err)
		}
		chains, _ := store.ListChains()
		if len(chains) != 0 {
			t.Fatalf("chains = %d, want the empty chain removed", len(chains))
		}
	})

	t.Run("write-ahead record whose write landed is marked applied", func(t *testing.T) {
		store := NewStore(t.TempDir())
		ref := adrRef("u1", "one.md")
		chain := &Chain{
			ID: ChainID(ref), Target: TargetADR, ADRUUID: "u1", Path: "one.md",
			BaseContent: "A\n", UpdatedAt: time.Now().UTC(),
			Records: []Record{{
				ID: "r1", ChainID: ChainID(ref), Operation: OpUpdate, Target: TargetADR, Path: "one.md",
				PreContent: "A\n", PostContent: "B\n", Applied: false,
				Blocks: []Block{{ID: "b", OldText: "A\n", NewText: "B\n", State: BlockPending}},
			}},
		}
		if err := store.SaveChain(chain); err != nil {
			t.Fatalf("SaveChain: %v", err)
		}
		reconciled, err := store.Reconcile(chain.ID, "B\n", true)
		if err != nil {
			t.Fatalf("Reconcile: %v", err)
		}
		if !reconciled.Records[0].Applied {
			t.Fatalf("record = %+v, want applied", reconciled.Records[0])
		}
	})

	t.Run("missing create target removes the chain", func(t *testing.T) {
		store := NewStore(t.TempDir())
		ref := adrRef("u1", "one.md")
		chain := &Chain{
			ID: ChainID(ref), Target: TargetADR, ADRUUID: "u1", Path: "one.md",
			BaseContent: "", UpdatedAt: time.Now().UTC(),
			Records: []Record{{
				ID: "r1", ChainID: ChainID(ref), Operation: OpCreate, Target: TargetADR, Path: "one.md",
				PreContent: "", PostContent: "B\n", Applied: false,
				Blocks: []Block{{ID: "b", OldText: "", NewText: "B\n", State: BlockPending}},
			}},
		}
		if err := store.SaveChain(chain); err != nil {
			t.Fatalf("SaveChain: %v", err)
		}
		if _, err := store.Reconcile(chain.ID, "", false); !errors.Is(err, ErrNotFound) {
			t.Fatalf("Reconcile error = %v, want ErrNotFound", err)
		}
	})

	t.Run("external edit marks the chain stale without writing", func(t *testing.T) {
		store := NewStore(t.TempDir())
		ref := adrRef("u1", "one.md")
		chain := &Chain{
			ID: ChainID(ref), Target: TargetADR, ADRUUID: "u1", Path: "one.md",
			BaseContent: "A\n", UpdatedAt: time.Now().UTC(),
			Records: []Record{{
				ID: "r1", ChainID: ChainID(ref), Operation: OpUpdate, Target: TargetADR, Path: "one.md",
				PreContent: "A\n", PostContent: "B\n", Applied: true,
				Blocks: []Block{{ID: "b", OldText: "A\n", NewText: "B\n", State: BlockPending}},
			}},
		}
		if err := store.SaveChain(chain); err != nil {
			t.Fatalf("SaveChain: %v", err)
		}
		stale, err := store.Reconcile(chain.ID, "external\n", true)
		if err != nil {
			t.Fatalf("Reconcile: %v", err)
		}
		if !stale.Stale || stale.StaleReason != "external-edit" {
			t.Fatalf("chain = %+v, want stale", stale)
		}
	})
}

func TestRestoreRevertsAllUndecidedChanges(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	targets := newTargets()
	ref := adrRef("u1", "one.md")
	addRecord(t, store, targets, ref, "A\nB\n", "A\nB2\n", OpUpdate, "r1", "")
	addRecord(t, store, targets, ref, "A\nB2\n", "A\nB2\nC\n", OpUpdate, "r2", "")

	if _, err := store.RestoreTo("r2", RestoreOptions{}, targets); err == nil {
		t.Fatal("restore without confirmation succeeded")
	}
	result, err := store.RestoreTo("r2", RestoreOptions{Confirm: true}, targets)
	if err != nil {
		t.Fatalf("RestoreTo: %v", err)
	}
	if len(result.Reverted) != 1 {
		t.Fatalf("reverted = %v, want the aggregate change set", result.Reverted)
	}
	if targets.adrs["u1"] != "A\nB\n" {
		t.Fatalf("content = %q, want every undecided change reverted", targets.adrs["u1"])
	}
	if _, err := store.GetChain(ChainID(ref)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("chain error = %v, want it removed", err)
	}
}

func TestCreateUndoDeletesTheFile(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	targets := newTargets()
	ref := adrRef("u1", "one.md")
	addRecord(t, store, targets, ref, "", "A\n", OpCreate, "r1", "")
	if targets.adrs["u1"] != "A\n" {
		t.Fatalf("create did not land")
	}
	if _, err := store.Revert("r1", targets); err != nil {
		t.Fatalf("Revert create: %v", err)
	}
	if _, exists := targets.adrs["u1"]; exists {
		t.Fatal("reverting a create must delete the file")
	}
}

func TestGuardedTemplateDelete(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store := adrtemplate.NewStore(dir, []config.TemplateRef{{Name: "Default", Path: "templates/default.md"}})
	if _, _, err := store.CreateByName("Default", []byte("# Template\n")); err != nil {
		t.Fatalf("CreateByName: %v", err)
	}
	targets := NewRepositoryTargets(nil, store)
	content, currentETag, exists, err := targets.ReadTemplate("Default")
	if err != nil || !exists || content != "# Template\n" {
		t.Fatalf("ReadTemplate = (%q, %q, %v, %v)", content, currentETag, exists, err)
	}
	if err := targets.DeleteTemplate("Default", strings.Repeat("0", 64)); !errors.Is(err, ErrConflict) {
		t.Fatalf("DeleteTemplate wrong ETag error = %v, want ErrConflict", err)
	}
	if _, err := store.ReadByName("Default"); err != nil {
		t.Fatalf("template was deleted despite a stale ETag: %v", err)
	}
	if err := targets.DeleteTemplate("Default", currentETag); err != nil {
		t.Fatalf("DeleteTemplate: %v", err)
	}
	if _, err := store.ReadByName("Default"); !errors.Is(err, adrtemplate.ErrTemplateNotFound) {
		t.Fatalf("template still readable after delete: %v", err)
	}
}

func TestChainIDUsesUUIDAndTemplateName(t *testing.T) {
	t.Parallel()
	adrID := ChainID(adrRef("ABCDEF", "one.md"))
	if !strings.HasPrefix(adrID, "adr-abcdef") {
		t.Fatalf("ADR chain id = %q, want the lowercased UUID", adrID)
	}
	tplID := ChainID(TargetRef{Target: TargetTemplate, TemplateName: "Default", Path: "templates/default.md"})
	if !strings.HasPrefix(tplID, "tpl-") {
		t.Fatalf("template chain id = %q", tplID)
	}
	if adrID == tplID {
		t.Fatal("ADR and template chains collided")
	}
}

func TestEnsureIgnoreRuleIsIdempotentAndCoversChatState(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for i := 0; i < 2; i++ {
		if err := EnsureIgnoreRule(root); err != nil {
			t.Fatalf("EnsureIgnoreRule: %v", err)
		}
	}
	data, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		t.Fatalf("read .gitignore: %v", err)
	}
	content := string(data)
	if strings.Count(content, ".decision-forge/chat/") != 1 {
		t.Fatalf("chat rule appears %d times:\n%s", strings.Count(content, ".decision-forge/chat/"), content)
	}
	for _, rule := range []string{".decision-forge/ui-state.yml", ".decision-forge/ai-settings.yml"} {
		if strings.Contains(content, rule) {
			t.Fatalf("personal settings rule %q must not be added to .gitignore:\n%s", rule, content)
		}
	}
}

func TestPruneCountAndSizeLimits(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	// A decided chain directly written past the age limit exercises the same
	// retention path as the count/size pass without creating hundreds of files.
	now := time.Now()
	chain := &Chain{
		ID: "adr-old", Target: TargetADR, ADRUUID: "old", Path: "old.md",
		BaseContent: "x", UpdatedAt: now.Add(-MaxAge - time.Hour),
		Records: []Record{{
			ID: "old-record", ChainID: "adr-old", Operation: OpUpdate, Target: TargetADR, Path: "old.md",
			PreContent: strings.Repeat("a", 64), PostContent: strings.Repeat("b", 64), Applied: true,
			Blocks: []Block{{ID: "b", State: BlockKept}},
		}},
	}
	saveChainRaw(t, store, chain)
	if err := store.Prune(now); err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if _, err := store.GetChain("adr-old"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("old decided chain error = %v, want pruned", err)
	}
}

// saveChainRaw writes a chain without touching its timestamp, simulating a
// store entry that aged past retention.
func saveChainRaw(t *testing.T, store *Store, chain *Chain) {
	t.Helper()
	data, err := json.Marshal(chain)
	if err != nil {
		t.Fatalf("marshal chain: %v", err)
	}
	if err := os.MkdirAll(store.root, 0o755); err != nil {
		t.Fatalf("create store: %v", err)
	}
	if err := os.WriteFile(store.chainPath(chain.ID), append(data, '\n'), 0o644); err != nil {
		t.Fatalf("write chain: %v", err)
	}
}

func TestStoreRejectsDuplicateJSONNames(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	ref := adrRef("11111111-1111-4111-8111-111111111111", "docs/adr/one.md")
	id := ChainID(ref)
	if err := os.MkdirAll(store.root, 0o755); err != nil {
		t.Fatalf("create store: %v", err)
	}
	raw := `{"id":"` + id + `","id":"other","target":"adr"}`
	if err := os.WriteFile(store.chainPath(id), []byte(raw), 0o644); err != nil {
		t.Fatalf("write chain: %v", err)
	}
	if _, err := store.GetChain(id); err == nil || !strings.Contains(err.Error(), "duplicate object member") {
		t.Fatalf("GetChain error = %v, want duplicate-member error", err)
	}
}

func TestPendingLimitRefusesNewRecords(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	for i := 0; i < PendingLimit; i++ {
		ref := adrRef(fmt.Sprintf("u%d", i), fmt.Sprintf("%d.md", i))
		saveChainRaw(t, store, &Chain{
			ID: ChainID(ref), Target: TargetADR, ADRUUID: ref.ADRUUID, Path: ref.Path,
			BaseContent: "x\n", UpdatedAt: time.Now().UTC(),
			Records: []Record{{
				ID: fmt.Sprintf("r%d", i), ChainID: ChainID(ref), Operation: OpUpdate,
				Target: TargetADR, Path: ref.Path, ADRUUID: ref.ADRUUID,
				PreContent: "x\n", PostContent: "y\n", Applied: true,
				Blocks: []Block{{ID: "b", OldText: "x\n", NewText: "y\n", State: BlockPending}},
			}},
		})
	}
	ref := adrRef("overflow", "overflow.md")
	blocks, err := ComputeBlocks(ref.Path, "x\n", "y\n")
	if err != nil {
		t.Fatal(err)
	}
	err = store.AppendRecord(Record{
		ID: "overflow", ChainID: ChainID(ref), Operation: OpUpdate, Target: TargetADR,
		Path: ref.Path, ADRUUID: ref.ADRUUID, PreContent: "x\n", PostContent: "y\n", Blocks: blocks,
	})
	if !errors.Is(err, ErrTooManyPending) {
		t.Fatalf("AppendRecord error = %v, want ErrTooManyPending", err)
	}
}

func TestLegacyJournalMigratesIntoAChain(t *testing.T) {
	root := t.TempDir()
	targets := newTargets()
	pre := "## Context\n\nOld context.\n"
	post := "## Context\n\nNew context.\n"
	targets.adrs["aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"] = post

	dir := filepath.Join(root, StateDir, chatStateDir, "revert-journal")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	entry := legacyEntry{
		ID:        "legacy-entry",
		Timestamp: time.Now().UTC(),
		Files: []legacyFile{{
			Path:        "legacy.md",
			Target:      TargetADR,
			Operation:   OpUpdate,
			AdrUUID:     "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
			AppliedETag: etag.Compute([]byte(post)),
			PreContent:  pre,
		}},
	}
	data, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "legacy-entry.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}

	store := NewStore(root)
	if err := store.MigrateLegacy(root, targets); err != nil {
		t.Fatalf("MigrateLegacy: %v", err)
	}
	chains, err := store.ListChains()
	if err != nil {
		t.Fatal(err)
	}
	if len(chains) != 1 || len(chains[0].Records) != 1 {
		t.Fatalf("chains = %+v, want one chain with one record", chains)
	}
	record := chains[0].Records[0]
	if len(record.Blocks) == 0 {
		t.Fatal("legacy record has no reconstructed blocks")
	}
	if _, err := store.Revert(record.ID, targets); err != nil {
		t.Fatalf("Revert migrated record: %v", err)
	}
	if targets.adrs["aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"] != pre {
		t.Fatalf("restored content = %q, want legacy pre-content", targets.adrs["aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"])
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("legacy journal directory still exists: %v", err)
	}
}

func TestRebaseAppendAtEOFWithoutTrailingNewline(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	targets := newTargets()
	ref := adrRef("u1", "one.md")
	addRecord(t, store, targets, ref, "A\nB\nC", "A\nB2\nC", OpUpdate, "r1", "")

	newContent := "A\nB2\nC\nEXTRA"
	targets.adrs["u1"] = newContent
	if err := store.RebaseAfterWrite(ref, newContent, true); err != nil {
		t.Fatalf("RebaseAfterWrite: %v", err)
	}
	chain := chainFor(t, store, ref)
	if chain.Stale {
		t.Fatalf("chain is stale (%s), want it rebased", chain.StaleReason)
	}
	if _, err := store.Revert("r1", targets); err != nil {
		t.Fatalf("Revert after rebase: %v", err)
	}
	if targets.adrs["u1"] != "A\nB\nC\nEXTRA" {
		t.Fatalf("content = %q, want the manual append kept and the agent edit reverted", targets.adrs["u1"])
	}
}

func TestPruneDropsOnlyDecidedChangeSets(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	now := time.Now()
	old := now.Add(-MaxAge - time.Hour)
	decided := &Chain{
		ID: "adr-a", Target: TargetADR, ADRUUID: "a", Path: "a.md",
		BaseContent: "x\n", AcceptedContent: "x\n", LayoutVersion: ChangeSetLayoutVersion, UpdatedAt: old,
		Records: []Record{{
			ID: "a", ChainID: "adr-a", Operation: OpUpdate, Target: TargetADR,
			Path: "a.md", PreContent: "x\n", PostContent: "x\n", Applied: true,
		}},
	}
	pending := &Chain{
		ID: "adr-b", Target: TargetADR, ADRUUID: "b", Path: "b.md",
		BaseContent: "x\n", AcceptedContent: "x\n", LayoutVersion: ChangeSetLayoutVersion, UpdatedAt: old,
		Records: []Record{{
			ID: "b", ChainID: "adr-b", Operation: OpUpdate, Target: TargetADR,
			Path: "b.md", PreContent: "x\n", PostContent: "y\n", Applied: true,
			Blocks: []Block{{ID: "b-b", Path: "b.md", OldStartLine: 1, OldLineCount: 1, NewStartLine: 1, NewLineCount: 1, OldText: "x\n", NewText: "y\n", State: BlockPending}},
		}},
	}
	saveChainRaw(t, store, decided)
	saveChainRaw(t, store, pending)

	if err := store.Prune(now); err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if _, err := store.GetChain("adr-a"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("decided chain error = %v, want it pruned", err)
	}
	if _, err := store.GetChain("adr-b"); err != nil {
		t.Fatalf("pending chain was pruned: %v", err)
	}
}

func TestComputeBlocksMergesDirectlyConnectedEdits(t *testing.T) {
	t.Parallel()
	blocks, err := ComputeBlocks("x.md", "A\nB\nC\n", "A\nB2\nC\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(blocks) != 1 {
		t.Fatalf("blocks = %d, want one grouped block: %+v", len(blocks), blocks)
	}
	if blocks[0].OldText != "B\n" || blocks[0].NewText != "B2\n" {
		t.Fatalf("grouped block = %+v, want the replacement line", blocks[0])
	}

	// One unchanged context line keeps two edits independent.
	blocks, err = ComputeBlocks("x.md", "A\nB\nC\nD\n", "A\nB2\nC\nD2\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(blocks) != 2 {
		t.Fatalf("blocks = %d, want two independent blocks: %+v", len(blocks), blocks)
	}
}

func TestAppendAutoKeepsTheOldestWhenTheCapIsReached(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	base := time.Now().UTC().Add(-time.Hour)
	for i := 0; i < PendingLimit; i++ {
		ref := adrRef(fmt.Sprintf("auto-%d", i), fmt.Sprintf("auto-%d.md", i))
		saveChainRaw(t, store, &Chain{
			ID: ChainID(ref), Target: TargetADR, ADRUUID: ref.ADRUUID, Path: ref.Path,
			BaseContent: "x\n", UpdatedAt: time.Now().UTC(),
			Records: []Record{{
				ID: fmt.Sprintf("auto-record-%d", i), ChainID: ChainID(ref), Operation: OpUpdate,
				Target: TargetADR, Path: ref.Path, ADRUUID: ref.ADRUUID, Timestamp: base.Add(time.Duration(i) * time.Second),
				PreContent: "x\n", PostContent: "y\n", Applied: true,
				Blocks: []Block{{ID: "b", OldText: "x\n", NewText: "y\n", State: BlockPending}},
			}},
		})
	}
	ref := adrRef("auto-new", "auto-new.md")
	blocks, err := ComputeBlocks(ref.Path, "x\n", "y\n")
	if err != nil {
		t.Fatal(err)
	}
	result, err := store.AppendRecordWithPolicy(Record{
		ID: "auto-new", ChainID: ChainID(ref), Operation: OpUpdate, Target: TargetADR,
		Path: ref.Path, ADRUUID: ref.ADRUUID, Timestamp: time.Now().UTC(),
		PreContent: "x\n", PostContent: "y\n", Blocks: blocks,
	}, true)
	if err != nil {
		t.Fatalf("AppendRecordWithPolicy: %v", err)
	}
	if result.AutoKept == 0 {
		t.Fatal("AutoKept = 0, want the oldest pending record kept")
	}
	pending, err := store.PendingCount()
	if err != nil {
		t.Fatal(err)
	}
	if pending > PendingLimit {
		t.Fatalf("pending = %d, want at or below the cap", pending)
	}
	// The oldest chain was kept and compacted away; later pending records stay.
	if _, err := store.GetChain(ChainID(adrRef("auto-0", "auto-0.md"))); !errors.Is(err, ErrNotFound) {
		t.Fatalf("oldest chain error = %v, want compacted away", err)
	}
}
