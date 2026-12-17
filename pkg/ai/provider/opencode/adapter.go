// Package opencode adapts the OpenCode wire client to the normalized
// provider.Provider seam consumed by the agent loop. It is the only place where
// OpenCode's wire shapes, session header, catalog, and error labels are
// translated.
package opencode

import (
	"context"
	"errors"
	"sync"

	"github.com/romankreisel/decision-forge/pkg/ai/openaicompat"
	"github.com/romankreisel/decision-forge/pkg/ai/opencode"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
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

// StreamChat starts a streaming completion and returns a normalized iterator.
func (a *Adapter) StreamChat(ctx context.Context, request provider.ChatRequest) (provider.Stream, error) {
	wireTools := make([]openaicompat.ToolSchema, 0, len(request.Tools))
	for _, tool := range request.Tools {
		wireTools = append(wireTools, openaicompat.ToolSchema{
			Name: tool.Name, Description: tool.Description, Parameters: tool.Parameters,
		})
	}
	stream, err := a.client.StreamChatCompletion(ctx, request.Model, toWireMessages(request.Messages), wireTools, openaicompat.ChatOptions{
		SessionID: a.session(),
	})
	if err != nil {
		return nil, normalizeStreamError(err)
	}
	return &normalizingStream{source: stream}, nil
}

// CompleteChat performs a non-streaming completion, used by compaction,
// summaries, previews, and the connection test.
func (a *Adapter) CompleteChat(ctx context.Context, model string, messages []provider.Message, jsonResponseFormat bool) (string, provider.Usage, error) {
	text, usage, err := a.client.ChatCompletionWithUsage(ctx, model, toWireMessages(messages), jsonResponseFormat, openaicompat.ChatOptions{
		SessionID: a.session(),
	})
	if err != nil {
		var httpErr *openaicompat.HTTPError
		if errors.As(err, &httpErr) {
			return "", provider.Usage{}, &provider.StreamError{
				Retryable:  false,
				StatusCode: httpErr.StatusCode,
				Message:    httpErr.Message,
			}
		}
		return "", provider.Usage{}, err
	}
	return text, provider.Usage{
		PromptTokens: usage.PromptTokens, CompletionTokens: usage.CompletionTokens, TotalTokens: usage.TotalTokens,
	}, nil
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

// normalizeStreamError converts the shared wire client's StreamError into the
// normalized provider.StreamError so the agent loop classifies HTTP 401/403 as
// a rejected key instead of an opaque provider error.
func normalizeStreamError(err error) error {
	var wireErr *openaicompat.StreamError
	if !errors.As(err, &wireErr) {
		var httpErr *openaicompat.HTTPError
		if errors.As(err, &httpErr) {
			return &provider.StreamError{Retryable: false, StatusCode: httpErr.StatusCode, Message: httpErr.Message}
		}
		return err
	}
	return &provider.StreamError{Retryable: wireErr.Retryable, StatusCode: wireErr.StatusCode, Message: wireErr.Message}
}

// normalizingStream converts wire chunks to normalized stream events.
type normalizingStream struct {
	source  *openaicompat.ChatStream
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
