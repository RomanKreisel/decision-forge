package openrouter

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestContextLengthReadsTheChatCatalog(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			t.Errorf("path = %q, want /models", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"vendor/chat-v1","name":"Chat One","context_length":128000,"architecture":{"input_modalities":["text"],"output_modalities":["text"]},"pricing":{"prompt":"0.000002","completion":"0.000003"}}]}`))
	}))
	defer server.Close()
	client := NewClient("", WithBaseURL(server.URL), WithHTTPClient(server.Client()))

	if got, ok := client.ContextLength(context.Background(), "vendor/chat-v1"); !ok || got != 128_000 {
		t.Fatalf("ContextLength = %d, %v; want 128000, true", got, ok)
	}
	if _, ok := client.ContextLength(context.Background(), "missing"); ok {
		t.Fatal("unknown model reported a context length")
	}
}

func TestEmbedding(t *testing.T) {
	const secret = "test-openrouter-secret"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/embeddings" {
			t.Errorf("path = %q, want /api/v1/embeddings", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+secret {
			t.Errorf("authorization = %q, want configured bearer token", got)
		}
		var body struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if body.Model != "vendor/embed-v1" || len(body.Input) != 1 || body.Input[0] != "whole document" {
			t.Errorf("request body = %+v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"embedding":[0.25,-0.5,0.75]}]}`))
	}))
	defer server.Close()

	client := NewClient(secret, WithBaseURL(server.URL+"/api/v1"), WithHTTPClient(server.Client()))
	vector, err := client.Embedding(context.Background(), "vendor/embed-v1", "whole document")
	if err != nil {
		t.Fatalf("Embedding: %v", err)
	}
	if len(vector) != 3 || vector[0] != 0.25 || vector[1] != -0.5 || vector[2] != 0.75 {
		t.Errorf("vector = %v", vector)
	}
}

func TestChatCompletionUsesJSONModeAndRedactsProviderErrors(t *testing.T) {
	const secret = "never-log-this-key"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+secret {
			t.Errorf("authorization = %q", got)
		}
		var body struct {
			Model          string            `json:"model"`
			Stream         bool              `json:"stream"`
			ResponseFormat map[string]string `json:"response_format"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if body.Model != "vendor/reranker" || body.Stream || body.ResponseFormat["type"] != "json_object" {
			t.Errorf("request body = %+v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"ids\":[\"b\",\"a\"]}"}}]}`))
	}))
	defer server.Close()
	client := NewClient(secret, WithBaseURL(server.URL), WithHTTPClient(server.Client()))
	content, err := client.ChatCompletion(context.Background(), "vendor/reranker", []ChatMessage{{Role: "user", Content: "query"}}, true)
	if err != nil {
		t.Fatalf("ChatCompletion: %v", err)
	}
	if content != `{"ids":["b","a"]}` {
		t.Errorf("content = %q", content)
	}

	providerFailure := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(secret))
	}))
	defer providerFailure.Close()
	client = NewClient(secret, WithBaseURL(providerFailure.URL), WithHTTPClient(providerFailure.Client()))
	_, err = client.ChatCompletion(context.Background(), "vendor/reranker", nil, false)
	if err == nil || strings.Contains(err.Error(), secret) {
		t.Fatalf("error = %v, want sanitized provider error", err)
	}
}

func TestModelsFiltersCapabilitiesSearchesAndCachesCatalog(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Header.Get("Authorization") != "" {
			t.Error("public catalog request unexpectedly carried an API key")
		}
		if r.URL.Path != "/models" {
			t.Errorf("path = %q, want the catalog path", r.URL.Path)
		}
		if got := r.URL.Query().Get("output_modalities"); got != "embeddings" {
			t.Errorf("output_modalities = %q, want embeddings (the unfiltered catalog omits them)", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"vendor/embed-v1","name":"Embed One","description":"retrieval model","context_length":32000,"architecture":{"input_modalities":["text"],"output_modalities":["embeddings"]},"pricing":{"prompt":"0.000001","completion":"0"}},{"id":"vendor/chat-v1","name":"Chat One","architecture":{"input_modalities":["text"],"output_modalities":["text"]},"pricing":{"prompt":"0.000002","completion":"0.000003"}}]}`))
	}))
	defer server.Close()
	client := NewClient("should-not-be-sent", WithBaseURL(server.URL), WithHTTPClient(server.Client()))

	models, err := client.Models(context.Background(), EmbeddingRole, "retrieval")
	if err != nil {
		t.Fatalf("Models: %v", err)
	}
	if len(models) != 1 || models[0].ID != "vendor/embed-v1" || models[0].ContextLength != 32000 {
		t.Fatalf("models = %+v, want matching embedding model", models)
	}
	if models[0].PromptPricePerToken != "0.000001" {
		t.Errorf("prompt price = %q", models[0].PromptPricePerToken)
	}
	models, err = client.Models(context.Background(), EmbeddingRole, "missing")
	if err != nil || len(models) != 0 {
		t.Errorf("filtered models = %v, error = %v", models, err)
	}
	if requests != 1 {
		t.Errorf("catalog requests = %d, want cached single request", requests)
	}
}

func TestModelsRejectsUnsupportedRole(t *testing.T) {
	_, err := NewClient("").Models(context.Background(), "search", "")
	if err == nil {
		t.Fatal("Models accepted an unsupported role")
	}
}
