//go:build !windows

package fsutil

// HidePath is a no-op outside Windows; dot-directories are already hidden in
// file managers that honor the convention.
func HidePath(string) {}
