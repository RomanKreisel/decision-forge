package api

import (
	"github.com/danielgtaylor/huma/v2"
	"github.com/romankreisel/decision-forge/pkg/config"
)

// ConfigTemplateRefBody is one configured ADR template reference.
type ConfigTemplateRefBody struct {
	Name string `json:"name" doc:"Configured template name"`
	Path string `json:"path" doc:"Template path relative to the ADR directory"`
}

// ConfigAttachmentsBody is the project's attachment policy.
type ConfigAttachmentsBody struct {
	MaxFileBytes int64 `json:"maxFileBytes" doc:"Maximum attachment size in bytes"`
}

// AIPromptBody is one read-only, server-owned AI prompt shown in Settings.
type AIPromptBody struct {
	ID      string `json:"id" doc:"Stable prompt identifier"`
	Content string `json:"content" doc:"Server-owned prompt text (read-only)"`
}

// AIPromptDefaultsBody carries the built-in defaults for the editable prompts.
type AIPromptDefaultsBody struct {
	ChatSystem   string `json:"chatSystem" doc:"Default chat system prompt"`
	SearchRerank string `json:"searchRerank" doc:"Default semantic-search rerank prompt"`
	SearchAnswer string `json:"searchAnswer" doc:"Default semantic-search answer prompt"`
}

// AIPromptLimitsBody carries the enforced UTF-8 byte limit for each editable
// AI prompt, so clients can validate without duplicating the server constants.
type AIPromptLimitsBody struct {
	ChatSystem   int `json:"chatSystem" doc:"Maximum UTF-8 bytes for ai_chat_system_prompt"`
	Compaction   int `json:"compaction" doc:"Maximum UTF-8 bytes for ai_compaction_prompt"`
	SearchRerank int `json:"searchRerank" doc:"Maximum UTF-8 bytes for ai_search_prompt"`
	SearchAnswer int `json:"searchAnswer" doc:"Maximum UTF-8 bytes for ai_search_answer_prompt"`
}

// AIProviderDefaultsBody is the read-only model defaults for one provider.
type AIProviderDefaultsBody struct {
	ChatModel      string `json:"chatModel" doc:"Default chat model for this provider"`
	SummaryModel   string `json:"summaryModel" doc:"Default ADR-summary model for this provider"`
	SearchModel    string `json:"searchModel" doc:"Default semantic-search model for this provider"`
	EmbeddingModel string `json:"embeddingModel" doc:"Default embedding model for this provider"`
}

// AIProviderDescriptorBody is read-only provider metadata used by the
// Settings provider picker so adding a provider does not require editing a
// hardcoded client list.
type AIProviderDescriptorBody struct {
	ID              string                 `json:"id" doc:"Stable provider identifier"`
	LabelKey        string                 `json:"labelKey,omitempty" doc:"UI translation key for the provider label"`
	KeyURL          string                 `json:"keyURL,omitempty" doc:"Provider page where an API key can be created or managed"`
	Defaults        AIProviderDefaultsBody `json:"defaults" doc:"Default models for this provider"`
	DefaultPlan     string                 `json:"defaultPlan,omitempty" doc:"Default plan for providers with selectable plans"`
	Plans           []string               `json:"plans,omitempty" doc:"Supported plans for this provider"`
	PlanLabelKeys   map[string]string      `json:"planLabelKeys,omitempty" doc:"UI translation keys for each supported plan"`
	Selectable      bool                   `json:"selectable" doc:"Whether the provider is offered in the Settings picker"`
	Keyless         bool                   `json:"keyless,omitempty" doc:"Whether the provider needs no API key (local Ollama, tests/demo)"`
	HasCatalog      bool                   `json:"hasCatalog,omitempty" doc:"Whether the provider exposes a live model catalog"`
	DefaultBaseURL  string                 `json:"defaultBaseUrl,omitempty" doc:"Default connection address shown in Settings"`
	RequiresBaseURL bool                   `json:"requiresBaseUrl,omitempty" doc:"Whether aiBaseUrl must be configured for this provider"`
}

// WebSearchProviderDescriptorBody is read-only web-search provider metadata
// used by Settings for labels and provider key links.
type WebSearchProviderDescriptorBody struct {
	ID          string `json:"id" doc:"Stable web-search provider identifier"`
	LabelKey    string `json:"labelKey,omitempty" doc:"UI translation key for the provider label"`
	KeyURL      string `json:"keyURL,omitempty" doc:"Provider page where an API key can be created or managed"`
	RequiresKey bool   `json:"requiresKey" doc:"Whether the provider needs an API key"`
}

// ConfigBody is the project configuration editable from the web UI.
type ConfigBody struct {
	Version                      int                               `json:"version" doc:"Config schema version (read-only metadata)"`
	ProjectID                    string                            `json:"projectId" doc:"Stable project UUID used to scope project-local AI keys (read-only)"`
	AdrDir                       string                            `json:"adrDir" doc:"ADR directory relative to the project root"`
	Templates                    []ConfigTemplateRefBody           `json:"templates" doc:"Configured ADR templates"`
	Labels                       []string                          `json:"labels" doc:"Project label taxonomy; an empty list disables labels"`
	AIProvider                   string                            `json:"aiProvider" doc:"Selected AI provider; empty until the user chooses one"`
	AIOpencodePlan               string                            `json:"aiOpencodePlan" doc:"OpenCode plan used when aiProvider is opencode"`
	AIBaseURL                    string                            `json:"aiBaseUrl" required:"false" doc:"Connection address for Ollama or an OpenAI-compatible provider"`
	AIKeyScope                   string                            `json:"aiKeyScope" enum:"global,project" doc:"Keychain account scope for the selected provider (global or project)"`
	AIProviderDefaults           map[string]AIProviderDefaultsBody `json:"aiProviderDefaults" required:"false" doc:"Read-only per-provider model defaults"`
	AIEnabled                    bool                              `json:"aiEnabled" doc:"Whether project AI features are enabled"`
	AIEmbeddingModel             string                            `json:"aiEmbeddingModel" doc:"Embedding model used to embed complete ADRs and chat search queries"`
	AIChatModel                  string                            `json:"aiChatModel" doc:"Chat model used by the assistant for the selected provider"`
	AISummaryModel               string                            `json:"aiSummaryModel" doc:"Model used to generate cached ADR summaries and labels for the selected provider"`
	AIChatSystemPrompt           string                            `json:"aiChatSystemPrompt" doc:"Chat system prompt; fixed tool rules remain server-owned"`
	AICompactionPrompt           string                            `json:"aiCompactionPrompt" required:"false" doc:"Non-streaming compaction prompt"`
	AISearchModel                string                            `json:"aiSearchModel" doc:"Model used to re-order semantic-search candidates and write an optional answer"`
	AISearchPrompt               string                            `json:"aiSearchPrompt" doc:"Editable prompt for the semantic-search rerank stage"`
	AISearchAnswerPrompt         string                            `json:"aiSearchAnswerPrompt" doc:"Editable prompt for the semantic-search answer stage"`
	AICostCapUSD                 float64                           `json:"aiCostCapUsd" doc:"Editable per-run cost cap in USD; 0 disables the cap"`
	AIRunTimeoutSeconds          int                               `json:"aiRunTimeoutSeconds" doc:"Editable per-run wall-clock timeout in seconds; 0 disables the timeout"`
	AIWebSearchProvider          string                            `json:"aiWebSearchProvider" enum:"wikipedia,tavily" doc:"Web-search provider used by the chat web_search tool"`
	Attachments                  ConfigAttachmentsBody             `json:"attachments" doc:"Attachment policy"`
	WatcherEnabled               *bool                             `json:"watcherEnabled" required:"false" doc:"Whether the corpus watcher and corpus.changed events are enabled (default true)"`
	SidecarAutoUpdate            bool                              `json:"sidecarAutoUpdate" doc:"Whether the web server automatically updates missing or outdated sidecars in the background (default true)"`
	WatcherDebounceMS            int                               `json:"watcherDebounceMs" required:"false" doc:"Quiet window in milliseconds before a corpus.changed event (default 250)"`
	AIAutoKeepOldestChanges      bool                              `json:"aiAutoKeepOldestChanges" required:"false" doc:"Keep the oldest pending change when the undo cap is reached (default true)"`
	PendingChangeLimit           int                               `json:"pendingChangeLimit" required:"false" doc:"Pending change-set count at which the auto-keep policy starts"`
	PromptDefaults               AIPromptDefaultsBody              `json:"promptDefaults" required:"false" doc:"Built-in defaults for the editable prompts"`
	PromptLimits                 AIPromptLimitsBody                `json:"promptLimits" required:"false" doc:"Enforced UTF-8 byte limits for the editable prompts"`
	ServerPrompts                []AIPromptBody                    `json:"serverPrompts" doc:"Read-only built-in and fixed AI prompts"`
	WebSearchProviders           []string                          `json:"webSearchProviders" doc:"Web-search providers supported by this build (read-only metadata)"`
	WebSearchProviderDescriptors []WebSearchProviderDescriptorBody `json:"webSearchProviderDescriptors" required:"false" doc:"Web-search provider metadata for Settings labels and key links (read-only)"`
	SupportedAIProviders         []string                          `json:"supportedAiProviders" doc:"AI providers supported by this build (read-only metadata)"`
	AIProviderDescriptors        []AIProviderDescriptorBody        `json:"aiProviderDescriptors" required:"false" doc:"Provider metadata for the Settings picker (read-only)"`
}

// TransformSchema fills the provider and plan enum values from the provider
// descriptor registry so adding a provider metadata entry updates the OpenAPI
// contract and generated client without hand-editing a provider union here.
func (ConfigBody) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	if s == nil {
		return nil
	}
	setEnum := func(property string, values []string) {
		field, ok := s.Properties[property]
		if !ok || field == nil {
			return
		}
		enum := make([]any, len(values))
		for i, value := range values {
			enum[i] = value
		}
		field.Enum = enum
	}
	setEnum("aiProvider", config.AIProviders)
	setEnum("aiOpencodePlan", config.ProviderPlans())
	return s
}

// GetConfigInput is the request for reading the project configuration.
type GetConfigInput struct{}

// GetConfigOutput is the response for reading the project configuration.
type GetConfigOutput struct {
	Body ConfigBody
	ETag string `header:"ETag"`
}

// UpdateConfigBody is the request body for writing the editable project
// configuration. The schema version and capability metadata are server-owned.
type UpdateConfigBody struct {
	AdrDir    string                  `json:"adrDir" doc:"ADR directory relative to the project root"`
	Templates []ConfigTemplateRefBody `json:"templates" doc:"Configured ADR templates"`
	Labels    []string                `json:"labels" required:"false" doc:"Project label taxonomy (max 100, 1-48 chars each); an empty list disables labels; omitted keeps the current list"`
	// The provider is validated by config.Validate so an empty value (no
	// provider chosen) is accepted; a schema enum would reject it before the
	// handler can apply the no-default-provider contract.
	AIProvider           string  `json:"aiProvider" doc:"Selected AI provider (openrouter, opencode, ollama, openai-compatible, or fake); empty until the user chooses one"`
	AIOpencodePlan       string  `json:"aiOpencodePlan" required:"false" doc:"OpenCode plan used when aiProvider is opencode (go or payg); empty means go"`
	AIBaseURL            string  `json:"aiBaseUrl" required:"false" doc:"Connection address for Ollama or an OpenAI-compatible provider"`
	AIKeyScope           string  `json:"aiKeyScope" required:"false" doc:"Keychain account scope for the selected provider (global or project); empty means global"`
	AIEnabled            bool    `json:"aiEnabled" doc:"Whether project AI features are enabled"`
	AIEmbeddingModel     string  `json:"aiEmbeddingModel" doc:"Embedding model used to embed complete ADRs and chat search queries"`
	AIChatModel          string  `json:"aiChatModel" doc:"Chat model used by the assistant for the selected provider"`
	AISummaryModel       string  `json:"aiSummaryModel" doc:"Model used to generate cached ADR summaries and labels for the selected provider"`
	AIChatSystemPrompt   string  `json:"aiChatSystemPrompt" doc:"Chat system prompt; fixed tool rules remain server-owned"`
	AISearchModel        string  `json:"aiSearchModel" doc:"Model used to re-order semantic-search candidates and write an optional answer"`
	AISearchPrompt       string  `json:"aiSearchPrompt" doc:"Editable prompt for the semantic-search rerank stage"`
	AISearchAnswerPrompt string  `json:"aiSearchAnswerPrompt" doc:"Editable prompt for the semantic-search answer stage"`
	AICostCapUSD         float64 `json:"aiCostCapUsd" doc:"Per-run cost cap in USD; 0 disables the cap, negative values are rejected"`
	AIRunTimeoutSeconds  int     `json:"aiRunTimeoutSeconds" doc:"Per-run wall-clock timeout in seconds; 0 disables the timeout, negative values are rejected"`
	// Web-search provider choice is validated server-side (config.Validate),
	// not by the huma enum tag, so omitted fields fall back to defaults.
	AIWebSearchProvider     string                `json:"aiWebSearchProvider" doc:"Web-search provider used by the chat web_search tool"`
	Attachments             ConfigAttachmentsBody `json:"attachments" required:"false" doc:"Attachment policy; omitted values fall back to defaults"`
	WatcherEnabled          *bool                 `json:"watcherEnabled" required:"false" doc:"Whether the corpus watcher and corpus.changed events are enabled"`
	SidecarAutoUpdate       *bool                 `json:"sidecarAutoUpdate" required:"false" doc:"Whether the web server automatically updates missing or outdated sidecars in the background (default true)"`
	AIAutoKeepOldestChanges *bool                 `json:"aiAutoKeepOldestChanges" required:"false" doc:"Keep the oldest pending change when the undo cap is reached (default true)"`
	// ModelValidation selects the availability check: empty/all validates every
	// selected model against the provider catalog; changed validates only roles
	// whose effective model differs from the saved configuration.
	ModelValidation string `json:"modelValidation" required:"false" doc:"Model availability validation mode: empty/all checks every role, changed checks only changed roles"`
}

// UpdateConfigInput is the request for writing the project configuration.
type UpdateConfigInput struct {
	IfMatch string `header:"If-Match" doc:"Strong quoted ETag for optimistic locking"`
	Body    UpdateConfigBody
}

// UpdateConfigOutput is the response for writing the project configuration.
type UpdateConfigOutput struct {
	Body ConfigBody
	ETag string `header:"ETag"`
}

// SetAIKeyBody carries a provider API key. The key is write-only and is never
// part of a response. Provider lets the Settings form store a key for a staged
// provider before the provider itself is saved; empty means the configured
// provider.
type SetAIKeyBody struct {
	APIKey   string `json:"apiKey" doc:"Provider API key; stored write-only in the OS keychain"`
	Provider string `json:"provider" required:"false" doc:"Provider account to store the key for; empty uses the configured ai_provider"`
	Scope    string `json:"scope" required:"false" doc:"Keychain account scope (global or project); empty uses the configured ai_key_scope"`
}

// AIKeyStatusBody reports which provider and scope the stored key belongs to
// and whether a key is configured. It never contains the key or any part of it.
type AIKeyStatusBody struct {
	Provider   string `json:"provider" doc:"Provider the key status refers to (the configured ai_provider)"`
	Scope      string `json:"scope" enum:"global,project" doc:"Keychain account scope the status refers to"`
	Configured bool   `json:"configured" doc:"Whether an API key is stored for the provider and scope"`
}

// GetAIKeyStatusInput is the request for reading the API-key status. Provider
// selects the account to inspect so Settings can show the key state for a
// staged provider before saving.
type GetAIKeyStatusInput struct {
	Provider string `query:"provider" required:"false" doc:"Provider account to inspect; empty uses the configured ai_provider"`
	Scope    string `query:"scope" required:"false" doc:"Keychain scope to inspect (global or project); empty uses the configured ai_key_scope"`
}

// GetAIKeyStatusOutput is the response for reading the API-key status.
type GetAIKeyStatusOutput struct {
	Body AIKeyStatusBody
}

// SetAIKeyInput is the request for storing an API key.
type SetAIKeyInput struct {
	Body SetAIKeyBody
}

// SetAIKeyOutput is the response for storing an API key.
type SetAIKeyOutput struct {
	Body AIKeyStatusBody
}

// DeleteAIKeyInput is the request for removing the stored API key.
type DeleteAIKeyInput struct {
	Provider string `query:"provider" required:"false" doc:"Provider account to remove the key from; empty uses the configured ai_provider"`
	Scope    string `query:"scope" required:"false" doc:"Keychain scope to remove the key from (global or project); empty uses the configured ai_key_scope"`
}

// DeleteAIKeyOutput is the response for removing the stored API key.
type DeleteAIKeyOutput struct {
	Body AIKeyStatusBody
}

// SetWebSearchKeyBody carries a web-search provider API key. The key is
// write-only and is never part of a response.
type SetWebSearchKeyBody struct {
	APIKey string `json:"apiKey" doc:"Web-search provider API key; stored write-only in the OS keychain"`
}

// WebSearchKeyStatusBody reports whether the web-search provider key is
// configured. It never contains the key or any part of it.
type WebSearchKeyStatusBody struct {
	Provider   string `json:"provider" enum:"tavily" doc:"Web-search provider the key status refers to"`
	Configured bool   `json:"configured" doc:"Whether a web-search API key is stored"`
}

// GetWebSearchKeyStatusInput is the request for reading the web-search key
// status.
type GetWebSearchKeyStatusInput struct{}

// GetWebSearchKeyStatusOutput is the response for reading the web-search key
// status.
type GetWebSearchKeyStatusOutput struct {
	Body WebSearchKeyStatusBody
}

// SetWebSearchKeyInput is the request for storing a web-search key.
type SetWebSearchKeyInput struct {
	Body SetWebSearchKeyBody
}

// SetWebSearchKeyOutput is the response for storing a web-search key.
type SetWebSearchKeyOutput struct {
	Body WebSearchKeyStatusBody
}

// DeleteWebSearchKeyInput is the request for removing the stored web-search
// key.
type DeleteWebSearchKeyInput struct{}

// DeleteWebSearchKeyOutput is the response for removing the stored web-search
// key.
type DeleteWebSearchKeyOutput struct {
	Body WebSearchKeyStatusBody
}
