package tools

import (
	"context"
)

// DirtyDecision is the user's answer to a dirty-target confirmation.
type DirtyDecision string

// Dirty-target decisions.
const (
	DirtySave    DirtyDecision = "save"
	DirtyDecline DirtyDecision = "decline"
)

// UserQuestion is one structured question the agent asks a person. Options is
// empty for a free-text-only question; AllowText adds a free-text field next to
// the options.
type UserQuestion struct {
	Question  string
	Options   []string
	Multiple  bool
	AllowText bool
}

// UserAnswer is the validated answer to a UserQuestion. A skipped answer has no
// selected labels and no text.
type UserAnswer struct {
	Selected []string
	Text     string
	Skipped  bool
}

// RunInfo is the run-scoped context of one agent run. It is passed to the
// registry factory so a read-mode run never sees a write tool.
type RunInfo struct {
	RunID      string
	TurnID     string
	Mode       string
	DirtyADRID string
	Notifier   Notifier
}

// EditMode reports whether write tools may be registered.
func (r RunInfo) EditMode() bool { return r.Mode == "" || r.Mode == "edit" }

// Notifier is the seam from a tool to the live chat stream: applied changes,
// navigation requests, and the dirty-target question. All methods must be
// safe to call with a cancelled run.
type Notifier interface {
	ChangeApplied(ChangeEvent)
	UIOpen(UIOpenEvent)
	AskDirtyTarget(ctx context.Context, adrID, title string) (DirtyDecision, error)
	AskUser(ctx context.Context, question UserQuestion) (UserAnswer, error)
}

// ChangeEvent is the payload of change.applied.
type ChangeEvent struct {
	GroupID       string       `json:"groupId"`
	Summary       string       `json:"summary"`
	Files         []ChangeFile `json:"files"`
	Added         int          `json:"added"`
	Removed       int          `json:"removed"`
	RevertibleIDs []string     `json:"revertibleIds,omitempty"`
	StaleIDs      []string     `json:"staleIds,omitempty"`
	AutoKept      int          `json:"autoKept,omitempty"`
}

// ChangeFile is one applied file in a change.applied event.
type ChangeFile struct {
	ID           string `json:"id"`
	Path         string `json:"path"`
	Target       string `json:"target"`
	Operation    string `json:"operation"`
	ADRUUID      string `json:"adrUuid,omitempty"`
	TemplateName string `json:"templateName,omitempty"`
	Added        int    `json:"added"`
	Removed      int    `json:"removed"`
	State        string `json:"state"`
}

// UIOpenEvent is the payload of ui.open.
type UIOpenEvent struct {
	Target string `json:"target"`
	Label  string `json:"label"`
	URL    string `json:"url"`
}
