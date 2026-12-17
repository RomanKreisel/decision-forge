package cmd

import (
	"github.com/romankreisel/decision-forge/apps/cli/internal/ops"
	"github.com/spf13/cobra"
)

func init() {
	adrSearchCmd.Flags().Bool("semantic", false, "Use semantic search and the configured answer model")
	adrSearchCmd.Flags().Bool("keyword", false, "Use keyword search (the default)")
	adrSearchCmd.Flags().StringSlice("status", nil, "Status filter (comma-separated; default all)")
	adrSearchCmd.Flags().Int("limit", 10, "Maximum number of results")
	adrSearchCmd.Flags().String("format", "text", "Output format: text or json")
	adrSearchCmd.Flags().Bool("json", false, "Shorthand for --format json")
	adrSearchCmd.Flags().Bool("no-color", false, "Disable ANSI colors")
	adrSearchCmd.SilenceUsage = true
	adrCmd.AddCommand(adrSearchCmd)
}

var adrSearchCmd = &cobra.Command{
	Use:   "search <query>",
	Short: "Search the ADR corpus by keyword or meaning",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		semantic, _ := cmd.Flags().GetBool("semantic")
		keyword, _ := cmd.Flags().GetBool("keyword")
		statuses, _ := cmd.Flags().GetStringSlice("status")
		limit, _ := cmd.Flags().GetInt("limit")
		format, _ := cmd.Flags().GetString("format")
		jsonOut, _ := cmd.Flags().GetBool("json")
		noColor, _ := cmd.Flags().GetBool("no-color")
		if jsonOut {
			format = "json"
		}
		return ops.RunSearch(newCmdEnv(cmd), ops.SearchOptions{
			Query: args[0], Semantic: semantic, Keyword: keyword,
			Statuses: statuses, Limit: limit, Format: format, NoColor: noColor,
		})
	},
}
