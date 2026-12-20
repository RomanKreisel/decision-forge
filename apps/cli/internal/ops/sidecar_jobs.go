package ops

import (
	"context"
	"errors"
	"sync"
	"time"
	"uuid"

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
	mu   sync.Mutex
	jobs map[string]*sidecarJob
	max  int
	ttl  time.Duration
	now  func() time.Time
	stop chan struct{}
	once sync.Once
	wg   sync.WaitGroup
}

func newSidecarJobManager(ttl time.Duration, max int) *sidecarJobManager {
	m := &sidecarJobManager{
		jobs: make(map[string]*sidecarJob),
		max:  max,
		ttl:  ttl,
		now:  time.Now,
		stop: make(chan struct{}),
	}
	go m.sweepLoop()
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

func (m *sidecarJobManager) Stop() {
	m.once.Do(func() { close(m.stop) })
}

// Shutdown cancels every running sidecar job and stops the sweeper. Active
// passes stop writing sidecars before the server drains on shutdown.
func (m *sidecarJobManager) Shutdown() {
	m.Stop()
	m.mu.Lock()
	jobs := make([]*sidecarJob, 0, len(m.jobs))
	for id, job := range m.jobs {
		jobs = append(jobs, job)
		delete(m.jobs, id)
	}
	m.mu.Unlock()
	for _, job := range jobs {
		job.mu.Lock()
		cancel := job.cancel
		job.mu.Unlock()
		if cancel != nil {
			cancel()
		}
	}
	m.wg.Wait()
}

func (m *sidecarJobManager) sweepLoop() {
	ticker := time.NewTicker(sidecarJobSweepInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			m.sweep()
		case <-m.stop:
			return
		}
	}
}

func (m *sidecarJobManager) sweep() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
}

func (m *sidecarJobManager) sweepLocked(now time.Time) {
	for id, job := range m.jobs {
		if now.Before(job.expiresAt) {
			continue
		}
		if job.cancel != nil {
			job.cancel()
		}
		delete(m.jobs, id)
	}
}

func (m *sidecarJobManager) runningLocked() int {
	count := 0
	for _, job := range m.jobs {
		if !job.terminal() {
			count++
		}
	}
	return count
}

// start registers a job and runs it in the background. run reports a stable
// failure; returning a nil failure means the job succeeded.
func (m *sidecarJobManager) start(sessionID string, run func(ctx context.Context, job *sidecarJob) (*api.SidecarRecalculationResultBody, *api.SidecarRecalculationErrorBody)) (*sidecarJob, error) {
	now := m.now()
	m.mu.Lock()
	m.sweepLocked(now)
	if m.runningLocked() >= m.max {
		m.mu.Unlock()
		return nil, errSidecarJobBusy
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &sidecarJob{
		id:        uuid.New().String(),
		sessionID: sessionID,
		createdAt: now,
		expiresAt: now.Add(m.ttl),
		now:       m.now,
		cancel:    cancel,
		state:     sidecarJobQueued,
		updatedAt: now,
		progress:  api.SidecarRecalculationProgressBody{Percent: 0, Message: "waiting to start"},
	}
	m.jobs[job.id] = job
	m.mu.Unlock()

	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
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
	}()
	return job, nil
}

func (m *sidecarJobManager) lookup(sessionID, id string) (*sidecarJob, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	job, ok := m.jobs[id]
	if !ok || job.sessionID != sessionID {
		return nil, errSidecarJobNotFound
	}
	return job, nil
}

func sidecarJobStatusURL(id string) string {
	return "/api/maintenance/recalculate-sidecars/" + id
}
