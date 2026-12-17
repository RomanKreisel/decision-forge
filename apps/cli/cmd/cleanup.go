package cmd

import (
	"github.com/romankreisel/decision-forge/apps/cli/internal/ops"
	"github.com/spf13/cobra"
)

func init() {
	cleanupCmd.SilenceUsage = true
	cleanupCmd.SilenceErrors = true
	cleanupCmd.Args = cobra.NoArgs
	cleanupCmd.Flags().Bool("cache", false, "Remove embedding and summary caches")
	cleanupCmd.Flags().Bool("orphans", false, "Remove attachments whose ADR no longer exists")
	cleanupCmd.Flags().Bool("chat-state", false, "Remove the chat transcript and the change (undo) store")
	cleanupCmd.Flags().Bool("all", false, "Remove every cleanup scope")
	cleanupCmd.Flags().Bool("force", false, "Settle pending changes as kept before removing chat state")
	cleanupCmd.Flags().Bool("dry-run", false, "Print what would be deleted")
	cleanupCmd.Flags().BoolP("yes", "y", false, "Skip the interactive confirmation")
	cleanupCmd.PersistentFlags().String("project-root", "", "Project root directory (defaults to the working directory; walks up to the project)")
	rootCmd.AddCommand(cleanupCmd)
}

var cleanupCmd = &cobra.Command{
	Use:   "cleanup",
	Short: "Inspect and remove derived local state",
	Long: "Inspect and remove derived local state. Without a scope flag the command\n" +
		"prints the inventory and deletes nothing. It never touches an ADR file, a\n" +
		"referenced attachment, or git history.",
	RunE: func(cmd *cobra.Command, args []string) error {
		env := newCmdEnv(cmd)
		cache, _ := cmd.Flags().GetBool("cache")
		orphans, _ := cmd.Flags().GetBool("orphans")
		chatState, _ := cmd.Flags().GetBool("chat-state")
		all, _ := cmd.Flags().GetBool("all")
		dryRun, _ := cmd.Flags().GetBool("dry-run")
		yes, _ := cmd.Flags().GetBool("yes")
		force, _ := cmd.Flags().GetBool("force")
		return ops.RunCleanup(env, ops.CleanupOptions{
			Cache:     cache,
			Orphans:   orphans,
			ChatState: chatState,
			All:       all,
			DryRun:    dryRun,
			Yes:       yes,
			Force:     force,
		})
	},
}
