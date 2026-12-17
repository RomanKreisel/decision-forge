package tools

import (
	"context"
	"strings"
	"testing"
)

// recordingSearcher records the status filter the tool passes down.
type recordingSearcher struct {
	statuses []string
	hits     []RagHit
}

func (r *recordingSearcher) Search(_ context.Context, _ string, statuses []string) ([]RagHit, error) {
	r.statuses = append([]string(nil), statuses...)
	return r.hits, nil
}

func searchTool(t *testing.T, searcher *recordingSearcher) *Tool {
	t.Helper()
	registry := NewRegistry(Deps{RagSearch: searcher})
	tool, ok := registry.Get(Namespace + "search_adrs")
	if !ok {
		t.Fatal("search_adrs tool is not registered")
	}
	concrete, ok := tool.(*Tool)
	if !ok {
		t.Fatalf("unexpected tool type %T", tool)
	}
	return concrete
}

func TestSearchAdrsRequiresStatuses(t *testing.T) {
	searcher := &recordingSearcher{}
	if _, err := searchTool(t, searcher).Run(context.Background(), `{"query":"persistence"}`); err == nil ||
		!strings.Contains(err.Error(), "statuses is required") {
		t.Fatalf("Run error = %v, want a required-statuses error", err)
	}
	if len(searcher.statuses) != 0 {
		t.Fatalf("search ran without statuses: %v", searcher.statuses)
	}
}

func TestSearchAdrsRejectsUnknownStatus(t *testing.T) {
	searcher := &recordingSearcher{}
	if _, err := searchTool(t, searcher).Run(
		context.Background(), `{"query":"draft","statuses":["accepted","bogus"]}`); err == nil ||
		!strings.Contains(err.Error(), "unknown status") {
		t.Fatalf("Run error = %v, want an unknown-status error", err)
	}
}

func TestSearchAdrsHonoursExplicitStatuses(t *testing.T) {
	searcher := &recordingSearcher{}
	result, err := searchTool(t, searcher).Run(
		context.Background(), `{"query":"draft","statuses":["proposed","superseded"]}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if strings.Join(searcher.statuses, ",") != "proposed,superseded" {
		t.Fatalf("explicit status filter: got %v", searcher.statuses)
	}
	if !strings.Contains(result.Content, "explicit status filter") {
		t.Fatalf("result does not state the explicit scope: %q", result.Content)
	}
}
