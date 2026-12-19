// Package opencode is the thin OpenCode inference client. It targets OpenCode's
// OpenAI-compatible inference API, whose base URL and catalog depend on the
// selected plan (pay-as-you-go or Go). Chat and embedding wire behavior lives in
// pkg/ai/openaicompat; this package owns the plan URLs, catalog shape, bare
// model IDs, pricing conversion, and free-tier availability.
package opencode

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/romankreisel/decision-forge/pkg/ai/openaicompat"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
)

// Plan selects the OpenCode base URL and catalog.
type Plan string

// Supported plans. Go is the default in project config.
const (
	PlanGo   Plan = "go"
	PlanPayg Plan = "payg"
)

const (
	// defaultRoot is OpenCode's inference root; the Go plan adds /go.
	defaultRoot = "https://opencode.ai/inference"
	// modelCacheTTL matches the OpenRouter catalog cache.
	modelCacheTTL = 10 * time.Minute
	// priceUnit is the catalog pricing unit: USD per 1M tokens.
	priceUnit = 1_000_000
	// freeTierReason marks models OpenCode serves only to its own client.
	freeTierReason = "free_tier_only"
)

// Model is the normalized subset of an OpenCode catalog entry used by Settings.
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

// ClientOption customizes the transport, key, or (for tests) the API root.
type ClientOption func(*Client)

// WithHTTPClient overrides the HTTP client.
func WithHTTPClient(httpClient *http.Client) ClientOption {
	return func(c *Client) {
		if httpClient != nil {
			c.httpClient = httpClient
		}
	}
}

// WithAPIKey sets the OpenCode API key used by chat, embeddings, and the
// authenticated credential check.
func WithAPIKey(apiKey string) ClientOption {
	return func(c *Client) { c.apiKey = apiKey }
}

// WithBaseURL overrides the inference root. It exists for deterministic tests;
// production always uses the plan's fixed URL.
func WithBaseURL(baseURL string) ClientOption {
	return func(c *Client) { c.root = strings.TrimRight(baseURL, "/") }
}

// Client calls OpenCode. The catalog is fetched without the key so
// restricted keys can still browse models.
type Client struct {
	plan       Plan
	root       string
	apiKey     string
	httpClient *http.Client
	chatAPI    *openaicompat.Client
	catalogAPI *openaicompat.Client

	mu    sync.Mutex
	cache map[provider.CatalogRole]catalogEntry
}

type catalogEntry struct {
	expires time.Time
	models  []Model
}

// New creates an OpenCode client for one plan. An unknown or empty plan falls
// back to Go, matching the project-config default.
func New(plan Plan, options ...ClientOption) *Client {
	c := &Client{
		plan:       normalizePlan(plan),
		httpClient: &http.Client{Timeout: 30 * time.Second},
		cache:      make(map[provider.CatalogRole]catalogEntry),
	}
	c.root = defaultRootFor(c.plan)
	for _, option := range options {
		if option != nil {
			option(c)
		}
	}
	c.rebuild()
	return c
}

func normalizePlan(plan Plan) Plan {
	if plan == PlanPayg {
		return PlanPayg
	}
	return PlanGo
}

func defaultRootFor(plan Plan) string {
	if normalizePlan(plan) == PlanPayg {
		return defaultRoot
	}
	return defaultRoot + "/go"
}

func (c *Client) rebuild() {
	c.chatAPI = openaicompat.New(c.apiKey,
		openaicompat.WithBaseURL(c.root+"/openai/v1"),
		openaicompat.WithHTTPClient(c.httpClient))
	c.catalogAPI = openaicompat.New(c.apiKey,
		openaicompat.WithBaseURL(c.root),
		openaicompat.WithHTTPClient(c.httpClient))
}

// WithAPIKey returns a client sharing this client's plan, endpoint, and
// transport but using apiKey.
func (c *Client) WithAPIKey(apiKey string) *Client {
	return New(c.plan,
		WithAPIKey(apiKey),
		WithBaseURL(c.root),
		WithHTTPClient(c.httpClient))
}

// Plan returns the selected plan.
func (c *Client) Plan() Plan { return c.plan }

// ChatBaseURL returns the OpenAI-compatible chat/embeddings base.
func (c *Client) ChatBaseURL() string { return c.root + "/openai/v1" }

// CatalogURL returns the model catalog URL for the selected plan.
func (c *Client) CatalogURL() string { return c.root + "/v1/models" }

// StreamChatCompletion starts a streaming chat completion.
func (c *Client) StreamChatCompletion(ctx context.Context, model string, messages []openaicompat.ChatMessage, tools []openaicompat.ToolSchema, opts openaicompat.ChatOptions) (*openaicompat.ChatStream, error) {
	return c.chatAPI.StreamChatCompletion(ctx, model, messages, tools, opts)
}

// ChatCompletionWithUsage performs a non-streaming completion.
func (c *Client) ChatCompletionWithUsage(ctx context.Context, model string, messages []openaicompat.ChatMessage, jsonResponseFormat bool, opts openaicompat.ChatOptions) (string, openaicompat.Usage, error) {
	return c.chatAPI.ChatCompletionWithUsage(ctx, model, messages, jsonResponseFormat, opts)
}

// ProbeChatCompletion implements the connection-test request and accepts an
// empty content string as a successful provider response.
func (c *Client) ProbeChatCompletion(ctx context.Context, model string, messages []openaicompat.ChatMessage, opts openaicompat.ChatOptions) (openaicompat.CompletionProbe, error) {
	return c.chatAPI.ProbeChatCompletion(ctx, model, messages, opts)
}

// Embeddings returns one vector per input. Embedding requests never carry the
// shareable chat session header.
func (c *Client) Embeddings(ctx context.Context, model string, inputs []string) ([][]float64, error) {
	return c.chatAPI.Embeddings(ctx, model, inputs)
}

// EmbeddingsWithUsage is Embeddings plus provider-reported token usage. The
// retrieval evaluation harness uses it to measure real cost.
func (c *Client) EmbeddingsWithUsage(ctx context.Context, model string, inputs []string) ([][]float64, openaicompat.Usage, error) {
	return c.chatAPI.EmbeddingsWithUsage(ctx, model, inputs)
}

// CheckCredentials performs an authenticated catalog read and returns the
// provider error unchanged so the caller can classify 401/403. It spends no
// tokens.
func (c *Client) CheckCredentials(ctx context.Context) error {
	type credentialsResponse struct {
		Data []map[string]any `json:"data"`
	}
	_, err := c.catalogAPI.Get[credentialsResponse](ctx, "/v1/models", true)
	return err
}

// Models returns role-compatible models, filtered by query. The catalog is
// cached briefly to avoid an upstream request per keystroke.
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

// ContextLength returns the model's context window from the cached chat
// catalog.
func (c *Client) ContextLength(ctx context.Context, model string) (int, bool) {
	models, err := c.Models(ctx, provider.CatalogChat, "")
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

// PricePerToken returns the catalog price converted from per-1M to per-token.
func (c *Client) PricePerToken(model string) (float64, float64, bool) {
	return c.PricePerTokenContext(context.Background(), model)
}

// PricePerTokenContext resolves a model's catalog price using ctx for the
// catalog request. A failed catalog read or absent model returns ok=false and
// is not cached; only successful catalog reads are cached.
func (c *Client) PricePerTokenContext(ctx context.Context, model string) (float64, float64, bool) {
	if ctx == nil {
		ctx = context.Background()
	}
	now := time.Now()
	c.mu.Lock()
	entry, cached := c.cache[provider.CatalogChat]
	fresh := cached && now.Before(entry.expires)
	var models []Model
	if fresh {
		models = append([]Model(nil), entry.models...)
	}
	c.mu.Unlock()
	if !fresh {
		var err error
		models, err = c.fetchModelCatalog(ctx, provider.CatalogChat, now)
		if err != nil {
			return 0, 0, false
		}
		for _, candidate := range models {
			if candidate.ID == model {
				return candidate.PromptPricePerToken, candidate.CompletionPricePerToken, true
			}
		}
		return 0, 0, false
	}
	for _, candidate := range models {
		if candidate.ID == model {
			return candidate.PromptPricePerToken, candidate.CompletionPricePerToken, true
		}
	}
	// A miss in a cached catalog may be a model added since the cache was
	// populated; refresh once so a missing model is never permanently unpriced.
	models, err := c.fetchModelCatalog(ctx, provider.CatalogChat, time.Now())
	if err != nil {
		return 0, 0, false
	}
	for _, candidate := range models {
		if candidate.ID == model {
			return candidate.PromptPricePerToken, candidate.CompletionPricePerToken, true
		}
	}
	return 0, 0, false
}

type catalogItem struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Type        string `json:"type"`
	Limit       struct {
		Context int `json:"context"`
	} `json:"limit"`
	Cost struct {
		Text struct {
			Input struct {
				Price float64 `json:"price"`
			} `json:"input"`
			Output struct {
				Price float64 `json:"price"`
			} `json:"output"`
		} `json:"text"`
	} `json:"cost"`
	Capabilities struct {
		Input struct {
			Text *bool `json:"text"`
		} `json:"input"`
		Output struct {
			Text *bool `json:"text"`
		} `json:"output"`
		Embeddings *bool `json:"embeddings"`
	} `json:"capabilities"`
}

type catalogResponse struct {
	Data []catalogItem `json:"data"`
}

func (c *Client) modelCatalog(ctx context.Context, role provider.CatalogRole) ([]Model, error) {
	if role != provider.CatalogChat && role != provider.CatalogEmbedding {
		return nil, fmt.Errorf("unsupported OpenCode model role %q", role)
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

// fetchModelCatalog bypasses the cache, stores a successful response, and
// returns the role-compatible models.
func (c *Client) fetchModelCatalog(ctx context.Context, role provider.CatalogRole, now time.Time) ([]Model, error) {
	response, err := c.catalogAPI.Get[catalogResponse](ctx, "/v1/models", false)
	if err != nil {
		return nil, err
	}
	models := make([]Model, 0, len(response.Data))
	for _, item := range response.Data {
		if item.ID == "" || !supportsRole(item, role) {
			continue
		}
		name := item.Name
		if name == "" {
			name = item.ID
		}
		prompt := item.Cost.Text.Input.Price / priceUnit
		completion := item.Cost.Text.Output.Price / priceUnit
		available := true
		reason := ""
		if role == provider.CatalogChat && isFreeChatModel(item.ID, prompt, completion) {
			available = false
			reason = freeTierReason
		}
		models = append(models, Model{
			ID: item.ID, Name: name, Description: item.Description,
			ContextLength:       item.Limit.Context,
			PromptPricePerToken: prompt, CompletionPricePerToken: completion,
			Available: available, UnavailableReason: reason,
		})
	}
	c.mu.Lock()
	c.cache[role] = catalogEntry{expires: now.Add(modelCacheTTL), models: append([]Model(nil), models...)}
	c.mu.Unlock()
	return models, nil
}

// supportsRole maps OpenCode's catalog entries to a picker role. OpenCode's
// `type` is authoritative when present; capabilities are a fallback for entries
// that omit it.
func supportsRole(item catalogItem, role provider.CatalogRole) bool {
	kind := strings.ToLower(strings.TrimSpace(item.Type))
	switch role {
	case provider.CatalogEmbedding:
		if kind != "" {
			return kind == "embedding"
		}
		return item.Capabilities.Embeddings != nil && *item.Capabilities.Embeddings
	default:
		if kind != "" {
			return kind == "chat"
		}
		return item.Capabilities.Output.Text != nil && *item.Capabilities.Output.Text
	}
}

// isFreeChatModel reports whether OpenCode serves a chat model only inside its
// own client. OpenCode rejects other clients with HTTP 403.
func isFreeChatModel(id string, prompt, completion float64) bool {
	return (prompt == 0 && completion == 0) || strings.HasSuffix(strings.ToLower(id), "-free")
}
