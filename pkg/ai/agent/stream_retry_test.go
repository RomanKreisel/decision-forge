package agent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/romankreisel/decision-forge/pkg/ai/provider"
)

type scriptedStream struct {
	events []provider.StreamEvent
	err    error
	index  int
	closed bool
}

func (s *scriptedStream) Next() (provider.StreamEvent, error) {
	if s.closed || s.index >= len(s.events) {
		if s.err != nil {
			return provider.StreamEvent{}, s.err
		}
		return provider.StreamEvent{}, provider.ErrStreamEnd
	}
	event := s.events[s.index]
	s.index++
	return event, nil
}

func (s *scriptedStream) Close() error {
	s.closed = true
	return nil
}

type scriptedProvider struct {
	attempts    [][]provider.StreamEvent
	attemptErrs []error
	streamCalls int
}

func (p *scriptedProvider) StreamChat(context.Context, provider.ChatRequest) (provider.Stream, error) {
	index := p.streamCalls
	p.streamCalls++
	if index >= len(p.attempts) {
		return &scriptedStream{}, nil
	}
	var err error
	if index < len(p.attemptErrs) {
		err = p.attemptErrs[index]
	}
	return &scriptedStream{events: append([]provider.StreamEvent(nil), p.attempts[index]...), err: err}, nil
}

func (p *scriptedProvider) CompleteChat(context.Context, string, []provider.Message, bool) (string, provider.Usage, error) {
	return "", provider.Usage{}, errors.New("not used")
}

type retryObserver struct {
	deltas     []string
	finished   int
	usage      provider.Usage
	cost       float64
	errorCode  string
	errorText  string
	contextUse []int
}

func (o *retryObserver) RunStarted(string) {}
func (o *retryObserver) MessageDelta(text string) {
	o.deltas = append(o.deltas, text)
}
func (o *retryObserver) ToolStarted(string, string) {}
func (o *retryObserver) ToolFinished(string, bool, string, string, []ResultItem, *ToolTarget) {
}
func (o *retryObserver) ContextUsage(usedTokens, _ int, _ bool) {
	o.contextUse = append(o.contextUse, usedTokens)
}
func (o *retryObserver) RunFinished(usage provider.Usage, costUSD float64) {
	o.finished++
	o.usage = usage
	o.cost = costUSD
}
func (o *retryObserver) RunError(code, message string) {
	o.errorCode = code
	o.errorText = message
}

type contextPricer struct {
	calls   int
	model   string
	keySeen bool
}
type pricingCtxKey struct{}

func (p *contextPricer) PricePerToken(string) (float64, float64, bool) {
	panic("context-aware pricer should be preferred")
}

func (p *contextPricer) PricePerTokenContext(ctx context.Context, model string) (float64, float64, bool) {
	p.calls++
	p.model = model
	p.keySeen = ctx.Value(pricingCtxKey{}) == "yes"
	return 0, 0, true
}

func TestStreamRetryAccountsFailedAttemptUsageWithoutDuplicatingOutput(t *testing.T) {
	prov := &scriptedProvider{
		attempts: [][]provider.StreamEvent{
			{{Kind: provider.EventUsage, Usage: provider.Usage{PromptTokens: 100, TotalTokens: 100}}},
			{
				{Kind: provider.EventTextDelta, TextDelta: "final answer"},
				{Kind: provider.EventFinish, FinishReason: provider.FinishStop},
				{Kind: provider.EventUsage, Usage: provider.Usage{PromptTokens: 200, CompletionTokens: 50, TotalTokens: 250}},
			},
		},
		attemptErrs: []error{&provider.StreamError{Retryable: true, Message: "rate limited"}},
	}
	loop := New(prov, stubRegistry{tool: stubTool{name: "stub.list", calls: new(int)}}, stubPricer{ok: true})
	loop.sleep = func(context.Context, time.Duration) error { return nil }
	obs := &retryObserver{}

	err := loop.Run(context.Background(), RunOptions{
		Model:    "model",
		Messages: []provider.Message{{Role: provider.RoleUser, Content: "hello"}},
	}, obs)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if prov.streamCalls != 2 {
		t.Fatalf("stream calls = %d, want the failed pre-output attempt retried", prov.streamCalls)
	}
	if got := strings.Join(obs.deltas, ""); got != "final answer" {
		t.Fatalf("deltas = %q, want only the successful attempt text", got)
	}
	if obs.finished != 1 || obs.errorCode != "" {
		t.Fatalf("finished=%d error=%q/%q, want a clean finish", obs.finished, obs.errorCode, obs.errorText)
	}
	if obs.usage.PromptTokens != 300 || obs.usage.CompletionTokens != 50 || obs.usage.TotalTokens != 350 {
		t.Fatalf("reported usage = %+v, want failed-attempt tokens included", obs.usage)
	}
}

func TestStreamRetryDoesNotDuplicateEmittedPartialText(t *testing.T) {
	prov := &scriptedProvider{
		attempts: [][]provider.StreamEvent{
			{{Kind: provider.EventTextDelta, TextDelta: "partial"}},
			{
				{Kind: provider.EventTextDelta, TextDelta: "complete"},
				{Kind: provider.EventFinish, FinishReason: provider.FinishStop},
			},
		},
		attemptErrs: []error{&provider.StreamError{Retryable: true, Message: "connection reset"}},
	}
	loop := New(prov, stubRegistry{tool: stubTool{name: "stub.list", calls: new(int)}}, nil)
	loop.sleep = func(context.Context, time.Duration) error { return nil }
	obs := &retryObserver{}

	err := loop.Run(context.Background(), RunOptions{
		Model:    "model",
		Messages: []provider.Message{{Role: provider.RoleUser, Content: "hello"}},
	}, obs)
	if err == nil {
		t.Fatal("Run succeeded after a partial stream failed; want an error, not a duplicated answer")
	}
	if prov.streamCalls != 1 {
		t.Fatalf("stream calls = %d, want no retry after text reached the observer", prov.streamCalls)
	}
	if got := strings.Join(obs.deltas, ""); got != "partial" {
		t.Fatalf("deltas = %q, want the partial text once and no retry copy", got)
	}
	if obs.finished != 0 || obs.errorCode != ErrCodeProviderError {
		t.Fatalf("finished=%d error=%q, want provider_error and no RunFinished", obs.finished, obs.errorCode)
	}
}

func TestStreamEndingWithoutFinishIsNotACleanSuccess(t *testing.T) {
	prov := &scriptedProvider{attempts: [][]provider.StreamEvent{
		{{Kind: provider.EventTextDelta, TextDelta: "cut off"}},
	}}
	loop := New(prov, stubRegistry{tool: stubTool{name: "stub.list", calls: new(int)}}, nil)
	obs := &retryObserver{}
	err := loop.Run(context.Background(), RunOptions{
		Model:    "model",
		Messages: []provider.Message{{Role: provider.RoleUser, Content: "hello"}},
	}, obs)
	if err == nil {
		t.Fatal("Run succeeded without a finish reason")
	}
	if obs.finished != 0 || obs.errorCode != ErrCodeProviderError {
		t.Fatalf("finished=%d error=%q, want provider_error", obs.finished, obs.errorCode)
	}
	if !strings.Contains(obs.errorText, "finish") {
		t.Fatalf("error = %q, want an incomplete-stream message", obs.errorText)
	}
}

func TestCostCapFailsClosedWhenPriceIsUnknown(t *testing.T) {
	prov := &scriptedProvider{}
	loop := New(prov, stubRegistry{tool: stubTool{name: "stub.list", calls: new(int)}}, stubPricer{ok: false})
	obs := &retryObserver{}
	err := loop.Run(context.Background(), RunOptions{
		Model:    "unpriced-model",
		Messages: []provider.Message{{Role: provider.RoleUser, Content: "hello"}},
		Limits:   Limits{CostCapUSD: 0.01},
	}, obs)
	if err == nil {
		t.Fatal("Run succeeded with a cost cap and unknown pricing")
	}
	if prov.streamCalls != 0 {
		t.Fatalf("stream calls = %d, want the run refused before any provider request", prov.streamCalls)
	}
	if obs.errorCode != ErrCodeBudgetExceeded {
		t.Fatalf("error code = %q, want %q", obs.errorCode, ErrCodeBudgetExceeded)
	}
	if !strings.Contains(obs.errorText, "pricing") || !strings.Contains(obs.errorText, "unpriced-model") {
		t.Fatalf("error = %q, want the model and pricing reason", obs.errorText)
	}
}

func TestCostCapChargesEstimatedPromptTokensWhenUsageIsOmitted(t *testing.T) {
	prov := &scriptedProvider{attempts: [][]provider.StreamEvent{{
		{Kind: provider.EventTextDelta, TextDelta: "answer"},
		{Kind: provider.EventFinish, FinishReason: provider.FinishStop},
	}}}
	loop := New(prov, stubRegistry{tool: stubTool{name: "stub.list", calls: new(int)}}, stubPricer{input: 1, output: 1, ok: true})
	obs := &retryObserver{}
	err := loop.Run(context.Background(), RunOptions{
		Model:    "priced-model",
		Messages: []provider.Message{{Role: provider.RoleUser, Content: "hello there, estimate my prompt tokens"}},
		Limits:   Limits{CostCapUSD: 0.0000001},
	}, obs)
	if err == nil {
		t.Fatal("Run succeeded despite estimated prompt cost exceeding the cap")
	}
	if obs.errorCode != ErrCodeBudgetExceeded {
		t.Fatalf("error code = %q, want budget_exceeded (estimated prompt tokens must be charged)", obs.errorCode)
	}
}

func TestUsageCollectorFailsClosedWhenCappedUsageIsUnpriced(t *testing.T) {
	collector := NewUsageCollector(0.5)
	collector.Add(provider.Usage{PromptTokens: 10, TotalTokens: 10}, 0, 0, false)
	if !collector.Exceeded() || !collector.Unpriced() {
		t.Fatal("capped usage collector silently accepted unpriced tokens")
	}
	uncapped := NewUsageCollector(0)
	uncapped.Add(provider.Usage{PromptTokens: 10, TotalTokens: 10}, 0, 0, false)
	if uncapped.Exceeded() {
		t.Fatal("uncapped collector tripped on unpriced tokens")
	}
}

func TestRunPassesContextToContextPricer(t *testing.T) {
	prov := &scriptedProvider{attempts: [][]provider.StreamEvent{{
		{Kind: provider.EventFinish, FinishReason: provider.FinishStop},
		{Kind: provider.EventUsage, Usage: provider.Usage{PromptTokens: 1, TotalTokens: 1}},
	}}}
	pricer := &contextPricer{}
	loop := New(prov, stubRegistry{tool: stubTool{name: "stub.list", calls: new(int)}}, pricer)
	ctx := context.WithValue(context.Background(), pricingCtxKey{}, "yes")
	if err := loop.Run(ctx, RunOptions{Model: "ctx-model", Messages: []provider.Message{{Role: provider.RoleUser, Content: "hi"}}}, &retryObserver{}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if pricer.calls != 1 || pricer.model != "ctx-model" || !pricer.keySeen {
		t.Fatalf("context pricer calls=%d model=%q keySeen=%v, want one context-aware lookup", pricer.calls, pricer.model, pricer.keySeen)
	}
}

type usageRecordingTool struct {
	name  string
	calls *int
	model string
	usage provider.Usage
}

func (t usageRecordingTool) Name() string        { return t.name }
func (t usageRecordingTool) Description() string { return "reports nested provider usage" }
func (t usageRecordingTool) Parameters() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{}}`)
}

func (t usageRecordingTool) Run(ctx context.Context, _ string) (ToolResult, error) {
	*t.calls++
	RecordUsage(ctx, t.model, t.usage)
	return ToolResult{Content: "ok", Summary: "used provider"}, nil
}

func TestToolTriggeredUsageIsChargedToRunUsage(t *testing.T) {
	prov := &scriptedProvider{attempts: [][]provider.StreamEvent{
		{
			{Kind: provider.EventToolCall, ToolCall: provider.ToolCallDelta{Index: 0, ID: "c1", Name: "stub.summarize", ArgumentsDelta: "{}"}},
			{Kind: provider.EventFinish, FinishReason: provider.FinishToolCall},
			{Kind: provider.EventUsage, Usage: provider.Usage{PromptTokens: 10, TotalTokens: 10}},
		},
		{
			{Kind: provider.EventFinish, FinishReason: provider.FinishStop},
			{Kind: provider.EventUsage, Usage: provider.Usage{PromptTokens: 5, CompletionTokens: 2, TotalTokens: 7}},
		},
	}}
	calls := 0
	tool := usageRecordingTool{
		name: "stub.summarize", calls: &calls, model: "summary-model",
		usage: provider.Usage{PromptTokens: 100, CompletionTokens: 20, TotalTokens: 120},
	}
	loop := New(prov, stubRegistry{tool: tool}, stubPricer{input: 0.001, output: 0.002, ok: true})
	obs := &retryObserver{}
	err := loop.Run(context.Background(), RunOptions{
		Model:    "chat-model",
		Messages: []provider.Message{{Role: provider.RoleUser, Content: "enrich"}},
	}, obs)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if obs.finished != 1 {
		t.Fatalf("finished = %d, want 1", obs.finished)
	}
	if obs.usage.PromptTokens != 115 || obs.usage.CompletionTokens != 22 || obs.usage.TotalTokens != 137 {
		t.Fatalf("run usage = %+v, want the stream plus tool-triggered usage", obs.usage)
	}
	if obs.cost <= 0 {
		t.Fatalf("cost = %v, want tool-triggered usage priced", obs.cost)
	}
}

func TestToolTriggeredUsageTripsCostCap(t *testing.T) {
	prov := &scriptedProvider{attempts: [][]provider.StreamEvent{{
		{Kind: provider.EventToolCall, ToolCall: provider.ToolCallDelta{Index: 0, ID: "c1", Name: "stub.summarize", ArgumentsDelta: "{}"}},
		{Kind: provider.EventFinish, FinishReason: provider.FinishToolCall},
		{Kind: provider.EventUsage, Usage: provider.Usage{PromptTokens: 1, TotalTokens: 1}},
	}}}
	calls := 0
	tool := usageRecordingTool{
		name: "stub.summarize", calls: &calls, model: "summary-model",
		usage: provider.Usage{PromptTokens: 1000, TotalTokens: 1000},
	}
	loop := New(prov, stubRegistry{tool: tool}, perModelPricer{})
	obs := &retryObserver{}
	err := loop.Run(context.Background(), RunOptions{
		Model:    "chat-model",
		Messages: []provider.Message{{Role: provider.RoleUser, Content: "enrich"}},
		Limits:   Limits{CostCapUSD: 0.5},
	}, obs)
	if err == nil {
		t.Fatal("Run succeeded despite tool-triggered usage exceeding the cap")
	}
	if obs.errorCode != ErrCodeBudgetExceeded {
		t.Fatalf("error code = %q, want budget_exceeded", obs.errorCode)
	}
	if prov.streamCalls != 1 {
		t.Fatalf("stream calls = %d, want the run to stop before the next model round", prov.streamCalls)
	}
}

// perModelPricer prices the chat model cheaply and the summary model highly,
// so cap enforcement is exercised on the nested tool call.
type perModelPricer struct{}

func (perModelPricer) PricePerToken(model string) (float64, float64, bool) {
	if model == "summary-model" {
		return 1, 0, true
	}
	return 0.001, 0, true
}
