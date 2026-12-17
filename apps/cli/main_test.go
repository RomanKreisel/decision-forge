package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adrtemplate"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/version"
)

var binPath string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "dfcli-test-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "mkdir temp: %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(dir)

	name := "dfcli"
	if runtime.GOOS == "windows" {
		name = "dfcli.exe"
	}
	binPath = filepath.Join(dir, name)
	cmd := exec.Command("go", "build", "-o", binPath, ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "go build: %v\n%s\n", err, out)
		os.Exit(1)
	}
	if _, err := os.Stat(binPath); os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "binary not found at %s\n", binPath)
		os.Exit(1)
	}

	os.Exit(m.Run())
}

func runBinary(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(binPath, args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestCLI_Help(t *testing.T) {
	out, err := runBinary(t, "--help")
	if err != nil {
		t.Fatalf("--help: %v\n%s", err, out)
	}
	for _, want := range []string{"dfcli", "init", "web", "adr"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestCLI_Version(t *testing.T) {
	out, err := runBinary(t, "--version")
	if err != nil {
		t.Fatalf("--version: %v\n%s", err, out)
	}
	if want := version.Version(); !strings.Contains(out, want) {
		t.Errorf("output = %q, want to contain %q", out, want)
	}
}

func TestCLI_Init(t *testing.T) {
	root := t.TempDir()

	out, err := runBinary(t, "init", "--project-root", root)
	if err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Initialized DecisionForge project") {
		t.Errorf("output missing init confirmation:\n%s", out)
	}
	if !strings.Contains(out, "ADR directory: docs/adr") {
		t.Errorf("output missing the ADR directory:\n%s", out)
	}

	if !config.Exists(root) {
		t.Fatal("config.yml not created")
	}
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Version != 1 {
		t.Errorf("Version = %d, want 1", cfg.Version)
	}
	if cfg.AdrDir != "docs/adr" {
		t.Errorf("AdrDir = %q, want docs/adr", cfg.AdrDir)
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "adr")); os.IsNotExist(err) {
		t.Error("docs/adr/ directory not created")
	}

	tmplPath := filepath.Join(root, "docs", "adr", "templates", "adr-template.md")
	tmplData, err := os.ReadFile(tmplPath)
	if err != nil {
		t.Fatalf("ReadFile template: %v", err)
	}
	if string(tmplData) != string(adrtemplate.Content) {
		t.Error("written template content differs from embedded Content")
	}
}

func TestCLI_InitAlreadyInitialized(t *testing.T) {
	root := t.TempDir()

	if out, err := runBinary(t, "init", "--project-root", root); err != nil {
		t.Fatalf("first init: %v\n%s", err, out)
	}

	out, err := runBinary(t, "init", "--project-root", root)
	if err != nil {
		t.Fatalf("second init: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Project already initialized") {
		t.Errorf("output missing 'already initialized':\n%s", out)
	}
}

func TestCLI_InitCustomAdrDir(t *testing.T) {
	root := t.TempDir()

	out, err := runBinary(t, "init", "--project-root", root, "--adr-dir", "my/adrs")
	if err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	if !strings.Contains(out, "ADR directory: my/adrs") {
		t.Errorf("output missing custom path:\n%s", out)
	}

	cfg, err := config.Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.AdrDir != "my/adrs" {
		t.Errorf("AdrDir = %q, want my/adrs", cfg.AdrDir)
	}
	if _, err := os.Stat(filepath.Join(root, "my", "adrs", "templates", "adr-template.md")); os.IsNotExist(err) {
		t.Error("templates/adr-template.md not created in custom path")
	}
}

func TestCLI_ListWalksUpFromNestedDir(t *testing.T) {
	root := t.TempDir()
	if out, err := runBinary(t, "init", "--project-root", root); err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	nested := filepath.Join(root, "apps", "cli", "internal")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	cmd := exec.Command(binPath, "adr", "list")
	cmd.Dir = nested
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("adr list from %s: %v\n%s", nested, err, out)
	}
	if !strings.Contains(string(out), "No ADRs found") {
		t.Errorf("output = %q, want an empty corpus listing", out)
	}
}
