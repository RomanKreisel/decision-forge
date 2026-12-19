package api

import "net/http"

// ChatBody is the request body of POST /api/ai/chat. The SPA consumes the SSE
// stream by default; stream=false selects the JSON fallback that returns the
// full event sequence in one response and produces the identical outcome.
type ChatBody struct {
	Message string `json:"message" minLength:"1" doc:"The user's chat message"`
	Stream  *bool  `json:"stream" required:"false" doc:"Set false to receive the JSON fallback instead of an SSE stream"`
	Context *struct {
		AdrID      string `json:"adrId" required:"false" doc:"ADR UUID currently open in the editor, if any"`
		View       string `json:"view" required:"false" doc:"SPA surface: list, reader, editor, new-adr, settings"`
		Mode       string `json:"mode" required:"false" enum:"read,edit" doc:"Agent mode; read registers no write tools and defaults to edit"`
		DirtyAdrID string `json:"dirtyAdrId" required:"false" doc:"Open ADR with unsaved editor changes, if any"`
	} `json:"context" required:"false" doc:"Run-scoped UI context; never persisted into the transcript"`
}

// ChatResultItemBody is one structured tool result shown as a clickable list.
type ChatResultItemBody struct {
	Reference string `json:"reference" doc:"Link target: adr:// reference or URL"`
	Title     string `json:"title" doc:"Result title"`
	Snippet   string `json:"snippet" required:"false" doc:"Short excerpt"`
	Score     string `json:"score" required:"false" doc:"Retrieval score"`
}

// ChatToolBody is one tool call carried by the history or the event stream.
type ChatToolBody struct {
	Name       string               `json:"name" doc:"Namespaced tool name"`
	OK         bool                 `json:"ok" doc:"Whether the tool call succeeded"`
	Summary    string               `json:"summary" doc:"Human-readable action or result recap shown in the tool chip"`
	Error      string               `json:"error" required:"false" doc:"Failure detail when ok is false; clients must show it"`
	Detail     string               `json:"detail,omitempty" required:"false" doc:"Optional expanded detail persisted with the tool call, for example an interview question and its answer"`
	DurationMs int64                `json:"durationMs" required:"false" doc:"Tool duration in milliseconds, when known"`
	Results    []ChatResultItemBody `json:"results" required:"false" doc:"Structured results for search-shaped tools"`
}

// ChatErrorBody is a normalized run error.
type ChatErrorBody struct {
	Code    string `json:"code" doc:"Stable error code, e.g. budget_exceeded, cancelled, provider_error"`
	Message string `json:"message" doc:"Human-readable detail"`
}

// ChatUsageBody is provider token accounting for one run.
type ChatUsageBody struct {
	PromptTokens     int `json:"promptTokens" doc:"Prompt tokens"`
	CompletionTokens int `json:"completionTokens" doc:"Completion tokens"`
	TotalTokens      int `json:"totalTokens" doc:"Total tokens"`
}

// ChatTurnPartBody is one ordered piece of an assistant turn.
type ChatTurnPartBody struct {
	Kind string        `json:"kind" enum:"text,tool" doc:"Part kind"`
	Text string        `json:"text" required:"false" doc:"Markdown text for a text part"`
	Tool *ChatToolBody `json:"tool" required:"false" doc:"Tool call for a tool part"`
}

// ChatTurnBody is one persisted conversation turn.
type ChatTurnBody struct {
	Role      string             `json:"role" enum:"user,assistant,summary" doc:"Turn role"`
	Content   string             `json:"content" doc:"Turn content; a summary turn holds the compaction summary"`
	Model     string             `json:"model" required:"false" doc:"Chat model used for assistant turns"`
	Timestamp string             `json:"timestamp" doc:"RFC 3339 timestamp"`
	Tools     []ChatToolBody     `json:"tools" required:"false" doc:"Tool calls of assistant turns"`
	Parts     []ChatTurnPartBody `json:"parts" required:"false" doc:"Ordered text and tool parts of assistant turns"`
	Usage     ChatUsageBody      `json:"usage" required:"false" doc:"Token usage of assistant turns"`
	CostUSD   float64            `json:"costUsd" required:"false" doc:"Estimated cost in USD"`
	Cancelled bool               `json:"cancelled" required:"false" doc:"Whether a cancelled request cut this assistant turn short"`
	Error     *ChatErrorBody     `json:"error" required:"false" doc:"Normalized run error, if any"`
}

// GetChatHistoryInput selects the persisted conversation (no parameters).
type GetChatHistoryInput struct{}

// GetChatHistoryOutput is the response of GET /api/ai/chat/history.
type GetChatHistoryOutput struct {
	Body []ChatTurnBody
}

// ClearChatHistoryInput clears the persisted conversation (no parameters).
type ClearChatHistoryInput struct{}

// ClearChatHistoryOutput is the response of DELETE /api/ai/chat/history.
type ClearChatHistoryOutput struct {
	Body ClearBody
}

// ClearBody is the response body of the clear endpoint. SettledChanges names
// how many pending changes became permanent when the conversation was cleared.
type ClearBody struct {
	Cleared        bool `json:"cleared" doc:"Whether the conversation was cleared"`
	SettledChanges int  `json:"settledChanges" doc:"Pending changes kept and dropped from the undo store"`
}

// ChatDecisionBody answers a change.dirty-target question for one live run.
type ChatDecisionBody struct {
	RunID  string `json:"runId" doc:"Run that asked the question"`
	Action string `json:"action" enum:"save,decline" doc:"Save the open ADR and retry, or decline the write"`
}

// ChatDecisionInput is the request of POST /api/ai/chat/decision.
type ChatDecisionInput struct {
	Body ChatDecisionBody
}

// ChatDecisionResultBody reports whether the answer was delivered to a live
// run. A duplicate answer is accepted idempotently.
type ChatDecisionResultBody struct {
	Accepted bool `json:"accepted" doc:"Whether the decision was delivered to the live run"`
}

// ChatDecisionOutput is the response of POST /api/ai/chat/decision.
type ChatDecisionOutput struct {
	Body ChatDecisionResultBody
}

// ChatAnswerBody answers a question.asked event for one live run.
type ChatAnswerBody struct {
	RunID      string   `json:"runId" doc:"Run that asked the question"`
	QuestionID string   `json:"questionId" doc:"Question ID from the question.asked event"`
	Selected   []string `json:"selected,omitempty" doc:"Selected option labels; omit for a free-text or skipped answer"`
	Text       string   `json:"text,omitempty" doc:"Free-text answer when the question allows it"`
	Skipped    bool     `json:"skipped,omitempty" doc:"Skip the question"`
}

// ChatAnswerInput is the request of POST /api/ai/chat/answer.
type ChatAnswerInput struct {
	Body ChatAnswerBody
}

// ChatAnswerResultBody reports whether the answer was delivered to a live run.
type ChatAnswerResultBody struct {
	Accepted bool `json:"accepted" doc:"Whether the answer was delivered to the live run"`
}

// ChatAnswerOutput is the response of POST /api/ai/chat/answer.
type ChatAnswerOutput struct {
	Body ChatAnswerResultBody
}

// ChatEventBody documents one event in the POST /api/ai/chat response. The
// stream sends these flat objects as SSE data; stream=false returns an array
// of the same objects. Which optional fields are meaningful depends on Type.
type ChatEventBody struct {
	Type        string               `json:"type" doc:"Event name: run.started, message.delta, tool.started, tool.finished, change.applied, context.usage, change.dirty-target, question.asked, ui.open, run.finished, run.error"`
	RunID       string               `json:"runId,omitempty" required:"false" doc:"Live run identifier when relevant"`
	TurnID      string               `json:"turnId,omitempty" required:"false" doc:"Turn identifier when relevant"`
	Model       string               `json:"model,omitempty" required:"false" doc:"Effective chat model"`
	Delta       string               `json:"delta,omitempty" required:"false" doc:"Text delta for message.delta"`
	ToolName    string               `json:"toolName,omitempty" required:"false" doc:"Tool name for tool events"`
	ToolOK      bool                 `json:"toolOk,omitempty" required:"false" doc:"Tool success flag"`
	ToolSummary string               `json:"toolSummary,omitempty" required:"false" doc:"Human-readable tool summary"`
	ToolError   string               `json:"toolError,omitempty" required:"false" doc:"Tool failure detail"`
	ToolDetail  string               `json:"toolDetail,omitempty" required:"false" doc:"Optional expanded tool detail"`
	DurationMs  int64                `json:"durationMs,omitempty" required:"false" doc:"Tool duration in milliseconds"`
	Results     []ChatResultItemBody `json:"results,omitempty" required:"false" doc:"Structured tool results"`
	GroupID     string               `json:"groupId,omitempty" required:"false" doc:"Change group identifier"`
	Summary     string               `json:"summary,omitempty" required:"false" doc:"Human-readable summary"`
	Added       int                  `json:"added,omitempty" required:"false" doc:"Added line count"`
	Removed     int                  `json:"removed,omitempty" required:"false" doc:"Removed line count"`
	Target      string               `json:"target,omitempty" required:"false" doc:"Navigation target"`
	Label       string               `json:"label,omitempty" required:"false" doc:"Navigation label"`
	URL         string               `json:"url,omitempty" required:"false" doc:"Navigation URL"`
	AdrID       string               `json:"adrId,omitempty" required:"false" doc:"ADR identifier when relevant"`
	Title       string               `json:"title,omitempty" required:"false" doc:"Title when relevant"`
	QuestionID  string               `json:"questionId,omitempty" required:"false" doc:"Question identifier for question.asked"`
	Question    string               `json:"question,omitempty" required:"false" doc:"Question text for question.asked"`
	Options     []string             `json:"options,omitempty" required:"false" doc:"Answer options for question.asked"`
	AllowText   bool                 `json:"allowText,omitempty" required:"false" doc:"Whether free text is allowed"`
	Multiple    bool                 `json:"multiple,omitempty" required:"false" doc:"Whether multiple options may be selected"`
	UsedTokens  int                  `json:"usedTokens,omitempty" required:"false" doc:"Estimated context tokens used"`
	LimitTokens int                  `json:"limitTokens,omitempty" required:"false" doc:"Model context token limit"`
	Estimated   bool                 `json:"estimated,omitempty" required:"false" doc:"Whether token usage was estimated"`
	Usage       ChatUsageBody        `json:"usage,omitempty" required:"false" doc:"Run token usage for run.finished"`
	CostUSD     float64              `json:"costUsd,omitempty" required:"false" doc:"Estimated run cost in USD"`
	Error       *ChatErrorBody       `json:"error,omitempty" required:"false" doc:"Normalized run error for run.error"`
}

// rawHandler is implemented by raw HTTP endpoints exempt from huma routing;
// the API layer registers their method directly on the mux with the same
// middleware chain.
type rawHandler interface {
	Chat(w http.ResponseWriter, r *http.Request)
}
