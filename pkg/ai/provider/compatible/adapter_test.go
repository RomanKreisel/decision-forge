package compatible

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/ai/compatible"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
)

func TestStreamAndCompleteChat(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/chat/completions":
			if strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
				t.Errorf("unexpected accept")
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"OK"}}]}`))
		case "/v1/models":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"id":"llama-3-8b"}]}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	}))
	defer server.Close()
	client := compatible.New(server.URL+"/v1", compatible.WithHTTPClient(server.Client()))
	adapter := New(client)

	text, usage, err := adapter.CompleteChat(context.Background(), "llama-3-8b",
		[]provider.Message{{Role: provider.RoleUser, Content: "hi"}}, false)
	if err != nil || text != "OK" {
		t.Fatalf("CompleteChat = %q, %+v, %v", text, usage, err)
	}
	models, err := adapter.Models(context.Background(), provider.CatalogChat, "")
	if err != nil || len(models) != 1 || models[0].ID != "llama-3-8b" {
		t.Fatalf("Models = %+v, err = %v", models, err)
	}
	if _, _, ok := adapter.PricePerToken("llama-3-8b"); !ok {
		t.Error("compatible models must report a known zero price")
	}
}

func TestStreamChatNormalizesEvents(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"Hi\"},\"finish_reason\":\"stop\"}]}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()
	client := compatible.New(server.URL+"/v1", compatible.WithHTTPClient(server.Client()))
	stream, err := New(client).StreamChat(context.Background(), provider.ChatRequest{
		Model:    "llama-3-8b",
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
