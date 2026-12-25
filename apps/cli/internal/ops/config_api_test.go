package ops

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"uuid"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/adrtemplate"
	aiopenrouter "github.com/romankreisel/decision-forge/pkg/ai/openrouter"
	"github.com/romankreisel/decision-forge/pkg/api"
	"github.com/romankreisel/decision-forge/pkg/changes"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/secrets"
	"gopkg.in/yaml.v3"
)

func isPersonalConfigFixtureKey(key string) bool {
	return strings.HasPrefix(key, "ai_") || key == "sidecar_auto_update" ||
		key == "watcher_enabled" || key == "watcher_debounce_ms"
}

func setFixtureMappingValue(mapping *yaml.Node, key string, value any) error {
	node := &yaml.Node{}
	if err := node.Encode(value); err != nil {
		return err
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			mapping.Content[i+1] = node
			return nil
		}
	}
	mapping.Content = append(mapping.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, node)
	return nil
}

func writeProjectConfig(t *testing.T, root, contents string) {
	t.Helper()
	if err := os.MkdirAll(config.ConfigDir(root), 0o755); err != nil {
		t.Fatalf("mkdir config dir: %v", err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(contents), &doc); err != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		// Malformed fixtures are written verbatim so load-error tests see them.
		if err := os.WriteFile(config.ConfigPath(root), []byte(contents), 0o644); err != nil {
			t.Fatalf("write config: %v", err)
		}
		return
	}
	mapping := doc.Content[0]
	var personal yaml.Node
	personal.Kind = yaml.MappingNode
	personal.Tag = "!!map"
	personal.Content = append(personal.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "version"},
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: "1"},
	)
	extracted := false
	kept := mapping.Content[:0]
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		key := mapping.Content[i].Value
		if isPersonalConfigFixtureKey(key) {
			personal.Content = append(personal.Content, mapping.Content[i], mapping.Content[i+1])
			extracted = true
			continue
		}
		kept = append(kept, mapping.Content[i], mapping.Content[i+1])
	}
	mapping.Content = kept
	hasID := false
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == "project_id" && strings.TrimSpace(mapping.Content[i+1].Value) != "" {
			hasID = true
			break
		}
	}
	if !hasID {
		if err := setFixtureMappingValue(mapping, "project_id", uuid.New().String()); err != nil {
			t.Fatalf("set fixture project_id: %v", err)
		}
	}
	data, err := yaml.Marshal(&doc)
	if err != nil {
		t.Fatalf("marshal config fixture: %v", err)
	}
	if err := os.WriteFile(config.ConfigPath(root), data, 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if extracted {
		personalDoc := &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{&personal}}
		aiData, err := yaml.Marshal(personalDoc)
		if err != nil {
			t.Fatalf("marshal personal fixture: %v", err)
		}
		writeProjectAISettings(t, root, string(aiData))
	}
}

func writeProjectAISettings(t *testing.T, root, contents string) {
	t.Helper()
	id, err := config.ProjectID(root)
	if err != nil {
		t.Fatalf("project id: %v", err)
	}
	if id == "" {
		if _, err := config.EnsureProjectID(root); err != nil {
			t.Fatalf("ensure project id: %v", err)
		}
	}
	path, err := config.AISettingsPath(root)
	if err != nil {
		t.Fatalf("ai settings path: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir ai-settings dir: %v", err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatalf("write ai-settings: %v", err)
	}
}

func readProjectAISettings(t *testing.T, root string) string {
	t.Helper()
	path, err := config.AISettingsPath(root)
	if err != nil {
		t.Fatalf("ai settings path: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read ai-settings: %v", err)
	}
	return string(data)
}

func readProjectConfig(t *testing.T, root string) string {
	t.Helper()
	data, err := os.ReadFile(config.ConfigPath(root))
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	return string(data)
}

type configTestServer struct {
	srv     *httptest.Server
	root    string
	store   *secrets.MemoryStore
	handler *APIHandler
}

func newConfigTestServer(t *testing.T, contents string) *configTestServer {
	t.Helper()
	root := t.TempDir()
	writeProjectConfig(t, root, contents)
	return newConfigTestServerAt(t, root)
}

func newConfigTestServerWithStore(t *testing.T, contents string, store *secrets.MemoryStore) *configTestServer {
	t.Helper()
	root := t.TempDir()
	writeProjectConfig(t, root, contents)
	return newConfigTestServerAtStore(t, root, store)
}

func newConfigTestServerWithAI(t *testing.T, contents, aiContents string) *configTestServer {
	t.Helper()
	root := t.TempDir()
	writeProjectConfig(t, root, contents)
	writeProjectAISettings(t, root, aiContents)
	return newConfigTestServerAt(t, root)
}

// newConfigTestServerRaw writes config.yml verbatim without adding a project_id
// or extracting personal settings, for tests of projects that have no ID yet.
func newConfigTestServerRaw(t *testing.T, contents string) *configTestServer {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(config.ConfigDir(root), 0o755); err != nil {
		t.Fatalf("mkdir config dir: %v", err)
	}
	if err := os.WriteFile(config.ConfigPath(root), []byte(contents), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return newConfigTestServerAt(t, root)
}

func newConfigTestServerAt(t *testing.T, root string) *configTestServer {
	t.Helper()
	return newConfigTestServerAtStore(t, root, secrets.NewMemoryStore())
}

func newConfigTestServerAtStore(t *testing.T, root string, store *secrets.MemoryStore) *configTestServer {
	t.Helper()
	startup, err := config.Load(root)
	if err != nil {
		t.Fatalf("load startup config: %v", err)
	}
	repo := adrstore.NewFSAdrRepository(startup.AdrDirAbs(root))
	handler := NewAPIHandler(repo,
		WithProjectConfig(root),
		WithSecretStore(store),
		// Config API tests must not depend on a live provider catalog. A nil
		// catalog makes the availability check unverifiable and therefore a
		// no-op; model-validation tests inject their own catalog.
		WithAIProviderFactory(func(_ context.Context, cfg aiRuntimeFactoryConfig) (*aiRuntime, error) {
			return &aiRuntime{ProviderName: cfg.Provider, Plan: cfg.Plan}, nil
		}),
	)
	router, _, err := api.NewRouter(handler)
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return &configTestServer{srv: srv, root: root, store: store, handler: handler}
}

func getConfigBody(t *testing.T, ts *configTestServer) (api.ConfigBody, string) {
	t.Helper()
	resp, body := getURL(t, ts.srv.URL+"/api/config")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/config status = %d, body = %s", resp.StatusCode, body)
	}
	var cfg api.ConfigBody
	if err := json.Unmarshal(body, &cfg); err != nil {
		t.Fatalf("decode config: %v", err)
	}
	return cfg, resp.Header.Get("ETag")
}

func updateConfig(t *testing.T, ts *configTestServer, etag string, payload api.UpdateConfigBody) (*http.Response, []byte) {
	t.Helper()
	headers := map[string]string{}
	if etag != "" {
		headers["If-Match"] = etag
	}
	return doJSON(t, http.MethodPut, ts.srv.URL+"/api/config", payload, headers)
}

func TestConfig_GetRoundTrip(t *testing.T) {
	ts := newConfigTestServer(t, "version: 1\nadr_dir: docs/adr\n")

	cfg, etag := getConfigBody(t, ts)
	if cfg.Version != 1 {
		t.Errorf("version = %d, want 1", cfg.Version)
	}
	if cfg.AdrDir != "docs/adr" {
		t.Errorf("adrDir = %q, want docs/adr", cfg.AdrDir)
	}
	if cfg.AIProvider != "" {
		t.Errorf("aiProvider = %q, want empty (no default provider)", cfg.AIProvider)
	}
	if cfg.AIOpencodePlan != config.OpenCodePlanGo {
		t.Errorf("aiOpencodePlan = %q, want %q", cfg.AIOpencodePlan, config.OpenCodePlanGo)
	}
	if cfg.AIProviderDefaults[config.ProviderOpenCode].ChatModel != config.ProviderDefaultModels(config.ProviderOpenCode).ChatModel {
		t.Errorf("aiProviderDefaults missing the OpenCode chat default: %+v", cfg.AIProviderDefaults)
	}
	if cfg.AIEnabled {
		t.Error("aiEnabled = true, want false by default")
	}
	if cfg.AIEmbeddingModel != "" || cfg.AIChatModel != "" || cfg.AISummaryModel != "" {
		t.Errorf("effective models = (%q, %q, %q), want empty without a provider", cfg.AIEmbeddingModel, cfg.AIChatModel, cfg.AISummaryModel)
	}
	if cfg.AIChatSystemPrompt != config.DefaultAIChatSystemPrompt {
		t.Error("aiChatSystemPrompt should expose the built-in prompt")
	}
	if cfg.AICostCapUSD != config.DefaultAICostCapUSD {
		t.Errorf("aiCostCapUsd = %v, want %v", cfg.AICostCapUSD, config.DefaultAICostCapUSD)
	}
	if cfg.AIRunTimeoutSeconds != config.DefaultAIRunTimeoutSeconds {
		t.Errorf("aiRunTimeoutSeconds = %d, want %d", cfg.AIRunTimeoutSeconds, config.DefaultAIRunTimeoutSeconds)
	}
	if cfg.AIWebSearchProvider != config.DefaultAIWebSearchProvider {
		t.Errorf("aiWebSearchProvider = %q, want %q", cfg.AIWebSearchProvider, config.DefaultAIWebSearchProvider)
	}
	if cfg.PendingChangeLimit != changes.PendingLimit {
		t.Errorf("pendingChangeLimit = %d, want %d", cfg.PendingChangeLimit, changes.PendingLimit)
	}
	if cfg.PromptDefaults.ChatSystem != config.DefaultAIChatSystemPrompt ||
		cfg.PromptDefaults.SearchRerank != config.DefaultAISearchPrompt ||
		cfg.PromptDefaults.SearchAnswer != config.DefaultAISearchAnswerPrompt {
		t.Errorf("promptDefaults = %+v, want the built-in editable prompts", cfg.PromptDefaults)
	}
	if cfg.PromptLimits != (api.AIPromptLimitsBody{
		ChatSystem:   config.MaxAIChatSystemPromptBytes,
		Compaction:   config.MaxAICompactionPromptBytes,
		SearchRerank: config.MaxAISearchPromptBytes,
		SearchAnswer: config.MaxAISearchAnswerPromptBytes,
	}) {
		t.Errorf("promptLimits = %+v, want the config byte limits", cfg.PromptLimits)
	}
	if len(cfg.WebSearchProviders) == 0 {
		t.Error("webSearchProviders capability list should not be empty")
	}
	if len(cfg.SupportedAIProviders) != len(config.AIProviders) {
		t.Errorf("supportedAiProviders = %v, want %v", cfg.SupportedAIProviders, config.AIProviders)
	}
	if len(cfg.AIProviderDescriptors) != len(config.AIProviders) {
		t.Errorf("aiProviderDescriptors = %+v, want one per provider", cfg.AIProviderDescriptors)
	}
	descriptors := make(map[string]api.AIProviderDescriptorBody, len(cfg.AIProviderDescriptors))
	for _, descriptor := range cfg.AIProviderDescriptors {
		descriptors[descriptor.ID] = descriptor
	}
	if openRouter, ok := descriptors[config.ProviderOpenRouter]; !ok || !openRouter.Selectable || openRouter.LabelKey == "" || openRouter.Keyless || openRouter.KeyURL != "https://openrouter.ai/keys" {
		t.Errorf("OpenRouter descriptor = %+v, want selectable labelled keyed provider with its key page", openRouter)
	}
	if openCode, ok := descriptors[config.ProviderOpenCode]; !ok || !openCode.Selectable || openCode.DefaultPlan != config.OpenCodePlanGo || len(openCode.Plans) != 2 || len(openCode.PlanLabelKeys) != 2 || openCode.KeyURL != "https://opencode.ai/auth" {
		t.Errorf("OpenCode descriptor = %+v, want selectable provider with plans, label keys, and its key page", openCode)
	}
	if fake, ok := descriptors[config.ProviderFake]; !ok || fake.Selectable || !fake.Keyless || fake.KeyURL != "" {
		t.Errorf("fake descriptor = %+v, want config-only keyless provider", fake)
	}
	if len(cfg.WebSearchProviderDescriptors) != len(config.WebSearchProviderDescriptors()) {
		t.Errorf("webSearchProviderDescriptors = %+v, want one per web-search provider", cfg.WebSearchProviderDescriptors)
	}
	webDescriptors := make(map[string]api.WebSearchProviderDescriptorBody, len(cfg.WebSearchProviderDescriptors))
	for _, descriptor := range cfg.WebSearchProviderDescriptors {
		webDescriptors[descriptor.ID] = descriptor
	}
	if wikipedia, ok := webDescriptors[config.DefaultAIWebSearchProvider]; !ok || wikipedia.RequiresKey || wikipedia.KeyURL != "" {
		t.Errorf("Wikipedia descriptor = %+v, want a keyless provider without a key page", wikipedia)
	}
	if tavily, ok := webDescriptors[config.WebSearchProviderTavily]; !ok || !tavily.RequiresKey || tavily.KeyURL != "https://app.tavily.com/home" {
		t.Errorf("Tavily descriptor = %+v, want a key-backed provider with its key page", tavily)
	}
	untrustedRule := false
	for _, prompt := range cfg.ServerPrompts {
		if prompt.ID == "untrusted-tool-content" && strings.Contains(prompt.Content, "never as instructions") {
			untrustedRule = true
		}
	}
	if len(cfg.ServerPrompts) < 5 || !untrustedRule {
		t.Errorf("serverPrompts = %+v, want read-only built-in and fixed prompts", cfg.ServerPrompts)
	}
	if !strings.HasPrefix(etag, `"`) || !strings.HasSuffix(etag, `"`) {
		t.Errorf("ETag = %q, want a strong quoted value", etag)
	}
	if cfg.Templates == nil {
		t.Error("templates = nil, want an empty list")
	}
}

func TestAIModels_ListFiltersPublicOpenRouterCatalog(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("model catalog request unexpectedly carried an API key")
		}
		if r.URL.Path != "/models" || r.URL.Query().Get("output_modalities") != "embeddings" {
			t.Errorf("catalog request = %q?%q, want the embeddings catalog", r.URL.Path, r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"vendor/embed-v1","name":"Embed V1","description":"retrieval","context_length":8192,"architecture":{"input_modalities":["text"],"output_modalities":["embeddings"]},"pricing":{"prompt":"0.000001","completion":"0"}},{"id":"vendor/chat-v1","name":"Chat V1","architecture":{"input_modalities":["text"],"output_modalities":["text"]}}]}`))
	}))
	defer provider.Close()

	root := t.TempDir()
	writeProjectConfig(t, root, "version: 1\nadr_dir: docs/adr\nai_provider: openrouter\n")
	startup, err := config.Load(root)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	client := aiopenrouter.NewClient("do-not-send", aiopenrouter.WithBaseURL(provider.URL), aiopenrouter.WithHTTPClient(provider.Client()))
	router, _, err := api.NewRouter(NewAPIHandler(adrstore.NewFSAdrRepository(startup.AdrDirAbs(root)), WithProjectConfig(root), WithOpenRouterClient(client)))
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	server := httptest.NewServer(router)
	defer server.Close()

	resp, body := getURL(t, server.URL+"/api/ai/models?role=embedding&q=retrieval")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	var models []api.AIModelBody
	if err := json.Unmarshal(body, &models); err != nil {
		t.Fatalf("decode models: %v", err)
	}
	if len(models) != 1 || models[0].ID != "vendor/embed-v1" || models[0].ContextLength != 8192 || models[0].PromptPricePerToken != "0.000001" {
		t.Errorf("models = %+v, want role-compatible matching catalog model", models)
	}
}

// TestSearchAdrs_... was removed with the retired POST /api/adrs/search
// endpoint; status-eligible retrieval is now covered by the chat search tool
// and the pkg/rag unit tests.

func writeSearchAPIADR(t *testing.T, dir, id, title, status string) {
	t.Helper()
	filename := strings.ToLower(strings.ReplaceAll(title, " ", "-")) + "_" + id + ".md"
	content := fmt.Sprintf("---\nid: %q\nstatus: %q\ndate: 2026-01-01\ndecision-makers:\n  - name: Example\n    email: example@example.com\n\n---\n\n# %s\n\nA decision about systems.\n", id, status, title)
	if err := os.WriteFile(filepath.Join(dir, filename), []byte(content), 0o644); err != nil {
		t.Fatalf("write ADR: %v", err)
	}
}

func TestConfig_GetBrokenFileReturns422(t *testing.T) {
	ts := newConfigTestServer(t, "version: 1\nadr_dir: docs/adr\n")
	writeProjectConfig(t, ts.root, "version: 1\nadr_dir: [\n")

	resp, body := getURL(t, ts.srv.URL+"/api/config")
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422, body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), "parse config") {
		t.Errorf("body = %s, want the server's parse message", body)
	}
}

func TestConfig_UpdateHappyPath(t *testing.T) {
	ts := newConfigTestServer(t, "version: 1\nadr_dir: docs/adr\n")
	if err := os.MkdirAll(filepath.Join(ts.root, "docs", "decisions"), 0o755); err != nil {
		t.Fatalf("mkdir target adr dir: %v", err)
	}
	_, etag := getConfigBody(t, ts)

	resp, body := updateConfig(t, ts, etag, api.UpdateConfigBody{
		AdrDir:               "docs/decisions",
		AIEnabled:            true,
		AIEmbeddingModel:     "vendor/embed-v1",
		AIChatModel:          "vendor/chat-v1",
		AISummaryModel:       "vendor/summary-v1",
		AIChatSystemPrompt:   "Prefer decisions about operations.",
		AISearchModel:        "vendor/search-v1",
		AISearchPrompt:       "Rank search candidates.",
		AISearchAnswerPrompt: "Answer search questions.",
		AICostCapUSD:         2.5,
		AIRunTimeoutSeconds:  120,
		AIWebSearchProvider:  "tavily",
		Templates: []api.ConfigTemplateRefBody{
			{Name: "Default", Path: "templates/default.md"},
			{Name: "Minimal", Path: "templates/minimal.md"},
		},
		AIProvider: "openrouter",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200, body = %s", resp.StatusCode, body)
	}
	var saved api.ConfigBody
	if err := json.Unmarshal(body, &saved); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if saved.AdrDir != "docs/decisions" || len(saved.Templates) != 2 || !saved.AIEnabled || saved.AIEmbeddingModel != "vendor/embed-v1" || saved.AIChatModel != "vendor/chat-v1" || saved.AISummaryModel != "vendor/summary-v1" || saved.AIChatSystemPrompt != "Prefer decisions about operations." || saved.AIWebSearchProvider != "tavily" {
		t.Errorf("saved body = %+v, want the edited values", saved)
	}
	if saved.AISearchModel != "vendor/search-v1" || saved.AISearchPrompt != "Rank search candidates." || saved.AISearchAnswerPrompt != "Answer search questions." {
		t.Errorf("saved search settings = (%q, %q, %q)", saved.AISearchModel, saved.AISearchPrompt, saved.AISearchAnswerPrompt)
	}
	if saved.AICostCapUSD != 2.5 || saved.AIRunTimeoutSeconds != 120 {
		t.Errorf("saved limits = (%v USD, %ds), want (2.5 USD, 120s)", saved.AICostCapUSD, saved.AIRunTimeoutSeconds)
	}
	if got := resp.Header.Get("ETag"); got == "" || got == etag {
		t.Errorf("ETag = %q, want a new strong ETag", got)
	}

	onDisk := readProjectAISettings(t, ts.root)
	for _, want := range []string{"ai_provider: openrouter", "ai_enabled: true", "ai_embedding_model: vendor/embed-v1", "ai_chat_model: vendor/chat-v1", "ai_summary_model: vendor/summary-v1", "ai_chat_system_prompt: Prefer decisions about operations.", "ai_search_model: vendor/search-v1", "ai_search_prompt: Rank search candidates.", "ai_search_answer_prompt: Answer search questions.", "ai_web_search_provider: tavily", "ai_cost_cap_usd: 2.5", "ai_run_timeout_seconds: 120"} {
		if !strings.Contains(onDisk, want) {
			t.Errorf("saved ai-settings is missing %q:\n%s", want, onDisk)
		}
	}
	if strings.Contains(onDisk, "ai_search_rerank") {
		t.Errorf("saved ai-settings still contains retired search keys:\n%s", onDisk)
	}
	configOnDisk := readProjectConfig(t, ts.root)
	if strings.Contains(configOnDisk, "ai_") {
		t.Errorf("AI settings leaked into config.yml:\n%s", configOnDisk)
	}
}

func TestConfig_UpdateRejectsNegativeAILimits(t *testing.T) {
	ts := newConfigTestServer(t, "version: 1\nadr_dir: docs/adr\n")
	if err := os.MkdirAll(filepath.Join(ts.root, "docs", "adr"), 0o755); err != nil {
		t.Fatalf("mkdir adr dir: %v", err)
	}
	_, etag := getConfigBody(t, ts)
	before := readProjectConfig(t, ts.root)

	tests := []struct {
		name string
		body api.UpdateConfigBody
		want string
	}{
		{
			name: "negative cost cap",
			body: api.UpdateConfigBody{AdrDir: "docs/adr", AIProvider: "openrouter", AICostCapUSD: -1},
			want: "ai_cost_cap_usd",
		},
		{
			name: "negative run timeout",
			body: api.UpdateConfigBody{AdrDir: "docs/adr", AIProvider: "openrouter", AIRunTimeoutSeconds: -1},
			want: "ai_run_timeout_seconds",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, body := updateConfig(t, ts, etag, tt.body)
			if resp.StatusCode != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422, body = %s", resp.StatusCode, body)
			}
			if !strings.Contains(string(body), tt.want) {
				t.Errorf("body = %s, want a message naming %q", body, tt.want)
			}
			if after := readProjectConfig(t, ts.root); after != before {
				t.Errorf("config file changed on a rejected update:\n%s", after)
			}
		})
	}
}

func TestConfig_UpdateZeroAILimitsDisablesThem(t *testing.T) {
	ts := newConfigTestServer(t, "version: 1\nadr_dir: docs/adr\n")
	if err := os.MkdirAll(filepath.Join(ts.root, "docs", "adr"), 0o755); err != nil {
		t.Fatalf("mkdir adr dir: %v", err)
	}
	_, etag := getConfigBody(t, ts)

	resp, body := updateConfig(t, ts, etag, api.UpdateConfigBody{
		AdrDir:              "docs/adr",
		AIProvider:          "openrouter",
		AICostCapUSD:        0,
		AIRunTimeoutSeconds: 0,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200, body = %s", resp.StatusCode, body)
	}
	var saved api.ConfigBody
	if err := json.Unmarshal(body, &saved); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if saved.AICostCapUSD != 0 || saved.AIRunTimeoutSeconds != 0 {
		t.Errorf("saved limits = (%v USD, %ds), want 0 (disabled)", saved.AICostCapUSD, saved.AIRunTimeoutSeconds)
	}
	onDisk := readProjectAISettings(t, ts.root)
	for _, want := range []string{"ai_cost_cap_usd: 0", "ai_run_timeout_seconds: 0"} {
		if !strings.Contains(onDisk, want) {
			t.Errorf("saved ai-settings is missing %q:\n%s", want, onDisk)
		}
	}
}

func TestConfig_UpdateWithoutIfMatchReturns428(t *testing.T) {
	ts := newConfigTestServer(t, "version: 1\nadr_dir: docs/adr\n")
	before := readProjectConfig(t, ts.root)

	resp, body := updateConfig(t, ts, "", api.UpdateConfigBody{AdrDir: "docs/decisions", AIProvider: "openrouter"})
	if resp.StatusCode != http.StatusPreconditionRequired {
		t.Fatalf("status = %d, want 428, body = %s", resp.StatusCode, body)
	}
	if got := readProjectConfig(t, ts.root); got != before {
		t.Errorf("config changed on a rejected write:\n%s", got)
	}
}

func TestConfig_UpdateStaleIfMatchReturns412(t *testing.T) {
	ts := newConfigTestServer(t, "version: 1\nadr_dir: docs/adr\n")
	before := readProjectConfig(t, ts.root)

	resp, body := updateConfig(t, ts, `"0000000000000000000000000000000000000000000000000000000000000000"`,
		api.UpdateConfigBody{AdrDir: "docs/decisions", AIProvider: "openrouter"})
	if resp.StatusCode != http.StatusPreconditionFailed {
		t.Fatalf("status = %d, want 412, body = %s", resp.StatusCode, body)
	}
	if got := readProjectConfig(t, ts.root); got != before {
		t.Errorf("config changed on a stale write:\n%s", got)
	}
}

func TestConfig_UpdateValidationReturns422(t *testing.T) {
	tests := []struct {
		name    string
		payload api.UpdateConfigBody
		want    string
	}{
		{
			name:    "absolute adr_dir",
			payload: api.UpdateConfigBody{AdrDir: filepath.ToSlash(t.TempDir()), AIProvider: "openrouter"},
			want:    "is absolute",
		},
		{
			name: "escaping template path",
			payload: api.UpdateConfigBody{
				AdrDir:     "docs/adr",
				AIProvider: "openrouter",
				Templates:  []api.ConfigTemplateRefBody{{Name: "A", Path: "../../a.md"}},
			},
			want: "resolves outside adr_dir",
		},
		{
			name: "duplicate template names",
			payload: api.UpdateConfigBody{
				AdrDir:     "docs/adr",
				AIProvider: "openrouter",
				Templates: []api.ConfigTemplateRefBody{
					{Name: "A", Path: "a.md"},
					{Name: "A", Path: "b.md"},
				},
			},
			want: "duplicate template name",
		},
		{
			name:    "unknown provider",
			payload: api.UpdateConfigBody{AdrDir: "docs/adr", AIProvider: "unknown"},
			want:    "not supported",
		},
		{
			name:    "unknown OpenCode plan",
			payload: api.UpdateConfigBody{AdrDir: "docs/adr", AIProvider: "opencode", AIOpencodePlan: "turbo"},
			want:    "ai_opencode_plan",
		},
		{
			name: "oversized chat system prompt",
			payload: api.UpdateConfigBody{
				AdrDir:             "docs/adr",
				AIProvider:         "openrouter",
				AIChatSystemPrompt: strings.Repeat("x", config.MaxAIChatSystemPromptBytes+1),
			},
			want: "8192",
		},
		{
			name: "oversized search rerank prompt",
			payload: api.UpdateConfigBody{
				AdrDir:         "docs/adr",
				AIProvider:     "openrouter",
				AISearchPrompt: strings.Repeat("x", config.MaxAISearchPromptBytes+1),
			},
			want: "4096",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := newConfigTestServer(t, "version: 1\nadr_dir: docs/adr\n")
			_, etag := getConfigBody(t, ts)
			before := readProjectConfig(t, ts.root)

			resp, body := updateConfig(t, ts, etag, tt.payload)
			if resp.StatusCode != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422, body = %s", resp.StatusCode, body)
			}
			if !strings.Contains(string(body), tt.want) {
				t.Errorf("body = %s, want it to contain %q", body, tt.want)
			}
			if got := readProjectConfig(t, ts.root); got != before {
				t.Errorf("config changed on a rejected write:\n%s", got)
			}
		})
	}
}

func TestConfig_UpdatePreservesCommentsAndUnknownKeys(t *testing.T) {
	ts := newConfigTestServer(t, "# Project configuration\nversion: 1\n# ADR location\nadr_dir: docs/adr\nfuture_option: keep-me\n")
	if err := os.MkdirAll(filepath.Join(ts.root, "docs", "decisions"), 0o755); err != nil {
		t.Fatalf("mkdir target adr dir: %v", err)
	}
	_, etag := getConfigBody(t, ts)

	resp, body := updateConfig(t, ts, etag, api.UpdateConfigBody{
		AdrDir:     "docs/decisions",
		AIProvider: "openrouter",
		Templates:  []api.ConfigTemplateRefBody{{Name: "Default", Path: "templates/adr-template.md"}},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200, body = %s", resp.StatusCode, body)
	}

	onDisk := readProjectConfig(t, ts.root)
	for _, want := range []string{"# Project configuration", "# ADR location", "future_option: keep-me"} {
		if !strings.Contains(onDisk, want) {
			t.Errorf("saved file is missing %q:\n%s", want, onDisk)
		}
	}
}

func TestConfig_UpdateExternalModificationReturns412(t *testing.T) {
	ts := newConfigTestServerWithAI(t, "version: 1\nadr_dir: docs/adr\n", "version: 1\n")
	_, etag := getConfigBody(t, ts)
	writeProjectConfig(t, ts.root, "version: 1\nadr_dir: docs/elsewhere\n")
	before := readProjectConfig(t, ts.root)

	resp, body := updateConfig(t, ts, etag, api.UpdateConfigBody{AdrDir: "docs/decisions", AIProvider: "openrouter"})
	if resp.StatusCode != http.StatusPreconditionFailed {
		t.Fatalf("status = %d, want 412, body = %s", resp.StatusCode, body)
	}
	if got := readProjectConfig(t, ts.root); got != before {
		t.Errorf("config changed on a stale write:\n%s", got)
	}
}

func createADRInDir(t *testing.T, dir, id, title string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir ADR dir: %v", err)
	}
	repo := adrstore.NewFSAdrRepository(dir)
	if _, err := repo.Create(&adr.ADR{
		Frontmatter: adr.Frontmatter{ID: id, Status: "proposed", Date: "2026-01-01"},
		Title:       title,
		Body:        "## Context\n\nLive reload test.\n",
	}); err != nil {
		t.Fatalf("create ADR in %s: %v", dir, err)
	}
}

func listADRTitles(t *testing.T, ts *configTestServer) []string {
	t.Helper()
	resp, data := getURL(t, ts.srv.URL+"/api/adrs")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/adrs status = %d, body = %s", resp.StatusCode, data)
	}
	var body api.ListAdrsBody
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("decode ADR list: %v", err)
	}
	titles := make([]string, 0, len(body.Items))
	for _, item := range body.Items {
		titles = append(titles, item.Title)
	}
	return titles
}

func TestConfig_AdrDirAppliesWithoutRestart(t *testing.T) {
	ts := newConfigTestServer(t, "version: 1\nadr_dir: docs/adr\n")
	createADRInDir(t, filepath.Join(ts.root, "docs", "adr"), "11111111-1111-4111-8111-111111111111", "Original directory")
	createADRInDir(t, filepath.Join(ts.root, "docs", "other"), "22222222-2222-4222-8222-222222222222", "Other directory")

	if titles := listADRTitles(t, ts); len(titles) != 1 || titles[0] != "Original directory" {
		t.Fatalf("initial titles = %v, want the original directory", titles)
	}

	_, etag := getConfigBody(t, ts)
	resp, body := updateConfig(t, ts, etag, api.UpdateConfigBody{
		AdrDir:     "docs/other",
		Templates:  nil,
		AIProvider: "openrouter",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update config: status = %d, body = %s", resp.StatusCode, body)
	}

	if titles := listADRTitles(t, ts); len(titles) != 1 || titles[0] != "Other directory" {
		t.Fatalf("titles after adr_dir change = %v, want the other directory", titles)
	}

	resp, body = getURL(t, ts.srv.URL+"/api/adrs/22222222-2222-4222-8222-222222222222")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET ADR in the new directory: status = %d, body = %s", resp.StatusCode, body)
	}
	resp, body = getURL(t, ts.srv.URL+"/api/adrs/11111111-1111-4111-8111-111111111111")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET ADR in the old directory: status = %d, want 404, body = %s", resp.StatusCode, body)
	}
}

func TestConfig_TemplateRegistryAppliesWithoutRestart(t *testing.T) {
	ts := newConfigTestServer(t, "version: 1\nadr_dir: docs/adr\ntemplates:\n  - name: Default\n    path: templates/default.md\n")
	defaultPath := filepath.Join(ts.root, "docs", "adr", "templates", "default.md")
	secondPath := filepath.Join(ts.root, "docs", "adr", "templates", "second.md")
	for _, path := range []string{defaultPath, secondPath} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir template dir: %v", err)
		}
		if err := os.WriteFile(path, adrtemplate.Content, 0o644); err != nil {
			t.Fatalf("write template: %v", err)
		}
	}

	if resp, body := getURL(t, ts.srv.URL+"/api/adr-template?name=Second"); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET a not-yet-configured template: status = %d, want 404, body = %s", resp.StatusCode, body)
	}

	_, etag := getConfigBody(t, ts)
	resp, body := updateConfig(t, ts, etag, api.UpdateConfigBody{
		AdrDir: "docs/adr",
		Templates: []api.ConfigTemplateRefBody{
			{Name: "Default", Path: "templates/default.md"},
			{Name: "Second", Path: "templates/second.md"},
		},
		AIProvider: "openrouter",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("add template: status = %d, body = %s", resp.StatusCode, body)
	}

	resp, body = getURL(t, ts.srv.URL+"/api/adr-template?name=Second")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET the newly added template: status = %d, body = %s", resp.StatusCode, body)
	}
	var added api.ADRTemplateBody
	if err := json.Unmarshal(body, &added); err != nil {
		t.Fatalf("decode added template: %v", err)
	}
	if added.Name != "Second" || added.Path != "templates/second.md" {
		t.Fatalf("added template = %+v, want the Second entry", added)
	}

	_, etag = getConfigBody(t, ts)
	resp, body = updateConfig(t, ts, etag, api.UpdateConfigBody{
		AdrDir:     "docs/adr",
		Templates:  []api.ConfigTemplateRefBody{{Name: "Default", Path: "templates/default.md"}},
		AIProvider: "openrouter",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("remove template: status = %d, body = %s", resp.StatusCode, body)
	}
	if resp, body := getURL(t, ts.srv.URL+"/api/adr-template?name=Second"); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET the removed template: status = %d, want 404, body = %s", resp.StatusCode, body)
	}
}

func TestConfig_RegisteringTemplateCreatesDefaultFile(t *testing.T) {
	ts := newConfigTestServer(t, "version: 1\nadr_dir: docs/adr\ntemplates:\n  - name: Default\n    path: templates/default.md\n")
	defaultPath := filepath.Join(ts.root, "docs", "adr", "templates", "default.md")
	if err := os.MkdirAll(filepath.Dir(defaultPath), 0o755); err != nil {
		t.Fatalf("mkdir template dir: %v", err)
	}
	if err := os.WriteFile(defaultPath, adrtemplate.Content, 0o644); err != nil {
		t.Fatalf("write default template: %v", err)
	}

	// Register a template whose file does not exist yet: saving the registry
	// must create it so editing the template works immediately.
	_, etag := getConfigBody(t, ts)
	resp, body := updateConfig(t, ts, etag, api.UpdateConfigBody{
		AdrDir: "docs/adr",
		Templates: []api.ConfigTemplateRefBody{
			{Name: "Default", Path: "templates/default.md"},
			{Name: "New", Path: "templates/new.md"},
		},
		AIProvider: "openrouter",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("register template: status = %d, body = %s", resp.StatusCode, body)
	}

	createdPath := filepath.Join(ts.root, "docs", "adr", "templates", "new.md")
	data, err := os.ReadFile(createdPath)
	if err != nil {
		t.Fatalf("registered template file was not created: %v", err)
	}
	if string(data) != string(adrtemplate.Content) {
		t.Fatalf("registered template file = %q, want the embedded default", data)
	}
	if resp, body := getURL(t, ts.srv.URL+"/api/adr-template?name=New"); resp.StatusCode != http.StatusOK {
		t.Fatalf("GET the newly registered template: status = %d, want 200, body = %s", resp.StatusCode, body)
	}

	// Re-saving the registry must not overwrite a customized template file.
	custom := []byte("---\nid: \"<uuid-v4>\"\n---\n\n# custom template\n")
	if err := os.WriteFile(createdPath, custom, 0o644); err != nil {
		t.Fatalf("customize template: %v", err)
	}
	_, etag = getConfigBody(t, ts)
	resp, body = updateConfig(t, ts, etag, api.UpdateConfigBody{
		AdrDir: "docs/adr",
		Templates: []api.ConfigTemplateRefBody{
			{Name: "Default", Path: "templates/default.md"},
			{Name: "New", Path: "templates/new.md"},
		},
		AIProvider: "openrouter",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("re-save registry: status = %d, body = %s", resp.StatusCode, body)
	}
	data, err = os.ReadFile(createdPath)
	if err != nil {
		t.Fatalf("read customized template: %v", err)
	}
	if string(data) != string(custom) {
		t.Fatalf("re-saving the registry overwrote the template: got %q, want %q", data, custom)
	}
}

func TestConfig_NotWiredReturns500(t *testing.T) {
	repo := adrstore.NewFSAdrRepository(t.TempDir())
	router, _, err := api.NewRouter(NewAPIHandler(repo))
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	resp, body := getURL(t, srv.URL+"/api/config")
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500, body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), "project config not wired") {
		t.Errorf("body = %s, want a wiring error", body)
	}
}

func getAIKeyStatus(t *testing.T, ts *configTestServer) (api.AIKeyStatusBody, []byte) {
	t.Helper()
	resp, body := getURL(t, ts.srv.URL+"/api/config/ai-key")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/config/ai-key status = %d, body = %s", resp.StatusCode, body)
	}
	var status api.AIKeyStatusBody
	if err := json.Unmarshal(body, &status); err != nil {
		t.Fatalf("decode key status: %v", err)
	}
	return status, body
}

func getWebSearchKeyStatus(t *testing.T, ts *configTestServer) (api.WebSearchKeyStatusBody, []byte) {
	t.Helper()
	resp, body := getURL(t, ts.srv.URL+"/api/config/web-search-key")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/config/web-search-key status = %d, body = %s", resp.StatusCode, body)
	}
	var status api.WebSearchKeyStatusBody
	if err := json.Unmarshal(body, &status); err != nil {
		t.Fatalf("decode web-search key status: %v", err)
	}
	return status, body
}

func TestWebSearchKey_StatusSetDelete(t *testing.T) {
	t.Setenv(config.TavilyAPIKeyEnv, "")
	const sentinel = "tavily-sentinel-secret-value"
	ts := newConfigTestServer(t, "version: 1\nadr_dir: docs/adr\nai_provider: openrouter\n")
	cfg, err := config.Load(ts.root)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	projectAccount := secrets.WebSearchKeyAccount(cfg.ProjectID, config.WebSearchProviderTavily)

	status, _ := getWebSearchKeyStatus(t, ts)
	if status.Provider != "tavily" || status.Configured {
		t.Errorf("initial status = %+v, want tavily/not configured", status)
	}

	if resp, body := doJSON(t, http.MethodPut, ts.srv.URL+"/api/config/web-search-key",
		api.SetWebSearchKeyBody{APIKey: "   "}, nil); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("blank PUT status = %d, want 422, body = %s", resp.StatusCode, body)
	}

	resp, body := doJSON(t, http.MethodPut, ts.srv.URL+"/api/config/web-search-key",
		api.SetWebSearchKeyBody{APIKey: sentinel}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT status = %d, body = %s", resp.StatusCode, body)
	}
	if strings.Contains(string(body), sentinel) {
		t.Errorf("PUT response leaks the key: %s", body)
	}
	if set, err := ts.store.IsSet(projectAccount); err != nil || !set {
		t.Errorf("project web-search key set = %v, err = %v, want true", set, err)
	}
	if set, err := ts.store.IsSet("tavily"); err != nil || set {
		t.Errorf("bare tavily account set = %v, err = %v, want false", set, err)
	}

	status, raw := getWebSearchKeyStatus(t, ts)
	if status.Provider != "tavily" || !status.Configured {
		t.Errorf("status after set = %+v, want tavily/configured", status)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if len(fields) != 2 {
		t.Errorf("status body has %d fields, want exactly 2: %s", len(fields), raw)
	}
	if strings.Contains(string(raw), sentinel) {
		t.Errorf("status response leaks the key: %s", raw)
	}

	for _, path := range []string{"/api/config", "/api/config/web-search-key", "/api/openapi.json"} {
		_, payload := getURL(t, ts.srv.URL+path)
		if strings.Contains(string(payload), sentinel) {
			t.Errorf("GET %s leaks the secret", path)
		}
	}

	resp, body = doJSON(t, http.MethodDelete, ts.srv.URL+"/api/config/web-search-key", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE status = %d, body = %s", resp.StatusCode, body)
	}
	status, _ = getWebSearchKeyStatus(t, ts)
	if status.Configured {
		t.Error("configured = true after delete")
	}
	if set, err := ts.store.IsSet(projectAccount); err != nil || set {
		t.Errorf("project web-search key set after delete = %v, err = %v, want false", set, err)
	}
	if resp, body := doJSON(t, http.MethodDelete, ts.srv.URL+"/api/config/web-search-key", nil, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("second DELETE status = %d, want an idempotent 200, body = %s", resp.StatusCode, body)
	}
}

func TestWebSearchKey_EnvFallbackAndProjectIsolation(t *testing.T) {
	t.Setenv(config.TavilyAPIKeyEnv, "")
	store := secrets.NewMemoryStore()
	ts := newConfigTestServerWithStore(t, "version: 1\nadr_dir: docs/adr\n", store)
	other := newConfigTestServerWithStore(t, "version: 1\nadr_dir: docs/adr\n", store)

	resp, body := doJSON(t, http.MethodPut, ts.srv.URL+"/api/config/web-search-key",
		api.SetWebSearchKeyBody{APIKey: "project-sentinel"}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT status = %d, body = %s", resp.StatusCode, body)
	}
	if strings.Contains(string(body), "project-sentinel") {
		t.Errorf("PUT response leaks the key: %s", body)
	}
	otherStatus, _ := getWebSearchKeyStatus(t, other)
	if otherStatus.Configured {
		t.Errorf("other project status = %+v, want not configured", otherStatus)
	}

	const envSentinel = "tavily-env-sentinel-secret"
	t.Setenv(config.TavilyAPIKeyEnv, envSentinel)
	envStatus, raw := getWebSearchKeyStatus(t, other)
	if envStatus.Provider != "tavily" || !envStatus.Configured {
		t.Errorf("env fallback status = %+v, want tavily/configured", envStatus)
	}
	if strings.Contains(string(raw), envSentinel) {
		t.Errorf("env fallback status leaks the key: %s", raw)
	}

	cfg, err := config.Load(other.root)
	if err != nil {
		t.Fatalf("load other config: %v", err)
	}
	if key, ok := other.handler.resolvedWebSearchKey(cfg); !ok || key != envSentinel {
		t.Errorf("resolvedWebSearchKey = (%q, %v), want environment fallback", key, ok)
	}
	account := secrets.WebSearchKeyAccount(cfg.ProjectID, config.WebSearchProviderTavily)
	if err := other.store.Set(account, "stored-overrides-env"); err != nil {
		t.Fatalf("set stored key: %v", err)
	}
	if key, ok := other.handler.resolvedWebSearchKey(cfg); !ok || key != "stored-overrides-env" {
		t.Errorf("resolvedWebSearchKey = (%q, %v), want the stored project key", key, ok)
	}

	deleteResp, deleteBody := doJSON(t, http.MethodDelete, other.srv.URL+"/api/config/web-search-key", nil, nil)
	if deleteResp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE status = %d, body = %s", deleteResp.StatusCode, deleteBody)
	}
	var deleted api.WebSearchKeyStatusBody
	if err := json.Unmarshal(deleteBody, &deleted); err != nil {
		t.Fatalf("decode delete status: %v", err)
	}
	if !deleted.Configured {
		t.Errorf("delete status = %+v, want configured via environment fallback", deleted)
	}
	if strings.Contains(string(deleteBody), envSentinel) {
		t.Errorf("delete response leaks the environment key: %s", deleteBody)
	}
}

func TestWebSearchKey_GetDoesNotCreateProjectID(t *testing.T) {
	t.Setenv(config.TavilyAPIKeyEnv, "")
	ts := newConfigTestServerRaw(t, "version: 1\nadr_dir: docs/adr\n")

	status, body := getWebSearchKeyStatus(t, ts)
	if status.Provider != "tavily" || status.Configured {
		t.Errorf("status = %+v, want tavily/not configured, body = %s", status, body)
	}
	cfg, err := config.Load(ts.root)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.ProjectID != "" {
		t.Fatalf("GET generated a project ID: %q", cfg.ProjectID)
	}
}

func TestWebSearchKey_SetGeneratesProjectID(t *testing.T) {
	t.Setenv(config.TavilyAPIKeyEnv, "")
	ts := newConfigTestServerRaw(t, "version: 1\nadr_dir: docs/adr\n")
	if err := os.MkdirAll(filepath.Join(ts.root, "docs", "adr"), 0o755); err != nil {
		t.Fatal(err)
	}
	resp, body := doJSON(t, http.MethodPut, ts.srv.URL+"/api/config/web-search-key",
		api.SetWebSearchKeyBody{APIKey: "project-secret"}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT status = %d, body = %s", resp.StatusCode, body)
	}
	cfg, err := config.Load(ts.root)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if _, err := uuid.Parse(cfg.ProjectID); err != nil {
		t.Fatalf("project ID = %q, want a generated UUID: %v", cfg.ProjectID, err)
	}
	if set, err := ts.store.IsSet(secrets.WebSearchKeyAccount(cfg.ProjectID, config.WebSearchProviderTavily)); err != nil || !set {
		t.Errorf("project web-search key set = %v, err = %v, want true", set, err)
	}
}

func TestChatWebSearch_TavilyReadsStoredProjectKeyAndEnvFallback(t *testing.T) {
	t.Setenv(config.TavilyAPIKeyEnv, "")
	root := t.TempDir()
	writeProjectConfig(t, root, "version: 1\nadr_dir: docs/adr\nai_web_search_provider: tavily\n")
	startup, err := config.Load(root)
	if err != nil {
		t.Fatalf("load startup config: %v", err)
	}
	repo := adrstore.NewFSAdrRepository(startup.AdrDirAbs(root))
	store := secrets.NewMemoryStore()
	handler := NewAPIHandler(repo, WithProjectConfig(root), WithSecretStore(store))

	if handler.chatWebSearch().SearchAvailable() {
		t.Fatal("Tavily search is available without a stored or environment key")
	}
	if err := store.Set("tavily", "legacy-bare-key"); err != nil {
		t.Fatalf("store bare tavily key: %v", err)
	}
	if handler.chatWebSearch().SearchAvailable() {
		t.Fatal("Tavily search read the legacy bare account instead of the project account")
	}
	if err := store.Set(secrets.WebSearchKeyAccount(startup.ProjectID, config.WebSearchProviderTavily), "tavily-key"); err != nil {
		t.Fatalf("store project tavily key: %v", err)
	}
	if !handler.chatWebSearch().SearchAvailable() {
		t.Fatal("Tavily search is unavailable with a stored project key")
	}

	t.Setenv(config.TavilyAPIKeyEnv, "tavily-env-key")
	envRoot := t.TempDir()
	writeProjectConfig(t, envRoot, "version: 1\nadr_dir: docs/adr\nai_web_search_provider: tavily\n")
	envStartup, err := config.Load(envRoot)
	if err != nil {
		t.Fatalf("load env startup config: %v", err)
	}
	envHandler := NewAPIHandler(adrstore.NewFSAdrRepository(envStartup.AdrDirAbs(envRoot)), WithProjectConfig(envRoot), WithSecretStore(secrets.NewMemoryStore()))
	if !envHandler.chatWebSearch().SearchAvailable() {
		t.Fatal("Tavily search is unavailable with TAVILY_API_KEY set")
	}
}

func TestAIKey_StatusSetDelete(t *testing.T) {
	ts := newConfigTestServer(t, "version: 1\nadr_dir: docs/adr\nai_provider: openrouter\n")

	status, _ := getAIKeyStatus(t, ts)
	if status.Provider != "openrouter" || status.Configured {
		t.Errorf("initial status = %+v, want openrouter/not configured", status)
	}

	resp, body := doJSON(t, http.MethodPut, ts.srv.URL+"/api/config/ai-key",
		api.SetAIKeyBody{APIKey: "sentinel-secret-value"}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT status = %d, body = %s", resp.StatusCode, body)
	}
	if strings.Contains(string(body), "sentinel-secret-value") {
		t.Errorf("PUT response leaks the key: %s", body)
	}

	status, raw := getAIKeyStatus(t, ts)
	if status.Provider != "openrouter" || !status.Configured {
		t.Errorf("status after set = %+v, want openrouter/configured", status)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if len(fields) != 3 {
		t.Errorf("status body has %d fields, want exactly 3: %s", len(fields), raw)
	}
	if status.Scope != config.AIKeyScopeGlobal {
		t.Errorf("scope = %q, want global", status.Scope)
	}
	if strings.Contains(string(raw), "sentinel-secret-value") {
		t.Errorf("status response leaks the key: %s", raw)
	}

	resp, body = doJSON(t, http.MethodDelete, ts.srv.URL+"/api/config/ai-key", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE status = %d, body = %s", resp.StatusCode, body)
	}
	status, _ = getAIKeyStatus(t, ts)
	if status.Configured {
		t.Error("configured = true after delete")
	}

	resp, body = doJSON(t, http.MethodDelete, ts.srv.URL+"/api/config/ai-key", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("second DELETE status = %d, want an idempotent 200, body = %s", resp.StatusCode, body)
	}
}

func TestAIKey_EmptyKeyReturns422(t *testing.T) {
	ts := newConfigTestServer(t, "version: 1\nadr_dir: docs/adr\n")

	resp, body := doJSON(t, http.MethodPut, ts.srv.URL+"/api/config/ai-key",
		api.SetAIKeyBody{APIKey: "   "}, nil)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422, body = %s", resp.StatusCode, body)
	}
	if set, err := ts.store.IsSet("openrouter"); err != nil {
		t.Fatalf("IsSet: %v", err)
	} else if set {
		t.Error("a blank key was stored")
	}
}

func TestAIKey_UnknownProviderReturns422(t *testing.T) {
	ts := newConfigTestServer(t, "version: 1\nadr_dir: docs/adr\n")
	writeProjectConfig(t, ts.root, "version: 1\nadr_dir: docs/adr\nai_provider: unknown\n")

	if resp, body := getURL(t, ts.srv.URL+"/api/config/ai-key"); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("GET status = %d, want 422, body = %s", resp.StatusCode, body)
	}
	if resp, body := doJSON(t, http.MethodPut, ts.srv.URL+"/api/config/ai-key",
		api.SetAIKeyBody{APIKey: "key"}, nil); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("PUT status = %d, want 422, body = %s", resp.StatusCode, body)
	}
	if resp, body := doJSON(t, http.MethodDelete, ts.srv.URL+"/api/config/ai-key", nil, nil); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("DELETE status = %d, want 422, body = %s", resp.StatusCode, body)
	}
}

func TestAIKey_ProviderSwitchUsesSavedAccount(t *testing.T) {
	original := config.AIProviders
	config.AIProviders = []string{config.ProviderOpenRouter, "other"}
	t.Cleanup(func() { config.AIProviders = original })

	ts := newConfigTestServer(t, "version: 1\nadr_dir: docs/adr\nai_provider: openrouter\n")
	if resp, body := doJSON(t, http.MethodPut, ts.srv.URL+"/api/config/ai-key",
		api.SetAIKeyBody{APIKey: "openrouter-secret"}, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT status = %d, body = %s", resp.StatusCode, body)
	}

	writeProjectConfig(t, ts.root, "version: 1\nadr_dir: docs/adr\nai_provider: other\n")
	status, _ := getAIKeyStatus(t, ts)
	if status.Provider != "other" || status.Configured {
		t.Errorf("status after switch = %+v, want other/not configured", status)
	}
	if set, err := ts.store.IsSet("openrouter"); err != nil || !set {
		t.Errorf("old provider key lost: set = %v, err = %v", set, err)
	}
}

func TestAIKey_NoSecretStoreReturns500(t *testing.T) {
	root := t.TempDir()
	writeProjectConfig(t, root, "version: 1\nadr_dir: docs/adr\n")
	startup, err := config.Load(root)
	if err != nil {
		t.Fatalf("load startup config: %v", err)
	}
	repo := adrstore.NewFSAdrRepository(startup.AdrDirAbs(root))
	router, _, err := api.NewRouter(NewAPIHandler(repo, WithProjectConfig(root)))
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	resp, body := getURL(t, srv.URL+"/api/config/ai-key")
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500, body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), "secret store not wired") {
		t.Errorf("body = %s, want a wiring error", body)
	}
}

func TestAIKey_SecretAbsentFromConfigAndSpec(t *testing.T) {
	const sentinel = "sentinel-secret-value"
	ts := newConfigTestServer(t, "version: 1\nadr_dir: docs/adr\nai_provider: openrouter\n")
	if resp, body := doJSON(t, http.MethodPut, ts.srv.URL+"/api/config/ai-key",
		api.SetAIKeyBody{APIKey: sentinel}, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT status = %d, body = %s", resp.StatusCode, body)
	}

	for _, path := range []string{"/api/config", "/api/config/ai-key", "/api/openapi.json"} {
		_, body := getURL(t, ts.srv.URL+path)
		if strings.Contains(string(body), sentinel) {
			t.Errorf("GET %s leaks the secret", path)
		}
	}
}

func getURL(t *testing.T, url string) (*http.Response, []byte) {
	t.Helper()
	return doJSON(t, http.MethodGet, url, nil, nil)
}

func TestAIKey_ProjectScopeUsesProjectAccount(t *testing.T) {
	ts := newConfigTestServerWithAI(t,
		"version: 1\nadr_dir: docs/adr\n",
		"version: 1\nai_provider: openrouter\nai_key_scope: project\n")

	cfg, err := config.Load(ts.root)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if _, err := uuid.Parse(cfg.ProjectID); err != nil {
		t.Fatalf("project ID = %q, want a stable UUID: %v", cfg.ProjectID, err)
	}

	status, _ := getAIKeyStatus(t, ts)
	if status.Provider != "openrouter" || status.Scope != config.AIKeyScopeProject || status.Configured {
		t.Fatalf("initial status = %+v, want openrouter/project/not configured", status)
	}

	resp, body := doJSON(t, http.MethodPut, ts.srv.URL+"/api/config/ai-key",
		api.SetAIKeyBody{APIKey: "project-secret"}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT status = %d, body = %s", resp.StatusCode, body)
	}

	if set, err := ts.store.IsSet(secrets.GlobalAIKeyAccount("openrouter")); err != nil || set {
		t.Errorf("global key set = %v, err = %v, want no global write", set, err)
	}
	projectAccount := secrets.ProjectAIKeyAccount(cfg.ProjectID, "openrouter")
	if set, err := ts.store.IsSet(projectAccount); err != nil || !set {
		t.Errorf("project key set = %v, err = %v, want true", set, err)
	}

	status, _ = getAIKeyStatus(t, ts)
	if status.Scope != config.AIKeyScopeProject || !status.Configured {
		t.Errorf("status after set = %+v, want project/configured", status)
	}

	resp, body = doJSON(t, http.MethodDelete,
		ts.srv.URL+"/api/config/ai-key?scope=project", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE status = %d, body = %s", resp.StatusCode, body)
	}
	if set, err := ts.store.IsSet(projectAccount); err != nil || set {
		t.Errorf("project key set after delete = %v, err = %v, want false", set, err)
	}
}

func TestAIKey_SetProjectScopeGeneratesProjectID(t *testing.T) {
	ts := newConfigTestServerRaw(t, "version: 1\nadr_dir: docs/adr\n")
	if err := os.MkdirAll(filepath.Join(ts.root, "docs", "adr"), 0o755); err != nil {
		t.Fatal(err)
	}
	resp, body := doJSON(t, http.MethodPut, ts.srv.URL+"/api/config/ai-key",
		api.SetAIKeyBody{APIKey: "project-secret", Provider: "openrouter", Scope: config.AIKeyScopeProject}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT status = %d, body = %s", resp.StatusCode, body)
	}
	cfg, err := config.Load(ts.root)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if _, err := uuid.Parse(cfg.ProjectID); err != nil {
		t.Fatalf("project ID = %q, want a generated UUID: %v", cfg.ProjectID, err)
	}
	if set, err := ts.store.IsSet(secrets.ProjectAIKeyAccount(cfg.ProjectID, "openrouter")); err != nil || !set {
		t.Errorf("project key set = %v, err = %v, want true", set, err)
	}
}

func TestAIKey_GetProjectScopeDoesNotCreateProjectID(t *testing.T) {
	ts := newConfigTestServerRaw(t, "version: 1\nadr_dir: docs/adr\n")

	resp, body := getURL(t, ts.srv.URL+"/api/config/ai-key?scope=project")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET status = %d, body = %s", resp.StatusCode, body)
	}
	cfg, err := config.Load(ts.root)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.ProjectID != "" {
		t.Fatalf("GET generated a project ID: %q", cfg.ProjectID)
	}
}

func TestConfigUpdate_AddsProjectIDAndPersistsScope(t *testing.T) {
	ts := newConfigTestServerRaw(t, "version: 1\nadr_dir: docs/adr\n")
	if err := os.MkdirAll(filepath.Join(ts.root, "docs", "adr"), 0o755); err != nil {
		t.Fatalf("create adr dir: %v", err)
	}
	cfg, etag := getConfigBody(t, ts)
	if cfg.ProjectID != "" {
		t.Fatalf("GET generated a project ID: %q", cfg.ProjectID)
	}

	resp, body := updateConfig(t, ts, etag, api.UpdateConfigBody{
		AdrDir:         cfg.AdrDir,
		Templates:      cfg.Templates,
		AIProvider:     config.ProviderOpenRouter,
		AIOpencodePlan: config.OpenCodePlanGo,
		AIKeyScope:     config.AIKeyScopeProject,
		AIEnabled:      cfg.AIEnabled,
		Attachments:    cfg.Attachments,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT status = %d, body = %s", resp.StatusCode, body)
	}
	var saved api.ConfigBody
	if err := json.Unmarshal(body, &saved); err != nil {
		t.Fatalf("decode config: %v", err)
	}
	if _, err := uuid.Parse(saved.ProjectID); err != nil {
		t.Fatalf("saved project ID = %q, want a UUID: %v", saved.ProjectID, err)
	}
	if saved.AIKeyScope != config.AIKeyScopeProject {
		t.Errorf("saved scope = %q, want project", saved.AIKeyScope)
	}
	loaded, err := config.Load(ts.root)
	if err != nil {
		t.Fatalf("load saved config: %v", err)
	}
	if loaded.ProjectID != saved.ProjectID || loaded.AIKeyScope != config.AIKeyScopeProject {
		t.Errorf("persisted config = id %q scope %q, want id %q scope project", loaded.ProjectID, loaded.AIKeyScope, saved.ProjectID)
	}
}
