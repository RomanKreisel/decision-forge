// Package adapter holds the provider-neutral mapping shared by the
// OpenAI-compatible provider adapters: wire message/tool conversion, usage
// translation, error normalization, and the normalizing stream wrapper.
package adapter

import (
	"errors"

	"github.com/romankreisel/decision-forge/pkg/ai/openaicompat"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
)

// ToWireMessages converts normalized messages into the OpenAI-compatible wire
// shape. Assistant tool calls become OpenAI function envelopes.
func ToWireMessages(messages []provider.Message) []openaicompat.ChatMessage {
	out := make([]openaicompat.ChatMessage, 0, len(messages))
	for _, message := range messages {
		wire := openaicompat.ChatMessage{
			Role:       message.Role,
			Content:    message.Content,
			ToolCallID: message.ToolCallID,
		}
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

// ToWireTools converts normalized tool definitions into the OpenAI function
// tool envelope.
func ToWireTools(tools []provider.ToolDefinition) []openaicompat.ToolSchema {
	out := make([]openaicompat.ToolSchema, 0, len(tools))
	for _, tool := range tools {
		out = append(out, openaicompat.ToolSchema{
			Name: tool.Name, Description: tool.Description, Parameters: tool.Parameters,
		})
	}
	return out
}

// ToUsage converts wire usage into normalized usage.
func ToUsage(u openaicompat.Usage) provider.Usage {
	return provider.Usage{
		PromptTokens: u.PromptTokens, CompletionTokens: u.CompletionTokens, TotalTokens: u.TotalTokens,
	}
}

// UsageEmpty reports whether the wire usage carries no token accounting.
func UsageEmpty(u openaicompat.Usage) bool {
	return u.PromptTokens == 0 && u.CompletionTokens == 0 && u.TotalTokens == 0
}

// NormalizeError converts wire stream/HTTP failures into the normalized
// provider.StreamError so the agent loop classifies auth and retryability
// consistently for streaming and non-streaming calls on every adapter.
func NormalizeError(err error) error {
	if err == nil {
		return nil
	}
	var wireErr *openaicompat.StreamError
	if errors.As(err, &wireErr) {
		return &provider.StreamError{
			Retryable: wireErr.Retryable, StatusCode: wireErr.StatusCode, Message: wireErr.Message,
		}
	}
	var httpErr *openaicompat.HTTPError
	if errors.As(err, &httpErr) {
		return &provider.StreamError{
			Retryable: false, StatusCode: httpErr.StatusCode, Message: httpErr.Message,
		}
	}
	return err
}

// normalizingStream converts wire chunks to normalized stream events. Every
// field of a chunk is queued independently: content, each tool-call fragment,
// usage, and the finish reason. A chunk that co-locates them never drops any
// of them, and parallel tool calls in one delta all reach the consumer.
type normalizingStream struct {
	source    *openaicompat.ChatStream
	queue     []provider.StreamEvent
	sawFinish bool
	ended     bool
}

// NewStream wraps a wire chunk stream in the normalized provider.Stream.
func NewStream(source *openaicompat.ChatStream) provider.Stream {
	return &normalizingStream{source: source}
}

// Next returns the next normalized event or provider.ErrStreamEnd.
func (s *normalizingStream) Next() (provider.StreamEvent, error) {
	for {
		if len(s.queue) > 0 {
			event := s.queue[0]
			s.queue = s.queue[1:]
			return event, nil
		}
		if s.ended {
			return provider.StreamEvent{}, provider.ErrStreamEnd
		}
		chunk, err := s.source.Next()
		if err != nil {
			if errors.Is(err, openaicompat.ErrStreamIncomplete) && s.sawFinish {
				// Some compatible servers close after the finish chunk without
				// the [DONE] sentinel. A finish reason already closed the stream
				// normally.
				s.ended = true
				return provider.StreamEvent{}, provider.ErrStreamEnd
			}
			return provider.StreamEvent{}, NormalizeError(err)
		}
		if chunk == nil {
			s.ended = true
			if !s.sawFinish {
				// [DONE] without a finish chunk is still a complete stream; give
				// the agent loop the normal stop reason it expects.
				s.sawFinish = true
				return provider.StreamEvent{Kind: provider.EventFinish, FinishReason: provider.FinishStop}, nil
			}
			return provider.StreamEvent{}, provider.ErrStreamEnd
		}
		finishReason := ""
		if len(chunk.Choices) > 0 {
			choice := chunk.Choices[0]
			delta := choice.Delta
			if delta.Content != "" {
				s.queue = append(s.queue, provider.StreamEvent{
					Kind: provider.EventTextDelta, TextDelta: delta.Content,
				})
			}
			for _, call := range delta.ToolCalls {
				s.queue = append(s.queue, provider.StreamEvent{
					Kind: provider.EventToolCall,
					ToolCall: provider.ToolCallDelta{
						Index: call.Index, ID: call.ID, Name: call.Function.Name,
						ArgumentsDelta: call.Function.Arguments,
					},
				})
			}
			if choice.FinishReason != nil {
				finishReason = *choice.FinishReason
			}
		}
		if chunk.Usage != nil && !UsageEmpty(*chunk.Usage) {
			s.queue = append(s.queue, provider.StreamEvent{
				Kind: provider.EventUsage, Usage: ToUsage(*chunk.Usage),
			})
		}
		if finishReason != "" {
			s.sawFinish = true
			s.queue = append(s.queue, provider.StreamEvent{
				Kind: provider.EventFinish, FinishReason: finishReason,
			})
		}
	}
}

// Close releases the transport resources of the underlying stream.
func (s *normalizingStream) Close() error {
	s.ended = true
	if s.source != nil {
		s.source.Close()
	}
	return nil
}
