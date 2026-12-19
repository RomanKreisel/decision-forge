package fsutil

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrUnsafePath reports a path that traverses a symlink or Windows directory
// junction, or that resolves outside the root it is confined to.
var ErrUnsafePath = errors.New("unsafe path")

// IsWithinDir reports whether target is equal to or nested within root after
// lexical cleaning. It does not resolve symlinks.
func IsWithinDir(root, target string) bool {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// CheckPathWithinRoot verifies that target is inside root and that no existing
// component below root is a symlink or Windows directory junction. Existing
// non-final components must be real directories; an existing final component
// must be a regular file or a real directory. Missing tail components are
// allowed, so callers can validate a path before creating it.
//
// The root itself may be a symlink (for example a temp directory on macOS);
// the resolved target is still required to stay within the resolved root. The
// returned path is resolved when target exists, or the resolved root joined
// with the missing tail when it does not.
func CheckPathWithinRoot(root, target string) (string, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("%w: resolve root %q: %v", ErrUnsafePath, root, err)
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", fmt.Errorf("%w: resolve target %q: %v", ErrUnsafePath, target, err)
	}
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: %s resolves outside %s", ErrUnsafePath, absTarget, absRoot)
	}

	rootInfo, rootErr := os.Lstat(absRoot)
	resolvedRoot := absRoot
	switch {
	case errors.Is(rootErr, os.ErrNotExist):
		// Nothing below a missing root can exist yet; the lexical check above
		// is the only confinement available.
		return absTarget, nil
	case rootErr != nil:
		return "", fmt.Errorf("%w: inspect root %s: %v", ErrUnsafePath, absRoot, rootErr)
	case rootInfo.Mode()&os.ModeSymlink != 0 || rootInfo.IsDir():
		resolved, evalErr := filepath.EvalSymlinks(absRoot)
		if evalErr != nil {
			return "", fmt.Errorf("%w: resolve root %s: %v", ErrUnsafePath, absRoot, evalErr)
		}
		resolvedRoot = resolved
	default:
		return "", fmt.Errorf("%w: root %s is not a directory", ErrUnsafePath, absRoot)
	}

	if rel == "." {
		return resolvedRoot, nil
	}

	parts := strings.Split(filepath.ToSlash(rel), "/")
	current := absRoot
	exists := true
	for i, part := range parts {
		current = filepath.Join(current, filepath.FromSlash(part))
		info, statErr := os.Lstat(current)
		if errors.Is(statErr, os.ErrNotExist) {
			exists = false
			break
		}
		if statErr != nil {
			return "", fmt.Errorf("%w: inspect %s: %v", ErrUnsafePath, current, statErr)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("%w: path traverses symlink %s", ErrUnsafePath, current)
		}
		if !info.IsDir() {
			if i < len(parts)-1 {
				return "", fmt.Errorf("%w: parent %s is not a regular directory", ErrUnsafePath, current)
			}
			// Windows directory junctions report a non-directory, non-regular
			// mode through Lstat. Reject those along with devices and sockets.
			if !info.Mode().IsRegular() {
				return "", fmt.Errorf("%w: %s is not a regular file or directory", ErrUnsafePath, current)
			}
		}
	}
	if !exists {
		return filepath.Join(resolvedRoot, filepath.FromSlash(rel)), nil
	}
	resolvedTarget, evalErr := filepath.EvalSymlinks(absTarget)
	if evalErr != nil {
		return "", fmt.Errorf("%w: resolve %s: %v", ErrUnsafePath, absTarget, evalErr)
	}
	if !IsWithinDir(resolvedRoot, resolvedTarget) {
		return "", fmt.Errorf("%w: %s escapes root %s", ErrUnsafePath, resolvedTarget, resolvedRoot)
	}
	return resolvedTarget, nil
}

// ValidateDirNotLinked rejects dir when it exists as a symlink or Windows
// directory junction (or any non-directory). Callers use this for a root such
// as a configured adr_dir that must itself be a real directory; parent
// components are intentionally not inspected so a legitimately symlinked
// project root remains usable. A missing directory is allowed so callers can
// create it after validating its parent chain.
func ValidateDirNotLinked(dir string) error {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("%w: resolve directory %q: %v", ErrUnsafePath, dir, err)
	}
	info, statErr := os.Lstat(absDir)
	if errors.Is(statErr, os.ErrNotExist) {
		return nil
	}
	if statErr != nil {
		return fmt.Errorf("%w: inspect directory %s: %v", ErrUnsafePath, absDir, statErr)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("%w: %s is not a real directory", ErrUnsafePath, absDir)
	}
	return nil
}

// ResolveDirWithinRoot validates target as a directory inside root without any
// symlink or junction component below root. A missing target is allowed and
// reported with exists=false; the existing parent chain is still validated.
func ResolveDirWithinRoot(root, target string) (resolved string, exists bool, err error) {
	resolved, err = CheckPathWithinRoot(root, target)
	if err != nil {
		return "", false, err
	}
	info, statErr := os.Lstat(resolved)
	if errors.Is(statErr, os.ErrNotExist) {
		return resolved, false, nil
	}
	if statErr != nil {
		return "", false, fmt.Errorf("%w: inspect %s: %v", ErrUnsafePath, resolved, statErr)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return "", false, fmt.Errorf("%w: %s is not a regular directory", ErrUnsafePath, resolved)
	}
	return resolved, true, nil
}

// ResolveFileWithinRoot validates that target is an existing regular file
// inside root without any symlink or junction component below root. A missing
// file returns an error matching os.ErrNotExist.
func ResolveFileWithinRoot(root, target string) (string, error) {
	resolved, err := CheckPathWithinRoot(root, target)
	if err != nil {
		return "", err
	}
	info, statErr := os.Lstat(resolved)
	if statErr != nil {
		return "", statErr
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return "", fmt.Errorf("%w: %s is not a regular file", ErrUnsafePath, resolved)
	}
	return resolved, nil
}
