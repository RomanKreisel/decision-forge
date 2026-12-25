// Package cmd defines the cobra command tree for the dfcli command-line tool.
package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/romankreisel/decision-forge/apps/cli/internal/ops"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
	"github.com/spf13/cobra"
)

var adrCmd = &cobra.Command{
	Use:   "adr",
	Short: "Manage Architecture Decision Records",
}

func init() {
	adrCmd.PersistentFlags().String("project-root", "", "Project root directory (defaults to the working directory; walks up to the project)")
	rootCmd.AddCommand(adrCmd)
}

func newCmdEnv(cmd *cobra.Command) ops.Env {
	return ops.Env{
		Stdin:        os.Stdin,
		Stdout:       os.Stdout,
		Stderr:       os.Stderr,
		EditorRunner: func(c *exec.Cmd) error { return c.Run() },
		IsTTY: func() bool {
			stat, err := os.Stdin.Stat()
			if err != nil {
				return false
			}
			return (stat.Mode() & os.ModeCharDevice) != 0
		},
		StdoutIsTTY: func() bool {
			if os.Getenv("NO_COLOR") != "" {
				return false
			}
			stat, err := os.Stdout.Stat()
			if err != nil {
				return false
			}
			return (stat.Mode() & os.ModeCharDevice) != 0
		},
		StderrIsTTY: func() bool {
			if os.Getenv("NO_COLOR") != "" {
				return false
			}
			stat, err := os.Stderr.Stat()
			if err != nil {
				return false
			}
			return (stat.Mode() & os.ModeCharDevice) != 0
		},
		Project: func() (*ops.Project, error) {
			return resolveProjectFromCmd(cmd)
		},
	}
}

func resolveProjectFromCmd(cmd *cobra.Command) (*ops.Project, error) {
	root, _ := cmd.Flags().GetString("project-root")
	if root == "" {
		var err error
		root, err = os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("get working directory: %w", err)
		}
	}

	cfg, projectRoot, err := config.LoadFromDirWithRoot(root)
	if err != nil {
		if errors.Is(err, config.ErrNoProject) {
			return nil, fmt.Errorf("DecisionForge project not initialized. Run 'dfcli init' first")
		}
		if errors.Is(err, fsutil.ErrUnsafePath) {
			return nil, fmt.Errorf("refusing unsafe project path (symlink or junction): %w", err)
		}
		return nil, fmt.Errorf("load config: %w", err)
	}

	adrDir := cfg.AdrDirAbs(projectRoot)
	if !cfg.AllowLinkedAdrDir && !config.IsWithinRoot(projectRoot, adrDir) {
		return nil, fmt.Errorf("adr_dir %q resolves outside project root", cfg.AdrDir)
	}

	repo := adrstore.NewFSAdrRepository(adrDir)
	return &ops.Project{Root: projectRoot, AdrDir: adrDir, Config: cfg, Repo: repo}, nil
}
