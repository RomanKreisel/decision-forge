package opencode

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/ai/opencode"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
)

func TestStreamChatSendsSessionAndNormalizesEvents(t *testing.T) {
	var session string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/openai/v1/chat/completions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		session = r.Header.Get("x-opencode-session")
		if got := r.Header.Get("User-Agent"); !strings.HasPrefix(got, "decision-forge/") {
			t.Errorf("user-agent = %q", got)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"Hi\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call-1\",\"function\":{\"name\":\"read_adr\",\"arguments\":\"{}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()

	client := opencode.New(opencode.PlanGo, opencode.WithBaseURL(server.URL), opencode.WithHTTPClient(server.Client()), opencode.WithAPIKey("key"))
	adapter := New(client)
	adapter.SetSessionID("ses_abc")

	stream, err := adapter.StreamChat(context.Background(), provider.ChatRequest{
		Model:    "gpt-6-luna",
		Messages: []provider.Message{{Role: provider.RoleUser, Content: "read"}},
	})
	if err != nil {
		t.Fatalf("StreamChat: %v", err)
	}
	defer stream.Close()
	if session != "ses_abc" {
		t.Errorf("session header = %q", session)
	}
	event, err := stream.Next()
	if err != nil || event.Kind != provider.EventTextDelta || event.TextDelta != "Hi" {
		t.Fatalf("first event = %+v, err = %v", event, err)
	}
	event, err = stream.Next()
	if err != nil || event.Kind != provider.EventToolCall || event.ToolCall.Name != "read_adr" || event.ToolCall.ID != "call-1" {
		t.Fatalf("tool event = %+v, err = %v", event, err)
	}
	event, err = stream.Next()
	if err != nil || event.Kind != provider.EventFinish || event.FinishReason != provider.FinishToolCall {
		t.Fatalf("finish event = %+v, err = %v", event, err)
	}
}

func TestEmbeddingsOmitSessionAndCompleteChatUsesIt(t *testing.T) {
	var chatSession, embeddingSession string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/openai/v1/embeddings":
			embeddingSession = r.Header.Get("x-opencode-session")
			_, _ = w.Write([]byte(`{"data":[{"embedding":[0.5]}]}`))
		case "/openai/v1/chat/completions":
			chatSession = r.Header.Get("x-opencode-session")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"OK"}}]}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	}))
	defer server.Close()

	client := opencode.New(opencode.PlanPayg, opencode.WithBaseURL(server.URL), opencode.WithHTTPClient(server.Client()), opencode.WithAPIKey("key"))
	adapter := New(client)
	adapter.SetSessionID("ses_chat")

	if _, err := adapter.Embeddings(context.Background(), "text-embedding-3-small", []string{"doc"}); err != nil {
		t.Fatalf("Embeddings: %v", err)
	}
	if _, _, err := adapter.CompleteChat(context.Background(), "gpt-6-luna", []provider.Message{{Role: provider.RoleUser, Content: "hi"}}, false); err != nil {
		t.Fatalf("CompleteChat: %v", err)
	}
	if embeddingSession != "" {
		t.Errorf("embedding request carried session %q", embeddingSession)
	}
	if chatSession != "ses_chat" {
		t.Errorf("completion request session = %q", chatSession)
	}
}

func TestStreamChatClassifiesAuthAsNonRetryable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"bad key"}`))
	}))
	defer server.Close()

	client := opencode.New(opencode.PlanGo, opencode.WithBaseURL(server.URL), opencode.WithHTTPClient(server.Client()), opencode.WithAPIKey("junk"))
	adapter := New(client)
	_, err := adapter.StreamChat(context.Background(), provider.ChatRequest{Model: "gpt-6-luna"})
	var streamErr *provider.StreamError
	if !errors.As(err, &streamErr) {
		t.Fatalf("error = %T, want provider.StreamError", err)
	}
	if streamErr.StatusCode != http.StatusUnauthorized || streamErr.Retryable {
		t.Errorf("error = %+v, want non-retryable 401", streamErr)
	}
}

func TestCatalogMarksFreeModelsUnavailable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"id":"free-chat","name":"Free","type":"chat","limit":{"context":8000},"cost":{"text":{"input":{"price":0},"output":{"price":0}}}},{"id":"gpt-6-luna","name":"Luna","type":"chat","limit":{"context":128000},"cost":{"text":{"input":{"price":2.5},"output":{"price":10}}}}]}`))
	}))
	defer server.Close()

	client := opencode.New(opencode.PlanGo, opencode.WithBaseURL(server.URL), opencode.WithHTTPClient(server.Client()))
	adapter := New(client)
	models, err := adapter.Models(context.Background(), provider.CatalogChat, "")
	if err != nil {
		t.Fatalf("Models: %v", err)
	}
	if len(models) != 2 || models[0].Available || models[0].UnavailableReason != "free_tier_only" {
		t.Errorf("models = %+v, want the free model marked unavailable", models)
	}
	in, out, ok := adapter.PricePerToken("gpt-6-luna")
	if !ok || in < 2.4e-6 || in > 2.6e-6 || out < 9.9e-6 || out > 1.01e-5 {
		t.Errorf("PricePerToken = %v, %v, %v", in, out, ok)
	}
}
