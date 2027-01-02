// Package compatible is the client for user-configured OpenAI-compatible
// endpoints (LM Studio, vLLM, llama.cpp, hosted gateways). Chat and embedding
// wire behavior lives in pkg/ai/openaicompat; this package owns the base URL,
// optional API key, /models catalog, and zero-cost accounting.
package compatible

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

const (
	// modelCacheTTL matches the other provider catalog caches.
	modelCacheTTL = 10 * time.Minute
	// chatTimeout is generous for local CPU inference; context deadlines still
	// cancel sooner.
	chatTimeout = 10 * time.Minute
)

// Model is the normalized subset of a /v1/models entry used by Settings.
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

// ClientOption customizes the transport or API key.
type ClientOption func(*Client)

// WithHTTPClient overrides the HTTP client.
func WithHTTPClient(httpClient *http.Client) ClientOption {
	return func(c *Client) {
		if httpClient != nil {
			c.httpClient = httpClient
		}
	}
}

// WithAPIKey sets the optional API key sent as a Bearer token.
func WithAPIKey(apiKey string) ClientOption {
	return func(c *Client) { c.apiKey = strings.TrimSpace(apiKey) }
}

// Client calls one OpenAI-compatible /v1 root.
type Client struct {
	baseURL    string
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

// New creates a client for baseURL, which is the OpenAI-compatible API root
// including any path prefix (for example http://localhost:1234/v1).
func New(baseURL string, options ...ClientOption) *Client {
	c := &Client{
		baseURL:    strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		httpClient: &http.Client{Timeout: 30 * time.Second},
		cache:      make(map[provider.CatalogRole]catalogEntry),
	}
	for _, option := range options {
		if option != nil {
			option(c)
		}
	}
	chatClient := &http.Client{Transport: c.httpClient.Transport, Timeout: chatTimeout}
	c.chatAPI = openaicompat.New(c.apiKey,
		openaicompat.WithAllowEmptyKey(),
		openaicompat.WithBaseURL(c.baseURL),
		openaicompat.WithHTTPClient(chatClient))
	c.catalogAPI = openaicompat.New(c.apiKey,
		openaicompat.WithAllowEmptyKey(),
		openaicompat.WithBaseURL(c.baseURL),
		openaicompat.WithHTTPClient(c.httpClient))
	return c
}

func compatibleChatOptions(opts openaicompat.ChatOptions) openaicompat.ChatOptions {
	opts.SessionID = ""
	return opts
}

// StreamChatCompletion starts a streaming chat completion.
func (c *Client) StreamChatCompletion(ctx context.Context, model string, messages []openaicompat.ChatMessage, tools []openaicompat.ToolSchema, opts openaicompat.ChatOptions) (*openaicompat.ChatStream, error) {
	return c.chatAPI.StreamChatCompletion(ctx, model, messages, tools, compatibleChatOptions(opts))
}

// ChatCompletionWithUsage performs a non-streaming completion.
func (c *Client) ChatCompletionWithUsage(ctx context.Context, model string, messages []openaicompat.ChatMessage, jsonResponseFormat bool, opts openaicompat.ChatOptions) (string, openaicompat.Usage, error) {
	return c.chatAPI.ChatCompletionWithUsage(ctx, model, messages, jsonResponseFormat, compatibleChatOptions(opts))
}

// ProbeChatCompletion implements the connection-test request.
func (c *Client) ProbeChatCompletion(ctx context.Context, model string, messages []openaicompat.ChatMessage, opts openaicompat.ChatOptions) (openaicompat.CompletionProbe, error) {
	return c.chatAPI.ProbeChatCompletion(ctx, model, messages, compatibleChatOptions(opts))
}

// Embeddings returns one vector per input.
func (c *Client) Embeddings(ctx context.Context, model string, inputs []string) ([][]float64, error) {
	return c.chatAPI.Embeddings(ctx, model, inputs)
}

// EmbeddingsWithUsage is Embeddings plus provider-reported token usage.
func (c *Client) EmbeddingsWithUsage(ctx context.Context, model string, inputs []string) ([][]float64, openaicompat.Usage, error) {
	return c.chatAPI.EmbeddingsWithUsage(ctx, model, inputs)
}

// CheckCredentials reads the model catalog; it spends no tokens.
func (c *Client) CheckCredentials(ctx context.Context) error {
	_, err := c.catalogAPI.Get[modelsResponse](ctx, "/models", true)
	return err
}

// Models returns catalog models filtered by query. Role filtering is heuristic
// because OpenAI-compatible servers do not report capabilities: chat hides
// embedding-looking IDs when other models exist, and embedding prefers
// embedding-looking IDs when present.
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

// PricePerToken reports zero cost: pricing metadata is not available on
// generic compatible endpoints.
func (c *Client) PricePerToken(string) (float64, float64, bool) {
	return 0, 0, true
}

// PricePerTokenContext is PricePerToken for the context-aware pricer seam.
func (c *Client) PricePerTokenContext(context.Context, string) (float64, float64, bool) {
	return 0, 0, true
}

type modelsResponse struct {
	Data []struct {
		ID      string `json:"id"`
		OwnedBy string `json:"owned_by"`
	} `json:"data"`
}

func (c *Client) modelCatalog(ctx context.Context, role provider.CatalogRole) ([]Model, error) {
	if role != provider.CatalogChat && role != provider.CatalogEmbedding {
		return nil, fmt.Errorf("unsupported compatible model role %q", role)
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
	response, err := c.catalogAPI.Get[modelsResponse](ctx, "/models", true)
	if err != nil {
		return nil, err
	}
	all := make([]Model, 0, len(response.Data))
	seen := make(map[string]bool)
	for _, item := range response.Data {
		id := strings.TrimSpace(item.ID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		all = append(all, Model{
			ID:          id,
			Name:        id,
			Description: item.OwnedBy,
			Available:   true,
		})
	}
	models := filterRole(all, role)
	c.mu.Lock()
	c.cache[role] = catalogEntry{expires: now.Add(modelCacheTTL), models: append([]Model(nil), models...)}
	c.mu.Unlock()
	return models, nil
}

func looksLikeEmbedding(id string) bool {
	lower := strings.ToLower(id)
	return strings.Contains(lower, "embed") || strings.Contains(lower, "bge-") || strings.Contains(lower, "e5-")
}

func filterRole(models []Model, role provider.CatalogRole) []Model {
	if role == provider.CatalogEmbedding {
		var embeddings []Model
		for _, model := range models {
			if looksLikeEmbedding(model.ID) {
				embeddings = append(embeddings, model)
			}
		}
		if len(embeddings) > 0 {
			return embeddings
		}
		return models
	}
	var chat []Model
	for _, model := range models {
		if !looksLikeEmbedding(model.ID) {
			chat = append(chat, model)
		}
	}
	if len(chat) > 0 {
		return chat
	}
	return models
}
