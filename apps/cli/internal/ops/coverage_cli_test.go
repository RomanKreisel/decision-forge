package ops

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/config"
)

func createCLIADR(t *testing.T, env Env, id, title, status, body string) {
	t.Helper()
	proj, err := env.Project()
	if err != nil {
		t.Fatalf("Project: %v", err)
	}
	if _, err := proj.Repo.Create(&adr.ADR{
		Frontmatter: adr.Frontmatter{
			ID: id, Status: status, Date: "2026-01-02",
			DecisionMakers: []adr.RoleMember{{Name: "Ada", Email: "ada@example.com"}},
		},
		Title: title,
		Body:  body,
	}); err != nil {
		t.Fatalf("create ADR %s: %v", title, err)
	}
}

func TestRunCleanupCLIInventoryDryRunConfirmAndDelete(t *testing.T) {
	root, _ := setupProject(t)
	env, stdout, _ := fakeEnv(t, root)
	proj, err := env.Project()
	if err != nil {
		t.Fatal(err)
	}
	adrDir := proj.AdrDir
	if err := os.MkdirAll(filepath.Join(adrDir, ".embeddings"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(adrDir, ".embeddings", "cache.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(adrDir, "attachments"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(adrDir, "attachments", "legacy.png"), []byte("legacy"), 0o644); err != nil {
		t.Fatal(err)
	}
	chatDir := filepath.Join(root, ".decision-forge", "chat")
	if err := os.MkdirAll(chatDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(chatDir, "transcript.jsonl"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := RunCleanup(env, CleanupOptions{}); err != nil {
		t.Fatalf("inventory cleanup: %v", err)
	}
	if !strings.Contains(stdout.String(), "Nothing was deleted.") || !strings.Contains(stdout.String(), "Scope") {
		t.Fatalf("inventory output = %q", stdout.String())
	}
	stdout.Reset()
	if err := RunCleanup(env, CleanupOptions{DryRun: true, Cache: true, Orphans: true}); err != nil {
		t.Fatalf("dry-run cleanup: %v", err)
	}
	if !strings.Contains(stdout.String(), "would delete") {
		t.Fatalf("dry-run output = %q", stdout.String())
	}
	if err := RunCleanup(env, CleanupOptions{Cache: true}); err == nil || !strings.Contains(err.Error(), "confirmation required") {
		t.Fatalf("non-TTY cleanup error = %v", err)
	}

	// Interactive decline and confirm.
	interactive, interactiveOut, _ := fakeEnvWithStdin(t, root, "no\n")
	interactive.StdoutIsTTY = func() bool { return true }
	if err := RunCleanup(interactive, CleanupOptions{Cache: true}); err != nil {
		t.Fatalf("declined cleanup: %v", err)
	}
	if !strings.Contains(interactiveOut.String(), "Aborted; nothing was deleted.") {
		t.Fatalf("declined output = %q", interactiveOut.String())
	}
	interactiveYes, _, _ := fakeEnvWithStdin(t, root, "yes\n")
	interactiveYes.StdoutIsTTY = func() bool { return true }
	if err := RunCleanup(interactiveYes, CleanupOptions{All: true}); err != nil {
		t.Fatalf("confirmed cleanup: %v", err)
	}
	if _, err := os.Stat(filepath.Join(adrDir, "attachments", "legacy.png")); !os.IsNotExist(err) {
		t.Fatalf("cleanup left the orphan: %v", err)
	}
	if _, err := os.Stat(chatDir); !os.IsNotExist(err) {
		t.Fatalf("cleanup left chat state: %v", err)
	}

	if got := formatBytes(512); got != "512 B" {
		t.Errorf("formatBytes(512) = %q", got)
	}
	if got := formatBytes(2 * 1024); got != "2.0 KiB" {
		t.Errorf("formatBytes(2KiB) = %q", got)
	}
}

func TestRunLabelCLISetApplyAndSuggestErrors(t *testing.T) {
	root, _ := setupProject(t)
	env, stdout, stderr := fakeEnv(t, root)
	const id = "11111111-1111-4111-8111-111111111111"
	createCLIADR(t, env, id, "Label decision", "accepted", "## Context\n\nUse SQLite for storage.\n")
	proj, err := env.Project()
	if err != nil {
		t.Fatal(err)
	}

	if err := RunLabelSet(env, LabelSetOptions{Prefix: id[:8], Labels: []string{" Data ", "Technology"}}); err != nil {
		t.Fatalf("RunLabelSet: %v", err)
	}
	if !strings.Contains(stdout.String(), "labels =") || !strings.Contains(stdout.String(), "Data") || !strings.Contains(stdout.String(), "Technology") {
		t.Fatalf("set output = %q", stdout.String())
	}
	updated, _, err := proj.Repo.GetByUUID(id)
	if err != nil || len(updated.Frontmatter.Labels) != 2 || updated.Frontmatter.Labels[0] != "Data" {
		t.Fatalf("stored labels = %+v, err=%v", updated, err)
	}
	if err := RunLabelSet(env, LabelSetOptions{Prefix: id[:8]}); err == nil || !strings.Contains(err.Error(), "provide --label") {
		t.Fatalf("empty label set error = %v", err)
	}
	if err := RunLabelSet(env, LabelSetOptions{Prefix: id[:8], Labels: []string{"Unknown"}}); err == nil || !strings.Contains(err.Error(), "not defined") {
		t.Fatalf("unknown label error = %v", err)
	}
	if err := RunLabelSet(env, LabelSetOptions{Prefix: id[:8], Labels: []string{"Data", "Data"}}); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("duplicate label error = %v", err)
	}
	stdout.Reset()
	if err := RunLabelSet(env, LabelSetOptions{Prefix: id[:8], Clear: true}); err != nil {
		t.Fatalf("clear labels: %v", err)
	}
	if !strings.Contains(stdout.String(), "labels cleared") {
		t.Fatalf("clear output = %q", stdout.String())
	}

	// Apply dry-run and deterministic heuristic.
	stdout.Reset()
	if err := RunLabelApply(env, LabelApplyOptions{Prefix: id[:8], Heuristic: true, DryRun: true, JSON: true}); err != nil {
		t.Fatalf("dry-run label apply: %v", err)
	}
	var results []labelApplyResult
	if err := json.Unmarshal(stdout.Bytes(), &results); err != nil || len(results) != 1 || results[0].Applied {
		t.Fatalf("dry-run results = %s (err %v)", stdout.String(), err)
	}
	stdout.Reset()
	if err := RunLabelApply(env, LabelApplyOptions{All: true, Labels: []string{"Data"}, Heuristic: true}); err != nil {
		t.Fatalf("explicit label apply: %v", err)
	}
	if !strings.Contains(stdout.String(), "applied Data") {
		t.Fatalf("apply output = %q", stdout.String())
	}
	stdout.Reset()
	if err := RunLabelApply(env, LabelApplyOptions{All: true, Labels: []string{"Data"}}); err != nil {
		t.Fatalf("unchanged label apply: %v", err)
	}
	if !strings.Contains(stdout.String(), "unchanged") {
		t.Fatalf("unchanged output = %q", stdout.String())
	}
	stderr.Reset()
	if err := RunLabelApply(env, LabelApplyOptions{All: true, Heuristic: true}); err != nil {
		t.Fatalf("heuristic apply: %v", err)
	}
	if !strings.Contains(stdout.String(), "applied") && !strings.Contains(stdout.String(), "unchanged") {
		t.Fatalf("heuristic output = %q", stdout.String())
	}
	if err := RunLabelApply(env, LabelApplyOptions{}); err == nil || !strings.Contains(err.Error(), "provide a UUID prefix") {
		t.Fatalf("missing target error = %v", err)
	}
	if err := RunLabelApply(env, LabelApplyOptions{Prefix: "missing"}); err == nil {
		t.Fatal("label apply accepted an unknown prefix")
	}
	if err := RunLabelSuggest(env, LabelSuggestOptions{Prefix: id[:8]}); err == nil || !strings.Contains(err.Error(), "AI is unavailable") {
		t.Fatalf("label suggest without AI = %v", err)
	}
	stderr.Reset()
	if err := RunLabelApply(env, LabelApplyOptions{Prefix: id[:8]}); err != nil {
		t.Fatalf("label apply without AI returned error: %v", err)
	}
	if !strings.Contains(stderr.String(), "AI is unavailable") {
		t.Fatalf("label apply without AI stderr = %q", stderr.String())
	}
}

func TestRunExportCLIDryRunValidationAndForce(t *testing.T) {
	root, _ := setupProject(t)
	env, stdout, stderr := fakeEnv(t, root)
	const acceptedID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	createCLIADR(t, env, acceptedID, "Accepted Export", "accepted", "## Context\n\nBody.\n")
	outDir := filepath.Join(t.TempDir(), "site")

	if err := RunExport(context.Background(), env, ExportOptions{Summaries: "off"}); err == nil || !strings.Contains(err.Error(), "--out is required") {
		t.Fatalf("missing out error = %v", err)
	}
	if err := RunExport(context.Background(), env, ExportOptions{Out: filepath.Join(root, "docs", "adr"), Summaries: "off"}); err == nil {
		t.Fatal("export accepted an output inside the ADR directory")
	}
	if err := RunExport(context.Background(), env, ExportOptions{Out: outDir, Summaries: "bogus"}); err == nil {
		t.Fatal("export accepted an invalid summaries mode")
	}
	if err := RunExport(context.Background(), env, ExportOptions{Out: outDir, Summaries: "off", Only: true}); err == nil || !strings.Contains(err.Error(), "--only requires") {
		t.Fatalf("only without include error = %v", err)
	}
	if err := RunExport(context.Background(), env, ExportOptions{Out: outDir, Summaries: "off", Include: []string{"missing"}}); err == nil || !strings.Contains(err.Error(), "resolve") {
		t.Fatalf("bad include error = %v", err)
	}
	if err := RunExport(context.Background(), env, ExportOptions{Out: outDir, Summaries: "off", Exclude: []string{"missing"}}); err == nil || !strings.Contains(err.Error(), "resolve") {
		t.Fatalf("bad exclude error = %v", err)
	}

	if err := RunExport(context.Background(), env, ExportOptions{Out: outDir, Summaries: "off", DryRun: true, JSON: false}); err != nil {
		t.Fatalf("dry-run export: %v", err)
	}
	if !strings.Contains(stdout.String(), "Export plan:") {
		t.Fatalf("dry-run output = %q", stdout.String())
	}
	stdout.Reset()
	if err := RunExport(context.Background(), env, ExportOptions{Out: outDir, Summaries: "off", DryRun: true, JSON: true, Only: true, Include: []string{acceptedID}}); err != nil {
		t.Fatalf("json dry-run export: %v", err)
	}
	if !strings.Contains(stdout.String(), `"Included"`) {
		t.Fatalf("json dry-run output = %q", stdout.String())
	}

	stderr.Reset()
	if err := RunExport(context.Background(), env, ExportOptions{Out: outDir, Summaries: "off"}); err != nil {
		t.Fatalf("export run: %v", err)
	}
	if !strings.Contains(stderr.String(), "WARNING") || !strings.Contains(stdout.String(), "Exported 1 ADR(s)") {
		t.Fatalf("export output stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	// Exporting again without --force fails; --force replaces the managed copy.
	if err := RunExport(context.Background(), env, ExportOptions{Out: outDir, Summaries: "off"}); err == nil {
		t.Fatal("export overwrote a non-empty directory without --force")
	}
	if err := RunExport(context.Background(), env, ExportOptions{Out: outDir, Summaries: "off", Force: true}); err != nil {
		t.Fatalf("force export: %v", err)
	}
	// --force refuses a directory that is not a managed export.
	unmanaged := t.TempDir()
	if err := os.WriteFile(filepath.Join(unmanaged, "other.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RunExport(context.Background(), env, ExportOptions{Out: unmanaged, Summaries: "off", Force: true}); err == nil || !strings.Contains(err.Error(), "managed export") {
		t.Fatalf("unmanaged force error = %v", err)
	}
}

// TestShortestUniquePrefixAcceptedByCLIInputs guards every CLI input that
// takes an ADR identifier. The shortest unique prefix (one character here) is
// what list/view/search print, so it must work wherever a UUID is accepted.
func TestShortestUniquePrefixAcceptedByCLIInputs(t *testing.T) {
	root, orgDir := setupProject(t)
	const alphaID = "11111111-1111-4111-8111-111111111111"
	const betaID = "22222222-2222-4222-8222-222222222222"
	writeManualADR(t, orgDir, "alpha", alphaID, "Alpha Input", "accepted", "2026-06-01")
	writeManualADR(t, orgDir, "beta", betaID, "Beta Input", "accepted", "2026-06-02")
	env, stdout, _ := fakeEnv(t, root)

	stdout.Reset()
	if err := RunList(env, ListOptions{Format: "json"}); err != nil {
		t.Fatalf("RunList: %v", err)
	}
	var summaries []adr.ADRSummary
	if err := json.Unmarshal(stdout.Bytes(), &summaries); err != nil {
		t.Fatalf("decode list json: %v", err)
	}
	short := map[string]string{}
	for _, s := range summaries {
		short[s.UUID] = s.ShortID
	}
	if short[alphaID] != "1" || short[betaID] != "2" {
		t.Fatalf("short IDs = %v, want 1 and 2", short)
	}

	if err := RunView(env, ViewOptions{Prefix: "1", Summary: "never", Raw: true}); err != nil {
		t.Fatalf("RunView short id: %v", err)
	}
	if err := RunLint(env, LintOptions{Prefix: "1"}); err != nil {
		t.Fatalf("RunLint short id: %v", err)
	}

	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "true")
	if err := RunEdit(env, EditOptions{Prefix: "1", NoLint: true}); err != nil {
		t.Fatalf("RunEdit short id: %v", err)
	}

	stdout.Reset()
	if err := RunLabelSet(env, LabelSetOptions{Prefix: "1", Labels: []string{"Data"}}); err != nil {
		t.Fatalf("RunLabelSet short id: %v", err)
	}
	stdout.Reset()
	if err := RunLabelApply(env, LabelApplyOptions{Prefix: "1", Heuristic: true, DryRun: true, JSON: true}); err != nil {
		t.Fatalf("RunLabelApply short id: %v", err)
	}
	if err := RunLabelSuggest(env, LabelSuggestOptions{Prefix: "1"}); err == nil || !strings.Contains(err.Error(), "AI is unavailable") {
		t.Fatalf("RunLabelSuggest short id = %v, want target resolved then AI unavailable", err)
	}

	outDir := filepath.Join(t.TempDir(), "site")
	stdout.Reset()
	if err := RunExport(context.Background(), env, ExportOptions{
		Out: outDir, Summaries: "off", DryRun: true, Only: true, Include: []string{"1"},
	}); err != nil {
		t.Fatalf("RunExport --include short id: %v", err)
	}
	if !strings.Contains(stdout.String(), "Alpha Input") || strings.Contains(stdout.String(), "Beta Input") {
		t.Fatalf("RunExport --include output = %q", stdout.String())
	}
	stdout.Reset()
	if err := RunExport(context.Background(), env, ExportOptions{
		Out: outDir, Summaries: "off", DryRun: true, Exclude: []string{"2"},
	}); err != nil {
		t.Fatalf("RunExport --exclude short id: %v", err)
	}
	if !strings.Contains(stdout.String(), "Alpha Input") || strings.Contains(stdout.String(), "Beta Input") {
		t.Fatalf("RunExport --exclude output = %q", stdout.String())
	}
}

func TestExportSummaryHelpers(t *testing.T) {
	if summaryUsedLabel(true) != "AI-generated" || summaryUsedLabel(false) != "off" {
		t.Fatal("summaryUsedLabel values are wrong")
	}
	root, _ := setupProject(t)
	env, _, _ := fakeEnv(t, root)
	createCLIADR(t, env, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "Ref target", "accepted", "## Context\n\nBody.\n")
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	proj := &Project{Root: root, AdrDir: cfg.AdrDirAbs(root), Config: cfg, Repo: adrstore.NewFSAdrRepository(cfg.AdrDirAbs(root))}
	refs, err := resolveExportRefs(proj, []string{"", "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"})
	if err != nil || len(refs) != 1 || refs[0] != "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa" {
		t.Fatalf("resolveExportRefs = %v, %v", refs, err)
	}
}
