//go:build !windows

package fsutil

import "fmt"

func retryableRename(error) bool { return false }

func renameFailed(_ string, err error) error {
	return fmt.Errorf("rename temp file: %w", err)
}
