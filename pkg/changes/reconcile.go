package changes

import "fmt"

// Reconcile repairs a change set against the target's current content. It
// promotes a write-ahead record that landed, drops one that did not, and marks
// anything else stale instead of offering a wrong undo.
func (s *Store) Reconcile(chainID string, current string, exists bool) (*Chain, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reconcileLocked(chainID, current, exists)
}

// reconcileLocked assumes s.mu is held for the whole check-and-update sequence.
func (s *Store) reconcileLocked(chainID string, current string, exists bool) (*Chain, error) {
	chain, err := s.getChain(chainID)
	if err != nil {
		return nil, err
	}
	if chain.Stale {
		return chain, nil
	}

	if pending := chain.PendingRecord; pending != nil {
		// A delete lands as an absent target with empty post-content; an update
		// or create lands when the target matches its post-content.
		if (exists && current == pending.PostContent) || (!exists && pending.PostContent == "") {
			record := *pending
			record.Applied = true
			chain.PendingRecord = nil
			if chain.OriginOperation == "" {
				chain.OriginOperation = record.Operation
			}
			if len(record.Blocks) == 0 {
				if err := s.deleteChainLocked(chain.ID); err != nil {
					return nil, err
				}
				return nil, ErrNotFound
			}
			chain.Records = []Record{record}
			if err := s.saveChain(chain); err != nil {
				return nil, err
			}
			return chain, nil
		}
		if (!exists && chain.AcceptedContent == "") || (exists && current == chain.AcceptedContent) {
			chain.PendingRecord = nil
			if len(chain.Records) == 0 {
				if err := s.deleteChainLocked(chain.ID); err != nil {
					return nil, err
				}
				return nil, ErrNotFound
			}
			if err := s.saveChain(chain); err != nil {
				return nil, err
			}
			return chain, nil
		}
		return s.markStale(chain, "pending-write-mismatch")
	}

	record := chain.aggregateRecord()
	if record == nil || len(record.Blocks) == 0 {
		// A folded legacy chain may have no undecided work left; it must not
		// reappear as an empty review entry.
		if err := s.deleteChainLocked(chain.ID); err != nil {
			return nil, err
		}
		return nil, ErrNotFound
	}
	if !exists {
		if record.Operation == OpCreate && chain.AcceptedContent == "" {
			if err := s.deleteChainLocked(chain.ID); err != nil {
				return nil, err
			}
			return nil, ErrNotFound
		}
		// A delete is expected to leave no target. Keep it revertible instead
		// of marking the chain stale just because the file is gone.
		if record.Operation == OpDelete {
			return chain, nil
		}
		return s.markStale(chain, "target-missing")
	}
	if current != record.PostContent {
		return s.markStale(chain, "external-edit")
	}
	if !record.Applied {
		record.Applied = true
		if err := s.saveChain(chain); err != nil {
			return nil, err
		}
	}
	return chain, nil
}

func tailUnappliedCreates(chain *Chain) bool {
	for i := len(chain.Records) - 1; i >= 0; i-- {
		record := &chain.Records[i]
		if record.Applied {
			return false
		}
		if record.Operation != OpCreate {
			return false
		}
	}
	return len(chain.Records) > 0
}

func replayApplied(chain *Chain) (string, error) {
	skip := map[string][]string{}
	for i := range chain.Records {
		if !chain.Records[i].Applied {
			skip[chain.Records[i].ID] = nil
		}
	}
	return Replay(chain, skip)
}

// markStale assumes s.mu is held.
func (s *Store) markStale(chain *Chain, reason string) (*Chain, error) {
	chain.Stale = true
	chain.StaleReason = reason
	if err := s.saveChain(chain); err != nil {
		return nil, err
	}
	return chain, nil
}

// ReconcileAll re-checks every chain against the target store, including
// write-ahead records from a process that stopped mid-write. It is meant for
// startup recovery, not for read requests: reconciling a record while its
// write is still in flight would drop the undo entry.
func (s *Store) ReconcileAll(targets TargetStore) error {
	return s.reconcileAll(targets, true)
}

// ReconcileSettled re-checks every chain that has no write-ahead record. Read
// and action endpoints use it so a concurrent write keeps its pending record
// until the write tool marks it applied.
func (s *Store) ReconcileSettled(targets TargetStore) error {
	return s.reconcileAll(targets, false)
}

func (s *Store) reconcileAll(targets TargetStore, includePending bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	chains, err := s.listChains()
	if err != nil {
		return err
	}
	for i := range chains {
		chain := &chains[i]
		if chain.PendingRecord != nil && !includePending {
			continue
		}
		var (
			content string
			exists  bool
			readErr error
		)
		switch chain.Target {
		case TargetADR:
			content, _, exists, readErr = targets.ReadADR(chain.ADRUUID)
		case TargetTemplate:
			content, _, exists, readErr = targets.ReadTemplate(chain.TemplateName)
		case TargetAttachment:
			content, _, exists, readErr = targets.ReadAttachment(chain.Path)
		default:
			readErr = fmt.Errorf("unknown change target %q", chain.Target)
		}
		if readErr != nil {
			return readErr
		}
		if _, err := s.reconcileLocked(chain.ID, content, exists); err != nil && err != ErrNotFound {
			return err
		}
	}
	return nil
}
