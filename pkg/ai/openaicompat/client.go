// Package openaicompat contains the OpenAI-compatible wire client shared by the
// OpenRouter and OpenCode adapters. It intentionally exposes normalized
// wire types rather than provider SDK types, so streaming, tool-call assembly,
// usage, embeddings, retries, and error classification are implemented once.
package openaicompat

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/romankreisel/decision-forge/pkg/version"
)

const (
	maxResponse = 32 << 20
	// maxErrorSnippet caps how much of an error-response body is surfaced in
	// error messages. The body carries the provider's reason (e.g. which part
	// of the request was rejected); without it, failures like HTTP 400 are
	// undiagnosable from the client's message alone.
	maxErrorSnippet = 300
)

// UserAgent is sent with every request so providers can identify their client.
func UserAgent() string {
	return "decision-forge/" + version.Version()
}

// ClientOption customizes the HTTP transport or API root, primarily for
// deterministic tests.
type ClientOption func(*Client)

// WithBaseURL overrides the OpenAI-compatible API root (for example
// https://openrouter.ai/api/v1).
func WithBaseURL(baseURL string) ClientOption {
	return func(c *Client) { c.baseURL = strings.TrimRight(baseURL, "/") }
}

// WithHTTPClient overrides the HTTP client.
func WithHTTPClient(httpClient *http.Client) ClientOption {
	return func(c *Client) {
		if httpClient != nil {
			c.httpClient = httpClient
		}
	}
}

// WithAllowEmptyKey permits requests without an API key. It is used by local
// servers (Ollama) and user-configured compatible endpoints where auth is
// optional; hosted provider clients keep the default fail-closed behavior.
func WithAllowEmptyKey() ClientOption {
	return func(c *Client) { c.allowEmptyKey = true }
}

// ChatOptions carries optional request metadata for chat completions.
// SessionID is sent as x-opencode-session when non-empty; MaxTokens bounds the
// response for the connection-test request only.
type ChatOptions struct {
	SessionID string
	MaxTokens int
	// ReasoningEffort is sent as reasoning_effort when non-empty. Ollama uses
	// "none" to keep tiny thinking models from spending the budget on reasoning.
	ReasoningEffort string
}

// Client calls an OpenAI-compatible endpoint using an optional API key.
// Catalog requests are made through Get and may be public; chat and embedding
// requests require the key.
type Client struct {
	baseURL       string
	apiKey        string
	allowEmptyKey bool
	httpClient    *http.Client
}

func (c *Client) keyError() error {
	if c.allowEmptyKey || strings.TrimSpace(c.apiKey) != "" {
		return nil
	}
	return errors.New("provider API key is not configured")
}

// New creates a shared OpenAI-compatible client. Callers should not log apiKey.
func New(apiKey string, options ...ClientOption) *Client {
	c := &Client{
		apiKey:     apiKey,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
	for _, option := range options {
		if option != nil {
			option(c)
		}
	}
	return c
}

// WithAPIKey returns a client sharing this client's endpoint and transport but
// using apiKey. It is used to resolve the write-only keychain value per request
// without storing a credential on the API handler.
func (c *Client) WithAPIKey(apiKey string) *Client {
	return New(apiKey, WithBaseURL(c.baseURL), WithHTTPClient(c.httpClient))
}

// BaseURL returns the configured API root.
func (c *Client) BaseURL() string { return c.baseURL }

// HTTPClient returns the configured transport owner.
func (c *Client) HTTPClient() *http.Client { return c.httpClient }

// HTTPError reports a non-success HTTP response with its status and a redacted
// body snippet. Adapters classify auth, entitlement, and model failures from
// StatusCode.
type HTTPError struct {
	StatusCode int
	Message    string
	Body       string
}

// Error implements error.
func (e *HTTPError) Error() string { return e.Message }

// Embedding returns the vector for one complete input string.
func (c *Client) Embedding(ctx context.Context, model, input string) ([]float64, error) {
	vectors, err := c.Embeddings(ctx, model, []string{input})
	if err != nil {
		return nil, err
	}
	return vectors[0], nil
}

// Embeddings returns one vector per input, preserving input order.
func (c *Client) Embeddings(ctx context.Context, model string, inputs []string) ([][]float64, error) {
	vectors, _, err := c.EmbeddingsWithUsage(ctx, model, inputs)
	return vectors, err
}

// Usage reports the provider's token accounting for one request. Zero values
// mean the provider omitted usage metadata.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// embeddingsResponse is the provider's reply to one embedding batch.
type embeddingsResponse struct {
	Usage Usage `json:"usage"`
	Data  []struct {
		Index     int       `json:"index"`
		Embedding []float64 `json:"embedding"`
	} `json:"data"`
}

// EmbeddingsWithUsage is Embeddings plus provider-reported token usage.
func (c *Client) EmbeddingsWithUsage(ctx context.Context, model string, inputs []string) ([][]float64, Usage, error) {
	if err := c.keyError(); err != nil {
		return nil, Usage{}, err
	}
	if len(inputs) == 0 {
		return nil, Usage{}, errors.New("at least one embedding input is required")
	}
	body := struct {
		Model string   `json:"model"`
		Input []string `json:"input"`
	}{Model: model, Input: inputs}
	response, err := c.post[embeddingsResponse](ctx, "/embeddings", body, true)
	if err != nil {
		return nil, Usage{}, err
	}
	if len(response.Data) != len(inputs) {
		return nil, Usage{}, errors.New("provider returned an incomplete embedding batch")
	}
	vectors := make([][]float64, len(inputs))
	seen := make([]bool, len(inputs))
	for _, item := range response.Data {
		if item.Index < 0 || item.Index >= len(inputs) || seen[item.Index] || len(item.Embedding) == 0 {
			return nil, Usage{}, errors.New("provider returned an invalid embedding batch")
		}
		for _, value := range item.Embedding {
			if math.IsNaN(value) || math.IsInf(value, 0) {
				return nil, Usage{}, errors.New("provider returned an invalid embedding vector")
			}
		}
		vectors[item.Index] = item.Embedding
		seen[item.Index] = true
	}
	for _, hasVector := range seen {
		if !hasVector {
			return nil, Usage{}, errors.New("provider returned an incomplete embedding batch")
		}
	}
	return vectors, response.Usage, nil
}

// ChatCompletion sends a non-streaming chat-completions request and returns
// the first choice's text content.
func (c *Client) ChatCompletion(ctx context.Context, model string, messages []ChatMessage, jsonResponseFormat bool) (string, error) {
	content, _, err := c.ChatCompletionWithUsage(ctx, model, messages, jsonResponseFormat, ChatOptions{})
	return content, err
}

// chatCompletionResponse is the provider's reply to one non-streaming chat
// completion.
type chatCompletionResponse struct {
	Usage   Usage `json:"usage"`
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// ChatCompletionWithUsage is ChatCompletion plus provider-reported token usage
// and optional request metadata.
func (c *Client) ChatCompletionWithUsage(ctx context.Context, model string, messages []ChatMessage, jsonResponseFormat bool, opts ChatOptions) (string, Usage, error) {
	if err := c.keyError(); err != nil {
		return "", Usage{}, err
	}
	request := struct {
		Model           string              `json:"model"`
		Messages        []ChatMessage       `json:"messages"`
		Temperature     float64             `json:"temperature"`
		Stream          bool                `json:"stream"`
		MaxTokens       int                 `json:"max_tokens,omitzero"`
		ReasoningEffort string              `json:"reasoning_effort,omitempty"`
		ResponseFormat  *responseFormatBody `json:"response_format,omitempty"`
	}{Model: model, Messages: messages, Temperature: 0, Stream: false, MaxTokens: opts.MaxTokens, ReasoningEffort: opts.ReasoningEffort}
	if jsonResponseFormat {
		request.ResponseFormat = &responseFormatBody{Type: "json_object"}
	}
	response, err := c.postChat[chatCompletionResponse](ctx, "/chat/completions", request, opts)
	if err != nil {
		return "", Usage{}, err
	}
	if len(response.Choices) == 0 || strings.TrimSpace(response.Choices[0].Message.Content) == "" {
		return "", Usage{}, errors.New("provider returned no chat completion")
	}
	return response.Choices[0].Message.Content, response.Usage, nil
}

// CompletionProbe is the result of a non-streaming probe request. A 2xx
// response with at least one choice proves the key, endpoint, and model even
// when the model spends its tiny token budget on reasoning and returns no text.
type CompletionProbe struct {
	Content      string
	FinishReason string
	Usage        Usage
}

// probeChatResponse is the provider's reply to a connection-test completion.
type probeChatResponse struct {
	Usage   Usage `json:"usage"`
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
}

// ProbeChatCompletion performs a minimal non-streaming completion for the
// connection test. Unlike ChatCompletionWithUsage it accepts an empty content
// string as success and reports the finish reason.
func (c *Client) ProbeChatCompletion(ctx context.Context, model string, messages []ChatMessage, opts ChatOptions) (CompletionProbe, error) {
	if err := c.keyError(); err != nil {
		return CompletionProbe{}, err
	}
	request := struct {
		Model           string        `json:"model"`
		Messages        []ChatMessage `json:"messages"`
		Temperature     float64       `json:"temperature"`
		Stream          bool          `json:"stream"`
		MaxTokens       int           `json:"max_tokens,omitzero"`
		ReasoningEffort string        `json:"reasoning_effort,omitempty"`
	}{Model: model, Messages: messages, Temperature: 0, Stream: false, MaxTokens: opts.MaxTokens, ReasoningEffort: opts.ReasoningEffort}
	response, err := c.postChat[probeChatResponse](ctx, "/chat/completions", request, opts)
	if err != nil {
		return CompletionProbe{}, err
	}
	if len(response.Choices) == 0 {
		return CompletionProbe{}, errors.New("provider returned no chat choice")
	}
	return CompletionProbe{
		Content:      response.Choices[0].Message.Content,
		FinishReason: response.Choices[0].FinishReason,
		Usage:        response.Usage,
	}, nil
}

// ChatMessage is one OpenAI-compatible chat message. ToolCallID and ToolCalls
// are only used in the tool-call conversation flow; they are omitted for plain
// text conversations.
type ChatMessage struct {
	Role       string         `json:"role"`
	Content    string         `json:"content"`
	ToolCallID string         `json:"tool_call_id,omitempty"`
	ToolCalls  []ToolCallBody `json:"tool_calls,omitempty"`
}

type responseFormatBody struct {
	Type string `json:"type"`
}

// Get performs an authenticated or public GET and decodes the JSON response
// into T. Public catalog reads pass authenticated=false so a key is never
// leaked to a browse-only endpoint.
func (c *Client) Get[T any](ctx context.Context, path string, authenticated bool) (T, error) {
	return c.do[T](ctx, http.MethodGet, path, nil, authenticated, ChatOptions{})
}

func (c *Client) post[T any](ctx context.Context, path string, body any, authenticated bool) (T, error) {
	return c.do[T](ctx, http.MethodPost, path, body, authenticated, ChatOptions{})
}

func (c *Client) postChat[T any](ctx context.Context, path string, body any, opts ChatOptions) (T, error) {
	return c.do[T](ctx, http.MethodPost, path, body, true, opts)
}

func (c *Client) do[T any](ctx context.Context, method, path string, body any, authenticated bool, opts ChatOptions) (T, error) {
	var result T
	var requestBody io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return result, fmt.Errorf("encode provider request: %w", err)
		}
		requestBody = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, requestBody)
	if err != nil {
		return result, fmt.Errorf("create provider request: %w", err)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("User-Agent", UserAgent())
	if opts.SessionID != "" {
		request.Header.Set("x-opencode-session", opts.SessionID)
	}
	if authenticated && c.apiKey != "" {
		request.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	response, err := c.httpClient.Do(request)
	if err != nil {
		return result, fmt.Errorf("provider request failed: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		snippet := c.errorBodySnippet(response.Body)
		return result, &HTTPError{
			StatusCode: response.StatusCode,
			Message:    fmt.Sprintf("provider request failed with HTTP %d: %s", response.StatusCode, snippet),
			Body:       snippet,
		}
	}
	if err := json.UnmarshalRead(io.LimitReader(response.Body, maxResponse), &result); err != nil {
		return result, fmt.Errorf("decode provider response: %w", err)
	}
	return result, nil
}

// errorBodySnippet reads up to maxErrorSnippet bytes of an error-response body
// so provider-reported reasons (invalid model, malformed request, quota notes)
// reach the caller's message instead of being discarded. Whitespace is
// collapsed so the snippet stays one readable line. The configured API key is
// redacted because providers may echo request material in error bodies.
func (c *Client) errorBodySnippet(body io.Reader) string {
	raw, _ := io.ReadAll(io.LimitReader(body, maxErrorSnippet))
	collapsed := strings.Join(strings.Fields(string(raw)), " ")
	if collapsed == "" {
		return "(empty error body)"
	}
	if c.apiKey != "" {
		collapsed = strings.ReplaceAll(collapsed, c.apiKey, "[redacted]")
	}
	return collapsed
}
