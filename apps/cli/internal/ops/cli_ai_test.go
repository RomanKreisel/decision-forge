package ops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/secrets"
)

type staticProvider struct {
	jsonResponse string
	answer       string
	prompts      []string
}

func (p *staticProvider) StreamChat(context.Context, provider.ChatRequest) (provider.Stream, error) {
	return nil, errors.New("streaming is not used in this test")
}

func (p *staticProvider) CompleteChat(_ context.Context, _ string, messages []provider.Message, jsonResponseFormat bool) (string, provider.Usage, error) {
	for _, message := range messages {
		if message.Role == provider.RoleSystem {
			p.prompts = append(p.prompts, message.Content)
		}
	}
	if jsonResponseFormat {
		return p.jsonResponse, provider.Usage{}, nil
	}
	return p.answer, provider.Usage{}, nil
}

func (p *staticProvider) Embeddings(_ context.Context, _ string, inputs []string) ([][]float64, error) {
	vectors := make([][]float64, len(inputs))
	for i := range inputs {
		vectors[i] = []float64{1}
	}
	return vectors, nil
}

func writeFixedADR(t *testing.T, dir, id, title, body string) {
	t.Helper()
	content := fmt.Sprintf("---\nid: %q\nstatus: accepted\ndate: 2026-01-01\ndecision-makers:\n  - name: Example\n    email: example@example.com\n---\n\n# %s\n\n%s\n", id, title, body)
	if err := os.WriteFile(filepath.Join(dir, id+".md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func aiTestOptions(t *testing.T, root string) aiRuntimeFactory {
	return func(context.Context, aiRuntimeFactoryConfig) (*aiRuntime, error) {
		cfg, err := config.Load(root)
		if err != nil {
			return nil, err
		}
		p := &staticProvider{
			jsonResponse: `{"hits":[{"id":"11111111-1111-4111-8111-111111111111","rating":"high"},{"id":"22222222-2222-4222-8222-222222222222","rating":"medium"}]}`,
			answer:       "Use Alpha, which records the chosen approach.",
		}
		return &aiRuntime{Provider: p, Embedder: p, Config: cfg}, nil
	}
}

func TestRunViewJSONAndRawWithoutAI(t *testing.T) {
	root, adrDir := setupProject(t)
	writeFixedADR(t, adrDir, "11111111-1111-4111-8111-111111111111", "Alpha Decision", "Alpha body.")
	env, stdout, _ := fakeEnv(t, root)

	if err := RunView(env, ViewOptions{Prefix: "11111111", Summary: "never", Format: "json"}); err != nil {
		t.Fatalf("RunView json: %v", err)
	}
	var body viewJSON
	if err := json.Unmarshal(stdout.Bytes(), &body); err != nil {
		t.Fatalf("decode view json: %v\n%s", err, stdout.String())
	}
	if body.Title != "Alpha Decision" || strings.TrimSpace(body.Body) != "Alpha body." {
		t.Fatalf("view = %+v", body)
	}

	stdout.Reset()
	if err := RunView(env, ViewOptions{Prefix: "11111111", Summary: "never", Raw: true, Format: "text"}); err != nil {
		t.Fatalf("RunView raw: %v", err)
	}
	if !strings.Contains(stdout.String(), "# Alpha Decision") || strings.Contains(stdout.String(), "id:") {
		t.Fatalf("raw view = %q", stdout.String())
	}
}

func TestRunViewSummaryUsesFakePreview(t *testing.T) {
	root, adrDir := setupProject(t)
	writeFixedADR(t, adrDir, "11111111-1111-4111-8111-111111111111", "Alpha Decision", "Alpha body.")
	writeProjectAISettings(t, root, "version: 1\nai_enabled: true\nai_provider: fake\nai_chat_model: chat\nai_summary_model: summary\nai_embedding_model: embed\n")
	env, stdout, _ := fakeEnv(t, root)

	if err := RunView(env, ViewOptions{
		Prefix: "11111111", Summary: "auto", Format: "text",
		Store: secrets.NewMemoryStore(), runtimeFunc: aiTestOptions(t, root),
	}); err != nil {
		t.Fatalf("RunView summary: %v", err)
	}
	if !strings.Contains(stdout.String(), "Use Alpha") {
		t.Fatalf("view summary = %q", stdout.String())
	}
}

func TestAIStatusReportsSidecarCoverage(t *testing.T) {
	root, adrDir := setupProject(t)
	writeFixedADR(t, adrDir, "11111111-1111-4111-8111-111111111111", "Alpha Decision", "Alpha body.")
	writeProjectAISettings(t, root, "version: 1\nai_enabled: true\nai_provider: fake\nai_chat_model: chat\nai_summary_model: summary\nai_search_model: search\nai_embedding_model: embed\n")
	env, stdout, _ := fakeEnv(t, root)

	if err := RunAIStatus(env, AIStatusOptions{Store: secrets.NewMemoryStore()}); err != nil {
		t.Fatalf("RunAIStatus: %v", err)
	}
	out := stdout.String()
	for _, want := range []string{
		"Summary sidecars: 0/1 up to date (0.0%)",
		"Embedding sidecars: 0/1 up to date (0.0%)",
		"Sidecars: 0/2 up to date (0.0%)",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("status output missing %q:\n%s", want, out)
		}
	}

	stdout.Reset()
	if err := RunAIStatus(env, AIStatusOptions{Format: "json", Store: secrets.NewMemoryStore()}); err != nil {
		t.Fatalf("RunAIStatus json: %v", err)
	}
	var report struct {
		SummarySidecars struct {
			Total int `json:"total"`
		} `json:"summarySidecars"`
		EmbeddingSidecars struct {
			Total int `json:"total"`
		} `json:"embeddingSidecars"`
		Sidecars struct {
			Total int `json:"total"`
		} `json:"sidecars"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("decode status json: %v", err)
	}
	if report.SummarySidecars.Total != 1 || report.EmbeddingSidecars.Total != 1 || report.Sidecars.Total != 2 {
		t.Fatalf("sidecar report = %+v", report)
	}
}

func TestRunSearchKeywordAndSemantic(t *testing.T) {
	root, adrDir := setupProject(t)
	writeFixedADR(t, adrDir, "11111111-1111-4111-8111-111111111111", "Alpha Decision", "The agent loop is owned by the app.")
	writeFixedADR(t, adrDir, "22222222-2222-4222-8222-222222222222", "Beta Decision", "The database is SQLite.")
	writeProjectAISettings(t, root, "version: 1\nai_enabled: true\nai_provider: fake\nai_chat_model: chat\nai_summary_model: summary\nai_search_model: search\nai_embedding_model: embed\nai_search_prompt: rank\nai_search_answer_prompt: answer\n")
	env, stdout, _ := fakeEnv(t, root)

	if err := RunSearch(env, SearchOptions{Query: "agent", Limit: 10, Format: "json"}); err != nil {
		t.Fatalf("keyword search: %v", err)
	}
	var keyword searchJSON
	if err := json.Unmarshal(stdout.Bytes(), &keyword); err != nil {
		t.Fatalf("decode keyword json: %v", err)
	}
	if keyword.Mode != "keyword" || len(keyword.Hits) != 1 || keyword.Hits[0].Title != "Alpha Decision" {
		t.Fatalf("keyword = %+v", keyword)
	}
	if keyword.Hits[0].ShortID != "1" {
		t.Fatalf("keyword short id = %q, want shortest unique prefix 1", keyword.Hits[0].ShortID)
	}

	stdout.Reset()
	if err := RunSearch(env, SearchOptions{
		Query: "Why do we own the agent loop?", Semantic: true, Limit: 10, Format: "text",
		Store: secrets.NewMemoryStore(), runtimeFactory: aiTestOptions(t, root),
	}); err != nil {
		t.Fatalf("semantic search: %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, "Use Alpha") || !strings.Contains(out, "Alpha Decision") {
		t.Fatalf("semantic search output = %q", out)
	}
	if !strings.Contains(out, "\n1  1   Alpha Decision") {
		t.Fatalf("semantic search table did not use shortest unique prefix: %q", out)
	}

	stdout.Reset()
	if err := RunSearch(env, SearchOptions{
		Query: "Why do we own the agent loop?", Semantic: true, Limit: 10, Format: "json",
		Store: secrets.NewMemoryStore(), runtimeFactory: aiTestOptions(t, root),
	}); err != nil {
		t.Fatalf("semantic search json: %v", err)
	}
	var semantic searchJSON
	if err := json.Unmarshal(stdout.Bytes(), &semantic); err != nil {
		t.Fatalf("decode semantic json: %v", err)
	}
	if len(semantic.Hits) == 0 || semantic.Hits[0].ShortID != "1" {
		t.Fatalf("semantic short id = %+v, want shortest unique prefix 1", semantic.Hits)
	}
}

func TestResolveAIForProjectUsesInjectedRuntime(t *testing.T) {
	root, _ := setupProject(t)
	writeProjectAISettings(t, root, "version: 1\nai_enabled: true\nai_provider: fake\nai_chat_model: chat\nai_summary_model: summary\nai_search_model: search\nai_embedding_model: embed\n")
	rt, err := resolveAIForProject(context.Background(), root, secrets.NewMemoryStore(), aiTestOptions(t, root), nil, aiRuntimeOptions{RequireEnabled: true, RequireKey: true})
	if err != nil {
		t.Fatalf("resolveAIForProject: %v", err)
	}
	if rt.Provider == nil || rt.Config == nil || !rt.Config.AIEnabled {
		t.Fatalf("runtime = %+v", rt)
	}
}

func TestRunAIRefreshRejectsInvalidThreads(t *testing.T) {
	root, _ := setupProject(t)
	env, _, _ := fakeEnv(t, root)
	if err := RunAIRefresh(env, AIRefreshOptions{Threads: -1}); err == nil {
		t.Fatal("RunAIRefresh accepted negative --threads")
	}
}

func TestRunAIRefreshDryRunReportsWithoutRuntime(t *testing.T) {
	root, adrDir := setupProject(t)
	writeFixedADR(t, adrDir, "11111111-1111-4111-8111-111111111111", "Alpha Decision", "Alpha body.")
	writeProjectAISettings(t, root, "version: 1\nai_enabled: true\nai_provider: fake\nai_summary_model: summary\nai_embedding_model: embed\n")
	env, stdout, _ := fakeEnv(t, root)

	if err := RunAIRefresh(env, AIRefreshOptions{Only: "embeddings", DryRun: true, Format: "text"}); err != nil {
		t.Fatalf("RunAIRefresh dry-run: %v", err)
	}
	if !strings.Contains(stdout.String(), "Would refresh embeddings") {
		t.Fatalf("dry-run output = %q", stdout.String())
	}
}

func TestRunSemanticSearchUsesConfiguredPrompts(t *testing.T) {
	root, adrDir := setupProject(t)
	writeFixedADR(t, adrDir, "11111111-1111-4111-8111-111111111111", "Alpha Decision", "The agent loop is owned by the app.")
	writeProjectAISettings(t, root, "version: 1\nai_enabled: true\nai_provider: fake\nai_chat_model: chat\nai_summary_model: summary\nai_search_model: search\nai_embedding_model: embed\nai_search_prompt: rank-prompt\nai_search_answer_prompt: answer-prompt\n")
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	p := &staticProvider{
		jsonResponse: `{"hits":[{"id":"11111111-1111-4111-8111-111111111111","rating":"high"}]}`,
		answer:       "Use Alpha.",
	}
	rt := &aiRuntime{Provider: p, Embedder: p, Config: cfg}
	if _, err := runSemanticSearch(context.Background(), root, cfg, rt, "agent loop", nil, semanticSearchOptions{ForceAnswer: true}); err != nil {
		t.Fatalf("runSemanticSearch: %v", err)
	}
	if len(p.prompts) != 2 || !strings.Contains(p.prompts[0], "rank-prompt") || !strings.Contains(p.prompts[1], "answer-prompt") {
		t.Fatalf("prompts = %v, want configured rank and answer prompts", p.prompts)
	}
}

func TestRunAIRefreshWritesSidecars(t *testing.T) {
	root, adrDir := setupProject(t)
	writeFixedADR(t, adrDir, "11111111-1111-4111-8111-111111111111", "Alpha Decision", "Alpha body.")
	writeProjectAISettings(t, root, "version: 1\nai_enabled: true\nai_provider: fake\nai_chat_model: chat\nai_summary_model: summary\nai_search_model: search\nai_embedding_model: embed\nai_search_prompt: rank\nai_search_answer_prompt: answer\n")
	env, stdout, stderr := fakeEnv(t, root)
	runtimeFactory := func(context.Context, aiRuntimeFactoryConfig) (*aiRuntime, error) {
		cfg, err := config.Load(root)
		if err != nil {
			return nil, err
		}
		p := &staticProvider{
			jsonResponse: `{"summaries":[{"id":"11111111-1111-4111-8111-111111111111","summary":"Alpha summary.","labels":["alpha"]}]}`,
		}
		return &aiRuntime{Provider: p, Embedder: p, Config: cfg}, nil
	}
	if err := RunAIRefresh(env, AIRefreshOptions{
		Only: "all", Format: "json", Store: secrets.NewMemoryStore(), runtimeFactory: runtimeFactory,
	}); err != nil {
		t.Fatalf("RunAIRefresh: %v", err)
	}
	if !strings.Contains(stdout.String(), `"summaries": 1`) || !strings.Contains(stdout.String(), `"embeddings": 1`) {
		t.Fatalf("refresh output = %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "Summaries:") || !strings.Contains(stderr.String(), "Embeddings:") {
		t.Fatalf("refresh progress = %q", stderr.String())
	}
	for _, dir := range []string{".summaries", ".embeddings"} {
		entries, err := os.ReadDir(filepath.Join(adrDir, dir))
		if err != nil || len(entries) == 0 {
			t.Fatalf("%s sidecars = %v, err = %v", dir, entries, err)
		}
	}
	stdout.Reset()
	if err := RunAIStatus(env, AIStatusOptions{Store: secrets.NewMemoryStore()}); err != nil {
		t.Fatalf("RunAIStatus after refresh: %v", err)
	}
	for _, want := range []string{
		"Summary sidecars: 1/1 up to date (100.0%)",
		"Embedding sidecars: 1/1 up to date (100.0%)",
		"Sidecars: 2/2 up to date (100.0%)",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("status after refresh missing %q:\n%s", want, stdout.String())
		}
	}
}

func TestRunAIAskForcesAnswerForNonQuestion(t *testing.T) {
	root, adrDir := setupProject(t)
	writeFixedADR(t, adrDir, "11111111-1111-4111-8111-111111111111", "Alpha Decision", "The agent loop is owned by the app.")
	writeFixedADR(t, adrDir, "22222222-2222-4222-8222-222222222222", "Beta Decision", "The database is SQLite.")
	writeProjectAISettings(t, root, "version: 1\nai_enabled: true\nai_provider: fake\nai_chat_model: chat\nai_summary_model: summary\nai_search_model: search\nai_embedding_model: embed\nai_search_prompt: rank\nai_search_answer_prompt: answer\n")
	env, stdout, _ := fakeEnv(t, root)

	if err := RunAIAsk(env, AIAskOptions{
		Query: "agent loop", Limit: 10, Format: "text",
		Store: secrets.NewMemoryStore(), runtimeFactory: aiTestOptions(t, root),
	}); err != nil {
		t.Fatalf("RunAIAsk: %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, "Use Alpha") {
		t.Fatalf("ai ask did not force an answer for a non-question query: %q", out)
	}
	if !strings.Contains(out, "Alpha Decision") {
		t.Fatalf("ai ask did not list ranked source ADRs: %q", out)
	}
	if !strings.Contains(out, "\n1  1   Alpha Decision") {
		t.Fatalf("ai ask table did not use shortest unique prefix: %q", out)
	}

	stdout.Reset()
	if err := RunAIAsk(env, AIAskOptions{
		Query: "agent loop", Limit: 10, Format: "json",
		Store: secrets.NewMemoryStore(), runtimeFactory: aiTestOptions(t, root),
	}); err != nil {
		t.Fatalf("RunAIAsk json: %v", err)
	}
	var answer searchJSON
	if err := json.Unmarshal(stdout.Bytes(), &answer); err != nil {
		t.Fatalf("decode ai ask json: %v", err)
	}
	if len(answer.Hits) == 0 || answer.Hits[0].ShortID != "1" {
		t.Fatalf("ai ask short id = %+v, want shortest unique prefix 1", answer.Hits)
	}
}
