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
	aiopencode "github.com/romankreisel/decision-forge/pkg/ai/opencode"
	"github.com/romankreisel/decision-forge/pkg/ai/openrouter"
	provideropencode "github.com/romankreisel/decision-forge/pkg/ai/provider/opencode"
	provideropenrouter "github.com/romankreisel/decision-forge/pkg/ai/provider/openrouter"
	"github.com/romankreisel/decision-forge/pkg/config"
	exporter "github.com/romankreisel/decision-forge/pkg/export"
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
	entries, err := project.Repo.AllWithPaths()
	if err != nil {
		return fmt.Errorf("load ADRs: %w", err)
	}
	adrs := make([]*adr.ADR, len(entries))
	paths := make(map[string]string, len(entries))
	filenames := make(map[string]string, len(entries))
	for i := range entries {
		adrs[i] = &entries[i].ADR
		paths[entries[i].Frontmatter.ID] = entries[i].Path
		filenames[strings.ToLower(filepath.Base(entries[i].Path))] = entries[i].Frontmatter.ID
	}
	graph := adr.BuildReferenceGraph(adrs, filenames)
	corpus, err := adr.NewCorpus(project.Repo)
	if err != nil {
		return err
	}
	_ = corpus

	input := exporter.Input{
		ProjectRoot: project.Root, AdrDir: project.AdrDir, ADRs: adrs, Paths: paths,
		Graph: graph,
	}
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
	summaries, model, note, err := exportSummaries(ctx, env, project, selectedIDs, mode, opts.NoSummaryCache)
	if err != nil {
		return err
	}
	input.Summaries, input.SummaryModel, input.SummaryNote = summaries, model, note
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
	outAbs, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	projectAbs, _ := filepath.Abs(projectRoot)
	adrAbs, _ := filepath.Abs(adrDir)
	if filepath.Clean(outAbs) == filepath.Clean(projectAbs) {
		return fmt.Errorf("refusing to export into the project root")
	}
	if isWithin(adrAbs, outAbs) {
		return fmt.Errorf("refusing to export into the ADR directory")
	}
	stateDir := filepath.Join(projectAbs, adr.StateDirName)
	if isWithin(stateDir, outAbs) {
		return fmt.Errorf("refusing to export into %s", adr.StateDirName)
	}
	return nil
}

func isWithin(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func removeManagedExport(out string) error {
	data, err := os.ReadFile(filepath.Join(out, "export-manifest.json"))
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
	return os.RemoveAll(out)
}

func exportSummaries(ctx context.Context, env Env, project *Project, ids map[string]bool, mode exporter.SummaryMode, noCache bool) (map[string]exporter.Summary, string, string, error) {
	_ = env
	cfg, err := config.Load(project.Root)
	if err != nil {
		return nil, "", "", err
	}
	model := cfg.EffectiveAISummaryModel()
	idList := make([]string, 0, len(ids))
	for id := range ids {
		idList = append(idList, id)
	}
	sort.Strings(idList)

	var prov adrsummary.Completer
	if cfg.AIEnabled && model != "" {
		providerName := cfg.AIProvider
		switch providerName {
		case config.ProviderFake:
			prov = fakeProvider()
		case config.ProviderOpenRouter, config.ProviderOpenCode:
			if store, storeErr := secretStoreFromEnv(os.Getenv); storeErr == nil {
				if key, keyErr := providerKeyFromStore(cfg, providerName, store); keyErr == nil {
					if providerName == config.ProviderOpenRouter {
						prov = provideropenrouter.New(openrouter.NewClient(key))
					} else {
						client := aiopencode.New(aiopencode.Plan(cfg.AIOpenCodePlan), aiopencode.WithAPIKey(key))
						prov = provideropencode.New(client)
					}
				}
			}
		}
	}
	service := adrsummary.NewService(project.AdrDir, model, prov)
	resolution, err := service.ResolveForExport(ctx, idList, adrsummary.ExportMode(mode), !noCache)
	if err != nil {
		return nil, model, "", err
	}
	out := make(map[string]exporter.Summary, len(resolution.Summaries))
	for id, summary := range resolution.Summaries {
		out[id] = exporter.Summary{Text: summary.Summary}
	}
	if resolution.Used || mode == exporter.SummaryOff {
		return out, model, "", nil
	}
	return out, model, resolution.Reason, nil
}
