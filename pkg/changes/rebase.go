package changes

import (
	"fmt"
	"strings"

	"github.com/hexops/gotextdiff"
	"github.com/hexops/gotextdiff/myers"
	"github.com/hexops/gotextdiff/span"
)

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

// applyDeltaToBase applies the old→new delta to base. Each edit keeps its
// surrounding context, so an edit inside an agent block cannot be placed and
// the caller turns the chain stale.
func applyDeltaToBase(base, oldContent, newContent string) (string, error) {
	if oldContent == newContent {
		return base, nil
	}
	edits := myers.ComputeEdits(span.URIFromPath("rebase"), oldContent, newContent)
	edits = gotextdiff.LineEdits(oldContent, edits)
	result := base
	for _, edit := range edits {
		start := edit.Span.Start()
		end := edit.Span.End()
		if start.Offset() < 0 || end.Offset() > len(oldContent) || start.Offset() > end.Offset() {
			return "", fmt.Errorf("invalid rebase span")
		}
		oldText := oldContent[start.Offset():end.Offset()]
		oldLines := countLines(oldText)
		// Anchor with the widest context first and shrink only when an agent
		// block changed a neighbouring line. A delta that touches the agent's
		// own text cannot match the base at any width and stays a conflict.
		applied := false
		var lastErr error
		for width := 2; width >= 0; width-- {
			next, err := ApplyBlock(result, Block{
				ID:           "rebase",
				Path:         "rebase",
				OldStartLine: start.Line(),
				OldLineCount: oldLines,
				OldText:      oldText,
				NewText:      edit.NewText,
				BeforeText:   contextBefore(oldContent, start.Line(), width),
				AfterText:    contextAfter(oldContent, start.Line()+oldLines, width),
				State:        BlockPending,
			})
			if err == nil {
				result = next
				applied = true
				break
			}
			lastErr = err
		}
		if !applied {
			// A pure insertion at a file boundary is outside every agent block.
			// Its surrounding context may name agent-changed lines, and at zero
			// context width it is ambiguous; anchor it at the boundary instead.
			// A hunk that ends at EOF may also include the last line unchanged
			// plus appended text; keep only the appended suffix.
			switch {
			case end.Offset() >= len(oldContent) && strings.HasPrefix(edit.NewText, oldText):
				result += edit.NewText[len(oldText):]
				applied = true
			case start.Offset() == 0 && strings.HasSuffix(edit.NewText, oldText):
				result = edit.NewText[:len(edit.NewText)-len(oldText)] + result
				applied = true
			}
		}
		if !applied {
			return "", lastErr
		}
	}
	return result, nil
}
