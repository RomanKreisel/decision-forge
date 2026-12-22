package fsutil

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type fakeTempFile struct {
	name     string
	chmodErr error
	writeErr error
	syncErr  error
	closeErr error
	closed   int
}

func (f *fakeTempFile) Name() string { return f.name }
func (f *fakeTempFile) Chmod(os.FileMode) error {
	return f.chmodErr
}
func (f *fakeTempFile) Write(p []byte) (int, error) {
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	return len(p), nil
}
func (f *fakeTempFile) Sync() error { return f.syncErr }
func (f *fakeTempFile) Close() error {
	f.closed++
	return f.closeErr
}

func TestAtomicTempFileErrorPaths(t *testing.T) {
	boom := errors.New("boom")
	cases := []struct {
		name  string
		setup func(*fakeTempFile)
	}{
		{"chmod", func(f *fakeTempFile) { f.chmodErr = boom }},
		{"write", func(f *fakeTempFile) { f.writeErr = boom }},
		{"sync", func(f *fakeTempFile) { f.syncErr = boom }},
		{"close", func(f *fakeTempFile) { f.closeErr = boom }},
	}
	for _, tc := range cases {
		t.Run("atomic "+tc.name, func(t *testing.T) {
			dir := t.TempDir()
			fake := &fakeTempFile{name: filepath.Join(dir, ".df-fake.tmp")}
			tc.setup(fake)
			withFS(t, func(h *fsHooks) {
				h.createTemp = func(string) (tempFile, error) { return fake, nil }
			})
			err := WriteFileAtomic(filepath.Join(dir, "out.txt"), []byte("data"), 0o644)
			if !errors.Is(err, boom) {
				t.Fatalf("WriteFileAtomic = %v", err)
			}
			if fake.closed == 0 {
				t.Fatal("temp file was not closed")
			}
		})
		t.Run("exclusive "+tc.name, func(t *testing.T) {
			dir := t.TempDir()
			fake := &fakeTempFile{name: filepath.Join(dir, ".df-fake.tmp")}
			tc.setup(fake)
			withFS(t, func(h *fsHooks) {
				h.createTemp = func(string) (tempFile, error) { return fake, nil }
			})
			err := WriteFileExclusive(filepath.Join(dir, "out.txt"), []byte("data"), 0o644)
			if !errors.Is(err, boom) {
				t.Fatalf("WriteFileExclusive = %v", err)
			}
			if fake.closed == 0 {
				t.Fatal("temp file was not closed")
			}
		})
	}

	t.Run("create temp errors", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			h.createTemp = func(string) (tempFile, error) { return nil, boom }
		})
		path := filepath.Join(t.TempDir(), "out.txt")
		if err := WriteFileAtomic(path, []byte("x"), 0o644); !errors.Is(err, boom) {
			t.Fatalf("WriteFileAtomic = %v", err)
		}
		if err := WriteFileExclusive(path, []byte("x"), 0o644); !errors.Is(err, boom) {
			t.Fatalf("WriteFileExclusive = %v", err)
		}
	})

	t.Run("write if changed propagates atomic failure", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			h.createTemp = func(string) (tempFile, error) { return nil, boom }
		})
		path := filepath.Join(t.TempDir(), "out.txt")
		changed, err := WriteFileIfChanged(path, []byte("x"), 0o644)
		if !errors.Is(err, boom) || changed {
			t.Fatalf("WriteFileIfChanged = %v %v", changed, err)
		}
	})
}

func TestWriteFileExclusiveHooksAndLinkErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "exclusive.txt")
	var hookCalls []string
	restore := SetBeforeReplaceHookForTest(func(p string) { hookCalls = append(hookCalls, p) })
	defer restore()
	if err := WriteFileExclusive(path, []byte("data"), 0o644); err != nil {
		t.Fatalf("WriteFileExclusive = %v", err)
	}
	if len(hookCalls) != 1 || hookCalls[0] != path {
		t.Fatalf("hook calls = %v, want [%s]", hookCalls, path)
	}

	boom := errors.New("boom")
	other := filepath.Join(t.TempDir(), "other.txt")
	withFS(t, func(h *fsHooks) {
		h.link = func(string, string) error { return boom }
	})
	if err := WriteFileExclusive(other, []byte("data"), 0o644); !errors.Is(err, boom) {
		t.Fatalf("WriteFileExclusive link error = %v", err)
	}
}

func TestCleanStaleTempErrorPaths(t *testing.T) {
	boom := errors.New("boom")
	t.Run("read dir error", func(t *testing.T) {
		withFS(t, func(h *fsHooks) {
			h.readDir = func(string) ([]os.DirEntry, error) { return nil, boom }
		})
		if _, err := CleanStaleTemp("dir"); !errors.Is(err, boom) {
			t.Fatalf("CleanStaleTemp = %v", err)
		}
	})
	t.Run("remove error skips file", func(t *testing.T) {
		old := fakeInfo{
			name: ".df-old.tmp",
			mod:  time.Now().Add(-2 * staleTempAge),
		}
		withFS(t, func(h *fsHooks) {
			h.readDir = func(string) ([]os.DirEntry, error) {
				return []os.DirEntry{fakeDirEntry{name: ".df-old.tmp", info: old}}, nil
			}
			h.remove = func(string) error { return boom }
		})
		removed, err := CleanStaleTemp("dir")
		if err != nil || len(removed) != 0 {
			t.Fatalf("CleanStaleTemp = %v %v", removed, err)
		}
	})
}

func TestRenameRetryClassificationAndFailure(t *testing.T) {
	if retryableRename(errors.New("plain")) {
		t.Fatal("plain error classified as retryable")
	}
	boom := errors.New("boom")
	if err := renameFailed("target", boom); !errors.Is(err, boom) {
		t.Fatalf("renameFailed = %v", err)
	}
	withFS(t, func(h *fsHooks) {
		h.rename = func(string, string) error { return boom }
	})
	if err := renameWithRetry("old", "new"); !errors.Is(err, boom) {
		t.Fatalf("renameWithRetry = %v", err)
	}
}
