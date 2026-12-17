package cmd

import (
	"fmt"

	"github.com/romankreisel/decision-forge/apps/cli/internal/ops"
	"github.com/spf13/cobra"
)

func init() {
	adrEditCmd.Flags().Bool("no-lint", false, "Skip post-edit lint check")
	adrEditCmd.Flags().Bool("suggest-labels", false, "Suggest labels after the editor closes (default: on in a TTY)")
	adrEditCmd.Flags().Bool("no-suggest-labels", false, "Do not suggest labels after the editor closes")
	adrEditCmd.SilenceUsage = true
	adrCmd.AddCommand(adrEditCmd)
}

var adrEditCmd = &cobra.Command{
	Use:   "edit <uuid-prefix>",
	Short: "Open an ADR in the user's preferred editor",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) < 1 {
			return fmt.Errorf("requires a UUID prefix argument")
		}
		env := newCmdEnv(cmd)
		noLint, _ := cmd.Flags().GetBool("no-lint")
		suggestFlag, _ := cmd.Flags().GetBool("suggest-labels")
		noSuggest, _ := cmd.Flags().GetBool("no-suggest-labels")
		suggest := suggestFlag || (env.StdoutIsTTY != nil && env.StdoutIsTTY() && !noSuggest)
		return ops.RunEdit(env, ops.EditOptions{Prefix: args[0], NoLint: noLint, SuggestLabels: suggest})
	},
}
