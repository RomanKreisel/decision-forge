//go:build windows

package workspace

import (
	"testing"

	"golang.org/x/sys/windows"
)

// lockFileWithoutDelete opens path so that a concurrent delete or rename fails
// with a sharing violation. Go's os.Open shares delete access, so the raw
// CreateFile call is required.
func lockFileWithoutDelete(t *testing.T, path string) func() {
	t.Helper()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatalf("utf16: %v", err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatalf("lock file: %v", err)
	}
	return func() { _ = windows.CloseHandle(h) }
}

// canLockFiles reports whether the platform can make a delete fail.
func canLockFiles() bool { return true }
