package agent

import (
	"fmt"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/ai/provider"
)

// Context compaction bounds. Compaction only starts after the soft limit; below
// it every tool result stays intact.
const (
	// DefaultHardChars is the fallback prompt budget when the model's window is
	// unknown.
	DefaultHardChars = 300_000
	// DefaultSoftChars starts compaction for an unknown model window.
	DefaultSoftChars = 200_000
	// CharsPerToken is a conservative character/token estimate for budgeting.
	CharsPerToken = 3.5
	// OutputReserveTokens is withheld from the model window for the answer.
	OutputReserveTokens = 16_384
	// SafetyFraction keeps a margin below the model's window.
	SafetyFraction = 0.10
	// SoftFraction starts compaction before the hard limit.
	SoftFraction = 0.65
	// RecentToolResults keeps a small recent window full for continuity.
	RecentToolResults = 3
	// ElisionThreshold keeps small results intact even when they are old.
	ElisionThreshold = 1_000
	// elisionPrefix marks a stubbed tool result so repeated compaction leaves
	// it untouched instead of rewriting the prompt every round.
	elisionPrefix = "[tool history: "
	// Fixed-section caps for the chat builder. They are generous enough for the
	// current corpus and keep a runaway custom prompt or catalog visible.
	MaxPolicyChars  = 16_000
	MaxCatalogChars = 24_000
	MaxFocusChars   = 8_000
)

// ContextBudget is the model-aware prompt budget for one run.
type ContextBudget struct {
	ModelTokens   int
	ToolDefsChars int
	HardChars     int
	SoftChars     int
}

// NewContextBudget derives character limits from the model window. Tool
// definitions are reserved first because they are part of every request.
func NewContextBudget(modelTokens, toolDefsChars int) ContextBudget {
	if modelTokens <= 0 {
		return ContextBudget{
			ModelTokens:   modelTokens,
			ToolDefsChars: toolDefsChars,
			HardChars:     DefaultHardChars,
			SoftChars:     DefaultSoftChars,
		}
	}
	outputReserve := OutputReserveTokens
	if quarter := modelTokens / 4; quarter < outputReserve {
		outputReserve = quarter
	}
	safety := int(float64(modelTokens) * SafetyFraction)
	usableTokens := modelTokens - outputReserve - safety
	if usableTokens < 1 {
		usableTokens = 1
	}
	usableChars := int(float64(usableTokens) * CharsPerToken)
	hard := usableChars - toolDefsChars
	if hard < 1 {
		hard = 1
	}
	soft := int(float64(hard) * SoftFraction)
	if soft < 1 {
		soft = 1
	}
	return ContextBudget{
		ModelTokens:   modelTokens,
		ToolDefsChars: toolDefsChars,
		HardChars:     hard,
		SoftChars:     soft,
	}
}

// ToolResultMeta describes one tool result for history elision. The loop owns
// it; compaction uses the target and summary to build a useful stub.
type ToolResultMeta struct {
	Name      string
	Summary   string
	Reference string
	Title     string
	Kind      string
	// Keep exempts a result from elision. Errors and write confirmations are
	// small and must remain: the model needs them to decide the next step.
	Keep bool
}

// compactContext elides tool results after the soft context limit. It never
// drops tool-call/result pairing; only the content of old tool messages is
// replaced with a short stub. The cleanup order is:
//  1. older states of the same ADR,
//  2. older read ADRs outside the focus set,
//  3. older read ADRs inside the focus set, except the active target,
//  4. other large tool results.
func compactContext(messages []provider.Message, meta map[string]ToolResultMeta, budget ContextBudget, focus []string) ([]provider.Message, error) {
	budget = budget.withDefaults()
	if contextChars(messages) <= budget.SoftChars {
		return messages, nil
	}

	toolIndexes := make([]int, 0, len(messages))
	for i := range messages {
		if messages[i].Role == provider.RoleTool && !isElided(messages[i].Content) {
			toolIndexes = append(toolIndexes, i)
		}
	}
	// Recent window: keep the last few large results full.
	recentStart := len(toolIndexes) - RecentToolResults
	if recentStart < 0 {
		recentStart = 0
	}
	recent := make(map[int]bool, RecentToolResults)
	for _, index := range toolIndexes[recentStart:] {
		recent[index] = true
	}

	// Latest read per reference: older states of the same ADR are the first
	// candidates for elision.
	latestRead := make(map[string]int)
	for _, index := range toolIndexes {
		info := meta[messages[index].ToolCallID]
		if info.Kind == "read" && info.Reference != "" {
			latestRead[canonicalFocusKey(info.Reference)] = index
		}
	}
	focusSet := make(map[string]bool, len(focus))
	for _, ref := range focus {
		if key := canonicalFocusKey(ref); key != "" {
			focusSet[key] = true
		}
	}

	elide := func(index int) {
		info := meta[messages[index].ToolCallID]
		messages[index].Content = elisionStub(info, len(messages[index].Content))
	}

	// Pass 1: older states of the same ADR.
	for _, index := range toolIndexes {
		if recent[index] {
			continue
		}
		info := meta[messages[index].ToolCallID]
		if info.Keep || info.Kind != "read" || info.Reference == "" || len(messages[index].Content) <= ElisionThreshold {
			continue
		}
		if latestRead[canonicalFocusKey(info.Reference)] != index {
			elide(index)
		}
	}
	if contextChars(messages) <= budget.HardChars {
		return messages, nil
	}

	// Pass 2: older read ADRs outside the focus set.
	for _, index := range toolIndexes {
		if recent[index] || isElided(messages[index].Content) {
			continue
		}
		info := meta[messages[index].ToolCallID]
		if info.Keep || info.Kind != "read" || focusSet[canonicalFocusKey(info.Reference)] {
			continue
		}
		elide(index)
		if contextChars(messages) <= budget.HardChars {
			return messages, nil
		}
	}

	// Pass 3: older read ADRs inside the focus set, never the newest read.
	newestRead := -1
	for _, index := range toolIndexes {
		info := meta[messages[index].ToolCallID]
		if info.Kind == "read" && !isElided(messages[index].Content) {
			newestRead = index
		}
	}
	for _, index := range toolIndexes {
		if index == newestRead || recent[index] || isElided(messages[index].Content) {
			continue
		}
		info := meta[messages[index].ToolCallID]
		if info.Keep || info.Kind != "read" {
			continue
		}
		elide(index)
		if contextChars(messages) <= budget.HardChars {
			return messages, nil
		}
	}

	// Pass 4: other large results, oldest first.
	for _, index := range toolIndexes {
		if recent[index] || isElided(messages[index].Content) {
			continue
		}
		info := meta[messages[index].ToolCallID]
		if info.Keep || len(messages[index].Content) <= ElisionThreshold {
			continue
		}
		elide(index)
		if contextChars(messages) <= budget.HardChars {
			return messages, nil
		}
	}

	// Emergency: the recent window alone may still be too large.
	for _, index := range toolIndexes {
		if isElided(messages[index].Content) {
			continue
		}
		info := meta[messages[index].ToolCallID]
		if info.Keep {
			continue
		}
		elide(index)
		if contextChars(messages) <= budget.HardChars {
			return messages, nil
		}
	}

	if total := contextChars(messages); total > budget.HardChars {
		return messages, fmt.Errorf(
			"working context is full (%d characters after compaction; model window %d tokens); applied changes are kept; send a follow-up message to continue with a fresh working context",
			total, budget.ModelTokens,
		)
	}
	return messages, nil
}

func (b ContextBudget) withDefaults() ContextBudget {
	if b.HardChars <= 0 {
		b.HardChars = DefaultHardChars
	}
	if b.SoftChars <= 0 || b.SoftChars > b.HardChars {
		b.SoftChars = int(float64(b.HardChars) * SoftFraction)
		if b.SoftChars <= 0 {
			b.SoftChars = b.HardChars
		}
	}
	return b
}

// insertPinnedMessage reserves one user-role data message for the refreshed
// pinned context. It sits directly after the initial system prompt when one
// exists and is used only when the caller did not reserve an index itself.
// Pinned corpus metadata is untrusted content, never system instructions.
func insertPinnedMessage(messages []provider.Message) ([]provider.Message, int) {
	index := 0
	if len(messages) > 0 && messages[0].Role == provider.RoleSystem {
		index = 1
	}
	messages = append(messages, provider.Message{})
	copy(messages[index+1:], messages[index:])
	messages[index] = provider.Message{Role: provider.RoleUser}
	return messages, index
}

func contextChars(messages []provider.Message) int {
	total := 0
	for i := range messages {
		total += len(messages[i].Content)
		for _, call := range messages[i].ToolCalls {
			total += len(call.Arguments)
		}
	}
	return total
}

func isElided(content string) bool {
	return strings.HasPrefix(content, elisionPrefix)
}

// canonicalFocusKey normalizes a reference for focus comparisons. It is
// deliberately permissive: UUIDs, adr:// references, and filenames all reduce
// to their embedded UUID when one is present.
func canonicalFocusKey(ref string) string {
	ref = strings.TrimSpace(strings.ToLower(ref))
	if ref == "" {
		return ""
	}
	if i := strings.Index(ref, "adr://"); i >= 0 {
		ref = ref[i+len("adr://"):]
	}
	if i := strings.IndexByte(ref, '/'); i >= 0 {
		ref = ref[:i]
	}
	if _, tail, ok := strings.CutLast(ref, "_"); ok {
		tail = strings.TrimSuffix(tail, ".md")
		if looksLikeUUID(tail) {
			return tail
		}
	}
	return strings.TrimSuffix(ref, ".md")
}

func looksLikeUUID(value string) bool {
	if len(value) < 8 {
		return false
	}
	dashes := 0
	for _, r := range value {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'f':
		case r == '-':
			dashes++
		default:
			return false
		}
	}
	return dashes >= 2 || len(value) >= 32
}

// elisionStub replaces a consumed tool payload with a compact marker. The
// summary tells the model what it read; the hint tells it how to get the text
// back instead of guessing.
func elisionStub(meta ToolResultMeta, size int) string {
	name := strings.TrimPrefix(meta.Name, "decision-forge.")
	if name == "" {
		name = "tool"
	}
	summary := strings.Join(strings.Fields(meta.Summary), " ")
	if meta.Title != "" && !strings.Contains(summary, meta.Title) {
		summary = strings.TrimSpace(summary + " " + meta.Title)
	}
	if summary == "" {
		return fmt.Sprintf("%s%s — content elided (%d chars). Call %s again if needed.]", elisionPrefix, name, size, name)
	}
	return fmt.Sprintf("%s%s — %s; content elided (%d chars). Call %s again if needed.]", elisionPrefix, name, summary, size, name)
}

// NormalizeFocusReferences returns a stable, de-duplicated focus list. The chat
// service supplies the open ADR and recent run-note references.
func NormalizeFocusReferences(refs []string) []string {
	seen := make(map[string]bool, len(refs))
	out := make([]string, 0, len(refs))
	for _, ref := range refs {
		key := canonicalFocusKey(ref)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, ref)
	}
	return out
}
