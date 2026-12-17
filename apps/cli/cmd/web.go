package cmd

import (
	"fmt"

	"github.com/romankreisel/decision-forge/apps/cli/internal/ops"
	"github.com/spf13/cobra"
)

func init() {
	webCmd.Flags().Bool("no-browser", false, "Do not open a browser window on startup")
	webCmd.Flags().Bool("open-docs", false, "Open the API docs in an additional browser tab")
	webCmd.Flags().IntP("port", "p", 0, "Port to listen on (0 = pick a free port)")
	webCmd.Flags().String("stdio", "human", "Session control protocol: human or jsonl")
	rootCmd.AddCommand(webCmd)
}

var webCmd = &cobra.Command{
	Use:   "web",
	Short: "Start local web server (opens the UI and serves until stopped)",
	RunE: func(cmd *cobra.Command, args []string) error {
		noBrowser, _ := cmd.Flags().GetBool("no-browser")
		openDocs, _ := cmd.Flags().GetBool("open-docs")
		port, _ := cmd.Flags().GetInt("port")
		stdio, _ := cmd.Flags().GetString("stdio")
		stdio, err := validateStdio(stdio)
		if err != nil {
			return err
		}
		env := newCmdEnv(cmd)
		return ops.RunWeb(env, ops.WebOptions{
			NoBrowser: noBrowser,
			OpenDocs:  openDocs,
			Port:      port,
			Stdio:     stdio,
			CLIHelp:   HelpText,
		})
	},
}

// validateStdio normalizes and validates the --stdio flag. An empty value
// means the default human mode; jsonl selects the launcher protocol. An
// unknown value is rejected before the server starts.
func validateStdio(value string) (string, error) {
	switch value {
	case "", "human":
		return "human", nil
	case "jsonl":
		return "jsonl", nil
	default:
		return "", fmt.Errorf("invalid --stdio value %q (valid: human, jsonl)", value)
	}
}
