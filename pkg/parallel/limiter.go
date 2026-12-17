// Package parallel provides small concurrency primitives shared by the
// sidecar refresh paths.
package parallel

import "context"

// Limiter bounds concurrent provider calls. A nil Limiter is unlimited.
type Limiter chan struct{}

// New returns a limiter with the given capacity. Values below one are treated
// as one so a misconfigured caller cannot deadlock.
func New(limit int) Limiter {
	if limit < 1 {
		limit = 1
	}
	return make(Limiter, limit)
}

// Acquire blocks until a slot is free or ctx ends.
func (l Limiter) Acquire(ctx context.Context) error {
	if l == nil {
		return nil
	}
	select {
	case l <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Release frees one slot.
func (l Limiter) Release() {
	if l != nil {
		<-l
	}
}
