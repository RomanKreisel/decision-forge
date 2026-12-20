package changes

import (
	"fmt"
	"time"
)

// Result is the outcome of a keep/revert action. Failed names records that
// could not be reverted; the applied ones stay applied and revertible.
type Result struct {
	RecordIDs []string `json:"recordIds"`
	Reverted  []string `json:"reverted,omitempty"`
	Kept      []string `json:"kept,omitempty"`
	Failed    []string `json:"failed,omitempty"`
	NewETag   string   `json:"newETag,omitempty"`
}

// RestoreOptions controls "restore to before this change".
type RestoreOptions struct {
	Confirm     bool
	DiscardKept bool
}

// Revert restores the file's accepted baseline and deletes the change set.
// Kept blocks and manual edits are part of the baseline and stay in place.
func (s *Store) Revert(recordID string, targets TargetStore) (*Result, error) {
	chain, index, err := s.chainAndIndex(recordID)
	if err != nil {
		return nil, err
	}
	if chain.Stale {
		return nil, ErrStale
	}
	record := &chain.Records[index]
	if err := validateRestore(targets, chain, RestoreOpForChain(chain, record)); err != nil {
		return nil, err
	}
	if err := s.writeCurrent(chain, record, chain.AcceptedContent, targets); err != nil {
		return nil, err
	}
	if err := s.DeleteChain(chain.ID); err != nil {
		return nil, err
	}
	return &Result{RecordIDs: []string{recordID}, Reverted: []string{recordID}}, nil
}

// RevertBlock reverses one block in the current file and drops it from the
// change set. The accepted baseline is unchanged.
func (s *Store) RevertBlock(recordID, blockID string, targets TargetStore) (*Result, error) {
	chain, index, err := s.chainAndIndex(recordID)
	if err != nil {
		return nil, err
	}
	if chain.Stale {
		return nil, ErrStale
	}
	record := &chain.Records[index]
	_, block, _, err := pendingBlock(chain, blockID)
	if err != nil {
		return nil, err
	}
	current := record.PostContent
	next, applyErr := ApplyBlock(current, reverseBlock(current, *block))
	if applyErr != nil {
		return nil, applyErr
	}
	if err := validateRestore(targets, chain, RestoreOpForContent(chain, record, next)); err != nil {
		return nil, err
	}
	if err := s.writeCurrent(chain, record, next, targets); err != nil {
		return nil, err
	}
	if err := chain.recomputeAggregate(chain.AcceptedContent, next); err != nil {
		return nil, err
	}
	if err := s.finishChangeSet(chain); err != nil {
		return nil, err
	}
	return &Result{RecordIDs: []string{recordID}, Reverted: []string{recordID}}, nil
}

// Keep marks every block of a change set kept and removes the set.
func (s *Store) Keep(recordID string) (*Result, error) {
	chain, _, err := s.chainAndIndex(recordID)
	if err != nil {
		return nil, err
	}
	if err := s.DeleteChain(chain.ID); err != nil {
		return nil, err
	}
	return &Result{RecordIDs: []string{recordID}, Kept: []string{recordID}}, nil
}

// KeepBlock applies one block's new text to the accepted baseline and drops it
// from the pending set. No file write is needed.
func (s *Store) KeepBlock(recordID, blockID string) (*Result, error) {
	chain, index, err := s.chainAndIndex(recordID)
	if err != nil {
		return nil, err
	}
	if chain.Stale {
		return nil, ErrStale
	}
	record := &chain.Records[index]
	_, block, _, err := pendingBlock(chain, blockID)
	if err != nil {
		return nil, err
	}
	accepted, applyErr := acceptBlock(chain, *block)
	if applyErr != nil {
		return nil, applyErr
	}
	if err := chain.recomputeAggregate(accepted, record.PostContent); err != nil {
		return nil, err
	}
	if err := s.finishChangeSet(chain); err != nil {
		return nil, err
	}
	return &Result{RecordIDs: []string{recordID}, Kept: []string{recordID}}, nil
}

// KeepAll settles every stored change as kept and clears the undo store. No
// file is written; the returned result names the records that lost their undo.
func (s *Store) KeepAll() (*Result, error) {
	chains, err := s.ListChains()
	if err != nil {
		return nil, err
	}
	result := &Result{}
	for i := range chains {
		record := chains[i].aggregateRecord()
		if record == nil {
			continue
		}
		result.RecordIDs = append(result.RecordIDs, record.ID)
		result.Kept = append(result.Kept, record.ID)
	}
	if err := s.SettleAll(); err != nil {
		return nil, err
	}
	return result, nil
}

// KeepGroup marks every remaining file of a group kept. A record that was
// already rewritten by a later run is settled and therefore skipped.
func (s *Store) KeepGroup(groupID string) (*Result, error) {
	group, err := s.GetGroup(groupID)
	if err != nil {
		return nil, err
	}
	result := &Result{}
	for _, recordID := range group.RecordIDs {
		if _, err := s.Keep(recordID); err != nil {
			if err == ErrNotFound {
				continue
			}
			result.Failed = append(result.Failed, recordID)
			continue
		}
		result.Kept = append(result.Kept, recordID)
	}
	return result, nil
}

// revertPlanItem is one file write a batch revert would perform.
type revertPlanItem struct {
	chain  *Chain
	record *Record
}

// revertItemReady reports whether a record can be replayed and written now.
func revertItemReady(item *revertPlanItem) bool {
	return !item.chain.Stale && item.record.Applied && len(item.record.Blocks) > 0 && item.record.State() == StatePending
}

// pendingRevertItems returns the revertible aggregate record of every chain in
// newest-first order (ListChains already sorts by update time).
func pendingRevertItems(chains []Chain) []revertPlanItem {
	items := make([]revertPlanItem, 0, len(chains))
	for i := range chains {
		chain := &chains[i]
		record := chain.aggregateRecord()
		if record == nil {
			continue
		}
		item := revertPlanItem{chain: chain, record: record}
		if !revertItemReady(&item) {
			continue
		}
		items = append(items, item)
	}
	return items
}

func indexRevertItems(items []revertPlanItem) map[string]*revertPlanItem {
	out := make(map[string]*revertPlanItem, len(items))
	for i := range items {
		out[items[i].record.ID] = &items[i]
	}
	return out
}

// indexAllRevertItems indexes every current record, including stale ones, so a
// group can refuse atomically instead of silently reverting the remaining
// files.
func indexAllRevertItems(chains []Chain) map[string]*revertPlanItem {
	out := map[string]*revertPlanItem{}
	for i := range chains {
		chain := &chains[i]
		for j := range chain.Records {
			record := &chain.Records[j]
			out[record.ID] = &revertPlanItem{chain: chain, record: record}
		}
	}
	return out
}

// validateRevertPlan checks the whole batch against the final corpus before any
// file is written, so a blocked batch leaves the workspace untouched.
func validateRevertPlan(targets TargetStore, plan []*revertPlanItem) error {
	if targets == nil {
		return fmt.Errorf("no target store")
	}
	ops := make([]RestoreOp, len(plan))
	for i := range plan {
		ops[i] = RestoreOpForChain(plan[i].chain, plan[i].record)
	}
	return targets.ValidateRestoreSet(ops)
}

func (s *Store) applyRevert(item *revertPlanItem, targets TargetStore) error {
	if err := s.writeCurrent(item.chain, item.record, item.chain.AcceptedContent, targets); err != nil {
		return err
	}
	return s.DeleteChain(item.chain.ID)
}

// RevertGroup reverts every remaining file of a group in reverse write order.
// The whole group is validated as one corpus before the first write; a missing
// record was already settled and is skipped.
func (s *Store) RevertGroup(groupID string, targets TargetStore) (*Result, error) {
	group, err := s.GetGroup(groupID)
	if err != nil {
		return nil, err
	}
	chains, err := s.ListChains()
	if err != nil {
		return nil, err
	}
	items := indexAllRevertItems(chains)

	result := &Result{}
	plan := make([]*revertPlanItem, 0, len(group.RecordIDs))
	for i := len(group.RecordIDs) - 1; i >= 0; i-- {
		item := items[group.RecordIDs[i]]
		if item == nil {
			continue
		}
		if !revertItemReady(item) {
			result.Failed = append(result.Failed, item.record.ID)
			return result, ErrStale
		}
		plan = append(plan, item)
	}
	if len(plan) == 0 {
		return result, nil
	}
	for _, item := range plan {
		result.RecordIDs = append(result.RecordIDs, item.record.ID)
	}
	if err := validateRevertPlan(targets, plan); err != nil {
		for _, item := range plan {
			result.Failed = append(result.Failed, item.record.ID)
		}
		return result, err
	}
	for _, item := range plan {
		if err := s.applyRevert(item, targets); err != nil {
			result.Failed = append(result.Failed, item.record.ID)
			return result, err
		}
		result.Reverted = append(result.Reverted, item.record.ID)
	}
	return result, nil
}

// RevertAll reverts every remaining change group newest-first as one planned
// batch. The final corpus is validated before the first write; an independent
// failure is collected and the remaining files are still attempted.
func (s *Store) RevertAll(targets TargetStore) (*Result, error) {
	groups, err := s.ListGroups()
	if err != nil {
		return nil, err
	}
	chains, err := s.ListChains()
	if err != nil {
		return nil, err
	}
	items := pendingRevertItems(chains)
	byID := indexRevertItems(items)

	result := &Result{}
	seen := make(map[string]bool, len(items))
	plan := make([]*revertPlanItem, 0, len(items))
	for _, group := range groups {
		for i := len(group.RecordIDs) - 1; i >= 0; i-- {
			item := byID[group.RecordIDs[i]]
			if item == nil || seen[item.record.ID] {
				continue
			}
			seen[item.record.ID] = true
			plan = append(plan, item)
		}
	}
	// A chain whose group file was pruned is still revertible on its own.
	for i := range items {
		if seen[items[i].record.ID] {
			continue
		}
		plan = append(plan, &items[i])
	}
	if len(plan) == 0 {
		return result, nil
	}
	for _, item := range plan {
		result.RecordIDs = append(result.RecordIDs, item.record.ID)
	}
	if err := validateRevertPlan(targets, plan); err != nil {
		for _, item := range plan {
			result.Failed = append(result.Failed, item.record.ID)
		}
		return result, err
	}
	var lastErr error
	for _, item := range plan {
		if err := s.applyRevert(item, targets); err != nil {
			result.Failed = append(result.Failed, item.record.ID)
			lastErr = err
			continue
		}
		result.Reverted = append(result.Reverted, item.record.ID)
	}
	if len(result.Reverted) == 0 && lastErr != nil {
		// Nothing landed: report the cause instead of a partial success.
		return result, lastErr
	}
	return result, nil
}

// RestoreTo is now "revert all undecided changes": it writes the accepted
// baseline and deletes the change set. Confirmation is still required by the
// API because it discards every pending block of the file.
func (s *Store) RestoreTo(recordID string, opts RestoreOptions, targets TargetStore) (*Result, error) {
	if !opts.Confirm {
		return nil, fmt.Errorf("restore requires confirmation")
	}
	chain, index, err := s.chainAndIndex(recordID)
	if err != nil {
		return nil, err
	}
	if chain.Stale {
		return nil, ErrStale
	}
	record := &chain.Records[index]
	if err := validateRestore(targets, chain, RestoreOpForChain(chain, record)); err != nil {
		return nil, err
	}
	if err := s.writeCurrent(chain, record, chain.AcceptedContent, targets); err != nil {
		return nil, err
	}
	if err := s.DeleteChain(chain.ID); err != nil {
		return nil, err
	}
	return &Result{RecordIDs: []string{recordID}, Reverted: []string{recordID}}, nil
}

func validateRestore(targets TargetStore, chain *Chain, op RestoreOp) error {
	if targets == nil {
		return fmt.Errorf("no target store")
	}
	errs := targets.ValidateRestores([]RestoreOp{op})
	if len(errs) == 1 && errs[0] != nil {
		return errs[0]
	}
	return nil
}

func (s *Store) chainAndIndex(recordID string) (*Chain, int, error) {
	record, chain, err := s.FindRecord(recordID)
	if err != nil {
		return nil, 0, err
	}
	for i := range chain.Records {
		if chain.Records[i].ID == record.ID {
			return chain, i, nil
		}
	}
	return nil, 0, ErrNotFound
}

// finishChangeSet deletes a fully decided set and saves the rest.
func (s *Store) finishChangeSet(chain *Chain) error {
	chain.UpdatedAt = time.Now().UTC()
	if len(recordBlocks(chain)) == 0 {
		return s.DeleteChain(chain.ID)
	}
	return s.SaveChain(chain)
}

// writeCurrent writes the change set's new current content with a CAS guard and
// refuses when the file no longer matches the recorded content. A created file
// whose accepted baseline is empty is removed.
func (s *Store) writeCurrent(chain *Chain, record *Record, content string, targets TargetStore) error {
	if targets == nil {
		return fmt.Errorf("no target store")
	}
	switch chain.Target {
	case TargetADR:
		current, etag, exists, err := targets.ReadADR(chain.ADRUUID)
		if err != nil {
			return err
		}
		if exists && current != record.PostContent {
			return ErrStale
		}
		if !exists && record.PostContent != "" {
			return ErrStale
		}
		if content == "" && chain.isCreateOrigin(record) && chain.AcceptedContent == "" {
			if exists {
				if err := targets.DeleteADR(chain.ADRUUID, etag); err != nil {
					return err
				}
			}
			chain.CurrentETag = ""
			return nil
		}
		newETag, err := targets.RestoreADR(chain.ADRUUID, chain.Path, content, etag, exists)
		if err != nil {
			return err
		}
		chain.CurrentETag = newETag
		return nil
	case TargetTemplate:
		current, etag, exists, err := targets.ReadTemplate(chain.TemplateName)
		if err != nil {
			return err
		}
		if exists && current != record.PostContent {
			return ErrStale
		}
		if !exists && record.PostContent != "" {
			return ErrStale
		}
		if content == "" && chain.isCreateOrigin(record) && chain.AcceptedContent == "" {
			if exists {
				if err := targets.DeleteTemplate(chain.TemplateName, etag); err != nil {
					return err
				}
			}
			chain.CurrentETag = ""
			return nil
		}
		newETag, err := targets.WriteTemplate(chain.TemplateName, content, etag, !exists)
		if err != nil {
			return err
		}
		chain.CurrentETag = newETag
		return nil
	case TargetAttachment:
		current, etag, exists, err := targets.ReadAttachment(chain.Path)
		if err != nil {
			return err
		}
		if exists && current != record.PostContent {
			return ErrStale
		}
		if !exists && record.PostContent != "" {
			return ErrStale
		}
		if content == "" && chain.isCreateOrigin(record) && chain.AcceptedContent == "" {
			if exists {
				if err := targets.DeleteAttachment(chain.Path, etag); err != nil {
					return err
				}
			}
			chain.CurrentETag = ""
			return nil
		}
		newETag, err := targets.RestoreAttachment(chain.Path, content, etag, exists)
		if err != nil {
			return err
		}
		chain.CurrentETag = newETag
		return nil
	default:
		return fmt.Errorf("unknown change target %q", chain.Target)
	}
}

// reconcile checks whether an applied chain still matches its target. It is a
// conservative read-side guard; the write path checks again through CAS.
func (s *Store) reconcile(chain *Chain) error {
	if chain.Stale {
		return ErrStale
	}
	replay, err := Replay(chain, nil)
	if err != nil {
		chain.Stale = true
		chain.StaleReason = "external-edit"
		_ = s.SaveChain(chain)
		return ErrStale
	}
	// The write path checks the target again through CAS and the restore
	// validation, so this only catches an internal replay break.
	_ = replay
	return nil
}

func (s *Store) finish(chain *Chain, deleted bool, result *Result) (*Result, error) {
	if deleted {
		deleteUntil := -1
		for i := range chain.Records {
			if chain.Records[i].Operation == OpCreate {
				deleteUntil = i
				break
			}
		}
		if deleteUntil >= 0 && deleteUntil == len(chain.Records)-1 {
			chain.Records = chain.Records[:deleteUntil]
		}
	}
	chain.Stale = false
	chain.StaleReason = ""
	chain.UpdatedAt = time.Now().UTC()
	if err := s.compact(chain); err != nil {
		return nil, err
	}
	return result, nil
}

// compact folds a fully decided prefix into BaseContent and removes it. A
// kept record becomes the new base; a reverted record is dropped. The first
// pending record stops compaction so later replays stay valid.
func (s *Store) compact(chain *Chain) error {
	index := 0
	for index < len(chain.Records) {
		record := &chain.Records[index]
		switch record.State() {
		case StateKept:
			chain.BaseContent = record.PostContent
			index++
		case StateReverted:
			index++
		default:
			goto done
		}
	}
done:
	chain.Records = chain.Records[index:]
	if len(chain.Records) == 0 {
		return s.DeleteChain(chain.ID)
	}
	return s.SaveChain(chain)
}
