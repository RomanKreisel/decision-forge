package cmd

import (
	"fmt"

	"github.com/romankreisel/decision-forge/pkg/licenses"
	"github.com/spf13/cobra"
)

var licensesCmd = &cobra.Command{
	Use:   "licenses",
	Short: "Print DecisionForge's license and embedded third-party notices",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		_, err := fmt.Fprint(cmd.OutOrStdout(), licenses.Notices())
		return err
	},
}

func init() {
	licensesCmd.SilenceUsage = true
	licensesCmd.SilenceErrors = true
	rootCmd.AddCommand(licensesCmd)
}
