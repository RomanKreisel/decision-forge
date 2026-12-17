package cmd

import (
	"fmt"
	"os"

	"github.com/romankreisel/decision-forge/apps/cli/internal/ops"
	"github.com/spf13/cobra"
)

func init() {
	cwd, err := os.Getwd()
	if err != nil {
		panic(fmt.Errorf("get working directory: %w", err))
	}

	initCmd.Flags().StringP("adr-dir", "p", "docs/adr", "ADR directory relative to project root")
	initCmd.Flags().String("project-root", cwd, "Project root directory")
	initCmd.Flags().String("demo", "", "Seed a demo ADR pack (use --demo=list to list packs)")
	rootCmd.AddCommand(initCmd)
}

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Initialize a DecisionForge project",
	RunE: func(cmd *cobra.Command, args []string) error {
		adrDir, _ := cmd.Flags().GetString("adr-dir")
		projectRoot, _ := cmd.Flags().GetString("project-root")
		demo, _ := cmd.Flags().GetString("demo")
		env := ops.Env{
			Stdin:  os.Stdin,
			Stdout: os.Stdout,
			Stderr: os.Stderr,
		}
		return ops.RunInit(env, ops.InitOptions{
			AdrDir:      adrDir,
			ProjectRoot: projectRoot,
			Demo:        demo,
		})
	},
}
