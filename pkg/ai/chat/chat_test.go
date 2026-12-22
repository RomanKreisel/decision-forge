package chat

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/romankreisel/decision-forge/pkg/ai/agent"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	"github.com/romankreisel/decision-forge/pkg/ai/provider/fake"
	"github.com/romankreisel/decision-forge/pkg/ai/tools"
	"github.com/romankreisel/decision-forge/pkg/changes"
	"github.com/romankreisel/decision-forge/pkg/config"
)

// emptyRegistry satisfies agent.Registry for runs that need no tools.
type emptyRegistry struct{}

func (emptyRegistry) Definitions() []provider.ToolDefinition { return nil }

func (emptyRegistry) Get(string) (agent.Tool, bool) { return nil, false }

// writeSlowScript writes a fake-provider script whose single streamed step
// outlives the run deadline.
func writeSlowScript(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	script := map[string]any{
		"steps":       []map[string]any{{"text": "slow answer"}},
		"finalText":   "late",
		"stepDelayMs": 5000,
	}
	encoded, err := json.MarshalIndent(script, "", "  ")
	if err != nil {
		t.Fatalf("encode fake script: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fallback.json"), encoded, 0o600); err != nil {
		t.Fatalf("write fake script: %v", err)
	}
	return dir
}

// stubPricer reports a deliberately expensive per-token price so a non-zero
// cost cap would trip immediately.
type stubPricer struct{}

func (stubPricer) PricePerToken(string) (float64, float64, bool) { return 1, 1, true }

// TestZeroRunLimitsDisableTheGuards pins the "0 disables" contract for both
// limits: a priced run with a zero cap and a zero timeout must finish normally.
// A zero timeout must not become an immediate deadline, and a zero cap must not
// abort after the first round.
func TestZeroRunLimitsDisableTheGuards(t *testing.T) {
	root := t.TempDir()
	cfg, err := config.Parse([]byte("version: 1\nadr_dir: docs/adr\n"), root)
	if err != nil {
		t.Fatalf("parse config: %v", err)
	}
	cfg.AIEnabled = true
	cfg.AICostCapUSD = 0
	cfg.AIRunTimeoutSeconds = 0
	dir := t.TempDir()
	script := map[string]any{
		"steps":       []map[string]any{{"text": "answer"}},
		"finalText":   "done",
		"stepDelayMs": 50,
		"usage":       map[string]any{"promptTokens": 100_000, "completionTokens": 100_000, "totalTokens": 200_000},
	}
	encoded, err := json.MarshalIndent(script, "", "  ")
	if err != nil {
		t.Fatalf("encode fake script: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fallback.json"), encoded, 0o600); err != nil {
		t.Fatalf("write fake script: %v", err)
	}

	service := NewService(
		root,
		func(context.Context) (provider.Provider, provider.Pricer, *config.Config, error) {
			return fake.MustNew(dir), stubPricer{}, cfg, nil
		},
		func(tools.RunInfo) (agent.Registry, error) { return emptyRegistry{}, nil },
		nil, nil,
	)

	events, err := service.Chat(context.Background(), "hello", nil)
	if err != nil {
		t.Fatalf("Chat() error = %v", err)
	}
	var terminal *Event
	deadline := time.After(15 * time.Second)
	for events != nil {
		select {
		case event, open := <-events:
			if !open {
				events = nil
				break
			}
			if event.Type == EventRunError || event.Type == EventRunFinished {
				terminal = &event
			}
		case <-deadline:
			t.Fatal("run did not finish within 15s")
		}
	}
	if terminal == nil || terminal.Type != EventRunFinished {
		t.Fatalf("terminal event = %+v, want %q", terminal, EventRunFinished)
	}
}

// TestRunTimeoutStillEmitsTerminalError guards the terminal-event delivery
// rule: when the run's own wall-clock deadline fires, the SSE stream must end
// with run.error/timeout instead of silently stopping. The observer previously
// raced the run context and could drop the terminal event, leaving the SPA with
// a half-rendered answer and no message.
func TestRunTimeoutStillEmitsTerminalError(t *testing.T) {
	root := t.TempDir()
	cfg, err := config.Parse([]byte("version: 1\nadr_dir: docs/adr\n"), root)
	if err != nil {
		t.Fatalf("parse config: %v", err)
	}
	cfg.AIEnabled = true
	cfg.AIRunTimeoutSeconds = 1
	fakeProvider := fake.MustNew(writeSlowScript(t))

	service := NewService(
		root,
		func(context.Context) (provider.Provider, provider.Pricer, *config.Config, error) {
			return fakeProvider, nil, cfg, nil
		},
		func(tools.RunInfo) (agent.Registry, error) { return emptyRegistry{}, nil },
		nil, nil,
	)

	// Repeat the scenario: the guaranteed-delivery bug this guards against was
	// a race that only showed up some of the time, so one pass is not enough.
	for attempt := 1; attempt <= 3; attempt++ {
		events, err := service.Chat(context.Background(), "hello", nil)
		if err != nil {
			t.Fatalf("attempt %d: Chat() error = %v", attempt, err)
		}

		var terminal *Event
		deadline := time.After(15 * time.Second)
		for events != nil {
			select {
			case event, open := <-events:
				if !open {
					events = nil
					break
				}
				if event.Type == EventRunError || event.Type == EventRunFinished {
					terminal = &event
				}
			case <-deadline:
				t.Fatalf("attempt %d: run did not finish within 15s", attempt)
			}
		}

		if terminal == nil {
			t.Fatalf("attempt %d: no terminal event; the client would see the stream stop without a reason", attempt)
		}
		if terminal.Type != EventRunError {
			t.Fatalf("attempt %d: terminal event = %q, want %q", attempt, terminal.Type, EventRunError)
		}
		if terminal.Error == nil || terminal.Error.Code != agent.ErrCodeTimeout {
			t.Fatalf("attempt %d: terminal error = %+v, want code %q", attempt, terminal.Error, agent.ErrCodeTimeout)
		}
	}
}

// TestSettleRefusesWhileARunIsActive guards D10: clearing the conversation
// must never settle a group that is still being written.
func TestSettleRefusesWhileARunIsActive(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	service := NewService(root, nil, nil, changes.NewStore(root), nil)
	service.runMu.Lock()
	service.active = true
	service.runMu.Unlock()
	if _, err := service.Settle(); !errors.Is(err, ErrRunActive) {
		t.Fatalf("Settle error = %v, want ErrRunActive", err)
	}
}

// TestEventPayloadsAreFlat pins the SSE contract: change.applied, ui.open, and
// change.dirty-target carry their fields at the top level, never nested.
func TestEventPayloadsAreFlat(t *testing.T) {
	t.Parallel()
	tests := []struct {
		event Event
		want  map[string]any
		deny  []string
	}{
		{
			event: Event{
				Type: EventChangeApplied, GroupID: "group", Summary: "summary",
				Files:   []ChangeFileCard{{ID: "record", Path: "one.md", Target: "adr", Operation: "update", Added: 1, Removed: 2, State: "pending"}},
				Added:   1,
				Removed: 2, RevertibleIDs: []string{"record"},
			},
			want: map[string]any{"type": EventChangeApplied, "groupId": "group", "summary": "summary", "added": float64(1), "removed": float64(2)},
			deny: []string{"change"},
		},
		{
			event: Event{Type: EventUIOpen, Target: "changes", Label: "Changes", URL: "/changes"},
			want:  map[string]any{"type": EventUIOpen, "target": "changes", "label": "Changes", "url": "/changes"},
			deny:  []string{"uiOpen"},
		},
		{
			event: Event{Type: EventDirtyTarget, RunID: "run", AdrID: "adr", Title: "Title"},
			want:  map[string]any{"type": EventDirtyTarget, "runId": "run", "adrId": "adr", "title": "Title"},
			deny:  []string{"dirtyTarget"},
		},
		{
			event: Event{
				Type: EventQuestionAsked, RunID: "run", QuestionID: "q1", Question: "Which one?",
				Options: []string{"A", "B"}, AllowText: true, Multiple: true,
			},
			want: map[string]any{
				"type": EventQuestionAsked, "runId": "run", "questionId": "q1", "question": "Which one?",
				"allowText": true, "multiple": true,
			},
			deny: []string{"questionAsked"},
		},
	}
	for _, test := range tests {
		data, err := json.Marshal(test.event)
		if err != nil {
			t.Fatalf("marshal %s: %v", test.event.Type, err)
		}
		var payload map[string]any
		if err := json.Unmarshal(data, &payload); err != nil {
			t.Fatalf("unmarshal %s: %v", test.event.Type, err)
		}
		for key, want := range test.want {
			if payload[key] != want {
				t.Errorf("%s.%s = %v, want %v (payload %s)", test.event.Type, key, payload[key], want, data)
			}
		}
		for _, key := range test.deny {
			if _, ok := payload[key]; ok {
				t.Errorf("%s still nests %q: %s", test.event.Type, key, data)
			}
		}
	}
}

// TestAnswerValidatesAgainstThePendingQuestion guards the answer endpoint
// contract: only the current question ID, known options, single-select mode,
// and a non-empty answer reach the waiting tool.
func TestAnswerValidatesAgainstThePendingQuestion(t *testing.T) {
	t.Parallel()
	service := NewService(t.TempDir(), nil, nil, changes.NewStore(t.TempDir()), nil)
	service.runID = "run"
	service.questionCh = make(chan tools.UserAnswer, 1)
	service.question = &pendingQuestion{
		id: "q1",
		question: tools.UserQuestion{
			Options: []string{"A", "B"}, AllowText: true,
		},
	}

	if err := service.Answer("run", "q1", tools.UserAnswer{Selected: []string{"C"}}); err == nil ||
		!strings.Contains(err.Error(), "unknown option") {
		t.Fatalf("unknown option error = %v", err)
	}
	if err := service.Answer("run", "q1", tools.UserAnswer{Selected: []string{"A", "B"}}); err == nil ||
		!strings.Contains(err.Error(), "one option") {
		t.Fatalf("single-select error = %v", err)
	}
	if err := service.Answer("run", "q1", tools.UserAnswer{Text: "   "}); err == nil ||
		!strings.Contains(err.Error(), "answer is required") {
		t.Fatalf("empty answer error = %v", err)
	}
	if err := service.Answer("other", "q1", tools.UserAnswer{Selected: []string{"A"}}); !errors.Is(err, ErrRunNotFound) {
		t.Fatalf("wrong run error = %v, want ErrRunNotFound", err)
	}
	if err := service.Answer("run", "stale", tools.UserAnswer{Selected: []string{"A"}}); !errors.Is(err, ErrRunNotFound) {
		t.Fatalf("stale question error = %v, want ErrRunNotFound", err)
	}
	if err := service.Answer("run", "q1", tools.UserAnswer{Selected: []string{"A"}, Text: "detail"}); err != nil {
		t.Fatalf("valid answer: %v", err)
	}
	select {
	case answer := <-service.questionCh:
		if len(answer.Selected) != 1 || answer.Selected[0] != "A" || answer.Text != "detail" {
			t.Fatalf("delivered answer = %+v", answer)
		}
	case <-time.After(time.Second):
		t.Fatal("valid answer was not delivered")
	}
	if err := service.Answer("run", "q1", tools.UserAnswer{Selected: []string{"B"}}); err != nil {
		t.Fatalf("duplicate answer = %v, want idempotent success", err)
	}
	select {
	case stale := <-service.questionCh:
		t.Fatalf("duplicate answer was delivered again: %+v", stale)
	default:
	}
}

func TestAnswerRefusesTextWhenTheQuestionIsOptionOnly(t *testing.T) {
	t.Parallel()
	service := NewService(t.TempDir(), nil, nil, changes.NewStore(t.TempDir()), nil)
	service.runID = "run"
	service.questionCh = make(chan tools.UserAnswer, 1)
	service.question = &pendingQuestion{
		id:       "q1",
		question: tools.UserQuestion{Options: []string{"A"}},
	}
	if err := service.Answer("run", "q1", tools.UserAnswer{Text: "free text"}); err == nil ||
		!strings.Contains(err.Error(), "does not accept a text answer") {
		t.Fatalf("text error = %v", err)
	}
}

type pausableContext struct {
	context.Context
	mu      sync.Mutex
	pauses  int
	resumes int
}

func (c *pausableContext) Pause() {
	c.mu.Lock()
	c.pauses++
	c.mu.Unlock()
}

func (c *pausableContext) Resume() {
	c.mu.Lock()
	c.resumes++
	c.mu.Unlock()
}

func (c *pausableContext) counts() (pauses, resumes int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.pauses, c.resumes
}

func TestAskUserPausesTheRunBudget(t *testing.T) {
	t.Parallel()
	service := NewService(t.TempDir(), nil, nil, changes.NewStore(t.TempDir()), nil)
	service.runID = "run"
	service.questionCh = make(chan tools.UserAnswer, 1)
	service.emit = func(Event) {}
	ctx := &pausableContext{Context: context.Background()}

	done := make(chan tools.UserAnswer, 1)
	go func() {
		answer, _ := service.AskUser(ctx, tools.UserQuestion{Question: "Which?"})
		done <- answer
	}()
	for {
		pauses, _ := ctx.counts()
		if pauses > 0 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	service.questionCh <- tools.UserAnswer{Selected: []string{"A"}}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("AskUser did not return")
	}
	if _, resumes := ctx.counts(); resumes == 0 {
		t.Fatal("AskUser resumed the run budget")
	}
}

func TestAnswerRefusesAClosedQuestion(t *testing.T) {
	t.Parallel()
	service := NewService(t.TempDir(), nil, nil, changes.NewStore(t.TempDir()), nil)
	service.runID = "run"
	service.questionCh = make(chan tools.UserAnswer, 1)
	service.question = &pendingQuestion{
		id: "q1", closed: true,
		question: tools.UserQuestion{Options: []string{"A"}},
	}
	if err := service.Answer("run", "q1", tools.UserAnswer{Selected: []string{"A"}}); !errors.Is(err, ErrRunNotFound) {
		t.Fatalf("closed question error = %v, want ErrRunNotFound", err)
	}
}

func TestTakeQueuedAnswerResolvesTheCancellationRace(t *testing.T) {
	t.Parallel()
	service := NewService(t.TempDir(), nil, nil, changes.NewStore(t.TempDir()), nil)
	pending := &pendingQuestion{id: "q1", closed: true}
	answers := make(chan tools.UserAnswer, 1)
	answers <- tools.UserAnswer{Selected: []string{"A"}}
	service.question = pending

	answer, ok := service.takeQueuedAnswer(pending, answers)
	if !ok || len(answer.Selected) != 1 || answer.Selected[0] != "A" {
		t.Fatalf("takeQueuedAnswer = %+v / %v, want the queued answer", answer, ok)
	}
}

func TestTakeQueuedAnswerClosesAnUnansweredQuestion(t *testing.T) {
	t.Parallel()
	service := NewService(t.TempDir(), nil, nil, changes.NewStore(t.TempDir()), nil)
	pending := &pendingQuestion{id: "q1"}
	service.question = pending

	_, ok := service.takeQueuedAnswer(pending, make(chan tools.UserAnswer, 1))
	if ok {
		t.Fatal("takeQueuedAnswer accepted an empty channel")
	}
	if !pending.closed || service.question != nil {
		t.Fatalf("pending = %+v, service.question = %+v; want closed and cleared", pending, service.question)
	}
}

func TestObserverRecordsToolDuration(t *testing.T) {
	t.Parallel()
	events := make(chan Event, 4)
	observer := &streamObserver{events: events, ctx: context.Background()}
	observer.ToolStarted("decision-forge.read_adr", "reference=one")
	time.Sleep(2 * time.Millisecond)
	observer.ToolFinished("decision-forge.read_adr", true, `read "One"`, "", nil, nil)

	observer.mu.Lock()
	record := observer.tools[0]
	observer.mu.Unlock()
	if record.DurationMs <= 0 {
		t.Errorf("duration = %d, want a positive duration", record.DurationMs)
	}
	if record.StartedAt.IsZero() || record.FinishedAt.IsZero() {
		t.Errorf("timing = %v / %v, want start and finish", record.StartedAt, record.FinishedAt)
	}
	<-events
	finished := <-events
	if finished.DurationMs <= 0 {
		t.Errorf("event duration = %d, want a positive duration", finished.DurationMs)
	}
}

func TestContextUsageEventCarriesTokensAndEstimateFlag(t *testing.T) {
	t.Parallel()
	events := make(chan Event, 1)
	observer := &streamObserver{events: events, ctx: context.Background()}
	observer.ContextUsage(12_345, 128_000, true)
	event := <-events
	if event.Type != EventContextUsage || event.UsedTokens != 12_345 || event.LimitTokens != 128_000 || !event.Estimated {
		t.Fatalf("event = %+v, want the context usage payload", event)
	}
	encoded, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("marshal event: %v", err)
	}
	for _, want := range []string{`"type":"context.usage"`, `"usedTokens":12345`, `"limitTokens":128000`, `"estimated":true`} {
		if !strings.Contains(string(encoded), want) {
			t.Errorf("event JSON missing %s: %s", want, encoded)
		}
	}
}

func TestObserverKeepsTextAndToolsInEventOrder(t *testing.T) {
	t.Parallel()
	events := make(chan Event, 8)
	observer := &streamObserver{events: events, ctx: context.Background()}

	observer.MessageDelta("before ")
	observer.ToolStarted("decision-forge.read_adr", "reference=one")
	observer.ToolFinished("decision-forge.read_adr", true, `read "One"`, "", nil, nil)
	observer.MessageDelta("after")

	observer.mu.Lock()
	parts := append([]TurnPart(nil), observer.parts...)
	observer.mu.Unlock()
	if len(parts) != 3 {
		t.Fatalf("parts = %+v, want text, tool, text", parts)
	}
	if parts[0].Kind != TurnPartText || parts[0].Text != "before " {
		t.Errorf("part 0 = %+v, want the leading text", parts[0])
	}
	if parts[1].Kind != TurnPartTool || parts[1].Tool == nil || parts[1].Tool.Summary != `read "One"` {
		t.Errorf("part 1 = %+v, want the finished tool", parts[1])
	}
	if parts[2].Kind != TurnPartText || parts[2].Text != "after" {
		t.Errorf("part 2 = %+v, want the trailing text", parts[2])
	}
}

// TestToolFailureSeparatesLabelFromDetail pins the observer contract behind
// the failed-tool chip: the argument recap stays in the summary so the chip
// keeps a readable label, and the failure detail travels in its own field
// instead of being hidden from the client.
func TestToolFailureSeparatesLabelFromDetail(t *testing.T) {
	t.Parallel()
	events := make(chan Event, 4)
	observer := &streamObserver{events: events, ctx: context.Background()}

	observer.ToolStarted("decision-forge.read_adr", "reference=adr://missing")
	observer.ToolFinished("decision-forge.read_adr", false, `resolve ADR "adr://missing": no ADR with UUID prefix "missing"`, "", nil, nil)

	started := <-events
	finished := <-events
	if started.Type != EventToolStarted || started.ToolSummary != "reference=adr://missing" {
		t.Fatalf("started event = %+v, want the argument recap", started)
	}
	if finished.Type != EventToolFinished || finished.ToolOK {
		t.Fatalf("finished event = %+v, want a failed tool", finished)
	}
	if finished.ToolSummary != "reference=adr://missing" {
		t.Errorf("finished summary = %q, want the argument recap", finished.ToolSummary)
	}
	wantDetail := `resolve ADR "adr://missing": no ADR with UUID prefix "missing"`
	if finished.ToolError != wantDetail {
		t.Errorf("finished error = %q, want %q", finished.ToolError, wantDetail)
	}

	observer.mu.Lock()
	records := append([]*TurnTool(nil), observer.tools...)
	observer.mu.Unlock()
	if len(records) != 1 {
		t.Fatalf("records = %d, want 1", len(records))
	}
	record := records[0]
	if record.OK || record.Error != wantDetail || record.Summary != "reference=adr://missing" {
		t.Errorf("record = %+v, want the failure detail separated from the label", record)
	}
	if record.Results != nil {
		t.Errorf("results = %+v, want none for a failed tool", record.Results)
	}
}
