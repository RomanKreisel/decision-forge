package ollama

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/ai/openaicompat"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
)

func tagsServer(t *testing.T, chatRequests *[]map[string]any) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"models":[
				{"name":"llama3.2:1b","capabilities":["completion","tools"],"details":{"parameter_size":"1.2B","quantization_level":"Q8_0","context_length":131072}},
				{"name":"nomic-embed-text:latest","capabilities":["embedding"],"details":{"parameter_size":"137M","context_length":2048}},
				{"name":"qwen3:0.6b","capabilities":["completion","tools","thinking"],"details":{"parameter_size":"751M","context_length":40960}}
			]}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	}))
}

func TestModelsFilterByRoleAndNormalizeIDs(t *testing.T) {
	server := tagsServer(t, nil)
	defer server.Close()
	client := New(WithBaseURL(server.URL), WithHTTPClient(server.Client()))

	chat, err := client.Models(context.Background(), provider.CatalogChat, "")
	if err != nil {
		t.Fatalf("Models(chat): %v", err)
	}
	if len(chat) != 2 || chat[0].ID != "llama3.2:1b" || chat[1].ContextLength != 40960 {
		t.Fatalf("chat models = %+v", chat)
	}
	if !chat[0].Available || chat[0].Description != "1.2B · Q8_0" {
		t.Errorf("chat model metadata = %+v", chat[0])
	}

	embeddings, err := client.Models(context.Background(), provider.CatalogEmbedding, "")
	if err != nil {
		t.Fatalf("Models(embedding): %v", err)
	}
	if len(embeddings) != 1 || embeddings[0].ID != "nomic-embed-text" || embeddings[0].ContextLength != 2048 {
		t.Fatalf("embedding models = %+v", embeddings)
	}

	filtered, err := client.Models(context.Background(), provider.CatalogChat, "qwen")
	if err != nil || len(filtered) != 1 || filtered[0].ID != "qwen3:0.6b" {
		t.Fatalf("filtered models = %+v, err = %v", filtered, err)
	}
	if length, ok := client.ContextLength(context.Background(), "llama3.2:1b"); !ok || length != DefaultContextLength {
		t.Errorf("ContextLength = %d, %v", length, ok)
	}
	capped := New(WithBaseURL(server.URL), WithHTTPClient(server.Client()), WithContextLength(8192))
	if length, ok := capped.ContextLength(context.Background(), "llama3.2:1b"); !ok || length != 8192 {
		t.Errorf("ContextLength(WithContextLength) = %d, %v", length, ok)
	}
	if input, output, ok := client.PricePerToken("llama3.2:1b"); !ok || input != 0 || output != 0 {
		t.Errorf("PricePerToken = %v, %v, %v", input, output, ok)
	}
}

func TestChatRequestsUseNativeEndpointWithRaisedContext(t *testing.T) {
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Header.Get("x-opencode-session") != "" {
			t.Errorf("ollama request carried x-opencode-session")
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"OK"},"done":true,"done_reason":"stop","prompt_eval_count":2,"eval_count":1}`))
	}))
	defer server.Close()
	client := New(WithBaseURL(server.URL), WithHTTPClient(server.Client()))
	text, usage, err := client.ChatCompletionWithUsage(context.Background(), "llama3.2:1b",
		[]openaicompat.ChatMessage{{Role: "user", Content: "hi"}}, false,
		openaicompat.ChatOptions{SessionID: "ses_should_drop"})
	if err != nil || text != "OK" {
		t.Fatalf("ChatCompletionWithUsage = %q, %v", text, err)
	}
	if usage.TotalTokens != 3 {
		t.Errorf("usage = %+v", usage)
	}
	if body["think"] != false {
		t.Errorf("think = %v, want false", body["think"])
	}
	options, _ := body["options"].(map[string]any)
	if options["num_ctx"] != float64(DefaultContextLength) {
		t.Errorf("num_ctx = %v, want %d", options["num_ctx"], DefaultContextLength)
	}
	if _, present := body["reasoning_effort"]; present {
		t.Errorf("native request kept reasoning_effort: %v", body["reasoning_effort"])
	}
}

func TestCheckCredentialsReportsUnreachableServer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("boom"))
	}))
	defer server.Close()
	client := New(WithBaseURL(server.URL), WithHTTPClient(server.Client()))
	err := client.CheckCredentials(context.Background())
	var httpErr *openaicompat.HTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusInternalServerError {
		t.Fatalf("CheckCredentials error = %v", err)
	}
}

func TestBaseURLFromEnv(t *testing.T) {
	if got := baseURLFromEnv(""); got != DefaultBaseURL {
		t.Errorf("empty env = %q", got)
	}
	if got := baseURLFromEnv("127.0.0.1:1234"); got != "http://127.0.0.1:1234" {
		t.Errorf("host:port = %q", got)
	}
	if got := baseURLFromEnv("http://host:1234/"); got != "http://host:1234" {
		t.Errorf("url = %q", got)
	}
}

func TestOptionalAPIKeyIsSentWhenConfigured(t *testing.T) {
	var authHeaders []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeaders = append(authHeaders, r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/tags" {
			_, _ = w.Write([]byte(`{"models":[]}`))
			return
		}
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"OK"},"done":true,"done_reason":"stop"}`))
	}))
	defer server.Close()

	noKey := New(WithBaseURL(server.URL), WithHTTPClient(server.Client()))
	if err := noKey.CheckCredentials(context.Background()); err != nil {
		t.Fatalf("CheckCredentials: %v", err)
	}
	if authHeaders[0] != "" {
		t.Errorf("no-key Authorization = %q", authHeaders[0])
	}

	withKey := New(WithBaseURL(server.URL), WithHTTPClient(server.Client()), WithAPIKey("proxy-key"))
	if err := withKey.CheckCredentials(context.Background()); err != nil {
		t.Fatalf("CheckCredentials keyed: %v", err)
	}
	if _, _, err := withKey.ChatCompletionWithUsage(context.Background(), "llama3.2:1b",
		[]openaicompat.ChatMessage{{Role: "user", Content: "hi"}}, false, openaicompat.ChatOptions{}); err != nil {
		t.Fatalf("ChatCompletionWithUsage: %v", err)
	}
	for _, header := range authHeaders[1:] {
		if header != "Bearer proxy-key" {
			t.Errorf("keyed Authorization = %q", header)
		}
	}
}

func TestEmbeddingsUseOpenAICompatibleEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" || !strings.HasPrefix(r.Header.Get("User-Agent"), "decision-forge/") {
			t.Errorf("path=%q ua=%q", r.URL.Path, r.Header.Get("User-Agent"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"index":0,"embedding":[0.25,0.5]}]}`))
	}))
	defer server.Close()
	client := New(WithBaseURL(server.URL), WithHTTPClient(server.Client()))
	vectors, err := client.Embeddings(context.Background(), "nomic-embed-text", []string{"doc"})
	if err != nil || len(vectors) != 1 || len(vectors[0]) != 2 {
		t.Fatalf("Embeddings = %v, err = %v", vectors, err)
	}
}
