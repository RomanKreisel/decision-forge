package fsutil

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCorpusReaderEnforcesSharedLimit(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "adr.md")
	if err := os.WriteFile(path, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	data, err := ReadCorpusFileWithinRoot(root, path)
	if err != nil || string(data) != "ok" {
		t.Fatalf("ReadCorpusFileWithinRoot = %q, %v", data, err)
	}
	if err := os.Truncate(path, MaxCorpusFileBytes+1); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadCorpusFileWithinRoot(root, path); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("oversized corpus read error = %v, want ErrFileTooLarge", err)
	}
	if _, err := ReadCorpusFileLimitWithinRoot(root, path, 8<<20); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("explicit-limit read error = %v, want ErrFileTooLarge", err)
	}
	if _, err := ReadCorpusFileLimitWithinRoot(root, path, MaxAttachmentFileBytes); err != nil {
		t.Fatalf("attachment-limit read of 8 MiB file failed: %v", err)
	}
}
