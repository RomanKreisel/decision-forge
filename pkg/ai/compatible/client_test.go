package compatible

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

func catalogServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/models":
			_, _ = w.Write([]byte(`{"data":[{"id":"llama-3-8b","owned_by":"local"},{"id":"text-embedding-3-small","owned_by":"local"},{"id":"qwen2.5-7b","owned_by":"local"}]}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	}))
}

func TestModelsFilterRolesAndQuery(t *testing.T) {
	server := catalogServer(t)
	defer server.Close()
	client := New(server.URL+"/v1", WithHTTPClient(server.Client()))

	chat, err := client.Models(context.Background(), provider.CatalogChat, "")
	if err != nil {
		t.Fatalf("Models(chat): %v", err)
	}
	if len(chat) != 2 || chat[0].ID != "llama-3-8b" || chat[1].ID != "qwen2.5-7b" {
		t.Fatalf("chat models = %+v", chat)
	}
	embeddings, err := client.Models(context.Background(), provider.CatalogEmbedding, "")
	if err != nil {
		t.Fatalf("Models(embedding): %v", err)
	}
	if len(embeddings) != 1 || embeddings[0].ID != "text-embedding-3-small" {
		t.Fatalf("embedding models = %+v", embeddings)
	}
	filtered, err := client.Models(context.Background(), provider.CatalogChat, "qwen")
	if err != nil || len(filtered) != 1 || filtered[0].ID != "qwen2.5-7b" {
		t.Fatalf("filtered = %+v, err = %v", filtered, err)
	}
	if in, out, ok := client.PricePerToken("llama-3-8b"); !ok || in != 0 || out != 0 {
		t.Errorf("PricePerToken = %v, %v, %v", in, out, ok)
	}
}

func TestChatAndEmbeddingsAllowNoKeyAndUseKeyWhenSet(t *testing.T) {
	var authHeaders []string
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeaders = append(authHeaders, r.Header.Get("Authorization"))
		if r.Header.Get("x-opencode-session") != "" {
			t.Errorf("request carried x-opencode-session")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/chat/completions":
			_ = json.NewDecoder(r.Body).Decode(&body)
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"OK"}}],"usage":{"total_tokens":3}}`))
		case "/v1/embeddings":
			_, _ = w.Write([]byte(`{"data":[{"index":0,"embedding":[0.5]}]}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	}))
	defer server.Close()

	noKey := New(server.URL+"/v1", WithHTTPClient(server.Client()))
	if text, _, err := noKey.ChatCompletionWithUsage(context.Background(), "llama-3-8b",
		[]openaicompat.ChatMessage{{Role: "user", Content: "hi"}}, false, openaicompat.ChatOptions{}); err != nil || text != "OK" {
		t.Fatalf("no-key chat = %q, %v", text, err)
	}
	if body["reasoning_effort"] != nil {
		t.Errorf("generic endpoint received Ollama reasoning_effort: %v", body["reasoning_effort"])
	}
	if _, err := noKey.Embeddings(context.Background(), "text-embedding-3-small", []string{"x"}); err != nil {
		t.Fatalf("no-key embeddings: %v", err)
	}
	if authHeaders[0] != "" {
		t.Errorf("no-key Authorization = %q", authHeaders[0])
	}

	withKey := New(server.URL+"/v1", WithHTTPClient(server.Client()), WithAPIKey("secret-key"))
	if _, _, err := withKey.ChatCompletionWithUsage(context.Background(), "llama-3-8b",
		[]openaicompat.ChatMessage{{Role: "user", Content: "hi"}}, false, openaicompat.ChatOptions{}); err != nil {
		t.Fatalf("keyed chat: %v", err)
	}
	if got := authHeaders[len(authHeaders)-1]; got != "Bearer secret-key" {
		t.Errorf("keyed Authorization = %q", got)
	}
}

func TestCheckCredentialsClassifiesFailures(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/models" && r.Header.Get("Authorization") == "Bearer bad" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"bad key"}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer server.Close()
	client := New(server.URL+"/v1", WithHTTPClient(server.Client()), WithAPIKey("bad"))
	err := client.CheckCredentials(context.Background())
	var httpErr *openaicompat.HTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusUnauthorized {
		t.Fatalf("CheckCredentials = %v", err)
	}
}

func TestBaseURLEmbeddingsPathAndUserAgent(t *testing.T) {
	var path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		if got := r.Header.Get("User-Agent"); !strings.HasPrefix(got, "decision-forge/") {
			t.Errorf("user-agent = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"index":0,"embedding":[0.25]}]}`))
	}))
	defer server.Close()
	client := New(server.URL+"/v1/", WithHTTPClient(server.Client()))
	if _, err := client.Embeddings(context.Background(), "text-embedding-3-small", []string{"x"}); err != nil {
		t.Fatalf("Embeddings: %v", err)
	}
	if path != "/v1/embeddings" {
		t.Errorf("path = %q", path)
	}
}
