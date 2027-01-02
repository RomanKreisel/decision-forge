package openaicompat

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// ToolSchema describes one function tool sent with a chat request. Parameters
// is the raw JSON schema of the function's arguments object. On the wire, tools
// use the OpenAI envelope {"type":"function","function":{...}}: providers
// reject flat entries with HTTP 400. MarshalJSON applies the envelope.
type ToolSchema struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

// MarshalJSON wraps the tool in the OpenAI function-tool envelope required by
// the chat-completions endpoint. The alias strips MarshalJSON so the inner
// value encodes the flat fields instead of recursing.
func (t ToolSchema) MarshalJSON() ([]byte, error) {
	type flat ToolSchema
	return json.Marshal(struct {
		Type     string `json:"type"`
		Function flat   `json:"function"`
	}{Type: "function", Function: flat(t)})
}

// ToolFunctionBody is the function part of a wire tool call.
type ToolFunctionBody struct {
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments,omitempty"`
}

// ToolCallBody is one tool invocation inside an assistant message, in the
// OpenAI-compatible wire shape.
type ToolCallBody struct {
	// Index positions fragmented tool calls inside one streaming response.
	Index    int              `json:"index,omitzero"`
	ID       string           `json:"id,omitempty"`
	Type     string           `json:"type,omitempty"`
	Function ToolFunctionBody `json:"function"`
}

// WireStreamChunk is one parsed SSE chunk of a streaming chat completion.
type WireStreamChunk struct {
	Choices []struct {
		Delta struct {
			Content   string         `json:"content"`
			ToolCalls []ToolCallBody `json:"tool_calls"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason"`
	} `json:"choices"`
	Usage *Usage `json:"usage"`
}

// ErrStreamIncomplete reports a stream body that ended at EOF without either a
// finish chunk or the [DONE] sentinel. Callers that already observed a finish
// reason may treat it as a normal end; otherwise the response is truncated.
var ErrStreamIncomplete = errors.New("provider stream ended before completion")

// StreamError describes a failed chat-completions stream attempt. Retryable
// marks transport failures and rate limits a caller may retry with backoff.
type StreamError struct {
	Retryable  bool
	StatusCode int
	Message    string
	cause      error
}

// Error implements error.
func (e *StreamError) Error() string { return e.Message }

// Unwrap reports the underlying sentinel for errors such as ErrStreamIncomplete.
func (e *StreamError) Unwrap() error { return e.cause }

// retryableStatus reports whether an HTTP status may succeed on retry.
func retryableStatus(status int) bool {
	switch status {
	case http.StatusRequestTimeout, http.StatusConflict, http.StatusTooManyRequests,
		http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	}
	return false
}

// ChatStream iterates the parsed chunks of one streaming chat completion.
// Next returns nil error at end of stream ([DONE] or EOF).
type ChatStream struct {
	lines     *bufio.Scanner
	body      io.Closer
	closer    func()
	pending   *WireStreamChunk
	done      bool
	sawFinish bool
}

// SawDone reports whether the [DONE] sentinel ended the stream.
func (s *ChatStream) SawDone() bool { return s.done }

// Next returns the next parsed chunk or nil when the stream is exhausted.
func (s *ChatStream) Next() (*WireStreamChunk, error) {
	if s.pending != nil {
		chunk := s.pending
		s.pending = nil
		return chunk, nil
	}
	for s.lines.Scan() {
		line := strings.TrimSpace(s.lines.Text())
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		payload, ok := strings.CutPrefix(line, "data:")
		if !ok {
			continue
		}
		payload = strings.TrimSpace(payload)
		if payload == "[DONE]" {
			s.done = true
			return nil, nil
		}
		var chunk WireStreamChunk
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			return nil, &StreamError{Message: fmt.Sprintf("decode provider stream chunk: %v", err)}
		}
		for _, choice := range chunk.Choices {
			if choice.FinishReason != nil && *choice.FinishReason != "" {
				s.sawFinish = true
				break
			}
		}
		return &chunk, nil
	}
	if err := s.lines.Err(); err != nil {
		return nil, &StreamError{Retryable: true, Message: fmt.Sprintf("read provider stream: %v", err)}
	}
	if !s.done && !s.sawFinish {
		return nil, &StreamError{
			Retryable: true,
			Message:   ErrStreamIncomplete.Error(),
			cause:     ErrStreamIncomplete,
		}
	}
	return nil, nil
}

// Close releases the response body.
func (s *ChatStream) Close() {
	if s.closer != nil {
		s.closer()
		s.closer = nil
	}
}

// StreamChatCompletion starts a streaming chat completion and returns its
// chunk iterator. The stream must be Closed by the caller. Unlike the
// non-streaming requests, the HTTP client has no overall timeout: cancellation
// is governed by the request context, because a stream may be legitimately
// active for minutes.
func (c *Client) StreamChatCompletion(ctx context.Context, model string, messages []ChatMessage, tools []ToolSchema, opts ChatOptions) (*ChatStream, error) {
	if err := c.keyError(); err != nil {
		return nil, &StreamError{Message: err.Error()}
	}
	body := struct {
		Model           string        `json:"model"`
		Messages        []ChatMessage `json:"messages"`
		Tools           []ToolSchema  `json:"tools,omitempty"`
		Stream          bool          `json:"stream"`
		MaxTokens       int           `json:"max_tokens,omitzero"`
		ReasoningEffort string        `json:"reasoning_effort,omitempty"`
		StreamOptions   struct {
			IncludeUsage bool `json:"include_usage"`
		} `json:"stream_options"`
	}{Model: model, Messages: messages, Tools: tools, Stream: true, MaxTokens: opts.MaxTokens, ReasoningEffort: opts.ReasoningEffort}
	body.StreamOptions.IncludeUsage = true
	encoded, err := json.Marshal(body)
	if err != nil {
		return nil, &StreamError{Message: fmt.Sprintf("encode provider request: %v", err)}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", strings.NewReader(string(encoded)))
	if err != nil {
		return nil, &StreamError{Message: fmt.Sprintf("create provider request: %v", err)}
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", UserAgent())
	if opts.SessionID != "" {
		request.Header.Set("x-opencode-session", opts.SessionID)
	}
	if c.apiKey != "" {
		request.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	// No client timeout: a stream may run for minutes, and the request context
	// is the cancellation mechanism. The transport is shared with the
	// configured client so tests can inject deterministic transports.
	transport := c.httpClient.Transport
	streamClient := &http.Client{Transport: transport, Timeout: 0}
	response, err := streamClient.Do(request)
	if err != nil {
		return nil, &StreamError{Retryable: !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded), Message: fmt.Sprintf("provider request failed: %v", err)}
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		defer response.Body.Close()
		return nil, &StreamError{Retryable: retryableStatus(response.StatusCode), StatusCode: response.StatusCode, Message: fmt.Sprintf("provider request failed with HTTP %d: %s", response.StatusCode, c.errorBodySnippet(response.Body))}
	}
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	stream := &ChatStream{lines: scanner, body: response.Body}
	stream.closer = func() { _ = response.Body.Close() }
	return stream, nil
}
