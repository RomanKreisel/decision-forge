package changes

import (
	"errors"
	"testing"
	"time"
)

func TestMarkAppliedIsIdempotentAfterReconcile(t *testing.T) {
	store := NewStore(t.TempDir())
	targets := newTargets()
	targets.adrs["target"] = "before"

	ref := TargetRef{Target: TargetADR, ADRUUID: "target", Path: "target.md"}
	record := Record{
		ID:          "record-1",
		ChainID:     ChainID(ref),
		GroupID:     "group-1",
		Timestamp:   time.Now().UTC(),
		Operation:   OpUpdate,
		Target:      TargetADR,
		Path:        "target.md",
		ADRUUID:     "target",
		PreContent:  "before",
		PostContent: "after",
	}
	if _, err := store.AppendRecordWithPolicy(record, false); err != nil {
		t.Fatalf("AppendRecordWithPolicy: %v", err)
	}

	// The write landed and reconciliation promoted the pending record first.
	if _, err := store.Reconcile(record.ChainID, "after", true); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	if err := store.MarkApplied(record.ID); err != nil {
		t.Fatalf("MarkApplied after reconcile = %v, want nil", err)
	}
}

func TestReconcileSettledKeepsInFlightWriteAheadRecord(t *testing.T) {
	store := NewStore(t.TempDir())
	targets := newTargets()
	targets.adrs["target"] = "before"

	ref := TargetRef{Target: TargetADR, ADRUUID: "target", Path: "target.md"}
	record := Record{
		ID:          "record-1",
		ChainID:     ChainID(ref),
		GroupID:     "group-1",
		Timestamp:   time.Now().UTC(),
		Operation:   OpUpdate,
		Target:      TargetADR,
		Path:        "target.md",
		ADRUUID:     "target",
		PreContent:  "before",
		PostContent: "after",
	}
	if _, err := store.AppendRecordWithPolicy(record, false); err != nil {
		t.Fatalf("AppendRecordWithPolicy: %v", err)
	}

	// A read request must not reconcile a record whose write is in flight.
	if err := store.ReconcileSettled(targets); err != nil {
		t.Fatalf("ReconcileSettled: %v", err)
	}
	chain, err := store.GetChain(record.ChainID)
	if err != nil {
		t.Fatalf("GetChain after settled reconcile: %v", err)
	}
	if chain.PendingRecord == nil || chain.PendingRecord.ID != record.ID {
		t.Fatalf("pending record = %+v, want %q", chain.PendingRecord, record.ID)
	}

	// Startup recovery still settles an abandoned write-ahead record.
	if err := store.ReconcileAll(targets); err != nil {
		t.Fatalf("ReconcileAll: %v", err)
	}
	if _, err := store.GetChain(record.ChainID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetChain after full reconcile = %v, want ErrNotFound", err)
	}
}
