package ops

import (
	"context"
	"errors"
	"sync"
	"time"
	"uuid"
)

var errJobManagerClosed = errors.New("job manager is shut down")

// jobManagerConfig describes how a generic job manager inspects and cleans
// its per-feature job values.
type jobManagerConfig[T any] struct {
	jobID      func(*T) string
	sessionID  func(*T) string
	expiresAt  func(*T) time.Time
	terminal   func(*T) bool
	cancel     func(*T)
	onExpire   func(id string, job *T, now time.Time)
	afterSweep func(now time.Time)
}

// jobManager owns in-memory, session-scoped background jobs for one feature:
// concurrency limit, TTL sweeper, ownership lookup, graceful shutdown and
// WaitGroup tracking with Add under the manager lock.
type jobManager[T any] struct {
	mu     sync.Mutex
	jobs   map[string]*T
	max    int
	ttl    time.Duration
	now    func() time.Time
	stop   chan struct{}
	once   sync.Once
	wg     sync.WaitGroup
	closed bool
	cfg    jobManagerConfig[T]
}

func newJobManager[T any](ttl time.Duration, max int, sweepInterval time.Duration, cfg jobManagerConfig[T]) *jobManager[T] {
	m := &jobManager[T]{
		jobs: make(map[string]*T),
		max:  max,
		ttl:  ttl,
		now:  time.Now,
		stop: make(chan struct{}),
		cfg:  cfg,
	}
	go m.sweepLoop(sweepInterval)
	return m
}

// Stop ends the background sweeper.
func (m *jobManager[T]) Stop() {
	m.once.Do(func() { close(m.stop) })
}

func (m *jobManager[T]) sweepLoop(interval time.Duration) {
	ticker := time.NewTicker(interval)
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

func (m *jobManager[T]) sweep() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
}

func (m *jobManager[T]) sweepLocked(now time.Time) {
	for id, job := range m.jobs {
		if now.Before(m.cfg.expiresAt(job)) {
			continue
		}
		m.cfg.cancel(job)
		if m.cfg.onExpire != nil {
			m.cfg.onExpire(id, job, now)
		}
		delete(m.jobs, id)
	}
	if m.cfg.afterSweep != nil {
		m.cfg.afterSweep(now)
	}
}

func (m *jobManager[T]) runningLocked() int {
	count := 0
	for _, job := range m.jobs {
		if !m.cfg.terminal(job) {
			count++
		}
	}
	return count
}

// start registers a job and runs it in the background. wg.Add stays under the
// manager lock so Shutdown cannot miss a job that starts concurrently.
func (m *jobManager[T]) start(
	busyErr error,
	build func(now time.Time, id string, cancel context.CancelFunc) *T,
	run func(ctx context.Context, job *T),
) (*T, error) {
	now := m.now()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil, errJobManagerClosed
	}
	m.sweepLocked(now)
	if m.runningLocked() >= m.max {
		m.mu.Unlock()
		return nil, busyErr
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := build(now, uuid.New().String(), cancel)
	m.jobs[m.cfg.jobID(job)] = job
	m.wg.Add(1)
	m.mu.Unlock()

	go func() {
		defer m.wg.Done()
		run(ctx, job)
	}()
	return job, nil
}

func (m *jobManager[T]) find(sessionID, id string, notFound error) (*T, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	job, ok := m.jobs[id]
	if !ok || m.cfg.sessionID(job) != sessionID {
		return nil, notFound
	}
	return job, nil
}

// shutdown rejects new starts, removes every job and cancels/cleans them once
// no new work can be added to the WaitGroup.
func (m *jobManager[T]) shutdown(cleanup func(*T)) {
	m.Stop()
	m.mu.Lock()
	m.closed = true
	jobs := make([]*T, 0, len(m.jobs))
	for id, job := range m.jobs {
		jobs = append(jobs, job)
		delete(m.jobs, id)
	}
	m.mu.Unlock()
	for _, job := range jobs {
		cleanup(job)
	}
	m.wg.Wait()
}
