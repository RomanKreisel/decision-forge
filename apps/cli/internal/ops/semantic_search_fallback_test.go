package ops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/ai/openaicompat"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	"github.com/romankreisel/decision-forge/pkg/config"
)

// fallbackTestProvider drives both the embedding and chat seams for semantic
// search fallback tests. Summary generation is recognized by its task marker,
// JSON completions return the selection response, and plain completions return
// the answer.
type fallbackTestProvider struct {
	mu sync.Mutex

	embedCalls    int
	embedFailures int // number of initial embedding calls that fail; -1 fails every call
	embedErr      error

	summaryCalls int
	summaryIDs   [][]string
	summaryErr   error

	selectionCalls int
	selectionIDs   []string
	selectionJSON  string
	selectionErr   error

	answerCalls int
	answer      string
}

func (p *fallbackTestProvider) StreamChat(context.Context, provider.ChatRequest) (provider.Stream, error) {
	return nil, fmt.Errorf("streaming is not used in this test")
}

func (p *fallbackTestProvider) Embeddings(_ context.Context, _ string, inputs []string) ([][]float64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.embedCalls++
	if p.embedFailures < 0 || p.embedCalls <= p.embedFailures {
		if p.embedErr != nil {
			return nil, p.embedErr
		}
		return nil, fmt.Errorf("fake embedding outage")
	}
	vectors := make([][]float64, len(inputs))
	for i := range inputs {
		vectors[i] = []float64{1}
	}
	return vectors, nil
}

func (p *fallbackTestProvider) CompleteChat(_ context.Context, _ string, messages []provider.Message, jsonResponseFormat bool) (string, provider.Usage, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	isSummary := false
	for _, message := range messages {
		if message.Role == provider.RoleSystem && strings.Contains(message.Content, "decision-forge:adr-summary") {
			isSummary = true
			break
		}
	}
	if isSummary {
		p.summaryCalls++
		var inputs []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		}
		for _, message := range messages {
			if message.Role == provider.RoleUser {
				_ = json.Unmarshal([]byte(message.Content), &inputs)
			}
		}
		ids := make([]string, 0, len(inputs))
		type generated struct {
			ID      string `json:"id"`
			Summary string `json:"summary"`
		}
		summaries := make([]generated, 0, len(inputs))
		for _, input := range inputs {
			ids = append(ids, input.ID)
			summaries = append(summaries, generated{ID: input.ID, Summary: "Cached summary of " + input.Title})
		}
		p.summaryIDs = append(p.summaryIDs, ids)
		if p.summaryErr != nil {
			return "", provider.Usage{}, p.summaryErr
		}
		encoded, _ := json.Marshal(map[string]any{"summaries": summaries})
		return string(encoded), provider.Usage{}, nil
	}
	if jsonResponseFormat {
		p.selectionCalls++
		var payload struct {
			Candidates []struct {
				ID string `json:"id"`
			} `json:"candidates"`
		}
		for _, message := range messages {
			if message.Role == provider.RoleUser {
				_ = json.Unmarshal([]byte(message.Content), &payload)
			}
		}
		for _, candidate := range payload.Candidates {
			p.selectionIDs = append(p.selectionIDs, candidate.ID)
		}
		if p.selectionErr != nil {
			return "", provider.Usage{}, p.selectionErr
		}
		return p.selectionJSON, provider.Usage{}, nil
	}
	p.answerCalls++
	return p.answer, provider.Usage{}, nil
}

func writeFallbackADR(t *testing.T, dir, id, title, status, body string) {
	t.Helper()
	content := fmt.Sprintf("---\nid: %q\nstatus: %s\ndate: 2026-01-01\ndecision-makers:\n  - name: Example\n    email: example@example.com\n---\n\n# %s\n\n%s\n", id, status, title, body)
	if err := os.WriteFile(filepath.Join(dir, id+".md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

const (
	fallbackAlpha = "11111111-1111-4111-8111-111111111111"
	fallbackBeta  = "22222222-2222-4222-8222-222222222222"
	fallbackGamma = "66666666-6666-4666-8666-666666666666"
	fallbackDelta = "44444444-4444-4444-8444-444444444444" // proposed, excluded by the accepted filter
)

func setupFallbackProject(t *testing.T) (string, string, *config.Config) {
	t.Helper()
	root, adrDir := setupProject(t)
	writeFallbackADR(t, adrDir, fallbackAlpha, "Alpha storage decision", "accepted", "Alpha body uses SQLite.")
	writeFallbackADR(t, adrDir, fallbackBeta, "Beta storage decision", "accepted", "Beta body uses SQLite too.")
	writeFallbackADR(t, adrDir, fallbackGamma, "Gamma logging decision", "accepted", "Gamma body uses structured logs.")
	writeFallbackADR(t, adrDir, fallbackDelta, "Delta proposed decision", "proposed", "Delta body is not eligible.")
	writeProjectAISettings(t, root, "version: 1\nai_enabled: true\nai_provider: fake\nai_chat_model: chat\nai_summary_model: summary\nai_search_model: search\nai_embedding_model: embed\nai_search_prompt: rank-prompt\nai_search_answer_prompt: answer-prompt\n")
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return root, adrDir, cfg
}

func fallbackSelectionJSON() string {
	return `{"hits":[{"id":"` + fallbackGamma + `","rating":"high"},{"id":"` + fallbackAlpha + `","rating":"low"}]}`
}

func TestRunSemanticSearchFallsBackToSummariesAndRetriesEmbeddings(t *testing.T) {
	root, adrDir, cfg := setupFallbackProject(t)
	prov := &fallbackTestProvider{
		embedFailures: 1,
		selectionJSON: fallbackSelectionJSON(),
		answer:        "Use Gamma logging decision.",
	}
	rt := &aiRuntime{Provider: prov, Embedder: prov, Config: cfg}

	result, err := runSemanticSearch(context.Background(), root, cfg, rt, "Which logging decision should we use?", []string{"accepted"}, semanticSearchOptions{})
	if err != nil {
		t.Fatalf("first search: %v", err)
	}
	if result.Fallback || result.FallbackKind != fallbackKindEmbeddings {
		t.Fatalf("fallback = %v kind = %q, want embedding fallback", result.Fallback, result.FallbackKind)
	}
	if result.EligibleCount != 3 {
		t.Fatalf("eligible = %d, want 3 accepted ADRs", result.EligibleCount)
	}
	if !strings.Contains(result.FallbackReason, "fake embedding outage") {
		t.Errorf("fallback reason = %q, want the embedding error", result.FallbackReason)
	}
	if len(result.Hits) != 2 || result.Hits[0].ID != fallbackGamma || result.Hits[0].Rating != "high" || result.Hits[1].ID != fallbackAlpha {
		t.Fatalf("hits = %+v, want Gamma/high then Alpha/low", result.Hits)
	}
	if result.Answer == "" {
		t.Fatal("answer is empty")
	}
	if prov.embedCalls != 1 {
		t.Errorf("embed calls = %d, want the initial failed attempt", prov.embedCalls)
	}
	if prov.summaryCalls != 1 {
		t.Fatalf("summary calls = %d, want one batch of eligible ADRs", prov.summaryCalls)
	}
	wantSummaryIDs := map[string]bool{fallbackAlpha: true, fallbackBeta: true, fallbackGamma: true}
	if len(prov.summaryIDs) != 1 || len(prov.summaryIDs[0]) != 3 {
		t.Fatalf("summarized ids = %v, want exactly the accepted ADRs", prov.summaryIDs)
	}
	for _, id := range prov.summaryIDs[0] {
		if !wantSummaryIDs[id] {
			t.Errorf("summary generated for ineligible ADR %s", id)
		}
	}
	if prov.selectionCalls != 1 || prov.answerCalls != 1 {
		t.Errorf("selection calls = %d answer calls = %d, want 1 each", prov.selectionCalls, prov.answerCalls)
	}
	if len(prov.selectionIDs) != 3 {
		t.Fatalf("selection candidates = %v, want exactly the 3 accepted ADRs", prov.selectionIDs)
	}
	for _, id := range prov.selectionIDs {
		if !wantSummaryIDs[id] {
			t.Errorf("selection catalog included ineligible ADR %s", id)
		}
	}
	entries, err := os.ReadDir(filepath.Join(adrDir, ".summaries"))
	if err != nil {
		t.Fatalf("read summary sidecars: %v", err)
	}
	if len(entries) != 3 {
		t.Errorf("summary sidecars = %d, want only the 3 accepted ADRs", len(entries))
	}

	// The next search tries embeddings again; when they succeed no summary
	// fallback runs even though the previous request used it.
	second, err := runSemanticSearch(context.Background(), root, cfg, rt, "Which logging decision should we use?", []string{"accepted"}, semanticSearchOptions{})
	if err != nil {
		t.Fatalf("second search: %v", err)
	}
	if second.FallbackKind != "" || second.Fallback {
		t.Fatalf("second fallback kind = %q fallback = %v, want normal embedding path", second.FallbackKind, second.Fallback)
	}
	if prov.embedCalls != 3 {
		t.Errorf("embed calls = %d, want a retry query and document batch on the new search", prov.embedCalls)
	}
	if prov.summaryCalls != 1 {
		t.Errorf("summary calls = %d, want no fallback summaries after embeddings succeed", prov.summaryCalls)
	}
}

func TestRunSemanticSearchFailsWithoutEmbedderSupportInsteadOfWholeCorpusFallback(t *testing.T) {
	root, _, cfg := setupFallbackProject(t)
	prov := &fallbackTestProvider{selectionJSON: fallbackSelectionJSON()}
	rt := &aiRuntime{Provider: prov, Config: cfg}
	_, err := runSemanticSearch(context.Background(), root, cfg, rt, "logging decision", []string{"accepted"}, semanticSearchOptions{})
	if err == nil {
		t.Fatal("search fell back to whole-corpus summaries despite missing embedding support")
	}
	semanticErr, ok := err.(*semanticSearchError)
	if !ok || semanticErr.Kind != semanticErrorKindUnavailable {
		t.Fatalf("error = %#v, want semantic_unavailable", err)
	}
	if prov.summaryCalls != 0 || prov.selectionCalls != 0 {
		t.Errorf("summary calls = %d selection calls = %d, want no summary fallback", prov.summaryCalls, prov.selectionCalls)
	}
}

func TestRunSemanticSearchDoesNotFallbackOnEmbeddingAuthOrConfigErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
		kind string
	}{
		{
			name: "HTTP 401",
			err:  &openaicompat.HTTPError{StatusCode: 401, Message: "provider request failed with HTTP 401: bad key"},
			kind: semanticErrorKindAIUnavailable,
		},
		{
			name: "provider 403",
			err:  &provider.StreamError{StatusCode: 403, Message: "forbidden"},
			kind: semanticErrorKindAIUnavailable,
		},
		{
			name: "plain HTTP 401 text",
			err:  errors.New("provider request failed with HTTP 401: no auth credentials found"),
			kind: semanticErrorKindAIUnavailable,
		},
		{
			name: "missing API key config",
			err:  errors.New("provider API key is not configured"),
			kind: semanticErrorKindUnavailable,
		},
		{
			name: "provider does not support embeddings",
			err:  errors.New("this provider does not support embeddings"),
			kind: semanticErrorKindUnavailable,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			root, _, cfg := setupFallbackProject(t)
			prov := &fallbackTestProvider{embedFailures: -1, embedErr: test.err, selectionJSON: fallbackSelectionJSON()}
			rt := &aiRuntime{Provider: prov, Embedder: prov, Config: cfg}
			_, err := runSemanticSearch(context.Background(), root, cfg, rt, "logging decision", []string{"accepted"}, semanticSearchOptions{})
			if err == nil {
				t.Fatal("search triggered summary fallback on a configuration/auth embedding error")
			}
			semanticErr, ok := err.(*semanticSearchError)
			if !ok || semanticErr.Kind != test.kind {
				t.Fatalf("error = %#v, want kind %q", err, test.kind)
			}
			if prov.summaryCalls != 0 || prov.selectionCalls != 0 {
				t.Errorf("summary calls = %d selection calls = %d, want no summary fallback", prov.summaryCalls, prov.selectionCalls)
			}
		})
	}
}

func TestRunSemanticSearchFallbackUsesExcerptWhenSummariesFail(t *testing.T) {
	root, _, cfg := setupFallbackProject(t)
	prov := &fallbackTestProvider{
		embedFailures: -1,
		summaryErr:    fmt.Errorf("summary provider down"),
		selectionJSON: fallbackSelectionJSON(),
	}
	rt := &aiRuntime{Provider: prov, Embedder: prov, Config: cfg}
	result, err := runSemanticSearch(context.Background(), root, cfg, rt, "logging decision", []string{"accepted"}, semanticSearchOptions{})
	if err != nil {
		t.Fatalf("fallback with failed summaries: %v", err)
	}
	if result.FallbackKind != fallbackKindEmbeddings || len(result.Hits) != 2 {
		t.Fatalf("result = %+v, want excerpt-backed fallback hits", result)
	}
	if prov.selectionCalls != 1 {
		t.Errorf("selection calls = %d, want the catalog selection to continue", prov.selectionCalls)
	}
	if !strings.Contains(result.FallbackReason, "summary generation incomplete") || !strings.Contains(result.FallbackReason, "summary provider down") {
		t.Errorf("fallback reason = %q, want the summary failure reported", result.FallbackReason)
	}
}

func TestRunSemanticSearchFallbackFailureReportsStructuredKind(t *testing.T) {
	root, _, cfg := setupFallbackProject(t)
	prov := &fallbackTestProvider{embedFailures: -1, selectionErr: fmt.Errorf("selection model down")}
	rt := &aiRuntime{Provider: prov, Embedder: prov, Config: cfg}
	_, err := runSemanticSearch(context.Background(), root, cfg, rt, "logging decision", []string{"accepted"}, semanticSearchOptions{})
	if err == nil {
		t.Fatal("search succeeded despite both paths failing")
	}
	semanticErr, ok := err.(*semanticSearchError)
	if !ok {
		t.Fatalf("error type = %T, want *semanticSearchError: %v", err, err)
	}
	if semanticErr.Kind != semanticErrorKindFallbackFailed {
		t.Errorf("kind = %q, want %q", semanticErr.Kind, semanticErrorKindFallbackFailed)
	}
	if !strings.Contains(semanticErr.Error(), "embeddings failed") || !strings.Contains(semanticErr.Error(), "summary fallback failed") {
		t.Errorf("detail = %q, want both failure stages", semanticErr.Error())
	}
}
