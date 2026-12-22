//go:build windows

package fsutil

import (
	"syscall"
	"testing"
)

func TestRetryableRenameClassifiesWindowsErrnos(t *testing.T) {
	for _, errno := range []syscall.Errno{5, 32, 33} {
		if !retryableRename(errno) {
			t.Fatalf("retryableRename(%d) = false", errno)
		}
	}
	if retryableRename(syscall.Errno(999)) {
		t.Fatal("unexpected retryable error number")
	}
	if !retryableRename(&testWrappedErrno{errno: 32}) {
		t.Fatal("wrapped sharing violation should be retryable")
	}
}

type testWrappedErrno struct{ errno syscall.Errno }

func (e *testWrappedErrno) Error() string { return "wrapped" }
func (e *testWrappedErrno) Unwrap() error { return e.errno }
