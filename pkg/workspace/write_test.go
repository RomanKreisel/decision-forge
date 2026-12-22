package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/changes"
	"github.com/romankreisel/decision-forge/pkg/uistate"
)

func newTestService(t *testing.T) (*Service, string) {
	t.Helper()
	root := t.TempDir()
	adrDir := filepath.Join(root, "docs", "adr")
	if err := os.MkdirAll(adrDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return Open(root, adrDir), adrDir
}

func createADR(t *testing.T, svc *Service, id, title, body string) {
	t.Helper()
	_, err := svc.Repo().Create(&adr.ADR{
		Frontmatter: adr.Frontmatter{ID: id, Status: "proposed", Date: "2026-11-18"},
		Title:       title,
		Body:        body,
	})
	if err != nil {
		t.Fatalf("Create %s: %v", title, err)
	}
}

func TestRename_RewritesReferences(t *testing.T) {
	svc, adrDir := newTestService(t)
	createADR(t, svc, "11111111-1111-4111-8111-111111111111", "Old Title", "## Context\n\nBody.\n")
	createADR(t, svc, "22222222-2222-4222-8222-222222222222", "Other", "See [old](old-title_11111111-1111-4111-8111-111111111111.md).\n")

	a, etag, err := svc.Repo().GetByUUID("11111111-1111-4111-8111-111111111111")
	if err != nil {
		t.Fatal(err)
	}
	renamed := &adr.ADR{
		Frontmatter: a.Frontmatter,
		Title:       "New Title",
		Body:        a.Body,
	}
	if _, _, err := svc.Repo().Update("11111111-1111-4111-8111-111111111111", renamed, etag); err != nil {
		t.Fatalf("Update: %v", err)
	}

	// Update is content-only: the file keeps its name until the fixer runs.
	if _, err := os.Stat(filepath.Join(adrDir, "old-title_11111111-1111-4111-8111-111111111111.md")); err != nil {
		t.Errorf("old file should still exist before the fixer: %v", err)
	}
	if _, err := svc.Repo().FixCorpus(adr.FixOptions{}); err != nil {
		t.Fatalf("FixCorpus: %v", err)
	}

	if _, err := os.Stat(filepath.Join(adrDir, "old-title_11111111-1111-4111-8111-111111111111.md")); !os.IsNotExist(err) {
		t.Errorf("old file still exists")
	}
	if _, err := os.Stat(filepath.Join(adrDir, "new-title_11111111-1111-4111-8111-111111111111.md")); err != nil {
		t.Errorf("new file missing: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(adrDir, "other_22222222-2222-4222-8222-222222222222.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "new-title_11111111-1111-4111-8111-111111111111.md") {
		t.Errorf("inbound reference not rewritten:\n%s", data)
	}
}

func TestRename_CompensatesWhenTheOldFileCannotBeRemoved(t *testing.T) {
	if !canLockFiles() {
		t.Skip("delete cannot be blocked on this platform")
	}
	svc, adrDir := newTestService(t)
	createADR(t, svc, "11111111-1111-4111-8111-111111111111", "Old Title", "## Context\n\nBody.\n")
	a, etag, err := svc.Repo().GetByUUID("11111111-1111-4111-8111-111111111111")
	if err != nil {
		t.Fatal(err)
	}

	oldPath := filepath.Join(adrDir, "old-title_11111111-1111-4111-8111-111111111111.md")

	renamed := &adr.ADR{Frontmatter: a.Frontmatter, Title: "New Title", Body: a.Body}
	if _, _, updateErr := svc.Repo().Update("11111111-1111-4111-8111-111111111111", renamed, etag); updateErr != nil {
		t.Fatalf("content-only update: %v", updateErr)
	}

	// Holding the old file open without delete sharing makes the fixer's
	// removal fail and asserts the compensating delete of the new file.
	release := lockFileWithoutDelete(t, oldPath)
	t.Cleanup(release)

	// The fixer owns the rename: it writes the new file, then fails to remove
	// the locked old file and compensates by deleting the new one again.
	_, fixErr := svc.Repo().FixCorpus(adr.FixOptions{})
	if fixErr == nil {
		t.Fatal("expected the fixer rename to fail while the old file is locked")
	}

	newPath := filepath.Join(adrDir, "new-title_11111111-1111-4111-8111-111111111111.md")
	if _, err := os.Stat(newPath); !os.IsNotExist(err) {
		t.Errorf("failed rename left the new file behind")
	}
	if _, err := os.Stat(oldPath); err != nil {
		t.Errorf("failed rename lost the old file: %v", err)
	}
}

func TestService_CleanupScopes(t *testing.T) {
	svc, adrDir := newTestService(t)
	createADR(t, svc, "11111111-1111-4111-8111-111111111111", "Kept", "Body.\n")

	cacheDir := filepath.Join(adrDir, ".embeddings")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cacheFile := filepath.Join(cacheDir, "first_11111111-1111-4111-8111-111111111111.embedding.json")
	if err := os.WriteFile(cacheFile, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	orphanDir := filepath.Join(adrDir, "attachments")
	if err := os.MkdirAll(orphanDir, 0o755); err != nil {
		t.Fatal(err)
	}
	orphan := filepath.Join(orphanDir, "diagram_33333333-3333-4333-8333-333333333333.png")
	if err := os.WriteFile(orphan, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}

	status, err := svc.Status()
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	counts := map[string]int{}
	for _, scope := range status.Scopes {
		counts[scope.Scope] = scope.Count
	}
	if counts[ScopeCache] != 1 || counts[ScopeOrphans] != 1 {
		t.Fatalf("status counts = %v, want one cache and one orphan", counts)
	}
	if _, err := svc.Cleanup(CleanupRequest{Scopes: []string{ScopeCache, ScopeOrphans}}); err == nil {
		t.Error("destructive cleanup without confirmation must fail")
	}

	result, err := svc.Cleanup(CleanupRequest{Scopes: []string{ScopeCache, ScopeOrphans}, Confirm: true})
	if err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if len(result.Results) != 2 {
		t.Errorf("results = %+v", result.Results)
	}
	if _, err := os.Stat(cacheFile); !os.IsNotExist(err) {
		t.Errorf("cache file still exists")
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Errorf("orphan still exists")
	}
	if _, err := os.Stat(filepath.Join(adrDir, "kept_11111111-1111-4111-8111-111111111111.md")); err != nil {
		t.Errorf("cleanup touched an ADR file: %v", err)
	}
}

// TestService_CleanupChatState covers the transcript + undo-store scope: it
// refuses while a change is pending, settles it as kept with Force, and never
// touches the UI preference file.
func TestService_CleanupChatState(t *testing.T) {
	svc, adrDir := newTestService(t)
	createADR(t, svc, "11111111-1111-4111-8111-111111111111", "Kept", "Body.\n")
	root := svc.ProjectRoot()

	chatDir := filepath.Join(root, ".decision-forge", "chat")
	if err := os.MkdirAll(chatDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(chatDir, "transcript.jsonl"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".decision-forge"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".decision-forge", "config.yml"),
		[]byte("version: 1\nadr_dir: docs/adr\nproject_id: 11111111-1111-4111-8111-111111111111\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	uiState, err := uistate.Path(root)
	if err != nil {
		t.Fatalf("ui state path: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(uiState), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(uiState, []byte("theme: dark\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	store := changes.NewStore(root)
	ref := changes.TargetRef{Target: changes.TargetADR, ADRUUID: "11111111-1111-4111-8111-111111111111", Path: "kept.md"}
	if err := store.AppendRecord(changes.Record{
		ID: "pending", ChainID: changes.ChainID(ref), Operation: changes.OpUpdate,
		Target: changes.TargetADR, Path: "kept.md", ADRUUID: ref.ADRUUID,
		PreContent: "a\n", PostContent: "b\n",
		Blocks: []changes.Block{{ID: "b", OldText: "a\n", NewText: "b\n", State: changes.BlockPending}},
	}); err != nil {
		t.Fatalf("AppendRecord: %v", err)
	}

	dry, err := svc.Cleanup(CleanupRequest{Scopes: []string{ScopeChatState}, DryRun: true})
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if len(dry.Results) != 1 || dry.Results[0].Deleted < 2 {
		t.Fatalf("dry-run results = %+v, want the transcript and store files", dry.Results)
	}
	if _, err := os.Stat(filepath.Join(chatDir, "transcript.jsonl")); err != nil {
		t.Fatalf("dry-run deleted the transcript: %v", err)
	}

	if _, err := svc.Cleanup(CleanupRequest{Scopes: []string{ScopeChatState}, Confirm: true}); !errors.Is(err, ErrPendingChanges) {
		t.Fatalf("cleanup error = %v, want ErrPendingChanges", err)
	}
	if _, err := os.Stat(filepath.Join(chatDir, "transcript.jsonl")); err != nil {
		t.Fatalf("refused cleanup deleted the transcript: %v", err)
	}

	result, err := svc.Cleanup(CleanupRequest{Scopes: []string{ScopeChatState}, Confirm: true, Force: true})
	if err != nil {
		t.Fatalf("forced cleanup: %v", err)
	}
	if len(result.Results) != 1 || result.Results[0].Settled != 1 {
		t.Fatalf("results = %+v, want one settled change", result.Results)
	}
	if _, err := os.Stat(chatDir); !os.IsNotExist(err) {
		t.Errorf("chat state still exists")
	}
	if _, err := os.Stat(uiState); err != nil {
		t.Errorf("chat-state cleanup touched ui-state.yml: %v", err)
	}
	if _, err := os.Stat(filepath.Join(adrDir, "kept_11111111-1111-4111-8111-111111111111.md")); err != nil {
		t.Errorf("chat-state cleanup touched an ADR: %v", err)
	}
}
