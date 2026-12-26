package ops

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/romankreisel/decision-forge/pkg/api"
)

func TestJobManagerRejectsStartsAfterShutdown(t *testing.T) {
	manager := newExportJobManager(time.Hour, 1)
	manager.Shutdown()
	job, err := manager.start("session", func(context.Context, *exportJob) *api.ExportJobErrorBody {
		return nil
	})
	if job != nil || !errors.Is(err, errJobManagerClosed) {
		t.Fatalf("start after shutdown = (%v, %v), want (nil, errJobManagerClosed)", job, err)
	}
}

func TestJobManagerShutdownWaitsForRunningJob(t *testing.T) {
	manager := newExportJobManager(time.Hour, 1)
	started := make(chan struct{})
	finished := make(chan struct{})
	if _, err := manager.start("session", func(ctx context.Context, _ *exportJob) *api.ExportJobErrorBody {
		close(started)
		<-ctx.Done()
		close(finished)
		return nil
	}); err != nil {
		t.Fatalf("start: %v", err)
	}
	<-started
	manager.Shutdown()
	select {
	case <-finished:
	default:
		t.Fatal("Shutdown returned before the running job observed cancellation")
	}
}
