package openrouter

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The chat-completions endpoint expects tools in the OpenAI envelope
// {"type":"function","function":{name,description,parameters}}. Flat entries
// are rejected by OpenRouter with HTTP 400 ("not a valid chat-completions
// function tool"), which surfaced as an opaque run error on the first chat
// message. This test pins the wire shape and the marshaller's non-recursion.
func TestStreamChatCompletionSendsFunctionToolEnvelope(t *testing.T) {
	var captured string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(raw)
		captured = string(raw)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()

	client := NewClient("test-key", WithBaseURL(server.URL), WithHTTPClient(server.Client()))
	stream, err := client.StreamChatCompletion(context.Background(), "vendor/model", []ChatMessage{
		{Role: "user", Content: "ping"},
	}, []ToolSchema{{
		Name:        "web_search",
		Description: "Search the web.",
		Parameters:  json.RawMessage(`{"type":"object","properties":{}}`),
	}})
	if err != nil {
		t.Fatalf("StreamChatCompletion: %v", err)
	}
	stream.Close()

	if captured == "" {
		t.Fatal("request body was not captured")
	}
	if strings.Contains(captured, `"tools":[{"name":`) {
		t.Fatalf("tools were sent flat without the function envelope: %s", captured)
	}
	if !strings.Contains(captured, `"tools":[{"type":"function","function":{"name":"web_search"`) {
		t.Fatalf("tools envelope missing: %s", captured)
	}
}

// Marshalling a ToolSchema embeds the same struct; the envelope must not
// recurse (a naive wrapper deadlocks the process with a stack overflow).
func TestToolSchemaMarshalJSONDoesNotRecurse(t *testing.T) {
	tool := ToolSchema{Name: "web_search", Description: "Search.", Parameters: json.RawMessage(`{}`)}
	encoded, err := json.Marshal([]ToolSchema{tool})
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var decoded []struct {
		Type     string `json:"type"`
		Function struct {
			Name string `json:"name"`
		} `json:"function"`
	}
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if len(decoded) != 1 || decoded[0].Type != "function" || decoded[0].Function.Name != "web_search" {
		t.Fatalf("unexpected envelope: %s", encoded)
	}
}
