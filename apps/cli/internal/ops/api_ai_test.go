package ops

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/ai/openaicompat"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	"github.com/romankreisel/decision-forge/pkg/api"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/secrets"
)

type aiTestServer struct {
	srv     *httptest.Server
	root    string
	store   *secrets.MemoryStore
	handler *APIHandler
}

func newAITestServer(t *testing.T, contents string, opts ...APIHandlerOption) *aiTestServer {
	t.Helper()
	t.Setenv(fakeScriptsEnv, "../../../../testdata/fake-provider-scripts")
	root := t.TempDir()
	writeProjectConfig(t, root, contents)
	startup, err := config.Load(root)
	if err != nil {
		t.Fatalf("load startup config: %v", err)
	}
	repo := adrstore.NewFSAdrRepository(startup.AdrDirAbs(root))
	store := secrets.NewMemoryStore()
	base := []APIHandlerOption{WithProjectConfig(root), WithSecretStore(store)}
	handler := NewAPIHandler(repo, append(base, opts...)...)
	router, _, err := api.NewRouter(handler)
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return &aiTestServer{srv: srv, root: root, store: store, handler: handler}
}

func TestResolveAISelectsProviderAndOnlyItsKey(t *testing.T) {
	cases := []struct {
		name     string
		config   string
		setKeys  []string
		wantErr  bool
		wantProv string
		wantKey  string
		wantPlan string
	}{
		{name: "openrouter", config: "version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: openrouter\n", setKeys: []string{"openrouter", "opencode"}, wantProv: "openrouter", wantKey: "key-openrouter", wantPlan: "go"},
		{name: "opencode go", config: "version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: opencode\nai_opencode_plan: go\n", setKeys: []string{"openrouter", "opencode"}, wantProv: "opencode", wantKey: "key-opencode", wantPlan: "go"},
		{name: "opencode payg", config: "version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: opencode\nai_opencode_plan: payg\n", setKeys: []string{"opencode"}, wantProv: "opencode", wantKey: "key-opencode", wantPlan: "payg"},
		{name: "fake without key", config: "version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: fake\n", wantProv: "fake", wantPlan: "go"},
		{name: "empty provider", config: "version: 1\nadr_dir: docs/adr\nai_enabled: true\n", setKeys: []string{"openrouter", "opencode"}, wantErr: true},
		{name: "missing selected key", config: "version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: opencode\n", setKeys: []string{"openrouter"}, wantErr: true},
		{name: "disabled", config: "version: 1\nadr_dir: docs/adr\nai_enabled: false\nai_provider: openrouter\n", setKeys: []string{"openrouter"}, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var captured aiRuntimeFactoryConfig
			ts := newAITestServer(t, tc.config, WithAIProviderFactory(func(_ context.Context, cfg aiRuntimeFactoryConfig) (*aiRuntime, error) {
				captured = cfg
				return &aiRuntime{ProviderName: cfg.Provider, Plan: cfg.Plan, Key: cfg.Key}, nil
			}))
			for _, account := range tc.setKeys {
				if err := ts.store.Set(account, "key-"+account); err != nil {
					t.Fatalf("set key: %v", err)
				}
			}
			rt, err := ts.handler.resolveAI(context.Background(), aiRuntimeOptions{RequireEnabled: true, RequireKey: true})
			if tc.wantErr {
				if err == nil {
					t.Fatalf("resolveAI succeeded, want an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveAI: %v", err)
			}
			if captured.Provider != tc.wantProv || captured.Key != tc.wantKey || captured.Plan != tc.wantPlan {
				t.Errorf("factory config = %+v, want provider=%q key=%q plan=%q", captured, tc.wantProv, tc.wantKey, tc.wantPlan)
			}
			if rt.ProviderName != tc.wantProv {
				t.Errorf("runtime provider = %q", rt.ProviderName)
			}
			for _, other := range []string{"openrouter", "opencode"} {
				if other != tc.wantProv && strings.Contains(captured.Key, other) {
					t.Errorf("factory received another provider's key: %q", captured.Key)
				}
			}
		})
	}
}

func TestResolveAIUsesProviderEnvironmentFallback(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "env-openrouter-key")
	t.Setenv("OPENCODE_API_KEY", "env-opencode-key")
	for _, tc := range []struct {
		provider string
		wantKey  string
	}{
		{provider: config.ProviderOpenRouter, wantKey: "env-openrouter-key"},
		{provider: config.ProviderOpenCode, wantKey: "env-opencode-key"},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			var captured aiRuntimeFactoryConfig
			ts := newAITestServer(t,
				"version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: "+tc.provider+"\n",
				WithAIProviderFactory(func(_ context.Context, cfg aiRuntimeFactoryConfig) (*aiRuntime, error) {
					captured = cfg
					return &aiRuntime{ProviderName: cfg.Provider, Plan: cfg.Plan, Key: cfg.Key}, nil
				}),
			)
			if _, err := ts.handler.resolveAI(context.Background(), aiRuntimeOptions{RequireEnabled: true, RequireKey: true}); err != nil {
				t.Fatalf("resolveAI: %v", err)
			}
			if captured.Key != tc.wantKey {
				t.Errorf("factory key = %q, want environment key %q", captured.Key, tc.wantKey)
			}
		})
	}
}

func TestResolveAIPrefersKeychainOverEnvironment(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "env-openrouter-key")
	t.Setenv("OPENCODE_API_KEY", "")
	var captured aiRuntimeFactoryConfig
	ts := newAITestServer(t,
		"version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: openrouter\n",
		WithAIProviderFactory(func(_ context.Context, cfg aiRuntimeFactoryConfig) (*aiRuntime, error) {
			captured = cfg
			return &aiRuntime{ProviderName: cfg.Provider, Plan: cfg.Plan, Key: cfg.Key}, nil
		}),
	)
	if err := ts.store.Set("openrouter", "keychain-key"); err != nil {
		t.Fatalf("set key: %v", err)
	}
	if _, err := ts.handler.resolveAI(context.Background(), aiRuntimeOptions{RequireEnabled: true, RequireKey: true}); err != nil {
		t.Fatalf("resolveAI: %v", err)
	}
	if captured.Key != "keychain-key" {
		t.Errorf("factory key = %q, want keychain key", captured.Key)
	}
}

type sessionRecordingProvider struct {
	provider.Provider
	sessionID string
}

func (p *sessionRecordingProvider) SetSessionID(id string) { p.sessionID = id }

// Resolving a provider must not attach the chat conversation session globally:
// summaries, previews, and search choose their own content-scoped session.
func TestResolveAIDoesNotAttachConversationSession(t *testing.T) {
	recorder := &sessionRecordingProvider{}
	ts := newAITestServer(t, "version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: opencode\n", WithAIProviderFactory(func(_ context.Context, cfg aiRuntimeFactoryConfig) (*aiRuntime, error) {
		return &aiRuntime{Provider: recorder, ProviderName: cfg.Provider, Plan: cfg.Plan, Key: cfg.Key}, nil
	}))
	if err := ts.store.Set("opencode", "key"); err != nil {
		t.Fatalf("set key: %v", err)
	}
	if _, err := ts.handler.resolveAI(context.Background(), aiRuntimeOptions{RequireEnabled: true, RequireKey: true}); err != nil {
		t.Fatalf("resolveAI: %v", err)
	}
	if recorder.sessionID != "" {
		t.Errorf("session = %q, want no global attachment", recorder.sessionID)
	}
}

func TestListAIModelsRequiresAProviderAndMarksFreeModels(t *testing.T) {
	noProvider := newAITestServer(t, "version: 1\nadr_dir: docs/adr\n")
	if resp, body := getURL(t, noProvider.srv.URL+"/api/ai/models?role=chat"); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want 422, body = %s", resp.StatusCode, body)
	}

	fake := newAITestServer(t, "version: 1\nadr_dir: docs/adr\nai_provider: fake\n")
	resp, body := getURL(t, fake.srv.URL+"/api/ai/models?role=chat")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("fake catalog status = %d, body = %s", resp.StatusCode, body)
	}
	var models []api.AIModelBody
	if err := json.Unmarshal(body, &models); err != nil {
		t.Fatalf("decode models: %v", err)
	}
	if len(models) != 1 || !models[0].Available {
		t.Errorf("fake models = %+v, want one available default", models)
	}

	catalog := func(context.Context, provider.CatalogRole, string) ([]provider.CatalogModel, error) {
		return []provider.CatalogModel{
			{ID: "free-chat", Name: "Free", Available: false, UnavailableReason: "free_tier_only"},
			{ID: "gpt-6-luna", Name: "Luna", Available: true, PromptPricePerToken: 0.000002},
		}, nil
	}
	opencode := newAITestServer(t, "version: 1\nadr_dir: docs/adr\nai_provider: opencode\n", WithAIProviderFactory(func(_ context.Context, cfg aiRuntimeFactoryConfig) (*aiRuntime, error) {
		return &aiRuntime{ProviderName: cfg.Provider, Catalog: catalogFunc(catalog)}, nil
	}))
	resp, body = getURL(t, opencode.srv.URL+"/api/ai/models?role=chat")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("opencode catalog status = %d, body = %s", resp.StatusCode, body)
	}
	if err := json.Unmarshal(body, &models); err != nil {
		t.Fatalf("decode models: %v", err)
	}
	if len(models) != 2 || models[0].Available || models[0].UnavailableReason != "free_tier_only" {
		t.Errorf("free models = %+v, want available=false with reason", models)
	}
	if models[1].PromptPricePerToken != "0.000002" {
		t.Errorf("price string = %q", models[1].PromptPricePerToken)
	}

	failing := newAITestServer(t, "version: 1\nadr_dir: docs/adr\nai_provider: opencode\n", WithAIProviderFactory(func(_ context.Context, cfg aiRuntimeFactoryConfig) (*aiRuntime, error) {
		return &aiRuntime{ProviderName: cfg.Provider, Catalog: catalogFunc(func(context.Context, provider.CatalogRole, string) ([]provider.CatalogModel, error) {
			return nil, errors.New("upstream down")
		})}, nil
	}))
	if resp, body := getURL(t, failing.srv.URL+"/api/ai/models?role=chat"); resp.StatusCode != http.StatusBadGateway {
		t.Errorf("failing catalog status = %d, want 502, body = %s", resp.StatusCode, body)
	}
}

type catalogFunc func(context.Context, provider.CatalogRole, string) ([]provider.CatalogModel, error)

func (f catalogFunc) Models(ctx context.Context, role provider.CatalogRole, query string) ([]provider.CatalogModel, error) {
	return f(ctx, role, query)
}

func TestConfigUpdateValidatesSelectedModels(t *testing.T) {
	catalog := func(_ context.Context, role provider.CatalogRole, _ string) ([]provider.CatalogModel, error) {
		if role == provider.CatalogEmbedding {
			return []provider.CatalogModel{
				{ID: "text-embedding-3-small", Name: "Embedding", Available: true},
				{ID: "free-embed", Name: "Free embed", Available: false},
			}, nil
		}
		return []provider.CatalogModel{
			{ID: "gpt-6-luna", Name: "Luna", Available: true},
			{ID: "gpt-6-sol", Name: "Sol", Available: true},
			{ID: "retired-chat", Name: "Retired", Available: false},
		}, nil
	}
	ts := newAITestServer(t, "version: 1\nadr_dir: docs/adr\n", WithAIProviderFactory(func(_ context.Context, cfg aiRuntimeFactoryConfig) (*aiRuntime, error) {
		return &aiRuntime{ProviderName: cfg.Provider, Catalog: catalogFunc(catalog)}, nil
	}))
	if err := os.MkdirAll(filepath.Join(ts.root, "docs", "adr"), 0o755); err != nil {
		t.Fatalf("mkdir adr dir: %v", err)
	}

	body := api.UpdateConfigBody{
		AdrDir:           "docs/adr",
		AIProvider:       config.ProviderOpenRouter,
		AIEnabled:        true,
		AIChatModel:      "gpt-6-luna",
		AISummaryModel:   "gpt-6-luna",
		AISearchModel:    "gpt-6-luna",
		AIEmbeddingModel: "text-embedding-3-small",
	}
	cfg, etag := getConfigBody(t, &configTestServer{srv: ts.srv, root: ts.root, store: ts.store})
	_ = cfg
	resp, responseBody := updateConfig(t, &configTestServer{srv: ts.srv, root: ts.root, store: ts.store}, etag, body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("valid models status = %d, body = %s", resp.StatusCode, responseBody)
	}
	_, etag = getConfigBody(t, &configTestServer{srv: ts.srv, root: ts.root, store: ts.store})

	invalid := body
	invalid.AIChatModel = "retired-chat"
	resp, responseBody = updateConfig(t, &configTestServer{srv: ts.srv, root: ts.root, store: ts.store}, etag, invalid)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("unavailable model status = %d, want 422, body = %s", resp.StatusCode, responseBody)
	}
	if !strings.Contains(string(responseBody), "AI model selection is invalid") || !strings.Contains(string(responseBody), "retired-chat") {
		t.Errorf("unavailable-model body = %s, want the stable model message", responseBody)
	}

	// "changed" validates only the roles whose effective model differs. Seed a
	// config whose summary model already needs repair; a chat-model save must
	// stay possible while that other role is fixed separately.
	loaded, err := config.Load(ts.root)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	loaded.AISummaryModel = "retired-chat"
	if err := config.Save(loaded, ts.root); err != nil {
		t.Fatalf("save config: %v", err)
	}
	_, etag = getConfigBody(t, &configTestServer{srv: ts.srv, root: ts.root, store: ts.store})

	partial := body
	partial.AIChatModel = "gpt-6-sol"
	partial.AISummaryModel = "retired-chat"
	partial.ModelValidation = "changed"
	resp, responseBody = updateConfig(t, &configTestServer{srv: ts.srv, root: ts.root, store: ts.store}, etag, partial)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("changed-mode status = %d, want 200, body = %s", resp.StatusCode, responseBody)
	}

	// The default (all) mode still refuses the same body.
	_, etag = getConfigBody(t, &configTestServer{srv: ts.srv, root: ts.root, store: ts.store})
	strict := partial
	strict.ModelValidation = ""
	resp, responseBody = updateConfig(t, &configTestServer{srv: ts.srv, root: ts.root, store: ts.store}, etag, strict)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("all-mode status = %d, want 422, body = %s", resp.StatusCode, responseBody)
	}
}

func TestListAIModelsBrowsesAStagedProvider(t *testing.T) {
	var got aiRuntimeFactoryConfig
	ts := newAITestServer(t, "version: 1\nadr_dir: docs/adr\nai_provider: opencode\nai_opencode_plan: go\n", WithAIProviderFactory(func(_ context.Context, cfg aiRuntimeFactoryConfig) (*aiRuntime, error) {
		got = cfg
		return &aiRuntime{ProviderName: cfg.Provider, Plan: cfg.Plan, Catalog: catalogFunc(func(context.Context, provider.CatalogRole, string) ([]provider.CatalogModel, error) {
			return []provider.CatalogModel{{ID: "openai/gpt-6-luna", Name: "Luna", Available: true}}, nil
		})}, nil
	}))

	resp, body := getURL(t, ts.srv.URL+"/api/ai/models?role=chat&provider=openrouter&plan=payg")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	if got.Provider != "openrouter" || got.Plan != "payg" {
		t.Errorf("factory config = %+v, want the staged provider and plan", got)
	}

	resp, body = getURL(t, ts.srv.URL+"/api/ai/models?role=chat&provider=mystery")
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("unknown provider status = %d, want 422, body = %s", resp.StatusCode, body)
	}
}

func TestConnectionTestRunsWithSavedValuesAndClassifiesFailures(t *testing.T) {
	fake := newAITestServer(t, "version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: fake\n")
	for _, mode := range []string{"credentials", "completion"} {
		resp, body := doJSON(t, http.MethodPost, fake.srv.URL+"/api/ai/test", api.AITestBody{Mode: mode}, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s status = %d, body = %s", mode, resp.StatusCode, body)
		}
		var result api.AITestResultBody
		if err := json.Unmarshal(body, &result); err != nil {
			t.Fatalf("decode result: %v", err)
		}
		if !result.OK || result.Provider != "fake" {
			t.Errorf("%s result = %+v", mode, result)
		}
	}

	const sentinel = "sentinel-opencode-key"
	cases := []struct {
		mode string
		err  error
		code string
		plan string
	}{
		{mode: "credentials", err: &openaicompat.HTTPError{StatusCode: 401, Message: "rejected " + sentinel}, code: "auth_failed"},
		{mode: "credentials", err: &openaicompat.HTTPError{StatusCode: 403}, code: "catalog_scope"},
		{mode: "completion", err: &openaicompat.HTTPError{StatusCode: 403}, code: "entitlement_failed", plan: "go"},
		{mode: "completion", err: &openaicompat.HTTPError{StatusCode: 404}, code: "model_missing", plan: "go"},
		{mode: "completion", err: context.DeadlineExceeded, code: "network_failed", plan: "go"},
	}
	for _, tc := range cases {
		t.Run(tc.mode+"-"+tc.code, func(t *testing.T) {
			ts := newAITestServer(t, "version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: opencode\nai_opencode_plan: go\n", WithAIProviderFactory(func(_ context.Context, cfg aiRuntimeFactoryConfig) (*aiRuntime, error) {
				return &aiRuntime{
					ProviderName:     cfg.Provider,
					Plan:             cfg.Plan,
					Key:              cfg.Key,
					CheckCredentials: func(context.Context) error { return tc.err },
					TestCompletion:   func(context.Context, string) (string, error) { return "", tc.err },
				}, nil
			}))
			if err := ts.store.Set("opencode", sentinel); err != nil {
				t.Fatalf("set key: %v", err)
			}
			resp, body := doJSON(t, http.MethodPost, ts.srv.URL+"/api/ai/test", api.AITestBody{Mode: tc.mode}, nil)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
			}
			var result api.AITestResultBody
			if err := json.Unmarshal(body, &result); err != nil {
				t.Fatalf("decode result: %v", err)
			}
			if result.OK || result.Code != tc.code {
				t.Errorf("result = %+v, want ok=false code=%q", result, tc.code)
			}
			if tc.plan != "" && result.Plan != tc.plan {
				t.Errorf("plan = %q, want %q", result.Plan, tc.plan)
			}
			if result.Detail == "" {
				t.Errorf("result = %+v, want a sanitized detail", result)
			}
			if strings.Contains(string(body), sentinel) {
				t.Errorf("test response leaked the key: %s", body)
			}
		})
	}
}

func TestProbeCompletionAcceptsEmptyText(t *testing.T) {
	detail, err := probeCompletion(context.Background(), func(openaicompat.ChatOptions) (openaicompat.CompletionProbe, error) {
		return openaicompat.CompletionProbe{FinishReason: "length"}, nil
	})
	if err != nil {
		t.Fatalf("probeCompletion: %v", err)
	}
	if !strings.Contains(detail, "no text content") || !strings.Contains(detail, "finish_reason=length") {
		t.Errorf("detail = %q, want the empty-content explanation", detail)
	}
}

func TestConnectionTestRequiresProviderKeyAndMode(t *testing.T) {
	noProvider := newAITestServer(t, "version: 1\nadr_dir: docs/adr\nai_enabled: true\n")
	if resp, _ := doJSON(t, http.MethodPost, noProvider.srv.URL+"/api/ai/test", api.AITestBody{Mode: "credentials"}, nil); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want 422", resp.StatusCode)
	}
	noKey := newAITestServer(t, "version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: opencode\n")
	if resp, _ := doJSON(t, http.MethodPost, noKey.srv.URL+"/api/ai/test", api.AITestBody{Mode: "credentials"}, nil); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want 422", resp.StatusCode)
	}
	fake := newAITestServer(t, "version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: fake\n")
	if resp, _ := doJSON(t, http.MethodPost, fake.srv.URL+"/api/ai/test", api.AITestBody{Mode: "bogus"}, nil); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("bogus mode status = %d, want 422", resp.StatusCode)
	}
}

func TestAIKeyEndpointsRequireAProvider(t *testing.T) {
	ts := newAITestServer(t, "version: 1\nadr_dir: docs/adr\n")
	status, body := getAIKeyStatus(t, &configTestServer{srv: ts.srv, root: ts.root, store: ts.store})
	if status.Provider != "" || status.Configured {
		t.Errorf("status = %+v, want empty provider", status)
	}
	if strings.Contains(string(body), "openrouter") {
		t.Errorf("empty-provider status leaked a default provider: %s", body)
	}
	if resp, _ := doJSON(t, http.MethodPut, ts.srv.URL+"/api/config/ai-key", api.SetAIKeyBody{APIKey: "x"}, nil); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("PUT status = %d, want 422", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodDelete, ts.srv.URL+"/api/config/ai-key", nil, nil); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("DELETE status = %d, want 422", resp.StatusCode)
	}
}

type failingProvider struct{}

func (failingProvider) StreamChat(context.Context, provider.ChatRequest) (provider.Stream, error) {
	return nil, errors.New("stream unavailable")
}

func (failingProvider) CompleteChat(context.Context, string, []provider.Message, bool) (string, provider.Usage, error) {
	return "", provider.Usage{}, errors.New("model rejected the request")
}

func TestSemanticSearchReturnsFallbackReason(t *testing.T) {
	ts := newAITestServer(t, "version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: fake\n", WithAIProviderFactory(func(_ context.Context, cfg aiRuntimeFactoryConfig) (*aiRuntime, error) {
		return &aiRuntime{Provider: failingProvider{}, Embedder: fakeProvider(), ProviderName: cfg.Provider}, nil
	}))
	// One ADR so the corpus is non-empty.
	if err := os.MkdirAll(filepath.Join(ts.root, "docs", "adr"), 0o755); err != nil {
		t.Fatalf("create ADR dir: %v", err)
	}
	if _, err := ts.handler.repo.Create(&adr.ADR{
		Frontmatter: adr.Frontmatter{ID: "88888888-8888-4888-8888-888888888888", Status: "accepted", Date: "2026-01-01"},
		Title:       "Storage decision",
		Body:        "## Context\n\nUse SQLite.\n",
	}); err != nil {
		t.Fatalf("create ADR: %v", err)
	}

	resp, body := getURL(t, ts.srv.URL+"/api/ai/search?q=storage")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("search status = %d, body = %s", resp.StatusCode, body)
	}
	var result api.SearchADRsBody
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("decode search: %v", err)
	}
	if !result.Fallback || !strings.Contains(result.FallbackReason, "rerank model failed") {
		t.Errorf("search = %+v, want a fallback with the rerank reason", result)
	}
}

func TestAIKeyCanBeStoredForStagedProvider(t *testing.T) {
	ts := newAITestServer(t, "version: 1\nadr_dir: docs/adr\n")
	resp, body := doJSON(t, http.MethodPut, ts.srv.URL+"/api/config/ai-key",
		api.SetAIKeyBody{APIKey: "staged-key", Provider: "opencode"}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT status = %d, body = %s", resp.StatusCode, body)
	}
	status, _ := getAIKeyStatus(t, &configTestServer{srv: ts.srv, root: ts.root, store: ts.store})
	if status.Provider != "" || status.Configured {
		t.Errorf("configured-provider status = %+v, want still unset", status)
	}
	stagedResp, stagedBody := getURL(t, ts.srv.URL+"/api/config/ai-key?provider=opencode")
	if stagedResp.StatusCode != http.StatusOK {
		t.Fatalf("staged GET status = %d, body = %s", stagedResp.StatusCode, stagedBody)
	}
	var staged api.AIKeyStatusBody
	if err := json.Unmarshal(stagedBody, &staged); err != nil {
		t.Fatalf("decode staged status: %v", err)
	}
	if staged.Provider != "opencode" || !staged.Configured {
		t.Errorf("staged status = %+v, want opencode/configured", staged)
	}
	if resp, _ := doJSON(t, http.MethodDelete, ts.srv.URL+"/api/config/ai-key?provider=opencode", nil, nil); resp.StatusCode != http.StatusOK {
		t.Errorf("staged DELETE status = %d", resp.StatusCode)
	}
}

func TestSwitchingProviderKeepsBothKeys(t *testing.T) {
	ts := newAITestServer(t, "version: 1\nadr_dir: docs/adr\nai_provider: openrouter\n")
	if resp, body := doJSON(t, http.MethodPut, ts.srv.URL+"/api/config/ai-key", api.SetAIKeyBody{APIKey: "openrouter-secret"}, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("openrouter PUT status = %d, body = %s", resp.StatusCode, body)
	}
	writeProjectConfig(t, ts.root, "version: 1\nadr_dir: docs/adr\nai_provider: opencode\n")
	if resp, body := doJSON(t, http.MethodPut, ts.srv.URL+"/api/config/ai-key", api.SetAIKeyBody{APIKey: "opencode-secret"}, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("opencode PUT status = %d, body = %s", resp.StatusCode, body)
	}
	if set, err := ts.store.IsSet("openrouter"); err != nil || !set {
		t.Errorf("openrouter key lost: %v, %v", set, err)
	}
	if set, err := ts.store.IsSet("opencode"); err != nil || !set {
		t.Errorf("opencode key lost: %v, %v", set, err)
	}
}

func TestResolveAI_ProjectScopeDoesNotFallBackToGlobal(t *testing.T) {
	var captured aiRuntimeFactoryConfig
	ts := newAITestServer(t, "version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: openrouter\nai_key_scope: project\n",
		WithAIProviderFactory(func(_ context.Context, cfg aiRuntimeFactoryConfig) (*aiRuntime, error) {
			captured = cfg
			return &aiRuntime{ProviderName: cfg.Provider, Plan: cfg.Plan, Key: cfg.Key}, nil
		}))
	if err := ts.store.Set(secrets.GlobalAIKeyAccount("openrouter"), "global-key"); err != nil {
		t.Fatalf("set global key: %v", err)
	}

	if _, err := ts.handler.resolveAI(context.Background(), aiRuntimeOptions{RequireEnabled: true, RequireKey: true}); err == nil {
		t.Fatal("resolveAI used the global key for a project-scoped project")
	}

	projectID, err := config.EnsureProjectID(ts.root)
	if err != nil {
		t.Fatalf("EnsureProjectID: %v", err)
	}
	if err := ts.store.Set(secrets.ProjectAIKeyAccount(projectID, "openrouter"), "project-key"); err != nil {
		t.Fatalf("set project key: %v", err)
	}
	if _, err := ts.handler.resolveAI(context.Background(), aiRuntimeOptions{RequireEnabled: true, RequireKey: true}); err != nil {
		t.Fatalf("resolveAI with project key: %v", err)
	}
	if captured.Key != "project-key" {
		t.Errorf("factory key = %q, want the project key", captured.Key)
	}
}
