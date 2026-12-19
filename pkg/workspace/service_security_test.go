package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func linkDirectoryForWorkspaceTest(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err == nil {
		return
	} else if runtime.GOOS != "windows" {
		t.Skipf("directory symlinks are unavailable: %v", err)
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Skipf("directory symlinks and junctions are unavailable: %v: %s", err, strings.TrimSpace(string(out)))
	}
}

func TestCleanupOrphansRejectsSymlinkedAttachmentsRoot(t *testing.T) {
	svc, adrDir := newTestService(t)
	outside := t.TempDir()
	precious := filepath.Join(outside, "important.txt")
	if err := os.WriteFile(precious, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	orphanDir := filepath.Join(outside, "33333333-3333-4333-8333-333333333333")
	if err := os.MkdirAll(orphanDir, 0o755); err != nil {
		t.Fatal(err)
	}
	orphan := filepath.Join(orphanDir, "old.png")
	if err := os.WriteFile(orphan, []byte("PNG"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDirectoryForWorkspaceTest(t, outside, filepath.Join(adrDir, "attachments"))

	if _, err := svc.Cleanup(CleanupRequest{Scopes: []string{ScopeOrphans}, Confirm: true}); err == nil {
		t.Fatal("Cleanup accepted a symlinked/junctioned attachments root")
	}
	if _, err := os.Stat(precious); err != nil {
		t.Fatalf("cleanup deleted an outside file: %v", err)
	}
	if _, err := os.Stat(orphan); err != nil {
		t.Fatalf("cleanup deleted an outside file through a linked attachments root: %v", err)
	}
}

func TestCleanupCacheRejectsSymlinkedCacheRoots(t *testing.T) {
	for _, sub := range []string{".summaries", ".embeddings"} {
		t.Run(sub, func(t *testing.T) {
			svc, adrDir := newTestService(t)
			outside := t.TempDir()
			precious := filepath.Join(outside, "precious.dat")
			if err := os.WriteFile(precious, []byte("keep"), 0o644); err != nil {
				t.Fatal(err)
			}
			linkDirectoryForWorkspaceTest(t, outside, filepath.Join(adrDir, sub))

			if _, err := svc.Cleanup(CleanupRequest{Scopes: []string{ScopeCache}, Confirm: true}); err == nil {
				t.Fatalf("Cleanup accepted a symlinked/junctioned %s root", sub)
			}
			if _, err := os.Stat(precious); err != nil {
				t.Fatalf("cache cleanup deleted an outside file: %v", err)
			}
		})
	}
}

func TestCleanupOrphansKeepsAttachmentsOfUppercaseMarkdownADR(t *testing.T) {
	svc, adrDir := newTestService(t)
	const id = "44444444-4444-4444-8444-444444444444"
	attachmentDir := filepath.Join(adrDir, "attachments", id)
	if err := os.MkdirAll(attachmentDir, 0o755); err != nil {
		t.Fatal(err)
	}
	attachment := filepath.Join(attachmentDir, "diagram.png")
	if err := os.WriteFile(attachment, []byte("PNG"), 0o644); err != nil {
		t.Fatal(err)
	}
	content := "---\nid: " + id + "\nstatus: accepted\ndate: 2026-01-01\n---\n\n# Uppercase Extension\n\nBody.\n"
	if err := os.WriteFile(filepath.Join(adrDir, "uppercase_"+id+".MD"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	status, err := svc.Status()
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	for _, scope := range status.Scopes {
		if scope.Scope == ScopeOrphans && scope.Count != 0 {
			t.Fatalf("orphan count = %d, want 0 for an uppercase .MD ADR", scope.Count)
		}
	}
	if _, err := svc.Cleanup(CleanupRequest{Scopes: []string{ScopeOrphans}, Confirm: true}); err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if _, err := os.Stat(attachment); err != nil {
		t.Fatalf("cleanup deleted attachments of an uppercase .MD ADR: %v", err)
	}
}
