package api

// ChangeBlockBody is one reviewable block of an applied change.
type ChangeBlockBody struct {
	ID           string `json:"id" doc:"Stable block ID"`
	BeforeText   string `json:"beforeText" required:"false" doc:"Up to two unchanged lines above the block"`
	AfterText    string `json:"afterText" required:"false" doc:"Up to two unchanged lines below the block"`
	Path         string `json:"path" doc:"File path or template name"`
	OldStartLine int    `json:"oldStartLine" doc:"1-based start line in the pre-change content"`
	OldLineCount int    `json:"oldLineCount" doc:"Number of replaced pre-change lines"`
	NewStartLine int    `json:"newStartLine" doc:"1-based start line in the post-change content"`
	NewLineCount int    `json:"newLineCount" doc:"Number of inserted lines"`
	OldText      string `json:"oldText" doc:"Exact pre-change text"`
	NewText      string `json:"newText" doc:"Exact post-change text"`
	State        string `json:"state" enum:"pending,kept,reverted" doc:"Block decision state"`
	ReverseDiff  string `json:"reverseDiff" required:"false" doc:"Diff that reverting this block would apply now"`
}

// ChangeRecordBody is one file write inside a change group.
type ChangeRecordBody struct {
	ID             string            `json:"id" doc:"Change record ID"`
	ChainID        string            `json:"chainId" doc:"Per-file undo chain ID"`
	GroupID        string            `json:"groupId" required:"false" doc:"Change group produced by one tool call"`
	RunID          string            `json:"runId" required:"false" doc:"Chat run that produced the record"`
	TurnID         string            `json:"turnId" required:"false" doc:"Chat turn that produced the record"`
	Timestamp      string            `json:"timestamp" doc:"RFC 3339 write timestamp"`
	Sequence       int64             `json:"sequence" doc:"Monotonic write sequence (Unix nanoseconds); orders records in the same chain"`
	Operation      string            `json:"operation" enum:"create,update,delete" doc:"File operation"`
	Target         string            `json:"target" enum:"adr,template" doc:"File target"`
	Path           string            `json:"path" doc:"File path relative to the ADR directory, or the template name"`
	Title          string            `json:"title" required:"false" doc:"Current ADR title, or the template name"`
	AdrUUID        string            `json:"adrUuid" required:"false" doc:"ADR UUID for ADR targets"`
	TemplateName   string            `json:"templateName" required:"false" doc:"Configured template name for template targets"`
	Added          int               `json:"added" doc:"Added lines"`
	Removed        int               `json:"removed" doc:"Removed lines"`
	State          string            `json:"state" enum:"pending,kept,reverted,stale,blocked" doc:"Derived record state"`
	Stale          bool              `json:"stale" doc:"Whether the undo chain was invalidated by an external edit"`
	StaleReason    string            `json:"staleReason" required:"false" doc:"Why the chain became stale"`
	Blocked        bool              `json:"blocked" doc:"Whether a later change or the final corpus blocks a revert"`
	BlockedBy      []string          `json:"blockedBy" required:"false" doc:"Later records that block a revert"`
	BlockedReason  string            `json:"blockedReason" required:"false" doc:"Why this record cannot be reverted on its own"`
	RestoreWarning string            `json:"restoreWarning" required:"false" doc:"Non-fatal consequence of reverting this record"`
	BlockCount     int               `json:"blockCount" doc:"Number of reviewable blocks"`
	Revertible     bool              `json:"revertible" doc:"Whether the record can be kept or reverted now"`
	Blocks         []ChangeBlockBody `json:"blocks" required:"false" doc:"Reviewable blocks; detail endpoint only"`
}

// ChangeGroupBody is one tool call's changes, grouped for review.
type ChangeGroupBody struct {
	ID        string             `json:"id" doc:"Change group ID"`
	Summary   string             `json:"summary" required:"false" doc:"One-sentence change summary"`
	RunID     string             `json:"runId" required:"false" doc:"Chat run that produced the group"`
	TurnID    string             `json:"turnId" required:"false" doc:"Chat turn that produced the group"`
	Timestamp string             `json:"timestamp" doc:"RFC 3339 group timestamp"`
	AutoKept  int                `json:"autoKept,omitempty" doc:"Oldest pending changes kept automatically to make room for this group"`
	Records   []ChangeRecordBody `json:"records" doc:"File records of this group"`
}

// ListChangesBody is the grouped change list.
type ListChangesBody struct {
	Revision int64             `json:"revision" doc:"Monotonic store revision; refetch the list when it changes"`
	Groups   []ChangeGroupBody `json:"groups" doc:"Change groups, newest first"`
}

// ListChangesInput lists the applied changes (no parameters).
type ListChangesInput struct{}

// ListChangesOutput is the response of GET /api/ai/changes.
type ListChangesOutput struct {
	Body ListChangesBody
}

// ChangeDetailBody is the full detail of one change record.
type ChangeDetailBody struct {
	ID             string            `json:"id" doc:"Change record ID"`
	ChainID        string            `json:"chainId" doc:"Per-file undo chain ID"`
	GroupID        string            `json:"groupId" required:"false" doc:"Change group produced by one tool call"`
	RunID          string            `json:"runId" required:"false" doc:"Chat run that produced the record"`
	TurnID         string            `json:"turnId" required:"false" doc:"Chat turn that produced the record"`
	Timestamp      string            `json:"timestamp" doc:"RFC 3339 write timestamp"`
	Sequence       int64             `json:"sequence" doc:"Monotonic write sequence (Unix nanoseconds); orders records in the same chain"`
	Operation      string            `json:"operation" enum:"create,update,delete" doc:"File operation"`
	Target         string            `json:"target" enum:"adr,template" doc:"File target"`
	Path           string            `json:"path" doc:"File path relative to the ADR directory, or the template name"`
	AdrUUID        string            `json:"adrUuid" required:"false" doc:"ADR UUID for ADR targets"`
	TemplateName   string            `json:"templateName" required:"false" doc:"Configured template name for template targets"`
	Added          int               `json:"added" doc:"Added lines"`
	Removed        int               `json:"removed" doc:"Removed lines"`
	State          string            `json:"state" enum:"pending,kept,reverted,stale,blocked" doc:"Derived record state"`
	Stale          bool              `json:"stale" doc:"Whether the undo chain was invalidated by an external edit"`
	StaleReason    string            `json:"staleReason" required:"false" doc:"Why the chain became stale"`
	Blocked        bool              `json:"blocked" doc:"Whether a later change or the final corpus blocks a revert"`
	BlockedBy      []string          `json:"blockedBy" required:"false" doc:"Later records that block a revert"`
	BlockedReason  string            `json:"blockedReason" required:"false" doc:"Why this record cannot be reverted on its own"`
	RestoreWarning string            `json:"restoreWarning" required:"false" doc:"Non-fatal consequence of reverting this record"`
	Revertible     bool              `json:"revertible" doc:"Whether the record can be kept or reverted now"`
	OldContent     string            `json:"oldContent" doc:"Complete pre-change content"`
	NewContent     string            `json:"newContent" doc:"Complete post-change content"`
	Diff           string            `json:"diff" doc:"Forward unified diff of the change"`
	ReverseDiff    string            `json:"reverseDiff" required:"false" doc:"Diff that reverting this whole record would apply now"`
	Blocks         []ChangeBlockBody `json:"blocks" doc:"Reviewable blocks"`
}

// GetChangeInput selects one applied change record.
type GetChangeInput struct {
	ChangeID string `path:"changeId" doc:"Change record ID"`
}

// GetChangeOutput is the response of GET /api/ai/changes/{changeId}.
type GetChangeOutput struct {
	Body ChangeDetailBody
}

// ChangeActionResultBody reports a keep/revert/restore outcome. Reverted and
// Kept name records that landed; Failed names records that could not.
type ChangeActionResultBody struct {
	RecordIDs []string `json:"recordIds" doc:"Records the action targeted"`
	Kept      []string `json:"kept" required:"false" doc:"Records kept by the action"`
	Reverted  []string `json:"reverted" required:"false" doc:"Records reverted by the action"`
	Failed    []string `json:"failed" required:"false" doc:"Records the action could not apply"`
}

// ChangeActionOutput is the response of a keep/revert/restore endpoint.
type ChangeActionOutput struct {
	Body ChangeActionResultBody
}

// ChangeActionInput selects one change record.
type ChangeActionInput struct {
	ChangeID string `path:"changeId" doc:"Change record ID"`
}

// ChangeBlockActionInput selects one block inside a change record.
type ChangeBlockActionInput struct {
	ChangeID string `path:"changeId" doc:"Change record ID"`
	BlockID  string `path:"blockId" doc:"Block ID"`
}

// ChangeGroupActionInput selects one change group.
type ChangeGroupActionInput struct {
	GroupID string `path:"groupId" doc:"Change group ID"`
}

// RestoreChangeBody controls "restore to before this change".
type RestoreChangeBody struct {
	Confirm     bool `json:"confirm" doc:"Restore is destructive and requires explicit confirmation"`
	DiscardKept bool `json:"discardKept" required:"false" doc:"Also discard later records the user explicitly kept"`
}

// RestoreChangeInput is the request of POST /api/ai/changes/{changeId}/restore.
type RestoreChangeInput struct {
	ChangeID string `path:"changeId" doc:"Change record ID"`
	Body     RestoreChangeBody
}

// ChangeFileBody is one file's forward diff for the compatibility diff route.
type ChangeFileBody struct {
	Path         string `json:"path" doc:"File path or template name"`
	Target       string `json:"target" doc:"File target"`
	Operation    string `json:"operation" doc:"File operation"`
	TemplateName string `json:"templateName" required:"false" doc:"Configured template name for template targets"`
	AdrUUID      string `json:"adrUuid" required:"false" doc:"ADR UUID for ADR targets"`
	Diff         string `json:"diff" doc:"Forward unified diff of the change"`
	Added        int    `json:"added" doc:"Added lines"`
	Removed      int    `json:"removed" doc:"Removed lines"`
}

// GetChangeDiffOutput is the response of GET /api/ai/changes/{changeId}/diff.
type GetChangeDiffOutput struct {
	Body []ChangeFileBody
}
