package cmd

import (
	"fmt"

	"github.com/romankreisel/decision-forge/apps/cli/internal/ops"
	"github.com/spf13/cobra"
)

var adrLabelCmd = &cobra.Command{
	Use:   "label",
	Short: "Manage project-defined labels on ADRs",
}

var adrLabelSuggestCmd = &cobra.Command{
	Use:   "suggest <uuid-prefix>",
	Short: "Print AI label suggestions for one ADR without writing",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		jsonOut, _ := cmd.Flags().GetBool("json")
		return ops.RunLabelSuggest(newCmdEnv(cmd), ops.LabelSuggestOptions{Prefix: args[0], JSON: jsonOut})
	},
}

var adrLabelSetCmd = &cobra.Command{
	Use:   "set <uuid-prefix>",
	Short: "Set or clear an ADR's labels explicitly",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		labels, _ := cmd.Flags().GetStringSlice("label")
		clear, _ := cmd.Flags().GetBool("clear")
		return ops.RunLabelSet(newCmdEnv(cmd), ops.LabelSetOptions{Prefix: args[0], Labels: labels, Clear: clear})
	},
}

var adrLabelApplyCmd = &cobra.Command{
	Use:   "apply [uuid-prefix]",
	Short: "Apply AI, heuristic, or explicit labels (use --all for the whole corpus)",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		all, _ := cmd.Flags().GetBool("all")
		labels, _ := cmd.Flags().GetStringSlice("label")
		heuristic, _ := cmd.Flags().GetBool("heuristic")
		dryRun, _ := cmd.Flags().GetBool("dry-run")
		jsonOut, _ := cmd.Flags().GetBool("json")
		prefix := ""
		if len(args) == 1 {
			prefix = args[0]
		}
		if !all && prefix == "" {
			return fmt.Errorf("provide a UUID prefix or --all")
		}
		return ops.RunLabelApply(newCmdEnv(cmd), ops.LabelApplyOptions{
			Prefix: prefix, All: all, Labels: labels, Heuristic: heuristic, DryRun: dryRun, JSON: jsonOut,
		})
	},
}

func init() {
	adrLabelSuggestCmd.Flags().Bool("json", false, "Output JSON")
	adrLabelSuggestCmd.SilenceUsage = true

	adrLabelSetCmd.Flags().StringSlice("label", nil, "Label to set (repeatable)")
	adrLabelSetCmd.Flags().Bool("clear", false, "Remove every label from the ADR")
	adrLabelSetCmd.SilenceUsage = true

	adrLabelApplyCmd.Flags().Bool("all", false, "Apply to every ADR in the corpus")
	adrLabelApplyCmd.Flags().StringSlice("label", nil, "Use these labels instead of AI/heuristic suggestions")
	adrLabelApplyCmd.Flags().Bool("heuristic", false, "Use the deterministic keyword fallback instead of AI")
	adrLabelApplyCmd.Flags().Bool("dry-run", false, "Report the labels without writing")
	adrLabelApplyCmd.Flags().Bool("json", false, "Output JSON")
	adrLabelApplyCmd.SilenceUsage = true

	adrLabelCmd.AddCommand(adrLabelSuggestCmd, adrLabelSetCmd, adrLabelApplyCmd)
	adrCmd.AddCommand(adrLabelCmd)
}
