package fsutil

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// StateDirName is the project state directory DecisionForge owns below a
// project root.
const StateDirName = ".decision-forge"

var (
	// ErrFileTooLarge reports a file over the configured stable-read limit.
	ErrFileTooLarge = errors.New("file exceeds the maximum size")
	// ErrFileNotRegular reports a non-regular file (for example a directory or
	// device) where a regular file was expected.
	ErrFileNotRegular = errors.New("file is not a regular file")
)

// ResolveRoot returns the resolved absolute path of root. The root itself may
// be a symlink or junction; resolving it lets callers normalize keys such as
// the in-process project lock. A missing root resolves to its cleaned absolute
// path.
func ResolveRoot(root string) (string, error) {
	absRoot, err := fs.abs(root)
	if err != nil {
		return "", fmt.Errorf("%w: resolve root %q: %v", ErrUnsafePath, root, err)
	}
	resolved, exists, resolveErr := resolveRootDir(absRoot)
	if resolveErr != nil {
		return "", resolveErr
	}
	if !exists {
		return absRoot, nil
	}
	return resolved, nil
}

// ResolveLinkedDir resolves a directory that is itself allowed to be a link
// (for example an opted-in shared adr_dir) and verifies the target is a real
// directory. Links below the returned target are still validated by the
// root-scoped helpers.
func ResolveLinkedDir(dir string) (string, error) {
	absDir, err := fs.abs(dir)
	if err != nil {
		return "", fmt.Errorf("%w: resolve directory %q: %v", ErrUnsafePath, dir, err)
	}
	resolved, err := resolvePathInternal(absDir, false, 0)
	if err != nil {
		return "", fmt.Errorf("%w: resolve directory %q: %v", ErrUnsafePath, dir, err)
	}
	info, err := fs.stat(resolved)
	if err != nil {
		return "", fmt.Errorf("%w: inspect directory %q: %v", ErrUnsafePath, dir, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%w: %s is not a directory", ErrUnsafePath, resolved)
	}
	return resolved, nil
}

// ResolveStateRoot validates the project's .decision-forge state root and its
// shared config file. A missing state directory is allowed so init can create
// it. An existing state directory or config.yml may not be a symlink or
// Windows directory junction below the project root.
func ResolveStateRoot(projectRoot string) (string, error) {
	absRoot, err := fs.abs(projectRoot)
	if err != nil {
		return "", fmt.Errorf("%w: resolve project root %q: %v", ErrUnsafePath, projectRoot, err)
	}
	stateDir := filepath.Join(absRoot, StateDirName)
	resolved, exists, err := ResolveDirWithinRoot(absRoot, stateDir)
	if err != nil {
		return "", err
	}
	if !exists {
		return resolved, nil
	}
	for _, name := range []string{"config.yml"} {
		path := filepath.Join(resolved, name)
		if _, fileErr := ResolveFileWithinRoot(resolved, path); fileErr != nil && !errors.Is(fileErr, os.ErrNotExist) {
			return "", fileErr
		}
	}
	return resolved, nil
}

// ValidateStateRoot validates the project's .decision-forge state root and its
// own config files. See ResolveStateRoot.
func ValidateStateRoot(projectRoot string) error {
	_, err := ResolveStateRoot(projectRoot)
	return err
}

// ReadFileWithinRoot reads path after validating that it is a regular file
// inside root without any link component below root.
func ReadFileWithinRoot(root, path string) ([]byte, error) {
	resolved, err := ResolveFileWithinRoot(root, path)
	if err != nil {
		return nil, err
	}
	return fs.readFile(resolved)
}

// ReadFileLimitWithinRoot reads path like ReadFileWithinRoot, refusing files
// larger than max bytes. A non-positive max means no limit.
func ReadFileLimitWithinRoot(root, path string, max int64) ([]byte, error) {
	resolved, err := ResolveFileWithinRoot(root, path)
	if err != nil {
		return nil, err
	}
	info, err := fs.lstat(resolved)
	if err != nil {
		return nil, err
	}
	if max > 0 && info.Size() > max {
		return nil, fmt.Errorf("%w: %s is %d bytes (limit %d)", ErrFileTooLarge, resolved, info.Size(), max)
	}
	file, err := fs.open(resolved)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if max <= 0 {
		return io.ReadAll(file)
	}
	data, err := io.ReadAll(io.LimitReader(file, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, fmt.Errorf("%w: %s exceeds %d bytes", ErrFileTooLarge, resolved, max)
	}
	return data, nil
}

// OpenWithinRoot opens an existing regular file inside root for reading.
func OpenWithinRoot(root, path string) (*os.File, error) {
	resolved, err := ResolveFileWithinRoot(root, path)
	if err != nil {
		return nil, err
	}
	return fs.open(resolved)
}

// OpenFileWithinRoot opens path inside root with flag and perm after validating
// the path. Existing targets must be regular files and every existing
// component below root must be a real directory. With os.O_CREATE a missing
// final component is allowed only after the existing parent chain validates.
func OpenFileWithinRoot(root, path string, flag int, perm os.FileMode) (*os.File, error) {
	var resolved string
	var err error
	if flag&os.O_CREATE != 0 {
		resolved, err = CheckPathWithinRoot(root, path)
	} else {
		resolved, err = ResolveFileWithinRoot(root, path)
	}
	if err != nil {
		return nil, err
	}
	return fs.openFile(resolved, flag, perm)
}

// ReadDirWithinRoot lists dir inside root after validating that dir is a real
// directory without any link component below root.
func ReadDirWithinRoot(root, dir string) ([]os.DirEntry, error) {
	resolved, exists, err := ResolveDirWithinRoot(root, dir)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, fmt.Errorf("%w: %s", os.ErrNotExist, dir)
	}
	return fs.readDir(resolved)
}

// MkdirAllWithinRoot creates dir and any missing parents inside root one
// component at a time, after validating the existing chain. It never calls
// os.MkdirAll through an existing link.
func MkdirAllWithinRoot(root, dir string, perm os.FileMode) error {
	resolved, err := CheckPathWithinRoot(root, dir)
	if err != nil {
		return err
	}
	resolvedRoot, err := ResolveRoot(root)
	if err != nil {
		return err
	}
	if !IsWithinDir(resolvedRoot, resolved) {
		return fmt.Errorf("%w: %s resolves outside %s", ErrUnsafePath, resolved, resolvedRoot)
	}
	if dirInfo, statErr := fs.lstat(resolvedRoot); errors.Is(statErr, os.ErrNotExist) {
		// The root itself is the trust anchor (it may even be a link), so its
		// missing parent chain may be created like the root.
		if mkErr := fs.mkdirAll(resolvedRoot, perm); mkErr != nil {
			return fmt.Errorf("create root directory %s: %w", resolvedRoot, mkErr)
		}
		dirInfo, statErr = fs.lstat(resolvedRoot)
		if statErr != nil {
			return fmt.Errorf("%w: inspect root %s: %v", ErrUnsafePath, resolvedRoot, statErr)
		}
		if dirInfo.Mode()&os.ModeSymlink != 0 || !dirInfo.IsDir() {
			return fmt.Errorf("%w: root %s is not a regular directory", ErrUnsafePath, resolvedRoot)
		}
	} else if statErr != nil {
		return fmt.Errorf("%w: inspect root %s: %v", ErrUnsafePath, resolvedRoot, statErr)
	} else if dirInfo.Mode()&os.ModeSymlink != 0 || !dirInfo.IsDir() {
		return fmt.Errorf("%w: root %s is not a regular directory", ErrUnsafePath, resolvedRoot)
	}
	if resolved == resolvedRoot {
		return nil
	}
	rel, relErr := fs.rel(resolvedRoot, resolved)
	if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("%w: %s resolves outside %s", ErrUnsafePath, resolved, resolvedRoot)
	}
	current := resolvedRoot
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		current = filepath.Join(current, filepath.FromSlash(part))
		info, statErr := fs.lstat(current)
		switch {
		case errors.Is(statErr, os.ErrNotExist):
			if mkErr := fs.mkdir(current, perm); mkErr != nil && !errors.Is(mkErr, os.ErrExist) {
				return fmt.Errorf("create directory %s: %w", current, mkErr)
			}
			info, statErr = fs.lstat(current)
			if statErr != nil {
				return fmt.Errorf("%w: inspect %s: %v", ErrUnsafePath, current, statErr)
			}
		case statErr != nil:
			return fmt.Errorf("%w: inspect %s: %v", ErrUnsafePath, current, statErr)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("%w: %s is not a regular directory", ErrUnsafePath, current)
		}
	}
	return nil
}

// RemoveWithinRoot removes path after validating it inside root. Linked
// components are rejected; a missing target returns os.ErrNotExist.
func RemoveWithinRoot(root, path string) error {
	resolved, err := CheckPathWithinRoot(root, path)
	if err != nil {
		return err
	}
	info, statErr := fs.lstat(resolved)
	if errors.Is(statErr, os.ErrNotExist) {
		return &os.PathError{Op: "remove", Path: path, Err: os.ErrNotExist}
	}
	if statErr != nil {
		return statErr
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: path traverses symlink %s", ErrUnsafePath, resolved)
	}
	return fs.remove(resolved)
}

// RemoveAllWithinRoot recursively removes dir inside root. It validates the
// directory and every component on the way, refusing linked directories and
// never descending into a link.
func RemoveAllWithinRoot(root, dir string) error {
	resolved, exists, err := ResolveDirWithinRoot(root, dir)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	return removeTree(resolved)
}

func removeTree(dir string) error {
	entries, err := fs.readDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		info, statErr := fs.lstat(path)
		if errors.Is(statErr, os.ErrNotExist) {
			continue
		}
		if statErr != nil {
			return statErr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			// A link is removed itself; its target is never touched.
			if rmErr := fs.remove(path); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
				return rmErr
			}
			continue
		}
		if info.IsDir() {
			if err := removeTree(path); err != nil {
				return err
			}
			continue
		}
		if !info.Mode().IsRegular() {
			// Windows junctions report a non-directory, non-regular mode.
			// os.Remove drops the reparse point without following it.
			if rmErr := fs.remove(path); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
				return rmErr
			}
			continue
		}
		if rmErr := fs.remove(path); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			return rmErr
		}
	}
	if err := fs.remove(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// StatWithinRoot returns Lstat information for path after validating it inside
// root. Linked components below root are rejected with ErrUnsafePath.
func StatWithinRoot(root, path string) (os.FileInfo, error) {
	resolved, err := CheckPathWithinRoot(root, path)
	if err != nil {
		return nil, err
	}
	return fs.lstat(resolved)
}

// WriteFileAtomicWithinRoot validates path inside root and then atomically
// replaces it using a temp file in the validated parent directory.
func WriteFileAtomicWithinRoot(root, path string, data []byte, perm os.FileMode) error {
	resolved, err := CheckPathWithinRoot(root, path)
	if err != nil {
		return err
	}
	return WriteFileAtomic(resolved, data, perm)
}

// WriteFileIfChangedWithinRoot is WriteFileIfChanged confined to root.
func WriteFileIfChangedWithinRoot(root, path string, data []byte, perm os.FileMode) (bool, error) {
	resolved, err := CheckPathWithinRoot(root, path)
	if err != nil {
		return false, err
	}
	return WriteFileIfChanged(resolved, data, perm)
}

// WriteFileExclusiveWithinRoot validates path inside root and exclusively
// creates it, failing with os.ErrExist when the file already exists.
func WriteFileExclusiveWithinRoot(root, path string, data []byte, perm os.FileMode) error {
	resolved, err := CheckPathWithinRoot(root, path)
	if err != nil {
		return err
	}
	return WriteFileExclusive(resolved, data, perm)
}

// RenameWithinRoot renames oldPath to newPath after validating both paths
// inside root. Both paths must share the validated root.
func RenameWithinRoot(root, oldPath, newPath string) error {
	resolvedOld, err := CheckPathWithinRoot(root, oldPath)
	if err != nil {
		return err
	}
	resolvedNew, err := CheckPathWithinRoot(root, newPath)
	if err != nil {
		return err
	}
	return fs.rename(resolvedOld, resolvedNew)
}

const (
	// MaxCorpusFileBytes caps one corpus Markdown read across the loader, RAG,
	// summaries, export, and project-file tools.
	MaxCorpusFileBytes int64 = 8 << 20
	// MaxAttachmentFileBytes caps attachment payload reads; it matches the API
	// attachment request body limit.
	MaxAttachmentFileBytes int64 = 64 << 20

	stableReadAttempts = 3
	stableReadDelay    = 20 * time.Millisecond
)

// ReadCorpusFileStableWithinRoot reads one corpus file under the shared size
// cap with the stable-read retry contract, rejecting links and non-regular
// files.
func ReadCorpusFileStableWithinRoot(root, path string) ([]byte, os.FileInfo, error) {
	return ReadFileStableWithinRoot(root, path, MaxCorpusFileBytes)
}

// ReadCorpusFileWithinRoot reads one corpus or project file under the shared
// size cap and returns the bytes.
func ReadCorpusFileWithinRoot(root, path string) ([]byte, error) {
	data, _, err := ReadFileStableWithinRoot(root, path, MaxCorpusFileBytes)
	return data, err
}

// ReadCorpusFileLimitWithinRoot reads one file under an explicit cap with the
// same stable-read retry and link rejection contract.
func ReadCorpusFileLimitWithinRoot(root, path string, maxBytes int64) ([]byte, error) {
	data, _, err := ReadFileStableWithinRoot(root, path, maxBytes)
	return data, err
}

// ReadFileStableWithinRoot reads a regular file inside root and retries when
// the file changes between the stat before and after the read. Symlinks,
// junctions, and non-regular files are rejected; reads are bounded by maxBytes
// when maxBytes is positive. It returns the bytes and final file info.
func ReadFileStableWithinRoot(root, path string, maxBytes int64) ([]byte, os.FileInfo, error) {
	lastErr := error(fmt.Errorf("file did not settle"))
	for attempt := 0; attempt < stableReadAttempts; attempt++ {
		resolved, err := ResolveFileWithinRoot(root, path)
		if err != nil {
			return nil, nil, err
		}
		before, err := fs.lstat(resolved)
		if err != nil {
			return nil, nil, err
		}
		if !before.Mode().IsRegular() {
			return nil, nil, fmt.Errorf("%w: %s", ErrFileNotRegular, resolved)
		}
		if maxBytes > 0 && before.Size() > maxBytes {
			return nil, nil, fmt.Errorf("%w: %s is %d bytes (limit %d)", ErrFileTooLarge, resolved, before.Size(), maxBytes)
		}
		file, err := fs.openStable(resolved)
		if err != nil {
			lastErr = err
			time.Sleep(stableReadDelay)
			continue
		}
		opened, err := file.Stat()
		if err != nil {
			_ = file.Close()
			lastErr = err
			time.Sleep(stableReadDelay)
			continue
		}
		if !os.SameFile(before, opened) || !opened.Mode().IsRegular() {
			_ = file.Close()
			lastErr = fmt.Errorf("file changed while it was read")
			time.Sleep(stableReadDelay)
			continue
		}
		if maxBytes > 0 && opened.Size() > maxBytes {
			_ = file.Close()
			return nil, nil, fmt.Errorf("%w: %s is %d bytes (limit %d)", ErrFileTooLarge, resolved, opened.Size(), maxBytes)
		}
		var reader io.Reader = file
		if maxBytes > 0 {
			reader = io.LimitReader(file, maxBytes+1)
		}
		data, readErr := io.ReadAll(reader)
		closeErr := file.Close()
		if readErr != nil {
			lastErr = readErr
			time.Sleep(stableReadDelay)
			continue
		}
		if closeErr != nil {
			lastErr = closeErr
			time.Sleep(stableReadDelay)
			continue
		}
		if maxBytes > 0 && int64(len(data)) > maxBytes {
			return nil, nil, fmt.Errorf("%w: %s exceeds %d bytes", ErrFileTooLarge, resolved, maxBytes)
		}
		after, err := fs.lstat(resolved)
		if err != nil {
			lastErr = err
			time.Sleep(stableReadDelay)
			continue
		}
		if !after.Mode().IsRegular() {
			return nil, nil, fmt.Errorf("%w: %s", ErrFileNotRegular, resolved)
		}
		if before.Size() == after.Size() && before.ModTime().Equal(after.ModTime()) && os.SameFile(before, after) {
			return data, after, nil
		}
		lastErr = fmt.Errorf("file changed while it was read")
		time.Sleep(stableReadDelay)
	}
	return nil, nil, lastErr
}
