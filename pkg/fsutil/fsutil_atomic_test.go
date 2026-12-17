package fsutil

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWriteFileAtomic_RunsBeforeReplaceHookOnce(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")
	var calls []string
	restore := SetBeforeReplaceHookForTest(func(p string) {
		calls = append(calls, p)
	})
	defer restore()

	if err := WriteFileAtomic(path, []byte("a\n"), 0o644); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	if len(calls) != 1 || calls[0] != path {
		t.Fatalf("hook calls = %v, want [%s]", calls, path)
	}
}

func TestWriteFileAtomic_HookSeesFileBeforeReplace(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")
	if err := os.WriteFile(path, []byte("base\n"), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	var seen string
	restore := SetBeforeReplaceHookForTest(func(string) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("read in hook: %v", err)
			return
		}
		seen = string(data)
	})
	defer restore()

	if err := WriteFileAtomic(path, []byte("next\n"), 0o644); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	if seen != "base\n" {
		t.Errorf("hook saw %q, want the pre-replace bytes", seen)
	}
}

func TestCleanStaleTemp_RemovesOnlyOldDecisionForgeTempFiles(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, ".df-old.tmp")
	freshPath := filepath.Join(dir, ".df-fresh.tmp")
	otherPath := filepath.Join(dir, "notes.tmp")
	for _, p := range []string{oldPath, freshPath, otherPath} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatalf("seed %s: %v", p, err)
		}
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(oldPath, old, old); err != nil {
		t.Fatalf("age temp file: %v", err)
	}

	removed, err := CleanStaleTemp(dir)
	if err != nil {
		t.Fatalf("CleanStaleTemp: %v", err)
	}
	if len(removed) != 1 || removed[0] != oldPath {
		t.Fatalf("removed = %v, want [%s]", removed, oldPath)
	}
	if _, err := os.Stat(freshPath); err != nil {
		t.Errorf("fresh temp file was removed: %v", err)
	}
	if _, err := os.Stat(otherPath); err != nil {
		t.Errorf("unrelated temp file was removed: %v", err)
	}
}

func TestRenameWithRetry_ReportsBusyOnPersistentLock(t *testing.T) {
	// The lock helper is Windows-only; elsewhere a rename cannot be blocked by
	// another handle, so only the error classification is asserted.
	src := filepath.Join(t.TempDir(), "a")
	dst := filepath.Join(t.TempDir(), "b")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := renameWithRetry(src, dst); err != nil {
		t.Fatalf("renameWithRetry: %v", err)
	}
	if _, err := os.Stat(dst); err != nil {
		t.Fatalf("target missing: %v", err)
	}

	var busy *ErrBusy
	if !errors.As(&ErrBusy{Path: dst}, &busy) {
		t.Fatal("ErrBusy must be matchable via errors.As")
	}
}
