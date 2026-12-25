package ops

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/adrsummary"
	"github.com/romankreisel/decision-forge/pkg/ai/openaicompat"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	"github.com/romankreisel/decision-forge/pkg/aisearch"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/parallel"
	"github.com/romankreisel/decision-forge/pkg/rag"
)

const (
	fallbackSummaryWorkers = 4
	fallbackExcerptRunes   = 600

	fallbackKindEmbeddings = "embeddings"
	fallbackKindOrdering   = "ordering"
)

// Stable failure kinds for semantic search, mapped to RFC 9457 problem types
// by the HTTP handler.
const (
	semanticErrorKindAIUnavailable  = "ai_unavailable"
	semanticErrorKindUnavailable    = "semantic_unavailable"
	semanticErrorKindFallbackFailed = "llm_fallback_failed"
)

// semanticSearchError is a semantic-search failure with a stable kind while
// keeping the human-readable detail used by the CLI and SPA.
type semanticSearchError struct {
	Kind   string
	Detail string
}

func (e *semanticSearchError) Error() string { return e.Detail }

func newSemanticSearchError(kind, detail string) error {
	return &semanticSearchError{Kind: kind, Detail: detail}
}

// semanticSearchOptions controls one shared semantic search. The SPA and
// adr search --semantic leave ForceAnswer false so only question-shaped
// queries get an answer. ai ask sets it true so every input is answered.
type semanticSearchOptions struct {
	ForceAnswer bool
	// Repo is the long-lived repository whose cached metadata feeds semantic
	// retrieval; nil creates a single-command repository.
	Repo *adrstore.FSAdrRepository
	// VectorIndex is the shared model-specific float32 vector cache owned by
	// the API runtime; nil lets the service keep its own private index.
	VectorIndex *rag.VectorIndex
}

func ragMetadataProvider(repo *adrstore.FSAdrRepository) rag.MetadataProvider {
	return func() ([]rag.MetadataDocument, int64, error) {
		entries, generation, err := repo.SemanticMetadata()
		if err != nil {
			return nil, 0, err
		}
		docs := make([]rag.MetadataDocument, len(entries))
		for i, entry := range entries {
			docs[i] = rag.MetadataDocument{
				ID: entry.UUID, Path: entry.Path, Filename: entry.Filename,
				Title: entry.Title, Status: entry.Status, Date: entry.Date,
				Labels: entry.Labels, ContentHash: entry.ContentHash,
				Size: entry.Size, ModTime: entry.ModTime,
			}
		}
		return docs, generation, nil
	}
}

func configuredRagService(adrDir, model string, embedder rag.Embedder, repo *adrstore.FSAdrRepository, index *rag.VectorIndex) *rag.Service {
	service := rag.NewService(adrDir, model, embedder)
	if repo != nil {
		service.SetMetadataProvider(ragMetadataProvider(repo))
	}
	if index != nil {
		service.SetVectorIndex(index)
	}
	return service
}

// semanticSearchResult is the shared result consumed by the HTTP handler and
// the CLI. It intentionally carries the full aisearch hits; the CLI drops
// bodies from its JSON projection.
type semanticSearchResult struct {
	Answer         string
	Hits           []aisearch.Hit
	Labels         map[string][]string
	EligibleCount  int
	StatusCounts   map[string]int
	Fallback       bool
	FallbackKind   string
	FallbackReason string
}

// runSemanticSearch is the one semantic-search pipeline behind the SPA search
// answer, adr search --semantic, and ai ask. Every request first attempts the
// embedding path; when embeddings are unavailable or fail it falls back to a
// summary-based LLM search for the same filtered corpus. No fallback state is
// cached, so the next search tries embeddings again.
func runSemanticSearch(ctx context.Context, projectRoot string, cfg *config.Config, rt *aiRuntime, query string, statuses []string, opts semanticSearchOptions) (*semanticSearchResult, error) {
	if strings.TrimSpace(query) == "" {
		return nil, errors.New("query is required")
	}
	if cfg == nil || rt == nil {
		return nil, newSemanticSearchError(semanticErrorKindUnavailable, "semantic search is unavailable")
	}
	embeddingModel := cfg.EffectiveAIEmbeddingModel()
	searchModel := cfg.EffectiveAISearchModel()
	if strings.TrimSpace(searchModel) == "" {
		return nil, newSemanticSearchError(semanticErrorKindUnavailable, "semantic search is unavailable: choose a search model in Settings")
	}
	if rt.Provider == nil {
		return nil, newSemanticSearchError(semanticErrorKindAIUnavailable, "semantic search is unavailable: no search provider is configured")
	}
	normalizedStatuses := normalizeSearchStatuses(statuses)
	var embeddingErr error
	switch {
	case rt.Embedder == nil:
		embeddingErr = errors.New("the selected provider has no embedding support")
	case strings.TrimSpace(embeddingModel) == "":
		embeddingErr = errors.New("choose an embedding model in Settings")
	default:
		repo := opts.Repo
		if repo == nil {
			repo = adrstore.NewFSAdrRepository(cfg.AdrDirAbs(projectRoot))
		}
		service := configuredRagService(cfg.AdrDirAbs(projectRoot), embeddingModel, rt.Embedder, repo, opts.VectorIndex)
		candidates, err := service.Search(ctx, query, normalizedStatuses)
		if err == nil {
			return organizeSemanticCandidates(ctx, projectRoot, cfg, rt, query, candidates, searchModel, opts)
		}
		embeddingErr = err
	}
	if embeddingErr != nil {
		if fatal, kind := classifyEmbeddingFailure(embeddingErr); fatal {
			return nil, newSemanticSearchError(kind, "semantic search is unavailable: "+sanitizeTestDetail(embeddingErr.Error(), rt.Key))
		}
	}
	return runSummaryFallback(ctx, projectRoot, cfg, rt, query, normalizedStatuses, searchModel, opts, embeddingErr)
}

// classifyEmbeddingFailure distinguishes configuration, authentication, and
// no-embedding-support failures from genuine embedding outages. Only genuine
// failures should trigger the whole-corpus summary fallback; the others would
// spend summary tokens on a problem the fallback cannot fix.
func classifyEmbeddingFailure(err error) (bool, string) {
	if err == nil {
		return false, ""
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return true, semanticErrorKindFallbackFailed
	}
	var httpErr *openaicompat.HTTPError
	if errors.As(err, &httpErr) {
		switch httpErr.StatusCode {
		case 401, 403:
			return true, semanticErrorKindAIUnavailable
		case 400, 404, 422:
			text := strings.ToLower(httpErr.Message + " " + httpErr.Body)
			if embeddingConfigMessage(text) {
				return true, semanticErrorKindUnavailable
			}
		}
	}
	var streamErr *provider.StreamError
	if errors.As(err, &streamErr) {
		switch streamErr.StatusCode {
		case 401, 403:
			return true, semanticErrorKindAIUnavailable
		case 400, 404, 422:
			if embeddingConfigMessage(strings.ToLower(streamErr.Message)) {
				return true, semanticErrorKindUnavailable
			}
		}
	}
	text := strings.ToLower(err.Error())
	if embeddingAuthMessage(text) {
		return true, semanticErrorKindAIUnavailable
	}
	if embeddingConfigMessage(text) {
		return true, semanticErrorKindUnavailable
	}
	return false, ""
}

func embeddingAuthMessage(text string) bool {
	for _, needle := range []string{
		"key_rejected", "unauthorized", "forbidden", "invalid api key", "incorrect api key",
		"authentication failed", "not authorized", "permission denied",
		"http 401", "http 403", "no auth credentials",
	} {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

func embeddingConfigMessage(text string) bool {
	for _, needle := range []string{
		"no embedding support", "does not support embedding", "doesn't support embedding",
		"embeddings are not supported", "embedding support", "not an embedding model",
		"embeddings are not available", "not supported for embeddings",
		"no embedding model is configured", "no embedding provider is configured",
		"embedding provider is not configured", "choose an embedding model",
		"embedding provider client is unavailable",
		"provider api key is not configured", "api key is not configured",
		"missing api key", "invalid model", "model not found", "unknown model",
		"unsupported model", "model is not available",
	} {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

// organizeSemanticCandidates is the embedding-backed path: cosine candidates
// are reordered by the search model and optionally answered.
func organizeSemanticCandidates(ctx context.Context, projectRoot string, cfg *config.Config, rt *aiRuntime, query string, candidates *rag.SearchResult, searchModel string, opts semanticSearchOptions) (*semanticSearchResult, error) {
	refs := make(map[string]string, len(candidates.Hits))
	labels := make(map[string][]string, len(candidates.Hits))
	for _, hit := range candidates.Hits {
		if hit.Reference != "" {
			refs[hit.ID] = hit.Reference
		}
		labels[hit.ID] = append([]string(nil), hit.Labels...)
	}
	result := aisearch.New(rt.Provider, searchModel, cfg.AISearchPrompt, cfg.AISearchAnswerPrompt).
		OrganizeWithOptions(ctx, query, candidates, refs, aisearch.Options{ForceAnswer: opts.ForceAnswer})
	fallbackKind := ""
	if result.Fallback {
		fallbackKind = fallbackKindOrdering
	}
	return &semanticSearchResult{
		Answer:         result.Answer,
		Hits:           result.Hits,
		Labels:         labels,
		EligibleCount:  result.EligibleCount,
		StatusCounts:   result.StatusCounts,
		Fallback:       result.Fallback,
		FallbackKind:   fallbackKind,
		FallbackReason: sanitizeTestDetail(result.FallbackReason, rt.Key),
	}, nil
}

// runSummaryFallback ranks eligible ADRs by asking the search model to choose
// from their summaries. Missing summaries for eligible ADRs are generated
// concurrently first; ADRs outside the status filter are never included.
func runSummaryFallback(ctx context.Context, projectRoot string, cfg *config.Config, rt *aiRuntime, query string, statuses []string, searchModel string, opts semanticSearchOptions, embeddingErr error) (*semanticSearchResult, error) {
	adrDir := cfg.AdrDirAbs(projectRoot)
	repo := opts.Repo
	if repo == nil {
		repo = adrstore.NewFSAdrRepository(adrDir)
	}
	entries, _, err := repo.LoadFullWithDiagnostics()
	if err != nil {
		return nil, newSemanticSearchError(semanticErrorKindFallbackFailed, "semantic search is unavailable: read ADRs for the summary fallback: "+sanitizeTestDetail(err.Error(), rt.Key))
	}
	statusFilter := make(map[string]bool, len(statuses))
	for _, status := range statuses {
		statusFilter[status] = true
	}
	allStatuses := len(statusFilter) == 0
	statusCounts := make(map[string]int)
	eligible := make([]*adrstore.FSAdr, 0, len(entries))
	for _, entry := range entries {
		statusCounts[entry.Frontmatter.Status]++
		if allStatuses || statusFilter[entry.Frontmatter.Status] {
			eligible = append(eligible, entry)
		}
	}
	result := &semanticSearchResult{
		Hits: []aisearch.Hit{}, Labels: map[string][]string{},
		EligibleCount: len(eligible), StatusCounts: statusCounts,
		FallbackKind:   fallbackKindEmbeddings,
		FallbackReason: sanitizeTestDetail(embeddingErr.Error(), rt.Key),
	}
	if len(eligible) == 0 {
		return result, nil
	}

	summaryModel := strings.TrimSpace(cfg.EffectiveAISummaryModel())
	if summaryModel == "" {
		summaryModel = searchModel
	}
	ids := make([]string, 0, len(eligible))
	for _, entry := range eligible {
		ids = append(ids, entry.Frontmatter.ID)
	}
	summaryService := adrsummary.NewService(adrDir, summaryModel, rt.Provider)
	summaryService.SetWorkers(fallbackSummaryWorkers)
	summaryService.SetLimiter(parallel.New(fallbackSummaryWorkers))
	summaries, summaryErr := summaryService.EnsureFor(ctx, ids)
	if ctx.Err() != nil {
		return nil, newSemanticSearchError(semanticErrorKindFallbackFailed, "semantic search is unavailable: "+ctx.Err().Error())
	}
	// A summary that still failed after retries keeps its ADR eligible through
	// a short body excerpt; the partial failure is reported in the fallback
	// reason instead of being dropped. Only a failed selection aborts.
	summaryText := ""
	if summaryErr != nil {
		summaryText = sanitizeTestDetail(summaryErr.Error(), rt.Key)
		result.FallbackReason = strings.TrimSpace(result.FallbackReason + "; summary generation incomplete: " + summaryText)
	}

	catalog := make([]aisearch.CatalogEntry, 0, len(eligible))
	labelsByID := make(map[string][]string, len(eligible))
	for _, entry := range eligible {
		id := entry.Frontmatter.ID
		summary := ""
		if cached, ok := summaries[id]; ok {
			summary = strings.TrimSpace(cached.Summary)
		}
		if summary == "" {
			summary = truncateText(entry.Body, fallbackExcerptRunes)
		}
		labelsByID[id] = entry.Frontmatter.Labels
		catalog = append(catalog, aisearch.CatalogEntry{
			ID: id, Reference: adrReferenceForEntry(entry), Title: entry.Title,
			Status: entry.Frontmatter.Status, Date: entry.Frontmatter.Date, Path: entry.Path,
			Labels: entry.Frontmatter.Labels, Summary: summary, Body: entry.Body,
		})
	}

	service := aisearch.New(rt.Provider, searchModel, cfg.AISearchPrompt, cfg.AISearchAnswerPrompt)
	fallback, err := service.FallbackWithOptions(ctx, query, catalog, aisearch.Options{ForceAnswer: opts.ForceAnswer})
	if err != nil {
		embeddingText := sanitizeTestDetail(embeddingErr.Error(), rt.Key)
		fallbackText := sanitizeTestDetail(err.Error(), rt.Key)
		detail := fmt.Sprintf("semantic search is unavailable: embeddings failed (%s); summary fallback failed: %s", embeddingText, fallbackText)
		if summaryText != "" {
			detail += "; summary generation failed: " + summaryText
		}
		return nil, newSemanticSearchError(semanticErrorKindFallbackFailed, detail)
	}
	for _, hit := range fallback.Hits {
		if labels := labelsByID[hit.ID]; len(labels) > 0 {
			result.Labels[hit.ID] = labels
		}
	}
	result.Answer = fallback.Answer
	result.Hits = fallback.Hits
	return result, nil
}

func adrReferenceForEntry(entry *adrstore.FSAdr) string {
	if parsed, ok := adr.ParseAdrFilename(filepath.Base(entry.Path)); ok {
		return parsed.String()
	}
	if parsed, ok := adr.ParseAdrFilename(adr.CanonicalFilename(&entry.ADR)); ok {
		return parsed.String()
	}
	return "adr://" + entry.Frontmatter.ID
}

func truncateText(text string, limit int) string {
	trimmed := strings.TrimSpace(text)
	runes := []rune(trimmed)
	if len(runes) <= limit {
		return trimmed
	}
	return string(runes[:limit]) + "…"
}

// printSemanticFallbackNotice reports a semantic-search fallback on stderr.
// The embedding-backed ordering fallback keeps its existing wording; the
// summary fallback names the embedding outage explicitly.
func printSemanticFallbackNotice(env Env, result *semanticSearchResult) {
	if result == nil {
		return
	}
	switch {
	case result.FallbackKind == fallbackKindEmbeddings:
		fmt.Fprintf(env.Stderr, "semantic embeddings unavailable; used AI summary fallback: %s\n", result.FallbackReason)
	case result.Fallback:
		fmt.Fprintf(env.Stderr, "semantic rerank unavailable: %s\n", result.FallbackReason)
	}
}
