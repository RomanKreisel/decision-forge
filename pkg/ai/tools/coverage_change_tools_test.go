package tools

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/adrtemplate"
	"github.com/romankreisel/decision-forge/pkg/changes"
	"github.com/romankreisel/decision-forge/pkg/config"
)

type dirtyNotifier struct {
	decision DirtyDecision
	err      error
	calls    int
}

func (n *dirtyNotifier) ChangeApplied(ChangeEvent) {}
func (n *dirtyNotifier) UIOpen(UIOpenEvent)        {}
func (n *dirtyNotifier) AskDirtyTarget(context.Context, string, string) (DirtyDecision, error) {
	n.calls++
	return n.decision, n.err
}
func (n *dirtyNotifier) AskUser(context.Context, UserQuestion) (UserAnswer, error) {
	return UserAnswer{}, nil
}

func editDepsFor(t *testing.T, repo *adrstore.FSAdrRepository, notifier Notifier, dirtyID string) (Deps, *changes.Store) {
	t.Helper()
	root := filepath.Dir(repo.Dir())
	store := changes.NewStore(root)
	counter := 0
	return Deps{
		Repo:        func() (*adrstore.FSAdrRepository, error) { return repo, nil },
		Config:      func() (*config.Config, error) { return nil, nil },
		ProjectRoot: func() (string, error) { return root, nil },
		Changes:     store,
		Targets:     changes.NewRepositoryTargets(repo, nil),
		Run:         RunInfo{Mode: "edit", DirtyADRID: dirtyID, Notifier: notifier},
		NewUUID: func() string {
			counter++
			return "11111111-1111-4111-8111-00000000000" + string(rune('0'+counter))
		},
	}, store
}

func TestDirtyTargetDecisionsRefuseOrRetryWrites(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"
	for _, tc := range []struct {
		name     string
		decision DirtyDecision
		err      error
		want     error
	}{
		{name: "decline", decision: DirtyDecline, want: ErrUnsavedTarget},
		{name: "save", decision: DirtySave, want: ErrTargetSaved},
		{name: "notifier error", err: errors.New("stream closed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, _ := toolRepo(t)
			notifier := &dirtyNotifier{decision: tc.decision, err: tc.err}
			deps, store := editDepsFor(t, repo, notifier, id)
			tool := updateAdrTool(deps)
			_, err := tool.Run(context.Background(), `{"reference":"`+id+`","body":"## Context\n\nNew.\n","summary":"edit"}`)
			if err == nil {
				t.Fatal("update_adr succeeded while the target had unsaved changes")
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if tc.err != nil && !errors.Is(err, tc.err) {
				t.Fatalf("error = %v, want notifier error", err)
			}
			if notifier.calls != 1 {
				t.Fatalf("AskDirtyTarget calls = %d, want 1", notifier.calls)
			}
			groups, listErr := store.ListGroups()
			if listErr != nil || len(groups) != 0 {
				t.Fatalf("groups = %+v, err=%v; refused write should not record a change", groups, listErr)
			}
		})
	}

	// A different dirty ADR does not block the write.
	repo, _ := toolRepo(t)
	notifier := &dirtyNotifier{decision: DirtyDecline}
	deps, _ := editDepsFor(t, repo, notifier, "22222222-2222-4222-8222-222222222222")
	tool := updateAdrTool(deps)
	if result, err := tool.Run(context.Background(), `{"reference":"11111111-1111-4111-8111-111111111111","body":"## Context\n\nNew.\n","summary":"edit"}`); err != nil {
		t.Fatalf("update_adr blocked by another dirty ADR: %v", err)
	} else if !strings.Contains(result.Content, "Applied change group") {
		t.Errorf("result = %q", result.Content)
	}
	if notifier.calls != 0 {
		t.Fatal("dirty notifier was asked about a different ADR")
	}
}

func TestChangeTemplateToolEditsAndCreatesConfiguredTemplates(t *testing.T) {
	root := t.TempDir()
	adrDir := filepath.Join(root, "docs", "adr")
	if err := os.MkdirAll(adrDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := adrtemplate.WriteDefaultTemplate(adrDir); err != nil {
		t.Fatal(err)
	}
	missingPath := filepath.Join(adrDir, "templates", "new.md")
	templates := adrtemplate.NewStore(adrDir, []config.TemplateRef{
		{Name: adrtemplate.DefaultTemplateName, Path: adrtemplate.DefaultTemplatePath},
		{Name: "New template", Path: "templates/new.md"},
	})
	store := changes.NewStore(root)
	notifier := &navNotifier{}
	counter := 0
	deps := Deps{
		Templates: func() (*adrtemplate.Store, error) { return templates, nil },
		Changes:   store,
		Targets:   changes.NewRepositoryTargets(nil, templates),
		Run:       RunInfo{Mode: "edit", Notifier: notifier},
		NewUUID: func() string {
			counter++
			return "33333333-3333-4333-8333-00000000000" + string(rune('0'+counter))
		},
		Now: func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
	}
	tool := changeTemplateTool(deps)

	updatedContent := string(adrtemplate.Content) + "\nExtra note.\n"
	result, err := tool.Run(context.Background(), `{"name":"`+adrtemplate.DefaultTemplateName+`","content":"`+escapeJSON(updatedContent)+`","summary":"update template"}`)
	if err != nil || !strings.Contains(result.Content, "Applied change group") {
		t.Fatalf("update template = %+v, err=%v", result, err)
	}
	got, err := templates.ReadByName("")
	if err != nil || string(got.Content) != updatedContent {
		t.Fatalf("template content = %q, err=%v", got.Content, err)
	}
	groups, err := store.ListGroups()
	if err != nil || len(groups) != 1 || len(groups[0].RecordIDs) != 1 {
		t.Fatalf("template update groups = %+v, err=%v", groups, err)
	}

	// Creating a configured-but-missing template materializes it.
	result, err = tool.Run(context.Background(), `{"name":"New template","content":"# New template\n\nBody.\n","summary":"create template"}`)
	if err != nil || !strings.Contains(result.Content, "create") {
		t.Fatalf("create template = %+v, err=%v", result, err)
	}
	data, err := os.ReadFile(missingPath)
	if err != nil || string(data) != "# New template\n\nBody.\n" {
		t.Fatalf("created template file = %q, err=%v", data, err)
	}
	if len(notifier.events) != 0 {
		t.Fatalf("change template emitted navigation event: %+v", notifier.events)
	}

	if _, err := tool.Run(context.Background(), `{"name":"New template","content":"   ","summary":"empty"}`); err == nil || !strings.Contains(err.Error(), "content is required") {
		t.Fatalf("empty template content error = %v", err)
	}
	if _, err := tool.Run(context.Background(), `{"name":"Missing","content":"Body","summary":"unknown"}`); err == nil || !strings.Contains(err.Error(), "not configured") {
		t.Fatalf("unknown template error = %v", err)
	}
	noStores := changeTemplateTool(Deps{})
	if _, err := noStores.Run(context.Background(), `{"name":"x","content":"body","summary":"s"}`); err == nil || !strings.Contains(err.Error(), "change store is not available") {
		t.Fatalf("missing stores error = %v", err)
	}
	templatesErr := changeTemplateTool(Deps{
		Templates: func() (*adrtemplate.Store, error) { return nil, errors.New("store down") },
		Changes:   store,
		Targets:   changes.NewRepositoryTargets(nil, templates),
	})
	if _, err := templatesErr.Run(context.Background(), `{"name":"x","content":"body","summary":"s"}`); err == nil || !strings.Contains(err.Error(), "store down") {
		t.Fatalf("template dep error = %v", err)
	}
}

func escapeJSON(value string) string {
	replacer := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "\\n", "\r", "\\r", "\t", "\\t")
	return replacer.Replace(value)
}
