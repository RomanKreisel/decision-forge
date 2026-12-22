//go:build windows

package fsutil

// syncDir is a best-effort no-op on Windows, which has no directory fsync.
func syncDir(dir string) { _ = dir }
