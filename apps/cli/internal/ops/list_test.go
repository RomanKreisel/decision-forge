package ops

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunList_MultipleADRs(t *testing.T) {
	t.Parallel()
	root, orgDir := setupProject(t)
	createTestADR(t, orgDir, "First ADR")
	createTestADR(t, orgDir, "Second ADR")
	createTestADR(t, orgDir, "Third ADR")

	env, stdout, _ := fakeEnv(t, root)
	env.IsTTY = func() bool { return false }

	err := RunList(env, ListOptions{Format: "table"})
	if err != nil {
		t.Fatalf("RunList: %v", err)
	}

	output := stdout.String()
	if !strings.Contains(output, "First ADR") {
		t.Errorf("output missing 'First ADR': %s", output)
	}
	if !strings.Contains(output, "Second ADR") {
		t.Errorf("output missing 'Second ADR': %s", output)
	}
	if !strings.Contains(output, "Third ADR") {
		t.Errorf("output missing 'Third ADR': %s", output)
	}
}

func TestRunList_StatusFilter(t *testing.T) {
	t.Parallel()
	root, orgDir := setupProject(t)
	writeManualADR(t, orgDir, "accepted-adr", "11111111-1111-4111-8111-111111111111", "Accepted ADR", "accepted", "2026-06-01")
	writeManualADR(t, orgDir, "proposed-adr", "22222222-2222-4222-8222-222222222222", "Proposed ADR", "proposed", "2026-06-02")

	env, stdout, _ := fakeEnv(t, root)
	env.IsTTY = func() bool { return false }

	err := RunList(env, ListOptions{Status: "accepted", Format: "table"})
	if err != nil {
		t.Fatalf("RunList: %v", err)
	}

	output := stdout.String()
	if !strings.Contains(output, "Accepted ADR") {
		t.Errorf("output missing 'Accepted ADR': %s", output)
	}
	if strings.Contains(output, "Proposed ADR") {
		t.Errorf("output should not contain 'Proposed ADR': %s", output)
	}
}

func TestRunList_QueryFilter(t *testing.T) {
	t.Parallel()
	root, orgDir := setupProject(t)
	writeManualADR(t, orgDir, "angular-adr", "11111111-1111-4111-8111-111111111111", "Angular Frontend Decision", "accepted", "2026-06-01")
	writeManualADR(t, orgDir, "go-adr", "22222222-2222-4222-8222-222222222222", "Go Backend Decision", "accepted", "2026-06-02")

	env, stdout, _ := fakeEnv(t, root)
	env.IsTTY = func() bool { return false }

	err := RunList(env, ListOptions{Query: "angular", Format: "table"})
	if err != nil {
		t.Fatalf("RunList: %v", err)
	}

	output := stdout.String()
	if !strings.Contains(output, "Angular Frontend Decision") {
		t.Errorf("output missing 'Angular Frontend Decision': %s", output)
	}
	if strings.Contains(output, "Go Backend Decision") {
		t.Errorf("output should not contain 'Go Backend Decision': %s", output)
	}
}

func TestRunList_NoADRs(t *testing.T) {
	t.Parallel()
	root, _ := setupProject(t)
	env, stdout, _ := fakeEnv(t, root)

	err := RunList(env, ListOptions{Format: "table"})
	if err != nil {
		t.Fatalf("RunList: %v", err)
	}

	if !strings.Contains(stdout.String(), "No ADRs found") {
		t.Errorf("output = %q, want 'No ADRs found'", stdout.String())
	}
}

func TestRunList_LintColumn_Valid(t *testing.T) {
	t.Parallel()
	root, orgDir := setupProject(t)
	writeManualADR(t, orgDir, "clean-adr", "11111111-1111-4111-8111-111111111111", "Clean ADR", "accepted", "2026-06-01")

	env, stdout, _ := fakeEnv(t, root)
	env.IsTTY = func() bool { return false }

	err := RunList(env, ListOptions{Format: "table"})
	if err != nil {
		t.Fatalf("RunList: %v", err)
	}

	output := stdout.String()
	if !strings.Contains(output, "LINT") {
		t.Errorf("output missing LINT header: %s", output)
	}
	if !strings.Contains(output, "valid") {
		t.Errorf("output missing 'valid': %s", output)
	}
}

func TestRunList_LintColumn_Invalid(t *testing.T) {
	t.Parallel()
	root, orgDir := setupProject(t)
	content := "---\nid: \"11111111-1111-4111-8111-111111111111\"\ntitle: \"Dirty ADR\"\nstatus: \"draft\"\ndate: 2999-01-01\ndecision-makers:\n  - name: \"\"\n    email: \"bad\"\n\n---\n\nBody.\n"
	os.WriteFile(filepath.Join(orgDir, "dirty-adr_11111111-1111-4111-8111-111111111111.md"), []byte(content), 0644)

	env, stdout, _ := fakeEnv(t, root)
	env.IsTTY = func() bool { return false }

	err := RunList(env, ListOptions{Format: "table"})
	if err != nil {
		t.Fatalf("RunList: %v", err)
	}

	if !strings.Contains(stdout.String(), "invalid") {
		t.Errorf("output missing 'invalid': %s", stdout.String())
	}
}

func TestRunList_JSON(t *testing.T) {
	t.Parallel()
	root, orgDir := setupProject(t)
	writeManualADR(t, orgDir, "json-adr", "11111111-1111-4111-8111-111111111111", "JSON ADR", "accepted", "2026-06-01")

	env, stdout, _ := fakeEnv(t, root)

	err := RunList(env, ListOptions{Format: "json"})
	if err != nil {
		t.Fatalf("RunList: %v", err)
	}

	if !strings.Contains(stdout.String(), "JSON ADR") {
		t.Errorf("JSON output missing 'JSON ADR': %s", stdout.String())
	}
}

func TestRunList_YAML(t *testing.T) {
	t.Parallel()
	root, orgDir := setupProject(t)
	writeManualADR(t, orgDir, "yaml-adr", "11111111-1111-4111-8111-111111111111", "YAML ADR", "accepted", "2026-06-01")

	env, stdout, _ := fakeEnv(t, root)

	err := RunList(env, ListOptions{Format: "yaml"})
	if err != nil {
		t.Fatalf("RunList: %v", err)
	}

	if !strings.Contains(stdout.String(), "YAML ADR") {
		t.Errorf("YAML output missing 'YAML ADR': %s", stdout.String())
	}
}

func TestRunList_UnknownFormat(t *testing.T) {
	t.Parallel()
	root, _ := setupProject(t)
	env, _, _ := fakeEnv(t, root)

	err := RunList(env, ListOptions{Format: "xml"})
	if err == nil {
		t.Fatal("expected error for unknown format")
	}
	if !strings.Contains(err.Error(), "unknown format") {
		t.Errorf("error = %q, want 'unknown format'", err.Error())
	}
}
