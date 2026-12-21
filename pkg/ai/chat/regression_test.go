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

func chatTestConfig(t *testing.T) *config.Config {
	t.Helper()
	root := t.TempDir()
	cfg, err := config.Parse([]byte("version: 1\nadr_dir: docs/adr\n"), root)
	if err != nil {
		t.Fatalf("parse config: %v", err)
	}
	cfg.AIEnabled = true
	cfg.AICostCapUSD = 0
	cfg.AIRunTimeoutSeconds = 0
	return cfg
}

func fakeChatProvider(t *testing.T) provider.Provider {
	t.Helper()
	dir := t.TempDir()
	encoded, err := json.Marshal(map[string]any{"finalText": "done"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fallback.json"), encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	return fake.MustNew(dir)
}

type capturingChatProvider struct {
	inner     provider.Provider
	mu        sync.Mutex
	requests  [][]provider.Message
	sessions  []string
	streamErr error
}

func (p *capturingChatProvider) StreamChat(ctx context.Context, request provider.ChatRequest) (provider.Stream, error) {
	p.mu.Lock()
	p.requests = append(p.requests, append([]provider.Message(nil), request.Messages...))
	p.sessions = append(p.sessions, request.SessionID)
	p.mu.Unlock()
	if p.streamErr != nil {
		return nil, p.streamErr
	}
	return p.inner.StreamChat(ctx, request)
}

func (p *capturingChatProvider) CompleteChat(ctx context.Context, model string, messages []provider.Message, jsonResponseFormat bool) (string, provider.Usage, error) {
	return p.inner.CompleteChat(ctx, model, messages, jsonResponseFormat)
}

func (p *capturingChatProvider) PricePerToken(string) (float64, float64, bool) {
	return 0, 0, true
}

func TestChatSendsTheCurrentUserMessageExactlyOnce(t *testing.T) {
	root := t.TempDir()
	cfg := chatTestConfig(t)
	capture := &capturingChatProvider{inner: fakeChatProvider(t)}
	service := NewService(root,
		func(context.Context) (provider.Provider, provider.Pricer, *config.Config, error) {
			return capture, nil, cfg, nil
		},
		func(tools.RunInfo) (agent.Registry, error) { return emptyRegistry{}, nil },
		changes.NewStore(root), nil,
	)

	for _, message := range []string{"first-unique", "second-unique"} {
		events, err := service.Chat(context.Background(), message, nil)
		if err != nil {
			t.Fatalf("Chat(%q): %v", message, err)
		}
		drain(t, events)
	}
	capture.mu.Lock()
	requests := append([][]provider.Message(nil), capture.requests...)
	capture.mu.Unlock()
	if len(requests) != 2 {
		t.Fatalf("provider requests = %d, want 2", len(requests))
	}
	second := requests[1]
	countSecond := 0
	countFirst := 0
	for _, message := range second {
		switch {
		case message.Role == provider.RoleUser && message.Content == "second-unique":
			countSecond++
		case message.Role == provider.RoleUser && message.Content == "first-unique":
			countFirst++
		}
	}
	if countSecond != 1 {
		t.Fatalf("second-unique user turns = %d in request %+v, want exactly one", countSecond, second)
	}
	if countFirst != 1 {
		t.Fatalf("first-unique user turns = %d in request %+v, want history preserved once", countFirst, second)
	}
	last := second[len(second)-1]
	if last.Role != provider.RoleUser || last.Content != "second-unique" {
		t.Fatalf("trailing message = %+v, want the current user turn once", last)
	}
}

type chatAttemptStream struct {
	events []provider.StreamEvent
	err    error
	index  int
}

func (s *chatAttemptStream) Next() (provider.StreamEvent, error) {
	if s.index >= len(s.events) {
		if s.err != nil {
			return provider.StreamEvent{}, s.err
		}
		return provider.StreamEvent{}, provider.ErrStreamEnd
	}
	event := s.events[s.index]
	s.index++
	return event, nil
}

func (s *chatAttemptStream) Close() error { return nil }

type chatScriptedProvider struct {
	attempts    [][]provider.StreamEvent
	attemptErrs []error
	calls       int
}

func (p *chatScriptedProvider) StreamChat(context.Context, provider.ChatRequest) (provider.Stream, error) {
	index := p.calls
	p.calls++
	var err error
	if index < len(p.attemptErrs) {
		err = p.attemptErrs[index]
	}
	var events []provider.StreamEvent
	if index < len(p.attempts) {
		events = p.attempts[index]
	}
	return &chatAttemptStream{events: events, err: err}, nil
}

func (p *chatScriptedProvider) CompleteChat(context.Context, string, []provider.Message, bool) (string, provider.Usage, error) {
	return "", provider.Usage{}, errors.New("not used")
}

func (p *chatScriptedProvider) PricePerToken(string) (float64, float64, bool) { return 0, 0, true }

func runChatWithProvider(t *testing.T, prov provider.Provider) ([]Event, []Turn) {
	t.Helper()
	root := t.TempDir()
	cfg := chatTestConfig(t)
	service := NewService(root,
		func(context.Context) (provider.Provider, provider.Pricer, *config.Config, error) {
			return prov, nil, cfg, nil
		},
		func(tools.RunInfo) (agent.Registry, error) { return emptyRegistry{}, nil },
		changes.NewStore(root), nil,
	)
	events, err := service.Chat(context.Background(), "hello", nil)
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	var collected []Event
	deadline := time.After(15 * time.Second)
	for {
		select {
		case event, open := <-events:
			if !open {
				turns, err := service.History()
				if err != nil {
					t.Fatalf("History: %v", err)
				}
				return collected, turns
			}
			collected = append(collected, event)
		case <-deadline:
			t.Fatal("chat run did not finish")
		}
	}
}

func TestChatStreamFailureAfterPartialTextDoesNotDuplicateOrPersistCleanAnswer(t *testing.T) {
	prov := &chatScriptedProvider{
		attempts: [][]provider.StreamEvent{
			{{Kind: provider.EventTextDelta, TextDelta: "partial"}},
			{{Kind: provider.EventTextDelta, TextDelta: "complete"}, {Kind: provider.EventFinish, FinishReason: provider.FinishStop}},
		},
		attemptErrs: []error{&provider.StreamError{Retryable: true, Message: "connection reset"}},
	}
	events, turns := runChatWithProvider(t, prov)
	if prov.calls != 1 {
		t.Fatalf("stream attempts = %d, want no retry after partial text reached the UI", prov.calls)
	}
	var deltas []string
	finished := false
	for _, event := range events {
		switch event.Type {
		case EventMessageDelta:
			deltas = append(deltas, event.Delta)
		case EventRunFinished:
			finished = true
		}
	}
	if got := strings.Join(deltas, ""); got != "partial" {
		t.Fatalf("streamed deltas = %q, want partial text once", got)
	}
	if finished {
		t.Fatal("run.finished emitted for a failed partial stream")
	}
	var assistant *Turn
	for i := range turns {
		if turns[i].Role == "assistant" {
			assistant = &turns[i]
		}
	}
	if assistant == nil {
		t.Fatal("assistant turn was not persisted")
	}
	if assistant.Content != "partial" || strings.Contains(assistant.Content, "complete") {
		t.Fatalf("persisted content = %q, want the partial text once", assistant.Content)
	}
	if assistant.Error == nil || assistant.Error.Code != agent.ErrCodeProviderError {
		t.Fatalf("persisted error = %+v, want provider_error (not a clean success)", assistant.Error)
	}
}

func TestChatStreamWithoutFinishReasonIsNotPersistedClean(t *testing.T) {
	prov := &chatScriptedProvider{
		attempts: [][]provider.StreamEvent{
			{{Kind: provider.EventTextDelta, TextDelta: "truncated"}},
		},
	}
	events, turns := runChatWithProvider(t, prov)
	if prov.calls != 1 {
		t.Fatalf("stream attempts = %d, want no retry after partial text reached the UI", prov.calls)
	}
	for _, event := range events {
		if event.Type == EventRunFinished {
			t.Fatal("run.finished emitted for a stream that ended without a finish reason")
		}
	}
	var assistant *Turn
	for i := range turns {
		if turns[i].Role == "assistant" {
			assistant = &turns[i]
		}
	}
	if assistant == nil || assistant.Error == nil {
		t.Fatalf("assistant turn = %+v, want an error-marked turn", assistant)
	}
	if assistant.Content != "truncated" {
		t.Fatalf("persisted content = %q, want the partial text", assistant.Content)
	}
}
