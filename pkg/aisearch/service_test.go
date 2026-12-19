package aisearch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	"github.com/romankreisel/decision-forge/pkg/ai/sessionid"
	"github.com/romankreisel/decision-forge/pkg/rag"
)

type scriptedCompleter struct {
	responses  []string
	errs       []error
	calls      int
	inputs     []string
	sessionIDs []string
}

func (c *scriptedCompleter) SetSessionID(string) {
	panic("aisearch must use request-scoped session IDs, not mutable SetSessionID")
}

func (c *scriptedCompleter) CompleteChat(ctx context.Context, _ string, messages []provider.Message, _ bool) (string, provider.Usage, error) {
	c.calls++
	c.sessionIDs = append(c.sessionIDs, provider.SessionIDFromContext(ctx))
	if len(messages) > 0 {
		c.inputs = append(c.inputs, messages[len(messages)-1].Content)
	}
	index := c.calls - 1
	if index < len(c.errs) && c.errs[index] != nil {
		return "", provider.Usage{}, c.errs[index]
	}
	if index < len(c.responses) {
		return c.responses[index], provider.Usage{}, nil
	}
	return "", provider.Usage{}, nil
}

func candidates() *rag.SearchResult {
	return &rag.SearchResult{
		EligibleCount: 3,
		StatusCounts:  map[string]int{"accepted": 3},
		Hits: []rag.Hit{
			{ID: "a", Title: "Alpha", Status: "accepted", Date: "2026-01-01", Score: 0.9, Body: "Alpha body: use SQLite."},
			{ID: "b", Title: "Beta", Status: "accepted", Date: "2026-01-02", Score: 0.8, Body: "Beta body: use Postgres."},
			{ID: "c", Title: "Gamma", Status: "accepted", Date: "2026-01-03", Score: 0.7, Body: "Gamma body: use DuckDB."},
		},
	}
}

func refs() map[string]string {
	return map[string]string{"a": "adr://a/a.md", "b": "adr://b/b.md", "c": "adr://c/c.md"}
}

func TestOrganizeReranksAndRates(t *testing.T) {
	t.Parallel()
	completer := &scriptedCompleter{responses: []string{`{"hits":[{"id":"c","rating":"high"},{"id":"a","rating":"low"}]}`}}
	service := New(completer, "search-model", "rank", "")
	result := service.Organize(context.Background(), "deployment", candidates(), refs())
	if len(result.Hits) != 3 {
		t.Fatalf("hits = %d, want 3", len(result.Hits))
	}
	if result.Hits[0].ID != "c" || result.Hits[0].Rating != RatingHigh {
		t.Fatalf("first = %+v, want c/high", result.Hits[0])
	}
	if result.Hits[1].ID != "a" || result.Hits[1].Rating != RatingLow {
		t.Fatalf("second = %+v, want a/low", result.Hits[1])
	}
	if result.Hits[2].ID != "b" || result.Hits[2].Rating != "" {
		t.Fatalf("omitted candidate = %+v, want b with no rating", result.Hits[2])
	}
	if result.Answer != "" {
		t.Errorf("answer = %q, want none for a keyword query", result.Answer)
	}
	wantSession := sessionid.ADRs([]string{"a", "b", "c"})
	if len(completer.sessionIDs) != 1 || completer.sessionIDs[0] != wantSession {
		t.Errorf("sessions = %v, want the candidate-set %q", completer.sessionIDs, wantSession)
	}
}

func TestOrganizeForceAnswerTreatsNonQuestionAsQuestion(t *testing.T) {
	t.Parallel()
	completer := &scriptedCompleter{responses: []string{
		`{"hits":[{"id":"a","rating":"high"},{"id":"b","rating":"medium"},{"id":"c","rating":"low"}]}`,
		"Use Alpha [Alpha](adr://a/a.md).",
	}}
	service := New(completer, "search-model", "rank", "answer")
	result := service.OrganizeWithOptions(context.Background(), "deployment", candidates(), refs(), Options{ForceAnswer: true})
	if result.Answer == "" {
		t.Fatal("forced answer must run for a non-question query")
	}
	if completer.calls != 2 {
		t.Fatalf("completion calls = %d, want rerank + answer", completer.calls)
	}
}

func TestOrganizeKeepsNonQuestionUnansweredByDefault(t *testing.T) {
	t.Parallel()
	completer := &scriptedCompleter{responses: []string{
		`{"hits":[{"id":"a","rating":"high"},{"id":"b","rating":"medium"},{"id":"c","rating":"low"}]}`,
	}}
	service := New(completer, "search-model", "rank", "answer")
	result := service.Organize(context.Background(), "deployment", candidates(), refs())
	if result.Answer != "" {
		t.Fatalf("answer = %q, want none for a non-question query", result.Answer)
	}
	if completer.calls != 1 {
		t.Fatalf("completion calls = %d, want rerank only", completer.calls)
	}
}

func TestOrganizeAnswersQuestion(t *testing.T) {
	t.Parallel()
	completer := &scriptedCompleter{responses: []string{
		`{"hits":[{"id":"a","rating":"high"},{"id":"b","rating":"medium"},{"id":"c","rating":"low"}]}`,
		"Use Alpha [Alpha](adr://a/a.md).",
	}}
	service := New(completer, "search-model", "rank", "answer")
	result := service.Organize(context.Background(), "Why did we choose Alpha?", candidates(), refs())
	if result.Answer == "" {
		t.Fatal("question-shaped query must produce an answer")
	}
	if completer.calls != 2 {
		t.Fatalf("completion calls = %d, want rerank + answer", completer.calls)
	}
	if len(completer.inputs) != 2 {
		t.Fatalf("inputs = %d, want rerank + answer payloads", len(completer.inputs))
	}
	for _, body := range []string{"Alpha body: use SQLite.", "Beta body: use Postgres.", "Gamma body: use DuckDB."} {
		if !strings.Contains(completer.inputs[1], body) {
			t.Errorf("answer payload is missing the full body %q: %s", body, completer.inputs[1])
		}
	}
	if strings.Contains(completer.inputs[0], "Alpha body") {
		t.Errorf("rerank payload must stay compact without bodies: %s", completer.inputs[0])
	}
	wantSession := sessionid.ADRs([]string{"a", "b", "c"})
	if len(completer.sessionIDs) != 2 || completer.sessionIDs[0] != wantSession || completer.sessionIDs[1] != wantSession {
		t.Errorf("sessions = %v, want the same candidate-set session %q for rerank and answer", completer.sessionIDs, wantSession)
	}
}

func TestOrganizeFallsBackOnInvalidOutput(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		response string
		err      error
	}{
		{name: "not json", response: "I think Beta is best."},
		{name: "unknown id", response: `{"hits":[{"id":"z","rating":"high"}]}`},
		{name: "duplicate id", response: `{"hits":[{"id":"a","rating":"high"},{"id":"a","rating":"low"}]}`},
		{name: "bad rating", response: `{"hits":[{"id":"a","rating":"certain"}]}`},
		{name: "empty hits", response: `{"hits":[]}`},
		{name: "provider error", err: errors.New("boom")},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			completer := &scriptedCompleter{responses: []string{test.response}, errs: []error{test.err}}
			service := New(completer, "search-model", "rank", "answer")
			result := service.Organize(context.Background(), "Why Alpha?", candidates(), refs())
			if result.Answer != "" {
				t.Errorf("answer = %q, want none on fallback", result.Answer)
			}
			for i, want := range []string{"a", "b", "c"} {
				if result.Hits[i].ID != want || result.Hits[i].Rating != "" {
					t.Errorf("hit %d = %+v, want cosine order without rating", i, result.Hits[i])
				}
			}
		})
	}
}

func TestOrganizeEmptyCandidateSet(t *testing.T) {
	t.Parallel()
	completer := &scriptedCompleter{}
	result := New(completer, "m", "rank", "answer").Organize(context.Background(), "anything", &rag.SearchResult{}, refs())
	if len(result.Hits) != 0 || result.Answer != "" || completer.calls != 0 {
		t.Fatalf("result = %+v, calls = %d, want an empty result without a model call", result, completer.calls)
	}
}

type catalogEchoCompleter struct {
	calls   int
	batches [][]string
}

func (c *catalogEchoCompleter) CompleteChat(_ context.Context, _ string, messages []provider.Message, _ bool) (string, provider.Usage, error) {
	c.calls++
	if len(messages) == 0 {
		return "", provider.Usage{}, errors.New("missing user message")
	}
	var payload struct {
		Candidates []struct {
			ID string `json:"id"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal([]byte(messages[len(messages)-1].Content), &payload); err != nil {
		return "", provider.Usage{}, err
	}
	ids := make([]string, 0, len(payload.Candidates))
	hits := make([]map[string]string, 0, 1)
	for _, candidate := range payload.Candidates {
		ids = append(ids, candidate.ID)
	}
	if len(ids) > 0 {
		hits = append(hits, map[string]string{"id": ids[0], "rating": RatingHigh})
	}
	c.batches = append(c.batches, ids)
	encoded, _ := json.Marshal(map[string]any{"hits": hits})
	return string(encoded), provider.Usage{}, nil
}

func fallbackEntries() []CatalogEntry {
	return []CatalogEntry{
		{ID: "a", Reference: "adr://a/a.md", Title: "Alpha storage decision", Status: "accepted", Date: "2026-01-01", Labels: []string{"storage"}, Summary: "Alpha summary: SQLite in WAL mode.", Body: "Alpha full body secret."},
		{ID: "b", Reference: "adr://b/b.md", Title: "Beta storage decision", Status: "accepted", Date: "2026-01-02", Labels: []string{"storage"}, Summary: "Beta summary: Postgres for reporting.", Body: "Beta full body secret."},
		{ID: "c", Reference: "adr://c/c.md", Title: "Gamma logging decision", Status: "accepted", Date: "2026-01-03", Summary: "Gamma summary: structured logs.", Body: "Gamma full body secret."},
	}
}

func TestFallbackSelectsFromSummariesAndAnswers(t *testing.T) {
	t.Parallel()
	completer := &scriptedCompleter{responses: []string{
		`{"hits":[{"id":"b","rating":"high"},{"id":"a","rating":"medium"},{"id":"c","rating":"low"}]}`,
		"Use Beta [Beta storage decision](adr://b/b.md).",
	}}
	service := New(completer, "search-model", "rank", "answer")
	result, err := service.FallbackWithOptions(context.Background(), "Which storage decision should we use?", fallbackEntries(), Options{})
	if err != nil {
		t.Fatalf("FallbackWithOptions: %v", err)
	}
	if len(result.Hits) != 3 {
		t.Fatalf("hits = %d, want 3", len(result.Hits))
	}
	if result.Hits[0].ID != "b" || result.Hits[0].Rating != RatingHigh || result.Hits[1].ID != "a" || result.Hits[2].ID != "c" {
		t.Fatalf("hits = %+v, want b/high, a/medium, c/low", result.Hits)
	}
	if result.Answer == "" {
		t.Fatal("answer is empty for a question-shaped query")
	}
	if completer.calls != 2 {
		t.Fatalf("calls = %d, want selection plus answer", completer.calls)
	}
	selectionPayload := completer.inputs[0]
	if !strings.Contains(selectionPayload, "Alpha summary") || !strings.Contains(selectionPayload, "Gamma summary") {
		t.Errorf("selection payload missing summaries: %s", selectionPayload)
	}
	if strings.Contains(selectionPayload, "full body secret") {
		t.Errorf("selection payload leaked full ADR bodies: %s", selectionPayload)
	}
	answerPayload := completer.inputs[1]
	if !strings.Contains(answerPayload, "Beta full body secret") {
		t.Errorf("answer payload missing selected full body: %s", answerPayload)
	}
	if len(completer.sessionIDs) < 2 || completer.sessionIDs[0] == "" || completer.sessionIDs[1] == "" {
		t.Fatalf("sessions = %v, want request-scoped selection and answer sessions", completer.sessionIDs)
	}
}

func TestFallbackKeepsNonQuestionUnansweredByDefault(t *testing.T) {
	t.Parallel()
	completer := &scriptedCompleter{responses: []string{`{"hits":[{"id":"a","rating":"high"}]}`}}
	result, err := New(completer, "search-model", "rank", "answer").FallbackWithOptions(context.Background(), "deployment", fallbackEntries(), Options{})
	if err != nil {
		t.Fatalf("FallbackWithOptions: %v", err)
	}
	if result.Answer != "" || completer.calls != 1 {
		t.Fatalf("answer = %q, calls = %d, want no answer call", result.Answer, completer.calls)
	}
}

func TestFallbackRejectsInvalidSelection(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		response string
		err      error
	}{
		{name: "unknown id", response: `{"hits":[{"id":"zzz","rating":"high"}]}`},
		{name: "duplicate id", response: `{"hits":[{"id":"a","rating":"high"},{"id":"a","rating":"low"}]}`},
		{name: "bad rating", response: `{"hits":[{"id":"a","rating":"certain"}]}`},
		{name: "empty hits", response: `{"hits":[]}`},
		{name: "invalid json", response: `not json`},
		{name: "provider error", err: errors.New("boom")},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			completer := &scriptedCompleter{responses: []string{test.response}, errs: []error{test.err}}
			if _, err := New(completer, "search-model", "rank", "answer").FallbackWithOptions(context.Background(), "Why Alpha?", fallbackEntries(), Options{}); err == nil {
				t.Fatal("FallbackWithOptions succeeded despite invalid selection")
			}
		})
	}
}

func TestFallbackBatchesLargeCatalog(t *testing.T) {
	t.Parallel()
	entries := make([]CatalogEntry, 0, 120)
	for i := 0; i < 120; i++ {
		entries = append(entries, CatalogEntry{
			ID:      fmt.Sprintf("id-%03d", i),
			Title:   fmt.Sprintf("Decision %03d", i),
			Status:  "accepted",
			Date:    "2026-01-01",
			Summary: strings.Repeat("x", 600),
		})
	}
	completer := &catalogEchoCompleter{}
	result, err := New(completer, "search-model", "rank", "").FallbackWithOptions(context.Background(), "storage", entries, Options{})
	if err != nil {
		t.Fatalf("FallbackWithOptions: %v", err)
	}
	if len(completer.batches) < 2 {
		t.Fatalf("batches = %d, want the catalog split", len(completer.batches))
	}
	total := 0
	for _, batch := range completer.batches {
		total += len(batch)
	}
	if total != len(entries) {
		t.Fatalf("batched candidates = %d, want %d", total, len(entries))
	}
	if len(result.Hits) != len(completer.batches) {
		t.Fatalf("hits = %d, want one per batch", len(result.Hits))
	}
	seen := map[string]bool{}
	for _, hit := range result.Hits {
		if seen[hit.ID] {
			t.Fatalf("duplicate hit id %s", hit.ID)
		}
		seen[hit.ID] = true
	}
}

func TestIsQuestion(t *testing.T) {
	t.Parallel()
	for _, query := range []string{"Why Alpha?", "how do we deploy", "Is the corpus indexed"} {
		if !IsQuestion(query) {
			t.Errorf("IsQuestion(%q) = false, want true", query)
		}
	}
	for _, query := range []string{"deployment", "Alpha ADR", "find the logging decision"} {
		if IsQuestion(query) {
			t.Errorf("IsQuestion(%q) = true, want false", query)
		}
	}
}

func TestLinkADRMentions(t *testing.T) {
	t.Parallel()
	hits := []Hit{
		{Title: "Alpha storage decision", Reference: "adr://aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa/alpha.md"},
		{Title: "Beta decision", Reference: "adr://bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb/beta.md"},
	}
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "bare title becomes a canonical link",
			in:   "We use the Alpha storage decision.",
			want: "We use the [Alpha storage decision](adr://aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa/alpha.md).",
		},
		{
			name: "existing link is left alone",
			in:   "See [Alpha storage decision](adr://aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa/alpha.md).",
			want: "See [Alpha storage decision](adr://aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa/alpha.md).",
		},
		{
			name: "inline code and fenced code are untouched",
			in:   "Use `Alpha storage decision`.\n```\nAlpha storage decision\n```\n",
			want: "Use `Alpha storage decision`.\n```\nAlpha storage decision\n```\n",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := linkADRMentions(test.in, hits); got != test.want {
				t.Fatalf("linkADRMentions() = %q, want %q", got, test.want)
			}
		})
	}
}
