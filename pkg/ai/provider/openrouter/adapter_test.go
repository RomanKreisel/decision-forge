package openrouter

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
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
