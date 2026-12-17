package cmd

import (
	"github.com/romankreisel/decision-forge/apps/cli/internal/ops"
	"github.com/spf13/cobra"
)

func init() {
	adrLintCmd.SilenceUsage = true
	adrLintCmd.SilenceErrors = true
	adrLintCmd.Args = cobra.MaximumNArgs(1)
	adrLintCmd.Flags().BoolP("verbose", "v", false, "Show per-file status")
	adrLintCmd.Flags().Bool("strict", false, "Treat warnings as errors")
	adrLintCmd.Flags().Bool("json", false, "Print a machine-readable report")
	adrLintCmd.Flags().Bool("fix", false, "Rename stale filenames and rewrite references before linting")
	adrCmd.AddCommand(adrLintCmd)
}

var adrLintCmd = &cobra.Command{
	Use:   "lint [uuid-prefix]",
	Short: "Validate ADRs for correctness",
	RunE: func(cmd *cobra.Command, args []string) error {
		env := newCmdEnv(cmd)
		verbose, _ := cmd.Flags().GetBool("verbose")
		strict, _ := cmd.Flags().GetBool("strict")
		asJSON, _ := cmd.Flags().GetBool("json")
		fix, _ := cmd.Flags().GetBool("fix")
		prefix := ""
		if len(args) == 1 {
			prefix = args[0]
		}
		return ops.RunLint(env, ops.LintOptions{Prefix: prefix, Verbose: verbose, Strict: strict, JSON: asJSON, Fix: fix})
	},
}
