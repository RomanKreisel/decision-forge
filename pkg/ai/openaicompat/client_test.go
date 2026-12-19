package openaicompat

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEmbeddingSendsKeyAndUserAgentWithoutSession(t *testing.T) {
	const secret = "test-secret"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/embeddings" {
			t.Errorf("path = %q, want /embeddings", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+secret {
			t.Errorf("authorization = %q", got)
		}
		if got := r.Header.Get("User-Agent"); !strings.HasPrefix(got, "decision-forge/") {
			t.Errorf("user-agent = %q", got)
		}
		if got := r.Header.Get("x-opencode-session"); got != "" {
			t.Errorf("embedding request carried session header %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"embedding":[0.25,-0.5]}]}`))
	}))
	defer server.Close()

	client := New(secret, WithBaseURL(server.URL), WithHTTPClient(server.Client()))
	vector, err := client.Embedding(context.Background(), "embed-v1", "document")
	if err != nil {
		t.Fatalf("Embedding: %v", err)
	}
	if len(vector) != 2 || vector[0] != 0.25 || vector[1] != -0.5 {
		t.Errorf("vector = %v", vector)
	}
}

func TestGetRejectsDuplicateObjectNames(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{},"data":{}}`))
	}))
	defer server.Close()

	client := New("", WithBaseURL(server.URL), WithHTTPClient(server.Client()))
	if _, err := client.Get[map[string]any](context.Background(), "/models", false); err == nil || !strings.Contains(err.Error(), "duplicate object member") {
		t.Fatalf("Get error = %v, want duplicate-member error", err)
	}
}

func TestChatCompletionSendsJSONModeAndRedactsProviderErrors(t *testing.T) {
	const secret = "never-log-this-key"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model          string            `json:"model"`
			Stream         bool              `json:"stream"`
			ResponseFormat map[string]string `json:"response_format"`
			MaxTokens      int               `json:"max_tokens"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if body.Model != "chat-v1" || body.Stream || body.ResponseFormat["type"] != "json_object" || body.MaxTokens != 8 {
			t.Errorf("request body = %+v", body)
		}
		if got := r.Header.Get("x-opencode-session"); got != "ses_test" {
			t.Errorf("session header = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"OK"}}]}`))
	}))
	defer server.Close()
	client := New(secret, WithBaseURL(server.URL), WithHTTPClient(server.Client()))
	content, _, err := client.ChatCompletionWithUsage(context.Background(), "chat-v1",
		[]ChatMessage{{Role: "user", Content: "ping"}}, true, ChatOptions{SessionID: "ses_test", MaxTokens: 8})
	if err != nil {
		t.Fatalf("ChatCompletionWithUsage: %v", err)
	}
	if content != "OK" {
		t.Errorf("content = %q", content)
	}

	failure := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(secret))
	}))
	defer failure.Close()
	client = New(secret, WithBaseURL(failure.URL), WithHTTPClient(failure.Client()))
	_, _, err = client.ChatCompletionWithUsage(context.Background(), "chat-v1", nil, false, ChatOptions{})
	if err == nil || strings.Contains(err.Error(), secret) {
		t.Fatalf("error = %v, want a sanitized provider error", err)
	}
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusUnauthorized {
		t.Fatalf("error = %#v, want an HTTPError with status 401", err)
	}
}

func TestChatStreamWithoutDoneReportsIncompleteEOF(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n"))
	}))
	defer server.Close()
	client := New("key", WithBaseURL(server.URL), WithHTTPClient(server.Client()))
	stream, err := client.StreamChatCompletion(context.Background(), "model", []ChatMessage{{Role: "user", Content: "ping"}}, nil, ChatOptions{})
	if err != nil {
		t.Fatalf("StreamChatCompletion: %v", err)
	}
	defer stream.Close()
	if chunk, err := stream.Next(); err != nil || chunk == nil {
		t.Fatalf("first chunk = %+v, err = %v", chunk, err)
	}
	_, err = stream.Next()
	if !errors.Is(err, ErrStreamIncomplete) {
		t.Fatalf("EOF error = %v, want ErrStreamIncomplete", err)
	}
	var streamErr *StreamError
	if !errors.As(err, &streamErr) || !streamErr.Retryable {
		t.Fatalf("EOF error = %#v, want retryable StreamError", err)
	}
}

func TestStreamChatCompletionSendsHeadersAndFunctionEnvelope(t *testing.T) {
	var captured string
	var session, userAgent string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(raw)
		captured = string(raw)
		session = r.Header.Get("x-opencode-session")
		userAgent = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()

	client := New("key", WithBaseURL(server.URL), WithHTTPClient(server.Client()))
	stream, err := client.StreamChatCompletion(context.Background(), "model", []ChatMessage{{Role: "user", Content: "ping"}},
		[]ToolSchema{{Name: "web_search", Description: "Search.", Parameters: json.RawMessage(`{"type":"object"}`)}},
		ChatOptions{SessionID: "ses_123"})
	if err != nil {
		t.Fatalf("StreamChatCompletion: %v", err)
	}
	stream.Close()

	if session != "ses_123" {
		t.Errorf("session header = %q", session)
	}
	if !strings.HasPrefix(userAgent, "decision-forge/") {
		t.Errorf("user-agent = %q", userAgent)
	}
	if !strings.Contains(captured, `"tools":[{"type":"function","function":{"name":"web_search"`) {
		t.Fatalf("tools envelope missing: %s", captured)
	}
}
