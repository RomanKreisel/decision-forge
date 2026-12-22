//go:build !windows

package fsutil

import (
	"path/filepath"
	"testing"
)

func TestSyncDirBestEffort(t *testing.T) {
	syncDir(t.TempDir())
	syncDir(filepath.Join(t.TempDir(), "missing"))
}
