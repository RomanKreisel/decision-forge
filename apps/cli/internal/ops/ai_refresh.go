package ops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/romankreisel/decision-forge/pkg/adrsummary"
	"github.com/romankreisel/decision-forge/pkg/parallel"
	"github.com/romankreisel/decision-forge/pkg/rag"
	"github.com/romankreisel/decision-forge/pkg/secrets"
)

// AIRefreshOptions configures `dfcli ai refresh`.
type AIRefreshOptions struct {
	Only           string
	Full           bool
	DryRun         bool
	Threads        int
	Format         string
	Store          secrets.Store
	runtimeFactory aiRuntimeFactory
}

type aiRefreshJSON struct {
	Mode           string   `json:"mode"`
	DryRun         bool     `json:"dryRun"`
	ADRCount       int      `json:"adrCount"`
	Scopes         []string `json:"scopes"`
	Summaries      int      `json:"summaries"`
	Embeddings     int      `json:"embeddings"`
	SummaryModel   string   `json:"summaryModel,omitempty"`
	EmbeddingModel string   `json:"embeddingModel,omitempty"`
}

// RunAIRefresh rebuilds disposable summary and embedding sidecars.
func RunAIRefresh(env Env, opts AIRefreshOptions) error {
	format := strings.ToLower(strings.TrimSpace(opts.Format))
	if format == "" {
		format = "text"
	}
	if format != "text" && format != "json" {
		return fmt.Errorf("unsupported format %q (valid: text, json)", opts.Format)
	}
	only := strings.ToLower(strings.TrimSpace(opts.Only))
	if only == "" {
		only = "all"
	}
	if only != "all" && only != "summaries" && only != "embeddings" {
		return fmt.Errorf("unsupported --only value %q (valid: all, summaries, embeddings)", opts.Only)
	}
	threads := opts.Threads
	if threads == 0 {
		threads = 4
	}
	if threads < 1 {
		return errors.New("--threads must be greater than zero")
	}
	proj, err := env.Project()
	if err != nil {
		return err
	}
	cfg := proj.Config
	if !cfg.AIEnabled {
		return errors.New("AI is disabled")
	}
	if strings.TrimSpace(cfg.AIProvider) == "" {
		return errors.New("choose an AI provider in Settings")
	}
	summaryModel := cfg.EffectiveAISummaryModel()
	embeddingModel := cfg.EffectiveAIEmbeddingModel()
	needsSummaries := only == "all" || only == "summaries"
	needsEmbeddings := only == "all" || only == "embeddings"
	if needsSummaries && strings.TrimSpace(summaryModel) == "" {
		return errors.New("summary refresh is unavailable: choose a summary model in Settings")
	}
	if needsEmbeddings && strings.TrimSpace(embeddingModel) == "" {
		return errors.New("embedding refresh is unavailable: choose an embedding model in Settings")
	}

	entries, err := proj.Repo.AllWithPaths()
	if err != nil {
		return err
	}
	scopes := make([]string, 0, 2)
	if needsSummaries {
		scopes = append(scopes, "summaries")
	}
	if needsEmbeddings {
		scopes = append(scopes, "embeddings")
	}
	body := aiRefreshJSON{
		Mode: "incremental", DryRun: opts.DryRun, ADRCount: len(entries), Scopes: scopes,
		SummaryModel: summaryModel, EmbeddingModel: embeddingModel,
	}
	if opts.Full {
		body.Mode = "full"
	}
	if opts.DryRun {
		return printAIRefresh(env, format, body)
	}

	store := opts.Store
	if store == nil {
		resolved, err := storeFromEnv()
		if err != nil {
			return err
		}
		store = resolved
	}
	rt, err := resolveAIForProject(context.Background(), proj.Root, store, opts.runtimeFactory, nil, aiRuntimeOptions{RequireEnabled: true, RequireKey: true})
	if err != nil {
		return fmt.Errorf("AI is unavailable: %w", err)
	}
	if needsSummaries && rt.Provider == nil {
		return errors.New("summary refresh is unavailable: no summary provider is configured")
	}
	if needsEmbeddings && rt.Embedder == nil {
		return errors.New("embedding refresh is unavailable: the selected provider has no embedding support")
	}
	summaryModel = rt.Config.EffectiveAISummaryModel()
	embeddingModel = rt.Config.EffectiveAIEmbeddingModel()
	body.SummaryModel = summaryModel
	body.EmbeddingModel = embeddingModel

	ctx := context.Background()
	switch {
	case needsSummaries && needsEmbeddings:
		body.Summaries, body.Embeddings, err = refreshBoth(ctx, env, proj, rt, summaryModel, embeddingModel, opts.Full, threads)
		if err != nil {
			return err
		}
	case needsSummaries:
		progress, finish := refreshProgress(env, "Summaries")
		body.Summaries, err = refreshSummaries(ctx, proj, rt, summaryModel, opts.Full, progress, threads, parallel.New(threads))
		finish()
		if err != nil {
			return fmt.Errorf("refresh summaries: %w", err)
		}
	case needsEmbeddings:
		progress, finish := refreshProgress(env, "Embeddings")
		body.Embeddings, err = refreshEmbeddings(ctx, proj, rt, embeddingModel, opts.Full, progress, threads, parallel.New(threads))
		finish()
		if err != nil {
			return fmt.Errorf("refresh embeddings: %w", err)
		}
	}
	return printAIRefresh(env, format, body)
}

func refreshSummaries(ctx context.Context, proj *Project, rt *aiRuntime, model string, full bool, progress func(done, total int), threads int, limiter parallel.Limiter) (int, error) {
	service := adrsummary.NewService(proj.AdrDir, model, rt.Provider)
	service.SetWorkers(threads)
	service.SetLimiter(limiter)
	if full {
		return service.RecalculateWithProgress(ctx, adrsummary.ProgressFunc(progress))
	}
	_, written, err := service.EnrichWithProgress(ctx, adrsummary.ProgressFunc(progress))
	return written, err
}

func refreshEmbeddings(ctx context.Context, proj *Project, rt *aiRuntime, model string, full bool, progress func(done, total int), threads int, limiter parallel.Limiter) (int, error) {
	service := rag.NewService(proj.AdrDir, model, rt.Embedder)
	service.SetWorkers(threads)
	service.SetLimiter(limiter)
	if full {
		return service.RecalculateWithProgress(ctx, rag.ProgressFunc(progress))
	}
	return service.EnrichWithProgress(ctx, rag.ProgressFunc(progress))
}

func refreshBoth(ctx context.Context, env Env, proj *Project, rt *aiRuntime, summaryModel, embeddingModel string, full bool, threads int) (int, int, error) {
	// Both caches maintain the same corpus .gitignore. Prepare both entries
	// before the goroutines so the concurrent Ensure calls only read it.
	if err := adrsummary.EnsureGitignore(proj.AdrDir); err != nil {
		return 0, 0, fmt.Errorf("prepare summary sidecars: %w", err)
	}
	if err := rag.EnsureCacheGitignore(proj.AdrDir); err != nil {
		return 0, 0, fmt.Errorf("prepare embedding sidecars: %w", err)
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	limiter := parallel.New(threads)
	progress := newParallelProgress(env, []string{"Summaries", "Embeddings"})
	var wg sync.WaitGroup
	var summaries, embeddings int
	var summaryErr, embeddingErr error
	wg.Add(2)
	go func() {
		defer wg.Done()
		summaries, summaryErr = refreshSummaries(runCtx, proj, rt, summaryModel, full, progress.callback("Summaries"), threads, limiter)
		if summaryErr != nil {
			cancel()
		}
	}()
	go func() {
		defer wg.Done()
		embeddings, embeddingErr = refreshEmbeddings(runCtx, proj, rt, embeddingModel, full, progress.callback("Embeddings"), threads, limiter)
		if embeddingErr != nil {
			cancel()
		}
	}()
	wg.Wait()
	progress.finish()
	// The losing scope reports context.Canceled after the first real failure;
	// prefer the actionable error.
	if summaryErr != nil && !errors.Is(summaryErr, context.Canceled) {
		return summaries, embeddings, fmt.Errorf("refresh summaries: %w", summaryErr)
	}
	if embeddingErr != nil && !errors.Is(embeddingErr, context.Canceled) {
		return summaries, embeddings, fmt.Errorf("refresh embeddings: %w", embeddingErr)
	}
	if summaryErr != nil {
		return summaries, embeddings, fmt.Errorf("refresh summaries: %w", summaryErr)
	}
	if embeddingErr != nil {
		return summaries, embeddings, fmt.Errorf("refresh embeddings: %w", embeddingErr)
	}
	return summaries, embeddings, nil
}

func refreshProgress(env Env, label string) (func(done, total int), func()) {
	if env.Stderr == nil {
		return func(int, int) {}, func() {}
	}
	tty := env.StderrIsTTY != nil && env.StderrIsTTY()
	lastTenth := -1
	printed := false
	progress := func(done, total int) {
		if total <= 0 {
			return
		}
		percent := (done*100 + total/2) / total
		if tty {
			fmt.Fprintf(env.Stderr, "\r%s: %d/%d (%d%%)", label, done, total, percent)
			printed = true
			return
		}
		tenth := percent / 10
		if done == total || done == 0 || tenth != lastTenth {
			fmt.Fprintf(env.Stderr, "%s: %d/%d (%d%%)\n", label, done, total, percent)
		}
		lastTenth = tenth
	}
	finish := func() {
		if tty && printed {
			fmt.Fprintln(env.Stderr)
		}
	}
	return progress, finish
}

type progressScope struct {
	done      int
	total     int
	lastTenth int
	started   bool
}

type parallelProgress struct {
	mu      sync.Mutex
	env     Env
	tty     bool
	order   []string
	scopes  map[string]*progressScope
	printed bool
}

func newParallelProgress(env Env, labels []string) *parallelProgress {
	p := &parallelProgress{
		env:    env,
		tty:    env.StderrIsTTY != nil && env.StderrIsTTY(),
		order:  labels,
		scopes: make(map[string]*progressScope, len(labels)),
	}
	for _, label := range labels {
		p.scopes[label] = &progressScope{lastTenth: -1}
	}
	return p
}

func (p *parallelProgress) callback(label string) func(done, total int) {
	return func(done, total int) {
		p.mu.Lock()
		defer p.mu.Unlock()
		scope := p.scopes[label]
		if scope == nil {
			return
		}
		scope.done = done
		scope.total = total
		scope.started = true
		p.renderLocked()
	}
}

func (p *parallelProgress) renderLocked() {
	if p.env.Stderr == nil {
		return
	}
	parts := make([]string, 0, len(p.order))
	shouldPrint := false
	allDone := true
	for _, label := range p.order {
		scope := p.scopes[label]
		if !scope.started {
			allDone = false
			continue
		}
		percent := 0
		if scope.total > 0 {
			percent = (scope.done*100 + scope.total/2) / scope.total
		}
		parts = append(parts, fmt.Sprintf("%s: %d/%d (%d%%)", label, scope.done, scope.total, percent))
		tenth := percent / 10
		if scope.done == scope.total || scope.done == 0 || tenth != scope.lastTenth {
			shouldPrint = true
		}
		scope.lastTenth = tenth
		if scope.done < scope.total {
			allDone = false
		}
	}
	if len(parts) == 0 {
		return
	}
	line := strings.Join(parts, " | ")
	if p.tty {
		fmt.Fprintf(p.env.Stderr, "\r%s\x1b[K", line)
		p.printed = true
		return
	}
	if shouldPrint || allDone {
		fmt.Fprintln(p.env.Stderr, line)
	}
}

func (p *parallelProgress) finish() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.tty && p.printed {
		fmt.Fprintln(p.env.Stderr)
	}
}

func printAIRefresh(env Env, format string, body aiRefreshJSON) error {
	if format == "json" {
		data, err := json.MarshalIndent(body, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(env.Stdout, string(data))
		return err
	}
	if body.DryRun {
		fmt.Fprintf(env.Stdout, "Would refresh %s for %d ADRs.\n", strings.Join(body.Scopes, " and "), body.ADRCount)
		if slices.Contains(body.Scopes, "summaries") && body.SummaryModel != "" {
			fmt.Fprintf(env.Stdout, "Summary model: %s\n", body.SummaryModel)
		}
		if slices.Contains(body.Scopes, "embeddings") && body.EmbeddingModel != "" {
			fmt.Fprintf(env.Stdout, "Embedding model: %s\n", body.EmbeddingModel)
		}
		return nil
	}
	if body.Mode != "full" && body.Summaries == 0 && body.Embeddings == 0 {
		fmt.Fprintln(env.Stdout, "All selected sidecars are already up to date.")
		return nil
	}
	fmt.Fprintf(env.Stdout, "Refreshed %d summaries and %d embeddings for %d ADRs.\n", body.Summaries, body.Embeddings, body.ADRCount)
	return nil
}
