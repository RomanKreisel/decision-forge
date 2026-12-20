// Package openrouter adapts the thin OpenRouter wire client to the normalized
// provider.Provider seam consumed by the agent loop. It is the only place where
// OpenRouter wire shapes are translated.
package openrouter

import (
	"context"
	"sync"

	"github.com/romankreisel/decision-forge/pkg/ai/openrouter"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	"github.com/romankreisel/decision-forge/pkg/ai/provider/adapter"
)

// New returns a provider backed by the given wire client.
func New(client *openrouter.Client) *Adapter {
	return &Adapter{client: client}
}

// Adapter implements provider.Provider, provider.Pricer,
// provider.ContextLengther, and provider.Catalog on top of the OpenRouter wire
// client.
type Adapter struct {
	client *openrouter.Client

	priceMu   sync.Mutex
	priceCash map[string]priceEntry
}

type priceEntry struct {
	prompt     float64
	completion float64
}

// StreamChat starts a streaming completion and returns a normalized iterator.
func (a *Adapter) StreamChat(ctx context.Context, request provider.ChatRequest) (provider.Stream, error) {
	stream, err := a.client.StreamChatCompletion(ctx, request.Model, adapter.ToWireMessages(request.Messages), adapter.ToWireTools(request.Tools))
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
	text, usage, err := a.client.ChatCompletionWithUsage(ctx, model, adapter.ToWireMessages(messages), jsonResponseFormat)
	if err != nil {
		return "", provider.Usage{}, adapter.NormalizeError(err)
	}
	return text, adapter.ToUsage(usage), nil
}

// ContextLength exposes the model's token window from the wire client's cached
// catalog.
func (a *Adapter) ContextLength(ctx context.Context, model string) (int, bool) {
	return a.client.ContextLength(ctx, model)
}

// PricePerToken resolves per-token USD prices from the OpenRouter catalog.
func (a *Adapter) PricePerToken(model string) (float64, float64, bool) {
	return a.PricePerTokenContext(context.Background(), model)
}

// PricePerTokenContext resolves per-token USD prices using ctx for the catalog
// request. Successful lookups are cached; failures and missing models are not,
// so a transient outage or newly listed model never disables cost accounting
// for the rest of the process.
func (a *Adapter) PricePerTokenContext(ctx context.Context, model string) (float64, float64, bool) {
	a.priceMu.Lock()
	entry, ok := a.priceCash[model]
	a.priceMu.Unlock()
	if ok {
		return entry.prompt, entry.completion, true
	}
	if ctx == nil {
		ctx = context.Background()
	}
	prompt, completion, found := a.lookupPrice(ctx, model)
	if !found {
		return 0, 0, false
	}
	a.priceMu.Lock()
	if a.priceCash == nil {
		a.priceCash = make(map[string]priceEntry)
	}
	if _, exists := a.priceCash[model]; !exists {
		a.priceCash[model] = priceEntry{prompt: prompt, completion: completion}
	}
	a.priceMu.Unlock()
	return prompt, completion, true
}

// Models returns the provider-neutral catalog. Every OpenRouter model is
// available to API clients; the free-tier restriction is OpenCode-specific.
func (a *Adapter) Models(ctx context.Context, role provider.CatalogRole, query string) ([]provider.CatalogModel, error) {
	wireRole := openrouter.ChatRole
	if role == provider.CatalogEmbedding {
		wireRole = openrouter.EmbeddingRole
	}
	models, err := a.client.Models(ctx, wireRole, query)
	if err != nil {
		return nil, err
	}
	out := make([]provider.CatalogModel, 0, len(models))
	for _, model := range models {
		prompt, promptErr := openrouter.ParsePrice(model.PromptPricePerToken)
		completion, completionErr := openrouter.ParsePrice(model.CompletionPricePerToken)
		if promptErr != nil || completionErr != nil {
			prompt, completion = 0, 0
		}
		out = append(out, provider.CatalogModel{
			ID: model.ID, Name: model.Name, Description: model.Description,
			ContextLength:           model.ContextLength,
			PromptPricePerToken:     prompt,
			CompletionPricePerToken: completion,
			Available:               true,
		})
	}
	return out, nil
}

func (a *Adapter) lookupPrice(ctx context.Context, model string) (float64, float64, bool) {
	candidate, found, err := a.client.ModelByID(ctx, openrouter.ChatRole, model)
	if err != nil || !found {
		return 0, 0, false
	}
	prompt, promptErr := openrouter.ParsePrice(candidate.PromptPricePerToken)
	completion, completionErr := openrouter.ParsePrice(candidate.CompletionPricePerToken)
	if promptErr != nil || completionErr != nil {
		return 0, 0, false
	}
	return prompt, completion, true
}
