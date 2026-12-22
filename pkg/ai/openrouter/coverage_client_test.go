package openrouter

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/ai/openaicompat"
)

func TestWithAPIKeySharesEndpointAndTransport(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer new-key" {
			t.Errorf("authorization = %q, want new key", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer server.Close()
	base := NewClient("old-key", WithBaseURL(server.URL), WithHTTPClient(server.Client()))
	clone := base.WithAPIKey("new-key")
	if clone.api.BaseURL() != base.api.BaseURL() || clone.api.HTTPClient() != base.api.HTTPClient() {
		t.Fatalf("clone endpoint/client differ: %q %q", clone.api.BaseURL(), base.api.BaseURL())
	}
	if _, err := clone.Embeddings(context.Background(), "model", []string{"one"}); err == nil {
		t.Fatal("empty embedding batch response unexpectedly succeeded")
	}
}

func TestClientWrappersForwardEmbeddingAndCompletionRequests(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/embeddings"):
			_, _ = w.Write([]byte(`{"usage":{"prompt_tokens":2,"total_tokens":2},"data":[{"index":0,"embedding":[1,2]},{"index":1,"embedding":[3,4]}]}`))
		case strings.HasSuffix(r.URL.Path, "/chat/completions"):
			var body struct {
				MaxTokens     int               `json:"max_tokens"`
				StreamOptions map[string]any    `json:"stream_options"`
				Messages      []json.RawMessage `json:"messages"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if r.Header.Get("x-opencode-session") == "session-1" && body.MaxTokens != 12 {
				t.Errorf("options not forwarded: %+v", body)
			}
			_, _ = w.Write([]byte(`{"usage":{"prompt_tokens":3,"completion_tokens":4,"total_tokens":7},"choices":[{"message":{"content":"answer"},"finish_reason":"stop"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := NewClient("key", WithBaseURL(server.URL), WithHTTPClient(server.Client()))

	vectors, usage, err := client.EmbeddingsWithUsage(context.Background(), "embed", []string{"one", "two"})
	if err != nil {
		t.Fatalf("EmbeddingsWithUsage: %v", err)
	}
	if len(vectors) != 2 || vectors[0][0] != 1 || vectors[1][1] != 4 || usage.TotalTokens != 2 {
		t.Fatalf("vectors=%v usage=%+v", vectors, usage)
	}
	if vectors, err := client.Embeddings(context.Background(), "embed", []string{"one", "two"}); err != nil || len(vectors) != 2 {
		t.Fatalf("Embeddings = %v, err=%v", vectors, err)
	}

	messages := []openaicompat.ChatMessage{{Role: "user", Content: "hi"}}
	content, chatUsage, err := client.ChatCompletionWithUsage(context.Background(), "chat", messages, false)
	if err != nil || content != "answer" || chatUsage.TotalTokens != 7 {
		t.Fatalf("ChatCompletionWithUsage = %q %+v %v", content, chatUsage, err)
	}
	content, _, err = client.ChatCompletionWithOptions(context.Background(), "chat", messages, true, openaicompat.ChatOptions{SessionID: "session-1", MaxTokens: 12})
	if err != nil || content != "answer" {
		t.Fatalf("ChatCompletionWithOptions = %q %v", content, err)
	}
	probe, err := client.ProbeChatCompletion(context.Background(), "chat", messages, openaicompat.ChatOptions{MaxTokens: 1})
	if err != nil || probe.FinishReason != "stop" {
		t.Fatalf("ProbeChatCompletion = %+v, err=%v", probe, err)
	}
}

func TestKeyStatusFallsBackToModelsOnUnsupportedEndpoint(t *testing.T) {
	if err := NewClient("").KeyStatus(context.Background()); err == nil || !strings.Contains(err.Error(), "not configured") {
		t.Fatalf("KeyStatus without key = %v", err)
	}
	okServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/key" {
			t.Errorf("path = %q, want /key", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{}}`))
	}))
	defer okServer.Close()
	if err := NewClient("key", WithBaseURL(okServer.URL), WithHTTPClient(okServer.Client())).KeyStatus(context.Background()); err != nil {
		t.Fatalf("KeyStatus: %v", err)
	}

	var paths []string
	fallbackServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/key" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer fallbackServer.Close()
	if err := NewClient("key", WithBaseURL(fallbackServer.URL), WithHTTPClient(fallbackServer.Client())).KeyStatus(context.Background()); err != nil {
		t.Fatalf("fallback KeyStatus: %v", err)
	}
	if len(paths) != 2 || paths[1] != "/models" {
		t.Fatalf("fallback paths = %v", paths)
	}

	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer failing.Close()
	if err := NewClient("key", WithBaseURL(failing.URL), WithHTTPClient(failing.Client())).KeyStatus(context.Background()); err == nil {
		t.Fatal("KeyStatus accepted HTTP 500")
	}
}

func TestModelByIDAndParsePrice(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"vendor/chat","name":"Chat","context_length":1000,"architecture":{"input_modalities":["text"],"output_modalities":["text"]},"pricing":{"prompt":"0.1","completion":"0.2"}},{"id":"vendor/embed","name":"Embed","architecture":{"input_modalities":["text"],"output_modalities":["embeddings"]}}]}`))
	}))
	defer server.Close()
	client := NewClient("", WithBaseURL(server.URL), WithHTTPClient(server.Client()))

	if _, _, err := client.ModelByID(context.Background(), "invalid", "vendor/chat"); err == nil {
		t.Fatal("ModelByID accepted an invalid role")
	}
	model, ok, err := client.ModelByID(context.Background(), ChatRole, "vendor/chat")
	if err != nil || !ok || model.ID != "vendor/chat" || model.PromptPricePerToken != "0.1" {
		t.Fatalf("cold ModelByID = %+v, ok=%v, err=%v", model, ok, err)
	}
	if _, ok, err := client.ModelByID(context.Background(), ChatRole, "vendor/missing"); err != nil || ok {
		t.Fatalf("cold missing ModelByID ok=%v err=%v", ok, err)
	}
	if requests != 2 {
		t.Fatalf("catalog requests after cold lookups = %d, want 2", requests)
	}
	model, ok, err = client.ModelByID(context.Background(), ChatRole, "vendor/chat")
	if err != nil || !ok || model.ID != "vendor/chat" {
		t.Fatalf("warm ModelByID = %+v, ok=%v, err=%v", model, ok, err)
	}
	if requests != 2 {
		t.Fatalf("warm ModelByID refetched catalog: %d requests", requests)
	}
	// A miss in a warm catalog refreshes once so newly listed models resolve.
	if _, ok, err := client.ModelByID(context.Background(), ChatRole, "vendor/missing"); err != nil || ok {
		t.Fatalf("warm missing ModelByID ok=%v err=%v", ok, err)
	}
	if requests != 3 {
		t.Fatalf("warm miss requests = %d, want refresh", requests)
	}

	if _, err := ParsePrice(""); err == nil {
		t.Fatal("ParsePrice accepted an empty value")
	}
	if _, err := ParsePrice("not-a-number"); err == nil {
		t.Fatal("ParsePrice accepted an invalid number")
	}
	price, err := ParsePrice(" 0.25 ")
	if err != nil || price != 0.25 {
		t.Fatalf("ParsePrice = %v, %v", price, err)
	}
}

func TestModelByIDFallsBackToCanonicalName(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"vendor/no-name","name":"","architecture":{"input_modalities":["text"],"output_modalities":["text"]}}]}`))
	}))
	defer server.Close()
	models, err := NewClient("", WithBaseURL(server.URL), WithHTTPClient(server.Client())).Models(context.Background(), ChatRole, "")
	if err != nil || len(models) != 1 || models[0].Name != "vendor/no-name" {
		t.Fatalf("Models = %+v, err=%v", models, err)
	}
}
