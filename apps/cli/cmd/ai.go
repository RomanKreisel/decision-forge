package cmd

import (
	"github.com/romankreisel/decision-forge/apps/cli/internal/ops"
	"github.com/spf13/cobra"
)

var aiCmd = &cobra.Command{
	Use:   "ai",
	Short: "Inspect and use AI features",
}

var aiStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show AI configuration and sidecar coverage, optionally test the connection",
	RunE: func(cmd *cobra.Command, _ []string) error {
		format, _ := cmd.Flags().GetString("format")
		checkCredentials, _ := cmd.Flags().GetBool("check-credentials")
		testCompletion, _ := cmd.Flags().GetBool("test-completion")
		return ops.RunAIStatus(newCmdEnv(cmd), ops.AIStatusOptions{
			Format: format, CheckCredentials: checkCredentials, TestCompletion: testCompletion,
		})
	},
}

var aiAskCmd = &cobra.Command{
	Use:   "ask <question>",
	Short: "Ask the corpus a question using the same semantic answer as the web UI",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		statuses, _ := cmd.Flags().GetStringSlice("status")
		limit, _ := cmd.Flags().GetInt("limit")
		format, _ := cmd.Flags().GetString("format")
		jsonOut, _ := cmd.Flags().GetBool("json")
		noColor, _ := cmd.Flags().GetBool("no-color")
		if jsonOut {
			format = "json"
		}
		return ops.RunAIAsk(newCmdEnv(cmd), ops.AIAskOptions{
			Query: args[0], Statuses: statuses, Limit: limit, Format: format, NoColor: noColor,
		})
	},
}

var aiRefreshCmd = &cobra.Command{
	Use:   "refresh",
	Short: "Refresh disposable summary and embedding sidecars",
	RunE: func(cmd *cobra.Command, _ []string) error {
		only, _ := cmd.Flags().GetString("only")
		full, _ := cmd.Flags().GetBool("full")
		dryRun, _ := cmd.Flags().GetBool("dry-run")
		threads, _ := cmd.Flags().GetInt("threads")
		format, _ := cmd.Flags().GetString("format")
		jsonOut, _ := cmd.Flags().GetBool("json")
		if jsonOut {
			format = "json"
		}
		return ops.RunAIRefresh(newCmdEnv(cmd), ops.AIRefreshOptions{
			Only: only, Full: full, DryRun: dryRun, Threads: threads, Format: format,
		})
	},
}

func init() {
	aiCmd.PersistentFlags().String("project-root", "", "Project root directory (defaults to the working directory; walks up to the project)")
	aiStatusCmd.Flags().String("format", "text", "Output format: text or json")
	aiStatusCmd.Flags().Bool("check-credentials", false, "Run the saved-value credential check (no token spend)")
	aiStatusCmd.Flags().Bool("test-completion", false, "Send a tiny chat completion with the selected chat model")
	aiStatusCmd.SilenceUsage = true

	aiAskCmd.Flags().StringSlice("status", nil, "Status filter (comma-separated; default all)")
	aiAskCmd.Flags().Int("limit", 10, "Maximum number of ranked ADRs shown")
	aiAskCmd.Flags().String("format", "text", "Output format: text or json")
	aiAskCmd.Flags().Bool("json", false, "Shorthand for --format json")
	aiAskCmd.Flags().Bool("no-color", false, "Disable ANSI colors")
	aiAskCmd.SilenceUsage = true

	aiRefreshCmd.Flags().String("only", "all", "Scope: all, summaries, or embeddings")
	aiRefreshCmd.Flags().Bool("full", false, "Ignore existing sidecars and regenerate")
	aiRefreshCmd.Flags().Bool("dry-run", false, "Report what would be refreshed without provider calls")
	aiRefreshCmd.Flags().Int("threads", 4, "Maximum concurrent provider calls during refresh")
	aiRefreshCmd.Flags().String("format", "text", "Output format: text or json")
	aiRefreshCmd.Flags().Bool("json", false, "Shorthand for --format json")
	aiRefreshCmd.SilenceUsage = true

	aiCmd.AddCommand(aiStatusCmd, aiAskCmd, aiRefreshCmd)
	rootCmd.AddCommand(aiCmd)
}
