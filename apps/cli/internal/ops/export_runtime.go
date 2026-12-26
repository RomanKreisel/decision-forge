package ops

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/adrsummary"
	"github.com/romankreisel/decision-forge/pkg/config"
	exporter "github.com/romankreisel/decision-forge/pkg/export"
)

// newExportSnapshot builds the read-only corpus view shared by the CLI export
// command and the HTTP export endpoints. The caller owns loading entries and
// configuration so each surface keeps its own error mapping and cache policy.
func newExportSnapshot(projectRoot, adrDir string, cfg *config.Config, entries []*adrstore.FSAdr) *exportSnapshot {
	adrs := make([]*adr.ADR, len(entries))
	paths := make(map[string]string, len(entries))
	filenames := make(map[string]string, len(entries))
	for i, entry := range entries {
		adrs[i] = &entry.ADR
		if entry.Frontmatter.ID != "" {
			paths[entry.Frontmatter.ID] = entry.Path
		}
		filenames[strings.ToLower(filepath.Base(entry.Path))] = entry.Frontmatter.ID
	}
	model := ""
	if cfg != nil {
		model = strings.TrimSpace(cfg.EffectiveAISummaryModel())
	}
	labelOrder := []string(nil)
	if cfg != nil {
		labelOrder = cfg.EffectiveLabels()
	}
	return &exportSnapshot{
		projectRoot: projectRoot,
		adrDir:      adrDir,
		cfg:         cfg,
		entries:     entries,
		adrs:        adrs,
		paths:       paths,
		graph:       adr.BuildReferenceGraph(adrs, filenames),
		model:       model,
		labelOrder:  labelOrder,
	}
}

// cachedExportSummaries indexes current summary sidecars by ADR UUID through
// the validated summary cache reader. It never calls a model and returns nil
// when the cache is absent or unsafe (for example a symlinked cache root).
func cachedExportSummaries(s *exportSnapshot) map[string]adrsummary.Summary {
	if s == nil || s.model == "" {
		return nil
	}
	summaries, _, err := adrsummary.NewService(s.adrDir, s.model, nil).Cached(nil)
	if err != nil || len(summaries) == 0 {
		return nil
	}
	return summaries
}

// resolveExportSummaries applies the export summary policy for a selected id
// set. It returns exporter summaries plus the fallback note; errors are left
// to callers to map to CLI errors or HTTP job errors.
func resolveExportSummaries(
	ctx context.Context,
	adrDir, model string,
	completer adrsummary.Completer,
	ids []string,
	mode exporter.SummaryMode,
	writeCache bool,
) (map[string]exporter.Summary, string, error) {
	service := adrsummary.NewService(adrDir, model, completer)
	resolution, err := service.ResolveForExport(ctx, ids, adrsummary.ExportMode(mode), writeCache)
	if err != nil {
		return nil, "", err
	}
	if resolution.Used {
		return convertSummaries(resolution.Summaries), "", nil
	}
	return nil, resolution.Reason, nil
}

func convertSummaries(in map[string]adrsummary.Summary) map[string]exporter.Summary {
	out := make(map[string]exporter.Summary, len(in))
	for id, summary := range in {
		out[id] = exporter.Summary{Text: summary.Summary}
	}
	return out
}
