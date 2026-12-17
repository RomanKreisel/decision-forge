//go:build !windows

package workspace

import "testing"

// lockFileWithoutDelete is a no-op on platforms without Windows sharing
// semantics; canLockFiles makes the test skip there.
func lockFileWithoutDelete(t *testing.T, path string) func() { return func() {} }

func canLockFiles() bool { return false }
