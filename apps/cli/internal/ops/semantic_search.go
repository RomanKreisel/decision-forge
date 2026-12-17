package ops

import (
	"context"
	"errors"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/aisearch"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/rag"
)

// semanticSearchOptions controls one shared semantic search. The SPA and
// adr search --semantic leave ForceAnswer false so only question-shaped
// queries get an answer. ai ask sets it true so every input is answered.
type semanticSearchOptions struct {
	ForceAnswer bool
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
	FallbackReason string
}

// runSemanticSearch is the one semantic-search pipeline behind the SPA search
// answer, adr search --semantic, and ai ask. It uses the same rag retrieval,
// canonical references, aisearch prompts, and model selection in every case.
func runSemanticSearch(ctx context.Context, projectRoot string, cfg *config.Config, rt *aiRuntime, query string, statuses []string, opts semanticSearchOptions) (*semanticSearchResult, error) {
	if strings.TrimSpace(query) == "" {
		return nil, errors.New("query is required")
	}
	if cfg == nil || rt == nil {
		return nil, errors.New("semantic search is unavailable")
	}
	embeddingModel := cfg.EffectiveAIEmbeddingModel()
	searchModel := cfg.EffectiveAISearchModel()
	switch {
	case rt.Embedder == nil:
		return nil, errors.New("semantic search is unavailable: the selected provider has no embedding support")
	case strings.TrimSpace(embeddingModel) == "":
		return nil, errors.New("semantic search is unavailable: choose an embedding model in Settings")
	case strings.TrimSpace(searchModel) == "":
		return nil, errors.New("semantic search is unavailable: choose a search model in Settings")
	case rt.Provider == nil:
		return nil, errors.New("semantic search is unavailable: no search provider is configured")
	}

	service := rag.NewService(cfg.AdrDirAbs(projectRoot), embeddingModel, rt.Embedder)
	candidates, err := service.Search(ctx, query, normalizeSearchStatuses(statuses))
	if err != nil {
		return nil, err
	}

	refs := make(map[string]string, len(candidates.Hits))
	labels := make(map[string][]string, len(candidates.Hits))
	repo := adr.NewFSAdrRepository(cfg.AdrDirAbs(projectRoot))
	for _, hit := range candidates.Hits {
		refs[hit.ID] = adrReferenceFor(repo, hit.ID)
		if entry, _, err := repo.GetByUUID(hit.ID); err == nil {
			labels[hit.ID] = entry.Frontmatter.Labels
		}
	}
	result := aisearch.New(rt.Provider, searchModel, cfg.AISearchPrompt, cfg.AISearchAnswerPrompt).
		OrganizeWithOptions(ctx, query, candidates, refs, aisearch.Options{ForceAnswer: opts.ForceAnswer})

	return &semanticSearchResult{
		Answer:         result.Answer,
		Hits:           result.Hits,
		Labels:         labels,
		EligibleCount:  result.EligibleCount,
		StatusCounts:   result.StatusCounts,
		Fallback:       result.Fallback,
		FallbackReason: sanitizeTestDetail(result.FallbackReason, rt.Key),
	}, nil
}
