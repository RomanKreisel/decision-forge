package export

import (
	"fmt"
	"path/filepath"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

// ValidateOutputDir rejects an export output directory that overlaps the
// project, the ADR corpus, or the project state directory, after resolving
// symlink and junction components. Equal and nested paths, ancestors of any
// protected path, and filesystem roots are refused so a later managed cleanup
// can never rename or delete project content through a link.
func ValidateOutputDir(projectRoot, adrDir, out string) error {
	projectAbs, err := filepath.Abs(projectRoot)
	if err != nil {
		return fmt.Errorf("%w: resolve project root: %v", ErrInvalidOption, err)
	}
	resolvedProject, err := fsutil.ResolvePathAllowMissing(projectAbs)
	if err != nil {
		return fmt.Errorf("%w: resolve project root: %v", ErrInvalidOption, err)
	}
	adrAbs, err := filepath.Abs(adrDir)
	if err != nil {
		return fmt.Errorf("%w: resolve ADR directory: %v", ErrInvalidOption, err)
	}
	resolvedAdr, err := fsutil.ResolvePathAllowMissing(adrAbs)
	if err != nil {
		return fmt.Errorf("%w: resolve ADR directory: %v", ErrInvalidOption, err)
	}
	resolvedState, err := fsutil.ResolvePathAllowMissing(filepath.Join(projectAbs, ".decision-forge"))
	if err != nil {
		return fmt.Errorf("%w: resolve project state directory: %v", ErrInvalidOption, err)
	}
	outAbs, err := filepath.Abs(out)
	if err != nil {
		return fmt.Errorf("%w: resolve output directory: %v", ErrInvalidOption, err)
	}
	if isFilesystemRoot(outAbs) {
		return fmt.Errorf("%w: refusing to export into a filesystem root", ErrInvalidOption)
	}
	resolvedOut, err := fsutil.ResolvePathAllowMissing(outAbs)
	if err != nil {
		return fmt.Errorf("%w: resolve output directory: %v", ErrInvalidOption, err)
	}
	if isFilesystemRoot(resolvedOut) {
		return fmt.Errorf("%w: refusing to export into a filesystem root", ErrInvalidOption)
	}
	protected := []struct {
		name string
		path string
	}{
		{"project root", resolvedProject},
		{"ADR directory", resolvedAdr},
		{".decision-forge", resolvedState},
	}
	for _, entry := range protected {
		if fsutil.IsWithinDir(entry.path, resolvedOut) {
			return fmt.Errorf("%w: refusing to export into the %s", ErrInvalidOption, entry.name)
		}
		if fsutil.IsWithinDir(resolvedOut, entry.path) {
			return fmt.Errorf("%w: refusing to export into an ancestor of the %s", ErrInvalidOption, entry.name)
		}
	}
	return nil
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
