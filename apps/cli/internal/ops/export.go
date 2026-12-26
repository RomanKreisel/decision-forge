package ops

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrsummary"
	"github.com/romankreisel/decision-forge/pkg/config"
	exporter "github.com/romankreisel/decision-forge/pkg/export"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

// ExportOptions configures `dfcli export site`.
type ExportOptions struct {
	Out            string
	Title          string
	Lang           string
	BaseURL        string
	Search         bool
	Summaries      string
	NoSummaryCache bool
	Statuses       []string
	Only           bool
	Include        []string
	Exclude        []string
	Force          bool
	DryRun         bool
	JSON           bool
}

// RunExport executes one export.
func RunExport(ctx context.Context, env Env, opts ExportOptions) error {
	project, err := env.Project()
	if err != nil {
		return err
	}
	if strings.TrimSpace(opts.Out) == "" {
		return fmt.Errorf("--out is required")
	}
	if err := guardExportPath(opts.Out, project.Root, project.AdrDir); err != nil {
		return err
	}
	mode, err := exporter.ParseSummaryMode(opts.Summaries)
	if err != nil {
		return err
	}
	statuses := opts.Statuses
	if opts.Only {
		if len(opts.Include) == 0 {
			return fmt.Errorf("--only requires at least one --include")
		}
		statuses = []string{}
	} else if len(statuses) == 0 {
		statuses = exporter.DefaultStatuses()
	}
	include, err := resolveExportRefs(project, opts.Include)
	if err != nil {
		return err
	}
	exclude, err := resolveExportRefs(project, opts.Exclude)
	if err != nil {
		return err
	}
	entries, _, err := project.Repo.LoadFullWithDiagnostics()
	if err != nil {
		return fmt.Errorf("load ADRs: %w", err)
	}
	snapshot := newExportSnapshot(project.Root, project.AdrDir, project.Config, entries)
	input := snapshot.input(nil, "")
	exportOpts := exporter.Options{
		Title: opts.Title, Language: opts.Lang, BaseURL: opts.BaseURL, Search: opts.Search,
		Summaries: mode, NoSummaryCache: opts.NoSummaryCache, Statuses: statuses,
		Include: include, Exclude: exclude,
	}
	plan, err := exporter.PlanSelection(input, exportOpts)
	if err != nil {
		return err
	}
	selectedIDs := make(map[string]bool, len(plan.Included))
	for _, item := range plan.Included {
		selectedIDs[item.ID] = true
	}
	if opts.DryRun {
		if opts.JSON {
			return writeJSON(env, plan)
		}
		fmt.Fprintf(env.Stdout, "Export plan: %d ADR(s)\n", len(plan.Included))
		for _, item := range plan.Included {
			fmt.Fprintf(env.Stdout, "  %s  %s  (%s)\n", item.Status, item.Title, item.Reason)
		}
		for _, warning := range plan.Warnings {
			fmt.Fprintf(env.Stderr, "warning: %s\n", warning.Message)
		}
		return nil
	}
	if err := exporter.ValidateOutputTarget(opts.Out, opts.Force); err != nil {
		return err
	}
	summaries, model, note, err := exportSummaries(ctx, env, project, selectedIDs, mode, opts.NoSummaryCache)
	if err != nil {
		return err
	}
	input.Summaries, input.SummaryModel, input.SummaryNote = summaries, model, note

	if opts.Force {
		if err := removeManagedExport(opts.Out); err != nil {
			return err
		}
	}
	sink, err := exporter.NewDirSink(opts.Out)
	if err != nil {
		return err
	}
	result, err := exporter.Generate(ctx, input, exportOpts, sink)
	if err != nil {
		sink.Abort()
		return err
	}
	if err := sink.Commit(); err != nil {
		return err
	}
	fmt.Fprintf(env.Stderr, "WARNING: this export is a public, unauthenticated copy of the ADRs. Review it before publishing; architecture details can aid attacks, social engineering, or other malicious use.\n")
	if opts.JSON {
		return writeJSON(env, result)
	}
	fmt.Fprintf(env.Stdout, "Exported %d ADR(s) to %s\n", len(result.Included), opts.Out)
	fmt.Fprintf(env.Stdout, "  Attachments: %d\n", result.Attachments)
	fmt.Fprintf(env.Stdout, "  Summaries: %s (%s)\n", summaryUsedLabel(result.Summaries.Used), result.Summaries.Reason)
	for _, warning := range result.Warnings {
		fmt.Fprintf(env.Stderr, "warning: %s\n", warning.Message)
	}
	fmt.Fprintf(env.Stdout, "Restyle: replace %s/assets/site.css; class names are stable.\n", opts.Out)
	return nil
}

func summaryUsedLabel(used bool) string {
	if used {
		return "AI-generated"
	}
	return "off"
}

func writeJSON(env Env, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(env.Stdout, string(data))
	return err
}

func parseOutputFormat(raw string) (string, error) {
	format := strings.ToLower(strings.TrimSpace(raw))
	if format == "" {
		return "text", nil
	}
	if format != "text" && format != "json" {
		return "", fmt.Errorf("unsupported format %q (valid: text, json)", raw)
	}
	return format, nil
}

func resolveExportRefs(project *Project, values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, nil
	}
	corpus, err := adr.NewCorpus(project.Repo)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if ref, ok := adr.ParseAdrRefValue(value); ok {
			out = append(out, ref.UUID)
			continue
		}
		a, err := corpus.ResolveByUUIDPrefix(value)
		if err != nil {
			return nil, fmt.Errorf("resolve %q: %w", value, err)
		}
		out = append(out, a.Frontmatter.ID)
	}
	return out, nil
}

func guardExportPath(out, projectRoot, adrDir string) error {
	return exporter.ValidateOutputDir(projectRoot, adrDir, out)
}

func removeManagedExport(out string) error {
	absOut, err := filepath.Abs(out)
	if err != nil {
		return fmt.Errorf("--force only replaces a managed export: %w", err)
	}
	resolved, err := fsutil.ResolveLinkedDir(absOut)
	if err != nil {
		return fmt.Errorf("--force only replaces a managed export: %w", err)
	}
	data, err := fsutil.ReadFileWithinRoot(resolved, filepath.Join(resolved, "export-manifest.json"))
	if err != nil {
		return fmt.Errorf("--force only replaces a managed export: %w", err)
	}
	var manifest struct {
		Files []struct {
			Path string `json:"path"`
		} `json:"files"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return fmt.Errorf("read export manifest: %w", err)
	}
	parent := filepath.Dir(resolved)
	if err := fsutil.RemoveAllWithinRoot(parent, resolved); err != nil {
		return fmt.Errorf("remove managed export: %w", err)
	}
	return nil
}

func exportSummaries(ctx context.Context, env Env, project *Project, ids map[string]bool, mode exporter.SummaryMode, noCache bool) (map[string]exporter.Summary, string, string, error) {
	_ = env
	cfg := project.Config
	if cfg == nil {
		var err error
		cfg, err = config.Load(project.Root)
		if err != nil {
			return nil, "", "", err
		}
	}
	model := cfg.EffectiveAISummaryModel()
	idList := make([]string, 0, len(ids))
	for id := range ids {
		idList = append(idList, id)
	}
	sort.Strings(idList)

	var prov adrsummary.Completer
	if cfg.AIEnabled && model != "" {
		store, _ := secretStoreFromEnv(os.Getenv)
		rt, rtErr := resolveAIWithConfig(ctx, project.Root, cfg, store, nil, nil,
			aiRuntimeOptions{RequireEnabled: true, RequireKey: true})
		if rtErr == nil && rt.Provider != nil {
			prov = rt.Provider
		}
	}
	out, note, err := resolveExportSummaries(ctx, project.AdrDir, model, prov, idList, mode, !noCache)
	if err != nil {
		return nil, model, "", err
	}
	if mode == exporter.SummaryOff {
		note = ""
	}
	return out, model, note, nil
}
