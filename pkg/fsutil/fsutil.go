// Package fsutil provides filesystem helpers shared by the DecisionForge
// packages.
package fsutil

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

// ErrBusy reports that the target file stayed locked by another process for
// the whole retry budget. Callers map it to a 503 with Retry-After instead of
// treating it as an internal error.
type ErrBusy struct {
	Path string
	Err  error
}

func (e *ErrBusy) Error() string {
	if e.Err == nil {
		return fmt.Sprintf("file %s is locked by another process", e.Path)
	}
	return fmt.Sprintf("file %s is locked by another process: %v", e.Path, e.Err)
}

// Unwrap exposes the underlying filesystem error.
func (e *ErrBusy) Unwrap() error { return e.Err }

// renameRetryBudget bounds how long a rename keeps retrying against a
// transient sharing violation. Windows readers (the corpus watcher, an editor,
// antivirus) can hold a handle just long enough that a 250 ms budget turns a
// legitimate write into a spurious 503; two seconds covers that window without
// making a genuinely locked file wait forever.
const renameRetryBudget = 2 * time.Second

// staleTempAge is how old a .df-*.tmp file must be before cleanup treats it as
// abandoned. A live writer's temp file is younger.
const staleTempAge = 10 * time.Minute

// beforeReplace is the deterministic test seam. It runs after the caller's
// final content check and immediately before the rename, which is exactly the
// window an external writer can hit. It is nil in production.
var beforeReplace func(path string)

// SetBeforeReplaceHookForTest installs the test seam and returns a restore
// function. Production code must never call it.
func SetBeforeReplaceHookForTest(fn func(path string)) func() {
	previous := beforeReplace
	beforeReplace = fn
	return func() { beforeReplace = previous }
}

// WriteFileAtomic atomically replaces the file at path with data using a temp
// file + rename in the same directory. The temp file is flushed and closed
// before it is renamed over the target, so readers never observe partial
// content. On any failure the temp file is removed.
//
// On Windows the rename is retried with jittered backoff for transient sharing
// violations. Persistent contention returns *ErrBusy, which the API maps to
// 503 + Retry-After. On POSIX the parent directory is fsynced after the
// rename so the new name survives a crash.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".df-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()

	if err := tmp.Chmod(perm); err != nil {
		return failTemp(tmp, tmpPath, fmt.Errorf("set temp file mode: %w", err))
	}
	if _, err := tmp.Write(data); err != nil {
		return failTemp(tmp, tmpPath, fmt.Errorf("write temp file: %w", err))
	}
	if err := tmp.Sync(); err != nil {
		return failTemp(tmp, tmpPath, fmt.Errorf("sync temp file: %w", err))
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp file: %w", err)
	}

	if beforeReplace != nil {
		beforeReplace(path)
	}

	if err := renameWithRetry(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	syncDir(dir)
	return nil
}

// WriteFileIfChanged writes data to path atomically unless the file already
// holds exactly these bytes. It reports whether the file was written, so
// generators can leave unchanged outputs (and their mtimes) alone.
func WriteFileIfChanged(path string, data []byte, perm os.FileMode) (bool, error) {
	existing, err := os.ReadFile(path)
	switch {
	case err == nil && bytes.Equal(existing, data):
		return false, nil
	case err != nil && !errors.Is(err, os.ErrNotExist):
		return false, fmt.Errorf("read existing file: %w", err)
	}
	if err := WriteFileAtomic(path, data, perm); err != nil {
		return false, err
	}
	return true, nil
}

func renameWithRetry(oldPath, newPath string) error {
	deadline := time.Now().Add(renameRetryBudget)
	delay := 2 * time.Millisecond
	for attempt := 0; ; attempt++ {
		err := os.Rename(oldPath, newPath)
		if err == nil {
			return nil
		}
		if !retryableRename(err) || time.Now().After(deadline) {
			if retryableRename(err) {
				return &ErrBusy{Path: newPath, Err: err}
			}
			return fmt.Errorf("rename temp file: %w", err)
		}
		jitter := time.Duration(rand.Int63n(int64(delay) + 1))
		time.Sleep(delay + jitter)
		if delay < 32*time.Millisecond {
			delay *= 2
		}
	}
}

// retryableRename reports whether a rename failure is a transient lock on
// Windows. ERROR_SHARING_VIOLATION (32), ERROR_LOCK_VIOLATION (33), and
// ERROR_ACCESS_DENIED (5) all mean "another handle is in the way right now".
func retryableRename(err error) bool {
	if runtime.GOOS != "windows" {
		return false
	}
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return false
	}
	switch uintptr(errno) {
	case 5, 32, 33:
		return true
	default:
		return false
	}
}

// syncDir fsyncs a directory on POSIX so a completed rename survives a crash.
// Unsupported filesystems and Windows are best-effort no-ops.
func syncDir(dir string) {
	if runtime.GOOS == "windows" {
		return
	}
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	defer d.Close()
	_ = d.Sync()
}

// WriteFileExclusive creates path with data and fails if the file already
// exists. The content is written to a temp file first and linked into place,
// so a reader never sees a partial file and two racing creates cannot both
// succeed.
func WriteFileExclusive(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".df-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	if err := tmp.Chmod(perm); err != nil {
		return failTemp(tmp, tmpPath, fmt.Errorf("set temp file mode: %w", err))
	}
	if _, err := tmp.Write(data); err != nil {
		return failTemp(tmp, tmpPath, fmt.Errorf("write temp file: %w", err))
	}
	if err := tmp.Sync(); err != nil {
		return failTemp(tmp, tmpPath, fmt.Errorf("sync temp file: %w", err))
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp file: %w", err)
	}
	if beforeReplace != nil {
		beforeReplace(path)
	}
	if err := os.Link(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		if os.IsExist(err) {
			return os.ErrExist
		}
		return fmt.Errorf("link temp file into place: %w", err)
	}
	_ = os.Remove(tmpPath)
	syncDir(dir)
	return nil
}

// CleanStaleTemp removes abandoned DecisionForge temp files older than
// staleTempAge from dir and returns the removed paths. It never touches a file
// another process is writing right now.
func CleanStaleTemp(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read directory for stale temp files: %w", err)
	}
	cutoff := time.Now().Add(-staleTempAge)
	var removed []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, ".df-") || !strings.HasSuffix(name, ".tmp") {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		path := filepath.Join(dir, name)
		if err := os.Remove(path); err != nil {
			continue
		}
		removed = append(removed, path)
	}
	return removed, nil
}

func failTemp(tmp *os.File, tmpPath string, err error) error {
	_ = tmp.Close()
	_ = os.Remove(tmpPath)
	return err
}
