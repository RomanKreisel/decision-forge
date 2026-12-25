package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServiceInventoryCacheStatusAndCleanupBranches(t *testing.T) {
	svc, adrDir := newTestService(t)
	createADR(t, svc, "11111111-1111-4111-8111-111111111111", "Kept", "Body.\n")
	if svc.ADRDir() != adrDir || svc.ProjectRoot() == "" {
		t.Fatalf("service paths = %q %q", svc.ADRDir(), svc.ProjectRoot())
	}
	entries, _, err := svc.List()
	if err != nil || len(entries) != 1 {
		t.Fatalf("List = %d entries, err=%v", len(entries), err)
	}

	for _, sub := range []string{".embeddings", ".summaries"} {
		dir := filepath.Join(adrDir, sub)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "cache.json"), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// An unparseable file with a UUID filename produces diagnostics and still
	// protects its attachment folder from orphan cleanup.
	const brokenID = "22222222-2222-4222-8222-222222222222"
	if err := os.WriteFile(filepath.Join(adrDir, "broken_"+brokenID+".md"), []byte("not an ADR"), 0o644); err != nil {
		t.Fatal(err)
	}
	attachments := filepath.Join(adrDir, "attachments")
	orphanOwner := "33333333-3333-4333-8333-333333333333"
	orphanDir := filepath.Join(attachments, orphanOwner)
	if err := os.MkdirAll(orphanDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(orphanDir, "orphan.png"), []byte("orphan"), 0o644); err != nil {
		t.Fatal(err)
	}
	legacyOrphan := filepath.Join(attachments, "legacy.png")
	if err := os.WriteFile(legacyOrphan, []byte("legacy"), 0o644); err != nil {
		t.Fatal(err)
	}
	protectedOwner := filepath.Join(attachments, brokenID)
	if err := os.MkdirAll(protectedOwner, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(protectedOwner, "keep.png"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	// External files were added after the repository snapshot was built; a
	// watcher hint or manual reload refreshes the metadata index.
	if err := svc.Repo().Reload(); err != nil {
		t.Fatalf("Reload: %v", err)
	}

	status, err := svc.Status()
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	counts := map[string]int{}
	for _, scope := range status.Scopes {
		counts[scope.Scope] = scope.Count
	}
	if counts[ScopeCache] != 2 || counts[ScopeOrphans] != 2 {
		t.Fatalf("scope counts = %v, want two cache files and two orphan files", counts)
	}
	if len(status.Diagnostics) == 0 {
		t.Fatal("Status omitted the unparseable corpus diagnostic")
	}
	cacheStatus, err := svc.CacheStatus()
	if err != nil || cacheStatus.Count != 2 || cacheStatus.Scope != ScopeCache {
		t.Fatalf("CacheStatus = %+v, err=%v", cacheStatus, err)
	}

	dry, err := svc.Cleanup(CleanupRequest{Scopes: []string{ScopeCache, ScopeOrphans}, DryRun: true})
	if err != nil || !dry.DryRun || len(dry.Results) != 2 {
		t.Fatalf("dry cleanup = %+v, err=%v", dry, err)
	}
	if _, err := os.Stat(legacyOrphan); err != nil {
		t.Fatalf("dry-run removed an orphan: %v", err)
	}
	noop, err := svc.Cleanup(CleanupRequest{Scopes: []string{"unknown-scope"}, Confirm: true})
	if err != nil || len(noop.Results) != 0 {
		t.Fatalf("unknown scope cleanup = %+v, err=%v", noop, err)
	}

	cleaned, err := svc.Cleanup(CleanupRequest{Scopes: []string{ScopeCache, ScopeOrphans}, Confirm: true})
	if err != nil || len(cleaned.Results) != 2 {
		t.Fatalf("cleanup = %+v, err=%v", cleaned, err)
	}
	if _, err := os.Stat(orphanDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("orphan owner folder still exists: %v", err)
	}
	if _, err := os.Stat(legacyOrphan); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("legacy orphan still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(protectedOwner, "keep.png")); err != nil {
		t.Fatalf("cleanup removed an attachment owned by an unparseable ADR: %v", err)
	}
}

func TestServiceRejectsADRDirOutsideProject(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	svc := Open(root, outside)
	if _, err := svc.Status(); err == nil || !strings.Contains(err.Error(), "ADR directory") {
		t.Fatalf("Status with escaped ADR dir = %v", err)
	}
}

func TestFilenameUUIDAndOwnerValidationHelpers(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"
	if got, ok := adrFilenameUUID("slug_" + id + ".MD"); !ok || got != id {
		t.Fatalf("adrFilenameUUID uppercase extension = %q, %v", got, ok)
	}
	if got, ok := adrFilenameUUID("slug_" + id + ".md"); !ok || got != id {
		t.Fatalf("adrFilenameUUID = %q, %v", got, ok)
	}
	if _, ok := adrFilenameUUID("not-an-adr.md"); ok {
		t.Fatal("adrFilenameUUID accepted a non-ADR filename")
	}
	if !validAttachmentOwner(id) {
		t.Fatal("validAttachmentOwner rejected a lowercased UUID")
	}
	for _, invalid := range []string{"short", "11111111-1111-4111-8111-11111111111g", "11111111_1111_4111_8111_111111111111"} {
		if validAttachmentOwner(invalid) {
			t.Errorf("validAttachmentOwner(%q) = true, want false", invalid)
		}
	}
}
