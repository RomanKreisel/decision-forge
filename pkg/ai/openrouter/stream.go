package openrouter

import (
	"context"

	"github.com/romankreisel/decision-forge/pkg/ai/openaicompat"
)

// Wire types shared with the OpenAI-compatible client. They remain aliases so
// existing OpenRouter callers keep their type names without a second parser.
type (
	// ToolSchema describes one function tool sent with a chat request.
	ToolSchema = openaicompat.ToolSchema
	// ToolFunctionBody is the function part of a wire tool call.
	ToolFunctionBody = openaicompat.ToolFunctionBody
	// ToolCallBody is one tool invocation inside an assistant message.
	ToolCallBody = openaicompat.ToolCallBody
	// WireStreamChunk is one parsed SSE chunk of a streaming completion.
	WireStreamChunk = openaicompat.WireStreamChunk
	// StreamError describes a failed chat-completions stream attempt.
	StreamError = openaicompat.StreamError
	// ChatStream iterates the parsed chunks of one streaming completion.
	ChatStream = openaicompat.ChatStream
	// ChatOptions carries optional request metadata for chat completions.
	ChatOptions = openaicompat.ChatOptions
	// ChatMessage is one OpenAI-compatible chat message.
	ChatMessage = openaicompat.ChatMessage
	// Usage reports provider token accounting.
	Usage = openaicompat.Usage
)

// StreamChatCompletion starts a streaming chat completion and returns its chunk
// iterator. The stream must be Closed by the caller. OpenRouter does not use a
// session header, so ChatOptions is empty.
func (c *Client) StreamChatCompletion(ctx context.Context, model string, messages []openaicompat.ChatMessage, tools []ToolSchema) (*ChatStream, error) {
	return c.api.StreamChatCompletion(ctx, model, messages, tools, openaicompat.ChatOptions{})
}
