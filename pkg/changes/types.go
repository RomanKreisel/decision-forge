// Package changes owns the app-owned undo journal for immediate AI writes: one
// chain per target file, one record per write, and block-level keep/revert with
// a rebased replay.
package changes

import "time"

// Targets of a change record.
const (
	TargetADR        = "adr"
	TargetTemplate   = "template"
	TargetAttachment = "attachment"
)

// Operations of one record.
const (
	OpCreate = "create"
	OpUpdate = "update"
	// OpDelete records a whole-file removal. Its PostContent is empty and its
	// PreContent is the complete file, so the diff is a full deletion and undo
	// recreates the file.
	OpDelete = "delete"
)

// Block and record states. Records derive their state from their blocks.
const (
	BlockPending  = "pending"
	BlockKept     = "kept"
	BlockReverted = "reverted"

	StatePending  = "pending"
	StateKept     = "kept"
	StateReverted = "reverted"
	StateStale    = "stale"
	StateBlocked  = "blocked"
)

// Retention constants (P5/D18). Pending records are never pruned (D22).
const (
	MaxRecords    = 200
	MaxBytes      = 10 << 20
	MaxAge        = 7 * 24 * time.Hour
	PendingLimit  = 200
	StateDir      = ".decision-forge"
	chatStateDir  = "chat"
	changesDir    = "changes"
	groupsSubdir  = "groups"
	IgnorePattern = ".decision-forge/chat/"
)

// Block is one contiguous change of a file. Line numbers are 1-based. BeforeText
// and AfterText are the exact surrounding lines used to anchor a replay when
// the changed text is not unique.
type Block struct {
	ID           string `json:"id"`
	Path         string `json:"path"`
	OldStartLine int    `json:"oldStartLine"`
	OldLineCount int    `json:"oldLineCount"`
	NewStartLine int    `json:"newStartLine"`
	NewLineCount int    `json:"newLineCount"`
	OldText      string `json:"oldText"`
	NewText      string `json:"newText"`
	BeforeText   string `json:"beforeText,omitempty"`
	AfterText    string `json:"afterText,omitempty"`
	State        string `json:"state"`
}

// Record is one write to one file, written ahead of the apply. Applied is the
// crash marker: records that did not land are removed on reconciliation.
//
// With the per-file change-set model there is at most one applied record per
// chain: it represents the aggregate file change set, not one write. Its
// PreContent is the accepted baseline and PostContent the current file.
type Record struct {
	ID           string    `json:"id"`
	ChainID      string    `json:"chainId"`
	GroupID      string    `json:"groupId,omitempty"`
	RunID        string    `json:"runId,omitempty"`
	TurnID       string    `json:"turnId,omitempty"`
	Timestamp    time.Time `json:"timestamp"`
	Operation    string    `json:"operation"`
	Target       string    `json:"target"`
	Path         string    `json:"path"`
	ADRUUID      string    `json:"adrUuid,omitempty"`
	TemplateName string    `json:"templateName,omitempty"`
	PreContent   string    `json:"preContent"`
	PostContent  string    `json:"postContent"`
	PreETag      string    `json:"preETag,omitempty"`
	PostETag     string    `json:"postETag,omitempty"`
	Blocks       []Block   `json:"blocks"`
	Diff         string    `json:"diff,omitempty"`
	Added        int       `json:"added"`
	Removed      int       `json:"removed"`
	Applied      bool      `json:"applied"`
}

// State derives the record state from its blocks. A mixed record is pending.
func (r *Record) State() string {
	if len(r.Blocks) == 0 {
		if r.Applied {
			return StateKept
		}
		return StatePending
	}
	pending, kept, reverted := 0, 0, 0
	for i := range r.Blocks {
		switch r.Blocks[i].State {
		case BlockKept:
			kept++
		case BlockReverted:
			reverted++
		default:
			pending++
		}
	}
	switch {
	case pending > 0:
		return StatePending
	case kept > 0 && reverted > 0:
		return StatePending
	case reverted == len(r.Blocks):
		return StateReverted
	default:
		return StateKept
	}
}

// Pending reports whether any block is undecided.
func (r *Record) Pending() bool { return r.State() == StatePending }

// BlockedError reports an undo write that would leave the corpus with an
// identity conflict (duplicate UUID or title, or an occupied filename). It
// unwraps to ErrBlocked so the API maps it to 409 and the review surface can
// explain why the record is not individually revertible.
type BlockedError struct {
	Reason string
}

func (e *BlockedError) Error() string { return e.Reason }

func (e *BlockedError) Unwrap() error { return ErrBlocked }

// Chain is the per-file change set: one accepted baseline plus the current
// content. Pending blocks are always diff(AcceptedContent, current).
type Chain struct {
	ID           string `json:"id"`
	Target       string `json:"target"`
	ADRUUID      string `json:"adrUuid,omitempty"`
	TemplateName string `json:"templateName,omitempty"`
	Path         string `json:"path"`
	// OriginOperation records the operation that started the chain (create vs
	// update/delete). Folding later writes into the same change set preserves
	// it, so reverting a create-then-update chain deletes the file instead of
	// trying to restore an empty body.
	OriginOperation string `json:"originOperation,omitempty"`
	BaseContent     string `json:"baseContent"`
	// AcceptedContent is the file with every decided block applied (origin +
	// keeps + manual edits). It is the revert baseline.
	AcceptedContent string `json:"acceptedContent,omitempty"`
	// LayoutVersion 2 marks the per-file change-set layout. Older chains are
	// folded on read.
	LayoutVersion int    `json:"layoutVersion,omitzero"`
	CurrentETag   string `json:"currentETag,omitempty"`
	// PendingRecord is a write-ahead entry that has not been confirmed against
	// the disk yet. It is promoted to Records by MarkApplied or dropped by
	// reconciliation.
	PendingRecord *Record   `json:"pendingRecord,omitempty"`
	Records       []Record  `json:"records"`
	Stale         bool      `json:"stale,omitzero"`
	StaleReason   string    `json:"staleReason,omitempty"`
	UpdatedAt     time.Time `json:"updatedAt"`

	// Migrated is transient: the chain was folded from the legacy layout and
	// the store should persist the new shape.
	Migrated bool `json:"-"`
}

// Group is the metadata of one tool call that may have written several files.
type Group struct {
	ID        string    `json:"id"`
	Summary   string    `json:"summary"`
	RunID     string    `json:"runId,omitempty"`
	TurnID    string    `json:"turnId,omitempty"`
	Timestamp time.Time `json:"timestamp"`
	RecordIDs []string  `json:"recordIds"`
	// AutoKept counts the oldest pending changes kept to make room for this
	// group when the undo retention cap was reached.
	AutoKept int `json:"autoKept,omitzero"`
}

// isCreateOrigin reports whether this change set began by creating a file
// that did not exist before. record is the optional aggregate record used as a
// fallback for chains persisted before OriginOperation existed.
func (chain *Chain) isCreateOrigin(record *Record) bool {
	if chain == nil {
		return false
	}
	if chain.OriginOperation != "" {
		return chain.OriginOperation == OpCreate
	}
	return record != nil && record.Operation == OpCreate
}

// TargetRef identifies a chain owner.
type TargetRef struct {
	Target       string
	ADRUUID      string
	TemplateName string
	Path         string
}
