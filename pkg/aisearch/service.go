// Package aisearch implements the two-stage semantic search pipeline: cosine
// candidates from pkg/rag are re-ordered by the configured search model with a
// qualitative match rating, and a question-shaped query gets a short answer
// grounded only in those candidates. Invalid model output always falls back to
// the cosine order with no ratings and no answer. It also implements the
// summary-catalog fallback used when embeddings are unavailable: the search
// model selects candidates from ADR summaries, then the answer stage runs on
// the selected full bodies; an invalid selection is returned as an error.
package aisearch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"sort"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	"github.com/romankreisel/decision-forge/pkg/ai/sessionid"
	"github.com/romankreisel/decision-forge/pkg/rag"
)

// Match ratings returned by the search model.
const (
	RatingHigh   = "high"
	RatingMedium = "medium"
	RatingLow    = "low"
)

// Completer is the non-streaming completion seam used for rerank and answer.
type Completer interface {
	CompleteChat(ctx context.Context, model string, messages []provider.Message, jsonResponseFormat bool) (string, provider.Usage, error)
}

// Service runs the rerank and optional answer stage.
type Service struct {
	completer    Completer
	model        string
	rerankPrompt string
	answerPrompt string
}

// New wires the search model and its server-owned prompts.
func New(completer Completer, model, rerankPrompt, answerPrompt string) *Service {
	return &Service{completer: completer, model: model, rerankPrompt: rerankPrompt, answerPrompt: answerPrompt}
}

// Hit is one ranked result. Rating is empty when the model output was invalid
// and the cosine order was used.
type Hit struct {
	ID        string
	Reference string
	Title     string
	Status    string
	Date      string
	Path      string
	Score     float64
	Rating    string
	// Body is the full ADR body. It is only sent to the answer model, never to
	// the SPA, so the ranked list stays small.
	Body string
}

// Result is the endpoint payload after rerank/answer.
type Result struct {
	Answer        string
	Hits          []Hit
	EligibleCount int
	StatusCounts  map[string]int
	// Fallback is true when the model stage was unavailable or unusable and
	// the hits are the cosine order without ratings. The SPA uses it to show
	// the semantic-unavailable notice while keeping keyword results visible.
	Fallback bool
	// FallbackReason carries the sanitized reason for Fallback so the UI can
	// explain whether the failure was configuration, network, or model output.
	FallbackReason string
}

// Options controls the answer stage.
type Options struct {
	// ForceAnswer runs the answer stage even when the query is not
	// question-shaped. The CLI's ai ask command uses it so every input is
	// treated as a question; the SPA keeps the default question-shaped gate.
	ForceAnswer bool
}

// CatalogEntry is one eligible ADR offered to the summary-based fallback.
// Its metadata and Summary are sent to the selection model; Body is used only
// by the grounded answer stage.
type CatalogEntry struct {
	ID        string
	Reference string
	Title     string
	Status    string
	Date      string
	Path      string
	Labels    []string
	Summary   string
	Body      string
}

const (
	fallbackCandidateLimit = 10
	fallbackCatalogBudget  = 24_000
	summaryCatalogRule     = "The candidates below are a summary catalog rather than full ADR bodies. Use each candidate's summary to judge relevance, and return strict JSON only in the same shape as before."
)

// FallbackWithOptions selects candidates from a summary catalog when
// embeddings are unavailable, then runs the grounded answer stage on the
// selected full ADR bodies. An unusable model response returns an error
// instead of an empty successful result.
func (s *Service) FallbackWithOptions(ctx context.Context, query string, entries []CatalogEntry, opts Options) (Result, error) {
	result := Result{Hits: []Hit{}, StatusCounts: map[string]int{}}
	if s == nil || s.completer == nil || strings.TrimSpace(s.rerankPrompt) == "" {
		return result, errors.New("no search model or rerank prompt is configured")
	}
	if len(entries) == 0 {
		return result, nil
	}
	selected := make([]Hit, 0, len(entries))
	seen := make(map[string]bool, len(entries))
	for _, batch := range batchCatalog(entries, fallbackCatalogBudget) {
		hits, err := s.selectCatalogBatch(ctx, query, batch)
		if err != nil {
			return Result{}, err
		}
		for _, hit := range hits {
			if seen[hit.ID] {
				continue
			}
			seen[hit.ID] = true
			selected = append(selected, hit)
		}
	}
	sort.SliceStable(selected, func(i, j int) bool {
		return ratingOrder(selected[i].Rating) < ratingOrder(selected[j].Rating)
	})
	if len(selected) > fallbackCandidateLimit {
		selected = selected[:fallbackCandidateLimit]
	}
	result.Hits = selected
	if s.answerPrompt != "" && len(selected) > 0 && (opts.ForceAnswer || IsQuestion(query)) {
		ids := make([]string, 0, len(selected))
		for _, hit := range selected {
			ids = append(ids, hit.ID)
		}
		result.Answer = s.answer(provider.WithSessionID(ctx, sessionid.ADRs(ids)), query, selected)
	}
	return result, nil
}

func batchCatalog(entries []CatalogEntry, budget int) [][]CatalogEntry {
	batches := make([][]CatalogEntry, 0)
	current := make([]CatalogEntry, 0)
	size := 0
	for _, entry := range entries {
		entrySize := len(entry.ID) + len(entry.Reference) + len(entry.Title) + len(entry.Status) +
			len(entry.Date) + len(entry.Summary) + len(strings.Join(entry.Labels, ","))
		if len(current) > 0 && size+entrySize > budget {
			batches = append(batches, current)
			current = make([]CatalogEntry, 0)
			size = 0
		}
		current = append(current, entry)
		size += entrySize
	}
	if len(current) > 0 {
		batches = append(batches, current)
	}
	return batches
}

func (s *Service) selectCatalogBatch(ctx context.Context, query string, batch []CatalogEntry) ([]Hit, error) {
	byID := make(map[string]CatalogEntry, len(batch))
	ids := make([]string, 0, len(batch))
	candidates := make([]map[string]any, 0, len(batch))
	for _, entry := range batch {
		byID[entry.ID] = entry
		ids = append(ids, entry.ID)
		candidates = append(candidates, map[string]any{
			"id": entry.ID, "reference": entry.Reference, "title": entry.Title,
			"status": entry.Status, "date": entry.Date, "labels": entry.Labels,
			"summary": entry.Summary,
		})
	}
	payload, err := json.Marshal(map[string]any{"query": query, "candidates": candidates})
	if err != nil {
		return nil, errors.New("could not encode the summary catalog request")
	}
	requestCtx := provider.WithSessionID(ctx, sessionid.ADRs(ids))
	text, _, err := s.completer.CompleteChat(requestCtx, s.model, []provider.Message{
		{Role: provider.RoleSystem, Content: s.rerankPrompt + "\n\n" + summaryCatalogRule},
		{Role: provider.RoleUser, Content: string(payload)},
	}, true)
	if err != nil {
		return nil, fmt.Errorf("summary selection model failed: %w", err)
	}
	var response rerankResponse
	if err := json.Unmarshal([]byte(extractJSON(text)), &response); err != nil {
		return nil, errors.New("summary selection model returned unusable JSON")
	}
	if len(response.Hits) == 0 {
		return nil, errors.New("summary selection model returned no hits")
	}
	seen := make(map[string]bool, len(response.Hits))
	hits := make([]Hit, 0, len(response.Hits))
	for _, entry := range response.Hits {
		candidate, ok := byID[entry.ID]
		if !ok || seen[entry.ID] {
			return nil, errors.New("summary selection model returned an invalid response")
		}
		rating, ok := normalizeRating(entry.Rating)
		if !ok {
			return nil, errors.New("summary selection model returned an invalid response")
		}
		seen[entry.ID] = true
		hits = append(hits, Hit{
			ID: candidate.ID, Reference: candidate.Reference, Title: candidate.Title,
			Status: candidate.Status, Date: candidate.Date, Path: candidate.Path, Rating: rating, Body: candidate.Body,
		})
	}
	return hits, nil
}

func ratingOrder(rating string) int {
	switch rating {
	case RatingHigh:
		return 0
	case RatingMedium:
		return 1
	default:
		return 2
	}
}

// Organize reorders the cosine candidates and optionally answers a
// question-shaped query. refs maps candidate IDs to their canonical adr://
// reference. It never fails because of a model problem: every unusable model
// response falls back to the cosine order.
func (s *Service) Organize(ctx context.Context, query string, candidates *rag.SearchResult, refs map[string]string) Result {
	return s.OrganizeWithOptions(ctx, query, candidates, refs, Options{})
}

// OrganizeWithOptions is Organize with an explicit answer policy.
func (s *Service) OrganizeWithOptions(ctx context.Context, query string, candidates *rag.SearchResult, refs map[string]string, opts Options) Result {
	result := Result{EligibleCount: 0, StatusCounts: map[string]int{}, Hits: []Hit{}}
	if candidates == nil {
		return result
	}
	result.EligibleCount = candidates.EligibleCount
	maps.Copy(result.StatusCounts, candidates.StatusCounts)
	if len(candidates.Hits) == 0 {
		return result
	}

	hits := cosineHits(candidates.Hits, refs)
	if s == nil || s.completer == nil || strings.TrimSpace(s.rerankPrompt) == "" {
		result.Hits = hits
		result.Fallback = true
		result.FallbackReason = "no search model or rerank prompt is configured"
		return result
	}

	// Rerank and answer for one search share a request-scoped session derived
	// from the candidate ADR IDs, so retries of the same candidate set stay
	// coherent without mutating adapter state shared by other requests.
	ids := make([]string, 0, len(hits))
	for _, hit := range hits {
		ids = append(ids, hit.ID)
	}
	requestCtx := provider.WithSessionID(ctx, sessionid.ADRs(ids))

	reranked, ok, reason := s.rerank(requestCtx, query, hits)
	if !ok {
		result.Hits = hits
		result.Fallback = true
		result.FallbackReason = reason
		return result
	}
	result.Hits = reranked
	if s.answerPrompt != "" && (opts.ForceAnswer || IsQuestion(query)) {
		result.Answer = s.answer(requestCtx, query, reranked)
	}
	return result
}

func cosineHits(hits []rag.Hit, refs map[string]string) []Hit {
	out := make([]Hit, 0, len(hits))
	for _, hit := range hits {
		reference := refs[hit.ID]
		if reference == "" {
			reference = "adr://" + hit.ID
		}
		out = append(out, Hit{
			ID: hit.ID, Reference: reference, Title: hit.Title,
			Status: hit.Status, Date: hit.Date, Path: hit.Path, Score: hit.Score, Body: hit.Body,
		})
	}
	return out
}

type rerankResponse struct {
	Hits []struct {
		ID     string `json:"id"`
		Rating string `json:"rating"`
	} `json:"hits"`
}

// rerank asks the model for an order and ratings. A response that names an
// unknown candidate, repeats one, or uses an unknown rating is rejected as a
// whole.
func (s *Service) rerank(ctx context.Context, query string, hits []Hit) ([]Hit, bool, string) {
	payload, err := json.Marshal(map[string]any{
		"query": query,
		"candidates": func() []map[string]string {
			out := make([]map[string]string, 0, len(hits))
			for _, hit := range hits {
				out = append(out, map[string]string{
					"id": hit.ID, "reference": hit.Reference, "title": hit.Title,
					"status": hit.Status, "date": hit.Date,
				})
			}
			return out
		}(),
	})
	if err != nil {
		return nil, false, "could not encode the rerank request"
	}
	text, _, err := s.completer.CompleteChat(ctx, s.model, []provider.Message{
		{Role: provider.RoleSystem, Content: s.rerankPrompt},
		{Role: provider.RoleUser, Content: string(payload)},
	}, true)
	if err != nil {
		return nil, false, fmt.Sprintf("rerank model failed: %v", err)
	}
	var response rerankResponse
	if err := json.Unmarshal([]byte(extractJSON(text)), &response); err != nil {
		return nil, false, "rerank model returned unusable JSON"
	}
	if len(response.Hits) == 0 {
		return nil, false, "rerank model returned no hits"
	}

	byID := make(map[string]Hit, len(hits))
	for _, hit := range hits {
		byID[hit.ID] = hit
	}
	seen := make(map[string]bool, len(response.Hits))
	ordered := make([]Hit, 0, len(hits))
	for _, entry := range response.Hits {
		hit, ok := byID[entry.ID]
		if !ok || seen[entry.ID] {
			return nil, false, "rerank model returned an invalid response"
		}
		rating, ok := normalizeRating(entry.Rating)
		if !ok {
			return nil, false, "rerank model returned an invalid response"
		}
		seen[entry.ID] = true
		hit.Rating = rating
		ordered = append(ordered, hit)
	}
	// Candidates the model omitted keep their cosine position after the
	// ranked ones instead of disappearing from the result list.
	for _, hit := range hits {
		if !seen[hit.ID] {
			ordered = append(ordered, hit)
		}
	}
	return ordered, true, ""
}

// answer asks for a short grounded answer. A provider failure yields no
// answer; the ranked hits stay visible in every case.
func (s *Service) answer(ctx context.Context, query string, hits []Hit) string {
	candidates := make([]map[string]string, 0, len(hits))
	for _, hit := range hits {
		candidates = append(candidates, map[string]string{
			"id": hit.ID, "reference": hit.Reference, "title": hit.Title,
			"status": hit.Status, "date": hit.Date, "rating": hit.Rating,
			"body": hit.Body,
		})
	}
	payload, err := json.Marshal(map[string]any{"query": query, "candidates": candidates})
	if err != nil {
		return ""
	}
	text, _, err := s.completer.CompleteChat(ctx, s.model, []provider.Message{
		{Role: provider.RoleSystem, Content: s.answerPrompt},
		{Role: provider.RoleUser, Content: string(payload)},
	}, false)
	if err != nil {
		return ""
	}
	answer := strings.TrimSpace(text)
	if len(answer) > 4000 {
		answer = answer[:4000]
	}
	return linkADRMentions(answer, hits)
}

// linkADRMentions makes every candidate title a Markdown link to its canonical
// adr:// reference when the model mentioned it without linking. The answer
// prompt asks for links, but the display must stay useful when the model
// ignores that instruction. Existing links and fenced/inline code are left
// untouched.
// answerCandidate is one title/reference pair the answer may mention.
type answerCandidate struct{ title, reference string }

func linkADRMentions(answer string, hits []Hit) string {
	if answer == "" || len(hits) == 0 {
		return answer
	}
	candidates := make([]answerCandidate, 0, len(hits))
	seen := map[string]bool{}
	for _, hit := range hits {
		title := strings.TrimSpace(hit.Title)
		reference := strings.TrimSpace(hit.Reference)
		if title == "" || reference == "" || seen[title] {
			continue
		}
		seen[title] = true
		candidates = append(candidates, answerCandidate{title: title, reference: reference})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return len(candidates[i].title) > len(candidates[j].title)
	})

	var out strings.Builder
	inFence := false
	for _, line := range strings.SplitAfter(answer, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			out.WriteString(line)
			continue
		}
		if inFence {
			out.WriteString(line)
			continue
		}
		out.WriteString(linkOutsideInlineCode(line, candidates))
	}
	return out.String()
}

func linkOutsideInlineCode(text string, candidates []answerCandidate) string {
	var out strings.Builder
	parts := strings.Split(text, "`")
	for i, part := range parts {
		if i > 0 {
			out.WriteByte('`')
		}
		if i%2 == 1 {
			out.WriteString(part)
			continue
		}
		out.WriteString(linkInPlainText(part, candidates))
	}
	return out.String()
}

func linkInPlainText(text string, candidates []answerCandidate) string {
	out := text
	for _, candidate := range candidates {
		searchFrom := 0
		for {
			idx := strings.Index(out[searchFrom:], candidate.title)
			if idx < 0 {
				break
			}
			idx += searchFrom
			if insideMarkdownLink(out, idx, len(candidate.title)) {
				searchFrom = idx + len(candidate.title)
				continue
			}
			link := "[" + candidate.title + "](" + candidate.reference + ")"
			out = out[:idx] + link + out[idx+len(candidate.title):]
			searchFrom = idx + len(link)
		}
	}
	return out
}

// insideMarkdownLink reports whether the byte range is already the label or
// target of a Markdown link. It is deliberately conservative: a false positive
// leaves the text unlinked rather than producing nested links.
func insideMarkdownLink(text string, start, length int) bool {
	open := strings.LastIndex(text[:start], "[")
	if open < 0 {
		return false
	}
	close := strings.Index(text[start+length:], "]")
	if close < 0 {
		return false
	}
	after := start + length + close + 1
	if after >= len(text) || text[after] != '(' {
		return false
	}
	return strings.Contains(text[open:after+1], "](")
}

func normalizeRating(rating string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(rating)) {
	case RatingHigh:
		return RatingHigh, true
	case RatingMedium:
		return RatingMedium, true
	case RatingLow:
		return RatingLow, true
	default:
		return "", false
	}
}

// extractJSON tolerates a model that wraps its JSON in a fenced block or adds
// a short preamble; everything outside the first object is ignored.
func extractJSON(text string) string {
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return text
	}
	return text[start : end+1]
}

// IsQuestion reports whether a query is shaped as a question and therefore
// deserves the grounded answer stage.
func IsQuestion(query string) bool {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return false
	}
	if strings.Contains(trimmed, "?") {
		return true
	}
	fields := strings.Fields(strings.ToLower(trimmed))
	if len(fields) == 0 {
		return false
	}
	switch fields[0] {
	case "what", "why", "how", "when", "where", "who", "which", "whose",
		"can", "could", "should", "would", "does", "do", "did", "is", "are", "was", "were", "will":
		return true
	}
	return false
}

// String renders a hit for diagnostics.
func (h Hit) String() string {
	return fmt.Sprintf("%s (%s)", h.Title, h.Rating)
}
