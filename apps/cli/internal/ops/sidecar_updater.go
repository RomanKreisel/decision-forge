package ops

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/romankreisel/decision-forge/pkg/adrsummary"
	"github.com/romankreisel/decision-forge/pkg/parallel"
	"github.com/romankreisel/decision-forge/pkg/rag"
)

// sidecarUpdateOptions describes one incremental sidecar pass. Only missing or
// outdated entries are written; current sidecars and the rest of the cache are
// left untouched.
type sidecarUpdateOptions struct {
	SummaryModel      string
	Provider          adrsummary.Completer
	EmbeddingModel    string
	Embedder          rag.Embedder
	Workers           int
	SummaryProgress   adrsummary.ProgressFunc
	EmbeddingProgress rag.ProgressFunc
}

// updateMissingSidecars runs summary and embedding enrichment concurrently for
// the scopes whose model and client are available. It returns the number of
// sidecars actually written. Both services share one limiter so a background
// pass cannot monopolize provider concurrency.
func updateMissingSidecars(ctx context.Context, adrDir string, opts sidecarUpdateOptions) (embeddings, summaries int, err error) {
	useSummaries := strings.TrimSpace(opts.SummaryModel) != "" && opts.Provider != nil
	useEmbeddings := strings.TrimSpace(opts.EmbeddingModel) != "" && opts.Embedder != nil
	if !useSummaries && !useEmbeddings {
		return 0, 0, nil
	}
	// Both caches maintain the same corpus .gitignore. Prepare both entries
	// before the goroutines so concurrent writes never race on the file.
	if useSummaries {
		if err := adrsummary.EnsureGitignore(adrDir); err != nil {
			return 0, 0, fmt.Errorf("prepare summary sidecars: %w", err)
		}
	}
	if useEmbeddings {
		if err := rag.EnsureCacheGitignore(adrDir); err != nil {
			return 0, 0, fmt.Errorf("prepare embedding sidecars: %w", err)
		}
	}

	workers := opts.Workers
	if workers < 1 {
		workers = 1
	}
	limiter := parallel.New(workers)
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var wg sync.WaitGroup
	var summaryErr, embeddingErr error
	if useSummaries {
		wg.Add(1)
		go func() {
			defer wg.Done()
			service := adrsummary.NewService(adrDir, opts.SummaryModel, opts.Provider)
			service.SetWorkers(workers)
			service.SetLimiter(limiter)
			_, summaries, summaryErr = service.EnrichWithProgress(runCtx, opts.SummaryProgress)
			if summaryErr != nil {
				cancel()
			}
		}()
	}
	if useEmbeddings {
		wg.Add(1)
		go func() {
			defer wg.Done()
			service := rag.NewService(adrDir, opts.EmbeddingModel, opts.Embedder)
			service.SetWorkers(workers)
			service.SetLimiter(limiter)
			embeddings, embeddingErr = service.EnrichWithProgress(runCtx, opts.EmbeddingProgress)
			if embeddingErr != nil {
				cancel()
			}
		}()
	}
	wg.Wait()

	// The losing scope reports context.Canceled after the first real failure;
	// prefer the actionable error.
	if summaryErr != nil && !errors.Is(summaryErr, context.Canceled) {
		return embeddings, summaries, fmt.Errorf("update summary sidecars: %w", summaryErr)
	}
	if embeddingErr != nil && !errors.Is(embeddingErr, context.Canceled) {
		return embeddings, summaries, fmt.Errorf("update embedding sidecars: %w", embeddingErr)
	}
	if summaryErr != nil {
		return embeddings, summaries, fmt.Errorf("update summary sidecars: %w", summaryErr)
	}
	if embeddingErr != nil {
		return embeddings, summaries, fmt.Errorf("update embedding sidecars: %w", embeddingErr)
	}
	return embeddings, summaries, nil
}

// sidecarUpdater runs incremental sidecar updates for a running dfcli web
// server. Triggers are coalesced; one pass runs at a time.
type sidecarUpdater struct {
	handler *APIHandler
	logf    func(string)

	ctx       context.Context
	cancel    context.CancelFunc
	triggerCh chan struct{}
	done      chan struct{}

	mu         sync.Mutex
	paused     bool
	passCancel context.CancelFunc
	passDone   chan struct{}
}

func newSidecarUpdater(handler *APIHandler, logf func(string)) *sidecarUpdater {
	ctx, cancel := context.WithCancel(context.Background())
	u := &sidecarUpdater{
		handler:   handler,
		logf:      logf,
		ctx:       ctx,
		cancel:    cancel,
		triggerCh: make(chan struct{}, 1),
		done:      make(chan struct{}),
	}
	go u.loop()
	return u
}

func (u *sidecarUpdater) loop() {
	defer close(u.done)
	for {
		select {
		case <-u.ctx.Done():
			return
		case <-u.triggerCh:
			u.mu.Lock()
			paused := u.paused
			u.mu.Unlock()
			if paused {
				continue
			}
			u.runPass()
		}
	}
}

// Trigger requests one incremental pass. Repeated triggers while a pass is
// running coalesce into one follow-up pass.
func (u *sidecarUpdater) Trigger() {
	if u == nil {
		return
	}
	u.mu.Lock()
	paused := u.paused
	u.mu.Unlock()
	if paused {
		return
	}
	select {
	case u.triggerCh <- struct{}{}:
	default:
	}
}

// Pause stops an active pass and ignores triggers until Resume. Cache cleanup
// uses it so an automatic pass cannot start while the cache directory is being
// emptied. Triggers that arrived before the pause are dropped.
func (u *sidecarUpdater) Pause(ctx context.Context) {
	if u == nil {
		return
	}
	u.mu.Lock()
	u.paused = true
	cancel := u.passCancel
	done := u.passDone
	u.mu.Unlock()
drain:
	for {
		select {
		case <-u.triggerCh:
		default:
			break drain
		}
	}
	if cancel == nil || done == nil {
		return
	}
	cancel()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

// Resume allows automatic passes again after Pause.
func (u *sidecarUpdater) Resume() {
	if u == nil {
		return
	}
	u.mu.Lock()
	u.paused = false
	u.mu.Unlock()
}

// Stop cancels any running pass and waits for the worker loop to exit.
func (u *sidecarUpdater) Stop() {
	if u == nil {
		return
	}
	u.cancel()
	<-u.done
}

// CancelRunning cancels an active pass and waits for it to stop writing
// sidecars, or until ctx is done. Saving the auto-update option off uses this
// so a daemon pass does not keep writing after the switch is disabled.
func (u *sidecarUpdater) CancelRunning(ctx context.Context) {
	if u == nil {
		return
	}
	u.mu.Lock()
	cancel := u.passCancel
	done := u.passDone
	u.mu.Unlock()
	if cancel == nil || done == nil {
		return
	}
	cancel()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

func (u *sidecarUpdater) runPass() {
	// Check the pause flag and register the pass under the same lock Pause
	// uses to register its cancellation, so a Pause that returns cannot race
	// with a pass starting afterward.
	u.mu.Lock()
	if u.paused {
		u.mu.Unlock()
		return
	}
	passCtx, cancel := context.WithCancel(u.ctx)
	done := make(chan struct{})
	u.passCancel = cancel
	u.passDone = done
	u.mu.Unlock()
	defer func() {
		cancel()
		close(done)
		u.mu.Lock()
		if u.passDone == done {
			u.passCancel = nil
			u.passDone = nil
		}
		u.mu.Unlock()
	}()

	if err := u.update(passCtx); err != nil && !errors.Is(err, context.Canceled) && u.logf != nil {
		u.logf("sidecar auto-update failed: " + err.Error())
	}
}

func (u *sidecarUpdater) update(ctx context.Context) error {
	if u.handler == nil || u.handler.projectRoot == "" {
		return nil
	}
	cfg, err := u.handler.loadConfig()
	if err != nil {
		return err
	}
	if !cfg.SidecarAutoUpdateOn() {
		return nil
	}
	rt, err := u.handler.resolveAI(ctx, aiRuntimeOptions{RequireEnabled: true, RequireKey: true})
	if err != nil {
		// AI disabled, no provider/key, or models not configured is the normal
		// unavailable state, not a background failure to report.
		return nil
	}
	embeddingModel := rt.Config.EffectiveAIEmbeddingModel()
	summaryModel := rt.Config.EffectiveAISummaryModel()
	if strings.TrimSpace(embeddingModel) == "" && strings.TrimSpace(summaryModel) == "" {
		return nil
	}
	adrDir := rt.Config.AdrDirAbs(u.handler.projectRoot)
	_, _, err = updateMissingSidecars(ctx, adrDir, sidecarUpdateOptions{
		SummaryModel:   summaryModel,
		Provider:       rt.Provider,
		EmbeddingModel: embeddingModel,
		Embedder:       rt.Embedder,
		Workers:        2,
	})
	if err != nil && rt.Key != "" {
		err = errors.New(sanitizeTestDetail(err.Error(), rt.Key))
	}
	return err
}
