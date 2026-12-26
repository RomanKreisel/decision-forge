// Package agent implements the minimal agent loop from the agent-loop ADR: it
// assembles messages and tool definitions, streams model responses, executes
// tool calls through a registry, and enforces the run limits. The loop knows
// nothing about HTTP, SSE framing, or persistence.
//
// The loop deliberately has no tool-call ceiling: corpus research may read many
// ADRs and project files in one run, so the only hard guards are the caller's
// context deadline (wall clock), the per-run cost cap, cancellation, and
// provider errors.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/romankreisel/decision-forge/pkg/ai/provider"
)

// Loop budgets from the agent-loop ADR.
const (
	// MaxRetries bounds retries for transport failures and rate limits.
	MaxRetries = 2
	// BaseBackoff is the initial retry delay; retries add jittered multiples.
	BaseBackoff = 500 * time.Millisecond
)

// Error codes surfaced as run.error payloads. They match the SSE ADR's
// normalized error vocabulary.
const (
	ErrCodeBudgetExceeded = "budget_exceeded"
	ErrCodeTimeout        = "timeout"
	ErrCodeCancelled      = "cancelled"
	ErrCodeProviderError  = "provider_error"
	ErrCodeInvalidRequest = "invalid_request"
	ErrCodeContextBudget  = "context_budget"
	// ErrCodeKeyRejected marks provider authentication failures (HTTP 401/403):
	// the stored API key is present but rejected, so re-entering the key in the
	// settings is the user-facing remedy.
	ErrCodeKeyRejected = "key_rejected"
)

// Limits bounds one agent run.
type Limits struct {
	// CostCapUSD aborts the run when accumulated cost exceeds the cap. Zero
	// disables the cap (used when prices are unknown).
	CostCapUSD float64
}

// ToolTarget identifies the ADR a tool read or changed. The loop uses it for
// the write guard and the chat service uses it to build run notes.
type ToolTarget struct {
	Reference string `json:"reference,omitempty"`
	Title     string `json:"title,omitempty"`
	Kind      string `json:"kind,omitempty"` // read, update, delete, supersede
}

// ToolResult is the normalized outcome of one tool execution.
type ToolResult struct {
	// Content is what the model receives (the "content is data" form).
	Content string
	// Summary is what the UI shows in the tool chip.
	Summary string
	// Detail is optional expanded human-readable detail for the UI and the
	// persisted transcript (for example an interview question and answer).
	Detail string
	// Results is the optional structured result list for the UI (searches).
	Results []ResultItem
	// Target identifies the ADR this result read or changed, when applicable.
	Target *ToolTarget
}

// ResultItem is one structured search result shown as a clickable list.
type ResultItem struct {
	Reference string `json:"reference"`
	Title     string `json:"title"`
	Snippet   string `json:"snippet,omitempty"`
	Score     string `json:"score,omitempty"`
}

// Tool is one callable tool in the registry.
type Tool interface {
	Name() string
	Description() string
	Parameters() json.RawMessage
	Run(ctx context.Context, arguments string) (ToolResult, error)
}

// Registry provides tool definitions and execution. It is the extension point
// of the loop (OCP): the loop never enumerates concrete tools.
type Registry interface {
	Definitions() []provider.ToolDefinition
	Get(name string) (Tool, bool)
}

// UsageCollector accumulates token usage and estimated cost for one run.
// Tool-triggered provider calls (for example bounded ADR summary generation)
// may report usage concurrently, so all access is synchronized.
type UsageCollector struct {
	mu       sync.Mutex
	Usage    provider.Usage
	cost     float64
	cap      float64
	unpriced bool
}

// NewUsageCollector starts accounting with the given per-run cost cap.
func NewUsageCollector(capUSD float64) *UsageCollector {
	return &UsageCollector{cap: capUSD}
}

// Add merges provider usage and returns the accumulated estimated cost.
// Unknown-cost runs (cap disabled) never trip the cap; with a cap enabled an
// unpriced addition fails closed instead of silently accruing zero cost.
func (u *UsageCollector) Add(usage provider.Usage, priceIn, priceOut float64, priced bool) float64 {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.Usage.PromptTokens += usage.PromptTokens
	u.Usage.CompletionTokens += usage.CompletionTokens
	u.Usage.TotalTokens += usage.TotalTokens
	if priced {
		u.cost += float64(usage.PromptTokens)*priceIn + float64(usage.CompletionTokens)*priceOut
	} else if u.cap > 0 {
		u.unpriced = true
	}
	return u.cost
}

// Exceeded reports whether the accumulated cost passed the cap, or whether a
// capped run added usage whose price was unknown.
func (u *UsageCollector) Exceeded() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.cap > 0 && (u.unpriced || u.cost > u.cap)
}

// Unpriced reports whether usage was added without known pricing under a cap.
func (u *UsageCollector) Unpriced() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.unpriced
}

// Cost reports the accumulated estimated cost.
func (u *UsageCollector) Cost() float64 {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.cost
}

// Snapshot returns a consistent copy of the accumulated usage and cost.
func (u *UsageCollector) Snapshot() (provider.Usage, float64) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.Usage, u.cost
}

// UsageRecorder charges usage produced by a nested provider call (for example
// a tool-triggered summary request) to the active run.
type UsageRecorder func(model string, usage provider.Usage)

type usageRecorderKey struct{}

// WithUsageRecorder attaches a run-scoped usage sink to ctx. It is used by the
// loop so nested tool provider calls are counted toward the run collector and
// cost cap.
func WithUsageRecorder(ctx context.Context, recorder UsageRecorder) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if recorder == nil {
		return ctx
	}
	return context.WithValue(ctx, usageRecorderKey{}, recorder)
}

// RecordUsage reports nested provider usage to the active run recorder, when
// one is attached. Contexts outside a run ignore the call.
func RecordUsage(ctx context.Context, model string, usage provider.Usage) {
	if ctx == nil {
		return
	}
	if usage.PromptTokens == 0 && usage.CompletionTokens == 0 && usage.TotalTokens == 0 {
		return
	}
	recorder, _ := ctx.Value(usageRecorderKey{}).(UsageRecorder)
	if recorder != nil {
		recorder(model, usage)
	}
}

// Observer receives the run events defined by the SSE ADR. Implementations
// map them to transport payloads.
type Observer interface {
	RunStarted(model string)
	MessageDelta(text string)
	ToolStarted(name string, argsSummary string)
	ToolFinished(name string, ok bool, summary, detail string, results []ResultItem, target *ToolTarget)
	ContextUsage(usedTokens, limitTokens int, estimated bool)
	RunFinished(usage provider.Usage, costUSD float64)
	RunError(code string, message string)
}

// RunOptions configures one run.
type RunOptions struct {
	Model    string
	Messages []provider.Message
	Limits   Limits
	// SessionID is an optional request-scoped conversation session passed to
	// providers that route or cache by conversation.
	SessionID string
	// PinnedContext, when set, is refreshed before every model round and kept
	// in one pinned data message outside normal context compaction. PinnedIndex is
	// the reserved message index; when negative the loop inserts one after the
	// initial system prompt.
	PinnedContext func(ctx context.Context) (string, error)
	PinnedIndex   int
	// FocusReferences name the ADRs the current task is working on. They keep
	// their latest read state longer during cleanup.
	FocusReferences []string
	// ContextWindowTokens is the model's context window. Zero falls back to the
	// conservative default character budget.
	ContextWindowTokens int
	// InitialUsage is provider usage incurred before the loop (compaction),
	// charged to the same run accounting and cost cap.
	InitialUsage provider.Usage
}

// Loop runs the agent iteration against a provider and tool registry.
type Loop struct {
	provider provider.Provider
	registry Registry
	pricer   provider.Pricer
	// now delays retries deterministically in tests when non-nil.
	sleep func(ctx context.Context, d time.Duration) error
}

// New creates a loop. pricer may be nil; when the provider itself implements
// provider.Pricer it is used as the pricer. A configured cost cap fails closed
// when no price can be resolved.
func New(p provider.Provider, registry Registry, pricer provider.Pricer) *Loop {
	if pricer == nil {
		if priced, ok := p.(provider.Pricer); ok {
			pricer = priced
		}
	}
	return &Loop{provider: p, registry: registry, pricer: pricer, sleep: defaultSleep}
}

func defaultSleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// writeFailureNudgeEvery is the number of identical write failures that
// triggers a system reminder. Without it a model can retry a no-op write for an
// entire run (observed: dozens of update_adr calls with an unchanged body).
const writeFailureNudgeEvery = 3

// writeFailureStreak tracks consecutive failures of the same write call.
// A different error or a successful write resets it.
type writeFailureStreak struct {
	key     string
	tool    string
	message string
	count   int
}

func (s *writeFailureStreak) failed(name, message string) (string, int, bool) {
	key := name + "\x00" + message
	if key != s.key {
		s.key = key
		s.tool = name
		s.message = message
		s.count = 1
	} else {
		s.count++
	}
	if s.count >= writeFailureNudgeEvery && s.count%writeFailureNudgeEvery == 0 {
		return s.tool, s.count, true
	}
	return s.tool, s.count, false
}

func (s *writeFailureStreak) succeeded() {
	s.key = ""
	s.tool = ""
	s.message = ""
	s.count = 0
}

func writeFailureNudge(name string, count int, message string) string {
	return fmt.Sprintf(
		"The same write call (%s) has failed %d times with the same error: %s. Do not retry it unchanged. Change the arguments — for a body merge, send the complete body — or stop and report the blocker.",
		name, count, truncateSummary(message, 300),
	)
}

// toolDefinitionChars measures the tool schemas sent on every request. They are
// part of the prompt but are not in Messages.
func toolDefinitionChars(defs []provider.ToolDefinition) int {
	total := 0
	for _, def := range defs {
		encoded, err := json.Marshal(def)
		if err != nil {
			continue
		}
		total += len(encoded)
	}
	return total
}

// estimatePromptTokens is the fallback when the provider omits usage.
func estimatePromptTokens(messages []provider.Message, toolDefsChars int) int {
	chars := contextChars(messages) + toolDefsChars
	if chars <= 0 {
		return 0
	}
	return (chars*10 + int(CharsPerToken*10) - 1) / int(CharsPerToken*10)
}

// timeBudgetNudge returns a one-shot warning at 70% and 85% of the run's wall
// clock. The booleans are updated so the warning is not repeated every round.
func timeBudgetNudge(now, start, deadline time.Time, warned70, warned85 *bool) string {
	total := deadline.Sub(start)
	if total <= 0 {
		return ""
	}
	elapsed := now.Sub(start)
	if elapsed < 0 {
		elapsed = 0
	}
	fraction := float64(elapsed) / float64(total)
	if fraction >= 0.85 && !*warned85 {
		*warned85 = true
		*warned70 = true
		return "About 15% of the run time remains. Stop reading; apply the pending change or report what remains."
	}
	if fraction >= 0.70 && !*warned70 {
		*warned70 = true
		return "About 30% of the run time remains. Finish the current chain; do not start another broad read."
	}
	return ""
}

// writeGuard tracks the latest read and write per ADR for one run.
type writeGuard struct {
	step        int
	latestRead  map[string]readRecord
	latestWrite map[string]int
}

type readRecord struct {
	step      int
	toolCall  string
	title     string
	reference string
}

func newWriteGuard() *writeGuard {
	return &writeGuard{latestRead: map[string]readRecord{}, latestWrite: map[string]int{}}
}

func (g *writeGuard) recordRead(target *ToolTarget, toolCallID string) {
	if target == nil || (target.Kind != "read" && target.Kind != "create") {
		return
	}
	key := canonicalFocusKey(target.Reference)
	if key == "" {
		return
	}
	g.step++
	g.latestRead[key] = readRecord{step: g.step, toolCall: toolCallID, title: target.Title, reference: target.Reference}
}

func (g *writeGuard) recordWrite(target *ToolTarget) {
	if target == nil || target.Kind == "read" || target.Kind == "create" {
		return
	}
	key := canonicalFocusKey(target.Reference)
	if key == "" {
		return
	}
	g.step++
	g.latestWrite[key] = g.step
}

// guardWrite reports whether a body update or supersede has a fresh full read.
// The write reference may be a UUID prefix, an adr:// reference, or a filename.
func (g *writeGuard) guardWrite(messages []provider.Message, reference string) (bool, string) {
	key := canonicalFocusKey(reference)
	if key == "" {
		return false, "the write target is missing"
	}
	record, ok := g.lookupRead(key)
	if !ok {
		return false, "re-read the ADR before writing; its content is not in the working context. Nothing was written."
	}
	if record.step <= g.latestWrite[key] {
		return false, fmt.Sprintf("re-read %q before writing; the ADR changed since it was last read. Nothing was written.", record.title)
	}
	for i := range messages {
		if messages[i].ToolCallID == record.toolCall {
			if isElided(messages[i].Content) {
				return false, fmt.Sprintf("re-read %q before writing; its content is no longer in the working context. Nothing was written.", record.title)
			}
			return true, ""
		}
	}
	return false, fmt.Sprintf("re-read %q before writing; its content is no longer in the working context. Nothing was written.", record.title)
}

func (g *writeGuard) lookupRead(key string) (readRecord, bool) {
	if record, ok := g.latestRead[key]; ok {
		return record, true
	}
	var match readRecord
	found := false
	for stored, record := range g.latestRead {
		if len(key) >= 8 && strings.HasPrefix(stored, key) {
			if found {
				return readRecord{}, false
			}
			match = record
			found = true
		}
	}
	return match, found
}

// writeNeedsRead reports whether a write tool call edits document content and
// therefore needs a fresh read.
func writeNeedsRead(name, arguments string) (string, bool) {
	switch {
	case strings.HasSuffix(name, "supersede_adr"):
		var args struct {
			Reference string `json:"reference"`
		}
		if json.Unmarshal([]byte(arguments), &args) != nil {
			return "", false
		}
		return args.Reference, true
	case strings.HasSuffix(name, "update_adr"):
		var args struct {
			Reference string  `json:"reference"`
			Body      *string `json:"body"`
		}
		if json.Unmarshal([]byte(arguments), &args) != nil {
			return "", false
		}
		// Any present body — including an empty or whitespace-only one — is a
		// document edit and must not bypass the fresh-read guard. The tool also
		// rejects whitespace-only bodies so they cannot wipe the body.
		if args.Body == nil {
			return "", false
		}
		return args.Reference, true
	default:
		return "", false
	}
}

// Run executes the loop until a terminal state. It always terminates the
// observer exactly once with RunFinished or RunError.
func (l *Loop) Run(ctx context.Context, opts RunOptions, obs Observer) error {
	obs.RunStarted(opts.Model)
	limits := opts.Limits
	accounting := NewUsageCollector(limits.CostCapUSD)
	runCtx := WithUsageRecorder(ctx, func(model string, usage provider.Usage) {
		priceIn, priceOut, priced := l.resolvePrice(ctx, model)
		accounting.Add(usage, priceIn, priceOut, priced)
	})
	if err := ctx.Err(); err != nil {
		return l.fail(obs, errCodeForContext(ctx), "run cancelled or timed out")
	}
	priceIn, priceOut, priced := l.resolvePrice(ctx, opts.Model)
	if limits.CostCapUSD > 0 && !priced {
		if err := ctx.Err(); err != nil {
			return l.fail(obs, errCodeForContext(ctx), "run cancelled or timed out")
		}
		return l.fail(obs, ErrCodeBudgetExceeded, fmt.Sprintf(
			"cannot enforce the cost cap of %.2f USD: pricing for model %q is unavailable; choose a priced model or disable the cap with ai_cost_cap_usd: 0",
			limits.CostCapUSD, opts.Model,
		))
	}
	if !opts.InitialUsage.Empty() {
		accounting.Add(opts.InitialUsage, priceIn, priceOut, priced)
		if accounting.Exceeded() {
			return l.fail(obs, ErrCodeBudgetExceeded, fmt.Sprintf("run exceeded the cost cap of %.2f USD", limits.CostCapUSD))
		}
	}

	messages := append([]provider.Message(nil), opts.Messages...)
	toolMeta := make(map[string]ToolResultMeta)
	writeFailures := &writeFailureStreak{}
	guard := newWriteGuard()
	toolDefsChars := toolDefinitionChars(l.registry.Definitions())
	budget := NewContextBudget(opts.ContextWindowTokens, toolDefsChars)
	reportContext := func() {
		obs.ContextUsage(estimatePromptTokens(messages, toolDefsChars), opts.ContextWindowTokens, true)
	}
	pinnedIndex := opts.PinnedIndex
	if opts.PinnedContext == nil {
		pinnedIndex = -1
	} else if pinnedIndex <= 0 {
		messages, pinnedIndex = insertPinnedMessage(messages)
	}
	runStart := time.Now()
	deadline, hasDeadline := ctx.Deadline()
	warned70, warned85 := false, false
	obs.ContextUsage(estimatePromptTokens(messages, toolDefsChars), opts.ContextWindowTokens, true)
	nudge := newReadNudge()
	reminderIndex := -1
	for {
		if err := ctx.Err(); err != nil {
			return l.fail(obs, errCodeForContext(ctx), "run cancelled or timed out")
		}
		if hasDeadline {
			if text := timeBudgetNudge(time.Now(), runStart, deadline, &warned70, &warned85); text != "" {
				messages = append(messages, provider.Message{Role: provider.RoleSystem, Content: text})
			}
		}
		if pinnedIndex >= 0 {
			content, pinnedErr := opts.PinnedContext(runCtx)
			if pinnedErr != nil {
				return l.fail(obs, ErrCodeProviderError, fmt.Sprintf("build corpus index: %v", pinnedErr))
			}
			messages[pinnedIndex].Content = content
		}
		reportContext()
		outcome, err := l.streamRound(ctx, opts.Model, opts.SessionID, messages, obs)
		if err != nil {
			// Failed attempts still consumed tokens; account for them before
			// surfacing the provider/retry failure.
			accounting.Add(outcome.usage, priceIn, priceOut, priced)
			return l.fail(obs, errCodeFor(err), err.Error())
		}
		text, calls, finish, usage := outcome.text, outcome.calls, outcome.finish, outcome.usage
		used := outcome.contextPromptTokens
		estimated := outcome.contextEstimated
		if used <= 0 {
			used = estimatePromptTokens(messages, toolDefsChars)
			estimated = true
		}
		obs.ContextUsage(used, opts.ContextWindowTokens, estimated)
		accounting.Add(usage, priceIn, priceOut, priced)
		if accounting.Exceeded() {
			return l.fail(obs, ErrCodeBudgetExceeded, fmt.Sprintf("run exceeded the cost cap of %.2f USD", limits.CostCapUSD))
		}

		assistant := provider.Message{Role: provider.RoleAssistant, Content: text}
		if len(calls) > 0 {
			assistant.ToolCalls = calls
		}
		messages = append(messages, assistant)

		if finish != provider.FinishToolCall || len(calls) == 0 {
			usageTotal, cost := accounting.Snapshot()
			obs.RunFinished(usageTotal, cost)
			return nil
		}

		writeNudge := ""
		for _, call := range calls {
			if err := ctx.Err(); err != nil {
				return l.fail(obs, errCodeForContext(ctx), "run cancelled or timed out")
			}
			tool, ok := l.registry.Get(call.Name)
			if !ok {
				// An unregistered tool is a model mistake, not a run failure:
				// report it as a failed tool so the model can correct itself.
				// The read mode relies on this because it registers no write
				// tool at all.
				message := fmt.Sprintf("the tool %q is not available in this mode; do not call it", call.Name)
				if IsWriteTool(call.Name) {
					message = fmt.Sprintf("The chat is in Read mode, so %q is not available. Tell the user to switch the chat composer from Read to Edit and retry; nothing was written.", call.Name)
				}
				obs.ToolStarted(call.Name, summarizeArguments(call.Arguments))
				obs.ToolFinished(call.Name, false, message, "", nil, nil)
				messages = append(messages, provider.Message{
					Role: provider.RoleTool, ToolCallID: call.ID, Content: message,
				})
				toolMeta[call.ID] = ToolResultMeta{Name: call.Name, Summary: message, Keep: true}
				reportContext()
				if IsWriteTool(call.Name) {
					if name, count, nudge := writeFailures.failed(call.Name, message); nudge {
						writeNudge = writeFailureNudge(name, count, message)
					}
				}
				continue
			}
			if reference, need := writeNeedsRead(call.Name, call.Arguments); need {
				if ok, reason := guard.guardWrite(messages, reference); !ok {
					target := &ToolTarget{Reference: reference, Kind: "write"}
					obs.ToolStarted(call.Name, summarizeArguments(call.Arguments))
					obs.ToolFinished(call.Name, false, reason, "", nil, target)
					messages = append(messages, provider.Message{
						Role: provider.RoleTool, ToolCallID: call.ID, Content: reason,
					})
					toolMeta[call.ID] = ToolResultMeta{Name: call.Name, Summary: reason, Reference: reference, Kind: "write", Keep: true}
					reportContext()
					if name, count, nudge := writeFailures.failed(call.Name, reason); nudge {
						writeNudge = writeFailureNudge(name, count, reason)
					}
					continue
				}
			}
			obs.ToolStarted(call.Name, summarizeArguments(call.Arguments))
			result, runErr := tool.Run(runCtx, call.Arguments)
			if runErr != nil {
				obs.ToolFinished(call.Name, false, runErr.Error(), "", nil, nil)
				if accounting.Exceeded() {
					return l.fail(obs, ErrCodeBudgetExceeded, budgetExceededMessage(limits.CostCapUSD, accounting.Unpriced()))
				}
				messages = append(messages, provider.Message{
					Role: provider.RoleTool, ToolCallID: call.ID,
					Content: fmt.Sprintf("Tool %s failed: %v", call.Name, runErr),
				})
				toolMeta[call.ID] = ToolResultMeta{Name: call.Name, Summary: runErr.Error(), Keep: true}
				reportContext()
				if IsWriteTool(call.Name) {
					if name, count, nudge := writeFailures.failed(call.Name, runErr.Error()); nudge {
						writeNudge = writeFailureNudge(name, count, runErr.Error())
					}
				}
				continue
			}
			obs.ToolFinished(call.Name, true, result.Summary, result.Detail, result.Results, result.Target)
			if accounting.Exceeded() {
				return l.fail(obs, ErrCodeBudgetExceeded, budgetExceededMessage(limits.CostCapUSD, accounting.Unpriced()))
			}
			messages = append(messages, provider.Message{
				Role: provider.RoleTool, ToolCallID: call.ID, Content: result.Content,
			})
			info := ToolResultMeta{
				Name:    call.Name,
				Summary: result.Summary,
				// Write confirmations carry what changed and remain useful for
				// the rest of the run; they are small enough to keep.
				Keep: IsWriteTool(call.Name),
			}
			if result.Target != nil {
				info.Reference = result.Target.Reference
				info.Title = result.Target.Title
				info.Kind = result.Target.Kind
				guard.recordRead(result.Target, call.ID)
				guard.recordWrite(result.Target)
			}
			toolMeta[call.ID] = info
			reportContext()
			if isADRRead(call.Name) {
				nudge.read()
			}
			if IsWriteTool(call.Name) {
				writeFailures.succeeded()
				writeNudge = ""
				nudge.write()
				if reminderIndex >= 0 {
					messages[reminderIndex].Content = "Write recorded. Continue with the next chain when ready."
				}
			}
		}
		if writeNudge != "" {
			messages = append(messages, provider.Message{Role: provider.RoleSystem, Content: writeNudge})
		}
		if reminder, ok := nudge.reminder(); ok {
			if reminderIndex >= 0 {
				messages[reminderIndex].Content = reminder
			} else {
				messages = append(messages, provider.Message{Role: provider.RoleSystem, Content: reminder})
				reminderIndex = len(messages) - 1
			}
		}
		var compactErr error
		messages, compactErr = compactContext(messages, toolMeta, budget, opts.FocusReferences)
		if compactErr != nil {
			return l.fail(obs, ErrCodeContextBudget, compactErr.Error())
		}
		reportContext()
		// Writes do not end the run: the model may keep working, read what it
		// changed, or open the result for the user.
	}
}

// roundOutcome is the result of one provider round: the final assistant text,
// tool calls, finish reason, aggregated usage (including failed attempts), and
// the prompt estimate used for context reporting.
type roundOutcome struct {
	text                string
	calls               []provider.ToolCall
	finish              string
	usage               provider.Usage
	contextPromptTokens int
	contextEstimated    bool
}

// attemptResult is one stream attempt. emitted reports whether any text delta
// already reached the observer; such an attempt must not be retried because the
// UI and transcript cannot un-append it.
type attemptResult struct {
	text    string
	calls   []provider.ToolCall
	finish  string
	usage   provider.Usage
	emitted bool
}

// streamRound performs one provider round with retries and streams its events
// to the observer. Usage from failed attempts is accumulated, and a retry is
// only allowed while the failed attempt emitted no observer deltas.
func (l *Loop) streamRound(ctx context.Context, model, sessionID string, messages []provider.Message, obs Observer) (roundOutcome, error) {
	var lastErr error
	var totalUsage provider.Usage
	promptEstimate := estimatePromptTokens(messages, toolDefinitionChars(l.registry.Definitions()))
	for attempt := 0; attempt <= MaxRetries; attempt++ {
		if attempt > 0 {
			if err := l.sleep(ctx, backoff(attempt)); err != nil {
				return roundOutcome{usage: totalUsage}, err
			}
		}
		result, err := l.oneStreamAttempt(ctx, model, sessionID, messages, obs)
		attemptUsage := result.usage
		if attemptUsage.PromptTokens <= 0 {
			attemptUsage.PromptTokens = promptEstimate
		}
		if attemptUsage.CompletionTokens <= 0 {
			attemptUsage.CompletionTokens = len(result.text) / 4
		}
		if attemptUsage.TotalTokens <= 0 {
			attemptUsage.TotalTokens = attemptUsage.PromptTokens + attemptUsage.CompletionTokens
		}
		totalUsage = addUsageTotals(totalUsage, attemptUsage)
		if err == nil {
			return roundOutcome{
				text: result.text, calls: result.calls, finish: result.finish, usage: totalUsage,
				contextPromptTokens: result.usage.PromptTokens,
				contextEstimated:    result.usage.PromptTokens <= 0,
			}, nil
		}
		var streamErr *provider.StreamError
		if errors.As(err, &streamErr) && streamErr.Retryable && !result.emitted {
			lastErr = err
			continue
		}
		return roundOutcome{usage: totalUsage}, err
	}
	return roundOutcome{usage: totalUsage}, fmt.Errorf("provider kept failing after %d retries: %w", MaxRetries, lastErr)
}

func addUsageTotals(a, b provider.Usage) provider.Usage {
	return provider.Usage{
		PromptTokens:     a.PromptTokens + b.PromptTokens,
		CompletionTokens: a.CompletionTokens + b.CompletionTokens,
		TotalTokens:      a.TotalTokens + b.TotalTokens,
	}
}

// oneStreamAttempt streams one completion, forwarding deltas to the observer
// and assembling fragmented tool calls by index. The attempt usage is returned
// even on failure so the caller can account for failed-attempt tokens.
func (l *Loop) oneStreamAttempt(ctx context.Context, model, sessionID string, messages []provider.Message, obs Observer) (attemptResult, error) {
	stream, err := l.provider.StreamChat(ctx, provider.ChatRequest{
		Model:     model,
		Messages:  messages,
		Tools:     l.registry.Definitions(),
		SessionID: sessionID,
	})
	if err != nil {
		return attemptResult{}, err
	}
	defer func() { _ = stream.Close() }()

	var text strings.Builder
	var usage provider.Usage
	finish := ""
	emitted := false
	type assembling struct {
		id        string
		name      string
		arguments strings.Builder
	}
	byIndex := map[int]*assembling{}
	var order []int
	failure := func(err error) (attemptResult, error) {
		return attemptResult{text: text.String(), usage: usage, emitted: emitted}, err
	}
	for {
		event, err := stream.Next()
		if errors.Is(err, provider.ErrStreamEnd) {
			break
		}
		if err != nil {
			return failure(err)
		}
		switch event.Kind {
		case provider.EventTextDelta:
			if event.TextDelta == "" {
				continue
			}
			text.WriteString(event.TextDelta)
			if obs != nil {
				obs.MessageDelta(event.TextDelta)
			}
			emitted = true
		case provider.EventToolCall:
			entry := byIndex[event.ToolCall.Index]
			if entry == nil {
				entry = &assembling{}
				byIndex[event.ToolCall.Index] = entry
				order = append(order, event.ToolCall.Index)
			}
			if event.ToolCall.ID != "" {
				entry.id = event.ToolCall.ID
			}
			if event.ToolCall.Name != "" {
				entry.name = event.ToolCall.Name
			}
			entry.arguments.WriteString(event.ToolCall.ArgumentsDelta)
		case provider.EventFinish:
			if event.FinishReason != "" {
				finish = event.FinishReason
			}
		case provider.EventUsage:
			usage = event.Usage
		}
	}
	if finish == "" {
		// A stream that ends without a finish reason (and without a completing
		// [DONE] recognized by the adapter) is truncated; never persist it as a
		// clean successful answer.
		return failure(&provider.StreamError{Retryable: true, Message: "provider stream ended before a finish reason"})
	}
	var calls []provider.ToolCall
	for _, index := range order {
		entry := byIndex[index]
		if entry.name == "" {
			return failure(&provider.StreamError{Message: fmt.Sprintf("provider emitted tool call %d without a name", index)})
		}
		arguments := entry.arguments.String()
		if strings.TrimSpace(arguments) == "" {
			arguments = "{}"
		}
		if !json.Valid([]byte(arguments)) {
			return failure(&provider.StreamError{Message: fmt.Sprintf("tool call %q has invalid arguments", entry.name)})
		}
		calls = append(calls, provider.ToolCall{ID: entry.id, Name: entry.name, Arguments: arguments})
	}
	return attemptResult{text: text.String(), calls: calls, finish: finish, usage: usage, emitted: emitted}, nil
}

// resolvePrice looks up model pricing with the run context when the pricer
// supports context-aware lookups.
func (l *Loop) resolvePrice(ctx context.Context, model string) (float64, float64, bool) {
	if l.pricer == nil {
		return 0, 0, false
	}
	if contextPricer, ok := l.pricer.(provider.ContextPricer); ok {
		if ctx == nil {
			ctx = context.Background()
		}
		return contextPricer.PricePerTokenContext(ctx, model)
	}
	return l.pricer.PricePerToken(model)
}

// addUsage merges the round's usage into the accounting using the configured
// pricer. Run resolves pricing before the first request and fails closed when a
// cap is configured; this helper remains for callers that account directly.
func (l *Loop) addUsage(accounting *UsageCollector, model string, usage provider.Usage) {
	priceIn, priceOut, priced := l.resolvePrice(context.Background(), model)
	accounting.Add(usage, priceIn, priceOut, priced)
}

func budgetExceededMessage(capUSD float64, unpriced bool) string {
	if unpriced {
		return fmt.Sprintf(
			"cannot enforce the cost cap of %.2f USD: pricing for a tool-triggered model is unavailable; choose a priced model or disable the cap with ai_cost_cap_usd: 0",
			capUSD,
		)
	}
	return fmt.Sprintf("run exceeded the cost cap of %.2f USD", capUSD)
}

// ReadsBeforeReminder is how many ADR reads may happen without a write before
// the loop nudges the model to process one chain instead of mapping the corpus.
const ReadsBeforeReminder = 3

// readNudge tracks reads since the last successful write.
type readNudge struct {
	reads int
	next  int
}

func newReadNudge() *readNudge { return &readNudge{next: ReadsBeforeReminder} }

func (n *readNudge) read()  { n.reads++ }
func (n *readNudge) write() { n.reads = 0; n.next = ReadsBeforeReminder }

func (n *readNudge) reminder() (string, bool) {
	if n.reads < n.next {
		return "", false
	}
	n.next = n.reads + ReadsBeforeReminder
	return fmt.Sprintf("Reminder: %d ADR read(s) since the last write. Stop mapping the corpus. Process one supersession chain now: read only its ADRs, make the change, and report what remains.", n.reads), true
}

func isADRRead(name string) bool {
	return strings.HasSuffix(name, "read_adr")
}

// IsWriteTool reports whether a tool name is one of the immediate write tools.
// The read mode does not register them, so an unregistered write call is a
// mode question, not a model mistake: the tool result must tell the user to
// switch the composer from Read to Edit.
func IsWriteTool(name string) bool {
	for _, suffix := range []string{"create_adr", "update_adr", "supersede_adr", "delete_adr", "change_template", "change_adrs"} {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}

func backoff(attempt int) time.Duration {
	jitter := time.Duration(rand.Int64N(int64(BaseBackoff)))
	return BaseBackoff*time.Duration(attempt) + jitter
}

func summarizeArguments(arguments string) string {
	var parsed map[string]any
	if err := json.Unmarshal([]byte(arguments), &parsed); err != nil {
		return ""
	}

	// Prefer one short human-readable value over the full argument dump. The
	// value is quoted so the UI can render it as the chip's object.
	for _, key := range []string{"summary", "question", "query", "expression", "reference", "title", "filename", "path", "url", "text", "id"} {
		if value, ok := scalarArgument(parsed[key]); ok && value != "" {
			return fmt.Sprintf("%s=\"%s\"", key, chipValue(value))
		}
	}

	// A change set has no single descriptive scalar; name the first change.
	if raw, ok := parsed["changes"]; ok {
		if changes, ok := raw.([]any); ok {
			if len(changes) == 0 {
				return "changes=0"
			}
			if first, ok := changes[0].(map[string]any); ok {
				for _, key := range []string{"title", "reference", "id", "operation"} {
					if value, ok := scalarArgument(first[key]); ok && value != "" {
						return fmt.Sprintf("changes=%d, first %s=\"%s\"", len(changes), key, chipValue(value))
					}
				}
			}
			return fmt.Sprintf("changes=%d", len(changes))
		}
	}

	keys := make([]string, 0, len(parsed))
	for key := range parsed {
		keys = append(keys, key)
	}
	sortStrings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		if value, ok := scalarArgument(parsed[key]); ok {
			parts = append(parts, fmt.Sprintf("%s=%s", key, value))
		}
	}
	summary := strings.Join(parts, ", ")
	if len(summary) > 200 {
		summary = summary[:200] + "…"
	}
	return summary
}

// scalarArgument renders a JSON scalar for a tool chip; nested arrays and
// objects are skipped because dumping them produces unreadable text.
func scalarArgument(value any) (string, bool) {
	switch typed := value.(type) {
	case string:
		return typed, true
	case float64, bool:
		return fmt.Sprint(typed), true
	default:
		return "", false
	}
}

func truncateSummary(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit] + "…"
}

// chipValue keeps a tool-chip value on one readable line: double quotes would
// end the frontend's quoted-object capture, so they become apostrophes.
func chipValue(value string) string {
	return truncateSummary(strings.ReplaceAll(value, "\"", "'"), 120)
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

// fail terminates the observer with a normalized error and returns the error.
func (l *Loop) fail(obs Observer, code, message string) error {
	obs.RunError(code, message)
	return fmt.Errorf("%s: %s", code, message)
}

// errCodeFor maps a run failure to a normalized error code.
func errCodeFor(err error) string {
	var streamErr *provider.StreamError
	if errors.As(err, &streamErr) {
		if streamErr.StatusCode == http.StatusUnauthorized || streamErr.StatusCode == http.StatusForbidden {
			return ErrCodeKeyRejected
		}
		return ErrCodeProviderError
	}
	if errors.Is(err, context.Canceled) {
		return ErrCodeCancelled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return ErrCodeTimeout
	}
	return ErrCodeProviderError
}

func errCodeForContext(ctx context.Context) string {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return ErrCodeTimeout
	}
	return ErrCodeCancelled
}
