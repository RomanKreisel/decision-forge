package cmd

import (
	"github.com/romankreisel/decision-forge/apps/cli/internal/ops"
	"github.com/spf13/cobra"
)

func init() {
	adrListCmd.Flags().String("status", "", "Filter by status (proposed, accepted, deprecated, superseded, rejected)")
	adrListCmd.Flags().StringP("query", "q", "", "Filter by title substring (case-insensitive)")
	adrListCmd.Flags().StringP("format", "f", "table", "Output format: table, json, yaml")
	adrListCmd.SilenceUsage = true
	adrCmd.AddCommand(adrListCmd)
}

var adrListCmd = &cobra.Command{
	Use:   "list",
	Short: "List ADRs in the current project",
	RunE: func(cmd *cobra.Command, args []string) error {
		env := newCmdEnv(cmd)
		status, _ := cmd.Flags().GetString("status")
		query, _ := cmd.Flags().GetString("query")
		format, _ := cmd.Flags().GetString("format")
		return ops.RunList(env, ops.ListOptions{
			Status: status,
			Query:  query,
			Format: format,
		})
	},
}
