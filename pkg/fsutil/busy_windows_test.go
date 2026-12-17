//go:build windows

package fsutil

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// holdWithoutDeleteShare opens path so that a concurrent rename cannot replace
// it. os.Open shares delete access on Windows, which would not block the
// rename, so the raw CreateFile call is required.
func holdWithoutDeleteShare(t *testing.T, path string) windows.Handle {
	t.Helper()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatalf("utf16: %v", err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatalf("hold file: %v", err)
	}
	return h
}

func TestWriteFileAtomic_RetriesPastTransientLock(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")
	if err := os.WriteFile(path, []byte("old\n"), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	h := holdWithoutDeleteShare(t, path)
	go func() {
		time.Sleep(30 * time.Millisecond)
		_ = windows.CloseHandle(h)
	}()

	if err := WriteFileAtomic(path, []byte("new\n"), 0o644); err != nil {
		t.Fatalf("WriteFileAtomic under transient lock: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(data) != "new\n" {
		t.Fatalf("content = %q, want new", data)
	}
}

func TestWriteFileAtomic_PersistentLockIsBusy(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")
	if err := os.WriteFile(path, []byte("old\n"), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	h := holdWithoutDeleteShare(t, path)
	defer windows.CloseHandle(h)

	err := WriteFileAtomic(path, []byte("new\n"), 0o644)
	var busy *ErrBusy
	if !errors.As(err, &busy) {
		t.Fatalf("error = %v, want *ErrBusy", err)
	}
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("read: %v", readErr)
	}
	if string(data) != "old\n" {
		t.Errorf("content = %q, want the original bytes", data)
	}
}
