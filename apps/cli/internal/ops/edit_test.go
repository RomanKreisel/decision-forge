package ops

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunEdit_UniquePrefix(t *testing.T) {
	_, orgDir := setupProject(t)
	writeManualADR(t, orgDir, "edit-test", "8a0de2ea-df9c-42b1-9d8f-a018989b425f", "Edit Test ADR", "accepted", "2026-06-01")

	var capturedCmd *exec.Cmd
	env := Env{
		Stdin:  &strings.Reader{},
		Stdout: &strings.Builder{},
		Stderr: &strings.Builder{},
		EditorRunner: func(c *exec.Cmd) error {
			capturedCmd = c
			return nil
		},
		IsTTY:       func() bool { return false },
		StdoutIsTTY: func() bool { return false },
		StderrIsTTY: func() bool { return false },
		Project:     projectFor(orgDir),
	}

	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "true")

	err := RunEdit(env, EditOptions{Prefix: "8a"})
	if err != nil {
		t.Fatalf("RunEdit: %v", err)
	}

	if capturedCmd == nil {
		t.Fatal("editor was not invoked")
	}

	expectedPath := filepath.Join(orgDir, "edit-test-adr_8a0de2ea-df9c-42b1-9d8f-a018989b425f.md")
	lastArg := capturedCmd.Args[len(capturedCmd.Args)-1]
	if lastArg != expectedPath {
		t.Errorf("last arg = %q, want %q", lastArg, expectedPath)
	}
}

func TestRunEdit_AmbiguousPrefix(t *testing.T) {
	root, orgDir := setupProject(t)
	writeManualADR(t, orgDir, "adr-a", "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b", "ADR A", "accepted", "2026-06-01")
	writeManualADR(t, orgDir, "adr-b", "1ca8b748-a82e-4a23-8366-1e787956989d", "ADR B", "accepted", "2026-06-02")

	env, _, _ := fakeEnv(t, root)
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "true")

	err := RunEdit(env, EditOptions{Prefix: "1"})
	if err == nil {
		t.Fatal("expected error for ambiguous prefix")
	}
	if !strings.Contains(err.Error(), "ambiguous") {
		t.Errorf("error = %q, want 'ambiguous'", err.Error())
	}
}

func TestRunEdit_NoMatch(t *testing.T) {
	root, orgDir := setupProject(t)
	writeManualADR(t, orgDir, "test-adr", "11111111-1111-4111-8111-111111111111", "Test ADR", "accepted", "2026-06-01")

	env, _, _ := fakeEnv(t, root)
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "true")

	err := RunEdit(env, EditOptions{Prefix: "zzz"})
	if err == nil {
		t.Fatal("expected error for non-matching prefix")
	}
	if !strings.Contains(err.Error(), "no ADR") {
		t.Errorf("error = %q, want 'no ADR'", err.Error())
	}
}

func TestRunEdit_NoEditorSet(t *testing.T) {
	root, orgDir := setupProject(t)
	writeManualADR(t, orgDir, "no-editor", "11111111-1111-4111-8111-111111111111", "No Editor ADR", "accepted", "2026-06-01")

	env, _, _ := fakeEnv(t, root)
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "")

	err := RunEdit(env, EditOptions{Prefix: "11"})
	if err == nil {
		t.Fatal("expected error when no editor is set")
	}
	if !strings.Contains(err.Error(), "$EDITOR") && !strings.Contains(err.Error(), "$VISUAL") {
		t.Errorf("error = %q, want mention of $EDITOR or $VISUAL", err.Error())
	}
}

func TestRunEdit_EditorError(t *testing.T) {
	root, orgDir := setupProject(t)
	writeManualADR(t, orgDir, "editor-error", "11111111-1111-4111-8111-111111111111", "Editor Error ADR", "accepted", "2026-06-01")

	env, _, _ := fakeEnv(t, root)
	env.EditorRunner = func(c *exec.Cmd) error {
		return &exec.ExitError{}
	}
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "true")

	err := RunEdit(env, EditOptions{Prefix: "11"})
	if err == nil {
		t.Fatal("expected error when editor fails")
	}
}

func TestRunEdit_NoLintFlag(t *testing.T) {
	_, orgDir := setupProject(t)
	writeManualADR(t, orgDir, "no-lint-adr", "11111111-1111-4111-8111-111111111111", "No Lint ADR", "accepted", "2026-06-01")

	stderrBuf := &strings.Builder{}
	env := Env{
		Stdin:        &strings.Reader{},
		Stdout:       &strings.Builder{},
		Stderr:       stderrBuf,
		EditorRunner: func(c *exec.Cmd) error { return nil },
		IsTTY:        func() bool { return false },
		StdoutIsTTY:  func() bool { return false },
		StderrIsTTY:  func() bool { return false },
		Project:      projectFor(orgDir),
	}

	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "true")

	err := RunEdit(env, EditOptions{Prefix: "11", NoLint: true})
	if err != nil {
		t.Fatalf("RunEdit: %v", err)
	}

	if stderrBuf.Len() != 0 {
		t.Errorf("stderr should be empty with --no-lint, got: %s", stderrBuf.String())
	}
}

func TestRunEdit_AutoLint_OnlyEditedADR(t *testing.T) {
	_, orgDir := setupProject(t)

	dirtyContent := "---\nid: \"aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee\"\ntitle: \"Dirty Other\"\nstatus: \"draft\"\ndate: 2999-01-01\ndecision-makers:\n  - name: \"\"\n    email: \"bad\"\n\n---\n\nBody.\n"
	os.WriteFile(filepath.Join(orgDir, "dirty-other_aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee.md"), []byte(dirtyContent), 0644)
	writeManualADR(t, orgDir, "clean-edit", "11111111-1111-4111-8111-111111111111", "Clean Edit", "accepted", "2026-06-01")

	stderrBuf := &strings.Builder{}
	env := Env{
		Stdin:        &strings.Reader{},
		Stdout:       &strings.Builder{},
		Stderr:       stderrBuf,
		EditorRunner: func(c *exec.Cmd) error { return nil },
		IsTTY:        func() bool { return false },
		StdoutIsTTY:  func() bool { return false },
		StderrIsTTY:  func() bool { return false },
		Project:      projectFor(orgDir),
	}

	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "true")

	err := RunEdit(env, EditOptions{Prefix: "11"})
	if err != nil {
		t.Fatalf("RunEdit: %v", err)
	}

	if strings.Contains(stderrBuf.String(), "dirty-other") {
		t.Errorf("stderr should not contain findings for non-edited dirty ADR: %s", stderrBuf.String())
	}
}
