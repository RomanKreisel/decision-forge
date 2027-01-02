// Package compatible adapts the generic OpenAI-compatible client to the
// normalized provider.Provider seam consumed by the agent loop.
package compatible

import (
	"context"

	"github.com/romankreisel/decision-forge/pkg/ai/compatible"
	"github.com/romankreisel/decision-forge/pkg/ai/openaicompat"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	"github.com/romankreisel/decision-forge/pkg/ai/provider/adapter"
)

// New returns a provider backed by the given compatible client.
func New(client *compatible.Client) *Adapter {
	return &Adapter{client: client}
}

// Adapter implements provider.Provider, provider.Pricer, provider.Catalog, and
// the rag.Embedder surface on top of the compatible client.
type Adapter struct {
	client *compatible.Client
}

// StreamChat starts a streaming completion and returns a normalized iterator.
func (a *Adapter) StreamChat(ctx context.Context, request provider.ChatRequest) (provider.Stream, error) {
	stream, err := a.client.StreamChatCompletion(ctx, request.Model, adapter.ToWireMessages(request.Messages), adapter.ToWireTools(request.Tools), openaicompat.ChatOptions{})
	if err != nil {
		return nil, adapter.NormalizeError(err)
	}
	return adapter.NewStream(stream), nil
}

// CompleteChat performs a non-streaming completion.
func (a *Adapter) CompleteChat(ctx context.Context, model string, messages []provider.Message, jsonResponseFormat bool) (string, provider.Usage, error) {
	if !provider.AllowCompletionCall(ctx) {
		return "", provider.Usage{}, &provider.StreamError{Message: "completion call budget exceeded"}
	}
	text, usage, err := a.client.ChatCompletionWithUsage(ctx, model, adapter.ToWireMessages(messages), jsonResponseFormat, openaicompat.ChatOptions{})
	if err != nil {
		return "", provider.Usage{}, adapter.NormalizeError(err)
	}
	return text, adapter.ToUsage(usage), nil
}

// Embeddings embeds complete documents and queries.
func (a *Adapter) Embeddings(ctx context.Context, model string, inputs []string) ([][]float64, error) {
	return a.client.Embeddings(ctx, model, inputs)
}

// PricePerToken reports zero cost for unpriced compatible endpoints.
func (a *Adapter) PricePerToken(model string) (float64, float64, bool) {
	return a.client.PricePerToken(model)
}

// PricePerTokenContext reports zero cost for unpriced compatible endpoints.
func (a *Adapter) PricePerTokenContext(ctx context.Context, model string) (float64, float64, bool) {
	return a.client.PricePerTokenContext(ctx, model)
}

// Models returns the provider-neutral catalog.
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
