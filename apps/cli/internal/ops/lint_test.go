package ops

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunLint_CleanProject(t *testing.T) {
	t.Parallel()
	root, orgDir := setupProject(t)
	writeManualADR(t, orgDir, "clean-adr-1", "11111111-1111-4111-8111-111111111111", "Clean ADR 1", "accepted", "2026-06-01")
	writeManualADR(t, orgDir, "clean-adr-2", "22222222-2222-4222-8222-222222222222", "Clean ADR 2", "proposed", "2026-06-02")

	env, stdout, _ := fakeEnv(t, root)

	err := RunLint(env, LintOptions{})
	if err != nil {
		t.Fatalf("RunLint: %v", err)
	}

	want := "2 files checked: 2 OK, 0 Failed\n"
	if stdout.String() != want {
		t.Errorf("output = %q, want %q", stdout.String(), want)
	}
}

func TestRunLint_WithFindings(t *testing.T) {
	t.Parallel()
	root, orgDir := setupProject(t)
	content := "---\nid: \"11111111-1111-4111-8111-111111111111\"\ntitle: \"Bad ADR\"\nstatus: \"draft\"\ndate: 2999-01-01\ndecision-makers:\n  - name: \"\"\n    email: \"bad\"\n\n---\n\nBody.\n"
	os.WriteFile(filepath.Join(orgDir, "bad-adr_11111111-1111-4111-8111-111111111111.md"), []byte(content), 0644)

	env, stdout, stderr := fakeEnv(t, root)

	err := RunLint(env, LintOptions{})
	if err == nil {
		t.Fatal("expected error for project with lint findings")
	}

	if !strings.Contains(stderr.String(), "invalid status") {
		t.Errorf("stderr should contain 'invalid status': %q", stderr.String())
	}

	want := "1 file checked: 0 OK, 1 Failed (5 errors, 1 warning)\n"
	if stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
}

func TestRunLint_DuplicateID(t *testing.T) {
	t.Parallel()
	root, orgDir := setupProject(t)
	writeManualADR(t, orgDir, "dup-1", "11111111-1111-4111-8111-111111111111", "Duplicate 1", "accepted", "2026-06-01")
	writeManualADR(t, orgDir, "dup-2", "11111111-1111-4111-8111-111111111111", "Duplicate 2", "accepted", "2026-06-02")

	env, _, stderr := fakeEnv(t, root)

	err := RunLint(env, LintOptions{})
	if err == nil {
		t.Fatal("expected error for duplicate IDs")
	}

	if !strings.Contains(stderr.String(), "duplicate ID") {
		t.Errorf("stderr should contain 'duplicate ID': %q", stderr.String())
	}
}

func TestRunLint_WarningOnlySeverity(t *testing.T) {
	t.Parallel()
	root, orgDir := setupProject(t)
	file := writeManualADR(t, orgDir, "warning-adr", "11111111-1111-4111-8111-111111111111", "Warning ADR", "accepted", "2026-06-01")
	path := filepath.Join(orgDir, file)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data) + "\nSee [missing](missing_99999999-9999-4999-8999-999999999999.md).\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	env, stdout, _ := fakeEnv(t, root)
	if err := RunLint(env, LintOptions{}); err != nil {
		t.Fatalf("default lint must pass on warnings only: %v", err)
	}
	if !strings.Contains(stdout.String(), "1 warning") {
		t.Fatalf("stdout = %q, want one warning", stdout.String())
	}

	env, _, _ = fakeEnv(t, root)
	err = RunLint(env, LintOptions{Strict: true})
	if err == nil {
		t.Fatal("--strict must fail on warnings")
	}
	if !strings.Contains(err.Error(), "1 issue") {
		t.Fatalf("error = %q, want exactly one counted issue", err.Error())
	}
}

func TestRunLint_EmptyProject(t *testing.T) {
	t.Parallel()
	root, _ := setupProject(t)
	env, stdout, _ := fakeEnv(t, root)

	err := RunLint(env, LintOptions{})
	if err != nil {
		t.Fatalf("RunLint: %v", err)
	}

	want := "0 files checked: 0 OK, 0 Failed\n"
	if stdout.String() != want {
		t.Errorf("output = %q, want %q", stdout.String(), want)
	}
}

func TestRunLint_SingleADR(t *testing.T) {
	t.Parallel()
	root, orgDir := setupProject(t)
	dirtyA := "---\nid: \"aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee\"\ntitle: \"Dirty A\"\nstatus: \"draft\"\ndate: 2999-01-01\ndecision-makers:\n  - name: \"\"\n    email: \"bad\"\n\n---\n\nBody.\n"
	os.WriteFile(filepath.Join(orgDir, "dirty-a_aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee.md"), []byte(dirtyA), 0644)

	dirtyB := "---\nid: \"bbbbbbbb-cccc-4ddd-8eee-ffffffffffff\"\ntitle: \"Dirty B\"\nstatus: \"draft\"\ndate: 2999-02-01\ndecision-makers:\n  - name: \"\"\n    email: \"bad\"\n\n---\n\nBody.\n"
	os.WriteFile(filepath.Join(orgDir, "dirty-b_bbbbbbbb-cccc-4ddd-8eee-ffffffffffff.md"), []byte(dirtyB), 0644)

	env, _, stderr := fakeEnv(t, root)

	_ = RunLint(env, LintOptions{Prefix: "aaaa"})

	if !strings.Contains(stderr.String(), "dirty-a_aaaaaaaa") {
		t.Errorf("stderr should contain findings for ADR A: %q", stderr.String())
	}
	if strings.Contains(stderr.String(), "dirty-b_bbbbbbbb") {
		t.Errorf("stderr should NOT contain findings for ADR B: %q", stderr.String())
	}
}

func TestRunLint_SingleADR_NoMatch(t *testing.T) {
	t.Parallel()
	root, orgDir := setupProject(t)
	writeManualADR(t, orgDir, "valid-adr", "11111111-1111-4111-8111-111111111111", "Valid ADR", "accepted", "2026-06-01")

	env, _, _ := fakeEnv(t, root)

	err := RunLint(env, LintOptions{Prefix: "zzz"})
	if err == nil {
		t.Fatal("expected error for non-matching prefix")
	}
	if !strings.Contains(err.Error(), "no ADR") {
		t.Errorf("error = %q, want 'no ADR'", err.Error())
	}
}

func TestRunLint_ProjectError(t *testing.T) {
	t.Parallel()
	env := Env{
		Stdin:       &bytes.Buffer{},
		Stdout:      &bytes.Buffer{},
		Stderr:      &bytes.Buffer{},
		IsTTY:       func() bool { return false },
		StdoutIsTTY: func() bool { return false },
		StderrIsTTY: func() bool { return false },
		Project: func() (*Project, error) {
			return nil, fmt.Errorf("project not initialized")
		},
	}

	err := RunLint(env, LintOptions{})
	if err == nil {
		t.Fatal("expected error when Project() fails")
	}
	if !strings.Contains(err.Error(), "project not initialized") {
		t.Errorf("error = %q, want to contain 'project not initialized'", err.Error())
	}
}

func TestRunLint_Verbose(t *testing.T) {
	t.Parallel()
	root, orgDir := setupProject(t)
	content := "---\nid: \"11111111-1111-4111-8111-111111111111\"\ntitle: \"Bad ADR\"\nstatus: \"draft\"\ndate: 2999-01-01\ndecision-makers:\n  - name: \"\"\n    email: \"bad\"\n\n---\n\nBody.\n"
	os.WriteFile(filepath.Join(orgDir, "bad-adr_11111111-1111-4111-8111-111111111111.md"), []byte(content), 0644)

	env, _, stderr := fakeEnv(t, root)

	_ = RunLint(env, LintOptions{Verbose: true})

	if !strings.Contains(stderr.String(), "issue(s)") {
		t.Errorf("verbose stderr should contain 'issue(s)': %q", stderr.String())
	}
}

func TestRunLint_SummaryWithFindings(t *testing.T) {
	t.Parallel()
	root, orgDir := setupProject(t)

	writeManualADR(t, orgDir, "clean-adr", "11111111-1111-4111-8111-111111111111", "Clean ADR", "accepted", "2026-06-01")

	content := "---\nid: \"22222222-2222-4222-8222-222222222222\"\ntitle: \"Dirty ADR\"\nstatus: \"draft\"\ndate: 2999-01-01\ndecision-makers:\n  - name: \"\"\n    email: \"bad\"\n\n---\n\nBody.\n"
	os.WriteFile(filepath.Join(orgDir, "dirty-adr_22222222-2222-4222-8222-222222222222.md"), []byte(content), 0644)

	env, stdout, stderr := fakeEnv(t, root)

	err := RunLint(env, LintOptions{})
	if err == nil {
		t.Fatal("expected error for project with lint findings")
	}

	if !strings.Contains(stderr.String(), "invalid status") {
		t.Errorf("stderr should contain findings: %q", stderr.String())
	}

	want := "2 files checked: 1 OK, 1 Failed (5 errors, 1 warning)\n"
	if stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
}

func TestRunLint_SummaryWithDuplicateIDs(t *testing.T) {
	t.Parallel()
	root, orgDir := setupProject(t)
	writeManualADR(t, orgDir, "dup-1", "11111111-1111-4111-8111-111111111111", "Duplicate 1", "accepted", "2026-06-01")
	writeManualADR(t, orgDir, "dup-2", "11111111-1111-4111-8111-111111111111", "Duplicate 2", "accepted", "2026-06-02")

	env, stdout, _ := fakeEnv(t, root)

	err := RunLint(env, LintOptions{})
	if err == nil {
		t.Fatal("expected error for duplicate IDs")
	}

	want := "2 files checked: 1 OK, 1 Failed (1 error, 0 warnings)\n"
	if stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
}
