package export

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

// ValidateOutputDir rejects an export output directory that overlaps protected
// project content. An output inside the project tree is allowed only when the
// path has no symlink or junction component below the resolved project root.
// The project root itself, the ADR corpus, the project state directory,
// ancestors of those paths, and filesystem roots are refused.
func ValidateOutputDir(projectRoot, adrDir, out string) error {
	projectAbs, err := filepath.Abs(projectRoot)
	if err != nil {
		return fmt.Errorf("%w: resolve project root %q: %v", ErrInvalidOption, projectRoot, err)
	}
	resolvedProject, err := fsutil.ResolvePathAllowMissing(projectAbs)
	if err != nil {
		return fmt.Errorf("%w: resolve project root %q: %v", ErrInvalidOption, projectRoot, err)
	}
	adrAbs, err := filepath.Abs(adrDir)
	if err != nil {
		return fmt.Errorf("%w: resolve ADR directory %q: %v", ErrInvalidOption, adrDir, err)
	}
	resolvedAdr, err := fsutil.ResolvePathAllowMissing(adrAbs)
	if err != nil {
		return fmt.Errorf("%w: resolve ADR directory %q: %v", ErrInvalidOption, adrDir, err)
	}
	stateAbs := filepath.Join(projectAbs, ".decision-forge")
	resolvedState, err := fsutil.ResolvePathAllowMissing(stateAbs)
	if err != nil {
		return fmt.Errorf("%w: resolve project state directory %q: %v", ErrInvalidOption, stateAbs, err)
	}
	outAbs, err := filepath.Abs(out)
	if err != nil {
		return fmt.Errorf("%w: resolve output directory %q: %v", ErrInvalidOption, out, err)
	}
	if isFilesystemRoot(outAbs) {
		return fmt.Errorf("%w: output directory %q is a filesystem root; choose a directory below it", ErrInvalidOption, out)
	}
	if err := fsutil.ValidateDirNotLinked(outAbs); err != nil {
		return fmt.Errorf("%w: output path %q must be a real directory or not exist yet: %v", ErrInvalidOption, out, err)
	}
	resolvedOut, err := fsutil.ResolvePathAllowMissing(outAbs)
	if err != nil {
		return fmt.Errorf("%w: resolve output directory %q: %v", ErrInvalidOption, out, err)
	}
	if isFilesystemRoot(resolvedOut) {
		return fmt.Errorf("%w: output directory %q resolves to a filesystem root; choose a directory below it", ErrInvalidOption, out)
	}
	if fsutil.IsWithinDir(projectAbs, outAbs) || fsutil.IsWithinDir(resolvedProject, resolvedOut) {
		checked, checkErr := fsutil.CheckPathWithinRoot(projectAbs, outAbs)
		if checkErr != nil {
			return fmt.Errorf("%w: output directory %q must be a real directory inside the project root with no symlink or junction components: %v", ErrInvalidOption, out, checkErr)
		}
		resolvedOut = checked
	}
	if sameDir(resolvedProject, resolvedOut) {
		return fmt.Errorf("%w: output directory %q is the project root itself; choose an empty subdirectory or a directory outside the project", ErrInvalidOption, out)
	}
	if fsutil.IsWithinDir(resolvedOut, resolvedProject) {
		return fmt.Errorf("%w: output directory %q contains the project root %q; choose a directory that does not contain the project", ErrInvalidOption, out, resolvedProject)
	}
	protected := []struct {
		name string
		path string
	}{
		{"ADR directory", resolvedAdr},
		{".decision-forge state directory", resolvedState},
	}
	for _, entry := range protected {
		if fsutil.IsWithinDir(entry.path, resolvedOut) {
			return fmt.Errorf("%w: refusing to export into the %s (%s)", ErrInvalidOption, entry.name, entry.path)
		}
		if fsutil.IsWithinDir(resolvedOut, entry.path) {
			return fmt.Errorf("%w: output directory %q contains the %s (%s); choose a different directory", ErrInvalidOption, out, entry.name, entry.path)
		}
	}
	return nil
}

// ValidateOutputTarget requires out to be an empty directory or not exist yet.
// With replaceManaged, a previous managed export is also accepted so --force
// can replace it. Every failure explains why the target was rejected.
func ValidateOutputTarget(out string, replaceManaged bool) error {
	absOut, err := filepath.Abs(out)
	if err != nil {
		return fmt.Errorf("%w: resolve output directory %q: %v", ErrInvalidOption, out, err)
	}
	if err := fsutil.ValidateDirNotLinked(absOut); err != nil {
		return fmt.Errorf("%w: output path %q must be a directory (not a file, symlink, or junction): %v", ErrInvalidOption, out, err)
	}
	entries, err := fsutil.ReadDirWithinRoot(absOut, absOut)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%w: cannot inspect output directory %q: %v", ErrInvalidOption, out, err)
	}
	if len(entries) == 0 {
		return nil
	}
	if replaceManaged {
		if err := validateManagedTarget(absOut); err != nil {
			return fmt.Errorf("%w: output directory %q is not empty and is not a previous managed export that --force can replace: %v", ErrInvalidOption, out, err)
		}
		return nil
	}
	return fmt.Errorf("%w: output directory %q is not empty (contains %d entries, e.g. %q); choose an empty or new directory, or use --force to replace a previous managed export", ErrInvalidOption, out, len(entries), entries[0].Name())
}

func sameDir(a, b string) bool {
	return fsutil.IsWithinDir(a, b) && fsutil.IsWithinDir(b, a)
}

func isFilesystemRoot(path string) bool {
	clean := filepath.Clean(path)
	if filepath.Dir(clean) == clean {
		return true
	}
	volume := filepath.VolumeName(clean)
	if volume == "" {
		return false
	}
	root := volume + string(filepath.Separator)
	return filepath.Clean(root) == clean
}
