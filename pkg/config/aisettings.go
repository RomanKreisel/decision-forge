package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// AISettings is the personal runtime configuration for one project, stored in
// <OS user config dir>/<project_id>/ai-settings.yml. Provider choice, models,
// run limits, prompts, watcher behavior, and automatic update policies belong
// to one developer's setup, not to shared project configuration in config.yml
// and never inside the repository.
type AISettings struct {
	Version int `yaml:"version"`

	AIProvider     string `yaml:"ai_provider,omitempty"`
	AIOpenCodePlan string `yaml:"ai_opencode_plan,omitempty"`
	// AIBaseURL is the connection address for Ollama and OpenAI-compatible
	// providers. Empty falls back to the provider default or OLLAMA_HOST.
	AIBaseURL string `yaml:"ai_base_url,omitempty"`
	AIEnabled bool   `yaml:"ai_enabled"`
	// AIKeyScope selects the global or project-scoped keychain account.
	AIKeyScope string `yaml:"ai_key_scope,omitempty"`

	AIEmbeddingModel     string `yaml:"ai_embedding_model,omitempty"`
	AIChatModel          string `yaml:"ai_chat_model,omitempty"`
	AISummaryModel       string `yaml:"ai_summary_model,omitempty"`
	AIChatSystemPrompt   string `yaml:"ai_chat_system_prompt,omitempty"`
	AICompactionPrompt   string `yaml:"ai_compaction_prompt,omitempty"`
	AISearchModel        string `yaml:"ai_search_model,omitempty"`
	AISearchPrompt       string `yaml:"ai_search_prompt,omitempty"`
	AISearchAnswerPrompt string `yaml:"ai_search_answer_prompt,omitempty"`

	AICostCapUSD        float64 `yaml:"ai_cost_cap_usd,omitempty"`
	AIWebSearchProvider string  `yaml:"ai_web_search_provider,omitempty"`
	AIRunTimeoutSeconds int     `yaml:"ai_run_timeout_seconds,omitempty"`

	AIAutoKeepOldestChanges *bool `yaml:"ai_auto_keep_oldest_changes,omitempty"`
	// SidecarAutoUpdate toggles automatic sidecar updates while dfcli web is
	// running. Nil means the default (enabled).
	SidecarAutoUpdate *bool `yaml:"sidecar_auto_update,omitempty"`
	// WatcherEnabled toggles the corpus watcher and the corpus.changed event.
	// Nil means the default (enabled).
	WatcherEnabled *bool `yaml:"watcher_enabled,omitempty"`
	// WatcherDebounceMS is the quiet window before a corpus.changed event.
	WatcherDebounceMS int `yaml:"watcher_debounce_ms,omitempty"`

	raw []byte
}

// aiSettingsKeys lists every personal-setting key that belongs in the user
// settings file. It also includes retired AI keys so saving config.yml strips
// historical copies from the shared file.
var aiSettingsKeys = []string{
	"ai_provider",
	"ai_opencode_plan",
	"ai_base_url",
	"ai_enabled",
	"ai_key_scope",
	"ai_embedding_model",
	"ai_chat_model",
	"ai_summary_model",
	"ai_chat_system_prompt",
	"ai_compaction_prompt",
	"ai_search_model",
	"ai_search_prompt",
	"ai_search_answer_prompt",
	"ai_cost_cap_usd",
	"ai_web_search_provider",
	"ai_run_timeout_seconds",
	"ai_auto_keep_oldest_changes",
	"sidecar_auto_update",
	"watcher_enabled",
	"watcher_debounce_ms",
	"ai_search_rerank_model",
	"ai_search_rerank_prompt",
}

const aiSettingsHeader = `# DecisionForge personal settings for this project. This file lives in your
# OS user config directory, never inside the repository. It can be edited here
# or in the web UI (Settings -> User).
`

// ApplyDefaults fills optional unset AI values with their defaults. The run
// limits are deliberately not defaulted here: 0 disables them and must survive
// a round trip. Parse applies those defaults only when the keys are absent.
func (a *AISettings) ApplyDefaults() {
	if a.Version == 0 {
		a.Version = 1
	}
	if strings.TrimSpace(a.AIOpenCodePlan) == "" {
		a.AIOpenCodePlan = OpenCodePlanGo
	}
	if strings.TrimSpace(a.AIKeyScope) == "" {
		a.AIKeyScope = AIKeyScopeGlobal
	}
	if strings.TrimSpace(a.AIChatSystemPrompt) == "" {
		a.AIChatSystemPrompt = DefaultAIChatSystemPrompt
	}
	a.AIChatSystemPrompt = migrateChatSystemPrompt(a.AIChatSystemPrompt)
	if strings.TrimSpace(a.AICompactionPrompt) == "" {
		a.AICompactionPrompt = DefaultAICompactionPrompt
	}
	if strings.TrimSpace(a.AISearchPrompt) == "" {
		a.AISearchPrompt = DefaultAISearchPrompt
	}
	if strings.TrimSpace(a.AISearchAnswerPrompt) == "" {
		a.AISearchAnswerPrompt = DefaultAISearchAnswerPrompt
	}
	if strings.TrimSpace(a.AIWebSearchProvider) == "" {
		a.AIWebSearchProvider = DefaultAIWebSearchProvider
	}
}

// applyLimitDefaults fills the run limits only when their keys are absent (or
// null). An explicit 0 is a valid value: it disables the limit.
func (a *AISettings) applyLimitDefaults(raw map[string]any) {
	if value, ok := raw["ai_cost_cap_usd"]; !ok || value == nil {
		a.AICostCapUSD = DefaultAICostCapUSD
	}
	if value, ok := raw["ai_run_timeout_seconds"]; !ok || value == nil {
		a.AIRunTimeoutSeconds = DefaultAIRunTimeoutSeconds
	}
}

// marshal serializes the settings, preserving unknown keys and comments from
// the previously loaded file.
func (a *AISettings) marshal() ([]byte, error) {
	if len(a.raw) == 0 {
		mapping := &yaml.Node{Kind: yaml.MappingNode}
		if err := a.applyToMapping(mapping); err != nil {
			return nil, err
		}
		doc := &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{mapping}}
		data, err := yaml.Marshal(doc)
		if err != nil {
			return nil, fmt.Errorf("marshal ai-settings: %w", err)
		}
		return append([]byte(aiSettingsHeader), data...), nil
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(a.raw, &doc); err != nil {
		return nil, fmt.Errorf("parse ai-settings: %w", err)
	}
	mapping, err := documentMapping(&doc)
	if err != nil {
		return nil, err
	}
	if err := a.applyToMapping(mapping); err != nil {
		return nil, err
	}
	data, err := yaml.Marshal(&doc)
	if err != nil {
		return nil, fmt.Errorf("marshal ai-settings: %w", err)
	}
	return data, nil
}

func (a *AISettings) applyToMapping(mapping *yaml.Node) error {
	values := []struct {
		key   string
		value any
	}{
		{key: "version", value: 1},
		{key: "ai_provider", value: a.AIProvider},
		{key: "ai_opencode_plan", value: a.AIOpenCodePlan},
		{key: "ai_base_url", value: a.AIBaseURL},
		{key: "ai_enabled", value: a.AIEnabled},
		{key: "ai_key_scope", value: a.AIKeyScope},
		{key: "ai_embedding_model", value: a.AIEmbeddingModel},
		{key: "ai_chat_model", value: a.AIChatModel},
		{key: "ai_summary_model", value: a.AISummaryModel},
		{key: "ai_search_model", value: a.AISearchModel},
		{key: "ai_cost_cap_usd", value: a.AICostCapUSD},
		{key: "ai_web_search_provider", value: a.AIWebSearchProvider},
		{key: "ai_run_timeout_seconds", value: a.AIRunTimeoutSeconds},
		{key: "ai_auto_keep_oldest_changes", value: a.AutoKeepOldestChanges()},
		{key: "sidecar_auto_update", value: a.SidecarAutoUpdateOn()},
		{key: "watcher_enabled", value: a.WatcherOn()},
		{key: "watcher_debounce_ms", value: int(a.WatcherDebounce() / time.Millisecond)},
	}
	for _, entry := range values {
		if err := setMappingValue(mapping, entry.key, entry.value); err != nil {
			return err
		}
	}
	prompts := []struct {
		key   string
		value string
		def   string
	}{
		{"ai_chat_system_prompt", a.AIChatSystemPrompt, DefaultAIChatSystemPrompt},
		{"ai_compaction_prompt", a.AICompactionPrompt, DefaultAICompactionPrompt},
		{"ai_search_prompt", a.AISearchPrompt, DefaultAISearchPrompt},
		{"ai_search_answer_prompt", a.AISearchAnswerPrompt, DefaultAISearchAnswerPrompt},
	}
	for _, prompt := range prompts {
		if strings.TrimSpace(prompt.value) == "" || prompt.value == prompt.def {
			removeMappingKey(mapping, prompt.key)
			continue
		}
		if err := setMappingValue(mapping, prompt.key, prompt.value); err != nil {
			return err
		}
	}
	// Retired keys are cleaned up whenever the file is written.
	removeMappingKey(mapping, "ai_search_rerank_model")
	removeMappingKey(mapping, "ai_search_rerank_prompt")
	return nil
}

// AutoKeepOldestChanges reports whether a full undo store keeps its oldest
// pending change instead of refusing a new write (default true).
func (a *AISettings) AutoKeepOldestChanges() bool {
	return a.AIAutoKeepOldestChanges == nil || *a.AIAutoKeepOldestChanges
}

// SidecarAutoUpdateOn reports whether the web server automatically updates
// missing or outdated sidecars in the background (default true).
func (a *AISettings) SidecarAutoUpdateOn() bool {
	return a.SidecarAutoUpdate == nil || *a.SidecarAutoUpdate
}

// WatcherOn reports whether the corpus watcher is enabled (default true).
func (a *AISettings) WatcherOn() bool {
	return a.WatcherEnabled == nil || *a.WatcherEnabled
}

// WatcherDebounce returns the configured debounce window (default 250 ms).
func (a *AISettings) WatcherDebounce() time.Duration {
	if a.WatcherDebounceMS > 0 {
		return time.Duration(a.WatcherDebounceMS) * time.Millisecond
	}
	return 250 * time.Millisecond
}

func freshAISettings() *AISettings {
	settings := &AISettings{
		Version:             1,
		AICostCapUSD:        DefaultAICostCapUSD,
		AIRunTimeoutSeconds: DefaultAIRunTimeoutSeconds,
	}
	settings.ApplyDefaults()
	return settings
}

// loadAISettings reads the personal settings file keyed by projectID, or builds
// a fresh document from in-code defaults when it does not exist yet. Legacy
// repo-local files and AI keys in config.yml are deliberately not read.
func loadAISettings(projectID string) ([]byte, bool, error) {
	data, err := readPersonalFile(projectID, "ai-settings.yml")
	if err == nil {
		return data, false, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, false, fmt.Errorf("read ai-settings: %w", err)
	}
	fresh, err := freshAISettings().marshal()
	if err != nil {
		return nil, false, err
	}
	return fresh, true, nil
}

// EnsureAISettings creates the personal AI settings file when it is missing.
// It is called by config loads so a CLI-only project also gets the file.
func EnsureAISettings(projectRoot string) error {
	id, err := ProjectID(projectRoot)
	if err != nil {
		return err
	}
	if id == "" {
		return ErrMissingProjectID
	}
	data, created, err := loadAISettings(id)
	if err != nil || !created {
		return err
	}
	var settings AISettings
	if err := yaml.Unmarshal(data, &settings); err != nil {
		return fmt.Errorf("parse ai-settings: %w", err)
	}
	settings.raw = data
	return saveAISettingsForProject(&settings, id)
}

// SaveAISettings writes settings to the project's personal settings file in the
// OS user config directory.
func SaveAISettings(settings *AISettings, projectRoot string) error {
	id, err := ProjectID(projectRoot)
	if err != nil {
		return err
	}
	if id == "" {
		return ErrMissingProjectID
	}
	return saveAISettingsForProject(settings, id)
}

func saveAISettingsForProject(settings *AISettings, projectID string) error {
	if err := ValidateProjectID(projectID); err != nil {
		return err
	}
	settings.ApplyDefaults()
	data, err := settings.marshal()
	if err != nil {
		return err
	}
	if err := writePersonalFile(projectID, "ai-settings.yml", data); err != nil {
		return fmt.Errorf("write ai-settings: %w", err)
	}
	settings.raw = data
	return nil
}

// ValidateProjectID rejects an empty or path-unsafe project ID.
func ValidateProjectID(projectID string) error {
	if _, err := UserConfigDir(projectID); err != nil {
		return err
	}
	return nil
}

// cleanDefaultAIPrompts removes prompt keys from the personal settings file
// that store exactly the built-in default. Storing the default text would pin
// it forever.
func cleanDefaultAIPrompts(projectRoot string) error {
	id, err := ProjectID(projectRoot)
	if err != nil {
		return err
	}
	if id == "" {
		return ErrMissingProjectID
	}
	data, err := readPersonalFile(id, "ai-settings.yml")
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read ai-settings: %w", err)
	}
	if !hasStoredDefaultAIPrompt(data) {
		return nil
	}
	var settings AISettings
	if err := yaml.Unmarshal(data, &settings); err != nil {
		return fmt.Errorf("parse ai-settings: %w", err)
	}
	// Preserve the original YAML node tree (comments, unknown keys, key order)
	// when removing default prompt keys; without raw the save would rewrite
	// from the typed struct and drop hand-written content.
	settings.raw = data
	settings.ApplyDefaults()
	return saveAISettingsForProject(&settings, id)
}

func hasStoredDefaultAIPrompt(data []byte) bool {
	var raw map[string]any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return false
	}
	for key, def := range map[string]string{
		"ai_chat_system_prompt":   DefaultAIChatSystemPrompt,
		"ai_compaction_prompt":    DefaultAICompactionPrompt,
		"ai_search_prompt":        DefaultAISearchPrompt,
		"ai_search_answer_prompt": DefaultAISearchAnswerPrompt,
	} {
		if value, ok := raw[key].(string); ok && value == def {
			return true
		}
	}
	return false
}
