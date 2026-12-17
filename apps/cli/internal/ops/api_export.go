package ops

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrsummary"
	"github.com/romankreisel/decision-forge/pkg/api"
	"github.com/romankreisel/decision-forge/pkg/config"
	exporter "github.com/romankreisel/decision-forge/pkg/export"
)

const (
	maxExportZipBytes   = 128 << 20
	maxExportPrintBytes = 64 << 20
)

// printExceedsLimit reports whether a generated print document is over the
// browser-friendly size cap.
func printExceedsLimit(size int) bool { return size > maxExportPrintBytes }

// exportFormat validates the requested artifact format; the zero value keeps
// the existing ZIP behavior.
func exportFormat(value string) (string, error) {
	switch value {
	case "", "zip":
		return "zip", nil
	case "print":
		return "print", nil
	default:
		return "", fmt.Errorf("%w: invalid format %q (valid: zip, print)", exporter.ErrInvalidOption, value)
	}
}

// exportSnapshot is the read-only corpus view shared by catalog, plan, and the
// asynchronous job. It never triggers a model call.
type exportSnapshot struct {
	projectRoot string
	adrDir      string
	cfg         *config.Config
	entries     []*adr.FSAdr
	adrs        []*adr.ADR
	paths       map[string]string
	graph       *adr.ReferenceGraph
	model       string
}

func (h *APIHandler) loadExportSnapshot() (*exportSnapshot, error) {
	svc, err := h.projectService()
	if err != nil {
		return nil, err
	}
	entries, err := svc.Repo().AllWithPaths()
	if err != nil {
		return nil, api.MapRepositoryError(err)
	}
	// The unwired handler (tests and spec generation) has no project config to
	// read; use the OpenRouter defaults for cache-key resolution only. Export AI
	// availability still requires a project root and a configured provider.
	cfg := &config.Config{AISettings: config.AISettings{AIProvider: config.ProviderOpenRouter}}
	if h.projectRoot != "" {
		cfg, err = config.Load(h.projectRoot)
		if err != nil {
			return nil, huma.Error422UnprocessableEntity(err.Error())
		}
	}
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
	return &exportSnapshot{
		projectRoot: svc.ProjectRoot(),
		adrDir:      svc.ADRDir(),
		cfg:         cfg,
		entries:     entries,
		adrs:        adrs,
		paths:       paths,
		graph:       adr.BuildReferenceGraph(adrs, filenames),
		model:       strings.TrimSpace(cfg.EffectiveAISummaryModel()),
	}, nil
}

func (s *exportSnapshot) input(summaries map[string]exporter.Summary, note string) exporter.Input {
	return exporter.Input{
		ProjectRoot:  s.projectRoot,
		AdrDir:       s.adrDir,
		ADRs:         s.adrs,
		Paths:        s.paths,
		Graph:        s.graph,
		Summaries:    summaries,
		SummaryModel: s.model,
		SummaryNote:  note,
	}
}

// cachedExportSummaries indexes current summary sidecars by ADR UUID. It reads
// only the existing cache: plan and catalog must stay fast and must never call
// a model. pkg/adrsummary does not expose a read-only Cached API yet, so the
// sidecar format is read here as the minimal adapter.
func (h *APIHandler) cachedExportSummaries(s *exportSnapshot) map[string]adrsummary.Summary {
	if s == nil || s.model == "" {
		return nil
	}
	byHash := make(map[string]adrsummary.Summary)
	dir := filepath.Join(s.adrDir, adrsummary.DirName)
	if entries, err := os.ReadDir(dir); err == nil {
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.Contains(name, ".summary.") || !strings.EqualFold(filepath.Ext(name), ".json") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				continue
			}
			var sidecar struct {
				Model   string `json:"model"`
				SHA256  string `json:"sha256"`
				Summary string `json:"summary"`
			}
			if err := json.Unmarshal(data, &sidecar); err != nil {
				continue
			}
			if sidecar.Model != s.model || sidecar.SHA256 == "" || strings.TrimSpace(sidecar.Summary) == "" {
				continue
			}
			byHash[sidecar.SHA256] = adrsummary.Summary{Summary: sidecar.Summary}
		}
	}
	if len(byHash) == 0 {
		return nil
	}
	out := make(map[string]adrsummary.Summary)
	for _, entry := range s.entries {
		if entry.Frontmatter.ID == "" {
			continue
		}
		data, err := os.ReadFile(entry.Path)
		if err != nil {
			continue
		}
		digest := sha256.Sum256(data)
		if summary, ok := byHash[hex.EncodeToString(digest[:])]; ok {
			out[entry.Frontmatter.ID] = summary
		}
	}
	return out
}

func (h *APIHandler) exportAIAvailable(s *exportSnapshot) bool {
	if s == nil || s.cfg == nil || !s.cfg.AIEnabled {
		return false
	}
	if h.projectRoot == "" {
		return false
	}
	providerName := strings.TrimSpace(s.cfg.AIProvider)
	if providerName == "" {
		return false
	}
	if providerName == config.ProviderFake {
		return true
	}
	_, err := h.resolveProviderKey(s.cfg, providerName)
	return err == nil
}

func exportRequestOptions(req api.ExportRequest) (exporter.Options, error) {
	mode, err := exporter.ParseSummaryMode(req.Summaries)
	if err != nil {
		return exporter.Options{}, err
	}
	if req.Language != "" && req.Language != "en" && req.Language != "de" {
		return exporter.Options{}, fmt.Errorf("%w: language must be en or de", exporter.ErrInvalidOption)
	}
	statuses := exporter.DefaultStatuses()
	if req.Statuses != nil {
		// Preserve an explicit empty slice: nil means "default accepted", while
		// an empty non-nil slice means "no status seeds".
		statuses = make([]string, len(*req.Statuses))
		copy(statuses, *req.Statuses)
	}
	search := true
	if req.Search != nil {
		search = *req.Search
	}
	return exporter.Options{
		Title:          req.Title,
		Language:       req.Language,
		Search:         search,
		Summaries:      mode,
		NoSummaryCache: req.NoSummaryCache,
		Statuses:       statuses,
		Include:        append([]string(nil), req.Include...),
		Exclude:        append([]string(nil), req.Exclude...),
		Exact:          req.Exact,
		Now:            time.Now().UTC(),
	}, nil
}

func exportSummaryState(mode exporter.SummaryMode, cached bool) string {
	if mode == exporter.SummaryOff {
		return "off"
	}
	if cached {
		return "cached"
	}
	return "missing"
}

func summaryPlanReason(mode exporter.SummaryMode, cached, missing int, aiAvailable bool) string {
	switch mode {
	case exporter.SummaryOff:
		return "summaries are disabled"
	case exporter.SummaryRequire:
		if missing == 0 {
			return "all selected ADRs have current summaries"
		}
		if aiAvailable {
			return fmt.Sprintf("%d selected ADR(s) need generation", missing)
		}
		return "summaries are required but unavailable"
	default:
		if missing == 0 {
			return "using cached summaries"
		}
		if aiAvailable {
			return fmt.Sprintf("%d selected ADR(s) need generation", missing)
		}
		return "cached summaries are incomplete and AI is unavailable; summaries will be omitted"
	}
}

func applySummaryPlan(plan *exporter.SummaryPlan, aiAvailable bool) {
	plan.AIAvailable = aiAvailable
	plan.WillGenerate = plan.Missing > 0 && aiAvailable &&
		(plan.Mode == exporter.SummaryAuto || plan.Mode == exporter.SummaryRequire)
	plan.Used = plan.Mode != exporter.SummaryOff && plan.Missing == 0
	plan.Reason = summaryPlanReason(plan.Mode, plan.Cached, plan.Missing, aiAvailable)
}

func planSummaryWarnings(summary exporter.SummaryPlan) []api.ExportWarningBody {
	if summary.Mode == exporter.SummaryOff || summary.Missing == 0 {
		return nil
	}
	if summary.Mode == exporter.SummaryRequire && !summary.AIAvailable {
		return []api.ExportWarningBody{{
			Code:    "summariesRequired",
			Message: "AI summaries are required but no provider is available for this project",
		}}
	}
	if summary.Mode == exporter.SummaryAuto && !summary.AIAvailable {
		return []api.ExportWarningBody{{
			Code:    "summaryFallback",
			Message: "cached summaries are incomplete and AI is unavailable; summaries will be omitted",
		}}
	}
	return nil
}

func toExportWarnings(warnings []exporter.Warning) []api.ExportWarningBody {
	out := make([]api.ExportWarningBody, 0, len(warnings))
	for _, warning := range warnings {
		out = append(out, api.ExportWarningBody{
			Code:    warning.Code,
			Message: warning.Message,
			ADRID:   warning.ADRID,
		})
	}
	return out
}

func sortExportADRs(adrs []*adr.ADR) []*adr.ADR {
	out := append([]*adr.ADR(nil), adrs...)
	order := make(map[string]int, len(exporter.StatusOrder))
	for i, status := range exporter.StatusOrder {
		order[status] = i
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if order[a.Frontmatter.Status] != order[b.Frontmatter.Status] {
			return order[a.Frontmatter.Status] < order[b.Frontmatter.Status]
		}
		if a.Frontmatter.Date != b.Frontmatter.Date {
			return a.Frontmatter.Date > b.Frontmatter.Date
		}
		if strings.ToLower(a.Title) != strings.ToLower(b.Title) {
			return strings.ToLower(a.Title) < strings.ToLower(b.Title)
		}
		return a.Frontmatter.ID < b.Frontmatter.ID
	})
	return out
}

func catalogEdges(graph *adr.ReferenceGraph) []api.ExportCatalogEdge {
	if graph == nil {
		return nil
	}
	seen := make(map[string]bool)
	out := make([]api.ExportCatalogEdge, 0)
	for from, edges := range graph.Out {
		for _, edge := range edges {
			key := from + "\x00" + edge.To + "\x00" + string(edge.Kind) + "\x00" + edge.Anchor
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, api.ExportCatalogEdge{
				From: from, To: edge.To, Kind: string(edge.Kind), Anchor: edge.Anchor,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].From != out[j].From {
			return out[i].From < out[j].From
		}
		if out[i].To != out[j].To {
			return out[i].To < out[j].To
		}
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Anchor < out[j].Anchor
	})
	return out
}

func toExportRoleMembers(members []adr.RoleMember) []api.ExportCatalogRoleMember {
	if len(members) == 0 {
		return nil
	}
	out := make([]api.ExportCatalogRoleMember, 0, len(members))
	for _, member := range members {
		out = append(out, api.ExportCatalogRoleMember{Name: member.Name, Email: member.Email, Stance: member.Stance})
	}
	return out
}

// GetExportCatalog returns the ADR metadata, directed reference edges, and
// cached summary availability used by the SPA to select locally.
func (h *APIHandler) GetExportCatalog(_ context.Context, _ *api.ExportCatalogInput) (*api.ExportCatalogOutput, error) {
	snapshot, err := h.loadExportSnapshot()
	if err != nil {
		return nil, err
	}
	cached := h.cachedExportSummaries(snapshot)
	items := make([]api.ExportCatalogItem, 0, len(snapshot.adrs))
	cachedCount := 0
	for _, a := range sortExportADRs(snapshot.adrs) {
		_, hasSummary := cached[a.Frontmatter.ID]
		if hasSummary {
			cachedCount++
		}
		items = append(items, api.ExportCatalogItem{
			ID:             a.Frontmatter.ID,
			Title:          a.Title,
			Status:         a.Frontmatter.Status,
			Date:           a.Frontmatter.Date,
			Labels:         fromLabels(a.Frontmatter.Labels),
			SupersededBy:   a.Frontmatter.SupersededBy,
			Notes:          a.Frontmatter.Notes,
			DecisionMakers: toExportRoleMembers(a.Frontmatter.DecisionMakers),
			Consulted:      toExportRoleMembers(a.Frontmatter.Consulted),
			Informed:       toExportRoleMembers(a.Frontmatter.Informed),
			HasSummary:     hasSummary,
			SummaryState:   exportSummaryState(exporter.SummaryAuto, hasSummary),
		})
	}
	missing := len(items) - cachedCount
	return &api.ExportCatalogOutput{Body: api.ExportCatalogBody{
		Items:      items,
		Edges:      catalogEdges(snapshot.graph),
		Unresolved: catalogUnresolved(snapshot.graph),
		Summaries: api.ExportCatalogSummaryBody{
			Model:       snapshot.model,
			AIAvailable: h.exportAIAvailable(snapshot),
			Cached:      cachedCount,
			Missing:     missing,
		},
	}}, nil
}

func catalogUnresolved(graph *adr.ReferenceGraph) []api.ExportUnresolvedReference {
	if graph == nil {
		return nil
	}
	out := make([]api.ExportUnresolvedReference, 0, len(graph.Unresolved))
	for _, ref := range graph.Unresolved {
		out = append(out, api.ExportUnresolvedReference{
			From: ref.From, Kind: string(ref.Kind), Destination: ref.Destination,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].From != out[j].From {
			return out[i].From < out[j].From
		}
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Destination < out[j].Destination
	})
	return out
}

// PlanExport resolves the selection synchronously. It never renders and never
// calls a model, and it returns 200 with an empty plan when nothing is selected.
func (h *APIHandler) PlanExport(_ context.Context, input *api.PlanExportInput) (*api.PlanExportOutput, error) {
	snapshot, err := h.loadExportSnapshot()
	if err != nil {
		return nil, err
	}
	opts, err := exportRequestOptions(input.Body)
	if err != nil {
		return nil, huma.Error400BadRequest(err.Error())
	}
	cached := h.cachedExportSummaries(snapshot)
	aiAvailable := h.exportAIAvailable(snapshot)
	planSummaries := summaryMapForPlan(cached, opts.Summaries)
	plan, err := exporter.PlanSelection(snapshot.input(planSummaries, ""), opts)
	if errors.Is(err, exporter.ErrNoADRs) {
		return &api.PlanExportOutput{Body: h.emptyExportPlan(snapshot, cached, opts, aiAvailable)}, nil
	}
	if err != nil {
		return nil, mapExportPlanError(err)
	}
	applySummaryPlan(&plan.Summaries, aiAvailable)
	included := make(map[string]exporter.IncludedADR, len(plan.Included))
	for _, item := range plan.Included {
		included[item.ID] = item
	}
	items := make([]api.ExportPlanItem, 0, len(snapshot.adrs))
	lockedCount := 0
	for _, a := range sortExportADRs(snapshot.adrs) {
		item := api.ExportPlanItem{
			ID:           a.Frontmatter.ID,
			Title:        a.Title,
			Status:       a.Frontmatter.Status,
			Date:         a.Frontmatter.Date,
			SummaryState: exportSummaryState(opts.Summaries, cachedHas(cached, a.Frontmatter.ID)),
		}
		if selected, ok := included[a.Frontmatter.ID]; ok {
			item.Selected = true
			item.Reason = selected.Reason
			item.LockReferrers = append([]string(nil), selected.LockedBy...)
			item.Locked = len(selected.LockedBy) > 0
			if item.Locked {
				lockedCount++
			}
		}
		items = append(items, item)
	}
	warnings := toExportWarnings(plan.Warnings)
	warnings = append(warnings, planSummaryWarnings(plan.Summaries)...)
	return &api.PlanExportOutput{Body: api.ExportPlanBody{
		Items:     items,
		Summaries: toSummaryPlanBody(plan.Summaries),
		Warnings:  warnings,
		Counts: api.ExportPlanCountsBody{
			Total:    len(snapshot.adrs),
			Selected: len(plan.Included),
			Locked:   lockedCount,
		},
	}}, nil
}

func summaryMapForPlan(cached map[string]adrsummary.Summary, mode exporter.SummaryMode) map[string]exporter.Summary {
	if mode == exporter.SummaryOff {
		return nil
	}
	out := make(map[string]exporter.Summary, len(cached))
	for id, summary := range cached {
		out[id] = exporter.Summary{Text: summary.Summary}
	}
	return out
}

func cachedHas(cached map[string]adrsummary.Summary, id string) bool {
	_, ok := cached[id]
	return ok
}

func toSummaryPlanBody(plan exporter.SummaryPlan) api.ExportSummaryPlanBody {
	return api.ExportSummaryPlanBody{
		Mode:         string(plan.Mode),
		Model:        plan.Model,
		Cached:       plan.Cached,
		Missing:      plan.Missing,
		AIAvailable:  plan.AIAvailable,
		WillGenerate: plan.WillGenerate,
		Used:         plan.Used,
		Reason:       plan.Reason,
	}
}

func (h *APIHandler) emptyExportPlan(snapshot *exportSnapshot, cached map[string]adrsummary.Summary, opts exporter.Options, aiAvailable bool) api.ExportPlanBody {
	items := make([]api.ExportPlanItem, 0, len(snapshot.adrs))
	for _, a := range sortExportADRs(snapshot.adrs) {
		items = append(items, api.ExportPlanItem{
			ID:           a.Frontmatter.ID,
			Title:        a.Title,
			Status:       a.Frontmatter.Status,
			Date:         a.Frontmatter.Date,
			SummaryState: exportSummaryState(opts.Summaries, cachedHas(cached, a.Frontmatter.ID)),
		})
	}
	plan := exporter.SummaryPlan{Mode: opts.Summaries, Model: snapshot.model}
	plan.AIAvailable = aiAvailable
	plan.Reason = "no ADRs selected"
	return api.ExportPlanBody{
		Items:     items,
		Summaries: toSummaryPlanBody(plan),
		Counts:    api.ExportPlanCountsBody{Total: len(snapshot.adrs)},
	}
}

func mapExportPlanError(err error) error {
	switch {
	case errors.Is(err, exporter.ErrSelectionLocked):
		return huma.Error422UnprocessableEntity(err.Error())
	case errors.Is(err, exporter.ErrInvalidOption):
		return huma.Error400BadRequest(err.Error())
	case errors.Is(err, exporter.ErrNoADRs):
		return huma.Error400BadRequest(err.Error())
	default:
		return huma.Error500InternalServerError(err.Error())
	}
}

// ExportSite starts an asynchronous, session-owned export job and returns 202.
func (h *APIHandler) ExportSite(ctx context.Context, input *api.ExportSiteInput) (*api.ExportSiteOutput, error) {
	if _, err := exportRequestOptions(input.Body); err != nil {
		return nil, huma.Error400BadRequest(err.Error())
	}
	if _, err := exportFormat(input.Body.Format); err != nil {
		return nil, huma.Error400BadRequest(err.Error())
	}
	sessionID := api.SessionIDFromContext(ctx)
	job, err := apiExportJobManager().start(sessionID, func(jobCtx context.Context, job *exportJob) *api.ExportJobErrorBody {
		return h.runExportJob(jobCtx, job, input.Body)
	})
	if errors.Is(err, errExportJobsBusy) {
		return nil, huma.Error409Conflict("too many export jobs are running; wait for one to finish")
	}
	if err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	}
	return &api.ExportSiteOutput{Body: api.ExportSiteBody{
		JobID:     job.id,
		StatusURL: exportJobStatusURL(job.id),
	}}, nil
}

func (h *APIHandler) runExportJob(ctx context.Context, job *exportJob, req api.ExportRequest) *api.ExportJobErrorBody {
	job.setProgress("selection", 0, 0, "resolving the ADR selection")
	snapshot, err := h.loadExportSnapshot()
	if err != nil {
		return &api.ExportJobErrorBody{Code: "project_unavailable", Message: err.Error()}
	}
	opts, err := exportRequestOptions(req)
	if err != nil {
		return &api.ExportJobErrorBody{Code: "invalid_option", Message: err.Error()}
	}
	cached := h.cachedExportSummaries(snapshot)
	planSummaries := summaryMapForPlan(cached, opts.Summaries)
	plan, err := exporter.PlanSelection(snapshot.input(planSummaries, ""), opts)
	if err != nil {
		return exportJobFailure(err)
	}
	included := make(map[string]bool, len(plan.Included))
	for _, item := range plan.Included {
		included[item.ID] = true
	}
	if len(included) == 0 {
		return &api.ExportJobErrorBody{Code: "no_adrs", Message: "no ADRs selected for export"}
	}

	job.setProgress("summaries", 0, len(included), "resolving AI summaries")
	summaries, note, failure := h.resolveJobSummaries(ctx, snapshot, included, opts.Summaries, !req.NoSummaryCache)
	if failure != nil {
		return failure
	}
	if ctx.Err() != nil {
		return nil
	}
	job.setProgress("summaries", len(included), len(included), "AI summaries resolved")

	format, err := exportFormat(req.Format)
	if err != nil {
		return &api.ExportJobErrorBody{Code: "invalid_option", Message: err.Error()}
	}
	if format == "print" {
		return h.runPrintExport(ctx, job, snapshot, summaries, note, opts, included)
	}
	return h.runZipExport(ctx, job, snapshot, summaries, note, opts, included)
}

func (h *APIHandler) runZipExport(ctx context.Context, job *exportJob, snapshot *exportSnapshot, summaries map[string]exporter.Summary, note string, opts exporter.Options, included map[string]bool) *api.ExportJobErrorBody {
	job.setProgress("rendering", 0, len(included), "rendering site pages")
	sink := exporter.NewZipSink("adr-site", maxExportZipBytes)
	result, err := exporter.Generate(ctx, snapshot.input(summaries, note), opts, sink)
	if err != nil {
		return exportJobFailure(err)
	}
	if err := sink.Close(); err != nil {
		return exportJobFailure(err)
	}
	job.setProgress("rendering", len(included), len(included), "site pages rendered")
	job.setProgress("packaging", len(included), len(included), "finalizing the ZIP archive")

	file, err := os.CreateTemp("", "df-adr-site-*.zip")
	if err != nil {
		return &api.ExportJobErrorBody{Code: "zip_failed", Message: fmt.Sprintf("create temporary archive: %v", err)}
	}
	path := file.Name()
	if _, err := file.Write(sink.Bytes()); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return &api.ExportJobErrorBody{Code: "zip_failed", Message: fmt.Sprintf("write temporary archive: %v", err)}
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return &api.ExportJobErrorBody{Code: "zip_failed", Message: fmt.Sprintf("close temporary archive: %v", err)}
	}
	_ = os.Chmod(path, 0o600)

	job.addWarnings(toExportWarnings(result.Warnings))
	job.setArtifact(path, "zip", &api.ExportJobResultBody{
		Format:      "zip",
		Included:    len(result.Included),
		Files:       len(result.Files),
		Attachments: result.Attachments,
		OutputBytes: int64(len(sink.Bytes())),
		SummaryUsed: result.Summaries.Used,
	})
	return nil
}

func (h *APIHandler) runPrintExport(ctx context.Context, job *exportJob, snapshot *exportSnapshot, summaries map[string]exporter.Summary, note string, opts exporter.Options, included map[string]bool) *api.ExportJobErrorBody {
	job.setProgress("rendering", 0, len(included), "rendering the print document")
	data, result, err := exporter.GeneratePrint(ctx, snapshot.input(summaries, note), opts)
	if err != nil {
		return exportJobFailure(err)
	}
	if printExceedsLimit(len(data)) {
		return &api.ExportJobErrorBody{
			Code:    "print_too_large",
			Message: "the print document exceeds the 64 MiB limit; reduce the selection or use dfcli export site",
		}
	}
	job.setProgress("rendering", len(included), len(included), "print document rendered")
	job.setProgress("packaging", len(included), len(included), "writing the print document")

	file, err := os.CreateTemp("", "df-adr-print-*.html")
	if err != nil {
		return &api.ExportJobErrorBody{Code: "print_failed", Message: fmt.Sprintf("create temporary print document: %v", err)}
	}
	path := file.Name()
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return &api.ExportJobErrorBody{Code: "print_failed", Message: fmt.Sprintf("write temporary print document: %v", err)}
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return &api.ExportJobErrorBody{Code: "print_failed", Message: fmt.Sprintf("close temporary print document: %v", err)}
	}
	_ = os.Chmod(path, 0o600)

	job.addWarnings(toExportWarnings(result.Warnings))
	job.setArtifact(path, "print", &api.ExportJobResultBody{
		Format:      "print",
		Included:    len(result.Included),
		Files:       len(result.Files),
		Attachments: result.Attachments,
		OutputBytes: int64(len(data)),
		SummaryUsed: result.Summaries.Used,
	})
	return nil
}

// resolveJobSummaries implements the all-or-nothing summary rules: off means
// none; auto omits all summaries (with a warning note) when no provider is
// available or generation is incomplete; require fails with summaries_required.
func (h *APIHandler) resolveJobSummaries(ctx context.Context, snapshot *exportSnapshot, included map[string]bool, mode exporter.SummaryMode, writeCache bool) (map[string]exporter.Summary, string, *api.ExportJobErrorBody) {
	if mode == exporter.SummaryOff {
		return nil, "summaries are disabled", nil
	}
	var provider adrsummary.Completer
	if h.exportAIAvailable(snapshot) {
		if p, _, _, err := h.chatProviderFactory(ctx); err == nil {
			provider = p
		}
	}
	service := adrsummary.NewService(snapshot.adrDir, snapshot.model, provider)
	ids := make([]string, 0, len(included))
	for id := range included {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	resolution, err := service.ResolveForExport(ctx, ids, adrsummary.ExportMode(mode), writeCache)
	if err != nil {
		if ctx.Err() != nil {
			return nil, "", nil
		}
		if mode == exporter.SummaryRequire {
			return nil, "", &api.ExportJobErrorBody{Code: "summaries_required", Message: err.Error()}
		}
		return nil, "summary generation failed; summaries were omitted", nil
	}
	if resolution.Used || mode == exporter.SummaryOff {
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

func exportJobFailure(err error) *api.ExportJobErrorBody {
	switch {
	case errors.Is(err, exporter.ErrSelectionLocked):
		return &api.ExportJobErrorBody{Code: "selection_locked", Message: err.Error()}
	case errors.Is(err, exporter.ErrNoADRs):
		return &api.ExportJobErrorBody{Code: "no_adrs", Message: err.Error()}
	case errors.Is(err, exporter.ErrInvalidOption):
		return &api.ExportJobErrorBody{Code: "invalid_option", Message: err.Error()}
	case errors.Is(err, exporter.ErrOutputTooLarge):
		return &api.ExportJobErrorBody{Code: "zip_too_large", Message: "the export exceeds the 128 MiB browser download limit; use dfcli export site"}
	default:
		return &api.ExportJobErrorBody{Code: "export_failed", Message: err.Error()}
	}
}

// GetExportJob returns the current state of one session-owned job.
func (h *APIHandler) GetExportJob(ctx context.Context, input *api.ExportJobInput) (*api.GetExportJobOutput, error) {
	job, err := apiExportJobManager().lookup(api.SessionIDFromContext(ctx), input.JobID)
	if err != nil {
		return nil, huma.Error404NotFound("export job not found or expired; start a new export")
	}
	return &api.GetExportJobOutput{Body: job.snapshot()}, nil
}

// DownloadExportJob streams the finished ZIP once the job has succeeded.
func (h *APIHandler) DownloadExportJob(ctx context.Context, input *api.ExportJobInput) (*huma.StreamResponse, error) {
	file, size, err := apiExportJobManager().openDownload(api.SessionIDFromContext(ctx), input.JobID)
	if err != nil {
		return nil, mapExportArtifactError(err, "download")
	}
	return &huma.StreamResponse{Body: func(streamCtx huma.Context) {
		defer file.Close()
		streamCtx.SetHeader("Content-Type", "application/zip")
		streamCtx.SetHeader("Content-Disposition", `attachment; filename="adr-site.zip"`)
		streamCtx.SetHeader("Cache-Control", "no-store")
		streamCtx.SetHeader("X-Content-Type-Options", "nosniff")
		streamCtx.SetHeader("Content-Length", strconv.FormatInt(size, 10))
		_, _ = io.Copy(streamCtx.BodyWriter(), file)
	}}, nil
}

// PrintExportJob streams the merged print-ready HTML once the job has
// succeeded. It is ephemeral and session-owned, exactly like the ZIP.
func (h *APIHandler) PrintExportJob(ctx context.Context, input *api.ExportJobInput) (*huma.StreamResponse, error) {
	file, size, err := apiExportJobManager().openPrint(api.SessionIDFromContext(ctx), input.JobID)
	if err != nil {
		return nil, mapExportArtifactError(err, "print")
	}
	return &huma.StreamResponse{Body: func(streamCtx huma.Context) {
		defer file.Close()
		streamCtx.SetHeader("Content-Type", "text/html; charset=utf-8")
		streamCtx.SetHeader("Content-Disposition", `inline; filename="adr-print.html"`)
		streamCtx.SetHeader("Cache-Control", "no-store")
		streamCtx.SetHeader("X-Content-Type-Options", "nosniff")
		streamCtx.SetHeader("Referrer-Policy", "no-referrer")
		streamCtx.SetHeader("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data: https: http:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'; script-src 'none'")
		streamCtx.SetHeader("Content-Length", strconv.FormatInt(size, 10))
		_, _ = io.Copy(streamCtx.BodyWriter(), file)
	}}, nil
}

// mapExportArtifactError keeps the download and print endpoints on the same
// 404/409/410 contract and reports a format mismatch as a conflict.
func mapExportArtifactError(err error, artifact string) error {
	switch {
	case errors.Is(err, errExportJobExpired):
		return huma.Error410Gone("export job expired; start a new export")
	case errors.Is(err, errExportJobWrongFormat):
		return huma.Error409Conflict("export job was created with the other artifact format")
	case errors.Is(err, errExportJobNotReady):
		return huma.Error409Conflict("export job is not ready to " + artifact)
	default:
		return huma.Error404NotFound("export job not found or expired; start a new export")
	}
}

// CancelExportJob cancels a queued/running job or cleans up a finished one.
func (h *APIHandler) CancelExportJob(ctx context.Context, input *api.ExportJobInput) (*api.CancelExportJobOutput, error) {
	canceled, err := apiExportJobManager().cancel(api.SessionIDFromContext(ctx), input.JobID)
	if err != nil {
		return nil, huma.Error404NotFound("export job not found or expired")
	}
	return &api.CancelExportJobOutput{Body: api.CancelExportJobBody{Canceled: canceled}}, nil
}
