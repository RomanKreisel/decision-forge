package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/ai/openaicompat"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
)

func TestToWireMessagesConvertsRolesAndToolCalls(t *testing.T) {
	messages := []provider.Message{
		{Role: provider.RoleSystem, Content: "system"},
		{
			Role:    provider.RoleAssistant,
			Content: "calling",
			ToolCalls: []provider.ToolCall{
				{ID: "call-1", Name: "read_adr", Arguments: `{"id":"1"}`},
				{ID: "call-2", Name: "lint_adr", Arguments: `{}`},
			},
		},
		{Role: provider.RoleTool, Content: "result", ToolCallID: "call-1"},
	}

	wire := ToWireMessages(messages)
	if len(wire) != 3 {
		t.Fatalf("ToWireMessages returned %d messages, want 3", len(wire))
	}
	if wire[0].Role != provider.RoleSystem || wire[0].Content != "system" {
		t.Errorf("system message = %+v", wire[0])
	}
	if len(wire[1].ToolCalls) != 2 {
		t.Fatalf("assistant tool calls = %+v, want 2", wire[1].ToolCalls)
	}
	first := wire[1].ToolCalls[0]
	if first.ID != "call-1" || first.Type != "function" || first.Function.Name != "read_adr" || first.Function.Arguments != `{"id":"1"}` {
		t.Errorf("first wire tool call = %+v", first)
	}
	if wire[2].Role != provider.RoleTool || wire[2].ToolCallID != "call-1" {
		t.Errorf("tool message = %+v", wire[2])
	}
	if got := ToWireMessages(nil); got == nil || len(got) != 0 {
		t.Errorf("ToWireMessages(nil) = %#v, want empty non-nil slice", got)
	}
}

func TestToWireToolsUsesFunctionEnvelope(t *testing.T) {
	tools := ToWireTools([]provider.ToolDefinition{
		{
			Name:        "read_adr",
			Description: "Read one ADR",
			Parameters:  json.RawMessage(`{"type":"object"}`),
		},
	})
	if len(tools) != 1 || tools[0].Name != "read_adr" || tools[0].Description != "Read one ADR" {
		t.Fatalf("ToWireTools = %+v", tools)
	}
	encoded, err := json.Marshal(tools[0])
	if err != nil {
		t.Fatalf("marshal wire tool: %v", err)
	}
	if !strings.Contains(string(encoded), `"type":"function"`) || !strings.Contains(string(encoded), `"name":"read_adr"`) {
		t.Errorf("wire tool JSON = %s, want OpenAI function envelope", encoded)
	}
	if got := ToWireTools(nil); got == nil || len(got) != 0 {
		t.Errorf("ToWireTools(nil) = %#v, want empty non-nil slice", got)
	}
}

func TestUsageConversions(t *testing.T) {
	wire := openaicompat.Usage{PromptTokens: 3, CompletionTokens: 4, TotalTokens: 7}
	if got := ToUsage(wire); got != (provider.Usage{PromptTokens: 3, CompletionTokens: 4, TotalTokens: 7}) {
		t.Fatalf("ToUsage = %+v", got)
	}
	if !UsageEmpty(openaicompat.Usage{}) {
		t.Fatal("zero wire usage must report empty")
	}
	if UsageEmpty(wire) {
		t.Fatal("non-zero wire usage reported empty")
	}
}

func TestNormalizeErrorClassifiesWireErrors(t *testing.T) {
	if got := NormalizeError(nil); got != nil {
		t.Fatalf("NormalizeError(nil) = %v, want nil", got)
	}

	wireStream := &openaicompat.StreamError{Retryable: true, StatusCode: http.StatusTooManyRequests, Message: "rate limited"}
	normalized := NormalizeError(wireStream)
	var streamErr *provider.StreamError
	if !errors.As(normalized, &streamErr) {
		t.Fatalf("NormalizeError(StreamError) = %T, want *provider.StreamError", normalized)
	}
	if !streamErr.Retryable || streamErr.StatusCode != http.StatusTooManyRequests || streamErr.Message != "rate limited" {
		t.Fatalf("normalized stream error = %+v", streamErr)
	}

	httpErr := &openaicompat.HTTPError{StatusCode: http.StatusUnauthorized, Message: "bad key"}
	normalized = NormalizeError(fmt.Errorf("wrapped: %w", httpErr))
	if !errors.As(normalized, &streamErr) {
		t.Fatalf("NormalizeError(HTTPError) = %T, want *provider.StreamError", normalized)
	}
	if streamErr.Retryable || streamErr.StatusCode != http.StatusUnauthorized || streamErr.Message != "bad key" {
		t.Fatalf("normalized HTTP error = %+v", streamErr)
	}

	sentinel := errors.New("transport closed")
	if got := NormalizeError(sentinel); !errors.Is(got, sentinel) {
		t.Fatalf("NormalizeError(plain error) = %v, want passthrough", got)
	}
}

func openStream(t *testing.T, body string) *openaicompat.ChatStream {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	client := openaicompat.New("test-key", openaicompat.WithBaseURL(server.URL), openaicompat.WithHTTPClient(server.Client()))
	stream, err := client.StreamChatCompletion(
		context.Background(),
		"vendor/chat",
		[]openaicompat.ChatMessage{{Role: provider.RoleUser, Content: "go"}},
		nil,
		openaicompat.ChatOptions{},
	)
	if err != nil {
		t.Fatalf("StreamChatCompletion: %v", err)
	}
	return stream
}

func collectEvents(t *testing.T, stream provider.Stream) []provider.StreamEvent {
	t.Helper()
	var events []provider.StreamEvent
	for {
		event, err := stream.Next()
		if errors.Is(err, provider.ErrStreamEnd) {
			return events
		}
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		events = append(events, event)
	}
}

func TestNormalizingStreamQueuesAllChunkParts(t *testing.T) {
	body := "data: {\"choices\":[{\"delta\":{\"content\":\"look\",\"tool_calls\":[" +
		"{\"index\":0,\"id\":\"call-0\",\"function\":{\"name\":\"read_adr\",\"arguments\":\"{\\\"id\\\":\\\"a\\\"}\"}}," +
		"{\"index\":1,\"id\":\"call-1\",\"function\":{\"name\":\"lint_adr\",\"arguments\":\"{}\"}}" +
		"]},\"finish_reason\":\"tool_calls\"}],\"usage\":{\"prompt_tokens\":11,\"completion_tokens\":3,\"total_tokens\":14}}\n\n" +
		"data: [DONE]\n\n"
	stream := NewStream(openStream(t, body))
	defer func() { _ = stream.Close() }()

	events := collectEvents(t, stream)
	wantKinds := []provider.StreamEventKind{
		provider.EventTextDelta,
		provider.EventToolCall,
		provider.EventToolCall,
		provider.EventUsage,
		provider.EventFinish,
	}
	if len(events) != len(wantKinds) {
		t.Fatalf("events = %+v, want %d events", events, len(wantKinds))
	}
	for i := range wantKinds {
		if events[i].Kind != wantKinds[i] {
			t.Fatalf("event %d kind = %q, want %q", i, events[i].Kind, wantKinds[i])
		}
	}
	if events[0].TextDelta != "look" {
		t.Errorf("text delta = %q", events[0].TextDelta)
	}
	if events[1].ToolCall.Index != 0 || events[1].ToolCall.ID != "call-0" || events[1].ToolCall.Name != "read_adr" || events[1].ToolCall.ArgumentsDelta != `{"id":"a"}` {
		t.Errorf("first tool call = %+v", events[1].ToolCall)
	}
	if events[2].ToolCall.Index != 1 || events[2].ToolCall.Name != "lint_adr" {
		t.Errorf("second tool call = %+v", events[2].ToolCall)
	}
	if events[3].Usage != (provider.Usage{PromptTokens: 11, CompletionTokens: 3, TotalTokens: 14}) {
		t.Errorf("usage = %+v", events[3].Usage)
	}
	if events[4].FinishReason != provider.FinishToolCall {
		t.Errorf("finish = %q", events[4].FinishReason)
	}
	if _, err := stream.Next(); !errors.Is(err, provider.ErrStreamEnd) {
		t.Fatalf("Next after end = %v, want ErrStreamEnd", err)
	}
}

func TestNormalizingStreamSynthesizesStopForDoneWithoutFinish(t *testing.T) {
	stream := NewStream(openStream(t, "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\ndata: [DONE]\n\n"))
	defer func() { _ = stream.Close() }()

	events := collectEvents(t, stream)
	if len(events) != 2 || events[0].Kind != provider.EventTextDelta || events[1].Kind != provider.EventFinish {
		t.Fatalf("events = %+v, want text delta then finish", events)
	}
	if events[1].FinishReason != provider.FinishStop {
		t.Errorf("synthesized finish = %q, want stop", events[1].FinishReason)
	}
}

func TestNormalizingStreamAcceptsFinishWithoutDone(t *testing.T) {
	stream := NewStream(openStream(t, "data: {\"choices\":[{\"delta\":{\"content\":\"done\"},\"finish_reason\":\"stop\"}]}\n\n"))
	defer func() { _ = stream.Close() }()

	events := collectEvents(t, stream)
	if len(events) != 2 || events[1].Kind != provider.EventFinish || events[1].FinishReason != provider.FinishStop {
		t.Fatalf("events = %+v, want content then stop finish", events)
	}
}

func TestNormalizingStreamRejectsTruncatedAndMalformedStreams(t *testing.T) {
	t.Run("truncated", func(t *testing.T) {
		stream := NewStream(openStream(t, "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n"))
		defer func() { _ = stream.Close() }()
		if event, err := stream.Next(); err != nil || event.Kind != provider.EventTextDelta {
			t.Fatalf("first event = %+v, err=%v", event, err)
		}
		_, err := stream.Next()
		var streamErr *provider.StreamError
		if !errors.As(err, &streamErr) || !streamErr.Retryable || !strings.Contains(streamErr.Message, "ended") {
			t.Fatalf("truncated error = %v, want retryable StreamError", err)
		}
	})

	t.Run("malformed chunk", func(t *testing.T) {
		stream := NewStream(openStream(t, "data: not-json\n\n"))
		defer func() { _ = stream.Close() }()
		_, err := stream.Next()
		var streamErr *provider.StreamError
		if !errors.As(err, &streamErr) || streamErr.Message == "" {
			t.Fatalf("malformed error = %v, want normalized StreamError", err)
		}
	})
}

func TestNormalizingStreamCloseEndsIteration(t *testing.T) {
	stream := NewStream(openStream(t, "data: {\"choices\":[{\"delta\":{\"content\":\"one\"}}]}\n\n"))
	if err := stream.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := stream.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if _, err := stream.Next(); !errors.Is(err, provider.ErrStreamEnd) {
		t.Fatalf("Next after Close = %v, want ErrStreamEnd", err)
	}
}
