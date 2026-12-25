package adrstore

import (
	"github.com/romankreisel/decision-forge/pkg/adr"
	"io"
	"os"
	"path/filepath"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
	"gopkg.in/yaml.v3"
)

// yamlEncoder is the subset of *yaml.Encoder used to serialize frontmatter.
type yamlEncoder interface {
	SetIndent(int)
	Encode(any) error
	Close() error
}

// adrHooks collects the filesystem, repository-load, and YAML operations
// pkg/adr performs so tests can exercise failure paths a real filesystem cannot
// trigger deterministically. Production always uses the default implementations.
type adrHooks struct {
	validateDirNotLinked         func(string) error
	resolveDirWithinRoot         func(root, target string) (string, bool, error)
	mkdirAllWithinRoot           func(root, dir string, perm os.FileMode) error
	readDirWithinRoot            func(root, dir string) ([]os.DirEntry, error)
	statWithinRoot               func(root, path string) (os.FileInfo, error)
	readFileWithinRoot           func(root, path string) ([]byte, error)
	writeFileAtomicWithinRoot    func(root, path string, data []byte, perm os.FileMode) error
	writeFileExclusiveWithinRoot func(root, path string, data []byte, perm os.FileMode) error
	renameWithinRoot             func(root, oldPath, newPath string) error
	removeWithinRoot             func(root, path string) error
	removeAllWithinRoot          func(root, dir string) error
	checkPathWithinRoot          func(root, target string) (string, error)
	openFileWithinRoot           func(root, path string, flag int, perm os.FileMode) (*os.File, error)
	resolveFileWithinRoot        func(root, target string) (string, error)
	readFileStableWithinRoot     func(root, path string, maxBytes int64) ([]byte, os.FileInfo, error)
	resolveRoot                  func(dir string) (string, error)
	absPath                      func(path string) (string, error)
	attachmentFileWrite          func(file *os.File, data []byte) (int, error)
	attachmentFileClose          func(file *os.File) error
	encodeFrontmatterValue       func(key string, node *yaml.Node, value any) error
	newYAMLEncoder               func(w io.Writer) yamlEncoder
	loadRepository               func(r *FSAdrRepository) ([]*FSAdr, []adr.Diagnostic, error)
	entryAt                      func(entries []*FSAdr, path string) *FSAdr
}

func defaultADRHooks() adrHooks {
	return adrHooks{
		validateDirNotLinked:         fsutil.ValidateDirNotLinked,
		resolveDirWithinRoot:         fsutil.ResolveDirWithinRoot,
		mkdirAllWithinRoot:           fsutil.MkdirAllWithinRoot,
		readDirWithinRoot:            fsutil.ReadDirWithinRoot,
		statWithinRoot:               fsutil.StatWithinRoot,
		readFileWithinRoot:           fsutil.ReadFileWithinRoot,
		writeFileAtomicWithinRoot:    fsutil.WriteFileAtomicWithinRoot,
		writeFileExclusiveWithinRoot: fsutil.WriteFileExclusiveWithinRoot,
		renameWithinRoot:             fsutil.RenameWithinRoot,
		removeWithinRoot:             fsutil.RemoveWithinRoot,
		removeAllWithinRoot:          fsutil.RemoveAllWithinRoot,
		checkPathWithinRoot:          fsutil.CheckPathWithinRoot,
		openFileWithinRoot:           fsutil.OpenFileWithinRoot,
		resolveFileWithinRoot:        fsutil.ResolveFileWithinRoot,
		readFileStableWithinRoot:     fsutil.ReadFileStableWithinRoot,
		resolveRoot:                  fsutil.ResolveRoot,
		absPath:                      filepath.Abs,
		attachmentFileWrite: func(file *os.File, data []byte) (int, error) {
			return file.Write(data)
		},
		attachmentFileClose: func(file *os.File) error { return file.Close() },
		encodeFrontmatterValue: func(_ string, node *yaml.Node, value any) error {
			return node.Encode(value)
		},
		newYAMLEncoder: func(w io.Writer) yamlEncoder { return yaml.NewEncoder(w) },
		entryAt:        entryAt,
	}
}

var adrOps = defaultADRHooks()

// loadEntries routes repository loads through the test seam so tests can
// script diagnostics, cached entries, and load failures.
func (r *FSAdrRepository) loadEntries() ([]*FSAdr, []adr.Diagnostic, error) {
	if adrOps.loadRepository != nil {
		return adrOps.loadRepository(r)
	}
	return r.LoadWithDiagnostics()
}
