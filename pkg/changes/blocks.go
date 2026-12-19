package changes

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/hexops/gotextdiff"
	"github.com/hexops/gotextdiff/myers"
	"github.com/hexops/gotextdiff/span"
)

// ConflictError reports a replay that no longer matches the file it was
// recorded against. RecordIDs names the blocks/records that could not be
// applied; no guessed merge is ever written.
type ConflictError struct {
	RecordIDs []string
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("change conflicts with later edits: %s", strings.Join(e.RecordIDs, ", "))
}

// ComputeBlocks derives the change blocks between oldContent and newContent.
// Edits are expanded to whole lines. IDs are stable for the same path, old
// range, and new text.
func ComputeBlocks(path, oldContent, newContent string) ([]Block, error) {
	if oldContent == newContent {
		return nil, nil
	}
	edits := myers.ComputeEdits(span.URIFromPath(path), oldContent, newContent)
	edits = gotextdiff.LineEdits(oldContent, edits)

	blocks := make([]Block, 0, len(edits))
	lastStartOffset := -1
	for _, edit := range edits {
		start := edit.Span.Start()
		end := edit.Span.End()
		if start.Offset() < 0 || end.Offset() > len(oldContent) || start.Offset() > end.Offset() {
			return nil, fmt.Errorf("invalid edit span for %s", path)
		}
		oldText := oldContent[start.Offset():end.Offset()]
		// A line-level replacement arrives as a delete and an insert at the
		// same offset. Merge them so a replay applies one exact replacement
		// instead of deleting text that a following insertion anchors on.
		if len(blocks) > 0 && start.Offset() == lastStartOffset {
			last := &blocks[len(blocks)-1]
			last.OldText += oldText
			last.NewText += edit.NewText
			continue
		}
		blocks = append(blocks, Block{
			Path:         path,
			OldStartLine: start.Line(),
			OldText:      oldText,
			NewText:      edit.NewText,
			State:        BlockPending,
		})
		lastStartOffset = start.Offset()
	}

	lineDelta := 0
	for i := range blocks {
		block := &blocks[i]
		block.OldLineCount = countLines(block.OldText)
		block.NewLineCount = countLines(block.NewText)
		block.NewStartLine = block.OldStartLine + lineDelta
		block.ID = blockID(block.Path, block.OldStartLine, block.OldLineCount, block.NewText)
		block.BeforeText = contextBefore(oldContent, block.OldStartLine, 2)
		block.AfterText = contextAfter(oldContent, block.OldStartLine+block.OldLineCount, 2)
		lineDelta += block.NewLineCount - block.OldLineCount
	}
	return mergeConnectedBlocks(blocks, oldContent, newContent), nil
}

// mergeConnectedBlocks folds blocks that touch in both the old and new file
// into one decision. A line-level word change arrives as a deletion and an
// insertion with no unchanged line between them; showing two keep/revert rows
// for one edit is noise. Blocks separated by at least one context line stay
// separate.
func mergeConnectedBlocks(blocks []Block, oldContent, newContent string) []Block {
	if len(blocks) < 2 {
		return blocks
	}
	out := make([]Block, 0, len(blocks))
	for _, block := range blocks {
		if len(out) == 0 || !blocksTouch(out[len(out)-1], block) {
			out = append(out, block)
			continue
		}
		current := &out[len(out)-1]
		oldStart := minInt(current.OldStartLine, block.OldStartLine)
		oldEnd := maxInt(current.OldStartLine+current.OldLineCount, block.OldStartLine+block.OldLineCount)
		newStart := minInt(current.NewStartLine, block.NewStartLine)
		newEnd := maxInt(current.NewStartLine+current.NewLineCount, block.NewStartLine+block.NewLineCount)
		current.OldStartLine = oldStart
		current.OldLineCount = oldEnd - oldStart
		current.NewStartLine = newStart
		current.NewLineCount = newEnd - newStart
		current.OldText = lineRange(oldContent, oldStart, oldEnd)
		current.NewText = lineRange(newContent, newStart, newEnd)
		current.ID = blockID(current.Path, current.OldStartLine, current.OldLineCount, current.NewText)
		current.BeforeText = contextBefore(oldContent, current.OldStartLine, 2)
		current.AfterText = contextAfter(oldContent, current.OldStartLine+current.OldLineCount, 2)
	}
	return out
}

func blocksTouch(a, b Block) bool {
	return a.OldStartLine+a.OldLineCount >= b.OldStartLine &&
		a.NewStartLine+a.NewLineCount >= b.NewStartLine
}

// lineRange returns the text from the 1-based startLine through the line
// before endLine (both clamped to the document).
func lineRange(content string, startLine, endLine int) string {
	start := lineStartOffset(content, startLine)
	end := lineStartOffset(content, endLine)
	if end < start {
		return ""
	}
	return content[start:end]
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func blockID(path string, oldStart, oldLines int, newText string) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d|%s", path, oldStart, oldLines, newText)))
	return hex.EncodeToString(sum[:8])
}

func countLines(text string) int {
	if text == "" {
		return 0
	}
	n := strings.Count(text, "\n")
	if !strings.HasSuffix(text, "\n") {
		n++
	}
	return n
}

func splitLines(content string) []string {
	if content == "" {
		return nil
	}
	out := make([]string, 0, strings.Count(content, "\n")+1)
	start := 0
	for i := 0; i < len(content); i++ {
		if content[i] == '\n' {
			out = append(out, content[start:i+1])
			start = i + 1
		}
	}
	if start < len(content) {
		out = append(out, content[start:])
	}
	return out
}

func contextBefore(content string, line, n int) string {
	lines := splitLines(content)
	if line <= 1 || len(lines) == 0 {
		return ""
	}
	end := line - 1
	if end > len(lines) {
		end = len(lines)
	}
	start := end - n
	if start < 0 {
		start = 0
	}
	return strings.Join(lines[start:end], "")
}

func contextAfter(content string, line, n int) string {
	lines := splitLines(content)
	if len(lines) == 0 {
		return ""
	}
	start := line - 1
	if start < 0 {
		start = 0
	}
	if start >= len(lines) {
		return ""
	}
	end := start + n
	if end > len(lines) {
		end = len(lines)
	}
	return strings.Join(lines[start:end], "")
}

// ApplyBlock applies one block to content. It matches the recorded old text
// plus its surrounding context and refuses when the match is missing or
// ambiguous.
func ApplyBlock(content string, b Block) (string, error) {
	if b.OldText == "" && b.NewText == "" {
		// A degenerate legacy block with no text is a no-op.
		return content, nil
	}
	positions := blockPositions(content, b)
	if len(positions) == 0 {
		return "", fmt.Errorf("block %s no longer matches", b.ID)
	}
	if len(positions) > 1 {
		return "", fmt.Errorf("block %s matches %d positions", b.ID, len(positions))
	}
	pos := positions[0]
	end := pos + len(b.OldText)
	return content[:pos] + b.NewText + content[end:], nil
}

func blockPositions(content string, b Block) []int {
	if b.OldText != "" {
		all := make([]int, 0, 1)
		for offset := 0; offset <= len(content); {
			idx := strings.Index(content[offset:], b.OldText)
			if idx < 0 {
				break
			}
			pos := offset + idx
			all = append(all, pos)
			offset = pos + 1
		}
		if len(all) <= 1 {
			return all
		}
		// The text alone is ambiguous; the recorded surrounding lines decide.
		filtered := make([]int, 0, len(all))
		for _, pos := range all {
			if contextMatches(content, pos, len(b.OldText), b.BeforeText, b.AfterText) {
				filtered = append(filtered, pos)
			}
		}
		if len(filtered) > 0 {
			return filtered
		}
		return all
	}
	// An insertion with no context at all has no text anchor. An empty file has
	// only one valid anchor; a non-empty file is only unambiguous when the
	// block's new-side coordinate points past the last line (an explicit EOF
	// insertion). Otherwise fail instead of guessing a line start or EOF.
	if b.BeforeText == "" && b.AfterText == "" {
		if content == "" {
			return []int{0}
		}
		if b.NewStartLine > countLines(content) {
			return []int{len(content)}
		}
		return nil
	}
	// An insertion has no old text; only line starts are valid anchors.
	var exact []int
	for _, pos := range lineStarts(content) {
		if contextMatches(content, pos, 0, b.BeforeText, b.AfterText) {
			exact = append(exact, pos)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	// A consecutive block in the same record may have changed the context line
	// just above an EOF insertion, so the recorded BeforeText no longer
	// matches. The insertion's new-side line coordinate beyond the last line is
	// still an explicit EOF marker; without that evidence an empty AfterText
	// stays a conflict instead of guessing the end of the file.
	if b.AfterText == "" && b.NewStartLine > countLines(content) {
		return []int{len(content)}
	}
	// A neighbouring block in the same record may have changed the text one
	// side of the insertion. Either side alone still names the position
	// unambiguously; both sides disagreeing stays a conflict.
	after := positionsMatchingAfter(content, b.AfterText)
	before := positionsMatchingBefore(content, b.BeforeText)
	if len(after) == 1 {
		return after
	}
	if len(before) == 1 {
		return before
	}
	return dedupePositions(append(after, before...))
}

func positionsMatchingAfter(content, after string) []int {
	if after == "" {
		return nil
	}
	var out []int
	for _, pos := range lineStarts(content) {
		if strings.HasPrefix(content[pos:], after) {
			out = append(out, pos)
		}
	}
	return out
}

func positionsMatchingBefore(content, before string) []int {
	if before == "" {
		return nil
	}
	var out []int
	for _, pos := range lineStarts(content) {
		if strings.HasSuffix(content[:pos], before) {
			out = append(out, pos)
		}
	}
	return out
}

func dedupePositions(values []int) []int {
	seen := make(map[int]bool, len(values))
	out := make([]int, 0, len(values))
	for _, value := range values {
		if seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func contextMatches(content string, pos, length int, before, after string) bool {
	if before != "" && !strings.HasSuffix(content[:pos], before) {
		return false
	}
	if after != "" && !strings.HasPrefix(content[pos+length:], after) {
		return false
	}
	return true
}

func lineStarts(content string) []int {
	starts := []int{0}
	for i := 0; i < len(content); i++ {
		if content[i] == '\n' && i+1 <= len(content) {
			starts = append(starts, i+1)
		}
	}
	return starts
}

func lineStartOffset(content string, line int) int {
	if line <= 1 {
		return 0
	}
	current := 1
	for i := 0; i < len(content); i++ {
		if content[i] == '\n' {
			current++
			if current == line {
				return i + 1
			}
		}
	}
	return len(content)
}

// Replay recomputes a chain's content from its base plus every non-reverted
// block. skip maps a record ID to the block IDs to omit (an empty slice skips
// the whole record).
func Replay(chain *Chain, skip map[string][]string) (string, error) {
	skipRecords := map[string]bool{}
	skipBlocks := map[string]bool{}
	for record, blocks := range skip {
		if len(blocks) == 0 {
			skipRecords[record] = true
			continue
		}
		for _, block := range blocks {
			skipBlocks[record+"\x00"+block] = true
		}
	}

	content := chain.BaseContent
	failed := make([]string, 0, 1)
	stopped := false
	for i := range chain.Records {
		record := &chain.Records[i]
		if skipRecords[record.ID] {
			continue
		}
		for j := range record.Blocks {
			block := &record.Blocks[j]
			if block.State == BlockReverted || skipBlocks[record.ID+"\x00"+block.ID] {
				continue
			}
			next, err := ApplyBlock(content, *block)
			if err != nil {
				failed = append(failed, record.ID)
				stopped = true
				break
			}
			content = next
		}
		if stopped {
			for k := i + 1; k < len(chain.Records); k++ {
				if !skipRecords[chain.Records[k].ID] {
					failed = append(failed, chain.Records[k].ID)
				}
			}
			break
		}
	}
	if len(failed) > 0 {
		return "", &ConflictError{RecordIDs: dedupe(failed)}
	}
	return content, nil
}

func dedupe(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}

// BuildDiff renders the unified diff of old → new and its line stats.
func BuildDiff(oldLabel, newLabel, oldContent, newContent string) (string, int, int) {
	edits := myers.ComputeEdits(span.URIFromPath(newLabel), oldContent, newContent)
	unified := gotextdiff.ToUnified(oldLabel, newLabel, oldContent, edits)
	added, removed := diffStats(unified)
	if added == 0 && removed == 0 {
		return "", 0, 0
	}
	var sb strings.Builder
	if _, err := fmt.Fprintf(&sb, "%v", unified); err != nil {
		return "", 0, 0
	}
	return sb.String(), added, removed
}

func diffStats(u gotextdiff.Unified) (added, removed int) {
	for _, hunk := range u.Hunks {
		for _, line := range hunk.Lines {
			switch line.Kind {
			case gotextdiff.Insert:
				added++
			case gotextdiff.Delete:
				removed++
			}
		}
	}
	return added, removed
}

// ReverseDiff returns the diff from the current replay to the content that
// would result from reverting one whole record.
func ReverseDiff(chain *Chain, recordID string) (string, error) {
	current, err := Replay(chain, nil)
	if err != nil {
		return "", err
	}
	target, err := Replay(chain, map[string][]string{recordID: nil})
	if err != nil {
		return "", err
	}
	diff, _, _ := BuildDiff(chain.Path, chain.Path, current, target)
	return diff, nil
}

// ReverseBlockDiff returns the diff for reverting one block.
func ReverseBlockDiff(chain *Chain, recordID, blockID string) (string, error) {
	current, err := Replay(chain, nil)
	if err != nil {
		return "", err
	}
	target, err := Replay(chain, map[string][]string{recordID: {blockID}})
	if err != nil {
		return "", err
	}
	diff, _, _ := BuildDiff(chain.Path, chain.Path, current, target)
	return diff, nil
}
