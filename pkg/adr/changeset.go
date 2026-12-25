package adr

import (
	"errors"
	"fmt"
	"strings"
)

// Change operations of one planned file.
const (
	OpCreate = "create"
	OpUpdate = "update"
)

// Change is one logical ADR write requested by a caller (the AI change-set
// tool, a decision resolver, or a revert). UUID identifies the ADR for updates;
// creates may omit it and let the planner assign one from ADR.Frontmatter.ID.
type Change struct {
	Operation string
	UUID      string
	ADR       *ADR
}

// PlannedFile is one file a change set will write. Path is the base filename
// inside the ADR directory; for creates it is the canonical filename, for
// updates it is the file's current name at planning time. Apply resolves an
// update by UUID and writes at its then-current path, so a pending rename
// never invalidates the plan.
type PlannedFile struct {
	UUID         string
	Operation    string
	Path         string
	OldContent   string
	NewContent   string
	BaselineETag string
	AppliedETag  string
	ADR          *ADR
}

// ChangeSetPlan is a fully rendered, guarded set of file writes. It is held in
// memory only; applying it re-checks every baseline under the project lock.
type ChangeSetPlan struct {
	Files     []PlannedFile
	Resulting []*ADR
}

// ErrNoChanges reports a change set whose effective content equals the corpus.
var ErrNoChanges = errors.New("change set would not change any content")

// ErrInvalidChangeSet reports a structurally invalid change set: an unknown
// operation, a missing target, a duplicate target, or a create that collides
// with the corpus.
type ErrInvalidChangeSet struct {
	Reason string
}

func (e *ErrInvalidChangeSet) Error() string {
	return "invalid change set: " + e.Reason
}

// InvalidChangeSet constructs an ErrInvalidChangeSet with a formatted reason.
// It is used by the storage layer, which validates write plans.
func InvalidChangeSet(format string, args ...any) error {
	return &ErrInvalidChangeSet{Reason: fmt.Sprintf(format, args...)}
}

// PartialApplyError reports a change set whose apply failed after some files
// were already written. Applied names the files on disk, Pending the files the
// apply did not reach.
type PartialApplyError struct {
	Applied []string
	Pending []string
	Err     error
}

func (e *PartialApplyError) Error() string {
	return fmt.Sprintf("apply wrote %s and left %s pending: %v",
		strings.Join(e.Applied, ", "), strings.Join(e.Pending, ", "), e.Err)
}

// Unwrap exposes the failure that stopped the apply.
func (e *PartialApplyError) Unwrap() error { return e.Err }
