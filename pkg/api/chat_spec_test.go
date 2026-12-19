package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOpenAPIDocumentsChatStreamingEndpoint(t *testing.T) {
	router, spec, err := NewRouter(stubHandler{})
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(spec, &doc); err != nil {
		t.Fatalf("unmarshal spec: %v", err)
	}
	paths := doc["paths"].(map[string]any)
	chatPath, ok := paths["/api/ai/chat"].(map[string]any)
	if !ok {
		t.Fatalf("spec missing /api/ai/chat path; paths=%v", keys(paths))
	}
	post, ok := chatPath["post"].(map[string]any)
	if !ok {
		t.Fatalf("spec missing POST /api/ai/chat: %v", chatPath)
	}
	if post["operationId"] != "chat" {
		t.Fatalf("operationId = %v, want chat", post["operationId"])
	}
	body := post["requestBody"].(map[string]any)
	content := body["content"].(map[string]any)
	if _, ok := content["application/json"]; !ok {
		t.Fatalf("chat request body lacks application/json content")
	}
	responses := post["responses"].(map[string]any)
	okResp := responses["200"].(map[string]any)
	respContent := okResp["content"].(map[string]any)
	if _, ok := respContent["text/event-stream"]; !ok {
		t.Fatalf("chat 200 response lacks text/event-stream content")
	}
	if _, ok := respContent["application/json"]; !ok {
		t.Fatalf("chat 200 response lacks JSON fallback content")
	}
	raw, _ := json.Marshal(doc["components"])
	if !strings.Contains(string(raw), "ChatBody") || !strings.Contains(string(raw), "ChatEventBody") {
		t.Fatalf("components do not document ChatBody/ChatEventBody: %s", raw)
	}

	// The operation is documentation for the raw mux route; the route itself
	// must remain reachable on the same router.
	req := httptest.NewRequest(http.MethodPost, "/api/ai/chat", strings.NewReader(`{"message":"hello","stream":false}`))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code == http.StatusNotFound || rec.Code == http.StatusMethodNotAllowed {
		t.Fatalf("POST /api/ai/chat is not routed: %d", rec.Code)
	}
}

func keys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
