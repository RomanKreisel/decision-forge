package ops

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/romankreisel/decision-forge/pkg/adr"

	"github.com/danielgtaylor/huma/v2"
	"github.com/romankreisel/decision-forge/pkg/api"
	"github.com/romankreisel/decision-forge/pkg/changes"
)

// ListChanges returns applied changes grouped by the tool call that wrote
// them. Reconciliation runs first so a stale or abandoned write-ahead record is
// never offered as undoable.
func (h *APIHandler) ListChanges(ctx context.Context, input *api.ListChangesInput) (*api.ListChangesOutput, error) {
	wiring, err := h.chatService()
	if err != nil {
		return nil, err
	}
	if err := wiring.changes.ReconcileSettled(wiring.targets); err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	}
	revision, err := wiring.changes.Revision()
	if err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	}
	chains, err := wiring.changes.ListChains()
	if err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	}
	groups, err := wiring.changes.ListGroups()
	if err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	}
	blocked, warnings := changeRestoreNotes(wiring.targets, chains)
	return &api.ListChangesOutput{Body: buildChangeList(revision, chains, groups, blocked, warnings)}, nil
}

// changeRestoreNotes explains which pending records cannot be reverted on their
// own because the final corpus would keep a duplicate title or UUID, and which
// ones would leave a dangling reference. The batch actions still offer them:
// reverting the dependent change in the same plan makes the final state valid.
func changeRestoreNotes(targets changes.TargetStore, chains []changes.Chain) (map[string]string, map[string]string) {
	blocked := map[string]string{}
	warnings := map[string]string{}
	if targets == nil {
		return blocked, warnings
	}
	ops := make([]changes.RestoreOp, 0, len(chains))
	ids := make([]string, 0, len(chains))
	for i := range chains {
		chain := &chains[i]
		if chain.Stale {
			continue
		}
		for j := range chain.Records {
			record := &chain.Records[j]
			if !record.Applied || !record.Pending() {
				continue
			}
			ops = append(ops, changes.RestoreOpForChain(chain, record))
			ids = append(ids, record.ID)
		}
	}
	for i, err := range targets.ValidateRestores(ops) {
		if err != nil {
			blocked[ids[i]] = err.Error()
		}
	}
	for i, warning := range targets.RestoreWarnings(ops) {
		if warning != "" {
			warnings[ids[i]] = warning
		}
	}
	return blocked, warnings
}

func buildChangeList(revision int64, chains []changes.Chain, groups []changes.Group, blocked, warnings map[string]string) api.ListChangesBody {
	byID := make(map[string]*api.ChangeGroupBody, len(groups))
	for _, group := range groups {
		body := &api.ChangeGroupBody{
			ID: group.ID, Summary: group.Summary, RunID: group.RunID, TurnID: group.TurnID,
			Timestamp: group.Timestamp.Format(time.RFC3339), AutoKept: group.AutoKept, Records: []api.ChangeRecordBody{},
		}
		byID[group.ID] = body
	}
	for i := range chains {
		chain := &chains[i]
		for j := range chain.Records {
			record := &chain.Records[j]
			groupID := record.GroupID
			if groupID == "" {
				groupID = "record-" + record.ID
			}
			group := byID[groupID]
			if group == nil {
				group = &api.ChangeGroupBody{
					ID: groupID, Summary: autoGroupSummary(record), RunID: record.RunID, TurnID: record.TurnID,
					Timestamp: record.Timestamp.Format(time.RFC3339), Records: []api.ChangeRecordBody{},
				}
				byID[groupID] = group
			}
			group.Records = append(group.Records, changeRecordToBody(chain, record, false, blocked[record.ID], warnings[record.ID]))
		}
	}

	out := make([]api.ChangeGroupBody, 0, len(byID))
	for _, group := range byID {
		if len(group.Records) == 0 {
			continue
		}
		sort.SliceStable(group.Records, func(i, j int) bool {
			left, right := group.Records[i], group.Records[j]
			if left.Timestamp != right.Timestamp {
				return left.Timestamp < right.Timestamp
			}
			return left.ID < right.ID
		})
		out = append(out, *group)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Timestamp != out[j].Timestamp {
			return out[i].Timestamp > out[j].Timestamp
		}
		return out[i].ID > out[j].ID
	})
	return api.ListChangesBody{Revision: revision, Groups: out}
}

func changeTitle(record *changes.Record) string {
	if record.Target == changes.TargetTemplate && strings.TrimSpace(record.TemplateName) != "" {
		return record.TemplateName
	}
	if strings.TrimSpace(record.PostContent) != "" {
		if parsed, err := adr.ParseBytes([]byte(record.PostContent)); err == nil && strings.TrimSpace(parsed.Title) != "" {
			return strings.TrimSpace(parsed.Title)
		}
	}
	// A delete has no post-content; its title lives in the recorded pre-image.
	if strings.TrimSpace(record.PreContent) != "" {
		if parsed, err := adr.ParseBytes([]byte(record.PreContent)); err == nil && strings.TrimSpace(parsed.Title) != "" {
			return strings.TrimSpace(parsed.Title)
		}
	}
	base := filepath.Base(record.Path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func autoGroupSummary(record *changes.Record) string {
	if record.Path != "" {
		return fmt.Sprintf("Changed %s", record.Path)
	}
	return "Applied change"
}

// GetChange returns one record with its blocks, complete contents, and the
// reverse diff recomputed against the current file.
func (h *APIHandler) GetChange(ctx context.Context, input *api.GetChangeInput) (*api.GetChangeOutput, error) {
	wiring, err := h.chatService()
	if err != nil {
		return nil, err
	}
	if err := wiring.changes.ReconcileSettled(wiring.targets); err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	}
	record, chain, err := wiring.changes.FindRecord(input.ChangeID)
	if err != nil {
		return nil, mapChangeError(err)
	}
	blockedReason, restoreWarning := "", ""
	if wiring.targets != nil && !chain.Stale && record.Applied && len(record.Blocks) > 0 && record.State() == changes.StatePending {
		ops := []changes.RestoreOp{changes.RestoreOpForChain(chain, record)}
		if errs := wiring.targets.ValidateRestores(ops); len(errs) == 1 && errs[0] != nil {
			blockedReason = errs[0].Error()
		}
		if notes := wiring.targets.RestoreWarnings(ops); len(notes) == 1 {
			restoreWarning = notes[0]
		}
	}
	return &api.GetChangeOutput{Body: changeDetail(chain, record, blockedReason, restoreWarning)}, nil
}

func changeDetail(chain *changes.Chain, record *changes.Record, blockedReason, restoreWarning string) api.ChangeDetailBody {
	base := changeRecordToBody(chain, record, true, blockedReason, restoreWarning)
	detail := api.ChangeDetailBody{
		ID: base.ID, ChainID: base.ChainID, GroupID: base.GroupID, RunID: base.RunID, TurnID: base.TurnID,
		Timestamp: base.Timestamp, Sequence: base.Sequence, Operation: base.Operation, Target: base.Target, Path: base.Path,
		AdrUUID: base.AdrUUID, TemplateName: base.TemplateName, Added: base.Added, Removed: base.Removed,
		State: base.State, Stale: base.Stale, StaleReason: base.StaleReason, Blocked: base.Blocked,
		BlockedBy: base.BlockedBy, BlockedReason: base.BlockedReason, RestoreWarning: base.RestoreWarning,
		Revertible: base.Revertible,
		OldContent: record.PreContent, NewContent: record.PostContent, Diff: record.Diff,
		Blocks: base.Blocks,
	}
	if !chain.Stale {
		if diff, err := changes.ReverseDiff(chain, record.ID); err == nil {
			detail.ReverseDiff = diff
		}
	}
	return detail
}

// GetChangeDiff returns the forward diff of one applied record.
func (h *APIHandler) GetChangeDiff(ctx context.Context, input *api.ChangeActionInput) (*api.GetChangeDiffOutput, error) {
	wiring, err := h.chatService()
	if err != nil {
		return nil, err
	}
	if err := wiring.changes.ReconcileSettled(wiring.targets); err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	}
	record, _, err := wiring.changes.FindRecord(input.ChangeID)
	if err != nil {
		return nil, mapChangeError(err)
	}
	return &api.GetChangeDiffOutput{Body: []api.ChangeFileBody{{
		Path: record.Path, Target: record.Target, Operation: record.Operation,
		TemplateName: record.TemplateName, AdrUUID: record.ADRUUID,
		Diff: record.Diff, Added: record.Added, Removed: record.Removed,
	}}}, nil
}

// KeepChange drops the undo record for one change; the content stays.
func (h *APIHandler) KeepChange(ctx context.Context, input *api.ChangeActionInput) (*api.ChangeActionOutput, error) {
	wiring, err := h.chatService()
	if err != nil {
		return nil, err
	}
	result, err := wiring.changes.Keep(input.ChangeID)
	if err != nil {
		return nil, mapChangeError(err)
	}
	return &api.ChangeActionOutput{Body: changeResultToBody(result)}, nil
}

// RevertChange reverses one applied change through the guarded target store.
func (h *APIHandler) RevertChange(ctx context.Context, input *api.ChangeActionInput) (*api.ChangeActionOutput, error) {
	wiring, err := h.chatService()
	if err != nil {
		return nil, err
	}
	result, err := wiring.changes.Revert(input.ChangeID, wiring.targets)
	if err != nil {
		return nil, mapChangeError(err)
	}
	return &api.ChangeActionOutput{Body: changeResultToBody(result)}, nil
}

// KeepChangeBlock keeps one block and leaves the rest of the record pending.
func (h *APIHandler) KeepChangeBlock(ctx context.Context, input *api.ChangeBlockActionInput) (*api.ChangeActionOutput, error) {
	wiring, err := h.chatService()
	if err != nil {
		return nil, err
	}
	result, err := wiring.changes.KeepBlock(input.ChangeID, input.BlockID)
	if err != nil {
		return nil, mapChangeError(err)
	}
	return &api.ChangeActionOutput{Body: changeResultToBody(result)}, nil
}

// RevertChangeBlock reverses one block and rebases the remaining overlay.
func (h *APIHandler) RevertChangeBlock(ctx context.Context, input *api.ChangeBlockActionInput) (*api.ChangeActionOutput, error) {
	wiring, err := h.chatService()
	if err != nil {
		return nil, err
	}
	result, err := wiring.changes.RevertBlock(input.ChangeID, input.BlockID, wiring.targets)
	if err != nil {
		return nil, mapChangeError(err)
	}
	return &api.ChangeActionOutput{Body: changeResultToBody(result)}, nil
}

// KeepChangeGroup keeps every record of one tool call.
func (h *APIHandler) KeepChangeGroup(ctx context.Context, input *api.ChangeGroupActionInput) (*api.ChangeActionOutput, error) {
	wiring, err := h.chatService()
	if err != nil {
		return nil, err
	}
	result, err := wiring.changes.KeepGroup(input.GroupID)
	if err != nil {
		return nil, mapChangeError(err)
	}
	return &api.ChangeActionOutput{Body: changeResultToBody(result)}, nil
}

// RevertChangeGroup reverts a group in reverse write order and stops on the
// first conflict.
func (h *APIHandler) RevertChangeGroup(ctx context.Context, input *api.ChangeGroupActionInput) (*api.ChangeActionOutput, error) {
	wiring, err := h.chatService()
	if err != nil {
		return nil, err
	}
	result, err := wiring.changes.RevertGroup(input.GroupID, wiring.targets)
	if err != nil {
		return nil, mapChangeError(err)
	}
	return &api.ChangeActionOutput{Body: changeResultToBody(result)}, nil
}

// KeepAllChanges settles every stored change as kept and clears the undo store.
func (h *APIHandler) KeepAllChanges(ctx context.Context, input *api.ListChangesInput) (*api.ChangeActionOutput, error) {
	wiring, err := h.chatService()
	if err != nil {
		return nil, err
	}
	result, err := wiring.changes.KeepAll()
	if err != nil {
		return nil, mapChangeError(err)
	}
	return &api.ChangeActionOutput{Body: changeResultToBody(result)}, nil
}

// RevertAllChanges reverts every remaining change group newest-first and
// reports a partial result on the first conflict.
func (h *APIHandler) RevertAllChanges(ctx context.Context, input *api.ListChangesInput) (*api.ChangeActionOutput, error) {
	wiring, err := h.chatService()
	if err != nil {
		return nil, err
	}
	result, err := wiring.changes.RevertAll(wiring.targets)
	if err != nil {
		// A plan-level conflict wrote nothing: report it as a conflict so the
		// review surface can show the reason. A best-effort failure after some
		// records landed keeps the partial result visible.
		if result != nil && len(result.Reverted) > 0 {
			return &api.ChangeActionOutput{Body: changeResultToBody(result)}, nil
		}
		return nil, mapChangeError(err)
	}
	return &api.ChangeActionOutput{Body: changeResultToBody(result)}, nil
}

// RestoreChange restores a file to its content before the selected change and
// discards that change and every later one.
func (h *APIHandler) RestoreChange(ctx context.Context, input *api.RestoreChangeInput) (*api.ChangeActionOutput, error) {
	if !input.Body.Confirm {
		return nil, huma.Error400BadRequest("restore requires confirmation")
	}
	wiring, err := h.chatService()
	if err != nil {
		return nil, err
	}
	result, err := wiring.changes.RestoreTo(input.ChangeID, changes.RestoreOptions{
		Confirm: true, DiscardKept: input.Body.DiscardKept,
	}, wiring.targets)
	if err != nil {
		return nil, mapChangeError(err)
	}
	return &api.ChangeActionOutput{Body: changeResultToBody(result)}, nil
}

func changeResultToBody(result *changes.Result) api.ChangeActionResultBody {
	if result == nil {
		return api.ChangeActionResultBody{}
	}
	return api.ChangeActionResultBody{
		RecordIDs: result.RecordIDs, Kept: result.Kept, Reverted: result.Reverted, Failed: result.Failed,
	}
}

// changeRecordToBody projects one record onto the API form. WithBlocks adds the
// reviewable blocks and their block-level reverse diffs.
func changeRecordToBody(chain *changes.Chain, record *changes.Record, withBlocks bool, blockedReason, restoreWarning string) api.ChangeRecordBody {
	blocking := blockingRecordIDs(chain, record)
	blocked := len(blocking) > 0 || blockedReason != ""
	state := record.State()
	if chain.Stale {
		state = changes.StateStale
	} else if blocked {
		state = changes.StateBlocked
	}
	body := api.ChangeRecordBody{
		ID: record.ID, ChainID: record.ChainID, GroupID: record.GroupID, RunID: record.RunID, TurnID: record.TurnID,
		Timestamp: record.Timestamp.Format(time.RFC3339), Sequence: record.Timestamp.UnixNano(),
		Operation: record.Operation, Target: record.Target,
		Path: record.Path, Title: changeTitle(record), AdrUUID: record.ADRUUID, TemplateName: record.TemplateName,
		Added: record.Added, Removed: record.Removed, State: state,
		Stale: chain.Stale, StaleReason: chain.StaleReason, Blocked: blocked, BlockedBy: blocking,
		BlockedReason: blockedReason, RestoreWarning: restoreWarning,
		BlockCount: len(record.Blocks),
		Revertible: !chain.Stale && !blocked && record.Applied && record.State() == changes.StatePending,
	}
	if withBlocks {
		body.Blocks = make([]api.ChangeBlockBody, 0, len(record.Blocks))
		for idx := range record.Blocks {
			block := &record.Blocks[idx]
			blockBody := api.ChangeBlockBody{
				ID: block.ID, Path: block.Path,
				OldStartLine: block.OldStartLine, OldLineCount: block.OldLineCount,
				NewStartLine: block.NewStartLine, NewLineCount: block.NewLineCount,
				OldText: block.OldText, NewText: block.NewText, State: block.State,
				BeforeText: block.BeforeText, AfterText: block.AfterText,
			}
			if !chain.Stale && record.State() == changes.StatePending {
				if diff, err := changes.ReverseBlockDiff(chain, record.ID, block.ID); err == nil {
					blockBody.ReverseDiff = diff
				}
			}
			body.Blocks = append(body.Blocks, blockBody)
		}
	}
	return body
}

// blockingRecordIDs reports later records that make a replay ambiguous. A
// create cannot be undone while a later record targets the same file; any
// other record is checked by replaying the overlay without it.
func blockingRecordIDs(chain *changes.Chain, record *changes.Record) []string {
	if chain.Stale || record.State() != changes.StatePending || !record.Applied {
		return nil
	}
	if record.Operation == changes.OpCreate {
		var later []string
		found := false
		for i := range chain.Records {
			if chain.Records[i].ID == record.ID {
				found = true
				continue
			}
			if found {
				later = append(later, chain.Records[i].ID)
			}
		}
		return later
	}
	if _, err := changes.ReverseDiff(chain, record.ID); err != nil {
		var conflict *changes.ConflictError
		if errors.As(err, &conflict) {
			return conflict.RecordIDs
		}
	}
	return nil
}

// mapChangeError converts undo-store errors to RFC 9457 problem responses.
func mapChangeError(err error) error {
	if err == nil {
		return nil
	}
	var conflict *changes.ConflictError
	if errors.As(err, &conflict) {
		return conflictModel(err, conflict.RecordIDs)
	}
	var duplicate *adr.ErrDuplicateIdentity
	if errors.As(err, &duplicate) {
		return api.ProblemError(409, "changes/duplicate_identity", err.Error())
	}
	var blocked *changes.BlockedError
	if errors.As(err, &blocked) {
		return api.ProblemError(409, "changes/blocked", blocked.Reason)
	}
	var damaged *adr.ErrIdentityDamaged
	if errors.As(err, &damaged) {
		return api.ProblemError(409, "changes/identity_damaged", damaged.Error())
	}
	switch {
	case errors.Is(err, adr.ErrUnresolvedSupersededBy), errors.Is(err, adr.ErrUnresolvedBodyLink):
		return api.ProblemError(409, "changes/unresolved_reference", err.Error())
	case errors.Is(err, changes.ErrBlocked):
		return api.ProblemError(409, "changes/blocked", err.Error())
	case errors.Is(err, changes.ErrStale):
		return api.ProblemError(409, "changes/stale", err.Error())
	case errors.Is(err, changes.ErrKeptAfter):
		return api.ProblemError(409, "changes/kept_after", err.Error())
	case errors.Is(err, changes.ErrTooManyPending):
		return api.ProblemError(409, "changes/too_many_pending", "too many pending changes; keep or revert existing changes first")
	case errors.Is(err, changes.ErrConflict):
		return api.ProblemError(412, "changes/conflict", err.Error())
	case errors.Is(err, changes.ErrNotFound):
		return api.ProblemError(404, "changes/not_found", "change not found")
	default:
		return api.ProblemError(500, "changes/internal_error", err.Error())
	}
}

func conflictModel(err error, recordIDs []string) error {
	problem := api.ProblemError(409, "changes/conflict", err.Error())
	model, ok := problem.(*huma.ErrorModel)
	if !ok {
		return problem
	}
	for _, id := range recordIDs {
		model.Errors = append(model.Errors, &huma.ErrorDetail{
			Location: "path.blockingRecord", Message: id, Value: id,
		})
	}
	return model
}
