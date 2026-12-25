package tools

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/adrtemplate"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/websearch"
)

type navNotifier struct {
	events []UIOpenEvent
}

func (n *navNotifier) ChangeApplied(ChangeEvent) {}
func (n *navNotifier) UIOpen(event UIOpenEvent) {
	n.events = append(n.events, event)
}
func (n *navNotifier) AskDirtyTarget(context.Context, string, string) (DirtyDecision, error) {
	return DirtyDecline, nil
}
func (n *navNotifier) AskUser(context.Context, UserQuestion) (UserAnswer, error) {
	return UserAnswer{}, nil
}

func runNavTool(t *testing.T, tool *Tool, args map[string]any) (string, error) {
	t.Helper()
	encoded, err := json.Marshal(args)
	if err != nil {
		t.Fatalf("marshal args: %v", err)
	}
	result, runErr := tool.Run(context.Background(), string(encoded))
	if runErr != nil {
		return "", runErr
	}
	return result.Summary, nil
}

func TestOpenPageToolCoversAllTargetsAndValidation(t *testing.T) {
	notifier := &navNotifier{}
	tool := openPageTool(Deps{Run: RunInfo{Notifier: notifier}})

	for _, tc := range []struct {
		args       map[string]any
		wantTarget string
		wantURL    string
	}{
		{map[string]any{"target": "adr-list"}, "adr-list", "/adrs"},
		{map[string]any{"target": "settings"}, "settings", "/settings"},
		{map[string]any{"target": "new-adr"}, "new-adr", "/adrs/new"},
		{map[string]any{"target": "adr", "adrId": "adr/one"}, "adr", "/adrs/adr%2Fone"},
		{map[string]any{"target": "changes", "change": "change one"}, "changes", "/changes?change=change+one"},
		{map[string]any{"target": "search", "query": "sqlite", "status": "accepted"}, "search", "/?mode=semantic&q=sqlite&status=accepted"},
	} {
		summary, err := runNavTool(t, tool, tc.args)
		if err != nil {
			t.Fatalf("target %v: %v", tc.args["target"], err)
		}
		if summary != "open="+tc.wantTarget {
			t.Errorf("summary = %q, want open=%s", summary, tc.wantTarget)
		}
		last := notifier.events[len(notifier.events)-1]
		if last.URL != tc.wantURL || last.Target != tc.wantTarget {
			t.Errorf("event = %+v, want url %q", last, tc.wantURL)
		}
	}
	if _, err := runNavTool(t, tool, map[string]any{"target": "adr"}); err == nil || !strings.Contains(err.Error(), "adrId is required") {
		t.Fatalf("missing adrId error = %v", err)
	}
	if _, err := runNavTool(t, tool, map[string]any{"target": "unknown"}); err == nil || !strings.Contains(err.Error(), "unknown page target") {
		t.Fatalf("unknown target error = %v", err)
	}
	if _, err := tool.Run(context.Background(), "not-json"); err == nil {
		t.Fatal("invalid arguments were accepted")
	}

	// Without a notifier the tool still returns the navigation result.
	silent := openPageTool(Deps{})
	if _, err := runNavTool(t, silent, map[string]any{"target": "settings"}); err != nil {
		t.Fatalf("silent open_page: %v", err)
	}
}

func TestOpenToolsResolveReferencesAndChangeIDs(t *testing.T) {
	repo, _ := toolRepo(t)
	notifier := &navNotifier{}
	adrTool := openAdrTool(Deps{Repo: func() (*adrstore.FSAdrRepository, error) { return repo, nil }, Run: RunInfo{Notifier: notifier}})
	summary, err := runNavTool(t, adrTool, map[string]any{"reference": "11111111-1111-4111-8111-111111111111"})
	if err != nil || summary != "open=adr" {
		t.Fatalf("open_adr summary = %q, err=%v", summary, err)
	}
	if len(notifier.events) != 1 || notifier.events[0].URL != "/adrs/11111111-1111-4111-8111-111111111111" {
		t.Fatalf("open_adr events = %+v", notifier.events)
	}
	if _, err := runNavTool(t, adrTool, map[string]any{"reference": "missing"}); err == nil {
		t.Fatal("open_adr accepted an unknown reference")
	}

	changeTool := openChangesTool(Deps{Run: RunInfo{Notifier: notifier}})
	if _, err := runNavTool(t, changeTool, map[string]any{}); err != nil {
		t.Fatalf("open_changes: %v", err)
	}
	if _, err := runNavTool(t, changeTool, map[string]any{"changeId": "c 1"}); err != nil {
		t.Fatalf("open_changes with id: %v", err)
	}
	if got := notifier.events[len(notifier.events)-1].URL; got != "/changes?change=c+1" {
		t.Errorf("open_changes URL = %q", got)
	}

	searchTool := openSearchResultsTool(Deps{Run: RunInfo{Notifier: notifier}})
	if _, err := runNavTool(t, searchTool, map[string]any{"query": "storage", "status": "proposed"}); err != nil {
		t.Fatalf("open_search_results: %v", err)
	}
	if _, err := runNavTool(t, searchTool, map[string]any{"query": "   "}); err == nil || !strings.Contains(err.Error(), "query is required") {
		t.Fatalf("open_search_results empty query error = %v", err)
	}
}

func TestReadTemplateAndLintTools(t *testing.T) {
	dir := t.TempDir()
	if err := adrtemplate.WriteDefaultTemplate(dir); err != nil {
		t.Fatal(err)
	}
	templates := adrtemplate.NewStore(dir, []config.TemplateRef{
		{Name: adrtemplate.DefaultTemplateName, Path: adrtemplate.DefaultTemplatePath},
	})
	templateTool := readTemplateTool(Deps{Templates: func() (*adrtemplate.Store, error) { return templates, nil }})
	result, err := templateTool.Run(context.Background(), "{}")
	if err != nil || !strings.Contains(result.Content, "ADR template") {
		t.Fatalf("read_template result = %+v, err=%v", result, err)
	}
	if _, err := templateTool.Run(context.Background(), `{"name":"missing"}`); err == nil {
		t.Fatal("read_template accepted an unknown template")
	}
	noTemplates := readTemplateTool(Deps{})
	if _, err := noTemplates.Run(context.Background(), "{}"); err == nil {
		t.Fatal("read_template succeeded without a template store")
	}

	repo, _ := toolRepo(t)
	// The seeded ADR is valid; add a second ADR with a missing body-link target.
	const brokenID = "22222222-2222-4222-8222-222222222222"
	if _, err := repo.Create(&adr.ADR{
		Frontmatter: adr.Frontmatter{ID: brokenID, Status: "accepted", Date: "2026-01-02", DecisionMakers: []adr.RoleMember{{Name: "Ada", Email: "ada@example.com"}}},
		Title:       "Broken link decision",
		Body:        "See [missing](missing_99999999-9999-4999-8999-999999999999.md).\n",
	}); err != nil {
		t.Fatal(err)
	}
	deps := Deps{
		Repo:   func() (*adrstore.FSAdrRepository, error) { return repo, nil },
		Config: func() (*config.Config, error) { return &config.Config{Labels: []string{"Technology"}}, nil },
	}
	lintOne := lintAdrTool(deps)
	if result, err := lintOne.Run(context.Background(), `{"reference":"11111111-1111-4111-8111-111111111111"}`); err != nil {
		t.Fatalf("lint_adr clean: %v", err)
	} else if !strings.Contains(result.Content, "valid") {
		t.Errorf("clean lint content = %q", result.Content)
	}
	if result, err := lintOne.Run(context.Background(), `{"reference":"22222222-2222-4222-8222-222222222222"}`); err != nil {
		t.Fatalf("lint_adr findings: %v", err)
	} else if !strings.Contains(result.Content, "missing_99999999") && !strings.Contains(result.Summary, "findings") {
		t.Errorf("finding lint result = %+v", result)
	}
	if _, err := lintOne.Run(context.Background(), `{"reference":"missing"}`); err == nil {
		t.Fatal("lint_adr accepted an unknown reference")
	}
	lintAll := lintAllAdrsTool(deps)
	if result, err := lintAll.Run(context.Background(), "{}"); err != nil || !strings.Contains(result.Summary, "findings") {
		t.Fatalf("lint_all findings = %+v, err=%v", result, err)
	}
	cleanRepo := adrstore.NewFSAdrRepository(t.TempDir())
	cleanTool := lintAllAdrsTool(Deps{Repo: func() (*adrstore.FSAdrRepository, error) { return cleanRepo, nil }})
	if result, err := cleanTool.Run(context.Background(), "{}"); err != nil || !strings.Contains(result.Summary, "clean") {
		t.Fatalf("lint_all clean = %+v, err=%v", result, err)
	}
	if _, err := lintAll.Run(context.Background(), `{"unexpected":true}`); err == nil {
		t.Fatal("lint_all accepted unexpected arguments")
	}
}

func TestTimeUUIDAndWebTools(t *testing.T) {
	fixed := time.Date(2026, 5, 6, 7, 8, 9, 0, time.FixedZone("minus", -3*3600-30*60))
	timeTool := currentDatetimeTool(Deps{Now: func() time.Time { return fixed }})
	result, err := timeTool.Run(context.Background(), "{}")
	if err != nil {
		t.Fatalf("current_datetime: %v", err)
	}
	if !strings.Contains(result.Content, "2026-05-06T07:08:09-03:30") {
		t.Errorf("datetime content = %q", result.Content)
	}
	if _, err := timeTool.Run(context.Background(), `{"extra":1}`); err == nil {
		t.Fatal("current_datetime accepted extra arguments")
	}

	uuidTool := generateUUIDTool(Deps{NewUUID: func() string { return "uuid-fixed" }})
	if result, err := uuidTool.Run(context.Background(), ""); err != nil || result.Content != "uuid-fixed" {
		t.Fatalf("generate_uuid = %+v, err=%v", result, err)
	}
	noUUID := generateUUIDTool(Deps{})
	if _, err := noUUID.Run(context.Background(), ""); err == nil {
		t.Fatal("generate_uuid succeeded without a generator")
	}

	web := websearch.NewService(&fakeWebSearch{results: []websearch.Result{{Title: "One", URL: "https://example.com/one", Snippet: "snippet"}}}, nil)
	searchTool := webSearchTool(Deps{Web: web})
	result, err = searchTool.Run(context.Background(), `{"query":"decision"}`)
	if err != nil || !strings.Contains(result.Summary, "1 results") || len(result.Results) != 1 {
		t.Fatalf("web_search result = %+v, err=%v", result, err)
	}
	emptyTool := webSearchTool(Deps{Web: websearch.NewService(&fakeWebSearch{}, nil)})
	if result, err := emptyTool.Run(context.Background(), `{"query":"decision"}`); err != nil || !strings.Contains(result.Summary, "no results") {
		t.Fatalf("empty web_search = %+v, err=%v", result, err)
	}
	failingTool := webSearchTool(Deps{Web: websearch.NewService(&fakeWebSearch{err: errors.New("down")}, nil)})
	if _, err := failingTool.Run(context.Background(), `{"query":"decision"}`); err == nil {
		t.Fatal("web_search did not propagate the provider error")
	}

	fetchTool := webFetchTool(Deps{Web: websearch.NewService(nil, nil)})
	if _, err := fetchTool.Run(context.Background(), `{"url":"https://example.com"}`); err == nil || !strings.Contains(err.Error(), "web fetch failed") {
		t.Fatalf("web_fetch error = %v", err)
	}
}

type fakeWebSearch struct {
	results []websearch.Result
	err     error
}

func (f *fakeWebSearch) Search(context.Context, string) ([]websearch.Result, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.results, nil
}

func TestReadProjectFileAndConfigGuards(t *testing.T) {
	// Exercise decodeArgs/empty and file-read helper branches through the tools.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "notes.md"), []byte("plain notes"), 0o644); err != nil {
		t.Fatal(err)
	}
	reader := readProjectFileTool(Deps{ProjectRoot: func() (string, error) { return dir, nil }})
	if result, err := reader.Run(context.Background(), `{"path":"notes.md"}`); err != nil || !strings.Contains(result.Content, "plain notes") {
		t.Fatalf("read_project_file = %+v, err=%v", result, err)
	}
	if _, err := reader.Run(context.Background(), `{"path":".env"}`); err == nil {
		t.Fatal("read_project_file exposed a secret file")
	}
	if _, err := reader.Run(context.Background(), `{"path":".git/config"}`); err == nil {
		t.Fatal("read_project_file entered a dot directory")
	}
	if _, err := reader.Run(context.Background(), `not-json`); err == nil {
		t.Fatal("read_project_file accepted invalid JSON")
	}
	noRoot := readProjectFileTool(Deps{})
	if _, err := noRoot.Run(context.Background(), `{"path":"notes.md"}`); err == nil {
		t.Fatal("read_project_file succeeded without a project root")
	}
}
