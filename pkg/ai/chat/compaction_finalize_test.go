package chat

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/ai/agent"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	"github.com/romankreisel/decision-forge/pkg/ai/provider/fake"
	"github.com/romankreisel/decision-forge/pkg/ai/tools"
	"github.com/romankreisel/decision-forge/pkg/changes"
	"github.com/romankreisel/decision-forge/pkg/config"
)

type compactionUsageProvider struct {
	provider.Provider
	usage    provider.Usage
	streamed int
}

func (p *compactionUsageProvider) CompleteChat(context.Context, string, []provider.Message, bool) (string, provider.Usage, error) {
	return "compacted summary", p.usage, nil
}

func (p *compactionUsageProvider) StreamChat(ctx context.Context, req provider.ChatRequest) (provider.Stream, error) {
	p.streamed++
	return p.Provider.StreamChat(ctx, req)
}

func (p *compactionUsageProvider) PricePerToken(string) (float64, float64, bool) {
	return 1, 1, true
}

func TestCompactionUsageCountsTowardRunAccountingAndCostCap(t *testing.T) {
	root := t.TempDir()
	cfg := chatTestConfig(t)
	cfg.AIRunTimeoutSeconds = 0
	scriptDir := t.TempDir()
	encoded, _ := json.Marshal(map[string]any{
		"finalText": "done",
		"usage":     map[string]any{"promptTokens": 5, "completionTokens": 5, "totalTokens": 10},
	})
	if err := os.WriteFile(filepath.Join(scriptDir, "fallback.json"), encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	prov := &compactionUsageProvider{
		Provider: fake.MustNew(scriptDir),
		usage:    provider.Usage{PromptTokens: 100, CompletionTokens: 50, TotalTokens: 150},
	}
	service := NewService(root,
		func(context.Context) (provider.Provider, provider.Pricer, *config.Config, error) {
			return prov, prov, cfg, nil
		},
		func(tools.RunInfo) (agent.Registry, error) { return emptyRegistry{}, nil },
		changes.NewStore(root), nil,
	)
	writeTranscriptTurns(t, service, CompactionTriggerTurns+1)

	events, err := service.Chat(context.Background(), "hello", nil)
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	var terminal *Event
	for event := range events {
		if event.Type == EventRunFinished || event.Type == EventRunError {
			eventCopy := event
			terminal = &eventCopy
		}
	}
	if terminal == nil || terminal.Type != EventRunFinished {
		t.Fatalf("terminal = %+v, want run.finished", terminal)
	}
	if terminal.Usage.TotalTokens != 160 || terminal.Usage.PromptTokens != 105 || terminal.Usage.CompletionTokens != 55 {
		t.Fatalf("finished usage = %+v, want compaction plus stream usage", terminal.Usage)
	}
	if terminal.CostUSD != 160 {
		t.Fatalf("finished cost = %v, want compaction plus stream cost 160", terminal.CostUSD)
	}

	// A cap below the compaction cost fails the run before any stream call.
	cfg.AICostCapUSD = 10
	serviceCap := NewService(root,
		func(context.Context) (provider.Provider, provider.Pricer, *config.Config, error) {
			return prov, prov, cfg, nil
		},
		func(tools.RunInfo) (agent.Registry, error) { return emptyRegistry{}, nil },
		changes.NewStore(root), nil,
	)
	writeTranscriptTurns(t, serviceCap, CompactionTriggerTurns+1)
	beforeStreams := prov.streamed
	events, err = serviceCap.Chat(context.Background(), "hello again", nil)
	if err != nil {
		t.Fatalf("Chat capped: %v", err)
	}
	terminal = nil
	for event := range events {
		if event.Type == EventRunFinished || event.Type == EventRunError {
			eventCopy := event
			terminal = &eventCopy
		}
	}
	if terminal == nil || terminal.Type != EventRunError || terminal.Error == nil || terminal.Error.Code != agent.ErrCodeBudgetExceeded {
		t.Fatalf("terminal = %+v, want budget_exceeded before streaming", terminal)
	}
	if prov.streamed != beforeStreams {
		t.Fatalf("stream calls = %d, want none after compaction exceeded the cap", prov.streamed-beforeStreams)
	}
}

type blockingChatProvider struct {
	started chan struct{}
	release chan struct{}
}

func (p *blockingChatProvider) StreamChat(context.Context, provider.ChatRequest) (provider.Stream, error) {
	close(p.started)
	<-p.release
	return &chatAttemptStream{events: []provider.StreamEvent{{Kind: provider.EventFinish, FinishReason: provider.FinishStop}}}, nil
}

func (p *blockingChatProvider) CompleteChat(context.Context, string, []provider.Message, bool) (string, provider.Usage, error) {
	return "", provider.Usage{}, nil
}

func (p *blockingChatProvider) PricePerToken(string) (float64, float64, bool) { return 0, 0, true }

func TestFinalizePersistenceFailureBecomesTerminalError(t *testing.T) {
	root := t.TempDir()
	cfg := chatTestConfig(t)
	prov := &blockingChatProvider{started: make(chan struct{}), release: make(chan struct{})}
	service := NewService(root,
		func(context.Context) (provider.Provider, provider.Pricer, *config.Config, error) {
			return prov, prov, cfg, nil
		},
		func(tools.RunInfo) (agent.Registry, error) { return emptyRegistry{}, nil },
		changes.NewStore(root), nil,
	)
	events, err := service.Chat(context.Background(), "hello", nil)
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	<-prov.started
	transcript := service.transcriptPath()
	if err := os.Remove(transcript); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(transcript, 0o755); err != nil {
		t.Fatal(err)
	}
	close(prov.release)

	var terminal *Event
	for event := range events {
		if event.Type == EventRunFinished || event.Type == EventRunError {
			eventCopy := event
			terminal = &eventCopy
		}
	}
	if terminal == nil || terminal.Type != EventRunError || terminal.Error == nil {
		t.Fatalf("terminal = %+v, want run.error", terminal)
	}
	if !strings.Contains(terminal.Error.Message, "persist chat turn") {
		t.Fatalf("terminal error = %+v, want persistence failure", terminal.Error)
	}
}
