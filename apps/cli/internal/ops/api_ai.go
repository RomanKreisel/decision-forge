package ops

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/romankreisel/decision-forge/pkg/ai/chat"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	"github.com/romankreisel/decision-forge/pkg/api"
	"github.com/romankreisel/decision-forge/pkg/config"
)

// resolveAI loads the current project config and resolves the selected provider.
// Chat requires AI enabled and a key; summaries and embeddings require a key;
// catalog reads require neither.
func (h *APIHandler) resolveAI(ctx context.Context, opts aiRuntimeOptions) (*aiRuntime, error) {
	if h.projectRoot == "" {
		return nil, chat.ErrUnavailable
	}
	cfg, err := h.loadConfig()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", chat.ErrUnavailable, err)
	}
	return resolveAIWithConfig(ctx, h.projectRoot, cfg, h.secrets, h.aiFactory, h.aiClient, opts)
}

// resolveAICatalog resolves the provider catalog without enabling AI. An empty
// provider is a distinct, user-actionable error. The key and connection address
// are read best-effort so authenticated compatible endpoints can list models.
func (h *APIHandler) resolveAICatalog(ctx context.Context) (*aiRuntime, error) {
	if h.projectRoot == "" {
		return nil, errAIProviderMissing
	}
	cfg, err := h.loadConfig()
	if err != nil {
		return nil, err
	}
	return h.resolveAICatalogFor(ctx, cfg, cfg.AIProvider, cfg.AIOpenCodePlan, cfg.AIBaseURL)
}

// resolveAICatalogFor resolves a catalog for an explicit provider/plan/baseURL,
// so a staged provider change can be validated before it is saved.
func (h *APIHandler) resolveAICatalogFor(ctx context.Context, cfg *config.Config, name, plan, baseURL string) (*aiRuntime, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errAIProviderMissing
	}
	if !config.IsSupportedAIProvider(name) {
		return nil, fmt.Errorf("%w: %q", errAIProviderUnsupported, name)
	}
	if strings.TrimSpace(plan) == "" {
		plan = config.ProviderDefaultPlan(name)
	}
	baseURL = strings.TrimSpace(baseURL)
	key := ""
	if cfg != nil {
		if baseURL == "" && cfg.AIProvider == name {
			baseURL = cfg.AIBaseURL
		}
		key = optionalProviderKeyFromStore(cfg, name, h.secrets)
	}
	return buildAIRuntimeWithFactory(ctx, h.aiFactory, h.aiClient, aiRuntimeFactoryConfig{
		Provider: name, Plan: plan, Key: key, BaseURL: baseURL,
	})
}

// resolveAICatalogInput chooses the catalog provider: an explicit query value
// (Settings browsing a staged provider) or the saved configuration.
func (h *APIHandler) resolveAICatalogInput(ctx context.Context, input *api.ListAIModelsInput) (*aiRuntime, error) {
	if strings.TrimSpace(input.Provider) == "" {
		return h.resolveAICatalog(ctx)
	}
	var cfg *config.Config
	if h.projectRoot != "" {
		if loaded, err := h.loadConfig(); err == nil {
			cfg = loaded
		}
	}
	plan := strings.TrimSpace(input.Plan)
	if plan == "" && config.ProviderDefaultPlan(input.Provider) != "" && cfg != nil && cfg.AIProvider == input.Provider {
		plan = cfg.AIOpenCodePlan
	}
	return h.resolveAICatalogFor(ctx, cfg, input.Provider, plan, input.BaseURL)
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
	if descriptor, ok := config.ProviderDescriptorFor(next.AIProvider); !ok || !descriptor.HasCatalog {
		// Providers without a catalog (fake) accept arbitrary model IDs.
		return nil
	}
	rt, err := h.resolveAICatalogFor(ctx, next, next.AIProvider, next.AIOpenCodePlan, next.AIBaseURL)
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

// formatPerTokenPrice renders a per-token float in the string shape the existing
// model API uses.
func formatPerTokenPrice(price float64) string {
	return strconv.FormatFloat(price, 'f', -1, 64)
}
