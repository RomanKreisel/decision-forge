// Package openrouter contains the thin OpenRouter wrapper around the shared
// OpenAI-compatible wire client, plus OpenRouter's model catalog. It
// intentionally exposes normalized wire types rather than provider SDK types.
package openrouter

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/romankreisel/decision-forge/pkg/ai/openaicompat"
)

const (
	// DefaultBaseURL is OpenRouter's OpenAI-compatible API root.
	DefaultBaseURL = "https://openrouter.ai/api/v1"
	modelCacheTTL  = 10 * time.Minute
)

// ModelRole describes the capability required by a model picker.
type ModelRole string

// Model roles supported by the model pickers.
const (
	EmbeddingRole ModelRole = "embedding"
	ChatRole      ModelRole = "chat"
)

// Model is the subset of OpenRouter model metadata used in Settings.
type Model struct {
	ID                      string `json:"id"`
	Name                    string `json:"name"`
	Description             string `json:"description,omitempty"`
	ContextLength           int    `json:"contextLength"`
	PromptPricePerToken     string `json:"promptPricePerToken"`
	CompletionPricePerToken string `json:"completionPricePerToken"`
}

// ClientOption customizes the HTTP transport or API root, primarily for
// deterministic tests.
type ClientOption func(*Client)

// WithBaseURL overrides the OpenRouter API root.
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

// Client calls OpenRouter through the shared OpenAI-compatible client. Catalog
// requests are public and do not send the key; embedding and chat requests
// require it.
type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
	api        *openaicompat.Client

	catalogMu sync.Mutex
	catalogs  map[ModelRole]catalogEntry
}

type catalogEntry struct {
	expires time.Time
	models  []Model
}

// NewClient creates an OpenRouter client. Callers should not log apiKey.
func NewClient(apiKey string, options ...ClientOption) *Client {
	c := &Client{
		baseURL:    DefaultBaseURL,
		apiKey:     apiKey,
		httpClient: &http.Client{Timeout: 30 * time.Second},
		catalogs:   make(map[ModelRole]catalogEntry),
	}
	for _, option := range options {
		if option != nil {
			option(c)
		}
	}
	c.api = openaicompat.New(apiKey, openaicompat.WithBaseURL(c.baseURL), openaicompat.WithHTTPClient(c.httpClient))
	return c
}

// WithAPIKey returns a client sharing this client's endpoint and transport but
// using apiKey. It is used to resolve the write-only keychain value per request
// without storing a credential on APIHandler.
func (c *Client) WithAPIKey(apiKey string) *Client {
	return NewClient(apiKey, WithBaseURL(c.api.BaseURL()), WithHTTPClient(c.api.HTTPClient()))
}

// Embedding returns the vector for one complete input string.
func (c *Client) Embedding(ctx context.Context, model, input string) ([]float64, error) {
	return c.api.Embedding(ctx, model, input)
}

// Embeddings returns one vector per input, preserving input order.
func (c *Client) Embeddings(ctx context.Context, model string, inputs []string) ([][]float64, error) {
	return c.api.Embeddings(ctx, model, inputs)
}

// EmbeddingsWithUsage is Embeddings plus provider-reported token usage.
func (c *Client) EmbeddingsWithUsage(ctx context.Context, model string, inputs []string) ([][]float64, openaicompat.Usage, error) {
	return c.api.EmbeddingsWithUsage(ctx, model, inputs)
}

// ChatCompletion sends a non-streaming chat-completions request and returns
// the first choice's text content.
func (c *Client) ChatCompletion(ctx context.Context, model string, messages []openaicompat.ChatMessage, jsonResponseFormat bool) (string, error) {
	return c.api.ChatCompletion(ctx, model, messages, jsonResponseFormat)
}

// ChatCompletionWithUsage is ChatCompletion plus provider-reported token usage.
func (c *Client) ChatCompletionWithUsage(ctx context.Context, model string, messages []openaicompat.ChatMessage, jsonResponseFormat bool) (string, openaicompat.Usage, error) {
	return c.api.ChatCompletionWithUsage(ctx, model, messages, jsonResponseFormat, openaicompat.ChatOptions{})
}

// ChatCompletionWithOptions carries optional request metadata such as the
// connection test's token cap and session header.
func (c *Client) ChatCompletionWithOptions(ctx context.Context, model string, messages []openaicompat.ChatMessage, jsonResponseFormat bool, opts openaicompat.ChatOptions) (string, openaicompat.Usage, error) {
	return c.api.ChatCompletionWithUsage(ctx, model, messages, jsonResponseFormat, opts)
}

// ProbeChatCompletion performs the connection-test request and accepts an empty
// content string as a successful provider response.
func (c *Client) ProbeChatCompletion(ctx context.Context, model string, messages []openaicompat.ChatMessage, opts openaicompat.ChatOptions) (openaicompat.CompletionProbe, error) {
	return c.api.ProbeChatCompletion(ctx, model, messages, opts)
}

// Models returns role-compatible model options. OpenRouter's public model
// catalog is cached briefly to avoid an upstream request for every keystroke
// in the Settings search field.
func (c *Client) Models(ctx context.Context, role ModelRole, query string) ([]Model, error) {
	if role != EmbeddingRole && role != ChatRole {
		return nil, fmt.Errorf("unsupported OpenRouter model role %q", role)
	}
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

// ContextLength returns the model's token window from the cached chat catalog.
func (c *Client) ContextLength(ctx context.Context, model string) (int, bool) {
	models, err := c.Models(ctx, ChatRole, "")
	if err != nil {
		return 0, false
	}
	for _, candidate := range models {
		if candidate.ID == model && candidate.ContextLength > 0 {
			return candidate.ContextLength, true
		}
	}
	return 0, false
}

// KeyStatus performs an authenticated lightweight call used by the connection
// test. OpenRouter's /key endpoint reports the key's limit and usage; when the
// endpoint is unavailable it falls back to the authenticated model catalog.
func (c *Client) KeyStatus(ctx context.Context) error {
	if strings.TrimSpace(c.apiKey) == "" {
		return fmt.Errorf("provider API key is not configured")
	}
	type keyResponse struct {
		Data map[string]any `json:"data"`
	}
	_, err := c.api.Get[keyResponse](ctx, "/key", true)
	if err == nil {
		return nil
	}
	if httpErr, ok := errors.AsType[*openaicompat.HTTPError](err); !ok || (httpErr.StatusCode != http.StatusNotFound && httpErr.StatusCode != http.StatusMethodNotAllowed) {
		return err
	}
	type modelsResponse struct {
		Data []map[string]any `json:"data"`
	}
	_, err = c.api.Get[modelsResponse](ctx, "/models", true)
	return err
}

func (c *Client) modelCatalog(ctx context.Context, role ModelRole) ([]Model, error) {
	now := time.Now()
	c.catalogMu.Lock()
	entry, ok := c.catalogs[role]
	if ok && now.Before(entry.expires) {
		models := append([]Model(nil), entry.models...)
		c.catalogMu.Unlock()
		return models, nil
	}
	c.catalogMu.Unlock()
	return c.fetchModelCatalog(ctx, role, now)
}

// fetchModelCatalog bypasses the cache, stores a successful response, and
// returns the role-compatible models.
func (c *Client) fetchModelCatalog(ctx context.Context, role ModelRole, now time.Time) ([]Model, error) {
	// OpenRouter's unfiltered catalog omits embedding models entirely, so the
	// embedding role must ask for that modality; the chat role uses the full
	// catalog. Capability filtering stays local either way.
	path := "/models"
	if role == EmbeddingRole {
		path += "?output_modalities=embeddings"
	}
	type catalogResponse struct {
		Data []struct {
			ID            string `json:"id"`
			Name          string `json:"name"`
			Description   string `json:"description"`
			ContextLength int    `json:"context_length"`
			Architecture  struct {
				InputModalities  []string `json:"input_modalities"`
				OutputModalities []string `json:"output_modalities"`
			} `json:"architecture"`
			Pricing struct {
				Prompt     string `json:"prompt"`
				Completion string `json:"completion"`
			} `json:"pricing"`
		} `json:"data"`
	}
	response, err := c.api.Get[catalogResponse](ctx, path, false)
	if err != nil {
		return nil, err
	}
	models := make([]Model, 0, len(response.Data))
	for _, item := range response.Data {
		if !supportsRole(item.Architecture.InputModalities, item.Architecture.OutputModalities, role) {
			continue
		}
		if item.ID == "" {
			continue
		}
		name := item.Name
		if name == "" {
			name = item.ID
		}
		models = append(models, Model{
			ID: item.ID, Name: name, Description: item.Description,
			ContextLength: item.ContextLength, PromptPricePerToken: item.Pricing.Prompt,
			CompletionPricePerToken: item.Pricing.Completion,
		})
	}
	c.catalogMu.Lock()
	c.catalogs[role] = catalogEntry{expires: now.Add(modelCacheTTL), models: append([]Model(nil), models...)}
	c.catalogMu.Unlock()
	return models, nil
}

// ModelByID looks up one model in the role catalog. A miss refreshes the
// cached catalog once so a model that was absent (or a stale catalog entry)
// can be priced without keeping a failed lookup cached forever.
func (c *Client) ModelByID(ctx context.Context, role ModelRole, id string) (Model, bool, error) {
	if role != EmbeddingRole && role != ChatRole {
		return Model{}, false, fmt.Errorf("unsupported OpenRouter model role %q", role)
	}
	now := time.Now()
	c.catalogMu.Lock()
	entry, cached := c.catalogs[role]
	fresh := cached && now.Before(entry.expires)
	var models []Model
	if fresh {
		models = append([]Model(nil), entry.models...)
	}
	c.catalogMu.Unlock()
	if !fresh {
		// Cold or expired catalog: one upstream fetch is enough.
		models, err := c.fetchModelCatalog(ctx, role, now)
		if err != nil {
			return Model{}, false, err
		}
		for _, model := range models {
			if model.ID == id {
				return model, true, nil
			}
		}
		return Model{}, false, nil
	}
	for _, model := range models {
		if model.ID == id {
			return model, true, nil
		}
	}
	// The cached catalog does not list the model; refresh once so a newly
	// listed model is not left permanently unpriced.
	models, err := c.fetchModelCatalog(ctx, role, time.Now())
	if err != nil {
		return Model{}, false, err
	}
	for _, model := range models {
		if model.ID == id {
			return model, true, nil
		}
	}
	return Model{}, false, nil
}

func supportsRole(inputs, outputs []string, role ModelRole) bool {
	has := func(values []string, target string) bool {
		return slices.Contains(values, target)
	}
	if role == EmbeddingRole {
		return has(outputs, "embeddings") && has(inputs, "text")
	}
	return has(inputs, "text") && has(outputs, "text")
}

// ParsePrice converts a catalog price string to a per-token float.
func ParsePrice(raw string) (float64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, fmt.Errorf("empty price")
	}
	return strconv.ParseFloat(raw, 64)
}
