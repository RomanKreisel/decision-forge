package parallel

import (
	"context"
	"errors"
	"testing"
)

func TestLimiterBoundsAndReleases(t *testing.T) {
	limiter := New(2)
	ctx := context.Background()
	if err := limiter.Acquire(ctx); err != nil {
		t.Fatal(err)
	}
	if err := limiter.Acquire(ctx); err != nil {
		t.Fatal(err)
	}

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := limiter.Acquire(canceled); !errors.Is(err, context.Canceled) {
		t.Fatalf("third acquire = %v, want context.Canceled", err)
	}

	limiter.Release()
	if err := limiter.Acquire(ctx); err != nil {
		t.Fatalf("acquire after release: %v", err)
	}
	limiter.Release()
	limiter.Release()
}

func TestNilLimiterIsUnlimited(t *testing.T) {
	var limiter Limiter
	if err := limiter.Acquire(context.Background()); err != nil {
		t.Fatal(err)
	}
	limiter.Release()
}
