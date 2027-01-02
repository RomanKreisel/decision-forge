package openaicompat

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAllowEmptyKeyOption(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Errorf("Authorization set without key: %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"OK"}}]}`))
	}))
	defer server.Close()

	strict := New("", WithBaseURL(server.URL), WithHTTPClient(server.Client()))
	if _, err := strict.ChatCompletion(context.Background(), "m", []ChatMessage{{Role: "user", Content: "hi"}}, false); err == nil {
		t.Fatal("strict client accepted an empty key")
	}

	optional := New("", WithAllowEmptyKey(), WithBaseURL(server.URL), WithHTTPClient(server.Client()))
	text, err := optional.ChatCompletion(context.Background(), "m", []ChatMessage{{Role: "user", Content: "hi"}}, false)
	if err != nil || text != "OK" {
		t.Fatalf("ChatCompletion = %q, %v", text, err)
	}
}
