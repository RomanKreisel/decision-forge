package opencode

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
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

func TestStreamChatQueuesParallelToolsUsageAndFinish(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"look\",\"tool_calls\":[{\"index\":0,\"id\":\"call-0\",\"function\":{\"name\":\"read_adr\",\"arguments\":\"{}\"}},{\"index\":1,\"id\":\"call-1\",\"function\":{\"name\":\"lint_adr\",\"arguments\":\"{}\"}}]},\"finish_reason\":\"tool_calls\"}],\"usage\":{\"prompt_tokens\":7,\"completion_tokens\":2,\"total_tokens\":9}}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()
	client := opencode.New(opencode.PlanGo, opencode.WithBaseURL(server.URL), opencode.WithHTTPClient(server.Client()), opencode.WithAPIKey("key"))
	stream, err := New(client).StreamChat(context.Background(), provider.ChatRequest{Model: "gpt-6-luna", Messages: []provider.Message{{Role: provider.RoleUser, Content: "go"}}})
	if err != nil {
		t.Fatalf("StreamChat: %v", err)
	}
	defer stream.Close()
	var events []provider.StreamEvent
	for {
		event, err := stream.Next()
		if errors.Is(err, provider.ErrStreamEnd) {
			break
		}
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		events = append(events, event)
	}
	wantKinds := []provider.StreamEventKind{provider.EventTextDelta, provider.EventToolCall, provider.EventToolCall, provider.EventUsage, provider.EventFinish}
	if len(events) != len(wantKinds) {
		t.Fatalf("events = %+v, want %v", events, wantKinds)
	}
	for i := range wantKinds {
		if events[i].Kind != wantKinds[i] {
			t.Fatalf("event %d = %q, want %q", i, events[i].Kind, wantKinds[i])
		}
	}
	if events[1].ToolCall.Name != "read_adr" || events[2].ToolCall.Name != "lint_adr" {
		t.Errorf("parallel tool calls = %+v / %+v", events[1].ToolCall, events[2].ToolCall)
	}
	if events[3].Usage.TotalTokens != 9 || events[4].FinishReason != provider.FinishToolCall {
		t.Errorf("usage/finish = %+v / %q", events[3].Usage, events[4].FinishReason)
	}
}

func TestRequestScopedSessionOverridesMutableSetter(t *testing.T) {
	var streamSession, completeSession string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/openai/v1/chat/completions" {
			t.Errorf("unexpected path %q", r.URL.Path)
			return
		}
		if r.Header.Get("x-opencode-session") == "ses_stream" {
			streamSession = "ses_stream"
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
			return
		}
		completeSession = r.Header.Get("x-opencode-session")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"OK"}}]}`))
	}))
	defer server.Close()
	client := opencode.New(opencode.PlanGo, opencode.WithBaseURL(server.URL), opencode.WithHTTPClient(server.Client()), opencode.WithAPIKey("key"))
	adapter := New(client)
	adapter.SetSessionID("ses_legacy")

	stream, err := adapter.StreamChat(context.Background(), provider.ChatRequest{
		Model: "gpt-6-luna", SessionID: "ses_stream",
		Messages: []provider.Message{{Role: provider.RoleUser, Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("StreamChat: %v", err)
	}
	_ = stream.Close()
	if streamSession != "ses_stream" {
		t.Errorf("stream session = %q, want request-scoped override", streamSession)
	}

	ctx := provider.WithSessionID(context.Background(), "ses_context")
	if _, _, err := adapter.CompleteChat(ctx, "gpt-6-luna", []provider.Message{{Role: provider.RoleUser, Content: "hi"}}, false); err != nil {
		t.Fatalf("CompleteChat: %v", err)
	}
	if completeSession != "ses_context" {
		t.Errorf("complete session = %q, want context-scoped override", completeSession)
	}
}

func TestPriceLookupFailureIsNotCachedAndContextIsHonored(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			return
		default:
		}
		if requests.Add(1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"gpt-6-luna","name":"Luna","type":"chat","limit":{"context":128000},"cost":{"text":{"input":{"price":2.5},"output":{"price":10}}}}]}`))
	}))
	defer server.Close()
	client := opencode.New(opencode.PlanGo, opencode.WithBaseURL(server.URL), opencode.WithHTTPClient(server.Client()))
	adapter := New(client)
	if _, _, ok := adapter.PricePerTokenContext(context.Background(), "gpt-6-luna"); ok {
		t.Fatal("price lookup succeeded after a catalog error")
	}
	in, out, ok := adapter.PricePerTokenContext(context.Background(), "gpt-6-luna")
	if !ok || in <= 0 || out <= 0 {
		t.Fatalf("retry price = %v, %v, %v", in, out, ok)
	}
	if requests.Load() < 2 {
		t.Fatalf("catalog requests = %d, want a retry", requests.Load())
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
