// Package opencode adapts the OpenCode wire client to the normalized
// provider.Provider seam consumed by the agent loop. It is the only place where
// OpenCode's wire shapes, session header, catalog, and error labels are
// translated.
package opencode

import (
	"context"
	"sync"

	"github.com/romankreisel/decision-forge/pkg/ai/openaicompat"
	"github.com/romankreisel/decision-forge/pkg/ai/opencode"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	"github.com/romankreisel/decision-forge/pkg/ai/provider/adapter"
)

// New returns a provider backed by the given OpenCode wire client.
func New(client *opencode.Client) *Adapter {
	return &Adapter{client: client}
}

// Adapter implements provider.Provider, provider.Pricer,
// provider.ContextLengther, provider.Catalog, provider.SessionSetter, and the
// rag.Embedder surface on top of the OpenCode wire client.
type Adapter struct {
	client *opencode.Client

	mu        sync.Mutex
	sessionID string
}

// SetSessionID stores the stable per-conversation session ID sent with chat
// and compaction requests.
func (a *Adapter) SetSessionID(id string) {
	a.mu.Lock()
	a.sessionID = id
	a.mu.Unlock()
}

func (a *Adapter) session() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.sessionID
}

// sessionFor resolves a request-scoped session first (ChatRequest.SessionID or
// context), falling back to the legacy mutable SetSessionID value used by
// callers that have not moved to request-scoped sessions yet.
func (a *Adapter) sessionFor(ctx context.Context, requestSession string) string {
	if requestSession != "" {
		return requestSession
	}
	if id := provider.SessionIDFromContext(ctx); id != "" {
		return id
	}
	return a.session()
}

// StreamChat starts a streaming completion and returns a normalized iterator.
func (a *Adapter) StreamChat(ctx context.Context, request provider.ChatRequest) (provider.Stream, error) {
	stream, err := a.client.StreamChatCompletion(ctx, request.Model, adapter.ToWireMessages(request.Messages), adapter.ToWireTools(request.Tools), openaicompat.ChatOptions{
		SessionID: a.sessionFor(ctx, request.SessionID),
	})
	if err != nil {
		return nil, adapter.NormalizeError(err)
	}
	return adapter.NewStream(stream), nil
}

// CompleteChat performs a non-streaming completion, used by compaction,
// summaries, previews, and the connection test.
func (a *Adapter) CompleteChat(ctx context.Context, model string, messages []provider.Message, jsonResponseFormat bool) (string, provider.Usage, error) {
	if !provider.AllowCompletionCall(ctx) {
		return "", provider.Usage{}, &provider.StreamError{Message: "completion call budget exceeded"}
	}
	text, usage, err := a.client.ChatCompletionWithUsage(ctx, model, adapter.ToWireMessages(messages), jsonResponseFormat, openaicompat.ChatOptions{
		SessionID: a.sessionFor(ctx, ""),
	})
	if err != nil {
		return "", provider.Usage{}, adapter.NormalizeError(err)
	}
	return text, adapter.ToUsage(usage), nil
}

// Embeddings embeds complete documents and queries. Embedding requests never
// carry the chat session header.
func (a *Adapter) Embeddings(ctx context.Context, model string, inputs []string) ([][]float64, error) {
	return a.client.Embeddings(ctx, model, inputs)
}

// ContextLength exposes the model's token window from the cached catalog.
func (a *Adapter) ContextLength(ctx context.Context, model string) (int, bool) {
	return a.client.ContextLength(ctx, model)
}

// PricePerToken resolves per-token USD prices from the OpenCode catalog.
func (a *Adapter) PricePerToken(model string) (float64, float64, bool) {
	return a.client.PricePerToken(model)
}

// PricePerTokenContext resolves per-token USD prices using ctx for the catalog
// request. Failed lookups are not cached by the catalog client.
func (a *Adapter) PricePerTokenContext(ctx context.Context, model string) (float64, float64, bool) {
	return a.client.PricePerTokenContext(ctx, model)
}

// Models returns the provider-neutral catalog, including free-tier models marked
// unavailable.
func (a *Adapter) Models(ctx context.Context, role provider.CatalogRole, query string) ([]provider.CatalogModel, error) {
	models, err := a.client.Models(ctx, role, query)
	if err != nil {
		return nil, err
	}
	out := make([]provider.CatalogModel, 0, len(models))
	for _, model := range models {
		out = append(out, provider.CatalogModel{
			ID: model.ID, Name: model.Name, Description: model.Description,
			ContextLength:           model.ContextLength,
			PromptPricePerToken:     model.PromptPricePerToken,
			CompletionPricePerToken: model.CompletionPricePerToken,
			Available:               model.Available,
			UnavailableReason:       model.UnavailableReason,
		})
	}
	return out, nil
}
