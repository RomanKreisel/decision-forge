package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
	"gopkg.in/yaml.v3"
)

// AISettings is the project-local AI configuration stored in
// .decision-forge/ai-settings.yml. It is deliberately separate from config.yml:
// provider choice, models, run limits, and prompts describe one developer's
// local AI setup, not a project-wide setting that should be committed and shared.
type AISettings struct {
	Version int `yaml:"version"`

	AIProvider     string `yaml:"ai_provider,omitempty"`
	AIOpenCodePlan string `yaml:"ai_opencode_plan,omitempty"`
	AIEnabled      bool   `yaml:"ai_enabled"`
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

	raw []byte
}

// aiSettingsKeys lists every key that belongs in ai-settings.yml. It includes
// retired keys so a migration also removes historical AI settings from
// config.yml.
var aiSettingsKeys = []string{
	"ai_provider",
	"ai_opencode_plan",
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
	"ai_search_rerank_model",
	"ai_search_rerank_prompt",
}

// AISettingsPath returns the project-local AI settings file path.
func AISettingsPath(projectRoot string) string {
	return filepath.Join(ConfigDir(projectRoot), "ai-settings.yml")
}

// AISettingsIgnoreRule is the project .gitignore entry for the local file.
const AISettingsIgnoreRule = ".decision-forge/ai-settings.yml"

const aiSettingsHeader = `# DecisionForge AI settings. This file is local to this project and is
# gitignored. It can be edited here or in the web UI (Settings -> AI).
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

// loadAISettings reads the local AI settings file, or builds a fresh document
// seeded from the legacy AI values still in config.yml. The caller writes the
// fresh document after the combined configuration validates, so an invalid
// legacy value cannot create an invalid local file.
func loadAISettings(projectRoot string, legacy AISettings, legacyRaw map[string]any) ([]byte, bool, error) {
	if err := ValidateStateRoot(projectRoot); err != nil {
		return nil, false, err
	}
	path := AISettingsPath(projectRoot)
	data, err := fsutil.ReadFileWithinRoot(projectRoot, path)
	if err == nil {
		return data, false, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, false, fmt.Errorf("read ai-settings: %w", err)
	}

	settings := legacy
	settings.raw = nil
	settings.Version = 1
	settings.applyLimitDefaults(legacyRaw)
	settings.ApplyDefaults()
	fresh, err := settings.marshal()
	if err != nil {
		return nil, false, err
	}
	return fresh, true, nil
}

// EnsureAISettings creates the local AI settings file when it is missing. It is
// called by config loads so a CLI-only project also gets the file.
func EnsureAISettings(projectRoot string) error {
	if err := ValidateStateRoot(projectRoot); err != nil {
		return err
	}
	legacy, raw, err := legacyAISettings(projectRoot)
	if err != nil {
		return err
	}
	data, created, err := loadAISettings(projectRoot, legacy, raw)
	if err != nil || !created {
		return err
	}
	var settings AISettings
	if err := yaml.Unmarshal(data, &settings); err != nil {
		return fmt.Errorf("parse ai-settings: %w", err)
	}
	return SaveAISettings(&settings, projectRoot)
}

// SaveAISettings writes settings to ai-settings.yml.
func SaveAISettings(settings *AISettings, projectRoot string) error {
	if err := ValidateStateRoot(projectRoot); err != nil {
		return err
	}
	settings.ApplyDefaults()
	data, err := settings.marshal()
	if err != nil {
		return err
	}
	if err := fsutil.MkdirAllWithinRoot(projectRoot, ConfigDir(projectRoot), 0o755); err != nil {
		return fmt.Errorf("create ai-settings directory: %w", err)
	}
	if err := fsutil.WriteFileAtomicWithinRoot(projectRoot, AISettingsPath(projectRoot), data, 0o644); err != nil {
		return fmt.Errorf("write ai-settings: %w", err)
	}
	settings.raw = data
	return EnsureAISettingsIgnoreRule(projectRoot)
}

// legacyAISettings reads the AI portion still present in config.yml. It is used
// only to seed a missing ai-settings.yml.
func legacyAISettings(projectRoot string) (AISettings, map[string]any, error) {
	data, err := fsutil.ReadFileWithinRoot(projectRoot, ConfigPath(projectRoot))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return AISettings{}, map[string]any{}, nil
		}
		return AISettings{}, nil, fmt.Errorf("read config: %w", err)
	}
	return parseLegacyAISettings(data)
}

func parseLegacyAISettings(data []byte) (AISettings, map[string]any, error) {
	var raw map[string]any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return AISettings{}, nil, fmt.Errorf("parse config: %w", err)
	}
	var legacy AISettings
	if err := yaml.Unmarshal(data, &legacy); err != nil {
		return AISettings{}, nil, fmt.Errorf("parse config: %w", err)
	}
	return legacy, raw, nil
}

// stripAISettingsFromConfig removes AI keys from the config.yml bytes (and the
// file on disk) after they have been moved to ai-settings.yml.
func stripAISettingsFromConfig(projectRoot string, data []byte) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return data, fmt.Errorf("parse config: %w", err)
	}
	mapping, err := documentMapping(&doc)
	if err != nil {
		return data, err
	}
	changed := false
	for _, key := range aiSettingsKeys {
		if removeMappingKeyIfPresent(mapping, key) {
			changed = true
		}
	}
	if !changed {
		return data, nil
	}
	if _, _, err := ensureProjectIDMapping(mapping); err != nil {
		return data, err
	}
	out, err := yaml.Marshal(&doc)
	if err != nil {
		return data, fmt.Errorf("marshal config: %w", err)
	}
	if err := fsutil.WriteFileAtomicWithinRoot(projectRoot, ConfigPath(projectRoot), out, 0o644); err != nil {
		return data, fmt.Errorf("write config: %w", err)
	}
	return out, nil
}

func removeMappingKeyIfPresent(mapping *yaml.Node, key string) bool {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			mapping.Content = append(mapping.Content[:i], mapping.Content[i+2:]...)
			return true
		}
	}
	return false
}

// EnsureAISettingsIgnoreRule appends the local AI settings file to the project
// root .gitignore, idempotently.
func EnsureAISettingsIgnoreRule(projectRoot string) error {
	if strings.TrimSpace(projectRoot) == "" {
		return errors.New("project root is empty")
	}
	if err := ValidateStateRoot(projectRoot); err != nil {
		return err
	}
	path := filepath.Join(projectRoot, ".gitignore")
	data, err := fsutil.ReadFileWithinRoot(projectRoot, path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read project .gitignore: %w", err)
	}
	content := string(data)
	for _, line := range strings.Split(content, "\n") {
		if strings.TrimSpace(line) == AISettingsIgnoreRule {
			return nil
		}
	}
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	content += AISettingsIgnoreRule + "\n"
	if err := fsutil.WriteFileAtomicWithinRoot(projectRoot, path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write project .gitignore: %w", err)
	}
	return nil
}

// cleanDefaultAIPrompts removes prompt keys from ai-settings.yml that store
// exactly the built-in default. Storing the default text would pin it forever.
func cleanDefaultAIPrompts(projectRoot string) error {
	data, err := fsutil.ReadFileWithinRoot(projectRoot, AISettingsPath(projectRoot))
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
	return SaveAISettings(&settings, projectRoot)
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
