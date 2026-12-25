package ops

import (
	"context"
	"errors"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/api"
)

// RFC 9457 problem type URIs for semantic search failures. Every failure stays
// a 503 because the request is valid and the semantic-search capability (or a
// dependency it needs) is currently unavailable; the type tells clients why.
const (
	problemSearchAIUnavailable       = "urn:decision-forge:problem:search/ai-unavailable"
	problemSearchSemanticUnavailable = "urn:decision-forge:problem:search/semantic-unavailable"
	problemSearchLLMFallbackFailed   = "urn:decision-forge:problem:search/llm-fallback-failed"
)

// serviceUnavailableProblem returns a 503 RFC 9457 problem response with a
// stable type URI so clients switch notices on the type instead of the
// human-readable detail.
func serviceUnavailableProblem(problemType, detail string) error {
	err := huma.Error503ServiceUnavailable(detail)
	model, ok := err.(*huma.ErrorModel)
	if !ok {
		return err
	}
	model.Type = problemType
	return model
}

// SearchADRs runs semantic search: cosine candidates from the corpus are
// re-ordered by the configured search model and optionally answered. When
// embeddings are unavailable or fail, the summary-based LLM fallback answers
// the request instead. AI must be enabled and a provider key configured;
// keyword search stays the always-available baseline.
func (h *APIHandler) SearchADRs(ctx context.Context, input *api.SearchADRsInput) (*api.SearchADRsOutput, error) {
	if strings.TrimSpace(input.Query) == "" {
		return nil, huma.Error400BadRequest("q is required")
	}
	if h.projectRoot == "" {
		return nil, serviceUnavailableProblem(problemSearchSemanticUnavailable, "semantic search is unavailable")
	}
	rt, err := h.resolveAI(ctx, aiRuntimeOptions{RequireEnabled: true, RequireKey: true})
	if err != nil {
		return nil, serviceUnavailableProblem(problemSearchAIUnavailable, "semantic search is unavailable: "+err.Error())
	}
	opts := semanticSearchOptions{}
	if svc, svcErr := h.projectService(); svcErr == nil {
		opts.Repo = svc.Repo()
	}
	if model := rt.Config.EffectiveAIEmbeddingModel(); strings.TrimSpace(model) != "" {
		opts.VectorIndex = h.ragVectorIndex(rt.Config.AdrDirAbs(h.projectRoot), model)
	}
	result, err := runSemanticSearch(ctx, h.projectRoot, rt.Config, rt, input.Query, input.Status, opts)
	if err != nil {
		var semanticErr *semanticSearchError
		problemType := problemSearchSemanticUnavailable
		if errors.As(err, &semanticErr) {
			switch semanticErr.Kind {
			case semanticErrorKindAIUnavailable:
				problemType = problemSearchAIUnavailable
			case semanticErrorKindFallbackFailed:
				problemType = problemSearchLLMFallbackFailed
			}
		}
		return nil, serviceUnavailableProblem(problemType, err.Error())
	}

	body := api.SearchADRsBody{
		Answer: result.Answer, Hits: make([]api.SearchHitBody, 0, len(result.Hits)),
		EligibleCount: result.EligibleCount, StatusCounts: result.StatusCounts,
		Fallback: result.Fallback, FallbackKind: result.FallbackKind, FallbackReason: result.FallbackReason,
	}
	for _, hit := range result.Hits {
		body.Hits = append(body.Hits, api.SearchHitBody{
			ID: hit.ID, Reference: hit.Reference, Title: hit.Title,
			Status: hit.Status, Date: hit.Date, Labels: result.Labels[hit.ID], Rating: hit.Rating,
		})
	}
	return &api.SearchADRsOutput{Body: body}, nil
}

func normalizeSearchStatuses(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			status := strings.ToLower(strings.TrimSpace(part))
			if status == "" || seen[status] {
				continue
			}
			seen[status] = true
			out = append(out, status)
		}
	}
	return out
}

// adrReferenceFor builds the canonical adr:// reference from the file on disk,
// matching the chat tools' reference format.
func adrReferenceFor(repo *adrstore.FSAdrRepository, id string) string {
	entry, _, err := repo.GetByUUID(id)
	if err != nil {
		return "adr://" + id
	}
	filename := adr.CanonicalFilename(entry)
	if actual, filenameErr := repo.Filename(id); filenameErr == nil {
		filename = actual
	}
	if parsed, ok := adr.ParseAdrFilename(filename); ok {
		return parsed.String()
	}
	return adr.AdrRef{UUID: id, Slug: id}.String()
}
