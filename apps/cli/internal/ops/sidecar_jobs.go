package ops

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/romankreisel/decision-forge/pkg/api"
	"github.com/romankreisel/decision-forge/pkg/workspace"
)

const (
	sidecarJobTTL           = time.Hour
	maxConcurrentSidecarJob = 1
	sidecarJobSweepInterval = 30 * time.Second
)

var (
	errSidecarJobNotFound = errors.New("sidecar recalculation job not found")
	errSidecarJobBusy     = errors.New("a sidecar recalculation is already running")
)

type sidecarJobState string

const (
	sidecarJobQueued    sidecarJobState = "queued"
	sidecarJobRunning   sidecarJobState = "running"
	sidecarJobSucceeded sidecarJobState = "succeeded"
	sidecarJobFailed    sidecarJobState = "failed"
)

// sidecarJob is one in-memory, session-owned sidecar rebuild. Its mutex
// protects every mutable field; manager locking and job locking are always
// taken in the manager-then-job order.
type sidecarJob struct {
	id        string
	sessionID string
	createdAt time.Time
	expiresAt time.Time
	now       func() time.Time

	cancel context.CancelFunc

	mu        sync.Mutex
	state     sidecarJobState
	updatedAt time.Time
	progress  api.SidecarRecalculationProgressBody
	status    api.MaintenanceStatusBody
	result    *api.SidecarRecalculationResultBody
	failure   *api.SidecarRecalculationErrorBody
}

func (j *sidecarJob) setStatus(status api.MaintenanceStatusBody) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.status = status
	j.updatedAt = j.now()
}

// advance records one completed ADR and the freshly measured cache inventory.
// The status and the percentage move in the same lock so a poll never observes
// a new percentage with stale cache bytes.
func (j *sidecarJob) advance(percent float64, completed, total int, message string, cache workspace.ScopeStatus) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.progress = api.SidecarRecalculationProgressBody{
		Percent: percent, Completed: completed, Total: total, Message: message,
	}
	replaced := false
	for index := range j.status.Scopes {
		if j.status.Scopes[index].Scope != workspace.ScopeCache {
			continue
		}
		j.status.Scopes[index].Count = cache.Count
		j.status.Scopes[index].Bytes = cache.Bytes
		replaced = true
		break
	}
	if !replaced {
		j.status.Scopes = append(j.status.Scopes, api.MaintenanceScopeStatus{
			Scope: workspace.ScopeCache, Count: cache.Count, Bytes: cache.Bytes,
		})
	}
	j.updatedAt = j.now()
}

func (j *sidecarJob) setSucceeded(result *api.SidecarRecalculationResultBody) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.state == sidecarJobFailed {
		return
	}
	j.state = sidecarJobSucceeded
	j.result = result
	j.progress.Percent = 100
	if j.progress.Total > 0 {
		j.progress.Completed = j.progress.Total
	}
	j.progress.Message = "sidecars recalculated"
	j.updatedAt = j.now()
}

func (j *sidecarJob) setFailed(failure *api.SidecarRecalculationErrorBody) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.state = sidecarJobFailed
	j.failure = failure
	j.updatedAt = j.now()
}

func (j *sidecarJob) snapshot() api.SidecarRecalculationJobBody {
	j.mu.Lock()
	defer j.mu.Unlock()
	status := api.MaintenanceStatusBody{
		ADRDir:      j.status.ADRDir,
		Scopes:      append([]api.MaintenanceScopeStatus(nil), j.status.Scopes...),
		Diagnostics: append([]api.DiagnosticBody(nil), j.status.Diagnostics...),
	}
	body := api.SidecarRecalculationJobBody{
		JobID:     j.id,
		State:     string(j.state),
		Progress:  j.progress,
		Status:    status,
		Result:    j.result,
		CreatedAt: j.createdAt.UTC().Format(time.RFC3339),
		UpdatedAt: j.updatedAt.UTC().Format(time.RFC3339),
		ExpiresAt: j.expiresAt.UTC().Format(time.RFC3339),
	}
	if j.failure != nil {
		copied := *j.failure
		body.Error = &copied
	}
	return body
}

func (j *sidecarJob) terminal() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.state == sidecarJobSucceeded || j.state == sidecarJobFailed
}

// sidecarJobManager owns the process-wide sidecar rebuild. Jobs are keyed by an
// unguessable UUID and visible only to the session that created them.
type sidecarJobManager struct {
	*jobManager[sidecarJob]
}

func newSidecarJobManager(ttl time.Duration, max int) *sidecarJobManager {
	m := &sidecarJobManager{}
	m.jobManager = newJobManager(ttl, max, sidecarJobSweepInterval, jobManagerConfig[sidecarJob]{
		jobID:     func(job *sidecarJob) string { return job.id },
		sessionID: func(job *sidecarJob) string { return job.sessionID },
		expiresAt: func(job *sidecarJob) time.Time { return job.expiresAt },
		terminal:  func(job *sidecarJob) bool { return job.terminal() },
		cancel: func(job *sidecarJob) {
			if job.cancel != nil {
				job.cancel()
			}
		},
	})
	return m
}

var (
	apiSidecarJobsOnce sync.Once
	apiSidecarJobs     *sidecarJobManager
)

func apiSidecarJobManager() *sidecarJobManager {
	apiSidecarJobsOnce.Do(func() {
		apiSidecarJobs = newSidecarJobManager(sidecarJobTTL, maxConcurrentSidecarJob)
	})
	return apiSidecarJobs
}

// Shutdown cancels every running sidecar job and stops the sweeper. Active
// passes stop writing sidecars before the server drains on shutdown.
func (m *sidecarJobManager) Shutdown() {
	m.jobManager.shutdown(func(job *sidecarJob) {
		job.mu.Lock()
		cancel := job.cancel
		job.mu.Unlock()
		if cancel != nil {
			cancel()
		}
	})
}

// start registers a job and runs it in the background. run reports a stable
// failure; returning a nil failure means the job succeeded.
func (m *sidecarJobManager) start(sessionID string, run func(ctx context.Context, job *sidecarJob) (*api.SidecarRecalculationResultBody, *api.SidecarRecalculationErrorBody)) (*sidecarJob, error) {
	return m.jobManager.start(errSidecarJobBusy, func(now time.Time, id string, cancel context.CancelFunc) *sidecarJob {
		return &sidecarJob{
			id:        id,
			sessionID: sessionID,
			createdAt: now,
			expiresAt: now.Add(m.ttl),
			now:       m.now,
			cancel:    cancel,
			state:     sidecarJobQueued,
			updatedAt: now,
			progress:  api.SidecarRecalculationProgressBody{Percent: 0, Message: "waiting to start"},
		}
	}, func(ctx context.Context, job *sidecarJob) {
		job.mu.Lock()
		if job.state != sidecarJobQueued {
			job.mu.Unlock()
			return
		}
		job.state = sidecarJobRunning
		job.updatedAt = job.now()
		job.mu.Unlock()
		result, failure := run(ctx, job)
		if ctx.Err() != nil {
			return
		}
		if failure != nil {
			job.setFailed(failure)
			return
		}
		job.setSucceeded(result)
	})
}

func (m *sidecarJobManager) lookup(sessionID, id string) (*sidecarJob, error) {
	return m.jobManager.find(sessionID, id, errSidecarJobNotFound)
}

func sidecarJobStatusURL(id string) string {
	return "/api/maintenance/recalculate-sidecars/" + id
}
