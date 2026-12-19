package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCleanupOrphansKeepsAttachmentsOfUnparseableADR(t *testing.T) {
	svc, adrDir := newTestService(t)
	const id = "11111111-1111-4111-8111-111111111111"
	createADR(t, svc, id, "Broken Later", "## Context\n\nBody.\n")

	attachmentDir := filepath.Join(adrDir, "attachments", id)
	if err := os.MkdirAll(attachmentDir, 0o755); err != nil {
		t.Fatal(err)
	}
	attachment := filepath.Join(attachmentDir, "diagram.png")
	if err := os.WriteFile(attachment, []byte("PNG"), 0o644); err != nil {
		t.Fatal(err)
	}

	// An external writer leaves the ADR temporarily unparseable (for example a
	// half-applied merge). The file still names its UUID and its attachments
	// are referenced by that record, so cleanup must not treat them as orphans.
	adrPath := filepath.Join(adrDir, "broken-later_"+id+".md")
	if err := os.WriteFile(adrPath, []byte("---\nid: "+id+"\nstatus: [broken\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	status, err := svc.Status()
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	for _, scope := range status.Scopes {
		if scope.Scope == ScopeOrphans && scope.Count != 0 {
			t.Fatalf("orphan count = %d, want 0 while the owning ADR exists but is unparseable", scope.Count)
		}
	}
	if _, err := svc.Cleanup(CleanupRequest{Scopes: []string{ScopeOrphans}, Confirm: true}); err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if _, err := os.Stat(attachment); err != nil {
		t.Fatalf("cleanup deleted an attachment whose owning ADR still exists: %v", err)
	}
}
