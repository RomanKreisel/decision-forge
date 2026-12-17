package ops

import (
	"testing"
	"time"

	"github.com/romankreisel/decision-forge/pkg/api"
	"github.com/romankreisel/decision-forge/pkg/workspace"
)

func TestSidecarJobAdvanceUpdatesProgressAndCacheStatusTogether(t *testing.T) {
	job := &sidecarJob{
		now: time.Now,
		status: api.MaintenanceStatusBody{
			Scopes: []api.MaintenanceScopeStatus{
				{Scope: workspace.ScopeOrphans},
				{Scope: workspace.ScopeCache, Count: 0},
			},
		},
	}

	job.advance(25, 1, 4, "recalculated 1 of 4 ADRs", workspace.ScopeStatus{
		Scope: workspace.ScopeCache, Count: 2, Bytes: 2048,
	})

	body := job.snapshot()
	if body.Progress.Percent != 25 || body.Progress.Completed != 1 || body.Progress.Total != 4 {
		t.Errorf("progress = %+v, want 1/4 at 25%%", body.Progress)
	}
	if len(body.Status.Scopes) != 2 {
		t.Fatalf("scopes = %+v, want the original two entries", body.Status.Scopes)
	}
	cache := body.Status.Scopes[1]
	if cache.Scope != workspace.ScopeCache || cache.Count != 2 || cache.Bytes != 2048 {
		t.Errorf("cache scope = %+v, want the refreshed inventory", cache)
	}
}

func TestSidecarJobSucceededReportsCompleteProgress(t *testing.T) {
	job := &sidecarJob{now: time.Now, state: sidecarJobRunning}
	job.advance(50, 1, 2, "recalculated 1 of 2 ADRs", workspace.ScopeStatus{
		Scope: workspace.ScopeCache, Count: 2, Bytes: 1024,
	})
	job.setSucceeded(&api.SidecarRecalculationResultBody{Embeddings: 2, Summaries: 2})

	body := job.snapshot()
	if body.State != string(sidecarJobSucceeded) || body.Progress.Percent != 100 || body.Progress.Completed != 2 {
		t.Errorf("succeeded body = %+v", body)
	}
	if body.Result == nil || body.Result.Embeddings != 2 || body.Result.Summaries != 2 {
		t.Errorf("result = %+v", body.Result)
	}
}
