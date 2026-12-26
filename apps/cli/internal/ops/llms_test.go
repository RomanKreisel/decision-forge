package ops

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeLLMSADR(t *testing.T, adrDir, filename, id, title, status, date, labels, body string) {
	t.Helper()
	labelBlock := ""
	if labels != "" {
		labelBlock = "labels:\n" + labels
	}
	content := "---\nid: " + id + "\nstatus: " + status + "\nsupersededBy: \"\"\ndate: " + date +
		"\ndecision-makers:\n  - name: Alice\n    email: alice@example.com\nnotes: \"\"\n" + labelBlock +
		"---\n\n# " + title + "\n\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(adrDir, filename), []byte(content), 0o644); err != nil {
		t.Fatalf("write ADR %s: %v", filename, err)
	}
}

func TestRunLLMSGenerateAndCheck(t *testing.T) {
	root, orgDir := setupProject(t)
	env, stdout, stderr := fakeEnv(t, root)
	const (
		acceptedID   = "11111111-1111-4111-8111-111111111111"
		deprecatedID = "22222222-2222-4222-8222-222222222222"
		proposedID   = "33333333-3333-4333-8333-333333333333"
	)
	writeLLMSADR(t, orgDir, "current_"+acceptedID+".md", acceptedID, "Current", "accepted", "2026-01-03",
		"  - Security\n  - Data\n", "See [Old](old_"+deprecatedID+".md) and [Missing](missing.md).")
	writeLLMSADR(t, orgDir, "old_"+deprecatedID+".md", deprecatedID, "Old", "deprecated", "2026-01-02", "", "Old body.")
	writeLLMSADR(t, orgDir, "draft_"+proposedID+".md", proposedID, "Draft", "proposed", "2026-01-04", "", "Draft body.")

	if err := RunLLMSCheck(env); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("check before generate = %v, want missing error", err)
	}
	if err := RunLLMSGenerate(env); err != nil {
		t.Fatalf("RunLLMSGenerate: %v", err)
	}
	if !strings.Contains(stdout.String(), "Wrote docs/adr/llms.txt") || !strings.Contains(stdout.String(), "read `docs/adr/llms.txt` first") {
		t.Fatalf("stdout = %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), `unresolved body reference "missing.md"`) {
		t.Fatalf("stderr = %q, want unresolved reference warning", stderr.String())
	}
	data, err := os.ReadFile(filepath.Join(orgDir, "llms.txt"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "- [Current](current_"+acceptedID+".md) — 2026-01-03 · Data, Security") ||
		!strings.Contains(text, "- [Old](old_"+deprecatedID+".md) — 2026-01-02") ||
		strings.Contains(text, "Draft") {
		t.Fatalf("llms.txt = \n%s", text)
	}

	stdout.Reset()
	if err := RunLLMSGenerate(env); err != nil {
		t.Fatalf("second RunLLMSGenerate: %v", err)
	}
	if !strings.Contains(stdout.String(), "Unchanged docs/adr/llms.txt") {
		t.Fatalf("second stdout = %q", stdout.String())
	}
	if err := RunLLMSCheck(env); err != nil {
		t.Fatalf("RunLLMSCheck: %v", err)
	}
	if err := os.WriteFile(filepath.Join(orgDir, "llms.txt"), []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RunLLMSCheck(env); err == nil || !strings.Contains(err.Error(), "out of date") {
		t.Fatalf("stale check = %v, want out of date", err)
	}
}

func TestRunLLMSGenerateFailsOnCorpusDiagnostics(t *testing.T) {
	root, orgDir := setupProject(t)
	env, _, _ := fakeEnv(t, root)
	if err := os.WriteFile(filepath.Join(orgDir, "broken.md"), []byte("not an ADR"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RunLLMSGenerate(env); err == nil || !strings.Contains(err.Error(), "broken.md") {
		t.Fatalf("RunLLMSGenerate = %v, want diagnostic error", err)
	}
}
