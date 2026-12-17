package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adrtemplate"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/version"
)

func TestRootCmd_Version(t *testing.T) {
	buf := new(bytes.Buffer)
	rootCmd.SetOut(buf)
	defer rootCmd.SetOut(nil)

	rootCmd.SetArgs([]string{"--version"})
	err := rootCmd.Execute()
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	output := buf.String()
	if want := version.Version(); !strings.Contains(output, want) {
		t.Errorf("version output = %q, want to contain %q", output, want)
	}
}

func TestInitCmd_ViaRoot(t *testing.T) {
	root := t.TempDir()

	rootCmd.SetArgs([]string{"init", "--project-root", root, "--adr-dir", "docs/adr"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if !config.Exists(root) {
		t.Fatal("config.yml not found after init")
	}
	adrDir := filepath.Join(root, "docs", "adr")
	if _, err := os.Stat(adrDir); os.IsNotExist(err) {
		t.Fatal("docs/adr/ directory not created")
	}

	cfg, err := config.Load(root)
	if err != nil {
		t.Fatalf("Load config after init: %v", err)
	}
	if cfg.Version != 1 {
		t.Errorf("Version = %d, want 1", cfg.Version)
	}
	if cfg.AdrDir != "docs/adr" {
		t.Errorf("AdrDir = %q, want docs/adr", cfg.AdrDir)
	}
	if len(cfg.Templates) != 1 {
		t.Fatalf("len(Templates) = %d, want 1", len(cfg.Templates))
	}

	tmplPath := filepath.Join(adrDir, "templates", "adr-template.md")
	tmplData, err := os.ReadFile(tmplPath)
	if err != nil {
		t.Fatalf("ReadFile template: %v", err)
	}
	if string(tmplData) != string(adrtemplate.Content) {
		t.Error("written template content differs from embedded Content")
	}
}

func TestInitCmd_AlreadyInitialized(t *testing.T) {
	root := t.TempDir()

	rootCmd.SetArgs([]string{"init", "--project-root", root, "--adr-dir", "docs/adr"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("first init: %v", err)
	}

	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("second init: %v", err)
	}
}

func TestInitCmd_CustomAdrDir(t *testing.T) {
	root := t.TempDir()

	rootCmd.SetArgs([]string{"init", "--project-root", root, "--adr-dir", "custom/adr"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	cfg, err := config.Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.AdrDir != "custom/adr" {
		t.Errorf("AdrDir = %q, want custom/adr", cfg.AdrDir)
	}
	if _, err := os.Stat(filepath.Join(root, "custom", "adr")); os.IsNotExist(err) {
		t.Fatal("custom/adr/ directory not created")
	}
}
