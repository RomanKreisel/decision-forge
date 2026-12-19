package ops

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
	"uuid"

	"github.com/romankreisel/decision-forge/pkg/api"
)

const (
	exportJobTTL            = 15 * time.Minute
	maxConcurrentExportJobs = 2
	exportJobSweepInterval  = 30 * time.Second
	exportJobTombstoneTTL   = 15 * time.Minute
)

var (
	errExportJobNotFound    = errors.New("export job not found")
	errExportJobExpired     = errors.New("export job expired")
	errExportJobNotReady    = errors.New("export job is not ready")
	errExportJobWrongFormat = errors.New("export job has a different artifact format")
	errExportJobsBusy       = errors.New("too many export jobs are running")
)

type exportJobState string

const (
	exportJobQueued    exportJobState = "queued"
	exportJobRunning   exportJobState = "running"
	exportJobSucceeded exportJobState = "succeeded"
	exportJobFailed    exportJobState = "failed"
	exportJobCanceled  exportJobState = "canceled"
)

// exportJob is one in-memory, session-owned export run. Its mutex protects
// every mutable field; manager locking and job locking are always taken in the
// manager-then-job order.
type exportJob struct {
	id        string
	sessionID string
	createdAt time.Time
	expiresAt time.Time
	now       func() time.Time

	cancel context.CancelFunc

	mu        sync.Mutex
	state     exportJobState
	updatedAt time.Time
	progress  api.ExportJobProgressBody
	warnings  []api.ExportWarningBody
	failure   *api.ExportJobErrorBody
	// format is "zip" or "print". The matching path is the job's single
	// artifact; the other stays empty so the wrong endpoint answers 409.
	format       string
	downloadPath string
	printPath    string
	result       *api.ExportJobResultBody
}

func (j *exportJob) setProgress(stage string, completed, total int, message string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.progress = api.ExportJobProgressBody{
		Stage: stage, Completed: completed, Total: total, Message: message,
	}
	j.updatedAt = j.now()
}

func (j *exportJob) addWarnings(warnings []api.ExportWarningBody) {
	if len(warnings) == 0 {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	j.warnings = append(j.warnings, warnings...)
}

func (j *exportJob) setResult(path string, result *api.ExportJobResultBody) {
	j.setArtifact(path, "zip", result)
}

// setArtifact records the single succeeded artifact and its format. Exactly one
// path is set, which keeps /download and /print mutually exclusive.
func (j *exportJob) setArtifact(path, format string, result *api.ExportJobResultBody) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.format = format
	if format == "print" {
		j.printPath = path
		j.downloadPath = ""
	} else {
		j.downloadPath = path
		j.printPath = ""
	}
	j.result = result
}

func (j *exportJob) setSucceeded() {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.state == exportJobCanceled || j.state == exportJobFailed {
		return
	}
	j.state = exportJobSucceeded
	j.progress = api.ExportJobProgressBody{Stage: "complete", Message: "export ready"}
	j.updatedAt = j.now()
}

func (j *exportJob) setFailed(failure *api.ExportJobErrorBody) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.state == exportJobCanceled {
		return
	}
	j.state = exportJobFailed
	j.failure = failure
	j.progress = api.ExportJobProgressBody{Stage: "complete", Message: failure.Message}
	j.updatedAt = j.now()
}

func (j *exportJob) setCanceled() (string, string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.state = exportJobCanceled
	j.failure = nil
	j.progress = api.ExportJobProgressBody{Stage: "canceled", Message: "export canceled"}
	j.updatedAt = j.now()
	zipPath, printPath := j.downloadPath, j.printPath
	j.downloadPath = ""
	j.printPath = ""
	return zipPath, printPath
}

func (j *exportJob) snapshot() api.ExportJobBody {
	j.mu.Lock()
	defer j.mu.Unlock()
	body := api.ExportJobBody{
		JobID:     j.id,
		State:     string(j.state),
		Progress:  j.progress,
		Warnings:  append([]api.ExportWarningBody(nil), j.warnings...),
		CreatedAt: j.createdAt.UTC().Format(time.RFC3339),
		UpdatedAt: j.updatedAt.UTC().Format(time.RFC3339),
		ExpiresAt: j.expiresAt.UTC().Format(time.RFC3339),
		Result:    j.result,
	}
	if j.failure != nil {
		copied := *j.failure
		body.Error = &copied
	}
	if j.state == exportJobSucceeded {
		switch j.format {
		case "print":
			body.PrintURL = exportJobPrintURL(j.id)
		default:
			body.DownloadURL = exportJobDownloadURL(j.id)
		}
	}
	return body
}

func (j *exportJob) terminal() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.state == exportJobSucceeded || j.state == exportJobFailed || j.state == exportJobCanceled
}

func (j *exportJob) paths() (string, string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.downloadPath, j.printPath
}

type exportJobTombstone struct {
	sessionID string
	at        time.Time
}

// exportJobManager owns every in-memory export job for the process. Jobs are
// keyed by an unguessable UUID and are visible only to the session that created
// them. Succeeded jobs keep a short tombstone so a late download can answer 410
// instead of 404.
type exportJobManager struct {
	mu      sync.Mutex
	jobs    map[string]*exportJob
	expired map[string]exportJobTombstone
	max     int
	ttl     time.Duration
	now     func() time.Time
	stop    chan struct{}
	once    sync.Once
	wg      sync.WaitGroup
}

func newExportJobManager(ttl time.Duration, max int) *exportJobManager {
	m := &exportJobManager{
		jobs:    make(map[string]*exportJob),
		expired: make(map[string]exportJobTombstone),
		max:     max,
		ttl:     ttl,
		now:     time.Now,
		stop:    make(chan struct{}),
	}
	go m.sweepLoop()
	return m
}

// apiExportJobManager is the process-wide store used by the HTTP API. A single
// manager makes the concurrency limit global while session ownership still
// isolates jobs from each other.
var (
	apiExportJobsOnce sync.Once
	apiExportJobs     *exportJobManager
)

func apiExportJobManager() *exportJobManager {
	apiExportJobsOnce.Do(func() {
		apiExportJobs = newExportJobManager(exportJobTTL, maxConcurrentExportJobs)
	})
	return apiExportJobs
}

// Stop ends the background sweeper.
func (m *exportJobManager) Stop() {
	m.once.Do(func() { close(m.stop) })
}

// Shutdown cancels every running export job, removes its temporary artifact
// and stops the sweeper. It is called before the local server drains on
// shutdown so rendered corpus content does not outlive the process in the OS
// temp directory.
func (m *exportJobManager) Shutdown() {
	m.Stop()
	m.mu.Lock()
	jobs := make([]*exportJob, 0, len(m.jobs))
	for id, job := range m.jobs {
		jobs = append(jobs, job)
		delete(m.jobs, id)
	}
	m.expired = map[string]exportJobTombstone{}
	m.mu.Unlock()
	for _, job := range jobs {
		job.mu.Lock()
		cancel := job.cancel
		zipPath, printPath := job.downloadPath, job.printPath
		job.downloadPath = ""
		job.printPath = ""
		job.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		removeArtifacts(zipPath, printPath)
	}
	m.wg.Wait()
}

func (m *exportJobManager) sweepLoop() {
	ticker := time.NewTicker(exportJobSweepInterval)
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

func (m *exportJobManager) sweep() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
}

func (m *exportJobManager) sweepLocked(now time.Time) {
	for id, job := range m.jobs {
		if now.Before(job.expiresAt) {
			continue
		}
		job.mu.Lock()
		if job.cancel != nil {
			job.cancel()
		}
		zipPath, printPath := job.downloadPath, job.printPath
		job.downloadPath = ""
		job.printPath = ""
		state := job.state
		job.mu.Unlock()
		removeArtifacts(zipPath, printPath)
		if state == exportJobSucceeded {
			m.expired[id] = exportJobTombstone{sessionID: job.sessionID, at: now}
		}
		delete(m.jobs, id)
	}
	for id, tombstone := range m.expired {
		if now.Sub(tombstone.at) > exportJobTombstoneTTL {
			delete(m.expired, id)
		}
	}
}

func (m *exportJobManager) runningLocked() int {
	count := 0
	for _, job := range m.jobs {
		if !job.terminal() {
			count++
		}
	}
	return count
}

// start registers a job and runs it in the background. run reports a stable
// failure; returning nil means the job produced a downloadable ZIP.
func (m *exportJobManager) start(sessionID string, run func(ctx context.Context, job *exportJob) *api.ExportJobErrorBody) (*exportJob, error) {
	now := m.now()
	m.mu.Lock()
	m.sweepLocked(now)
	if m.runningLocked() >= m.max {
		m.mu.Unlock()
		return nil, errExportJobsBusy
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &exportJob{
		id:        uuid.New().String(),
		sessionID: sessionID,
		createdAt: now,
		expiresAt: now.Add(m.ttl),
		now:       m.now,
		cancel:    cancel,
		state:     exportJobQueued,
		updatedAt: now,
		progress:  api.ExportJobProgressBody{Stage: "queued", Message: "waiting to start"},
	}
	m.jobs[job.id] = job
	m.mu.Unlock()

	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		job.mu.Lock()
		if job.state != exportJobQueued {
			job.mu.Unlock()
			return
		}
		job.state = exportJobRunning
		job.updatedAt = job.now()
		job.mu.Unlock()
		failure := run(ctx, job)
		if ctx.Err() != nil {
			zipPath, printPath := job.setCanceled()
			removeArtifacts(zipPath, printPath)
			return
		}
		if failure != nil {
			job.setFailed(failure)
			return
		}
		job.setSucceeded()
	}()
	return job, nil
}

func (m *exportJobManager) lookup(sessionID, id string) (*exportJob, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	job, ok := m.jobs[id]
	if !ok || job.sessionID != sessionID {
		return nil, errExportJobNotFound
	}
	return job, nil
}

// openDownload returns an opened ZIP for a succeeded ZIP job. An expired-job
// tombstone makes the response 410 rather than 404, but only for its owner.
func (m *exportJobManager) openDownload(sessionID, id string) (*os.File, int64, error) {
	return m.openArtifact(sessionID, id, "zip")
}

// openPrint returns an opened print-ready HTML document for a succeeded print
// job with the same ownership, not-ready, and expiry semantics as a download.
func (m *exportJobManager) openPrint(sessionID, id string) (*os.File, int64, error) {
	return m.openArtifact(sessionID, id, "print")
}

func (m *exportJobManager) openArtifact(sessionID, id, format string) (*os.File, int64, error) {
	m.mu.Lock()
	m.sweepLocked(m.now())
	tombstone, tombstoned := m.expired[id]
	job, ok := m.jobs[id]
	m.mu.Unlock()
	if tombstoned && tombstone.sessionID == sessionID {
		return nil, 0, errExportJobExpired
	}
	if !ok || job.sessionID != sessionID {
		return nil, 0, errExportJobNotFound
	}
	job.mu.Lock()
	state := job.state
	jobFormat := job.format
	path := job.downloadPath
	if format == "print" {
		path = job.printPath
	}
	job.mu.Unlock()
	if state != exportJobSucceeded || path == "" {
		if state == exportJobSucceeded && jobFormat != "" && jobFormat != format {
			return nil, 0, errExportJobWrongFormat
		}
		return nil, 0, errExportJobNotReady
	}
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, 0, errExportJobExpired
		}
		return nil, 0, fmt.Errorf("open export artifact: %w", err)
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, 0, fmt.Errorf("stat export artifact: %w", err)
	}
	return file, info.Size(), nil
}

// cancel stops a queued or running job. Canceling a finished job removes it and
// its temporary file; canceling an active job records the canceled state so a
// polling client sees the final transition.
func (m *exportJobManager) cancel(sessionID, id string) (bool, error) {
	m.mu.Lock()
	m.sweepLocked(m.now())
	job, ok := m.jobs[id]
	if !ok || job.sessionID != sessionID {
		m.mu.Unlock()
		return false, errExportJobNotFound
	}
	if !job.terminal() {
		job.cancel()
		zipPath, printPath := job.setCanceled()
		m.mu.Unlock()
		removeArtifacts(zipPath, printPath)
		return true, nil
	}
	m.mu.Unlock()

	zipPath, printPath := job.paths()
	job.mu.Lock()
	canceled := job.state == exportJobCanceled
	job.mu.Unlock()
	m.mu.Lock()
	delete(m.jobs, id)
	m.mu.Unlock()
	removeArtifacts(zipPath, printPath)
	return canceled, nil
}

// removeArtifacts deletes whichever job artifact paths are non-empty.
func removeArtifacts(paths ...string) {
	for _, path := range paths {
		if path != "" {
			_ = os.Remove(path)
		}
	}
}

func exportJobStatusURL(id string) string   { return "/api/export/jobs/" + id }
func exportJobDownloadURL(id string) string { return exportJobStatusURL(id) + "/download" }
func exportJobPrintURL(id string) string    { return exportJobStatusURL(id) + "/print" }
