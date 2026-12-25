package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	"github.com/romankreisel/decision-forge/pkg/config"
)

type fakeSummarizer struct {
	summaries map[string]AdrSummary
	err       error
}

func (f *fakeSummarizer) Summarize(context.Context) (map[string]AdrSummary, error) {
	return f.summaries, f.err
}

func writeListADR(t *testing.T, dir, id, title, date, body string) {
	t.Helper()
	writeListADRLabels(t, dir, id, title, date, body, nil)
}

func writeListADRLabels(t *testing.T, dir, id, title, date, body string, labels []string) {
	t.Helper()
	filename := fmt.Sprintf("%s_%s.md", strings.ToLower(strings.ReplaceAll(title, " ", "-")), id)
	content := fmt.Sprintf("---\nid: %q\nstatus: accepted\ndate: %s\ndecision-makers:\n  - name: Example\n    email: example@example.com\n", id, date)
	if len(labels) > 0 {
		content += "labels:\n"
		for _, label := range labels {
			content += "  - " + label + "\n"
		}
	}
	content += fmt.Sprintf("\n---\n\n# %s\n\n%s\n", title, body)
	if err := os.WriteFile(filepath.Join(dir, filename), []byte(content), 0o644); err != nil {
		t.Fatalf("write ADR: %v", err)
	}
}

func listTool(t *testing.T, dir string, summarizer AdrSummarizer) *Tool {
	t.Helper()
	registry := NewRegistry(Deps{
		Repo:       func() (*adrstore.FSAdrRepository, error) { return adrstore.NewFSAdrRepository(dir), nil },
		Summarizer: summarizer,
	})
	tool, ok := registry.Get(Namespace + "list_adrs")
	if !ok {
		t.Fatal("list_adrs tool is not registered")
	}
	concrete, ok := tool.(*Tool)
	if !ok {
		t.Fatalf("unexpected tool type %T", tool)
	}
	return concrete
}

func TestReadConfigShowsTemplatePathBase(t *testing.T) {
	registry := NewRegistry(Deps{
		Config: func() (*config.Config, error) {
			return &config.Config{
				AdrDir: "docs/adr",
				Templates: []config.TemplateRef{{
					Name: "Default ADR template",
					Path: "templates/adr-template.md",
				}},
			}, nil
		},
	})
	tool, ok := registry.Get(Namespace + "read_config")
	if !ok {
		t.Fatal("read_config tool is not registered")
	}
	result, err := tool.Run(context.Background(), "{}")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	var body struct {
		Templates []struct {
			Path        string `json:"path"`
			PathBase    string `json:"pathBase"`
			ProjectPath string `json:"projectPath"`
		} `json:"templates"`
	}
	if err := json.Unmarshal([]byte(result.Content), &body); err != nil {
		t.Fatalf("decode read_config: %v\n%s", err, result.Content)
	}
	if len(body.Templates) != 1 {
		t.Fatalf("templates = %+v, want one", body.Templates)
	}
	got := body.Templates[0]
	if got.PathBase != "adrDir" {
		t.Errorf("pathBase = %q, want adrDir", got.PathBase)
	}
	if got.ProjectPath != "docs/adr/templates/adr-template.md" {
		t.Errorf("projectPath = %q, want docs/adr/templates/adr-template.md", got.ProjectPath)
	}
}

func TestReadConfigExposesPlanAndEffectiveModels(t *testing.T) {
	registry := NewRegistry(Deps{
		Config: func() (*config.Config, error) {
			return &config.Config{
				AdrDir: "docs/adr",
				AISettings: config.AISettings{
					AIProvider:     config.ProviderOpenCode,
					AIOpenCodePlan: config.OpenCodePlanPayg,
					AIChatModel:    "custom/chat",
				},
			}, nil
		},
	})
	tool, ok := registry.Get(Namespace + "read_config")
	if !ok {
		t.Fatal("read_config tool is not registered")
	}
	result, err := tool.Run(context.Background(), "{}")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(result.Content), &body); err != nil {
		t.Fatalf("decode read_config: %v\n%s", err, result.Content)
	}
	if body["aiProvider"] != "opencode" || body["aiOpencodePlan"] != "payg" {
		t.Errorf("provider/plan = %v/%v", body["aiProvider"], body["aiOpencodePlan"])
	}
	if body["aiChatModel"] != "custom/chat" || body["aiSummaryModel"] != "gpt-6-luna" || body["aiSearchModel"] != "gpt-6-luna" || body["aiEmbeddingModel"] != "text-embedding-3-small" {
		t.Errorf("effective models = chat %v, summary %v, search %v, embedding %v", body["aiChatModel"], body["aiSummaryModel"], body["aiSearchModel"], body["aiEmbeddingModel"])
	}
}

func TestListAdrsIncludesSummariesAndLabels(t *testing.T) {
	dir := t.TempDir()
	firstID := "00000000-0000-4000-8000-000000000001"
	secondID := "00000000-0000-4000-8000-000000000002"
	writeListADRLabels(t, dir, firstID, "First Decision", "2026-01-01", "Use SQLite.", []string{"Data"})
	writeListADRLabels(t, dir, secondID, "Second Decision", "2026-02-01", "Use Go.", []string{"Technology"})
	tool := listTool(t, dir, &fakeSummarizer{summaries: map[string]AdrSummary{
		firstID:  {Summary: "Stores decisions in SQLite."},
		secondID: {Summary: "Implements the service in Go."},
	}})

	result, err := tool.Run(context.Background(), `{"aiEnrich":true}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, want := range []string{
		"ADR listing (reference | title | status | date | labels | summary):",
		"labels: Data | Stores decisions in SQLite.",
		"labels: Technology | Implements the service in Go.",
	} {
		if !strings.Contains(result.Content, want) {
			t.Errorf("content missing %q:\n%s", want, result.Content)
		}
	}
	if !strings.Contains(result.Summary, "2 with AI summaries") {
		t.Errorf("summary = %q, want enrichment count", result.Summary)
	}
	// Newest ADR first, independent of enrichment.
	if strings.Index(result.Content, "Second Decision") > strings.Index(result.Content, "First Decision") {
		t.Errorf("rows are not sorted by date:\n%s", result.Content)
	}
}

type budgetCheckingSummarizer struct {
	allowed int
	denied  int
}

func (s *budgetCheckingSummarizer) Summarize(ctx context.Context) (map[string]AdrSummary, error) {
	for i := 0; i < 20; i++ {
		if provider.AllowCompletionCall(ctx) {
			s.allowed++
		} else {
			s.denied++
		}
	}
	return map[string]AdrSummary{}, nil
}

func TestListAdrsEnrichmentBoundsProviderCalls(t *testing.T) {
	dir := t.TempDir()
	writeListADR(t, dir, "00000000-0000-4000-8000-000000000001", "Decision", "2026-01-01", "Body.")
	summarizer := &budgetCheckingSummarizer{}
	if _, err := listTool(t, dir, summarizer).Run(context.Background(), `{"aiEnrich":true}`); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if summarizer.allowed != listSummaryProviderCallBudget {
		t.Fatalf("allowed completion calls = %d, want the list enrichment budget %d", summarizer.allowed, listSummaryProviderCallBudget)
	}
	if summarizer.denied == 0 {
		t.Fatal("enrichment context had no completion budget")
	}
}

func TestListAdrsUsesPartialSummariesWhenEnrichmentFails(t *testing.T) {
	dir := t.TempDir()
	firstID := "00000000-0000-4000-8000-000000000001"
	secondID := "00000000-0000-4000-8000-000000000002"
	writeListADRLabels(t, dir, firstID, "Cached Decision", "2026-01-01", "Cached.", []string{"Data"})
	writeListADR(t, dir, secondID, "Uncached Decision", "2026-02-01", "Uncached.")
	tool := listTool(t, dir, &fakeSummarizer{
		summaries: map[string]AdrSummary{firstID: {Summary: "Cached summary."}},
		err:       errors.New("provider down"),
	})

	result, err := tool.Run(context.Background(), `{"aiEnrich":true}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(result.Content, "labels: Data | Cached summary.") {
		t.Errorf("partial cached summary missing:\n%s", result.Content)
	}
	if !strings.Contains(result.Content, "labels: - | -") {
		t.Errorf("uncached row has no explicit placeholder:\n%s", result.Content)
	}
}

func TestListAdrsWithoutSummarizerKeepsPlainRows(t *testing.T) {
	dir := t.TempDir()
	id := "00000000-0000-4000-8000-000000000001"
	writeListADR(t, dir, id, "Plain Decision", "2026-01-01", "Body.")
	result, err := listTool(t, dir, nil).Run(context.Background(), "{}")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(result.Content, "labels: -") {
		t.Errorf("plain listing is missing the frontmatter label column:\n%s", result.Content)
	}
	if strings.Contains(result.Content, "| summary") {
		t.Errorf("plain listing gained a summary column:\n%s", result.Content)
	}
	if !strings.Contains(result.Content, "Plain Decision") {
		t.Errorf("plain listing lost its row:\n%s", result.Content)
	}
}

func TestKeywordSearchFindsLiteralMatches(t *testing.T) {
	dir := t.TempDir()
	id := "11111111-1111-4111-8111-111111111111"
	writeListADR(t, dir, id, "Storage decision", "2026-01-01", "We use SQLite for local storage.")
	registry := NewRegistry(Deps{
		Repo: func() (*adrstore.FSAdrRepository, error) { return adrstore.NewFSAdrRepository(dir), nil },
	})
	raw, ok := registry.Get(Namespace + "search_adrs_keyword")
	if !ok {
		t.Fatal("search_adrs_keyword is not registered")
	}
	tool := raw.(*Tool)
	result, err := tool.Run(context.Background(), `{"query":"sqlite"}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(result.Content, "Storage decision") || !strings.Contains(result.Content, "SQLite") {
		t.Errorf("keyword result missing the matching ADR:\n%s", result.Content)
	}
	if !strings.Contains(result.Content, "body:") {
		t.Errorf("keyword result missing a location:\n%s", result.Content)
	}
	none, err := tool.Run(context.Background(), `{"query":"not-present"}`)
	if err != nil {
		t.Fatalf("Run no-match: %v", err)
	}
	if !strings.Contains(none.Content, "No literal matches") {
		t.Errorf("no-match result = %q", none.Content)
	}
}

func TestListAdrsIncludesShortReferenceIds(t *testing.T) {
	dir := t.TempDir()
	firstID := "11111111-1111-4111-8111-111111111111"
	secondID := "22222222-2222-4222-8222-222222222222"
	writeListADR(t, dir, firstID, "First Decision", "2026-01-01", "See [Second](second-decision_"+secondID+".md).")
	writeListADR(t, dir, secondID, "Second Decision", "2026-02-01", "See [First](first-decision_"+firstID+".md).")
	tool := listTool(t, dir, nil)
	result, err := tool.Run(context.Background(), `{"includeReferences":true}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, want := range []string{
		"ADR listing (reference | title | status | date | labels | references):",
		"labels: -",
		"links=2",
		"backlinks=2",
	} {
		if !strings.Contains(result.Content, want) {
			t.Errorf("reference listing missing %q:\n%s", want, result.Content)
		}
	}
	if strings.Contains(result.Content, "| summary") {
		t.Errorf("reference-only listing unexpectedly included AI summaries:\n%s", result.Content)
	}
}

func TestReadProjectFileCapsLargeFiles(t *testing.T) {
	root := t.TempDir()
	content := strings.Repeat("x", FileCap+5_000)
	if err := os.WriteFile(filepath.Join(root, "large.md"), []byte(content), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	registry := NewRegistry(Deps{
		ProjectRoot: func() (string, error) { return root, nil },
	})
	tool, ok := registry.Get(Namespace + "read_project_file")
	if !ok {
		t.Fatal("read_project_file tool is not registered")
	}
	result, err := tool.Run(context.Background(), `{"path":"large.md"}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.HasPrefix(result.Content, content[:FileCap]) {
		t.Errorf("result does not start with the capped file prefix")
	}
	if !strings.Contains(result.Content, "[truncated:") {
		t.Errorf("large file result has no truncation notice:\n%s", result.Content[len(result.Content)-120:])
	}
	if len(result.Content) > FileCap+200 {
		t.Errorf("large file result = %d chars, want about %d", len(result.Content), FileCap)
	}
}

func TestReadAdrToolCarriesTheTargetMetadata(t *testing.T) {
	repo, _ := toolRepo(t)
	registry := NewRegistry(Deps{Repo: func() (*adrstore.FSAdrRepository, error) { return repo, nil }})
	tool, ok := registry.Get(Namespace + "read_adr")
	if !ok {
		t.Fatal("read_adr tool is not registered")
	}
	result, err := tool.Run(context.Background(), `{"reference":"11111111-1111-4111-8111-111111111111"}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result.Target == nil || result.Target.Kind != "read" || result.Target.Title != "Existing" || result.Target.Reference == "" {
		t.Errorf("target = %+v, want the read ADR metadata", result.Target)
	}
}
