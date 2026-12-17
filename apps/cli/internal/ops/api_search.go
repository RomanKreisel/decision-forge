package ops

import (
	"context"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/api"
)

// SearchADRs runs the two-stage semantic search: cosine candidates from the
// corpus, then the configured search model re-orders them and optionally
// answers a question-shaped query. AI must be enabled and a provider key
// configured; keyword search stays the always-available baseline.
func (h *APIHandler) SearchADRs(ctx context.Context, input *api.SearchADRsInput) (*api.SearchADRsOutput, error) {
	if strings.TrimSpace(input.Query) == "" {
		return nil, huma.Error400BadRequest("q is required")
	}
	if h.projectRoot == "" {
		return nil, huma.Error503ServiceUnavailable("semantic search is unavailable")
	}
	rt, err := h.resolveAI(ctx, aiRuntimeOptions{RequireEnabled: true, RequireKey: true})
	if err != nil {
		return nil, huma.Error503ServiceUnavailable("semantic search is unavailable: " + err.Error())
	}
	result, err := runSemanticSearch(ctx, h.projectRoot, rt.Config, rt, input.Query, input.Status, semanticSearchOptions{})
	if err != nil {
		return nil, huma.Error503ServiceUnavailable(err.Error())
	}

	body := api.SearchADRsBody{
		Answer: result.Answer, Hits: make([]api.SearchHitBody, 0, len(result.Hits)),
		EligibleCount: result.EligibleCount, StatusCounts: result.StatusCounts,
		Fallback: result.Fallback, FallbackReason: result.FallbackReason,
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
func adrReferenceFor(repo *adr.FSAdrRepository, id string) string {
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
