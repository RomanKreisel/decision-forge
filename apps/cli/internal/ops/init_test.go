package ops

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adrtemplate"
	"github.com/romankreisel/decision-forge/pkg/config"
	"os"
)

func TestRunInit_Success(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	env, stdout, _ := fakeEnv(t, root)

	err := RunInit(env, InitOptions{AdrDir: "docs/adr", ProjectRoot: root})
	if err != nil {
		t.Fatalf("RunInit: %v", err)
	}

	output := stdout.String()
	if !strings.Contains(output, "Initialized DecisionForge project") {
		t.Errorf("output = %q, want 'Initialized DecisionForge project'", output)
	}
	if !strings.Contains(output, "ADR directory: docs/adr") {
		t.Errorf("output missing 'ADR directory: docs/adr': %s", output)
	}

	if !config.Exists(root) {
		t.Fatal("config.yml not found after init")
	}

	orgDir := filepath.Join(root, "docs", "adr")
	if _, err := os.Stat(orgDir); os.IsNotExist(err) {
		t.Fatal("docs/adr/ directory not created")
	}

	if _, err := os.Stat(filepath.Join(orgDir, "templates", "adr-template.md")); os.IsNotExist(err) {
		t.Error("templates/adr-template.md not created")
	}
	ignore, err := os.ReadFile(filepath.Join(orgDir, ".gitignore"))
	if err != nil || !strings.Contains(string(ignore), ".embeddings/") || !strings.Contains(string(ignore), ".summaries/") {
		t.Errorf("corpus .gitignore = %q, error = %v; want embedding and summary sidecar rules", ignore, err)
	}

	tmplData, _ := os.ReadFile(filepath.Join(orgDir, "templates", "adr-template.md"))
	if string(tmplData) != string(adrtemplate.Content) {
		t.Error("written template content differs from embedded Content")
	}
}

func TestRunInit_AlreadyInitialized(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	env, stdout, _ := fakeEnv(t, root)

	if err := RunInit(env, InitOptions{AdrDir: "docs/adr", ProjectRoot: root}); err != nil {
		t.Fatalf("first init: %v", err)
	}
	ignorePath := filepath.Join(root, "docs", "adr", ".gitignore")
	if err := os.WriteFile(ignorePath, []byte("# User rule\nlocal/\n"), 0o644); err != nil {
		t.Fatalf("replace corpus ignore rules: %v", err)
	}

	if err := RunInit(env, InitOptions{AdrDir: "docs/adr", ProjectRoot: root}); err != nil {
		t.Fatalf("second init: %v", err)
	}

	if !strings.Contains(stdout.String(), "Project already initialized") {
		t.Errorf("output = %q, want 'Project already initialized'", stdout.String())
	}
	ignore, err := os.ReadFile(ignorePath)
	if err != nil {
		t.Fatalf("read corpus ignore rules: %v", err)
	}
	if !strings.Contains(string(ignore), "# User rule\nlocal/") || !strings.Contains(string(ignore), ".embeddings/") || !strings.Contains(string(ignore), ".summaries/") {
		t.Errorf("existing ignore rules were not preserved and repaired:\n%s", ignore)
	}
}

func TestRunInit_CustomOrgPath(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	env, _, _ := fakeEnv(t, root)

	err := RunInit(env, InitOptions{AdrDir: "custom/adr", ProjectRoot: root})
	if err != nil {
		t.Fatalf("RunInit: %v", err)
	}

	cfg, err := config.Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.AdrDir != "custom/adr" {
		t.Errorf("AdrDir = %q, want %q", cfg.AdrDir, "custom/adr")
	}

	orgDir := filepath.Join(root, "custom", "adr")
	if _, err := os.Stat(orgDir); os.IsNotExist(err) {
		t.Fatal("custom/adr/ directory not created")
	}
	ignore, err := os.ReadFile(filepath.Join(orgDir, ".gitignore"))
	if err != nil || !strings.Contains(string(ignore), ".embeddings/") || !strings.Contains(string(ignore), ".summaries/") {
		t.Errorf("custom corpus .gitignore = %q, error = %v", ignore, err)
	}
}
