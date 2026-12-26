package changes

// RebaseAfterWrite folds an app-originated write (manual save, lint fix,
// reference repair, template reset) into the accepted baseline. A saved edit
// that overlaps a pending block accepts that block whole; untouched blocks
// stay pending. Ambiguity accepts the whole file rather than guessing.
func (s *Store) RebaseAfterWrite(ref TargetRef, newContent string, exists bool) error {
	chain, err := s.FindChain(ref)
	if err != nil || chain == nil {
		return err
	}
	if !exists {
		return s.staleChain(chain, "target-deleted")
	}
	if chain.Stale {
		return nil
	}
	record := chain.aggregateRecord()
	if record == nil || record.PostContent == newContent {
		return nil
	}
	return s.acceptManualSave(chain, newContent)
}

func (s *Store) staleChain(chain *Chain, reason string) error {
	chain.Stale = true
	chain.StaleReason = reason
	return s.SaveChain(chain)
}
