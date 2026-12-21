package rag

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

func TestRAGRejectsLinkedADRPathAndMarkdownEntry(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	const id = "11111111-1111-4111-8111-111111111111"
	content := "---\nid: " + id + "\nstatus: accepted\ndate: 2026-01-01\n---\n\n# Outside\n\nBody.\n"
	outsidePath := filepath.Join(outside, "outside_"+id+".md")
	if err := os.WriteFile(outsidePath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDirectoryForRAGTest(t, outside, filepath.Join(dir, "linked"))
	service := NewService(dir, "model", &fakeEmbedder{})
	if err := service.RecalculateOne(context.Background(), filepath.Join(dir, "linked", "outside_"+id+".md")); !errors.Is(err, fsutil.ErrUnsafePath) {
		t.Fatalf("RecalculateOne err = %v, want ErrUnsafePath", err)
	}

	linkDir := t.TempDir()
	if err := os.Symlink(outsidePath, filepath.Join(linkDir, "linked.md")); err != nil {
		t.Skipf("file symlinks are unavailable: %v", err)
	}
	if _, err := readDocuments(linkDir); err == nil || (!errors.Is(err, fsutil.ErrUnsafePath) && !strings.Contains(err.Error(), "symlink")) {
		t.Fatalf("readDocuments err = %v, want link refusal", err)
	}
}
