package chat

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/romankreisel/decision-forge/pkg/ai/agent"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	"github.com/romankreisel/decision-forge/pkg/ai/provider/fake"
	"github.com/romankreisel/decision-forge/pkg/ai/tools"
	"github.com/romankreisel/decision-forge/pkg/config"
)

func TestSessionIDIsStableAndRecoversFromMalformedFiles(t *testing.T) {
	service := NewService(t.TempDir(), nil, nil, nil, nil)

	first, err := service.sessionID()
	if err != nil {
		t.Fatalf("sessionID: %v", err)
	}
	second, err := service.sessionID()
	if err != nil || second != first {
		t.Fatalf("second sessionID = %q, %v; want stable %q", second, err, first)
	}
	if !validSessionID(first) {
		t.Errorf("session ID %q is not a valid ses_ id", first)
	}

	if err := os.WriteFile(service.sessionPath(), []byte("not-json"), 0o644); err != nil {
		t.Fatalf("write malformed session: %v", err)
	}
	recovered, err := service.sessionID()
	if err != nil {
		t.Fatalf("sessionID after malformed file: %v", err)
	}
	if !validSessionID(recovered) || recovered == first {
		t.Errorf("recovered ID = %q, want a fresh valid ID", recovered)
	}

	if err := service.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	rotated, err := service.sessionID()
	if err != nil || rotated == recovered {
		t.Fatalf("sessionID after Clear = %q, %v; want a new ID", rotated, err)
	}
}

type recordingProvider struct {
	provider.Provider

	mu          sync.Mutex
	setIDs      []string
	completeIDs []string
}

func (p *recordingProvider) SetSessionID(string) {
	panic("chat must use request-scoped session IDs, not mutable SetSessionID")
}

func (p *recordingProvider) PricePerToken(model string) (float64, float64, bool) {
	if pricer, ok := p.Provider.(provider.Pricer); ok {
		return pricer.PricePerToken(model)
	}
	return 0, 0, true
}

func (p *recordingProvider) StreamChat(ctx context.Context, request provider.ChatRequest) (provider.Stream, error) {
	sessionID := request.SessionID
	if sessionID == "" {
		sessionID = provider.SessionIDFromContext(ctx)
	}
	p.mu.Lock()
	p.setIDs = append(p.setIDs, sessionID)
	p.mu.Unlock()
	return p.Provider.StreamChat(ctx, request)
}

func (p *recordingProvider) CompleteChat(ctx context.Context, model string, messages []provider.Message, jsonResponseFormat bool) (string, provider.Usage, error) {
	p.mu.Lock()
	p.completeIDs = append(p.completeIDs, provider.SessionIDFromContext(ctx))
	p.mu.Unlock()
	return p.Provider.CompleteChat(ctx, model, messages, jsonResponseFormat)
}

func writeTranscriptTurns(t *testing.T, service *Service, count int) {
	t.Helper()
	if err := os.MkdirAll(service.stateDir, 0o755); err != nil {
		t.Fatalf("create state dir: %v", err)
	}
	file, err := os.Create(service.transcriptPath())
	if err != nil {
		t.Fatalf("create transcript: %v", err)
	}
	defer file.Close()
	for i := 0; i < count; i++ {
		role := "user"
		if i%2 == 1 {
			role = "assistant"
		}
		line, err := json.Marshal(Turn{Role: role, Content: "turn", Timestamp: time.Now().UTC()})
		if err != nil {
			t.Fatalf("marshal turn: %v", err)
		}
		if _, err := file.Write(append(line, '\n')); err != nil {
			t.Fatalf("write turn: %v", err)
		}
	}
}

func drain(t *testing.T, events <-chan Event) {
	t.Helper()
	deadline := time.After(15 * time.Second)
	for {
		select {
		case _, open := <-events:
			if !open {
				return
			}
		case <-deadline:
			t.Fatal("chat run did not finish")
		}
	}
}

func TestChatSetsSessionBeforeCompactionAndKeepsItAcrossRuns(t *testing.T) {
	root := t.TempDir()
	cfg, err := config.Parse([]byte("version: 1\nadr_dir: docs/adr\n"), root)
	if err != nil {
		t.Fatalf("parse config: %v", err)
	}
	cfg.AIEnabled = true
	scriptDir := t.TempDir()
	script := map[string]any{"finalText": "done"}
	encoded, _ := json.Marshal(script)
	if err := os.WriteFile(filepath.Join(scriptDir, "fallback.json"), encoded, 0o600); err != nil {
		t.Fatalf("write fake script: %v", err)
	}
	recorder := &recordingProvider{Provider: fake.MustNew(scriptDir)}
	service := NewService(root,
		func(context.Context) (provider.Provider, provider.Pricer, *config.Config, error) {
			return recorder, nil, cfg, nil
		},
		func(tools.RunInfo) (agent.Registry, error) { return emptyRegistry{}, nil },
		nil, nil,
	)
	writeTranscriptTurns(t, service, CompactionTriggerTurns+1)

	events, err := service.Chat(context.Background(), "hello", nil)
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	drain(t, events)

	first := recorder.setIDs[0]
	if !validSessionID(first) {
		t.Fatalf("set session = %q", first)
	}
	for _, id := range recorder.completeIDs {
		if id != first {
			t.Errorf("compaction used session %q, want %q", id, first)
		}
	}
	if len(recorder.completeIDs) == 0 {
		t.Fatal("compaction did not call CompleteChat")
	}

	events, err = service.Chat(context.Background(), "again", nil)
	if err != nil {
		t.Fatalf("second Chat: %v", err)
	}
	drain(t, events)
	for _, id := range recorder.setIDs[1:] {
		if id != first {
			t.Errorf("second run session = %q, want the persisted %q", id, first)
		}
	}
}

func TestChatSessionRotatesAfterClear(t *testing.T) {
	root := t.TempDir()
	cfg, err := config.Parse([]byte("version: 1\nadr_dir: docs/adr\n"), root)
	if err != nil {
		t.Fatalf("parse config: %v", err)
	}
	cfg.AIEnabled = true
	scriptDir := t.TempDir()
	encoded, _ := json.Marshal(map[string]any{"finalText": "done"})
	if err := os.WriteFile(filepath.Join(scriptDir, "fallback.json"), encoded, 0o600); err != nil {
		t.Fatalf("write fake script: %v", err)
	}
	recorder := &recordingProvider{Provider: fake.MustNew(scriptDir)}
	service := NewService(root,
		func(context.Context) (provider.Provider, provider.Pricer, *config.Config, error) {
			return recorder, nil, cfg, nil
		},
		func(tools.RunInfo) (agent.Registry, error) { return emptyRegistry{}, nil },
		nil, nil,
	)

	events, err := service.Chat(context.Background(), "hello", nil)
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	drain(t, events)
	first := recorder.setIDs[0]

	if err := service.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	events, err = service.Chat(context.Background(), "hello again", nil)
	if err != nil {
		t.Fatalf("Chat after Clear: %v", err)
	}
	drain(t, events)
	if recorder.setIDs[len(recorder.setIDs)-1] == first {
		t.Errorf("session did not rotate after Clear: %q", first)
	}
}
