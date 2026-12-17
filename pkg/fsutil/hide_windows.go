//go:build windows

package fsutil

import "syscall"

// HidePath marks path as hidden in Explorer. Best effort: the filesystem may
// not support attributes and callers treat hiding as cosmetic.
func HidePath(path string) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return
	}
	_ = syscall.SetFileAttributes(p, syscall.FILE_ATTRIBUTE_HIDDEN)
}
