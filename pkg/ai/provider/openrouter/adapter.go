// Package openrouter adapts the thin OpenRouter wire client to the normalized
// provider.Provider seam consumed by the agent loop. It is the only place where
// OpenRouter wire shapes are translated.
package openrouter

import (
	"context"
	"errors"
	"sync"

	"github.com/romankreisel/decision-forge/pkg/ai/openaicompat"
	"github.com/romankreisel/decision-forge/pkg/ai/openrouter"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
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
	ok         bool
}

// StreamChat starts a streaming completion and returns a normalized iterator.
func (a *Adapter) StreamChat(ctx context.Context, request provider.ChatRequest) (provider.Stream, error) {
	wireMessages := toWireMessages(request.Messages)
	wireTools := make([]openrouter.ToolSchema, 0, len(request.Tools))
	for _, tool := range request.Tools {
		wireTools = append(wireTools, openrouter.ToolSchema{
			Name: tool.Name, Description: tool.Description, Parameters: tool.Parameters,
		})
	}
	stream, err := a.client.StreamChatCompletion(ctx, request.Model, wireMessages, wireTools)
	if err != nil {
		return nil, normalizeStreamError(err)
	}
	return &normalizingStream{source: stream}, nil
}

// normalizeStreamError converts the wire client's StreamError into the
// normalized provider.StreamError so callers (the agent loop's error-code
// mapping) see the HTTP status regardless of where the failure happened.
func normalizeStreamError(err error) error {
	var wireErr *openaicompat.StreamError
	if !errors.As(err, &wireErr) {
		return err
	}
	return &provider.StreamError{Retryable: wireErr.Retryable, StatusCode: wireErr.StatusCode, Message: wireErr.Message}
}

// CompleteChat performs a non-streaming completion.
func (a *Adapter) CompleteChat(ctx context.Context, model string, messages []provider.Message, jsonResponseFormat bool) (string, provider.Usage, error) {
	text, usage, err := a.client.ChatCompletionWithUsage(ctx, model, toWireMessages(messages), jsonResponseFormat)
	if err != nil {
		return "", provider.Usage{}, err
	}
	return text, provider.Usage{
		PromptTokens: usage.PromptTokens, CompletionTokens: usage.CompletionTokens, TotalTokens: usage.TotalTokens,
	}, nil
}

// ContextLength exposes the model's token window from the wire client's cached
// catalog.
func (a *Adapter) ContextLength(ctx context.Context, model string) (int, bool) {
	return a.client.ContextLength(ctx, model)
}

// PricePerToken resolves per-token USD prices from the OpenRouter catalog.
func (a *Adapter) PricePerToken(model string) (float64, float64, bool) {
	a.priceMu.Lock()
	entry, ok := a.priceCash[model]
	a.priceMu.Unlock()
	if ok {
		return entry.prompt, entry.completion, entry.ok
	}
	prompt, completion, found := a.lookupPrice(model)
	a.priceMu.Lock()
	if a.priceCash == nil {
		a.priceCash = make(map[string]priceEntry)
	}
	a.priceCash[model] = priceEntry{prompt: prompt, completion: completion, ok: found}
	a.priceMu.Unlock()
	return prompt, completion, found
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

func (a *Adapter) lookupPrice(model string) (float64, float64, bool) {
	models, err := a.client.Models(context.Background(), openrouter.ChatRole, model)
	if err != nil {
		return 0, 0, false
	}
	for _, candidate := range models {
		if candidate.ID != model {
			continue
		}
		prompt, promptErr := openrouter.ParsePrice(candidate.PromptPricePerToken)
		completion, completionErr := openrouter.ParsePrice(candidate.CompletionPricePerToken)
		if promptErr != nil || completionErr != nil {
			return 0, 0, false
		}
		return prompt, completion, true
	}
	return 0, 0, false
}

// normalizingStream converts wire chunks to normalized stream events.
type normalizingStream struct {
	source  *openrouter.ChatStream
	pending *provider.StreamEvent
}

// Next returns the next normalized event or provider.ErrStreamEnd.
func (s *normalizingStream) Next() (provider.StreamEvent, error) {
	for {
		if s.pending != nil {
			event := *s.pending
			s.pending = nil
			return event, nil
		}
		chunk, err := s.source.Next()
		if err != nil {
			var streamErr *openaicompat.StreamError
			if errors.As(err, &streamErr) {
				return provider.StreamEvent{}, normalizeStreamError(streamErr)
			}
			return provider.StreamEvent{}, err
		}
		if chunk == nil {
			return provider.StreamEvent{}, provider.ErrStreamEnd
		}
		if len(chunk.Choices) == 0 {
			// Usage-only final chunks have no choices.
			if chunk.Usage != nil && !usageEmpty(*chunk.Usage) {
				return provider.StreamEvent{Kind: provider.EventUsage, Usage: toUsage(*chunk.Usage)}, nil
			}
			continue
		}
		choice := chunk.Choices[0]
		delta := choice.Delta
		if delta.Content != "" {
			return provider.StreamEvent{Kind: provider.EventTextDelta, TextDelta: delta.Content}, nil
		}
		if len(delta.ToolCalls) > 0 {
			call := delta.ToolCalls[0]
			if choice.FinishReason != nil && *choice.FinishReason != "" {
				// A chunk may carry the final tool-call fragment and the finish
				// reason together; emit the finish reason on the next call so
				// the loop never loses it.
				finish := provider.StreamEvent{Kind: provider.EventFinish, FinishReason: *choice.FinishReason}
				s.pending = &finish
			}
			return provider.StreamEvent{Kind: provider.EventToolCall, ToolCall: provider.ToolCallDelta{
				Index: call.Index, ID: call.ID, Name: call.Function.Name, ArgumentsDelta: call.Function.Arguments,
			}}, nil
		}
		if choice.FinishReason != nil && *choice.FinishReason != "" {
			return provider.StreamEvent{Kind: provider.EventFinish, FinishReason: *choice.FinishReason}, nil
		}
		if chunk.Usage != nil && !usageEmpty(*chunk.Usage) {
			return provider.StreamEvent{Kind: provider.EventUsage, Usage: toUsage(*chunk.Usage)}, nil
		}
	}
}

// Close releases the transport resources of the underlying stream.
func (s *normalizingStream) Close() error {
	s.source.Close()
	return nil
}

func usageEmpty(u openaicompat.Usage) bool {
	return u.PromptTokens == 0 && u.CompletionTokens == 0 && u.TotalTokens == 0
}

func toUsage(u openaicompat.Usage) provider.Usage {
	return provider.Usage{PromptTokens: u.PromptTokens, CompletionTokens: u.CompletionTokens, TotalTokens: u.TotalTokens}
}

// toWireMessages converts normalized messages into the wire shape.
func toWireMessages(messages []provider.Message) []openaicompat.ChatMessage {
	out := make([]openaicompat.ChatMessage, 0, len(messages))
	for _, message := range messages {
		wire := openaicompat.ChatMessage{Role: message.Role, Content: message.Content, ToolCallID: message.ToolCallID}
		for _, call := range message.ToolCalls {
			wire.ToolCalls = append(wire.ToolCalls, openaicompat.ToolCallBody{
				ID: call.ID, Type: "function",
				Function: openaicompat.ToolFunctionBody{Name: call.Name, Arguments: call.Arguments},
			})
		}
		out = append(out, wire)
	}
	return out
}
