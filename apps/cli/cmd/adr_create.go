package cmd

import (
	"github.com/romankreisel/decision-forge/apps/cli/internal/ops"
	"github.com/spf13/cobra"
)

func init() {
	adrCreateCmd.Flags().StringP("title", "t", "", "ADR title")
	adrCreateCmd.Flags().StringP("template", "T", "", "Template name from .decision-forge/config.yml")
	adrCreateCmd.Flags().Bool("no-edit", false, "Do not open the editor after creating the ADR")
	adrCreateCmd.Flags().Bool("no-lint", false, "Skip post-edit lint check")
	adrCreateCmd.Flags().Bool("suggest-labels", false, "Suggest labels after the editor closes (default: on in a TTY)")
	adrCreateCmd.Flags().Bool("no-suggest-labels", false, "Do not suggest labels after the editor closes")
	adrCreateCmd.SilenceUsage = true
	adrCmd.AddCommand(adrCreateCmd)
}

var adrCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a new ADR from a template",
	RunE: func(cmd *cobra.Command, args []string) error {
		env := newCmdEnv(cmd)
		title, _ := cmd.Flags().GetString("title")
		template, _ := cmd.Flags().GetString("template")
		noEdit, _ := cmd.Flags().GetBool("no-edit")
		noLint, _ := cmd.Flags().GetBool("no-lint")
		suggestFlag, _ := cmd.Flags().GetBool("suggest-labels")
		noSuggest, _ := cmd.Flags().GetBool("no-suggest-labels")
		suggest := suggestFlag || (env.StdoutIsTTY != nil && env.StdoutIsTTY() && !noSuggest)
		return ops.RunCreate(env, ops.CreateOptions{
			Title:         title,
			Template:      template,
			NoEdit:        noEdit,
			NoLint:        noLint,
			SuggestLabels: suggest,
		})
	},
}
