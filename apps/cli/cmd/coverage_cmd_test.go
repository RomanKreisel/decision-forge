package cmd

import (
	"strings"
	"testing"
)

func TestCommandNamesAndEnvironmentHelpers(t *testing.T) {
	names := CommandNames()
	if len(names) == 0 {
		t.Fatal("CommandNames returned no commands")
	}
	seen := map[string]bool{}
	for _, name := range names {
		seen[name] = true
	}
	for _, want := range []string{"adr", "init", "web", "export", "ai", "cleanup", "licenses"} {
		if !seen[want] {
			t.Errorf("CommandNames missing %q: %v", want, names)
		}
	}

	cmd := projectRootCmd(t, t.TempDir())
	env := newCmdEnv(cmd)
	if env.Stdin == nil || env.Stdout == nil || env.Stderr == nil || env.EditorRunner == nil || env.Project == nil {
		t.Fatalf("newCmdEnv returned incomplete env: %+v", env)
	}
	_ = env.IsTTY()
	t.Setenv("NO_COLOR", "1")
	if env.StdoutIsTTY() || env.StderrIsTTY() {
		t.Fatal("NO_COLOR must disable color/TTY detection")
	}
	// Calling Project reports the uninitialized temp directory cleanly.
	if _, err := env.Project(); err == nil || !strings.Contains(err.Error(), "not initialized") {
		t.Fatalf("Project on uninitialized dir = %v", err)
	}
}
