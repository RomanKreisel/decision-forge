//go:build windows

package fsutil

import (
	"errors"
	"fmt"
	"syscall"
)

// retryableRename reports whether a rename failure is a transient lock on
// Windows. ERROR_SHARING_VIOLATION (32), ERROR_LOCK_VIOLATION (33), and
// ERROR_ACCESS_DENIED (5) all mean "another handle is in the way right now".
func retryableRename(err error) bool {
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

func renameFailed(newPath string, err error) error {
	if retryableRename(err) {
		return &ErrBusy{Path: newPath, Err: err}
	}
	return fmt.Errorf("rename temp file: %w", err)
}
