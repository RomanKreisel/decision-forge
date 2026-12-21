package adr

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

// ApplyChangeSet writes a previously planned change set under the project lock.
//
// Apply is content-only: it never deletes or renames a file. An update target is
// resolved by UUID at its current path, so a rename that happened after
// planning (the fixer, a manual move) does not fail the apply; only the
// baseline content changed by a real edit fails with *ConflictError. Creates are
// written at their canonical filenames with an exclusive create, so two racing
// applies cannot both succeed. A failure after some writes are durable returns
// *PartialApplyError naming the applied and pending files.
func (r *FSAdrRepository) ApplyChangeSet(plan *ChangeSetPlan) error {
	lock := r.projectLock()
	lock.Lock()
	defer lock.Unlock()

	if plan == nil || len(plan.Files) == 0 {
		return invalidChangeSet("plan has no files")
	}

	for _, file := range plan.Files {
		if filepath.Base(file.Path) != file.Path || file.Path == "." || file.Path == "" {
			return invalidChangeSet("path %q is not a base name in the ADR directory", file.Path)
		}
	}

	entries, diagnostics, err := r.LoadWithDiagnostics()
	if err != nil {
		return err
	}
	r.mergeDiagnostics(diagnostics)
	if err := EnsureWritableCorpus(entries); err != nil {
		return err
	}

	byUUID := make(map[string]*FSAdr, len(entries))
	byFilename := make(map[string]bool, len(entries))
	for _, entry := range entries {
		byUUID[lowerID(entry.Frontmatter.ID)] = entry
		byFilename[filepath.Base(entry.Path)] = true
	}

	// Verify every guard before the first write so a stale baseline writes
	// nothing at all.
	type updateTarget struct {
		file PlannedFile
		path string
	}
	updates := make([]updateTarget, 0, len(plan.Files))
	creates := make([]PlannedFile, 0, len(plan.Files))
	for _, file := range plan.Files {
		switch file.Operation {
		case OpCreate:
			if _, exists := byUUID[lowerID(file.UUID)]; exists {
				return &ErrDuplicateIdentity{Kind: "uuid", Value: file.UUID, Paths: []string{file.Path}}
			}
			if byFilename[file.Path] {
				return &ErrDuplicateIdentity{Kind: "title", Value: file.ADR.Title, Paths: []string{file.Path}}
			}
			creates = append(creates, file)
		case OpUpdate:
			entry, exists := byUUID[lowerID(file.UUID)]
			if !exists {
				return fmt.Errorf("ADR with UUID %q no longer exists: %w", file.UUID, ErrNotFound)
			}
			currentData := entry.data
			if currentData == nil {
				read, _, readErr := readFileStableWithinRoot(r.dir, entry.Path)
				if readErr != nil {
					return fmt.Errorf("read %s before apply: %w", filepath.Base(entry.Path), readErr)
				}
				currentData = read
				entry.data = read
				entry.etag = ComputeETag(read)
			}
			if ComputeETag(currentData) != ETag(file.BaselineETag) {
				return &ConflictError{UUID: file.UUID}
			}
			updates = append(updates, updateTarget{file: file, path: entry.Path})
		default:
			return invalidChangeSet("unknown operation %q", file.Operation)
		}
	}

	applied := make([]string, 0, len(plan.Files))
	pending := make([]string, 0, len(plan.Files))
	fileIndex := make(map[string]int, len(plan.Files))
	for i, file := range plan.Files {
		pending = append(pending, file.Path)
		fileIndex[file.Path] = i
	}

	partial := func(i int, err error) error {
		if i < 0 || i > len(plan.Files) {
			i = len(plan.Files)
		}
		return &PartialApplyError{Applied: append([]string(nil), applied...), Pending: pending[i:], Err: err}
	}

	// Creates and updates may be interleaved in the plan; report pending files
	// in plan order even though creates are written first.
	nextPending := func(path string) int {
		if i, ok := fileIndex[path]; ok {
			return i
		}
		return len(plan.Files)
	}

	for _, file := range creates {
		path := filepath.Join(r.dir, file.Path)
		if err := fsutil.WriteFileExclusiveWithinRoot(r.dir, path, []byte(file.NewContent), 0o644); err != nil {
			if err == os.ErrExist {
				return partial(nextPending(file.Path), fmt.Errorf("%s already exists: %w", file.Path, ErrAlreadyExists))
			}
			return partial(nextPending(file.Path), fmt.Errorf("write %s: %w", file.Path, err))
		}
		if _, err := parseFileWithinRoot(r.dir, path); err != nil {
			_ = fsutil.RemoveWithinRoot(r.dir, path)
			return partial(nextPending(file.Path), fmt.Errorf("verify %s: %w", file.Path, err))
		}
		applied = append(applied, file.Path)
		r.notifyContentWrite(ContentWrite{UUID: file.UUID, Path: path, NewContent: file.NewContent})
	}

	for _, target := range updates {
		if err := r.replaceChecked(target.path, ETag(target.file.BaselineETag), []byte(target.file.NewContent)); err != nil {
			return partial(nextPending(target.file.Path), err)
		}
		applied = append(applied, target.file.Path)
		r.notifyContentWrite(ContentWrite{UUID: target.file.UUID, Path: target.path, NewContent: target.file.NewContent})
	}

	// The cache is derived; writes have changed the bytes, so force the next
	// read to rebuild rather than waiting for a watcher notification.
	r.Invalidate()
	return nil
}

func lowerID(id string) string {
	return strings.ToLower(id)
}
