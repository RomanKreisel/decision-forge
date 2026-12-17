package cmd

import (
	"github.com/romankreisel/decision-forge/pkg/version"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:           "dfcli",
	Version:       version.Version(),
	SilenceErrors: true,
}

// Execute runs the root cobra command, exiting the process on error.
func Execute() {
	cobra.CheckErr(rootCmd.Execute())
}
