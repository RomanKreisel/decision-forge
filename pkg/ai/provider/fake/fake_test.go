package fake

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/romankreisel/decision-forge/pkg/ai/provider"
)

// writeScript writes one scripted fixture into a fresh provider.
func writeScript(t *testing.T, name, content string) *Provider {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatalf("write script: %v", err)
	}
	return MustNew(dir)
}

// streamRequest builds the minimal chat request the replay matcher needs.
func streamRequest(message string) provider.ChatRequest {
	return provider.ChatRequest{
		Model:    "fake-model",
		Messages: []provider.Message{{Role: provider.RoleUser, Content: message}},
	}
}

// A cancelled request must end the replay promptly, even while a scripted
// step delay is still running: otherwise a cancelled chat run keeps its
// single-run guard for the remaining script duration and later runs fail
// with 409 run_active.
func TestStreamChatHonoursContextCancellationDuringStepDelay(t *testing.T) {
	p := writeScript(t, "slow.json", `{
		"trigger": "slow",
		"stepDelayMs": 5000,
		"steps": [{ "text": "taking my time" }],
		"finalText": "done"
	}`)

	ctx, cancel := context.WithCancel(context.Background())
	stream, err := p.StreamChat(ctx, streamRequest("slow please"))
	if err != nil {
		t.Fatalf("StreamChat: %v", err)
	}
	defer func() { _ = stream.Close() }()

	type nextResult struct {
		err     error
		elapsed time.Duration
	}
	results := make(chan nextResult, 1)
	go func() {
		start := time.Now()
		_, err := stream.Next()
		results <- nextResult{err: err, elapsed: time.Since(start)}
	}()

	time.Sleep(100 * time.Millisecond) // let Next() enter the step delay
	cancel()

	select {
	case result := <-results:
		if !errors.Is(result.err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", result.err)
		}
		if result.elapsed > time.Second {
			t.Fatalf("Next() returned %v after cancellation, want a prompt return", result.elapsed)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Next() did not return after cancellation")
	}
}

// Without cancellation the replay streams the full script and reports the
// scripted usage exactly once, on the terminal round.
func TestStreamChatReplaysScriptWithoutCancellation(t *testing.T) {
	p := writeScript(t, "slow.json", `{
		"trigger": "slow",
		"stepDelayMs": 1,
		"steps": [{ "text": "hello " }, { "text": "world" }],
		"finalText": "done",
		"usage": { "promptTokens": 10, "completionTokens": 5, "totalTokens": 15 }
	}`)

	stream, err := p.StreamChat(context.Background(), streamRequest("slow please"))
	if err != nil {
		t.Fatalf("StreamChat: %v", err)
	}
	defer func() { _ = stream.Close() }()

	var texts []string
	var usage *provider.Usage
	finish := ""
	for {
		event, err := stream.Next()
		if errors.Is(err, provider.ErrStreamEnd) {
			break
		}
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		switch event.Kind {
		case provider.EventTextDelta:
			texts = append(texts, event.TextDelta)
		case provider.EventFinish:
			finish = event.FinishReason
		case provider.EventUsage:
			copied := event.Usage
			usage = &copied
		}
	}

	// Two scripted steps plus the streamed finalText.
	if got, want := len(texts), 3; got != want {
		t.Fatalf("text deltas: got %d, want %d", got, want)
	}
	if finish != provider.FinishStop {
		t.Fatalf("finish reason: got %q, want %q", finish, provider.FinishStop)
	}
	if usage == nil || usage.TotalTokens != 15 {
		t.Fatalf("usage: got %+v, want totalTokens 15", usage)
	}
}

// A second round after an executed tool call skips the already-replayed
// steps so the agent loop does not execute the same tool call twice.
func TestStreamChatSkipsExecutedToolRounds(t *testing.T) {
	p := writeScript(t, "tool.json", `{
		"trigger": "tool",
		"steps": [
			{ "tool": "decision-forge.list_adrs", "args": {} },
			{ "text": "after the tool ran" }
		],
		"finalText": "all done"
	}`)

	// Round 1: no tool messages yet — the stream must end with the tool call.
	first, err := p.StreamChat(context.Background(), streamRequest("tool please"))
	if err != nil {
		t.Fatalf("StreamChat round 1: %v", err)
	}
	var firstFinish string
	var sawToolCall bool
	for {
		event, err := first.Next()
		if errors.Is(err, provider.ErrStreamEnd) {
			break
		}
		if err != nil {
			t.Fatalf("round 1 Next: %v", err)
		}
		switch event.Kind {
		case provider.EventToolCall:
			sawToolCall = true
		case provider.EventFinish:
			firstFinish = event.FinishReason
		}
	}
	if !sawToolCall {
		t.Fatal("round 1 did not emit the tool call")
	}
	if firstFinish != provider.FinishToolCall {
		t.Fatalf("round 1 finish: got %q, want %q", firstFinish, provider.FinishToolCall)
	}

	// Round 2: the loop reports one executed tool result; the replay must
	// resume after that tool step and stream only the follow-up text.
	request := streamRequest("tool please")
	request.Messages = append(request.Messages,
		provider.Message{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{Name: "decision-forge.list_adrs"}}},
		provider.Message{Role: provider.RoleTool, Content: "tool result"},
	)
	second, err := p.StreamChat(context.Background(), request)
	if err != nil {
		t.Fatalf("StreamChat round 2: %v", err)
	}
	var secondTexts []string
	var secondToolCalls int
	for {
		event, err := second.Next()
		if errors.Is(err, provider.ErrStreamEnd) {
			break
		}
		if err != nil {
			t.Fatalf("round 2 Next: %v", err)
		}
		switch event.Kind {
		case provider.EventTextDelta:
			secondTexts = append(secondTexts, event.TextDelta)
		case provider.EventToolCall:
			secondToolCalls++
		}
	}
	if secondToolCalls != 0 {
		t.Fatalf("round 2 re-emitted %d tool calls", secondToolCalls)
	}
	joined := ""
	for _, text := range secondTexts {
		joined += text
	}
	if joined == "" {
		t.Fatal("round 2 streamed no text after the executed tool round")
	}
}

// Streamed deltas must never split a multi-byte rune. A split rune is invalid
// UTF-8; the chat stream JSON-encodes each delta on its own, so every fragment
// byte would surface as a replacement character in the browser.
func TestStreamChatKeepsRunesWholeAcrossDeltas(t *testing.T) {
	const text = "Grüße — Änderung 🎉 beschlossen"
	for _, size := range []int{1, 3, 24} {
		p := writeScript(t, "utf8.json", fmt.Sprintf(`{
			"trigger": "utf8",
			"deltaSize": %d,
			"steps": [],
			"finalText": %q
		}`, size, text))

		stream, err := p.StreamChat(context.Background(), streamRequest("utf8 please"))
		if err != nil {
			t.Fatalf("deltaSize %d: StreamChat: %v", size, err)
		}
		var deltas []string
		for {
			event, nextErr := stream.Next()
			if errors.Is(nextErr, provider.ErrStreamEnd) {
				break
			}
			if nextErr != nil {
				t.Fatalf("deltaSize %d: Next: %v", size, nextErr)
			}
			if event.Kind == provider.EventTextDelta {
				deltas = append(deltas, event.TextDelta)
			}
		}
		_ = stream.Close()

		if got := strings.Join(deltas, ""); got != text {
			t.Fatalf("deltaSize %d: joined deltas %q, want %q", size, got, text)
		}
		for i, delta := range deltas {
			if delta == "" {
				t.Fatalf("deltaSize %d: delta %d is empty", size, i)
			}
			if !utf8.ValidString(delta) {
				t.Fatalf("deltaSize %d: delta %d (%q) splits a rune", size, i, delta)
			}
		}
	}
}

func TestCompleteChatSelectsJSONTextAndTextByResponseFormat(t *testing.T) {
	p := writeScript(t, "fallback.json", `{ "trigger": "", "finalText": "plain", "jsonText": "{\"ok\":true}", "text": "answer text" }`)
	messages := []provider.Message{{Role: provider.RoleUser, Content: "anything"}}
	jsonText, _, err := p.CompleteChat(context.Background(), "fake-model", messages, true)
	if err != nil {
		t.Fatalf("CompleteChat json: %v", err)
	}
	if jsonText != `{"ok":true}` {
		t.Fatalf("json text = %q", jsonText)
	}
	text, _, err := p.CompleteChat(context.Background(), "fake-model", messages, false)
	if err != nil {
		t.Fatalf("CompleteChat text: %v", err)
	}
	if text != "answer text" {
		t.Fatalf("text = %q", text)
	}
}

func TestCompleteChatGeneratesADRSummaryJSON(t *testing.T) {
	p := writeScript(t, "fallback.json", `{ "trigger": "", "finalText": "scripted answer" }`)
	messages := []provider.Message{
		{Role: provider.RoleSystem, Content: "Summarize ADRs. Task marker: decision-forge:adr-summary"},
		{Role: provider.RoleUser, Content: `[{"id":"id-1","title":"Storage Decision"}]`},
	}
	text, usage, err := p.CompleteChat(context.Background(), "fake-model", messages, true)
	if err != nil {
		t.Fatalf("CompleteChat: %v", err)
	}
	if usage.TotalTokens == 0 {
		t.Errorf("usage = %+v, want deterministic token accounting", usage)
	}
	var response struct {
		Summaries []struct {
			ID      string   `json:"id"`
			Summary string   `json:"summary"`
			Labels  []string `json:"labels"`
		} `json:"summaries"`
	}
	if err := json.Unmarshal([]byte(text), &response); err != nil {
		t.Fatalf("summary response is not JSON: %v (%q)", err, text)
	}
	if len(response.Summaries) != 1 {
		t.Fatalf("summaries = %+v, want one", response.Summaries)
	}
	got := response.Summaries[0]
	if got.ID != "id-1" || got.Summary == "" || len(got.Labels) == 0 {
		t.Errorf("summary = %+v, want id, text, and labels", got)
	}
}

func TestEmbeddingsHonoursScriptedEmbedErrorAndBudget(t *testing.T) {
	p := writeScript(t, "embed.json", `{
		"trigger": "outage",
		"embedError": { "code": "provider_error", "message": "embeddings down" },
		"embedFailures": 1,
		"jsonText": "{\"hits\":[]}",
		"text": "answer"
	}`)
	if _, err := p.Embeddings(context.Background(), "fake-model", []string{"query outage", "doc"}); err == nil || !strings.Contains(err.Error(), "embeddings down") {
		t.Fatalf("first Embeddings error = %v, want the scripted outage", err)
	}
	vectors, err := p.Embeddings(context.Background(), "fake-model", []string{"query outage", "doc"})
	if err != nil {
		t.Fatalf("second Embeddings: %v", err)
	}
	if len(vectors) != 2 {
		t.Fatalf("vectors = %d, want 2", len(vectors))
	}
	// CompleteChat still matches the script's chat response fields.
	text, _, err := p.CompleteChat(context.Background(), "fake-model", []provider.Message{{Role: provider.RoleUser, Content: "query outage"}}, true)
	if err != nil {
		t.Fatalf("CompleteChat: %v", err)
	}
	if text != `{"hits":[]}` {
		t.Fatalf("json response = %q", text)
	}
}
