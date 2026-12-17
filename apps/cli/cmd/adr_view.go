package cmd

import (
	"github.com/romankreisel/decision-forge/apps/cli/internal/ops"
	"github.com/spf13/cobra"
)

func init() {
	adrViewCmd.Flags().String("summary", "auto", "AI summary: auto, always, or never")
	adrViewCmd.Flags().Bool("no-summary", false, "Do not show an AI summary")
	adrViewCmd.Flags().Bool("raw", false, "Print the ADR as Markdown without ANSI or frontmatter")
	adrViewCmd.Flags().Bool("no-color", false, "Disable ANSI colors")
	adrViewCmd.Flags().String("format", "text", "Output format: text or json")
	adrViewCmd.Flags().Bool("json", false, "Shorthand for --format json")
	adrViewCmd.SilenceUsage = true
	adrCmd.AddCommand(adrViewCmd)
}

var adrViewCmd = &cobra.Command{
	Use:   "view <uuid-prefix>",
	Short: "Render one ADR, with an optional AI summary",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		summary, _ := cmd.Flags().GetString("summary")
		noSummary, _ := cmd.Flags().GetBool("no-summary")
		raw, _ := cmd.Flags().GetBool("raw")
		noColor, _ := cmd.Flags().GetBool("no-color")
		format, _ := cmd.Flags().GetString("format")
		jsonOut, _ := cmd.Flags().GetBool("json")
		if jsonOut {
			format = "json"
		}
		return ops.RunView(newCmdEnv(cmd), ops.ViewOptions{
			Prefix: args[0], Summary: summary, NoSummary: noSummary,
			Raw: raw, NoColor: noColor, Format: format,
		})
	},
}
