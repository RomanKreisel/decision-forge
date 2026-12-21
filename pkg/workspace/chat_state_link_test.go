package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

func TestCleanupChatStateRejectsLinkedChatDirectory(t *testing.T) {
	root := t.TempDir()
	adrDir := filepath.Join(root, "docs", "adr")
	if err := os.MkdirAll(adrDir, 0o755); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(root, ".decision-forge")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	precious := filepath.Join(outside, "transcript.jsonl")
	if err := os.WriteFile(precious, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDirectoryForWorkspaceTest(t, outside, filepath.Join(state, "chat"))

	svc := Open(root, adrDir)
	if _, err := svc.Cleanup(CleanupRequest{Scopes: []string{ScopeChatState}, Confirm: true}); !errors.Is(err, fsutil.ErrUnsafePath) {
		t.Fatalf("Cleanup err = %v, want ErrUnsafePath", err)
	}
	if data, err := os.ReadFile(precious); err != nil || string(data) != "keep" {
		t.Fatalf("outside chat state changed: %q %v", data, err)
	}
}

func TestCleanupChatStateRejectsLinkedStateRoot(t *testing.T) {
	root := t.TempDir()
	adrDir := filepath.Join(root, "docs", "adr")
	if err := os.MkdirAll(adrDir, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	linkDirectoryForWorkspaceTest(t, outside, filepath.Join(root, ".decision-forge"))

	svc := Open(root, adrDir)
	if _, err := svc.Cleanup(CleanupRequest{Scopes: []string{ScopeChatState}, Confirm: true}); !errors.Is(err, fsutil.ErrUnsafePath) {
		t.Fatalf("Cleanup err = %v, want ErrUnsafePath", err)
	}
}
