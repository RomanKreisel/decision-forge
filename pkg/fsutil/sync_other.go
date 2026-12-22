//go:build !windows

package fsutil

import "os"

// syncDir fsyncs a directory on POSIX so a completed rename survives a crash.
// Unsupported filesystems are best-effort no-ops.
func syncDir(dir string) {
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	defer d.Close()
	_ = d.Sync()
}
