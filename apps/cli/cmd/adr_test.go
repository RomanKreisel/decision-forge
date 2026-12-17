package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/spf13/cobra"
)

func projectRootCmd(t *testing.T, projectRoot string) *cobra.Command {
	t.Helper()
	cmd := &cobra.Command{Use: "test"}
	cmd.Flags().String("project-root", "", "")
	if err := cmd.Flags().Set("project-root", projectRoot); err != nil {
		t.Fatalf("set flag: %v", err)
	}
	return cmd
}

func TestResolveProjectFromCmd_WalksUpFromNestedDir(t *testing.T) {
	root := t.TempDir()
	if err := config.WriteDefaultConfig(root, "docs/adr"); err != nil {
		t.Fatalf("WriteDefaultConfig: %v", err)
	}
	nested := filepath.Join(root, "apps", "cli", "internal")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	project, err := resolveProjectFromCmd(projectRootCmd(t, nested))
	if err != nil {
		t.Fatalf("resolveProjectFromCmd: %v", err)
	}
	if project.Root != root {
		t.Errorf("Root = %q, want %q", project.Root, root)
	}
	wantAdrDir := filepath.Join(root, "docs", "adr")
	if project.AdrDir != wantAdrDir {
		t.Errorf("AdrDir = %q, want %q", project.AdrDir, wantAdrDir)
	}
	if project.Repo == nil {
		t.Error("Repo is nil")
	}
}

func TestResolveProjectFromCmd_Uninitialized(t *testing.T) {
	_, err := resolveProjectFromCmd(projectRootCmd(t, t.TempDir()))
	if err == nil {
		t.Fatal("expected an error for an uninitialized project")
	}
	if !strings.Contains(err.Error(), "not initialized") {
		t.Errorf("error = %q, want the actionable init hint", err)
	}
}
