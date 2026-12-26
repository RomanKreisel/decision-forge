package ops

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/danielgtaylor/huma/v2"
	"github.com/romankreisel/decision-forge/pkg/adrsummary"
	"github.com/romankreisel/decision-forge/pkg/api"
	"github.com/romankreisel/decision-forge/pkg/rag"
	"github.com/romankreisel/decision-forge/pkg/workspace"
)

// GetMaintenanceStatus reports the inventory of derived local state.
func (h *APIHandler) GetMaintenanceStatus(ctx context.Context, input *api.MaintenanceStatusInput) (*api.MaintenanceStatusOutput, error) {
	svc, err := h.projectService()
	if err != nil {
		return nil, err
	}
	status, err := svc.Status()
	if err != nil {
		return nil, api.MapRepositoryError(err)
	}
	return &api.MaintenanceStatusOutput{Body: maintenanceStatusToBody(status)}, nil
}

func maintenanceStatusToBody(status workspace.MaintenanceStatus) api.MaintenanceStatusBody {
	body := api.MaintenanceStatusBody{
		ADRDir:      status.ADRDir,
		Scopes:      make([]api.MaintenanceScopeStatus, 0, len(status.Scopes)),
		Diagnostics: make([]api.DiagnosticBody, 0, len(status.Diagnostics)),
	}
	for _, scope := range status.Scopes {
		body.Scopes = append(body.Scopes, api.MaintenanceScopeStatus{Scope: scope.Scope, Count: scope.Count, Bytes: scope.Bytes})
	}
	for _, diagnostic := range status.Diagnostics {
		body.Diagnostics = append(body.Diagnostics, api.DiagnosticBody{Path: diagnostic.Path, Kind: string(diagnostic.Kind), Message: diagnostic.Message})
	}
	return body
}

// Cleanup removes the requested maintenance scopes.
func (h *APIHandler) Cleanup(ctx context.Context, input *api.CleanupInput) (*api.CleanupOutput, error) {
	svc, err := h.projectService()
	if err != nil {
		return nil, err
	}
	if !input.Body.DryRun && cleanupTouchesChatState(input.Body.Scopes) && h.chatRunActive() {
		return nil, huma.Error409Conflict("a chat run is active; wait for it to finish before clearing chat state")
	}
	// Clearing the cache must stay available while automatic sidecar updates
	// are on. Stop an active automatic pass first so it cannot write sidecars
	// into the directory while cleanup removes them.
	if h.sidecarUpdater != nil && !input.Body.DryRun && input.Body.Confirm && cleanupTouchesCache(input.Body.Scopes) {
		h.sidecarUpdater.Pause(ctx)
		defer h.sidecarUpdater.Resume()
	}
	result, err := svc.Cleanup(workspace.CleanupRequest{
		Scopes:  input.Body.Scopes,
		DryRun:  input.Body.DryRun,
		Confirm: input.Body.Confirm,
		Force:   input.Body.Force,
	})
	if errors.Is(err, workspace.ErrConfirmationRequired) || errors.Is(err, workspace.ErrPendingChanges) {
		return nil, huma.Error409Conflict(err.Error())
	}
	if err != nil {
		return nil, api.MapRepositoryError(err)
	}
	body := api.CleanupResultBody{DryRun: result.DryRun, Results: make([]api.CleanupScopeResult, 0, len(result.Results))}
	for _, entry := range result.Results {
		body.Results = append(body.Results, api.CleanupScopeResult{
			Scope: entry.Scope, Deleted: entry.Deleted, Bytes: entry.Bytes, Settled: entry.Settled,
		})
	}
	return &api.CleanupOutput{Body: body}, nil
}

func cleanupTouchesCache(scopes []string) bool {
	for _, scope := range scopes {
		if strings.EqualFold(strings.TrimSpace(scope), workspace.ScopeCache) {
			return true
		}
	}
	return false
}

func cleanupTouchesChatState(scopes []string) bool {
	for _, scope := range scopes {
		if strings.EqualFold(strings.TrimSpace(scope), workspace.ScopeChatState) {
			return true
		}
	}
	return false
}

// chatRunActive checks the stable chat service without building wiring for a
// project whose chat has never been used.
func (h *APIHandler) chatRunActive() bool {
	h.chatMu.Lock()
	runner := h.chatRunner
	h.chatMu.Unlock()
	return runner != nil && runner.Active()
}

func (h *APIHandler) sidecarAutoUpdateOn() bool {
	if h.projectRoot == "" {
		return false
	}
	cfg, err := h.loadConfig()
	return err == nil && cfg.SidecarAutoUpdateOn()
}

// RecalculateSidecars starts an asynchronous, session-owned sidecar update.
// Mode "missing" creates only missing or outdated sidecars; the default "all"
// rebuilds every sidecar after clearing the cache. Manual updates are refused
// while automatic background updating is enabled.
func (h *APIHandler) RecalculateSidecars(ctx context.Context, input *api.RecalculateSidecarsInput) (*api.RecalculateSidecarsOutput, error) {
	if h.sidecarAutoUpdateOn() {
		return nil, huma.Error409Conflict("disable automatic sidecar updates in Settings before updating sidecars manually")
	}
	mode := strings.ToLower(strings.TrimSpace(input.Mode))
	if mode == "" {
		mode = "all"
	}
	if mode != "all" && mode != "missing" {
		return nil, huma.Error422UnprocessableEntity("unsupported sidecar update mode (valid: all, missing)")
	}
	svc, err := h.projectService()
	if err != nil {
		return nil, err
	}
	rt, err := h.resolveAI(ctx, aiRuntimeOptions{RequireEnabled: true, RequireKey: true})
	if err != nil {
		return nil, huma.Error503ServiceUnavailable("sidecar recalculation is unavailable: " + err.Error())
	}
	switch {
	case rt.Embedder == nil:
		return nil, huma.Error503ServiceUnavailable("sidecar recalculation is unavailable: the selected provider has no embedding support")
	case rt.Config.EffectiveAIEmbeddingModel() == "":
		return nil, huma.Error503ServiceUnavailable("sidecar recalculation is unavailable: choose an embedding model in Settings")
	case rt.Config.EffectiveAISummaryModel() == "":
		return nil, huma.Error503ServiceUnavailable("sidecar recalculation is unavailable: choose a summary model in Settings")
	}
	var paths []string
	if mode == "all" {
		entries, _, err := svc.List()
		if err != nil {
			return nil, api.MapRepositoryError(err)
		}
		paths = make([]string, 0, len(entries))
		for _, entry := range entries {
			if entry.Path != "" {
				paths = append(paths, entry.Path)
			}
		}
	}

	job, err := apiSidecarJobManager().start(api.SessionIDFromContext(ctx), func(jobCtx context.Context, job *sidecarJob) (*api.SidecarRecalculationResultBody, *api.SidecarRecalculationErrorBody) {
		if mode == "missing" {
			return h.runMissingSidecarUpdate(jobCtx, job, svc, rt)
		}
		return h.runSidecarRecalculation(jobCtx, job, svc, rt, paths)
	})
	if errors.Is(err, errSidecarJobBusy) {
		return nil, huma.Error409Conflict("a sidecar recalculation is already running; wait for it to finish")
	}
	if err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	}
	return &api.RecalculateSidecarsOutput{Body: api.RecalculateSidecarsBody{
		JobID:     job.id,
		StatusURL: sidecarJobStatusURL(job.id),
	}}, nil
}

// GetRecalculateSidecarsJob returns the current percentage, status inventory,
// and result or failure of one sidecar rebuild.
func (h *APIHandler) GetRecalculateSidecarsJob(ctx context.Context, input *api.RecalculateSidecarsJobInput) (*api.GetRecalculateSidecarsJobOutput, error) {
	job, err := apiSidecarJobManager().lookup(api.SessionIDFromContext(ctx), input.JobID)
	if errors.Is(err, errSidecarJobNotFound) {
		return nil, huma.Error404NotFound("sidecar recalculation job not found")
	}
	if err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	}
	return &api.GetRecalculateSidecarsJobOutput{Body: job.snapshot()}, nil
}

// runSidecarRecalculation processes one ADR at a time so every ADR contributes
// the same percentage points and the cache inventory is refreshed after each
// completed ADR.
func (h *APIHandler) runSidecarRecalculation(ctx context.Context, job *sidecarJob, svc *workspace.Service, rt *aiRuntime, paths []string) (*api.SidecarRecalculationResultBody, *api.SidecarRecalculationErrorBody) {
	adrDir := svc.ADRDir()
	// Fail before deleting anything when the corpus cannot hold sidecars.
	if err := rag.EnsureCacheGitignore(adrDir); err != nil {
		return nil, sidecarJobFailure("prepare_cache", err, rt.Key)
	}
	if err := adrsummary.EnsureGitignore(adrDir); err != nil {
		return nil, sidecarJobFailure("prepare_cache", err, rt.Key)
	}
	// A full recalculation replaces the disposable cache. Clearing first drops
	// sidecars for old models, stale content, and deleted ADRs; a failed run is
	// still safe because every sidecar regenerates lazily.
	if _, err := svc.Cleanup(workspace.CleanupRequest{Scopes: []string{workspace.ScopeCache}, Confirm: true}); err != nil {
		return nil, sidecarJobFailure("cleanup_failed", err, rt.Key)
	}
	status, err := svc.Status()
	if err != nil {
		return nil, sidecarJobFailure("status_failed", err, rt.Key)
	}
	job.setStatus(maintenanceStatusToBody(status))

	embedder := rag.NewService(adrDir, rt.Config.EffectiveAIEmbeddingModel(), rt.Embedder)
	summarizer := adrsummary.NewService(adrDir, rt.Config.EffectiveAISummaryModel(), rt.Provider)
	total := len(paths)
	completed := 0
	embeddings := 0
	summaries := 0
	for _, path := range paths {
		if ctx.Err() != nil {
			return nil, nil
		}
		if err := embedder.RecalculateOne(ctx, path); err != nil {
			return nil, sidecarJobFailure("embedding_failed", err, rt.Key)
		}
		embeddings++
		if _, err := summarizer.RecalculateOne(ctx, path); err != nil {
			return nil, sidecarJobFailure("summary_failed", err, rt.Key)
		}
		summaries++
		completed++
		percent := 100.0
		if total > 0 {
			percent = math.Round(float64(completed)*1000/float64(total)) / 10
		}
		cache, err := svc.CacheStatus()
		if err != nil {
			return nil, sidecarJobFailure("status_failed", err, rt.Key)
		}
		job.advance(percent, completed, total, fmt.Sprintf("recalculated %d of %d ADRs", completed, total), cache)
	}
	if total == 0 {
		cache, err := svc.CacheStatus()
		if err != nil {
			return nil, sidecarJobFailure("status_failed", err, rt.Key)
		}
		job.advance(100, 0, 0, "no ADRs to recalculate", cache)
	}
	return &api.SidecarRecalculationResultBody{Embeddings: embeddings, Summaries: summaries}, nil
}

// runMissingSidecarUpdate creates only missing or outdated sidecars without
// clearing the cache. Progress reports written ADR sidecars across both
// scopes; the cache inventory is refreshed with each step.
func (h *APIHandler) runMissingSidecarUpdate(ctx context.Context, job *sidecarJob, svc *workspace.Service, rt *aiRuntime) (*api.SidecarRecalculationResultBody, *api.SidecarRecalculationErrorBody) {
	entries, _, err := svc.List()
	if err != nil {
		return nil, sidecarJobFailure("status_failed", err, rt.Key)
	}
	status, err := svc.Status()
	if err != nil {
		return nil, sidecarJobFailure("status_failed", err, rt.Key)
	}
	job.setStatus(maintenanceStatusToBody(status))

	total := len(entries) * 2
	var progressMu sync.Mutex
	summaryDone, embeddingDone := 0, 0
	report := func() {
		progressMu.Lock()
		defer progressMu.Unlock()
		completed := summaryDone + embeddingDone
		percent := 100.0
		if total > 0 {
			percent = math.Round(float64(completed)*1000/float64(total)) / 10
		}
		cache, cacheErr := svc.CacheStatus()
		if cacheErr != nil {
			return
		}
		job.advance(percent, completed, total, fmt.Sprintf("updated %d of %d sidecars", completed, total), cache)
	}
	embeddings, summaries, err := updateMissingSidecars(ctx, svc.ADRDir(), sidecarUpdateOptions{
		SummaryModel:   rt.Config.EffectiveAISummaryModel(),
		Provider:       rt.Provider,
		EmbeddingModel: rt.Config.EffectiveAIEmbeddingModel(),
		Embedder:       rt.Embedder,
		Workers:        2,
		SummaryProgress: func(done, _ int) {
			progressMu.Lock()
			summaryDone = done
			progressMu.Unlock()
			report()
		},
		EmbeddingProgress: func(done, _ int) {
			progressMu.Lock()
			embeddingDone = done
			progressMu.Unlock()
			report()
		},
	})
	if err != nil {
		if ctx.Err() != nil {
			return nil, nil
		}
		return nil, sidecarJobFailure("update_failed", err, rt.Key)
	}
	if total == 0 {
		cache, cacheErr := svc.CacheStatus()
		if cacheErr != nil {
			return nil, sidecarJobFailure("status_failed", cacheErr, rt.Key)
		}
		job.advance(100, 0, 0, "no sidecars to update", cache)
	}
	return &api.SidecarRecalculationResultBody{Embeddings: embeddings, Summaries: summaries}, nil
}

func sidecarJobFailure(code string, err error, key string) *api.SidecarRecalculationErrorBody {
	return &api.SidecarRecalculationErrorBody{Code: code, Message: sanitizeTestDetail(err.Error(), key)}
}
