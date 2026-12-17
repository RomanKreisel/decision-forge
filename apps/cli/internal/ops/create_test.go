package ops

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunCreate_FlagMode(t *testing.T) {
	t.Parallel()
	root, orgDir := setupProject(t)
	env, stdout, _ := fakeEnv(t, root)

	err := RunCreate(env, CreateOptions{
		Title:    "Test ADR via Flags",
		Template: "Default ADR template",
		NoEdit:   true,
	})
	if err != nil {
		t.Fatalf("RunCreate: %v", err)
	}

	if !strings.Contains(stdout.String(), "Created ADR:") {
		t.Errorf("output = %q, want 'Created ADR:'", stdout.String())
	}

	entries, _ := os.ReadDir(orgDir)
	found := false
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "test-adr-via-flags_") {
			found = true
		}
	}
	if !found {
		t.Error("created ADR file not found")
	}
}

func TestRunCreate_NonTTYError(t *testing.T) {
	t.Parallel()
	root, _ := setupProject(t)
	env, _, _ := fakeEnv(t, root)

	err := RunCreate(env, CreateOptions{})
	if err == nil {
		t.Fatal("expected error for non-TTY interactive mode")
	}
	if !strings.Contains(err.Error(), "interactive mode requires a TTY") {
		t.Errorf("error = %q, want 'interactive mode requires a TTY'", err.Error())
	}
}

func TestRunCreate_SingleTemplateAutoSelect(t *testing.T) {
	t.Parallel()
	root, orgDir := setupProject(t)
	env, stdout, _ := fakeEnvWithStdin(t, root, "Auto-Selected Template ADR\n")

	err := RunCreate(env, CreateOptions{NoEdit: true})
	if err != nil {
		t.Fatalf("RunCreate: %v", err)
	}

	if !strings.Contains(stdout.String(), "Created ADR:") {
		t.Errorf("output = %q, want 'Created ADR:'", stdout.String())
	}

	entries, _ := os.ReadDir(orgDir)
	found := false
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "auto-selected-template-adr_") {
			found = true
		}
	}
	if !found {
		t.Error("auto-selected template ADR not found")
	}
}

func TestRunCreate_TemplateNotFound(t *testing.T) {
	t.Parallel()
	root, _ := setupProject(t)
	env, _, _ := fakeEnv(t, root)

	err := RunCreate(env, CreateOptions{
		Title:    "Test",
		Template: "Non-existent Template",
	})
	if err == nil {
		t.Fatal("expected error for non-existent template")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("error = %q, want 'not found'", err.Error())
	}
}

func TestRunCreate_OpensEditor(t *testing.T) {
	root, _ := setupProject(t)
	orgDir := filepath.Join(root, "docs", "adr")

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

	err := RunCreate(env, CreateOptions{
		Title:    "Editor Test ADR",
		Template: "Default ADR template",
		NoLint:   true,
	})
	if err != nil {
		t.Fatalf("RunCreate: %v", err)
	}

	if capturedCmd == nil {
		t.Fatal("editor was not invoked")
	}
	lastArg := capturedCmd.Args[len(capturedCmd.Args)-1]
	if !strings.HasSuffix(lastArg, ".md") {
		t.Errorf("editor last arg should end with .md, got: %s", lastArg)
	}
}

func TestRunCreate_NoEditFlag(t *testing.T) {
	t.Parallel()
	root, orgDir := setupProject(t)
	editorInvoked := false
	env, _, _ := fakeEnv(t, root)
	env.EditorRunner = func(c *exec.Cmd) error {
		editorInvoked = true
		return nil
	}

	err := RunCreate(env, CreateOptions{
		Title:    "No Edit ADR",
		Template: "Default ADR template",
		NoEdit:   true,
	})
	if err != nil {
		t.Fatalf("RunCreate: %v", err)
	}

	if editorInvoked {
		t.Error("editor should not be invoked with --no-edit")
	}

	entries, _ := os.ReadDir(orgDir)
	found := false
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "no-edit-adr_") {
			found = true
		}
	}
	if !found {
		t.Error("ADR file should exist")
	}
}

func TestRunCreate_NoLintFlag(t *testing.T) {
	root, _ := setupProject(t)
	stderrBuf := &strings.Builder{}
	orgDir := filepath.Join(root, "docs", "adr")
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

	err := RunCreate(env, CreateOptions{
		Title:    "No Lint ADR",
		Template: "Default ADR template",
		NoLint:   true,
	})
	if err != nil {
		t.Fatalf("RunCreate: %v", err)
	}

	if stderrBuf.Len() != 0 {
		t.Errorf("stderr should be empty with --no-lint, got: %s", stderrBuf.String())
	}
}
