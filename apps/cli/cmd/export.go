package cmd

import (
	"context"

	"github.com/romankreisel/decision-forge/apps/cli/internal/ops"
	"github.com/spf13/cobra"
)

var exportCmd = &cobra.Command{
	Use:   "export",
	Short: "Export the ADR corpus to other formats",
}

var exportSiteCmd = &cobra.Command{
	Use:   "site",
	Short: "Export a static, frontend-only ADR website",
	RunE: func(cmd *cobra.Command, args []string) error {
		out, _ := cmd.Flags().GetString("out")
		title, _ := cmd.Flags().GetString("title")
		lang, _ := cmd.Flags().GetString("lang")
		baseURL, _ := cmd.Flags().GetString("base-url")
		noJavaScript, _ := cmd.Flags().GetBool("no-javascript")
		summaries, _ := cmd.Flags().GetString("summaries")
		noCache, _ := cmd.Flags().GetBool("no-summary-cache")
		statuses, _ := cmd.Flags().GetStringSlice("status")
		only, _ := cmd.Flags().GetBool("only")
		include, _ := cmd.Flags().GetStringSlice("include")
		exclude, _ := cmd.Flags().GetStringSlice("exclude")
		force, _ := cmd.Flags().GetBool("force")
		dryRun, _ := cmd.Flags().GetBool("dry-run")
		jsonOut, _ := cmd.Flags().GetBool("json")
		ctx := cmd.Context()
		if ctx == nil {
			ctx = context.Background()
		}
		return ops.RunExport(ctx, newCmdEnv(cmd), ops.ExportOptions{
			Out: out, Title: title, Lang: lang, BaseURL: baseURL, Search: !noJavaScript,
			Summaries: summaries, NoSummaryCache: noCache, Statuses: statuses,
			Only: only, Include: include, Exclude: exclude, Force: force,
			DryRun: dryRun, JSON: jsonOut,
		})
	},
}

func init() {
	exportCmd.PersistentFlags().String("project-root", "", "Project root directory (defaults to the working directory; walks up to the project)")
	exportSiteCmd.Flags().String("out", "", "Output directory (required)")
	_ = exportSiteCmd.MarkFlagRequired("out")
	exportSiteCmd.Flags().String("title", "", "Site title (defaults to Architecture Decisions)")
	exportSiteCmd.Flags().String("lang", "en", "Site chrome language: en or de")
	exportSiteCmd.Flags().String("base-url", "", "Absolute base URL for sitemap.xml and robots.txt")
	exportSiteCmd.Flags().Bool("no-javascript", false, "Omit all JavaScript (search and permalink copy button)")
	exportSiteCmd.Flags().String("summaries", "auto", "AI summaries: off, auto, or require")
	exportSiteCmd.Flags().Bool("no-summary-cache", false, "Generate summaries in memory without writing sidecars")
	exportSiteCmd.Flags().StringSlice("status", []string{"accepted"}, "Status seeds: all or a comma-separated list")
	exportSiteCmd.Flags().Bool("only", false, "Use exactly the --include set (requires --include)")
	exportSiteCmd.Flags().StringSlice("include", nil, "Add an ADR by UUID, unique prefix, filename, or adr:// reference")
	exportSiteCmd.Flags().StringSlice("exclude", nil, "Remove an ADR seed (fails when it is referenced)")
	exportSiteCmd.Flags().Bool("force", false, "Replace a previous managed export")
	exportSiteCmd.Flags().Bool("dry-run", false, "Print the selection without writing files")
	exportSiteCmd.Flags().Bool("json", false, "Emit a machine-readable result")
	exportCmd.AddCommand(exportSiteCmd)
	rootCmd.AddCommand(exportCmd)
}
