package chat

import (
	"context"
	"sync"
	"time"
)

// runBudget is a context that cancels after an active-time budget. Unlike
// context.WithTimeout, the budget can be paused while a human is answering an
// interview question, so think time never consumes the model/tool timeout.
type runBudget struct {
	parent context.Context

	mu        sync.Mutex
	remaining time.Duration
	deadline  time.Time
	timer     *time.Timer
	paused    bool
	finished  bool
	stopped   bool
	err       error
	done      chan struct{}
	stop      chan struct{}
}

// newRunBudget starts a budget with the given active timeout.
func newRunBudget(parent context.Context, timeout time.Duration) *runBudget {
	b := &runBudget{
		parent:    parent,
		remaining: timeout,
		deadline:  time.Now().Add(timeout),
		done:      make(chan struct{}),
		stop:      make(chan struct{}),
	}
	b.timer = time.AfterFunc(timeout, b.expire)
	go b.watchParent()
	return b
}

// Deadline implements context.Context.
func (b *runBudget) Deadline() (time.Time, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.deadline, true
}

// Done implements context.Context.
func (b *runBudget) Done() <-chan struct{} { return b.done }

// Err implements context.Context.
func (b *runBudget) Err() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.err
}

// Value implements context.Context.
func (b *runBudget) Value(key any) any { return b.parent.Value(key) }

// Pause stops the active-time clock. It is a no-op after the budget finished.
func (b *runBudget) Pause() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.finished || b.paused {
		return
	}
	b.paused = true
	if b.timer != nil {
		b.timer.Stop()
		b.timer = nil
	}
	b.remaining = time.Until(b.deadline)
}

// Resume restarts the active-time clock with the remaining budget. It is a
// no-op unless the budget is currently paused.
func (b *runBudget) Resume() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.finished || !b.paused {
		return
	}
	b.paused = false
	if b.remaining <= 0 {
		b.finishLocked(context.DeadlineExceeded)
		return
	}
	b.deadline = time.Now().Add(b.remaining)
	b.timer = time.AfterFunc(b.remaining, b.expire)
}

// Stop releases the timer and parent watcher at the end of a run.
func (b *runBudget) Stop() {
	b.mu.Lock()
	if b.stopped {
		b.mu.Unlock()
		return
	}
	b.stopped = true
	close(b.stop)
	if !b.finished {
		b.finishLocked(context.Canceled)
	}
	b.mu.Unlock()
}

func (b *runBudget) expire() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.finished || b.paused {
		return
	}
	b.finishLocked(context.DeadlineExceeded)
}

func (b *runBudget) watchParent() {
	select {
	case <-b.parent.Done():
		b.mu.Lock()
		if !b.finished {
			b.finishLocked(b.parent.Err())
		}
		b.mu.Unlock()
	case <-b.stop:
	}
}

// finishLocked records the terminal error and closes Done. The caller holds mu.
func (b *runBudget) finishLocked(err error) {
	if b.finished {
		return
	}
	b.finished = true
	b.err = err
	if b.timer != nil {
		b.timer.Stop()
		b.timer = nil
	}
	close(b.done)
}
