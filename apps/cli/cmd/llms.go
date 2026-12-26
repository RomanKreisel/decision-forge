package cmd

import (
	"github.com/romankreisel/decision-forge/apps/cli/internal/ops"
	"github.com/spf13/cobra"
)

var llmsCmd = &cobra.Command{
	Use:   "llms",
	Short: "Generate and check the project llms.txt navigation index",
}

var llmsGenerateCmd = &cobra.Command{
	Use:   "generate",
	Short: "Generate <adr_dir>/llms.txt",
	RunE: func(cmd *cobra.Command, args []string) error {
		return ops.RunLLMSGenerate(newCmdEnv(cmd))
	},
}

var llmsCheckCmd = &cobra.Command{
	Use:   "check",
	Short: "Check that <adr_dir>/llms.txt is up to date",
	RunE: func(cmd *cobra.Command, args []string) error {
		return ops.RunLLMSCheck(newCmdEnv(cmd))
	},
}

func init() {
	llmsCmd.PersistentFlags().String("project-root", "", "Project root directory (defaults to the working directory; walks up to the project)")
	llmsGenerateCmd.SilenceUsage = true
	llmsGenerateCmd.SilenceErrors = true
	llmsGenerateCmd.Args = cobra.NoArgs
	llmsCheckCmd.SilenceUsage = true
	llmsCheckCmd.SilenceErrors = true
	llmsCheckCmd.Args = cobra.NoArgs
	llmsCmd.AddCommand(llmsGenerateCmd, llmsCheckCmd)
	rootCmd.AddCommand(llmsCmd)
}
