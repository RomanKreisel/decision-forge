package ollama

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/ai/ollama"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
)

func TestStreamAndCompleteChat(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Header.Get("x-opencode-session") != "" {
			t.Errorf("unexpected session header")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"OK"},"done":true,"done_reason":"stop"}`))
	}))
	defer server.Close()
	client := ollama.New(ollama.WithBaseURL(server.URL), ollama.WithHTTPClient(server.Client()))
	adapter := New(client)

	text, usage, err := adapter.CompleteChat(context.Background(), "llama3.2:1b",
		[]provider.Message{{Role: provider.RoleUser, Content: "hi"}}, false)
	if err != nil || text != "OK" {
		t.Fatalf("CompleteChat = %q, %+v, %v", text, usage, err)
	}
	if _, _, ok := adapter.PricePerToken("llama3.2:1b"); !ok {
		t.Error("local model must be priced at zero, not unknown")
	}
}

func TestStreamChatNormalizesEvents(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := make([]byte, 4096)
		n, _ := r.Body.Read(body)
		if !strings.Contains(string(body[:n]), `"think":false`) || !strings.Contains(string(body[:n]), `"num_ctx":16384`) {
			t.Errorf("request body missing think false / num_ctx: %s", body[:n])
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = w.Write([]byte("{\"message\":{\"role\":\"assistant\",\"content\":\"Hi\"},\"done\":false}\n"))
		_, _ = w.Write([]byte("{\"message\":{\"role\":\"assistant\",\"content\":\"\"},\"done\":true,\"done_reason\":\"stop\",\"prompt_eval_count\":4,\"eval_count\":1}\n"))
	}))
	defer server.Close()
	client := ollama.New(ollama.WithBaseURL(server.URL), ollama.WithHTTPClient(server.Client()))
	stream, err := New(client).StreamChat(context.Background(), provider.ChatRequest{
		Model:    "llama3.2:1b",
		Messages: []provider.Message{{Role: provider.RoleUser, Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("StreamChat: %v", err)
	}
	defer stream.Close()
	event, err := stream.Next()
	if err != nil || event.Kind != provider.EventTextDelta || event.TextDelta != "Hi" {
		t.Fatalf("first event = %+v, err = %v", event, err)
	}
}

func TestStreamChatClassifiesHTTPFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"model not found"}`))
	}))
	defer server.Close()
	client := ollama.New(ollama.WithBaseURL(server.URL), ollama.WithHTTPClient(server.Client()))
	_, err := New(client).StreamChat(context.Background(), provider.ChatRequest{Model: "missing"})
	var streamErr *provider.StreamError
	if !errors.As(err, &streamErr) || streamErr.StatusCode != http.StatusNotFound {
		t.Fatalf("error = %v", err)
	}
}

func TestModelsIntegratesWithCatalogAndEmbeddings(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/tags":
			_, _ = w.Write([]byte(`{"models":[{"name":"llama3.2:1b","capabilities":["completion","tools"],"details":{"context_length":131072}},{"name":"nomic-embed-text:latest","capabilities":["embedding"],"details":{"context_length":2048}}]}`))
		case "/v1/embeddings":
			_, _ = w.Write([]byte(`{"data":[{"index":0,"embedding":[1]}]}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	}))
	defer server.Close()
	client := ollama.New(ollama.WithBaseURL(server.URL), ollama.WithHTTPClient(server.Client()))
	adapter := New(client)

	models, err := adapter.Models(context.Background(), provider.CatalogChat, "")
	if err != nil || len(models) != 1 || models[0].ID != "llama3.2:1b" {
		t.Fatalf("Models = %+v, err = %v", models, err)
	}
	vectors, err := adapter.Embeddings(context.Background(), "nomic-embed-text", []string{"x"})
	if err != nil || len(vectors) != 1 || len(vectors[0]) != 1 {
		t.Fatalf("Embeddings = %v, err = %v", vectors, err)
	}
}
