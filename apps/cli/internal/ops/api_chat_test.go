package ops

import (
	"context"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/ai/agent"
	"github.com/romankreisel/decision-forge/pkg/ai/chat"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
)

// TestTurnToBodyToolErrors guards the projection rule that a failed tool keeps
// its action label and exposes the failure detail separately. Rows persisted
// before ToolError existed stored the failure text in Summary; those must stay
// explainable after a reload instead of losing the reason.
func TestTurnToBodyToolErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		tool        chat.TurnTool
		wantOK      bool
		wantSummary string
		wantError   string
	}{
		{
			name: "failed tool with separate error",
			tool: chat.TurnTool{
				Name:    "decision-forge.read_adr",
				OK:      false,
				Summary: "reference=adr://x",
				Error:   `resolve ADR "adr://x": no ADR with UUID prefix "x"`,
			},
			wantSummary: "reference=adr://x",
			wantError:   `resolve ADR "adr://x": no ADR with UUID prefix "x"`,
		},
		{
			name: "legacy failed tool stored the error in summary",
			tool: chat.TurnTool{
				Name:    "decision-forge.read_adr",
				OK:      false,
				Summary: `resolve ADR "adr://x": no ADR with UUID prefix "x"`,
			},
			wantSummary: "",
			wantError:   `resolve ADR "adr://x": no ADR with UUID prefix "x"`,
		},
		{
			name: "successful tool has no error",
			tool: chat.TurnTool{
				Name:    "decision-forge.search_adrs",
				OK:      true,
				Summary: "search: 2 results",
			},
			wantOK:      true,
			wantSummary: "search: 2 results",
			wantError:   "",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			body := turnToBody(chat.Turn{
				Role:  "assistant",
				Tools: []chat.TurnTool{test.tool},
			})
			if len(body.Tools) != 1 {
				t.Fatalf("tools = %d, want 1", len(body.Tools))
			}
			tool := body.Tools[0]
			if tool.Summary != test.wantSummary {
				t.Errorf("summary = %q, want %q", tool.Summary, test.wantSummary)
			}
			if tool.Error != test.wantError {
				t.Errorf("error = %q, want %q", tool.Error, test.wantError)
			}
			if tool.OK != test.wantOK {
				t.Errorf("ok = %v, want %v", tool.OK, test.wantOK)
			}
		})
	}
}

// TestTurnToBodyToolResultsKeepsStructuredHits pins the result list projection
// used by search-shaped tool chips.
func TestTurnToBodyToolResultsKeepsStructuredHits(t *testing.T) {
	t.Parallel()
	body := turnToBody(chat.Turn{
		Role: "assistant",
		Tools: []chat.TurnTool{{
			Name:    "decision-forge.search_adrs",
			OK:      true,
			Summary: "search: 1 result",
			Results: []agent.ResultItem{{Reference: "adr://a", Title: "ADR A", Snippet: "excerpt", Score: "0.9"}},
		}},
	})
	if len(body.Tools) != 1 || len(body.Tools[0].Results) != 1 {
		t.Fatalf("results = %+v, want one item", body.Tools)
	}
	got := body.Tools[0].Results[0]
	if got.Reference != "adr://a" || got.Title != "ADR A" || got.Snippet != "excerpt" || got.Score != "0.9" {
		t.Errorf("result = %+v, want the structured hit", got)
	}
	if body.Tools[0].Error != "" {
		t.Errorf("error = %q, want empty for a successful tool", body.Tools[0].Error)
	}
}

func TestTurnToBodyKeepsToolDuration(t *testing.T) {
	t.Parallel()
	body := turnToBody(chat.Turn{
		Role: "assistant",
		Tools: []chat.TurnTool{{
			Name:       "decision-forge.read_adr",
			OK:         true,
			Summary:    `read "One"`,
			DurationMs: 1234,
		}},
	})
	if len(body.Tools) != 1 || body.Tools[0].DurationMs != 1234 {
		t.Fatalf("tool duration = %+v, want 1234ms", body.Tools)
	}
}

type fixedCompleter struct {
	usage provider.Usage
}

func (c fixedCompleter) CompleteChat(context.Context, string, []provider.Message, bool) (string, provider.Usage, error) {
	return "ok", c.usage, nil
}

func TestUsageRecordingCompleterReportsUsageToRunRecorder(t *testing.T) {
	var gotModel string
	var gotUsage provider.Usage
	ctx := agent.WithUsageRecorder(context.Background(), func(model string, usage provider.Usage) {
		gotModel = model
		gotUsage = usage
	})
	completer := usageRecordingCompleter{inner: fixedCompleter{
		usage: provider.Usage{PromptTokens: 120, CompletionTokens: 30, TotalTokens: 150},
	}}
	text, usage, err := completer.CompleteChat(ctx, "summary-model", nil, false)
	if err != nil || text != "ok" {
		t.Fatalf("CompleteChat = %q, %v", text, err)
	}
	if usage.TotalTokens != 150 {
		t.Fatalf("returned usage = %+v", usage)
	}
	if gotModel != "summary-model" || gotUsage.PromptTokens != 120 || gotUsage.CompletionTokens != 30 {
		t.Fatalf("recorded model=%q usage=%+v, want the summary call", gotModel, gotUsage)
	}
}
