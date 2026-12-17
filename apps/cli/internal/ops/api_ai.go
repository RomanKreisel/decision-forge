package ops

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/romankreisel/decision-forge/pkg/ai/chat"
	"github.com/romankreisel/decision-forge/pkg/ai/openaicompat"
	aiopencode "github.com/romankreisel/decision-forge/pkg/ai/opencode"
	aiopenrouter "github.com/romankreisel/decision-forge/pkg/ai/openrouter"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	provideropencode "github.com/romankreisel/decision-forge/pkg/ai/provider/opencode"
	provideropenrouter "github.com/romankreisel/decision-forge/pkg/ai/provider/openrouter"
	"github.com/romankreisel/decision-forge/pkg/api"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/rag"
	"github.com/romankreisel/decision-forge/pkg/secrets"
)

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

// Conventional provider environment variables for CI and headless runs where
// no OS keychain is available.
const (
	openRouterAPIKeyEnv = "OPENROUTER_API_KEY"
	openCodeAPIKeyEnv   = "OPENCODE_API_KEY"
)

// providerAPIKeyEnvName returns the conventional environment variable for a
// provider, or "" when it has no environment-backed credential.
func providerAPIKeyEnvName(provider string) string {
	switch strings.TrimSpace(provider) {
	case config.ProviderOpenRouter:
		return openRouterAPIKeyEnv
	case config.ProviderOpenCode:
		return openCodeAPIKeyEnv
	default:
		return ""
	}
}

// providerKeyFromEnv returns a non-empty provider credential from the process
// environment. It is the fallback for CI/headless runs without a keychain.
func providerKeyFromEnv(provider string) (string, bool) {
	name := providerAPIKeyEnvName(provider)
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
	if provider == config.ProviderFake {
		return "", nil
	}
	var accountErr error
	if store != nil {
		account, err := aiKeyAccountForConfig(cfg, provider)
		if err != nil {
			accountErr = err
		} else if key, err := store.Get(account); err == nil && strings.TrimSpace(key) != "" {
			return key, nil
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

// resolveProviderKey reads the provider key for the configured scope.
func (h *APIHandler) resolveProviderKey(cfg *config.Config, provider string) (string, error) {
	return providerKeyFromStore(cfg, provider, h.secrets)
}

// resolveAI loads the current project config and resolves the selected provider.
// Chat requires AI enabled and a key; summaries and embeddings require a key;
// catalog reads require neither.
func (h *APIHandler) resolveAI(ctx context.Context, opts aiRuntimeOptions) (*aiRuntime, error) {
	if h.projectRoot == "" {
		return nil, chat.ErrUnavailable
	}
	cfg, err := config.Load(h.projectRoot)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", chat.ErrUnavailable, err)
	}
	if opts.RequireEnabled && !cfg.AIEnabled {
		return nil, chat.ErrUnavailable
	}
	name := strings.TrimSpace(cfg.AIProvider)
	if name == "" {
		return nil, fmt.Errorf("%w: choose an AI provider in Settings", chat.ErrUnavailable)
	}
	plan := cfg.AIOpenCodePlan
	if plan == "" {
		plan = config.OpenCodePlanGo
	}
	key := ""
	if opts.RequireKey && name != config.ProviderFake {
		key, err = h.resolveProviderKey(cfg, name)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", chat.ErrUnavailable, err)
		}
	}
	rt, err := h.buildAIRuntime(ctx, aiRuntimeFactoryConfig{Provider: name, Plan: plan, Key: key})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", chat.ErrUnavailable, err)
	}
	rt.Config = cfg
	// Chat sets its conversation session; summaries, previews, and search set
	// their own content-scoped session before each provider call.
	return rt, nil
}

// resolveAICatalog resolves the provider catalog without enabling AI or reading
// a key. An empty provider is a distinct, user-actionable error.
func (h *APIHandler) resolveAICatalog(ctx context.Context) (*aiRuntime, error) {
	if h.projectRoot == "" {
		return nil, errAIProviderMissing
	}
	cfg, err := config.Load(h.projectRoot)
	if err != nil {
		return nil, err
	}
	return h.resolveAICatalogFor(ctx, cfg.AIProvider, cfg.AIOpenCodePlan)
}

// resolveAICatalogFor resolves a catalog for an explicit provider/plan, so a
// staged provider change can be validated before it is saved.
func (h *APIHandler) resolveAICatalogFor(ctx context.Context, name, plan string) (*aiRuntime, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errAIProviderMissing
	}
	if !config.IsSupportedAIProvider(name) {
		return nil, fmt.Errorf("%w: %q", errAIProviderUnsupported, name)
	}
	if strings.TrimSpace(plan) == "" {
		plan = config.OpenCodePlanGo
	}
	rt, err := h.buildAIRuntime(ctx, aiRuntimeFactoryConfig{Provider: name, Plan: plan})
	if err != nil {
		return nil, err
	}
	return rt, nil
}

// resolveAICatalogInput chooses the catalog provider: an explicit query value
// (Settings browsing a staged provider) or the saved configuration.
func (h *APIHandler) resolveAICatalogInput(ctx context.Context, input *api.ListAIModelsInput) (*aiRuntime, error) {
	if strings.TrimSpace(input.Provider) == "" {
		return h.resolveAICatalog(ctx)
	}
	plan := strings.TrimSpace(input.Plan)
	if plan == "" && input.Provider == config.ProviderOpenCode && h.projectRoot != "" {
		if cfg, err := config.Load(h.projectRoot); err == nil && cfg.AIProvider == input.Provider {
			plan = cfg.AIOpenCodePlan
		}
	}
	return h.resolveAICatalogFor(ctx, input.Provider, plan)
}

// errAIModelsUnavailable is the stable prefix the Settings UI recognizes when a
// save is rejected because a selected model is no longer offered.
const errAIModelsUnavailable = "AI model selection is invalid"

// validateAIModelSelection rejects a save whose selected models are missing from
// a provider catalog that was fetched successfully. A catalog transport failure
// is not a validation failure: offline settings remain editable, and the
// connection test reports provider reachability separately. mode "changed"
// validates only roles whose effective model changed (used when the chat picker
// persists one model); otherwise every role is validated.
func (h *APIHandler) validateAIModelSelection(ctx context.Context, next, previous *config.Config, mode string) error {
	if !next.AIEnabled || strings.TrimSpace(next.AIProvider) == "" {
		return nil
	}
	if next.AIProvider == config.ProviderFake {
		// The scripted provider has no external catalog; tests and demos may use
		// arbitrary model IDs.
		return nil
	}
	rt, err := h.resolveAICatalogFor(ctx, next.AIProvider, next.AIOpenCodePlan)
	if err != nil || rt.Catalog == nil {
		return nil
	}
	chatModels, chatErr := rt.Catalog.Models(ctx, provider.CatalogChat, "")
	embeddingModels, embeddingErr := rt.Catalog.Models(ctx, provider.CatalogEmbedding, "")
	if chatErr != nil || embeddingErr != nil {
		return nil
	}

	type roleCheck struct {
		label   string
		model   string
		changed bool
		models  []provider.CatalogModel
	}
	changedOnly := strings.EqualFold(strings.TrimSpace(mode), "changed") && previous != nil
	if previous != nil && (previous.AIProvider != next.AIProvider || previous.AIOpenCodePlan != next.AIOpenCodePlan) {
		// A provider or plan switch can make every stored model invalid, even
		// when its ID string did not change.
		changedOnly = false
	}
	checks := []roleCheck{
		{label: "chat", model: next.EffectiveAIChatModel(), models: chatModels},
		{label: "summary", model: next.EffectiveAISummaryModel(), models: chatModels},
		{label: "search", model: next.EffectiveAISearchModel(), models: chatModels},
		{label: "embedding", model: next.EffectiveAIEmbeddingModel(), models: embeddingModels},
	}
	if changedOnly {
		checks[0].changed = next.EffectiveAIChatModel() != previous.EffectiveAIChatModel()
		checks[1].changed = next.EffectiveAISummaryModel() != previous.EffectiveAISummaryModel()
		checks[2].changed = next.EffectiveAISearchModel() != previous.EffectiveAISearchModel()
		checks[3].changed = next.EffectiveAIEmbeddingModel() != previous.EffectiveAIEmbeddingModel()
	}

	var problems []string
	for _, check := range checks {
		if changedOnly && !check.changed {
			continue
		}
		available := false
		found := false
		for _, model := range check.models {
			if model.ID == check.model {
				found = true
				available = model.Available
				break
			}
		}
		switch {
		case !found:
			problems = append(problems, fmt.Sprintf("%s model %q is not in the %s catalog", check.label, check.model, next.AIProvider))
		case !available:
			problems = append(problems, fmt.Sprintf("%s model %q is not available for %s", check.label, check.model, next.AIProvider))
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("%s for provider %q: %s", errAIModelsUnavailable, next.AIProvider, strings.Join(problems, "; "))
}

// buildAIRuntime uses the injected factory when present; otherwise it builds the
// production provider adapters.
func (h *APIHandler) buildAIRuntime(ctx context.Context, cfg aiRuntimeFactoryConfig) (*aiRuntime, error) {
	if h.aiFactory != nil {
		return h.aiFactory(ctx, cfg)
	}
	return h.defaultAIRuntime(cfg)
}

func (h *APIHandler) defaultAIRuntime(cfg aiRuntimeFactoryConfig) (*aiRuntime, error) {
	switch cfg.Provider {
	case config.ProviderFake:
		p := fakeProvider()
		return &aiRuntime{
			Provider:         p,
			Catalog:          fakeCatalog{},
			Embedder:         p,
			ProviderName:     cfg.Provider,
			CheckCredentials: func(context.Context) error { return nil },
			TestCompletion:   func(context.Context, string) (string, error) { return "", nil },
		}, nil
	case config.ProviderOpenRouter:
		client := h.aiClient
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
	case config.ProviderOpenCode:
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
	default:
		return nil, fmt.Errorf("unsupported AI provider %q", cfg.Provider)
	}
}

// connectionTestSession is a stable, clearly fake session for the completion
// test. It is never persisted as the conversation session.
const connectionTestSession = "ses_test_connection"

// fakeCatalog returns the provider defaults as available entries so E2E model
// pickers work without a network call.
type fakeCatalog struct{}

// Models implements provider.Catalog.
func (fakeCatalog) Models(_ context.Context, role provider.CatalogRole, query string) ([]provider.CatalogModel, error) {
	defaults := config.ProviderDefaultModels(config.ProviderFake)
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

// ListAIModels returns role-compatible models from the selected provider.
// Settings may pass provider/plan to browse the catalog for a staged provider
// before saving; catalog reads are public and never receive the user's key.
func (h *APIHandler) ListAIModels(ctx context.Context, input *api.ListAIModelsInput) (*api.ListAIModelsOutput, error) {
	rt, err := h.resolveAICatalogInput(ctx, input)
	if err != nil {
		if errors.Is(err, errAIProviderMissing) {
			return nil, huma.Error422UnprocessableEntity("choose an AI provider in Settings")
		}
		if errors.Is(err, errAIProviderUnsupported) {
			return nil, huma.Error422UnprocessableEntity("unsupported AI provider")
		}
		return nil, huma.Error502BadGateway("AI model catalog is unavailable")
	}
	if rt.Catalog == nil {
		return nil, huma.Error502BadGateway("AI model catalog is unavailable")
	}
	models, err := rt.Catalog.Models(ctx, provider.CatalogRole(input.Role), input.Query)
	if err != nil {
		return nil, huma.Error502BadGateway("AI model catalog is unavailable")
	}
	items := make([]api.AIModelBody, 0, len(models))
	for _, model := range models {
		items = append(items, api.AIModelBody{
			ID:                      model.ID,
			Name:                    model.Name,
			Description:             model.Description,
			ContextLength:           model.ContextLength,
			PromptPricePerToken:     formatPerTokenPrice(model.PromptPricePerToken),
			CompletionPricePerToken: formatPerTokenPrice(model.CompletionPricePerToken),
			Available:               model.Available,
			UnavailableReason:       model.UnavailableReason,
		})
	}
	return &api.ListAIModelsOutput{Body: items}, nil
}

// TestAIProvider runs a saved-value connection test. Provider failures are a
// 200 response with ok=false and a safe code; only a missing provider, key, or
// model is a 422. The key, Authorization header, and raw provider body are never
// included.
func (h *APIHandler) TestAIProvider(ctx context.Context, input *api.AITestInput) (*api.AITestOutput, error) {
	mode := strings.ToLower(strings.TrimSpace(input.Body.Mode))
	if mode != "credentials" && mode != "completion" {
		return nil, huma.Error422UnprocessableEntity("mode must be credentials or completion")
	}
	rt, err := h.resolveAI(ctx, aiRuntimeOptions{RequireEnabled: true, RequireKey: true})
	if err != nil {
		return nil, huma.Error422UnprocessableEntity(aiUnavailableMessage(err))
	}
	model := rt.Config.EffectiveAIChatModel()
	if mode == "completion" && model == "" {
		return nil, huma.Error422UnprocessableEntity("choose a chat model in Settings")
	}
	result := api.AITestResultBody{Provider: rt.ProviderName, Plan: rt.Plan, Model: model}
	started := time.Now()
	var detail string
	var testErr error
	if mode == "credentials" {
		if rt.CheckCredentials == nil {
			testErr = errors.New("credential check is unavailable")
		} else {
			testErr = rt.CheckCredentials(ctx)
		}
	} else {
		if rt.TestCompletion == nil {
			testErr = errors.New("completion test is unavailable")
		} else {
			detail, testErr = rt.TestCompletion(ctx, model)
		}
	}
	result.LatencyMS = int(time.Since(started).Milliseconds())
	if testErr == nil {
		result.OK = true
		result.Detail = sanitizeTestDetail(detail, rt.Key)
		if result.Detail == "" {
			result.Detail = "The provider accepted the saved credentials and request."
		}
		return &api.AITestOutput{Body: result}, nil
	}
	result.Code, result.Message, result.Detail = classifyAITestError(mode, testErr, rt.Key)
	return &api.AITestOutput{Body: result}, nil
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

// formatPerTokenPrice renders a per-token float in the string shape the existing
// model API uses.
func formatPerTokenPrice(price float64) string {
	return strconv.FormatFloat(price, 'f', -1, 64)
}
