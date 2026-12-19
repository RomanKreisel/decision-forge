package openrouter

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/ai/openrouter"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
)

// Initial-request failures (authentication, rate limits, server errors) leave
// StreamChat with the wire client's StreamError. The adapter must convert it
// to the normalized provider.StreamError — the agent loop's error-code mapping
// (errCodeFor) keys on that type to surface HTTP 401/403 as key_rejected.
// Observed live: a stale keychain entry produced opaque "HTTP 401" runs
// classified as provider_error because the conversion only existed for
// mid-stream errors.
func TestStreamChatConvertsInitialRequestWireError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"No auth credentials found"}}`))
	}))
	defer server.Close()

	client := openrouter.NewClient("junk-key", openrouter.WithBaseURL(server.URL), openrouter.WithHTTPClient(server.Client()))
	adapter := New(client)

	stream, err := adapter.StreamChat(context.Background(), provider.ChatRequest{
		Model:    "openai/gpt-6-luna",
		Messages: []provider.Message{{Role: provider.RoleUser, Content: "ping"}},
	})
	if err == nil {
		_ = stream.Close()
		t.Fatal("StreamChat succeeded, want an error")
	}
	var streamErr *provider.StreamError
	if !errors.As(err, &streamErr) {
		t.Fatalf("StreamChat error type = %T, want *provider.StreamError", err)
	}
	if streamErr.StatusCode != http.StatusUnauthorized {
		t.Fatalf("StatusCode = %d, want %d", streamErr.StatusCode, http.StatusUnauthorized)
	}
	if streamErr.Retryable {
		t.Fatal("401 must not be retryable")
	}
}

// ContextLength is an optional provider capability; the adapter must forward
// it so the chat service can budget against the real model window.
func TestAdapterForwardsContextLength(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"vendor/chat-v1","name":"Chat One","context_length":128000,"architecture":{"input_modalities":["text"],"output_modalities":["text"]},"pricing":{"prompt":"0.000002","completion":"0.000003"}}]}`))
	}))
	defer server.Close()

	client := openrouter.NewClient("", openrouter.WithBaseURL(server.URL), openrouter.WithHTTPClient(server.Client()))
	adapter := New(client)

	if got, ok := adapter.ContextLength(context.Background(), "vendor/chat-v1"); !ok || got != 128_000 {
		t.Fatalf("ContextLength = %d, %v; want 128000, true", got, ok)
	}
	if _, ok := adapter.ContextLength(context.Background(), "missing"); ok {
		t.Fatal("unknown model reported a context length")
	}
}

// Catalog delegates to the wire client and converts string prices to per-token
// floats; every OpenRouter model is available to API clients.
func TestAdapterCatalogConvertsPrices(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"vendor/chat-v1","name":"Chat One","context_length":128000,"architecture":{"input_modalities":["text"],"output_modalities":["text"]},"pricing":{"prompt":"0.000002","completion":"0.000003"}}]}`))
	}))
	defer server.Close()

	client := openrouter.NewClient("", openrouter.WithBaseURL(server.URL), openrouter.WithHTTPClient(server.Client()))
	adapter := New(client)

	models, err := adapter.Models(context.Background(), provider.CatalogChat, "")
	if err != nil {
		t.Fatalf("Models: %v", err)
	}
	if len(models) != 1 || models[0].ID != "vendor/chat-v1" || !models[0].Available {
		t.Fatalf("models = %+v, want one available model", models)
	}
	if models[0].PromptPricePerToken != 0.000002 || models[0].CompletionPricePerToken != 0.000003 {
		t.Errorf("prices = %v/%v", models[0].PromptPricePerToken, models[0].CompletionPricePerToken)
	}
}

// Mid-stream failures must keep converting to the normalized type; the
// conversion helper is shared with the initial-request path.
func TestNormalizingStreamConvertsMidStreamWireError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("data: not-json\n\n"))
	}))
	defer server.Close()

	client := openrouter.NewClient("junk-key", openrouter.WithBaseURL(server.URL), openrouter.WithHTTPClient(server.Client()))
	adapter := New(client)

	stream, err := adapter.StreamChat(context.Background(), provider.ChatRequest{
		Model:    "openai/gpt-6-luna",
		Messages: []provider.Message{{Role: provider.RoleUser, Content: "ping"}},
	})
	if err != nil {
		t.Fatalf("StreamChat: %v", err)
	}
	defer stream.Close()
	_, err = stream.Next()
	var streamErr *provider.StreamError
	if !errors.As(err, &streamErr) {
		t.Fatalf("Next error type = %T, want *provider.StreamError", err)
	}
}

func TestNormalizingStreamQueuesParallelToolsUsageAndFinish(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"look\",\"tool_calls\":[{\"index\":0,\"id\":\"call-0\",\"function\":{\"name\":\"read_adr\",\"arguments\":\"{\\\"reference\\\":\\\"a\\\"}\"}},{\"index\":1,\"id\":\"call-1\",\"function\":{\"name\":\"lint_adr\",\"arguments\":\"{}\"}}]},\"finish_reason\":\"tool_calls\"}],\"usage\":{\"prompt_tokens\":11,\"completion_tokens\":3,\"total_tokens\":14}}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()
	adapter := New(openrouter.NewClient("key", openrouter.WithBaseURL(server.URL), openrouter.WithHTTPClient(server.Client())))
	stream, err := adapter.StreamChat(context.Background(), provider.ChatRequest{Model: "vendor/chat", Messages: []provider.Message{{Role: provider.RoleUser, Content: "go"}}})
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
		t.Fatalf("events = %+v, want kinds %v", events, wantKinds)
	}
	for i := range wantKinds {
		if events[i].Kind != wantKinds[i] {
			t.Fatalf("event %d kind = %q, want %q (%+v)", i, events[i].Kind, wantKinds[i], events)
		}
	}
	if events[0].TextDelta != "look" {
		t.Errorf("text = %q", events[0].TextDelta)
	}
	if events[1].ToolCall.Index != 0 || events[1].ToolCall.Name != "read_adr" || events[2].ToolCall.Index != 1 || events[2].ToolCall.Name != "lint_adr" {
		t.Errorf("tool calls = %+v / %+v, want both parallel calls", events[1].ToolCall, events[2].ToolCall)
	}
	if events[3].Usage.PromptTokens != 11 || events[3].Usage.CompletionTokens != 3 || events[3].Usage.TotalTokens != 14 {
		t.Errorf("usage = %+v", events[3].Usage)
	}
	if events[4].FinishReason != provider.FinishToolCall {
		t.Errorf("finish = %q", events[4].FinishReason)
	}
}

func TestNormalizingStreamRejectsTruncatedEOFButAcceptsFinishWithoutDone(t *testing.T) {
	t.Run("truncated", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n"))
		}))
		defer server.Close()
		adapter := New(openrouter.NewClient("key", openrouter.WithBaseURL(server.URL), openrouter.WithHTTPClient(server.Client())))
		stream, err := adapter.StreamChat(context.Background(), provider.ChatRequest{Model: "vendor/chat", Messages: []provider.Message{{Role: provider.RoleUser, Content: "go"}}})
		if err != nil {
			t.Fatalf("StreamChat: %v", err)
		}
		defer stream.Close()
		if event, err := stream.Next(); err != nil || event.Kind != provider.EventTextDelta {
			t.Fatalf("first event = %+v, err = %v", event, err)
		}
		_, err = stream.Next()
		var streamErr *provider.StreamError
		if !errors.As(err, &streamErr) || !streamErr.Retryable || !strings.Contains(streamErr.Message, "ended") {
			t.Fatalf("truncated stream error = %v, want a retryable StreamError", err)
		}
	})
	t.Run("finish without DONE", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"done\"},\"finish_reason\":\"stop\"}]}\n\n"))
		}))
		defer server.Close()
		adapter := New(openrouter.NewClient("key", openrouter.WithBaseURL(server.URL), openrouter.WithHTTPClient(server.Client())))
		stream, err := adapter.StreamChat(context.Background(), provider.ChatRequest{Model: "vendor/chat", Messages: []provider.Message{{Role: provider.RoleUser, Content: "go"}}})
		if err != nil {
			t.Fatalf("StreamChat: %v", err)
		}
		defer stream.Close()
		var finish string
		for {
			event, err := stream.Next()
			if errors.Is(err, provider.ErrStreamEnd) {
				break
			}
			if err != nil {
				t.Fatalf("Next: %v", err)
			}
			if event.Kind == provider.EventFinish {
				finish = event.FinishReason
			}
		}
		if finish != provider.FinishStop {
			t.Fatalf("finish = %q, want stop", finish)
		}
	})
}

func TestCompleteChatHonorsCompletionCallBudget(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"OK"}}]}`))
	}))
	defer server.Close()
	adapter := New(openrouter.NewClient("key", openrouter.WithBaseURL(server.URL), openrouter.WithHTTPClient(server.Client())))
	ctx := provider.WithCompletionCallLimit(context.Background(), 1)
	if _, _, err := adapter.CompleteChat(ctx, "vendor/chat", []provider.Message{{Role: provider.RoleUser, Content: "one"}}, false); err != nil {
		t.Fatalf("first CompleteChat: %v", err)
	}
	_, _, err := adapter.CompleteChat(ctx, "vendor/chat", []provider.Message{{Role: provider.RoleUser, Content: "two"}}, false)
	var streamErr *provider.StreamError
	if !errors.As(err, &streamErr) || !strings.Contains(streamErr.Message, "budget") {
		t.Fatalf("second CompleteChat error = %v, want a budget error", err)
	}
	if requests.Load() != 1 {
		t.Fatalf("provider requests = %d, want the budget to stop the second call", requests.Load())
	}
}

func TestPriceLookupFailureAndMissingModelAreNotCached(t *testing.T) {
	t.Run("transient failure", func(t *testing.T) {
		var requests atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if requests.Add(1) == 1 {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"id":"vendor/chat-v1","name":"Chat One","context_length":128000,"architecture":{"input_modalities":["text"],"output_modalities":["text"]},"pricing":{"prompt":"0.000002","completion":"0.000003"}}]}`))
		}))
		defer server.Close()
		adapter := New(openrouter.NewClient("", openrouter.WithBaseURL(server.URL), openrouter.WithHTTPClient(server.Client())))
		if _, _, ok := adapter.PricePerTokenContext(context.Background(), "vendor/chat-v1"); ok {
			t.Fatal("first price lookup succeeded after a catalog error")
		}
		in, out, ok := adapter.PricePerTokenContext(context.Background(), "vendor/chat-v1")
		if !ok || in != 0.000002 || out != 0.000003 {
			t.Fatalf("second price lookup = %v, %v, %v; want catalog prices", in, out, ok)
		}
		if requests.Load() < 2 {
			t.Fatalf("catalog requests = %d, want a retry", requests.Load())
		}
	})
	t.Run("model appears after cached miss", func(t *testing.T) {
		var requests atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if requests.Add(1) == 1 {
				_, _ = w.Write([]byte(`{"data":[]}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":[{"id":"vendor/new","name":"New","architecture":{"input_modalities":["text"],"output_modalities":["text"]},"pricing":{"prompt":"0.000001","completion":"0.000002"}}]}`))
		}))
		defer server.Close()
		adapter := New(openrouter.NewClient("", openrouter.WithBaseURL(server.URL), openrouter.WithHTTPClient(server.Client())))
		if _, _, ok := adapter.PricePerTokenContext(context.Background(), "vendor/new"); ok {
			t.Fatal("missing model was reported as priced")
		}
		if _, _, ok := adapter.PricePerTokenContext(context.Background(), "vendor/new"); !ok {
			t.Fatal("newly listed model stayed unpriced after cached miss")
		}
	})
}
