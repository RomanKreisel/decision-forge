package agent

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	"github.com/romankreisel/decision-forge/pkg/ai/provider/fake"
)

// recordingObserver captures the run events a test asserts on.
type recordingObserver struct {
	started      int
	finished     int
	toolCalls    int
	toolErrors   int
	errorCode    string
	errorText    string
	lastToolOK   bool
	lastTool     string
	usedTokens   int
	limit        int
	estimated    bool
	usageReports int
}

func (o *recordingObserver) RunStarted(string) { o.started++ }

func (o *recordingObserver) MessageDelta(string) {}

func (o *recordingObserver) ToolStarted(string, string) { o.toolCalls++ }

func (o *recordingObserver) ToolFinished(_ string, ok bool, summary, _ string, _ []ResultItem, _ *ToolTarget) {
	o.lastToolOK = ok
	o.lastTool = summary
	if !ok {
		o.toolErrors++
	}
}

func (o *recordingObserver) ContextUsage(usedTokens, limitTokens int, estimated bool) {
	o.usedTokens = usedTokens
	o.limit = limitTokens
	o.estimated = estimated
	o.usageReports++
}

func (o *recordingObserver) RunFinished(provider.Usage, float64) { o.finished++ }

func (o *recordingObserver) RunError(code, message string) {
	o.errorCode = code
	o.errorText = message
}

// stubTool is a callable tool that counts its executions.
type stubTool struct {
	name    string
	calls   *int
	content string
	runErr  error
}

func (t stubTool) Name() string        { return t.name }
func (t stubTool) Description() string { return "stub tool" }
func (t stubTool) Parameters() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{}}`)
}

func (t stubTool) Run(context.Context, string) (ToolResult, error) {
	*t.calls++
	if t.runErr != nil {
		return ToolResult{}, t.runErr
	}
	content := t.content
	if content == "" {
		content = "ok"
	}
	return ToolResult{Content: content, Summary: "stub"}, nil
}

// stubRegistry exposes one stub tool.
type stubRegistry struct{ tool Tool }

func (r stubRegistry) Definitions() []provider.ToolDefinition {
	return []provider.ToolDefinition{{
		Name:        r.tool.Name(),
		Description: r.tool.Description(),
		Parameters:  r.tool.Parameters(),
	}}
}

func (r stubRegistry) Get(name string) (Tool, bool) {
	if name != r.tool.Name() {
		return nil, false
	}
	return r.tool, true
}

// recordingProvider captures the messages of the most recent request while
// delegating streaming to the wrapped provider.
type recordingProvider struct {
	inner provider.Provider
	last  []provider.Message
}

func (p *recordingProvider) StreamChat(ctx context.Context, request provider.ChatRequest) (provider.Stream, error) {
	p.last = append([]provider.Message(nil), request.Messages...)
	return p.inner.StreamChat(ctx, request)
}

func (p *recordingProvider) CompleteChat(ctx context.Context, model string, messages []provider.Message, jsonResponseFormat bool) (string, provider.Usage, error) {
	return p.inner.CompleteChat(ctx, model, messages, jsonResponseFormat)
}

// stubPricer returns a fixed per-token price so the cost cap can be exercised.
type stubPricer struct {
	input  float64
	output float64
	ok     bool
}

func (p stubPricer) PricePerToken(string) (float64, float64, bool) {
	return p.input, p.output, p.ok
}

// writeScript writes one fake-provider script and returns a provider over it.
func writeScript(t *testing.T, script map[string]any) *fake.Provider {
	t.Helper()
	dir := t.TempDir()
	encoded, err := json.MarshalIndent(script, "", "  ")
	if err != nil {
		t.Fatalf("encode fake script: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fallback.json"), encoded, 0o600); err != nil {
		t.Fatalf("write fake script: %v", err)
	}
	return fake.MustNew(dir)
}

// TestRunHasNoToolCallCeiling is the regression guard for the removed per-run
// tool-call budget: a run may read many ADRs or files, so 25 tool rounds must
// finish normally instead of failing with a tool_limit error.
func TestRunHasNoToolCallCeiling(t *testing.T) {
	const rounds = 25
	steps := make([]map[string]any, 0, rounds)
	for i := 0; i < rounds; i++ {
		steps = append(steps, map[string]any{"tool": "stub.list", "args": map[string]any{}})
	}
	fakeProvider := writeScript(t, map[string]any{"steps": steps, "finalText": "done"})

	calls := 0
	loop := New(fakeProvider, stubRegistry{tool: stubTool{name: "stub.list", calls: &calls}}, nil)
	obs := &recordingObserver{}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := loop.Run(ctx, RunOptions{Model: "fake-model", Messages: []provider.Message{
		{Role: provider.RoleUser, Content: "read the whole corpus"},
	}}, obs); err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	if calls != rounds {
		t.Fatalf("tool executions = %d, want %d", calls, rounds)
	}
	if obs.toolCalls != rounds {
		t.Fatalf("ToolStarted events = %d, want %d", obs.toolCalls, rounds)
	}
	if obs.toolErrors != 0 {
		t.Fatalf("tool failures = %d, want 0", obs.toolErrors)
	}
	if obs.errorCode != "" {
		t.Fatalf("run.error = %q (%s), want none", obs.errorCode, obs.errorText)
	}
	if obs.finished != 1 {
		t.Fatalf("RunFinished events = %d, want 1", obs.finished)
	}
}

// TestRunElidesOldToolResultsInsteadOfFailing covers the working-context
// guard: a run may collect more tool output than the prompt budget holds. Old
// large results are elided so the run finishes instead of dying mid-task.
func TestRunElidesOldToolResultsInsteadOfFailing(t *testing.T) {
	const rounds = 40
	steps := make([]map[string]any, 0, rounds)
	for i := 0; i < rounds; i++ {
		steps = append(steps, map[string]any{"tool": "stub.list", "args": map[string]any{}})
	}
	fakeProvider := writeScript(t, map[string]any{"steps": steps, "finalText": "done"})

	calls := 0
	loop := New(fakeProvider, stubRegistry{tool: stubTool{
		name:    "stub.list",
		calls:   &calls,
		content: strings.Repeat("x", 10_000),
	}}, nil)
	obs := &recordingObserver{}

	if err := loop.Run(context.Background(), RunOptions{Model: "fake-model", Messages: []provider.Message{
		{Role: provider.RoleUser, Content: "read a lot"},
	}}, obs); err != nil {
		t.Fatalf("Run() error = %v, want the elision guard to keep the run alive", err)
	}
	if obs.errorCode != "" {
		t.Fatalf("run.error = %q (%s), want none", obs.errorCode, obs.errorText)
	}
	if calls != rounds || obs.finished != 1 {
		t.Fatalf("calls=%d finished=%d, want %d calls and one finished run", calls, obs.finished, rounds)
	}
}

// TestRunNudgesAfterRepeatedWriteFailures covers the anti-loop guard: a model
// that retries the same failing write call is told to change the arguments
// instead of repeating it for the whole run.
func TestRunNudgesAfterRepeatedWriteFailures(t *testing.T) {
	const rounds = 4
	steps := make([]map[string]any, 0, rounds)
	for i := 0; i < rounds; i++ {
		steps = append(steps, map[string]any{
			"tool": "decision-forge.update_adr",
			"args": map[string]any{"reference": "11111111-1111-4111-8111-111111111111", "summary": "merge"},
		})
	}
	fakeProvider := writeScript(t, map[string]any{"steps": steps, "finalText": "done"})
	recorder := &recordingProvider{inner: fakeProvider}
	calls := 0
	loop := New(recorder, stubRegistry{tool: stubTool{
		name:   "decision-forge.update_adr",
		calls:  &calls,
		runErr: errors.New("nothing changed: the supplied fields match the current ADR"),
	}}, nil)
	obs := &recordingObserver{}

	if err := loop.Run(context.Background(), RunOptions{Model: "fake-model", Messages: []provider.Message{
		{Role: provider.RoleUser, Content: "merge the records"},
	}}, obs); err != nil {
		t.Fatalf("Run() error = %v, want the run to finish after the nudge", err)
	}
	if calls != rounds || obs.finished != 1 {
		t.Fatalf("calls=%d finished=%d, want %d calls and one finished run", calls, obs.finished, rounds)
	}
	var system strings.Builder
	for _, message := range recorder.last {
		if message.Role == provider.RoleSystem {
			system.WriteString(message.Content)
			system.WriteByte('\n')
		}
	}
	for _, want := range []string{
		"same write call",
		"failed 3 times",
		"complete body",
		"Do not retry",
	} {
		if !strings.Contains(system.String(), want) {
			t.Errorf("anti-loop nudge missing %q: %q", want, system.String())
		}
	}
}

func TestRunReportsContextUsage(t *testing.T) {
	fakeProvider := writeScript(t, map[string]any{"finalText": "done"})
	loop := New(fakeProvider, stubRegistry{tool: stubTool{name: "stub.list", calls: new(int)}}, nil)
	obs := &recordingObserver{}

	if err := loop.Run(context.Background(), RunOptions{
		Model:               "fake-model",
		Messages:            []provider.Message{{Role: provider.RoleUser, Content: "hello"}},
		ContextWindowTokens: 128_000,
	}, obs); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if obs.limit != 128_000 {
		t.Fatalf("limit = %d, want 128000", obs.limit)
	}
	if obs.usedTokens <= 0 || obs.usedTokens > obs.limit {
		t.Fatalf("used = %d, want a positive prompt size below the limit", obs.usedTokens)
	}
	if obs.usageReports < 2 {
		t.Fatalf("context usage reports = %d, want at least the start and one round", obs.usageReports)
	}
}

func TestRunReportsContextDuringToolRounds(t *testing.T) {
	fakeProvider := writeScript(t, map[string]any{
		"steps":     []map[string]any{{"tool": "stub.list", "args": map[string]any{}}},
		"finalText": "done",
	})
	loop := New(fakeProvider, stubRegistry{tool: stubTool{name: "stub.list", calls: new(int)}}, nil)
	obs := &recordingObserver{}

	if err := loop.Run(context.Background(), RunOptions{
		Model:               "fake-model",
		Messages:            []provider.Message{{Role: provider.RoleUser, Content: "hello"}},
		ContextWindowTokens: 128_000,
	}, obs); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if obs.usageReports < 3 {
		t.Fatalf("context usage reports = %d, want start, round, and post-tool updates", obs.usageReports)
	}
}

// TestRunStopsAtTheCostCap covers the guard that replaces the tool budget: a
// priced run whose accumulated cost passes the cap ends with budget_exceeded.
func TestRunStopsAtTheCostCap(t *testing.T) {
	fakeProvider := writeScript(t, map[string]any{
		"finalText": "expensive answer",
		"usage":     map[string]any{"promptTokens": 10_000, "completionTokens": 1_000, "totalTokens": 11_000},
	})

	loop := New(fakeProvider, stubRegistry{tool: stubTool{name: "stub.list", calls: new(int)}}, stubPricer{input: 0.001, output: 0.001, ok: true})
	obs := &recordingObserver{}

	err := loop.Run(context.Background(), RunOptions{
		Model:    "priced-model",
		Messages: []provider.Message{{Role: provider.RoleUser, Content: "hello"}},
		Limits:   Limits{CostCapUSD: 0.01},
	}, obs)
	if err == nil {
		t.Fatal("Run() error = nil, want a budget_exceeded failure")
	}
	if obs.errorCode != ErrCodeBudgetExceeded {
		t.Fatalf("run.error = %q, want %q", obs.errorCode, ErrCodeBudgetExceeded)
	}
	if obs.finished != 0 {
		t.Fatalf("RunFinished events = %d, want 0", obs.finished)
	}
}

// TestRunStopsAtTheDeadline covers the wall-clock guard: a provider round that
// outlives the run context ends with the timeout code.
func TestRunStopsAtTheDeadline(t *testing.T) {
	fakeProvider := writeScript(t, map[string]any{
		"steps":       []map[string]any{{"text": "slow answer"}},
		"finalText":   "unreachable",
		"stepDelayMs": 500,
	})

	loop := New(fakeProvider, stubRegistry{tool: stubTool{name: "stub.list", calls: new(int)}}, nil)
	obs := &recordingObserver{}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	err := loop.Run(ctx, RunOptions{
		Model:    "slow-model",
		Messages: []provider.Message{{Role: provider.RoleUser, Content: "hello"}},
	}, obs)
	if err == nil {
		t.Fatal("Run() error = nil, want a timeout failure")
	}
	if obs.errorCode != ErrCodeTimeout {
		t.Fatalf("run.error = %q, want %q", obs.errorCode, ErrCodeTimeout)
	}
	if obs.finished != 0 {
		t.Fatalf("RunFinished events = %d, want 0", obs.finished)
	}
}

func TestReadModeWriteToolTellsTheUserToSwitchToEdit(t *testing.T) {
	fakeProvider := writeScript(t, map[string]any{
		"steps": []map[string]any{{
			"tool": "decision-forge.update_adr",
			"args": map[string]any{"reference": "11111111-1111-4111-8111-111111111111", "summary": "write"},
		}},
		"finalText": "Switch to Edit mode and retry.",
	})
	calls := 0
	loop := New(fakeProvider, stubRegistry{tool: stubTool{name: "stub.read", calls: &calls}}, nil)
	obs := &recordingObserver{}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := loop.Run(ctx, RunOptions{Model: "fake-model", Messages: []provider.Message{
		{Role: provider.RoleUser, Content: "change the target"},
	}}, obs); err != nil {
		t.Fatalf("Run() error = %v, want the model to continue after the mode failure", err)
	}
	if obs.errorCode != "" {
		t.Fatalf("run.error = %q, want no run failure", obs.errorCode)
	}
	if obs.finished != 1 || obs.toolErrors != 1 || obs.lastToolOK {
		t.Fatalf("finished=%d toolErrors=%d lastOK=%v, want one failed tool and a finished run", obs.finished, obs.toolErrors, obs.lastToolOK)
	}
	if !strings.Contains(obs.lastTool, "Read mode") || !strings.Contains(obs.lastTool, "Read to Edit") {
		t.Fatalf("tool failure = %q, want the Read→Edit instruction", obs.lastTool)
	}
}
