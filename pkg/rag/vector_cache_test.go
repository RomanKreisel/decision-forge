package rag

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// switchableEmbedder wraps fakeEmbedder with an optional failure and a call
// counter so tests can assert warm searches embed only the query.
type switchableEmbedder struct {
	mu     sync.Mutex
	fail   error
	inputs [][]string
}

func (s *switchableEmbedder) setFail(err error) {
	s.mu.Lock()
	s.fail = err
	s.mu.Unlock()
}

func (s *switchableEmbedder) Embeddings(ctx context.Context, model string, inputs []string) ([][]float64, error) {
	s.mu.Lock()
	s.inputs = append(s.inputs, append([]string(nil), inputs...))
	fail := s.fail
	s.mu.Unlock()
	if fail != nil {
		return nil, fail
	}
	return (&fakeEmbedder{}).Embeddings(ctx, model, inputs)
}

func (s *switchableEmbedder) batches() [][]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([][]string, len(s.inputs))
	copy(out, s.inputs)
	return out
}

func TestWarmSearchUsesResidentVectorsAfterSidecarDeletion(t *testing.T) {
	dir := t.TempDir()
	writeSearchADR(t, dir, 0, "accepted", "First body.")
	writeSearchADR(t, dir, 1, "accepted", "Second body.")
	embedder := &switchableEmbedder{}
	service := NewService(dir, "embed-model", embedder)

	first, err := service.Search(context.Background(), "query", []string{"accepted"})
	if err != nil {
		t.Fatalf("first Search: %v", err)
	}
	if got := batchSizes(embedder.batches()); len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("cold batches = %v, want query then both ADRs", got)
	}
	if err := os.RemoveAll(filepath.Join(dir, ".embeddings")); err != nil {
		t.Fatalf("remove sidecars: %v", err)
	}
	second, err := service.Search(context.Background(), "query", []string{"accepted"})
	if err != nil {
		t.Fatalf("warm Search after sidecar deletion: %v", err)
	}
	if got := batchSizes(embedder.batches()); len(got) != 3 || got[2] != 1 {
		t.Fatalf("warm batches = %v, want query only (zero sidecar reads/re-embeds)", got)
	}
	if len(second.Hits) != len(first.Hits) || second.Hits[0].ID != first.Hits[0].ID {
		t.Fatalf("warm hits = %+v, want same order as cold %+v", second.Hits, first.Hits)
	}
	if _, err := os.Stat(filepath.Join(dir, ".embeddings")); !os.IsNotExist(err) {
		t.Fatalf("warm search recreated the sidecar directory: %v", err)
	}
}

func TestContentChangeReembedsOnlyChangedADR(t *testing.T) {
	dir := t.TempDir()
	first, firstID := writeSearchADR(t, dir, 0, "accepted", "Alpha original body.")
	_, secondID := writeSearchADR(t, dir, 1, "accepted", "Beta original body.")
	embedder := &switchableEmbedder{}
	service := NewService(dir, "embed-model", embedder)
	if _, err := service.Search(context.Background(), "query", []string{"accepted"}); err != nil {
		t.Fatalf("cold Search: %v", err)
	}
	updated := strings.Replace(string(mustRead(t, first)), "Alpha original body.", "Alpha significantly changed body.", 1)
	if err := os.WriteFile(first, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := service.Search(context.Background(), "query", []string{"accepted"})
	if err != nil {
		t.Fatalf("Search after change: %v", err)
	}
	batches := embedder.batches()
	if len(batches) != 4 || len(batches[2]) != 1 || len(batches[3]) != 1 {
		t.Fatalf("batches = %v, want query then only the changed ADR", batchSizes(batches))
	}
	if !strings.Contains(batches[3][0], "significantly changed") {
		t.Fatalf("changed batch did not carry the modified ADR: %q", batches[3][0])
	}
	ids := []string{result.Hits[0].ID, result.Hits[1].ID}
	if ids[0] != firstID || ids[1] != secondID {
		t.Fatalf("hit IDs = %v, want [%s %s]", ids, firstID, secondID)
	}
}

func TestModelChangeReloadsVectors(t *testing.T) {
	dir := t.TempDir()
	writeSearchADR(t, dir, 0, "accepted", "First body.")
	writeSearchADR(t, dir, 1, "accepted", "Second body.")
	embedder := &switchableEmbedder{}
	service := NewService(dir, "embed-model-a", embedder)
	if _, err := service.Search(context.Background(), "query", []string{"accepted"}); err != nil {
		t.Fatalf("model A search: %v", err)
	}
	service.SetEmbeddingModel("embed-model-b")
	if _, err := service.Search(context.Background(), "query", []string{"accepted"}); err != nil {
		t.Fatalf("model B search: %v", err)
	}
	batches := embedder.batches()
	if len(batches) != 4 || len(batches[2]) != 1 || len(batches[3]) != 2 {
		t.Fatalf("model B batches = %v, want query then both ADRs for the new model", batchSizes(batches))
	}
	if _, err := service.Search(context.Background(), "query", []string{"accepted"}); err != nil {
		t.Fatalf("warm model B search: %v", err)
	}
	batches = embedder.batches()
	if len(batches) != 5 || len(batches[4]) != 1 {
		t.Fatalf("warm model B batches = %v, want query only", batchSizes(batches))
	}
}

func TestProviderFailurePreservesUnchangedVectors(t *testing.T) {
	dir := t.TempDir()
	first, _ := writeSearchADR(t, dir, 0, "accepted", "Alpha original body.")
	writeSearchADR(t, dir, 1, "accepted", "Beta original body.")
	embedder := &switchableEmbedder{}
	service := NewService(dir, "embed-model", embedder)
	if _, err := service.Search(context.Background(), "query", []string{"accepted"}); err != nil {
		t.Fatalf("cold Search: %v", err)
	}
	updated := strings.Replace(string(mustRead(t, first)), "Alpha original body.", "Alpha changed while the provider is down.", 1)
	if err := os.WriteFile(first, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}
	embedder.setFail(errors.New("provider outage"))
	if _, err := service.Search(context.Background(), "query", []string{"accepted"}); err == nil {
		t.Fatal("Search succeeded despite provider outage")
	}
	embedder.setFail(nil)
	if _, err := service.Search(context.Background(), "query", []string{"accepted"}); err != nil {
		t.Fatalf("Search after recovery: %v", err)
	}
	batches := embedder.batches()
	if len(batches) != 5 || len(batches[3]) != 1 || len(batches[4]) != 1 {
		t.Fatalf("recovery batches = %v, want query then only the failed/changed ADR", batchSizes(batches))
	}
	if !strings.Contains(batches[4][0], "changed while the provider is down") {
		t.Fatalf("recovery did not re-embed the changed ADR: %q", batches[4][0])
	}
}

func TestSearchHitIncludesReferenceLabelsPathAndFilename(t *testing.T) {
	dir := t.TempDir()
	path, id := writeSearchADR(t, dir, 0, "accepted", "Body.")
	// Add labels to the frontmatter so the hit metadata can be checked.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	labeled := strings.Replace(string(data), "date: 2026-01-01", "date: 2026-01-01\nlabels:\n  - Data\n  - AI", 1)
	if err := os.WriteFile(path, []byte(labeled), 0o644); err != nil {
		t.Fatal(err)
	}
	embedder := &switchableEmbedder{}
	service := NewService(dir, "embed-model", embedder)
	result, err := service.Search(context.Background(), "query", []string{"accepted"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(result.Hits) != 1 {
		t.Fatalf("hits = %d, want 1", len(result.Hits))
	}
	hit := result.Hits[0]
	if hit.ID != id || hit.Path != path || hit.Filename != filepath.Base(path) {
		t.Fatalf("hit identity = %+v", hit)
	}
	if !strings.HasPrefix(hit.Reference, "adr://"+id+"/") {
		t.Fatalf("hit reference = %q, want canonical adr:// reference", hit.Reference)
	}
	if len(hit.Labels) != 2 || hit.Labels[0] != "Data" || hit.Labels[1] != "AI" {
		t.Fatalf("hit labels = %v, want [Data AI]", hit.Labels)
	}
	if hit.Body == "" {
		t.Fatal("hit body is empty for a selected hit")
	}
}
