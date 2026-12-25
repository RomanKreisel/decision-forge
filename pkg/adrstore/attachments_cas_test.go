package adrstore

import (
	"errors"
	adrdom "github.com/romankreisel/decision-forge/pkg/adr"
	"os"
	"path/filepath"
	"testing"
)

func TestAttachmentStoreCheckedWritesRejectStaleHash(t *testing.T) {
	dir := t.TempDir()
	store := NewAttachmentStore(dir, 0)
	owner := "11111111-1111-4111-8111-111111111111"
	uploaded, err := store.Upload(owner, "note.txt", []byte("one"))
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}
	if _, err := store.ReplaceChecked(owner, uploaded.Filename, []byte("two"), "stale-hash"); !errors.Is(err, adrdom.ErrAttachmentConflict) {
		t.Fatalf("stale ReplaceChecked error = %v, want ErrAttachmentConflict", err)
	}
	_, got, err := store.Get(owner, uploaded.Filename)
	if err != nil || string(got) != "one" {
		t.Fatalf("conflict changed content: %q, %v", got, err)
	}
	updated, err := store.ReplaceChecked(owner, uploaded.Filename, []byte("two"), uploaded.Hash)
	if err != nil {
		t.Fatalf("ReplaceChecked with current hash: %v", err)
	}
	if updated.Hash == uploaded.Hash {
		t.Fatal("ReplaceChecked did not change the hash")
	}

	if err := store.DeleteChecked(owner, uploaded.Filename, uploaded.Hash); !errors.Is(err, adrdom.ErrAttachmentConflict) {
		t.Fatalf("stale DeleteChecked error = %v, want ErrAttachmentConflict", err)
	}
	if err := store.DeleteChecked(owner, uploaded.Filename, updated.Hash); err != nil {
		t.Fatalf("DeleteChecked: %v", err)
	}
	if _, _, err := store.Get(owner, uploaded.Filename); !errors.Is(err, adrdom.ErrAttachmentNotFound) {
		t.Fatalf("attachment still present after delete: %v", err)
	}
	// Recreating a deleted attachment works when it is still absent, but a
	// concurrent recreation is reported as a conflict.
	if _, err := store.RestoreChecked(owner, uploaded.Filename, []byte("two"), "", false); err != nil {
		t.Fatalf("RestoreChecked deleted attachment: %v", err)
	}
	if _, err := store.RestoreChecked(owner, uploaded.Filename, []byte("three"), "", false); !errors.Is(err, adrdom.ErrAttachmentConflict) {
		t.Fatalf("RestoreChecked over recreated attachment error = %v, want ErrAttachmentConflict", err)
	}
	// An existing attachment that externally changed refuses undo restore.
	path := filepath.Join(dir, adrdom.AttachmentsDirName, owner, uploaded.Filename)
	if err := os.WriteFile(path, []byte("external"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RestoreChecked(owner, uploaded.Filename, []byte("before"), updated.Hash, true); !errors.Is(err, adrdom.ErrAttachmentConflict) {
		t.Fatalf("RestoreChecked after external edit error = %v, want ErrAttachmentConflict", err)
	}
}
