package adr

import (
	"fmt"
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
