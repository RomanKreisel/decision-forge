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

// resolveRootDir resolves an existing root directory. The root itself may be a
// symlink or a Windows junction; both are followed only to obtain the resolved
// root path. Missing roots are reported with exists=false.
func resolveRootDir(absRoot string) (resolved string, exists bool, err error) {
	info, statErr := os.Lstat(absRoot)
	if errors.Is(statErr, os.ErrNotExist) {
		return absRoot, false, nil
	}
	if statErr != nil {
		return "", false, fmt.Errorf("%w: inspect root %s: %v", ErrUnsafePath, absRoot, statErr)
	}
	_ = info
	followed, followErr := os.Stat(absRoot)
	if followErr != nil {
		return "", false, fmt.Errorf("%w: resolve root %s: %v", ErrUnsafePath, absRoot, followErr)
	}
	if !followed.IsDir() {
		return "", false, fmt.Errorf("%w: root %s is not a directory", ErrUnsafePath, absRoot)
	}
	resolved, resolveErr := resolvePathInternal(absRoot, false, 0)
	if resolveErr != nil {
		return "", false, fmt.Errorf("%w: resolve root %s: %v", ErrUnsafePath, absRoot, resolveErr)
	}
	return resolved, true, nil
}

// resolvePathInternal resolves every symlink and Windows junction along path.
// filepath.EvalSymlinks does not resolve junctions reliably on Windows (and
// fails on paths below a junction), so fsutil walks components and reads link
// targets directly. Missing tails are allowed only when allowMissing is true.
func resolvePathInternal(path string, allowMissing bool, depth int) (string, error) {
	if depth > 64 {
		return "", fmt.Errorf("%w: too many link levels resolving %s", ErrUnsafePath, path)
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	clean := filepath.Clean(absPath)
	volume := filepath.VolumeName(clean)
	rest := strings.TrimPrefix(clean, volume)
	parts := strings.Split(strings.Trim(rest, string(filepath.Separator)), string(filepath.Separator))
	current := volume + string(filepath.Separator)
	if volume == "" {
		current = string(filepath.Separator)
	}
	for i, part := range parts {
		if part == "" || part == "." {
			continue
		}
		next := filepath.Join(current, part)
		info, statErr := os.Lstat(next)
		if errors.Is(statErr, os.ErrNotExist) {
			if !allowMissing {
				return "", statErr
			}
			joined := next
			for _, remaining := range parts[i+1:] {
				if remaining != "" && remaining != "." {
					joined = filepath.Join(joined, remaining)
				}
			}
			return filepath.Clean(joined), nil
		}
		if statErr != nil {
			return "", statErr
		}
		target := ""
		if info.Mode()&os.ModeSymlink != 0 {
			target, err = os.Readlink(next)
			if err != nil {
				return "", err
			}
		} else if !info.IsDir() && !info.Mode().IsRegular() {
			// Windows directory junctions report neither symlink nor directory
			// through Lstat; os.Readlink still returns the reparse target.
			if readTarget, readErr := os.Readlink(next); readErr == nil {
				target = readTarget
			}
		}
		if target != "" {
			if !filepath.IsAbs(target) {
				target = filepath.Join(filepath.Dir(next), target)
			}
			combined := []string{target}
			combined = append(combined, parts[i+1:]...)
			return resolvePathInternal(filepath.Join(combined...), allowMissing, depth+1)
		}
		current = next
	}
	return filepath.Clean(current), nil
}

// ResolvePathAllowMissing resolves every symlink and junction in the deepest
// existing ancestor of path and appends the missing tail. It never creates
// anything.
func ResolvePathAllowMissing(path string) (string, error) {
	return resolvePathInternal(path, true, 0)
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

	resolvedRoot, rootExists, rootErr := resolveRootDir(absRoot)
	if rootErr != nil {
		return "", rootErr
	}
	if !rootExists {
		// Nothing below a missing root can exist yet; the lexical check above
		// is the only confinement available.
		return absTarget, nil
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
	resolvedTarget, resolveErr := resolvePathInternal(absTarget, false, 0)
	if resolveErr != nil {
		return "", fmt.Errorf("%w: resolve %s: %v", ErrUnsafePath, absTarget, resolveErr)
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
