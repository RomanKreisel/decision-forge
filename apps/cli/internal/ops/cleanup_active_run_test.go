package ops

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestCleanupRejectsChatStateDuringActiveRun(t *testing.T) {
	scripts := t.TempDir()
	writeFakeScript(t, scripts, "fallback.json", map[string]any{
		"steps":       []map[string]any{{"text": "streaming"}},
		"finalText":   "done",
		"stepDelayMs": 500,
	})
	t.Setenv(fakeScriptsEnv, scripts)
	ps := newProjectServer(t, "version: 1\nadr_dir: docs/adr\nai_provider: fake\nai_enabled: true\n")
	wiring, err := ps.handler.chatService()
	if err != nil {
		t.Fatalf("chatService: %v", err)
	}
	events, err := wiring.service.Chat(context.Background(), "slow", nil)
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	resp, body := doJSON(t, http.MethodPost, ps.srv.URL+"/api/maintenance/cleanup", map[string]any{
		"scopes": []string{"chat-state"}, "dryRun": false, "confirm": true,
	}, nil)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("cleanup during run status = %d body = %s, want 409", resp.StatusCode, body)
	}
	if _, err := os.Stat(filepath.Join(ps.root, ".decision-forge", "chat")); err != nil {
		t.Fatalf("refused cleanup removed chat state: %v", err)
	}
	for range events {
	}
}
