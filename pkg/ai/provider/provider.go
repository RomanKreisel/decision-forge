// Package provider defines the normalized chat-completion streaming seam the
// agent loop consumes. Implementations hide provider wire formats; the loop
// and everything above it only see normalized events.
package provider

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
)

// Message roles as used by OpenAI-compatible chat APIs.
const (
	RoleSystem     = "system"
	RoleUser       = "user"
	RoleAssistant  = "assistant"
	RoleTool       = "tool"
	FinishStop     = "stop"
	FinishToolCall = "tool_calls"
)

// Message is one normalized chat message. ToolCalls is only set on assistant
// messages that requested tool executions; ToolCallID is only set on tool
// result messages.
type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCallID string     `json:"toolCallId,omitempty"`
	ToolCalls  []ToolCall `json:"toolCalls,omitempty"`
}

// ToolCall is one complete tool invocation requested by the model.
type ToolCall struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// ToolDefinition describes one callable tool for the provider request.
type ToolDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

// ChatRequest is one streaming chat-completions request.
type ChatRequest struct {
	Model    string           `json:"model"`
	Messages []Message        `json:"messages"`
	Tools    []ToolDefinition `json:"tools,omitempty"`
	// SessionID is an optional request-scoped conversation session. Providers
	// that route or cache by conversation use it for this request only; it
	// overrides any legacy SetSessionID value without mutating shared state.
	SessionID string `json:"sessionId,omitempty"`
}

// StreamEventKind discriminates normalized stream events.
type StreamEventKind string

// Normalized stream event kinds.
const (
	EventTextDelta StreamEventKind = "text-delta"
	EventToolCall  StreamEventKind = "tool-call"
	EventFinish    StreamEventKind = "finish"
	EventUsage     StreamEventKind = "usage"
)

// ToolCallDelta is one incremental piece of an assembling tool call. Index
// identifies the tool call within the response when the model requests
// several; the stream consumer assembles fragments by index.
type ToolCallDelta struct {
	Index          int    `json:"index"`
	ID             string `json:"id,omitempty"`
	Name           string `json:"name,omitempty"`
	ArgumentsDelta string `json:"argumentsDelta,omitempty"`
}

// StreamEvent is one normalized event from a streaming chat completion.
// Exactly one field is meaningful per kind.
type StreamEvent struct {
	Kind         StreamEventKind `json:"kind"`
	TextDelta    string          `json:"textDelta,omitempty"`
	ToolCall     ToolCallDelta   `json:"toolCall,omitempty"`
	FinishReason string          `json:"finishReason,omitempty"`
	Usage        Usage           `json:"usage,omitempty"`
}

// Usage is provider token accounting. Zero values mean the provider omitted
// usage metadata and callers must fall back to estimation.
type Usage struct {
	PromptTokens     int `json:"promptTokens"`
	CompletionTokens int `json:"completionTokens"`
	TotalTokens      int `json:"totalTokens"`
}

// Empty reports whether the provider omitted usage metadata.
func (u Usage) Empty() bool {
	return u.TotalTokens == 0 && u.PromptTokens == 0 && u.CompletionTokens == 0
}

// Stream is an iterator over normalized stream events. Next returns
// ErrStreamEnd when the stream is exhausted; Close releases transport
// resources and is safe to call multiple times.
type Stream interface {
	Next() (StreamEvent, error)
	Close() error
}

// ErrStreamEnd signals a normal end of stream.
var ErrStreamEnd = errors.New("stream ended")

// StreamError wraps provider failures and classifies them for retry logic.
type StreamError struct {
	// Retryable marks transport failures and rate limits that a caller may
	// retry with backoff.
	Retryable bool
	// StatusCode is the HTTP status when the failure came from a response.
	StatusCode int
	Message    string
}

// Error implements error.
func (e *StreamError) Error() string { return e.Message }

// Provider produces chat completions, streaming or not. It is the only seam
// between the agent loop and any OpenAI-compatible endpoint.
type Provider interface {
	// StreamChat starts a streaming chat completion.
	StreamChat(ctx context.Context, request ChatRequest) (Stream, error)
	// CompleteChat performs a non-streaming completion and returns the text
	// plus usage. It is used for compaction and evaluation tasks.
	CompleteChat(ctx context.Context, model string, messages []Message, jsonResponseFormat bool) (string, Usage, error)
}

// Pricer reports per-token USD prices for cost accounting. ok is false when
// the price is unknown; callers with a cost cap must fail closed instead of
// silently running unpriced. Failed lookups must not be cached.
type Pricer interface {
	PricePerToken(model string) (inputPerToken, outputPerToken float64, ok bool)
}

// ContextPricer is an optional provider capability: a price lookup that honors
// the caller's context so a cancelled run does not leave a catalog request
// running. Providers implementing it are preferred by the agent loop.
type ContextPricer interface {
	PricePerTokenContext(ctx context.Context, model string) (inputPerToken, outputPerToken float64, ok bool)
}

// ContextLengther is an optional provider capability: the model's token
// window. Providers without model metadata simply omit it.
type ContextLengther interface {
	ContextLength(ctx context.Context, model string) (int, bool)
}

// CatalogRole identifies the capability a catalog query requires.
type CatalogRole string

// Catalog roles supported by the model pickers.
const (
	CatalogChat      CatalogRole = "chat"
	CatalogEmbedding CatalogRole = "embedding"
)

// CatalogModel is one role-compatible model from a provider catalog, normalized
// across providers so the Settings pickers do not depend on a wire shape.
//
// Available=false means the provider refuses the model for this client even
// though the catalog lists it. The only current source is OpenCode's
// free tier, which the provider serves exclusively to its own client and
// rejects elsewhere with HTTP 403. Unavailable models stay visible so the user
// sees why they cannot be selected; they are never used as defaults.
type CatalogModel struct {
	ID                      string  `json:"id"`
	Name                    string  `json:"name"`
	Description             string  `json:"description,omitempty"`
	ContextLength           int     `json:"contextLength"`
	PromptPricePerToken     float64 `json:"promptPricePerToken"`
	CompletionPricePerToken float64 `json:"completionPricePerToken"`
	Available               bool    `json:"available"`
	UnavailableReason       string  `json:"unavailableReason,omitempty"`
}

// Catalog lists role-compatible models. Implementations may cache the upstream
// catalog and must not require an API key for public catalog reads.
type Catalog interface {
	Models(ctx context.Context, role CatalogRole, query string) ([]CatalogModel, error)
}

// SessionSetter is the legacy optional provider capability for callers outside
// the chat/aisearch paths (adrsummary, labels). Chat requests use
// ChatRequest.SessionID and context-scoped CompleteChat session IDs instead;
// providers that implement SessionSetter remain compatible with legacy callers.
type SessionSetter interface {
	SetSessionID(string)
}

type sessionIDContextKey struct{}

// WithSessionID attaches a request-scoped conversation session ID to ctx for
// non-streaming completions (compaction, search rerank/answer, previews).
// Embeddings ignore it.
func WithSessionID(ctx context.Context, id string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, sessionIDContextKey{}, id)
}

// SessionIDFromContext returns the request-scoped session ID attached by
// WithSessionID, or "" when none is present.
func SessionIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	id, _ := ctx.Value(sessionIDContextKey{}).(string)
	return id
}

type completionCallBudgetKey struct{}

type completionCallBudget struct {
	remaining atomic.Int64
}

// WithCompletionCallLimit attaches a request-scoped cap on non-streaming
// CompleteChat calls. Tools that trigger expensive side work (list_adrs
// enrichment) use it to bound provider calls regardless of internal retries.
// Contexts without a budget allow unlimited calls.
func WithCompletionCallLimit(ctx context.Context, maxCalls int) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if maxCalls < 0 {
		maxCalls = 0
	}
	budget := &completionCallBudget{}
	budget.remaining.Store(int64(maxCalls))
	return context.WithValue(ctx, completionCallBudgetKey{}, budget)
}

// AllowCompletionCall consumes one unit of the request-scoped completion call
// budget. It returns true when no budget is attached.
func AllowCompletionCall(ctx context.Context) bool {
	if ctx == nil {
		return true
	}
	budget, ok := ctx.Value(completionCallBudgetKey{}).(*completionCallBudget)
	if !ok || budget == nil {
		return true
	}
	return budget.remaining.Add(-1) >= 0
}
