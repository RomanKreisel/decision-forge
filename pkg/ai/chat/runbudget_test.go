package chat

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRunBudgetExpires(t *testing.T) {
	t.Parallel()
	b := newRunBudget(context.Background(), 30*time.Millisecond)
	defer b.Stop()
	select {
	case <-b.Done():
		if !errors.Is(b.Err(), context.DeadlineExceeded) {
			t.Fatalf("Err = %v, want deadline exceeded", b.Err())
		}
	case <-time.After(time.Second):
		t.Fatal("budget did not expire")
	}
}

func TestRunBudgetPauseExtendsTheActiveTime(t *testing.T) {
	t.Parallel()
	b := newRunBudget(context.Background(), 500*time.Millisecond)
	defer b.Stop()

	b.Pause()
	select {
	case <-b.Done():
		t.Fatal("budget expired while paused")
	case <-time.After(600 * time.Millisecond):
	}
	b.Resume()

	select {
	case <-b.Done():
		if !errors.Is(b.Err(), context.DeadlineExceeded) {
			t.Fatalf("Err = %v, want deadline exceeded", b.Err())
		}
	case <-time.After(time.Second):
		t.Fatal("budget did not expire after resume")
	}
}

func TestRunBudgetParentCancellation(t *testing.T) {
	t.Parallel()
	parent, cancel := context.WithCancel(context.Background())
	b := newRunBudget(parent, time.Minute)
	defer b.Stop()
	cancel()
	select {
	case <-b.Done():
		if !errors.Is(b.Err(), context.Canceled) {
			t.Fatalf("Err = %v, want canceled", b.Err())
		}
	case <-time.After(time.Second):
		t.Fatal("budget did not observe parent cancellation")
	}
}

func TestRunBudgetStopDoesNotLeak(t *testing.T) {
	t.Parallel()
	b := newRunBudget(context.Background(), time.Minute)
	b.Stop()
	b.Stop()
	if !errors.Is(b.Err(), context.Canceled) {
		t.Fatalf("Err = %v, want canceled", b.Err())
	}
}
