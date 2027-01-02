package ops

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"

	"github.com/romankreisel/decision-forge/pkg/ai/chat"
	aicompatible "github.com/romankreisel/decision-forge/pkg/ai/compatible"
	aiollama "github.com/romankreisel/decision-forge/pkg/ai/ollama"
	"github.com/romankreisel/decision-forge/pkg/ai/openaicompat"
	aiopencode "github.com/romankreisel/decision-forge/pkg/ai/opencode"
	aiopenrouter "github.com/romankreisel/decision-forge/pkg/ai/openrouter"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	providercompatible "github.com/romankreisel/decision-forge/pkg/ai/provider/compatible"
	"github.com/romankreisel/decision-forge/pkg/ai/provider/fake"
	providerollama "github.com/romankreisel/decision-forge/pkg/ai/provider/ollama"
	provideropencode "github.com/romankreisel/decision-forge/pkg/ai/provider/opencode"
	provideropenrouter "github.com/romankreisel/decision-forge/pkg/ai/provider/openrouter"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/rag"
	"github.com/romankreisel/decision-forge/pkg/secrets"
)

// resolveAIWithConfig resolves the AI runtime without constructing an
// APIHandler. HTTP handlers and CLI commands share this path.
func resolveAIWithConfig(ctx context.Context, projectRoot string, cfg *config.Config, store secrets.Store, factory aiRuntimeFactory, client *aiopenrouter.Client, opts aiRuntimeOptions) (*aiRuntime, error) {
	if projectRoot == "" {
		return nil, chat.ErrUnavailable
	}
	if opts.RequireEnabled && !cfg.AIEnabled {
		return nil, chat.ErrUnavailable
	}
	name := strings.TrimSpace(cfg.AIProvider)
	if name == "" {
		return nil, fmt.Errorf("%w: choose an AI provider in Settings", chat.ErrUnavailable)
	}
	plan := strings.TrimSpace(cfg.AIOpenCodePlan)
	if plan == "" {
		plan = config.ProviderDefaultPlan(name)
	}
	key := ""
	if opts.RequireKey {
		if config.ProviderKeyless(name) {
			// Keyless providers may still use an optional stored/env key for an
			// authenticating proxy or compatible endpoint.
			key = optionalProviderKeyFromStore(cfg, name, store)
		} else {
			var err error
			key, err = providerKeyFromStore(cfg, name, store)
			if err != nil {
				return nil, fmt.Errorf("%w: %v", chat.ErrUnavailable, err)
			}
		}
	}
	rt, err := buildAIRuntimeWithFactory(ctx, factory, client, aiRuntimeFactoryConfig{
		Provider: name, Plan: plan, Key: key, BaseURL: strings.TrimSpace(cfg.AIBaseURL),
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", chat.ErrUnavailable, err)
	}
	rt.Config = cfg
	return rt, nil
}

// buildAIRuntimeWithFactory uses an injected test factory or the registered
// production provider builder.
func buildAIRuntimeWithFactory(ctx context.Context, factory aiRuntimeFactory, client *aiopenrouter.Client, cfg aiRuntimeFactoryConfig) (*aiRuntime, error) {
	if cfg.Plan == "" {
		cfg.Plan = config.ProviderDefaultPlan(cfg.Provider)
	}
	if factory != nil {
		return factory(ctx, cfg)
	}
	return buildDefaultAIRuntime(client, cfg)
}

type aiProviderBuilder func(cfg aiRuntimeFactoryConfig, client *aiopenrouter.Client) (*aiRuntime, error)

// aiProviderBuilders is the single registration point for named provider
// presets. Provider metadata lives in provider.Descriptor; adding a provider
// registers a descriptor and one builder rather than editing switches in the
// API handler, CLI, export, config, and status paths.
var aiProviderBuilders = map[string]aiProviderBuilder{
	config.ProviderFake: func(cfg aiRuntimeFactoryConfig, _ *aiopenrouter.Client) (*aiRuntime, error) {
		p := fakeProvider()
		return &aiRuntime{
			Provider: p, Catalog: fakeCatalog{provider: cfg.Provider}, Embedder: p, ProviderName: cfg.Provider,
			CheckCredentials: func(context.Context) error { return nil },
			TestCompletion:   func(context.Context, string) (string, error) { return "", nil },
		}, nil
	},
	config.ProviderOpenRouter: func(cfg aiRuntimeFactoryConfig, injected *aiopenrouter.Client) (*aiRuntime, error) {
		client := injected
		if client == nil {
			client = aiopenrouter.NewClient("")
		}
		if cfg.Key != "" {
			client = client.WithAPIKey(cfg.Key)
		}
		adapter := provideropenrouter.New(client)
		return &aiRuntime{
			Provider: adapter, Pricer: adapter, Catalog: adapter, Embedder: client,
			Key: cfg.Key, ProviderName: cfg.Provider,
			CheckCredentials: client.KeyStatus,
			TestCompletion: func(ctx context.Context, model string) (string, error) {
				return probeCompletion(ctx, func(opts openaicompat.ChatOptions) (openaicompat.CompletionProbe, error) {
					return client.ProbeChatCompletion(ctx, model,
						[]openaicompat.ChatMessage{{Role: "user", Content: "Reply with OK"}}, opts)
				})
			},
		}, nil
	},
	config.ProviderOpenCode: func(cfg aiRuntimeFactoryConfig, _ *aiopenrouter.Client) (*aiRuntime, error) {
		client := aiopencode.New(aiopencode.Plan(cfg.Plan), aiopencode.WithAPIKey(cfg.Key))
		adapter := provideropencode.New(client)
		return &aiRuntime{
			Provider: adapter, Pricer: adapter, Catalog: adapter, Embedder: adapter,
			Key: cfg.Key, ProviderName: cfg.Provider, Plan: cfg.Plan,
			CheckCredentials: client.CheckCredentials,
			TestCompletion: func(ctx context.Context, model string) (string, error) {
				return probeCompletion(ctx, func(opts openaicompat.ChatOptions) (openaicompat.CompletionProbe, error) {
					return client.ProbeChatCompletion(ctx, model,
						[]openaicompat.ChatMessage{{Role: "user", Content: "Reply with OK"}}, opts)
				})
			},
		}, nil
	},
	config.ProviderOllama: func(cfg aiRuntimeFactoryConfig, _ *aiopenrouter.Client) (*aiRuntime, error) {
		options := []aiollama.ClientOption{aiollama.WithAPIKey(cfg.Key)}
		if strings.TrimSpace(cfg.BaseURL) != "" {
			options = append(options, aiollama.WithBaseURL(cfg.BaseURL))
		}
		client := aiollama.New(options...)
		adapter := providerollama.New(client)
		return &aiRuntime{
			Provider: adapter, Pricer: adapter, Catalog: adapter, Embedder: adapter,
			Key: cfg.Key, ProviderName: cfg.Provider,
			CheckCredentials: client.CheckCredentials,
			TestCompletion: func(ctx context.Context, model string) (string, error) {
				return probeCompletion(ctx, func(opts openaicompat.ChatOptions) (openaicompat.CompletionProbe, error) {
					return client.ProbeChatCompletion(ctx, model,
						[]openaicompat.ChatMessage{{Role: "user", Content: "Reply with OK"}}, opts)
				})
			},
		}, nil
	},
	config.ProviderOpenAICompatible: func(cfg aiRuntimeFactoryConfig, _ *aiopenrouter.Client) (*aiRuntime, error) {
		if strings.TrimSpace(cfg.BaseURL) == "" {
			return nil, fmt.Errorf("ai_base_url is required for provider %q", cfg.Provider)
		}
		client := aicompatible.New(cfg.BaseURL, aicompatible.WithAPIKey(cfg.Key))
		adapter := providercompatible.New(client)
		return &aiRuntime{
			Provider: adapter, Pricer: adapter, Catalog: adapter, Embedder: adapter,
			Key: cfg.Key, ProviderName: cfg.Provider,
			CheckCredentials: client.CheckCredentials,
			TestCompletion: func(ctx context.Context, model string) (string, error) {
				return probeCompletion(ctx, func(opts openaicompat.ChatOptions) (openaicompat.CompletionProbe, error) {
					return client.ProbeChatCompletion(ctx, model,
						[]openaicompat.ChatMessage{{Role: "user", Content: "Reply with OK"}}, opts)
				})
			},
		}, nil
	},
}

// buildDefaultAIRuntime looks up the provider descriptor and registered
// builder. Unknown providers or unsupported plans fail closed.
func buildDefaultAIRuntime(client *aiopenrouter.Client, cfg aiRuntimeFactoryConfig) (*aiRuntime, error) {
	descriptor, ok := provider.DescriptorFor(cfg.Provider)
	if !ok {
		return nil, fmt.Errorf("unsupported AI provider %q", cfg.Provider)
	}
	if cfg.Plan == "" {
		cfg.Plan = descriptor.DefaultPlan
	}
	if len(descriptor.Plans) > 0 && !descriptor.SupportsPlan(cfg.Plan) {
		return nil, fmt.Errorf("unsupported AI plan %q for provider %q", cfg.Plan, cfg.Provider)
	}
	builder, ok := aiProviderBuilders[cfg.Provider]
	if !ok {
		return nil, fmt.Errorf("no runtime builder registered for AI provider %q", cfg.Provider)
	}
	return builder(cfg, client)
}

// fakeProvider resolves the scripted provider used by tests and demo mode.
var fakeProviders sync.Map

func fakeProvider() *fake.Provider {
	dir := os.Getenv(fakeScriptsEnv)
	if strings.TrimSpace(dir) == "" {
		dir = defaultFakeScriptsDir
	}
	if cached, ok := fakeProviders.Load(dir); ok {
		return cached.(*fake.Provider)
	}
	created := fake.MustNew(dir)
	actual, _ := fakeProviders.LoadOrStore(dir, created)
	return actual.(*fake.Provider)
}

// errAIProviderMissing reports that AI features need a provider but the project
// has none selected yet. It maps to 422 for catalog and test endpoints.
var errAIProviderMissing = errors.New("choose an AI provider")

// errAIProviderUnsupported reports an explicit catalog provider outside the
// named presets. It maps to 422 for the catalog endpoint.
var errAIProviderUnsupported = errors.New("unsupported AI provider")

// aiRuntime is the resolved AI wiring for one request: the provider seam, its
// optional capabilities, the effective config, and the keychain account.
type aiRuntime struct {
	Provider provider.Provider
	Pricer   provider.Pricer
	Catalog  provider.Catalog
	Embedder rag.Embedder

	Config       *config.Config
	Key          string
	ProviderName string
	Plan         string

	// CheckCredentials and TestCompletion are the saved-value connection-test
	// operations. They are set by the provider factory so tests can substitute
	// deterministic transports without bypassing the endpoint.
	CheckCredentials func(context.Context) error
	TestCompletion   func(context.Context, string) (string, error)
}

// aiRuntimeOptions selects which preconditions a caller needs.
type aiRuntimeOptions struct {
	RequireEnabled bool
	RequireKey     bool
}

// aiRuntimeFactoryConfig is the input to an injected runtime factory.
type aiRuntimeFactoryConfig struct {
	Provider string
	Plan     string
	Key      string
	BaseURL  string
}

// aiRuntimeFactory builds provider wiring. Tests inject a deterministic version.
type aiRuntimeFactory func(ctx context.Context, cfg aiRuntimeFactoryConfig) (*aiRuntime, error)

// aiKeyAccountForConfig returns the keychain account for the project's current
// key scope. A project-scoped read never generates a missing project ID.
func aiKeyAccountForConfig(cfg *config.Config, provider string) (string, error) {
	scope := strings.TrimSpace(cfg.AIKeyScope)
	if scope == "" {
		scope = config.AIKeyScopeGlobal
	}
	switch scope {
	case config.AIKeyScopeGlobal:
		return secrets.GlobalAIKeyAccount(provider), nil
	case config.AIKeyScopeProject:
		projectID := strings.TrimSpace(cfg.ProjectID)
		if projectID == "" {
			return "", errors.New("project ID is missing; save the project configuration to initialize it")
		}
		return secrets.ProjectAIKeyAccount(projectID, provider), nil
	default:
		return "", fmt.Errorf("unsupported AI key scope %q", scope)
	}
}

// providerKeyFromEnv returns a non-empty provider credential from the process
// environment. It is the fallback for CI/headless runs without a keychain.
func providerKeyFromEnv(provider string) (string, bool) {
	name := config.ProviderEnvKey(strings.TrimSpace(provider))
	if name == "" {
		return "", false
	}
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return "", false
	}
	return value, true
}

func providerKeyConfiguredFromEnv(provider string) bool {
	_, ok := providerKeyFromEnv(provider)
	return ok
}

// providerKeyFromStore reads the provider key for the configured scope from the
// OS keychain, then falls back to the provider's conventional environment
// variable. A missing project keychain entry never falls back to the global
// keychain account.
func providerKeyFromStore(cfg *config.Config, provider string, store secrets.Store) (string, error) {
	if config.ProviderKeyless(provider) {
		return "", nil
	}
	var accountErr error
	if store != nil {
		account, err := aiKeyAccountForConfig(cfg, provider)
		if err != nil {
			accountErr = err
		} else if key, err := store.Get(account); err == nil {
			if strings.TrimSpace(key) != "" {
				return key, nil
			}
		} else if !errors.Is(err, secrets.ErrNotFound) {
			return "", fmt.Errorf("read provider key from keychain: %w", err)
		}
	}
	if key, ok := providerKeyFromEnv(provider); ok {
		return key, nil
	}
	if store == nil {
		return "", errors.New("provider key is not configured")
	}
	if accountErr != nil {
		return "", accountErr
	}
	if strings.EqualFold(strings.TrimSpace(cfg.AIKeyScope), config.AIKeyScopeProject) {
		return "", errors.New("project provider key is not configured")
	}
	return "", errors.New("provider key is not configured")
}

// optionalProviderKeyFromStore reads a key when one exists for a keyless
// provider, ignoring missing entries and unreadable stores.
func optionalProviderKeyFromStore(cfg *config.Config, provider string, store secrets.Store) string {
	if store != nil {
		if account, err := aiKeyAccountForConfig(cfg, provider); err == nil {
			if key, err := store.Get(account); err == nil && strings.TrimSpace(key) != "" {
				return key
			}
		}
	}
	if key, ok := providerKeyFromEnv(provider); ok {
		return key
	}
	return ""
}

// connectionTestSession is a stable, clearly fake session for the completion
// test. It is never persisted as the conversation session.
const connectionTestSession = "ses_test_connection"

// fakeCatalog returns the provider defaults as available entries so E2E model
// pickers work without a network call.
type fakeCatalog struct {
	provider string
}

// Models implements provider.Catalog.
func (c fakeCatalog) Models(_ context.Context, role provider.CatalogRole, query string) ([]provider.CatalogModel, error) {
	defaults := config.ProviderDefaultModels(c.provider)
	id := defaults.ChatModel
	if role == provider.CatalogEmbedding {
		id = defaults.EmbeddingModel
	}
	needle := strings.ToLower(strings.TrimSpace(query))
	if needle != "" && !strings.Contains(strings.ToLower(id), needle) {
		return nil, nil
	}
	return []provider.CatalogModel{{ID: id, Name: id, Available: true}}, nil
}

// probeCompletion runs the tiny non-streaming completion and turns the probe
// into a human-readable detail line. A 2xx with an empty content string is still
// a successful connection: reasoning models may spend a small token budget
// before emitting text.
func probeCompletion(ctx context.Context, probe func(openaicompat.ChatOptions) (openaicompat.CompletionProbe, error)) (string, error) {
	result, err := probe(openaicompat.ChatOptions{MaxTokens: 32, SessionID: connectionTestSession})
	if err != nil {
		return "", err
	}
	detail := fmt.Sprintf("HTTP 200 · finish_reason=%s · %d prompt / %d completion tokens",
		orDash(result.FinishReason), result.Usage.PromptTokens, result.Usage.CompletionTokens)
	if strings.TrimSpace(result.Content) == "" {
		detail += " · no text content (the model may have used the token budget on reasoning)"
	}
	return detail, nil
}

func orDash(value string) string {
	if strings.TrimSpace(value) == "" {
		return "—"
	}
	return value
}

// sanitizeTestDetail keeps diagnostics useful without exposing request
// credentials. The wire client already redacts the key from provider bodies; this
// is a final guard for other error text.
func sanitizeTestDetail(detail, key string) string {
	detail = strings.TrimSpace(detail)
	if detail == "" {
		return ""
	}
	if key != "" {
		detail = strings.ReplaceAll(detail, key, "[redacted]")
	}
	if len(detail) > 1200 {
		detail = detail[:1200] + "…"
	}
	return detail
}

// aiUnavailableMessage returns an actionable message for a missing provider,
// key, or enabled state without leaking internals.
func aiUnavailableMessage(err error) string {
	message := err.Error()
	switch {
	case strings.Contains(message, "choose an AI provider"):
		return "choose an AI provider in Settings"
	case strings.Contains(message, "key is not configured"):
		return "store the provider API key in Settings before testing"
	case errors.Is(err, chat.ErrUnavailable):
		return "enable AI and choose a provider before testing"
	default:
		return "AI provider is unavailable"
	}
}

// classifyAITestError maps a provider failure onto the stable test codes. Raw
// provider bodies are deliberately not surfaced: they may echo request material
// and are not needed for a connection diagnosis.
func classifyAITestError(mode string, err error, key string) (string, string, string) {
	status := 0
	var providerErr *provider.StreamError
	if errors.As(err, &providerErr) {
		status = providerErr.StatusCode
	}
	var httpErr *openaicompat.HTTPError
	if errors.As(err, &httpErr) {
		status = httpErr.StatusCode
	}
	detail := sanitizeTestDetail(err.Error(), key)
	if detail == "" && status != 0 {
		detail = fmt.Sprintf("HTTP %d", status)
	}
	var netErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
		return "network_failed", "The provider did not answer in time.", detail
	}
	switch status {
	case 401:
		return "auth_failed", "The provider rejected the API key.", detail
	case 403:
		if mode == "credentials" {
			return "catalog_scope", "The key cannot read the provider catalog; try the completion test.", detail
		}
		return "entitlement_failed", "The key is valid but lacks access to the selected model or plan.", detail
	case 404:
		return "model_missing", "The selected model is not available on this provider.", detail
	}
	var urlErr *net.OpError
	if errors.As(err, &urlErr) {
		return "network_failed", "The provider could not be reached.", detail
	}
	return "provider_error", "The provider returned an error; check the plan, model, and network.", detail
}
