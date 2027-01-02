// Package ollama is the client for a local Ollama server. Chat uses Ollama's
// native /api/chat so the per-request context window can be raised above the
// 4096-token server default; embeddings use the OpenAI-compatible /v1 endpoint.
// The catalog and credential check use the native /api/tags endpoint.
package ollama

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/romankreisel/decision-forge/pkg/ai/openaicompat"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
)

const (
	// DefaultBaseURL is a local Ollama server on the default port.
	DefaultBaseURL = "http://localhost:11434"
	// DefaultContextLength is sent as num_ctx. Ollama's default (4096) is
	// smaller than DecisionForge's system prompt and tool schemas, which makes
	// Ollama truncate the prompt before the user message.
	DefaultContextLength = 16384
	// modelCacheTTL matches the other provider catalog caches.
	modelCacheTTL = 10 * time.Minute
	// chatTimeout bounds non-streaming chat; streams rely on the request context.
	chatTimeout = 10 * time.Minute
	// maxErrorSnippet caps provider error bodies in messages.
	maxErrorSnippet = 300
)

// Model is the normalized subset of an Ollama model entry used by Settings.
type Model struct {
	ID                      string
	Name                    string
	Description             string
	ContextLength           int
	PromptPricePerToken     float64
	CompletionPricePerToken float64
	Available               bool
	UnavailableReason       string
}

// ClientOption customizes the transport or (for tests) the server root.
type ClientOption func(*Client)

// WithHTTPClient overrides the HTTP client transport.
func WithHTTPClient(httpClient *http.Client) ClientOption {
	return func(c *Client) {
		if httpClient != nil && httpClient.Transport != nil {
			c.httpClient.Transport = httpClient.Transport
		}
	}
}

// WithBaseURL overrides the Ollama server root.
func WithBaseURL(baseURL string) ClientOption {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.root = trimmed
		}
	}
}

// WithAPIKey sets an optional key for a local server behind an authenticating
// proxy. Ollama itself ignores it.
func WithAPIKey(apiKey string) ClientOption {
	return func(c *Client) { c.apiKey = strings.TrimSpace(apiKey) }
}

// WithContextLength overrides the num_ctx sent with chat requests.
func WithContextLength(length int) ClientOption {
	return func(c *Client) {
		if length > 0 {
			c.contextLength = length
		}
	}
}

// Client calls one Ollama server.
type Client struct {
	root          string
	apiKey        string
	contextLength int
	httpClient    *http.Client
	embedAPI      *openaicompat.Client
	tagsAPI       *openaicompat.Client

	mu    sync.Mutex
	cache map[provider.CatalogRole]catalogEntry
}

type catalogEntry struct {
	expires time.Time
	models  []Model
}

// New creates an Ollama client. Without WithBaseURL the root comes from
// OLLAMA_HOST when set, else http://localhost:11434.
func New(options ...ClientOption) *Client {
	c := &Client{
		root:          baseURLFromEnv(os.Getenv("OLLAMA_HOST")),
		contextLength: contextLengthFromEnv(os.Getenv("OLLAMA_CONTEXT_LENGTH")),
		httpClient:    &http.Client{Timeout: 30 * time.Second},
		cache:         make(map[provider.CatalogRole]catalogEntry),
	}
	for _, option := range options {
		if option != nil {
			option(c)
		}
	}
	c.embedAPI = openaicompat.New(c.apiKey,
		openaicompat.WithAllowEmptyKey(),
		openaicompat.WithBaseURL(c.root+"/v1"),
		openaicompat.WithHTTPClient(c.httpClient))
	c.tagsAPI = openaicompat.New(c.apiKey,
		openaicompat.WithAllowEmptyKey(),
		openaicompat.WithBaseURL(c.root),
		openaicompat.WithHTTPClient(c.httpClient))
	return c
}

// baseURLFromEnv normalizes OLLAMA_HOST values such as "127.0.0.1:11434".
func baseURLFromEnv(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return DefaultBaseURL
	}
	if !strings.Contains(value, "://") {
		value = "http://" + value
	}
	return strings.TrimRight(value, "/")
}

// contextLengthFromEnv honors a positive OLLAMA_CONTEXT_LENGTH, else uses the
// DecisionForge default that fits the system prompt plus tools.
func contextLengthFromEnv(value string) int {
	if parsed, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && parsed > 0 {
		return parsed
	}
	return DefaultContextLength
}

func (c *Client) authHeader(request *http.Request) {
	if c.apiKey != "" {
		request.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
}

type nativeToolCall struct {
	ID       string `json:"id,omitempty"`
	Function struct {
		Index     int             `json:"index,omitempty"`
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"function"`
}

type nativeMessage struct {
	Role      string           `json:"role"`
	Content   string           `json:"content"`
	ToolCalls []nativeToolCall `json:"tool_calls,omitempty"`
}

type nativeOptions struct {
	NumCtx     int `json:"num_ctx,omitempty"`
	NumPredict int `json:"num_predict,omitempty"`
}

type nativeChatRequest struct {
	Model    string                    `json:"model"`
	Messages []nativeMessage           `json:"messages"`
	Tools    []openaicompat.ToolSchema `json:"tools,omitempty"`
	Stream   bool                      `json:"stream"`
	Think    bool                      `json:"think"`
	Format   string                    `json:"format,omitempty"`
	Options  *nativeOptions            `json:"options,omitempty"`
}

type nativeChatResponse struct {
	Message         nativeMessage `json:"message"`
	Done            bool          `json:"done"`
	DoneReason      string        `json:"done_reason"`
	PromptEvalCount int           `json:"prompt_eval_count"`
	EvalCount       int           `json:"eval_count"`
	Error           string        `json:"error"`
}

func toNativeMessages(messages []openaicompat.ChatMessage) []nativeMessage {
	out := make([]nativeMessage, 0, len(messages))
	for _, message := range messages {
		native := nativeMessage{Role: message.Role, Content: message.Content}
		for _, call := range message.ToolCalls {
			var parsed nativeToolCall
			parsed.ID = call.ID
			parsed.Function.Name = call.Function.Name
			args := strings.TrimSpace(call.Function.Arguments)
			if args == "" || !json.Valid([]byte(args)) {
				args = "{}"
			}
			parsed.Function.Arguments = json.RawMessage(args)
			native.ToolCalls = append(native.ToolCalls, parsed)
		}
		out = append(out, native)
	}
	return out
}

func argumentsString(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return "{}"
	}
	if trimmed[0] == '"' {
		var decoded string
		if err := json.Unmarshal(trimmed, &decoded); err == nil {
			return decoded
		}
	}
	return string(trimmed)
}

func (c *Client) chatBody(model string, messages []openaicompat.ChatMessage, tools []openaicompat.ToolSchema, stream bool, jsonResponseFormat bool, opts openaicompat.ChatOptions) ([]byte, error) {
	request := nativeChatRequest{
		Model:    model,
		Messages: toNativeMessages(messages),
		Tools:    tools,
		Stream:   stream,
		Think:    false,
		Options:  &nativeOptions{NumCtx: c.contextLength, NumPredict: opts.MaxTokens},
	}
	if jsonResponseFormat {
		request.Format = "json"
	}
	encoded, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("encode provider request: %w", err)
	}
	return encoded, nil
}

func errorSnippet(body io.Reader) string {
	raw, _ := io.ReadAll(io.LimitReader(body, maxErrorSnippet))
	collapsed := strings.Join(strings.Fields(string(raw)), " ")
	if collapsed == "" {
		return "(empty error body)"
	}
	return collapsed
}

func retryableStatus(status int) bool {
	switch status {
	case http.StatusRequestTimeout, http.StatusConflict, http.StatusTooManyRequests,
		http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	}
	return false
}

// StreamChatCompletion starts a streaming native chat completion and returns a
// normalized provider.Stream. Streams have no overall timeout; the caller's
// context is the cancellation mechanism.
func (c *Client) StreamChatCompletion(ctx context.Context, model string, messages []openaicompat.ChatMessage, tools []openaicompat.ToolSchema, opts openaicompat.ChatOptions) (provider.Stream, error) {
	encoded, err := c.chatBody(model, messages, tools, true, false, opts)
	if err != nil {
		return nil, &provider.StreamError{Message: err.Error()}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.root+"/api/chat", bytes.NewReader(encoded))
	if err != nil {
		return nil, &provider.StreamError{Message: fmt.Sprintf("create provider request: %v", err)}
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", openaicompat.UserAgent())
	c.authHeader(request)
	streamClient := &http.Client{Transport: c.httpClient.Transport, Timeout: 0}
	response, err := streamClient.Do(request)
	if err != nil {
		return nil, &provider.StreamError{
			Retryable: !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded),
			Message:   fmt.Sprintf("provider request failed: %v", err),
		}
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		defer response.Body.Close()
		return nil, &provider.StreamError{
			Retryable:  retryableStatus(response.StatusCode),
			StatusCode: response.StatusCode,
			Message: fmt.Sprintf("provider request failed with HTTP %d: %s",
				response.StatusCode, errorSnippet(response.Body)),
		}
	}
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	return &nativeStream{scanner: scanner, body: response.Body}, nil
}

type nativeStream struct {
	scanner   *bufio.Scanner
	body      io.ReadCloser
	queue     []provider.StreamEvent
	done      bool
	sawFinish bool
	toolCalls bool
	closed    bool
}

// Next returns the next normalized event or provider.ErrStreamEnd.
func (s *nativeStream) Next() (provider.StreamEvent, error) {
	for {
		if len(s.queue) > 0 {
			event := s.queue[0]
			s.queue = s.queue[1:]
			return event, nil
		}
		if s.done {
			return provider.StreamEvent{}, provider.ErrStreamEnd
		}
		for s.scanner.Scan() {
			line := bytes.TrimSpace(s.scanner.Bytes())
			if len(line) == 0 {
				continue
			}
			var chunk nativeChatResponse
			if err := json.Unmarshal(line, &chunk); err != nil {
				return provider.StreamEvent{}, &provider.StreamError{Message: fmt.Sprintf("decode provider stream chunk: %v", err)}
			}
			if chunk.Error != "" {
				return provider.StreamEvent{}, &provider.StreamError{Message: chunk.Error}
			}
			if chunk.Message.Content != "" {
				s.queue = append(s.queue, provider.StreamEvent{
					Kind: provider.EventTextDelta, TextDelta: chunk.Message.Content,
				})
			}
			for index, call := range chunk.Message.ToolCalls {
				if call.Function.Index != 0 {
					index = call.Function.Index
				}
				s.toolCalls = true
				s.queue = append(s.queue, provider.StreamEvent{
					Kind: provider.EventToolCall,
					ToolCall: provider.ToolCallDelta{
						Index:          index,
						ID:             call.ID,
						Name:           call.Function.Name,
						ArgumentsDelta: argumentsString(call.Function.Arguments),
					},
				})
			}
			if chunk.Done {
				s.sawFinish = true
				s.done = true
				usage := provider.Usage{
					PromptTokens:     chunk.PromptEvalCount,
					CompletionTokens: chunk.EvalCount,
					TotalTokens:      chunk.PromptEvalCount + chunk.EvalCount,
				}
				if !usage.Empty() {
					s.queue = append(s.queue, provider.StreamEvent{Kind: provider.EventUsage, Usage: usage})
				}
				reason := mapFinishReason(chunk.DoneReason, s.toolCalls)
				s.queue = append(s.queue, provider.StreamEvent{Kind: provider.EventFinish, FinishReason: reason})
				break
			}
			if len(s.queue) > 0 {
				break
			}
		}
		if len(s.queue) > 0 {
			continue
		}
		if err := s.scanner.Err(); err != nil {
			return provider.StreamEvent{}, &provider.StreamError{Retryable: true, Message: fmt.Sprintf("read provider stream: %v", err)}
		}
		if !s.sawFinish {
			return provider.StreamEvent{}, &provider.StreamError{
				Retryable: true,
				Message:   openaicompat.ErrStreamIncomplete.Error(),
			}
		}
		s.done = true
	}
}

func mapFinishReason(reason string, hasToolCalls bool) string {
	if hasToolCalls {
		return provider.FinishToolCall
	}
	switch reason {
	case "", "stop":
		return provider.FinishStop
	default:
		return reason
	}
}

// Close releases the response body.
func (s *nativeStream) Close() error {
	if s.closed {
		return nil
	}
	s.closed = true
	return s.body.Close()
}

// ChatCompletionWithUsage performs a non-streaming native completion.
func (c *Client) ChatCompletionWithUsage(ctx context.Context, model string, messages []openaicompat.ChatMessage, jsonResponseFormat bool, opts openaicompat.ChatOptions) (string, openaicompat.Usage, error) {
	response, err := c.chat(ctx, model, messages, jsonResponseFormat, opts)
	if err != nil {
		return "", openaicompat.Usage{}, err
	}
	if strings.TrimSpace(response.Message.Content) == "" {
		return "", openaicompat.Usage{}, errors.New("provider returned no chat completion")
	}
	return response.Message.Content, responseUsage(response), nil
}

// ProbeChatCompletion implements the connection-test request and accepts an
// empty content string as success.
func (c *Client) ProbeChatCompletion(ctx context.Context, model string, messages []openaicompat.ChatMessage, opts openaicompat.ChatOptions) (openaicompat.CompletionProbe, error) {
	response, err := c.chat(ctx, model, messages, false, opts)
	if err != nil {
		return openaicompat.CompletionProbe{}, err
	}
	return openaicompat.CompletionProbe{
		Content:      response.Message.Content,
		FinishReason: response.DoneReason,
		Usage:        responseUsage(response),
	}, nil
}

func responseUsage(response nativeChatResponse) openaicompat.Usage {
	return openaicompat.Usage{
		PromptTokens:     response.PromptEvalCount,
		CompletionTokens: response.EvalCount,
		TotalTokens:      response.PromptEvalCount + response.EvalCount,
	}
}

func (c *Client) chat(ctx context.Context, model string, messages []openaicompat.ChatMessage, jsonResponseFormat bool, opts openaicompat.ChatOptions) (nativeChatResponse, error) {
	var result nativeChatResponse
	encoded, err := c.chatBody(model, messages, nil, false, jsonResponseFormat, opts)
	if err != nil {
		return result, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.root+"/api/chat", bytes.NewReader(encoded))
	if err != nil {
		return result, fmt.Errorf("create provider request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", openaicompat.UserAgent())
	c.authHeader(request)
	client := &http.Client{Transport: c.httpClient.Transport, Timeout: chatTimeout}
	response, err := client.Do(request)
	if err != nil {
		return result, &provider.StreamError{Message: fmt.Sprintf("provider request failed: %v", err)}
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return result, &provider.StreamError{
			StatusCode: response.StatusCode,
			Message: fmt.Sprintf("provider request failed with HTTP %d: %s",
				response.StatusCode, errorSnippet(response.Body)),
		}
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 32<<20)).Decode(&result); err != nil {
		return result, fmt.Errorf("decode provider response: %w", err)
	}
	if result.Error != "" {
		return result, &provider.StreamError{Message: result.Error}
	}
	return result, nil
}

// Embeddings returns one vector per input via the OpenAI-compatible endpoint.
func (c *Client) Embeddings(ctx context.Context, model string, inputs []string) ([][]float64, error) {
	return c.embedAPI.Embeddings(ctx, model, inputs)
}

// EmbeddingsWithUsage is Embeddings plus provider-reported token usage.
func (c *Client) EmbeddingsWithUsage(ctx context.Context, model string, inputs []string) ([][]float64, openaicompat.Usage, error) {
	return c.embedAPI.EmbeddingsWithUsage(ctx, model, inputs)
}

// CheckCredentials verifies that the Ollama server answers a catalog read. It
// needs no key and spends no tokens.
func (c *Client) CheckCredentials(ctx context.Context) error {
	// Authenticated=true only adds Authorization when a key is configured.
	_, err := c.tagsAPI.Get[tagsResponse](ctx, "/api/tags", true)
	return err
}

// Models returns role-compatible models, filtered by query. The catalog is
// cached briefly to avoid a request per keystroke.
func (c *Client) Models(ctx context.Context, role provider.CatalogRole, query string) ([]Model, error) {
	catalog, err := c.modelCatalog(ctx, role)
	if err != nil {
		return nil, err
	}
	needle := strings.ToLower(strings.TrimSpace(query))
	if needle == "" {
		return append([]Model(nil), catalog...), nil
	}
	filtered := make([]Model, 0, len(catalog))
	for _, model := range catalog {
		if strings.Contains(strings.ToLower(model.ID), needle) ||
			strings.Contains(strings.ToLower(model.Name), needle) ||
			strings.Contains(strings.ToLower(model.Description), needle) {
			filtered = append(filtered, model)
		}
	}
	return filtered, nil
}

// ContextLength returns the effective token window: the model's catalog limit
// capped by the num_ctx this client sends.
func (c *Client) ContextLength(ctx context.Context, model string) (int, bool) {
	models, err := c.Models(ctx, provider.CatalogChat, "")
	if err != nil {
		return 0, false
	}
	for _, candidate := range models {
		if candidate.ID == model && candidate.ContextLength > 0 {
			length := candidate.ContextLength
			if c.contextLength > 0 && c.contextLength < length {
				length = c.contextLength
			}
			return length, true
		}
	}
	return 0, false
}

// PricePerToken reports zero cost: local inference is free.
func (c *Client) PricePerToken(string) (float64, float64, bool) {
	return 0, 0, true
}

// PricePerTokenContext is PricePerToken for the context-aware pricer seam.
func (c *Client) PricePerTokenContext(context.Context, string) (float64, float64, bool) {
	return 0, 0, true
}

type tagsResponse struct {
	Models []tagsModel `json:"models"`
}

type tagsModel struct {
	Name         string   `json:"name"`
	Model        string   `json:"model"`
	Capabilities []string `json:"capabilities"`
	Details      struct {
		ParameterSize     string `json:"parameter_size"`
		QuantizationLevel string `json:"quantization_level"`
		ContextLength     int    `json:"context_length"`
	} `json:"details"`
}

func (c *Client) modelCatalog(ctx context.Context, role provider.CatalogRole) ([]Model, error) {
	if role != provider.CatalogChat && role != provider.CatalogEmbedding {
		return nil, fmt.Errorf("unsupported Ollama model role %q", role)
	}
	now := time.Now()
	c.mu.Lock()
	entry, ok := c.cache[role]
	if ok && now.Before(entry.expires) {
		models := append([]Model(nil), entry.models...)
		c.mu.Unlock()
		return models, nil
	}
	c.mu.Unlock()
	return c.fetchModelCatalog(ctx, role, now)
}

func (c *Client) fetchModelCatalog(ctx context.Context, role provider.CatalogRole, now time.Time) ([]Model, error) {
	response, err := c.tagsAPI.Get[tagsResponse](ctx, "/api/tags", true)
	if err != nil {
		return nil, err
	}
	models := make([]Model, 0, len(response.Models))
	seen := make(map[string]bool)
	for _, item := range response.Models {
		id := normalizeModelID(item.Name)
		if id == "" {
			continue
		}
		// Ollama lists nomic-embed-text as nomic-embed-text:latest; both IDs
		// work in requests, and stripping the tag keeps the picker stable.
		if seen[id] || !supportsRole(item, role) {
			continue
		}
		seen[id] = true
		models = append(models, Model{
			ID:                id,
			Name:              id,
			Description:       modelDescription(item),
			ContextLength:     item.Details.ContextLength,
			Available:         true,
			UnavailableReason: "",
		})
	}
	c.mu.Lock()
	c.cache[role] = catalogEntry{expires: now.Add(modelCacheTTL), models: append([]Model(nil), models...)}
	c.mu.Unlock()
	return models, nil
}

func normalizeModelID(name string) string {
	name = strings.TrimSpace(name)
	name = strings.TrimSuffix(name, ":latest")
	return name
}

func modelDescription(item tagsModel) string {
	parts := make([]string, 0, 2)
	if size := strings.TrimSpace(item.Details.ParameterSize); size != "" {
		parts = append(parts, size)
	}
	if quant := strings.TrimSpace(item.Details.QuantizationLevel); quant != "" {
		parts = append(parts, quant)
	}
	return strings.Join(parts, " · ")
}

func supportsRole(item tagsModel, role provider.CatalogRole) bool {
	has := func(capability string) bool {
		for _, candidate := range item.Capabilities {
			if strings.EqualFold(candidate, capability) {
				return true
			}
		}
		return false
	}
	if role == provider.CatalogEmbedding {
		return has("embedding")
	}
	return has("completion")
}
