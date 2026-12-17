package adr

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"uuid"
)

// UUIDVersion returns the RFC 9562 version nibble of id.
func UUIDVersion(id uuid.UUID) int {
	return int(id[6] >> 4)
}

// ErrDuplicateIdentity reports a write that would create a second ADR with the
// same UUID or title. Both are corpus identity rules, not file collisions: the
// error names every conflicting path so the UI can show them.
type ErrDuplicateIdentity struct {
	Kind  string // "uuid" or "title"
	Value string
	Paths []string
}

func (e *ErrDuplicateIdentity) Error() string {
	paths := append([]string(nil), e.Paths...)
	sort.Strings(paths)
	if e.Kind == "uuid" {
		return fmt.Sprintf("duplicate ADR id %q already used by %s", e.Value, strings.Join(paths, ", "))
	}
	return fmt.Sprintf("duplicate ADR title %q already used by %s", e.Value, strings.Join(paths, ", "))
}

// ErrAmbiguousID reports a corpus in which more than one file claims the same
// UUID. Reads fail instead of silently picking one, because picking one would
// let an update modify an arbitrary copy.
type ErrAmbiguousID struct {
	UUID  string
	Paths []string
}

func (e *ErrAmbiguousID) Error() string {
	paths := append([]string(nil), e.Paths...)
	sort.Strings(paths)
	return fmt.Sprintf("ADR id %q is ambiguous; %d files claim it: %s", e.UUID, len(paths), strings.Join(paths, ", "))
}

// FindDuplicates returns every ADR whose UUID or normalized title matches the
// given values. self, when non-nil, is excluded (an update keeps its own
// identity).
func findDuplicates(entries []*FSAdr, id, title string, selfPath string) (uuidPaths, titlePaths []string) {
	titleKey := normalizeTitle(title)
	for _, entry := range entries {
		if selfPath != "" && entry.Path == selfPath {
			continue
		}
		if id != "" && strings.EqualFold(entry.Frontmatter.ID, id) {
			uuidPaths = append(uuidPaths, filepath.Base(entry.Path))
		}
		if titleKey != "" && normalizeTitle(entry.Title) == titleKey {
			titlePaths = append(titlePaths, filepath.Base(entry.Path))
		}
	}
	return uuidPaths, titlePaths
}

// ambiguousPaths groups the paths of every entry that claims uuid.
func ambiguousPaths(entries []*FSAdr, uuid string) []string {
	var paths []string
	for _, entry := range entries {
		if strings.EqualFold(entry.Frontmatter.ID, uuid) {
			paths = append(paths, entry.Path)
		}
	}
	return paths
}

// PartialRenameError reports a title change whose rename is already applied but
// whose reference rewrite did not finish. The corpus is usable, but some links
// still point at the old filename; `dfcli adr lint --fix` repairs them by UUID.
type PartialRenameError struct {
	UUID        string
	NewFilename string
	Err         error
}

func (e *PartialRenameError) Error() string {
	return fmt.Sprintf("ADR %q was renamed to %s, but not every reference could be rewritten: %v; run `dfcli adr lint --fix`", e.UUID, e.NewFilename, e.Err)
}

// Unwrap exposes the underlying rewrite error.
func (e *PartialRenameError) Unwrap() error { return e.Err }

// IdentityConflict is one corpus state that blocks every write: a filename
// that is not the ADR convention, a filename UUID that contradicts the
// frontmatter id, or a duplicate UUID/title. It is never auto-fixed.
type IdentityConflict struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ErrIdentityDamaged reports a corpus whose identity is ambiguous. Writes are
// refused until a human resolves it: a mismatched filename UUID could belong to
// either identity, so rewriting one would guess.
type ErrIdentityDamaged struct {
	Conflicts []IdentityConflict `json:"conflicts"`
}

func (e *ErrIdentityDamaged) Error() string {
	if len(e.Conflicts) == 0 {
		return "ADR corpus identity is damaged; repair it before writing"
	}
	parts := make([]string, 0, len(e.Conflicts))
	for _, c := range e.Conflicts {
		parts = append(parts, fmt.Sprintf("%s: %s", c.Path, c.Message))
	}
	return "ADR corpus identity is damaged; repair it before writing: " + strings.Join(parts, "; ")
}

// EnsureWritableCorpus refuses a corpus whose identity cannot be trusted. A
// stale title slug is allowed because the fixer owns it; a mismatched filename
// UUID, a non-conventional filename, and a duplicate UUID or title are not.
func EnsureWritableCorpus(entries []*FSAdr) error {
	var conflicts []IdentityConflict
	for _, entry := range entries {
		path := filepath.Base(entry.Path)
		findings := filenameConsistencyFindings(entry)
		for _, f := range findings {
			if f.Code == "filenameTitleMismatch" {
				continue
			}
			conflicts = append(conflicts, IdentityConflict{Path: path, Code: f.Code, Message: f.Message})
		}
	}

	byUUID := map[string][]string{}
	byTitle := map[string][]string{}
	for _, entry := range entries {
		if entry.Frontmatter.ID != "" {
			key := strings.ToLower(entry.Frontmatter.ID)
			byUUID[key] = append(byUUID[key], filepath.Base(entry.Path))
		}
		if key := normalizeTitle(entry.Title); key != "" {
			byTitle[key] = append(byTitle[key], filepath.Base(entry.Path))
		}
	}
	for id, paths := range byUUID {
		if len(paths) > 1 {
			conflicts = append(conflicts, IdentityConflict{
				Path:    paths[0],
				Code:    "duplicateId",
				Message: fmt.Sprintf("ADR id %q is used by %d files: %s", id, len(paths), strings.Join(paths, ", ")),
			})
		}
	}
	for title, paths := range byTitle {
		if len(paths) > 1 {
			conflicts = append(conflicts, IdentityConflict{
				Path:    paths[0],
				Code:    "duplicateTitle",
				Message: fmt.Sprintf("title %q is used by %d files: %s", title, len(paths), strings.Join(paths, ", ")),
			})
		}
	}
	if len(conflicts) == 0 {
		return nil
	}
	sort.Slice(conflicts, func(i, j int) bool {
		if conflicts[i].Path != conflicts[j].Path {
			return conflicts[i].Path < conflicts[j].Path
		}
		return conflicts[i].Code < conflicts[j].Code
	})
	return &ErrIdentityDamaged{Conflicts: conflicts}
}
