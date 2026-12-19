package changes

import (
	"sort"
	"strings"
	"time"

	"github.com/hexops/gotextdiff"
	"github.com/hexops/gotextdiff/myers"
	"github.com/hexops/gotextdiff/span"
)

// ChangeSetLayoutVersion is the persisted per-file change-set layout. Chains
// without it are folded by migrateChain on read.
const ChangeSetLayoutVersion = 2

// migrateChain folds a legacy multi-record chain into one aggregate record.
// It is pure: the store persists a migrated chain on read. Reverted blocks are
// already reflected in the file; only undecided work stays in the aggregate. A
// legacy tail whose write was never confirmed becomes the write-ahead record so
// Reconcile can decide from the disk. An ambiguous replay marks the chain stale
// instead of guessing at an undo that may no longer be valid.
func migrateChain(chain *Chain) {
	if chain == nil || chain.LayoutVersion >= ChangeSetLayoutVersion {
		return
	}
	chain.LayoutVersion = ChangeSetLayoutVersion
	chain.Migrated = true
	if chain.AcceptedContent == "" {
		chain.AcceptedContent = chain.BaseContent
	}
	if len(chain.Records) == 0 {
		return
	}
	if chain.OriginOperation == "" {
		chain.OriginOperation = chain.Records[0].Operation
	}

	skip := make(map[string][]string, len(chain.Records))
	applied := make([]*Record, 0, len(chain.Records))
	var unapplied *Record
	for i := range chain.Records {
		record := &chain.Records[i]
		if !record.Applied {
			// Only the last unconfirmed write can be the write-ahead tail; an
			// earlier one never landed and is dropped.
			unapplied = record
			skip[record.ID] = nil
			continue
		}
		applied = append(applied, record)
		ids := make([]string, 0, len(record.Blocks))
		for j := range record.Blocks {
			if record.Blocks[j].State != BlockKept && record.Blocks[j].State != BlockReverted {
				ids = append(ids, record.Blocks[j].ID)
			}
		}
		if len(ids) > 0 {
			skip[record.ID] = ids
		}
	}
	if len(applied) == 0 && unapplied == nil {
		chain.Records = nil
		chain.AcceptedContent = chain.BaseContent
		return
	}

	current, currentErr := ReplayApplied(chain)
	accepted, acceptedErr := Replay(chain, skip)
	if currentErr != nil {
		if len(applied) > 0 {
			current = applied[len(applied)-1].PostContent
		} else {
			current = chain.BaseContent
		}
	}
	if acceptedErr != nil {
		accepted = chain.BaseContent
	}

	chain.AcceptedContent = accepted
	chain.BaseContent = accepted
	chain.Records = nil
	if len(applied) > 0 {
		first := applied[0]
		record := *applied[len(applied)-1]
		record.PreContent = accepted
		record.PostContent = current
		record.Operation = first.Operation
		record.Applied = true
		blocks, blockErr := ComputeBlocks(chain.Path, accepted, current)
		record.Blocks = blocks
		record.Diff, record.Added, record.Removed = BuildDiff(chain.Path, chain.Path, accepted, current)
		if blockErr != nil {
			chain.Stale = true
			chain.StaleReason = "migration-blocks"
		}
		chain.Records = []Record{record}
	}
	if currentErr != nil || acceptedErr != nil {
		chain.Stale = true
		chain.StaleReason = "migration-replay"
	}

	if unapplied != nil {
		pending := *unapplied
		pending.PreContent = current
		pending.Applied = false
		blocks, blockErr := ComputeBlocks(chain.Path, current, pending.PostContent)
		pending.Blocks = blocks
		pending.Diff, pending.Added, pending.Removed = BuildDiff(chain.Path, chain.Path, current, pending.PostContent)
		if blockErr != nil {
			chain.Stale = true
			chain.StaleReason = "migration-write-ahead"
		}
		chain.PendingRecord = &pending
	}
}

// ReplayApplied replays only records whose write landed.
func ReplayApplied(chain *Chain) (string, error) {
	return Replay(chain, skipUnapplied(chain))
}

// skipUnapplied removes legacy write-ahead records that never landed.
func skipUnapplied(chain *Chain) map[string][]string {
	out := make(map[string][]string, len(chain.Records))
	for i := range chain.Records {
		if !chain.Records[i].Applied {
			out[chain.Records[i].ID] = nil
		}
	}
	return out
}

// aggregateRecord returns the single applied record of a folded chain.
func (chain *Chain) aggregateRecord() *Record {
	if len(chain.Records) == 0 {
		return nil
	}
	return &chain.Records[0]
}

// currentContent is the on-disk content this change set was recorded against.
func (chain *Chain) currentContent() string {
	if record := chain.aggregateRecord(); record != nil {
		return record.PostContent
	}
	return chain.AcceptedContent
}

// recomputeAggregate refreshes the record's blocks and stats from an accepted
// baseline and the current content. It keeps the chain's single-record shape.
func (chain *Chain) recomputeAggregate(accepted, current string) error {
	blocks, err := ComputeBlocks(chain.Path, accepted, current)
	if err != nil {
		return err
	}
	diff, added, removed := BuildDiff(chain.Path, chain.Path, accepted, current)
	chain.AcceptedContent = accepted
	chain.BaseContent = accepted
	record := chain.aggregateRecord()
	if record == nil {
		record = &Record{
			ID:        chain.ID,
			ChainID:   chain.ID,
			Target:    chain.Target,
			Path:      chain.Path,
			ADRUUID:   chain.ADRUUID,
			Operation: OpUpdate,
			Applied:   true,
		}
		chain.Records = []Record{*record}
		record = &chain.Records[0]
	}
	record.PreContent = accepted
	record.PostContent = current
	record.Blocks = blocks
	record.Diff = diff
	record.Added = added
	record.Removed = removed
	record.Applied = true
	return nil
}

// pendingBlock finds an undecided block of the aggregate record.
func pendingBlock(chain *Chain, blockID string) (*Record, *Block, int, error) {
	record := chain.aggregateRecord()
	if record == nil {
		return nil, nil, -1, ErrNotFound
	}
	for i := range record.Blocks {
		if record.Blocks[i].ID == blockID {
			return record, &record.Blocks[i], i, nil
		}
	}
	return record, nil, -1, ErrNotFound
}

// acceptBlock applies one block's new text to the accepted baseline.
func acceptBlock(chain *Chain, block Block) (string, error) {
	accepted := chain.AcceptedContent
	if accepted == "" && block.OldText == "" {
		return block.NewText, nil
	}
	return ApplyBlock(accepted, block)
}

// reverseBlock is the block that undoes b in the current content.
func reverseBlock(current string, b Block) Block {
	before := contextBefore(current, b.NewStartLine, 2)
	after := contextAfter(current, b.NewStartLine+b.NewLineCount, 2)
	return Block{
		ID:           b.ID,
		Path:         b.Path,
		OldStartLine: b.NewStartLine,
		OldLineCount: b.NewLineCount,
		NewStartLine: b.OldStartLine,
		NewLineCount: b.OldLineCount,
		OldText:      b.NewText,
		NewText:      b.OldText,
		BeforeText:   before,
		AfterText:    after,
		State:        BlockPending,
	}
}

// deltaLineRanges returns the 1-based old-content line ranges touched by a
// manual save. An insertion has an empty old range but still occupies its
// anchor line for overlap purposes.
type lineRangeEdit struct {
	start int
	end   int
}

func deltaLineRanges(oldContent, newContent string) []lineRangeEdit {
	if oldContent == newContent {
		return nil
	}
	edits := myers.ComputeEdits(span.URIFromPath("manual"), oldContent, newContent)
	edits = gotextdiff.LineEdits(oldContent, edits)
	out := make([]lineRangeEdit, 0, len(edits))
	prevEndOffset := -1
	prevWasDeletion := false
	for _, edit := range edits {
		startOffset := edit.Span.Start().Offset()
		endOffset := edit.Span.End().Offset()
		oldText := oldContent[startOffset:endOffset]
		// A pure append at EOF (even when the file has no trailing newline and
		// the differ rewrites the last line) does not touch any pending block.
		if endOffset == len(oldContent) && strings.HasPrefix(edit.NewText, oldText) {
			continue
		}
		// A line replacement arrives as a deletion plus an insertion at the
		// deletion's end. The insertion carries the new text; it is not a
		// separate change to the following line.
		if oldText == "" && prevWasDeletion && startOffset == prevEndOffset {
			prevEndOffset = endOffset
			continue
		}
		start := edit.Span.Start().Line()
		end := start + countLines(oldText)
		if end <= start {
			end = start + 1
		}
		out = append(out, lineRangeEdit{start: start, end: end})
		prevEndOffset = endOffset
		prevWasDeletion = oldText != ""
	}
	return out
}

func blocksOverlap(block Block, edits []lineRangeEdit) bool {
	start := block.NewStartLine
	end := start + block.NewLineCount
	if end <= start {
		end = start + 1
	}
	for _, edit := range edits {
		if start < edit.end && edit.start < end {
			return true
		}
	}
	return false
}

func manualOverlap(blocks []Block, oldContent, newContent string) map[string]bool {
	edits := deltaLineRanges(oldContent, newContent)
	overlap := make(map[string]bool, len(blocks))
	for _, block := range blocks {
		if blocksOverlap(block, edits) {
			overlap[block.ID] = true
		}
	}
	return overlap
}

// mapOffsetThroughEdits maps a byte offset in the pre-manual-save content to
// the corresponding offset in the saved content. Offsets inside a changed range
// or at an insertion boundary are ambiguous and return false so the caller can
// accept the whole file instead of guessing.
func mapOffsetThroughEdits(edits []gotextdiff.TextEdit, oldLen, target int) (int, bool) {
	if target < 0 || target > oldLen {
		return 0, false
	}
	ordered := append([]gotextdiff.TextEdit(nil), edits...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return ordered[i].Span.Start().Offset() < ordered[j].Span.Start().Offset()
	})
	oldPos, newPos := 0, 0
	prevDeletionEnd := -1
	for _, edit := range ordered {
		start := edit.Span.Start().Offset()
		end := edit.Span.End().Offset()
		if start < oldPos || end < start || end > oldLen {
			return 0, false
		}
		if target >= oldPos && target < start {
			return newPos + (target - oldPos), true
		}
		newPos += start - oldPos
		oldPos = start
		if target == start {
			if end == start {
				if prevDeletionEnd == start {
					// The line differ encodes a replacement as a deletion
					// followed by an insertion at the deletion's end. A target
					// at that boundary belongs after the replacement text.
					return newPos + len(edit.NewText), true
				}
				if start == oldLen {
					// A pure append at EOF: an offset at the old EOF maps to
					// the boundary before the appended text. This keeps a
					// pending block that ends at EOF anchored before a manual
					// trailing addition instead of treating it as ambiguous.
					return newPos, true
				}
				// A pure insertion at the target offset: before or after the
				// inserted text are both plausible.
				return 0, false
			}
			return newPos, true
		}
		if target > start && target < end {
			return 0, false
		}
		newPos += len(edit.NewText)
		oldPos = end
		if end > start {
			prevDeletionEnd = end
		} else {
			prevDeletionEnd = -1
		}
	}
	if target >= oldPos && target <= oldLen {
		return newPos + (target - oldPos), true
	}
	return 0, false
}

// acceptManualSave folds a saved manual edit into the accepted baseline. Blocks
// touched by the edit are accepted whole; untouched blocks stay pending. Their
// positions are mapped through the manual edit's line diff instead of reusing
// the old line coordinates, and any ambiguity accepts the whole file rather
// than risking a mis-placed revert (notably a pending deletion reinsertion).
func (s *Store) acceptManualSave(chain *Chain, newContent string) error {
	record := chain.aggregateRecord()
	if record == nil || len(record.Blocks) == 0 {
		return nil
	}
	oldContent := record.PostContent
	if oldContent == newContent {
		return nil
	}
	overlap := manualOverlap(record.Blocks, oldContent, newContent)
	edits := myers.ComputeEdits(span.URIFromPath("manual"), oldContent, newContent)
	edits = gotextdiff.LineEdits(oldContent, edits)

	type mappedBlock struct {
		offset int
		block  Block
	}
	mapped := make([]mappedBlock, 0, len(record.Blocks))
	acceptWhole := false
	for _, block := range record.Blocks {
		if overlap[block.ID] {
			continue
		}
		oldOffset := lineStartOffset(oldContent, block.NewStartLine)
		if oldOffset < 0 || oldOffset > len(oldContent) ||
			!strings.HasPrefix(oldContent[oldOffset:], block.NewText) {
			acceptWhole = true
			break
		}
		newOffset, ok := mapOffsetThroughEdits(edits, len(oldContent), oldOffset)
		if !ok || newOffset < 0 || newOffset > len(newContent) ||
			!strings.HasPrefix(newContent[newOffset:], block.NewText) {
			acceptWhole = true
			break
		}
		// The prefix check above proves the whole block text is still intact
		// at the mapped start. Do not require the old block end offset to map
		// exactly past EOF/trailing edits: a manual append at EOF is encoded as
		// a replacement of the last line that retains the block text plus the
		// appended suffix, and replacing only the block bytes is still exact.
		mapped = append(mapped, mappedBlock{offset: newOffset, block: block})
	}
	accepted := newContent
	if !acceptWhole {
		sort.SliceStable(mapped, func(i, j int) bool { return mapped[i].offset < mapped[j].offset })
		delta := 0
		for _, item := range mapped {
			start := item.offset + delta
			block := item.block
			if start < 0 || start+len(block.NewText) > len(accepted) ||
				accepted[start:start+len(block.NewText)] != block.NewText {
				accepted = newContent
				acceptWhole = true
				break
			}
			accepted = accepted[:start] + block.OldText + accepted[start+len(block.NewText):]
			delta += len(block.OldText) - len(block.NewText)
		}
	}
	if acceptWhole {
		accepted = newContent
	}
	if err := chain.recomputeAggregate(accepted, newContent); err != nil {
		return err
	}
	chain.CurrentETag = ""
	chain.UpdatedAt = time.Now().UTC()
	if len(recordBlocks(chain)) == 0 {
		return s.DeleteChain(chain.ID)
	}
	return s.SaveChain(chain)
}

// recordBlocks is a small nil-safe accessor used after recompute.
func recordBlocks(chain *Chain) []Block {
	if record := chain.aggregateRecord(); record != nil {
		return record.Blocks
	}
	return nil
}

// ensureLayout folds an old chain before it is used.
func ensureLayout(chain *Chain) {
	if chain != nil && chain.LayoutVersion < ChangeSetLayoutVersion {
		migrateChain(chain)
	}
}
