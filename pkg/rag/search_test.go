package rag

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/romankreisel/decision-forge/pkg/parallel"
)

type fakeEmbedder struct {
	inputs [][]string
}

func (f *fakeEmbedder) Embeddings(_ context.Context, _ string, inputs []string) ([][]float64, error) {
	f.inputs = append(f.inputs, append([]string(nil), inputs...))
	vectors := make([][]float64, len(inputs))
	for index, input := range inputs {
		if input == "query" {
			vectors[index] = []float64{1, 0}
			continue
		}
		var docIndex int
		if _, err := fmt.Sscanf(input[strings.Index(input, "# Decision ")+len("# Decision "):], "%d", &docIndex); err != nil {
			return nil, fmt.Errorf("parse fixture title from embedding input: %w", err)
		}
		score := 0.99 - float64(docIndex)*0.01
		vectors[index] = []float64{score, math.Sqrt(1 - score*score)}
	}
	return vectors, nil
}

func writeSearchADR(t *testing.T, dir string, index int, status string, bodyNote string) (string, string) {
	t.Helper()
	id := fmt.Sprintf("00000000-0000-4000-8000-%012d", index+1)
	title := fmt.Sprintf("Decision %02d", index)
	filename := fmt.Sprintf("decision-%02d_%s.md", index, id)
	content := fmt.Sprintf("---\nid: %q\nstatus: %q\ndate: 2026-01-01\ndecision-makers:\n  - name: Example\n    email: example@example.com\n\n---\n\n# %s\n\n%s\n", id, status, title, bodyNote)
	path := filepath.Join(dir, filename)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write ADR %s: %v", filename, err)
	}
	return path, id
}

func TestEnrichWritesOnlyMissingVectors(t *testing.T) {
	dir := t.TempDir()
	path, _ := writeSearchADR(t, dir, 0, "accepted", "First body.")
	writeSearchADR(t, dir, 1, "accepted", "Second body.")
	embedder := &fakeEmbedder{}
	service := NewService(dir, "openai/text-embedding-3-small", embedder)

	written, err := service.Enrich(context.Background())
	if err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	if written != 2 {
		t.Fatalf("written = %d, want 2", written)
	}
	if len(embedder.inputs) != 1 || len(embedder.inputs[0]) != 2 {
		t.Fatalf("embedding batches = %v, want one batch of two documents", batchSizes(embedder.inputs))
	}

	written, err = service.Enrich(context.Background())
	if err != nil {
		t.Fatalf("second Enrich: %v", err)
	}
	if written != 0 || len(embedder.inputs) != 1 {
		t.Fatalf("warm Enrich wrote %d and made %d calls, want 0 and 1", written, len(embedder.inputs))
	}

	if err := os.WriteFile(path, []byte(strings.ReplaceAll(string(mustRead(t, path)), "First body.", "Changed body.")), 0o644); err != nil {
		t.Fatal(err)
	}
	written, err = service.Enrich(context.Background())
	if err != nil {
		t.Fatalf("changed Enrich: %v", err)
	}
	if written != 1 {
		t.Fatalf("changed Enrich wrote %d, want 1", written)
	}
}

type blockingEmbedder struct {
	mu      sync.Mutex
	active  int
	max     int
	started chan struct{}
	release chan struct{}
}

func (b *blockingEmbedder) Embeddings(ctx context.Context, _ string, inputs []string) ([][]float64, error) {
	b.mu.Lock()
	b.active++
	if b.active > b.max {
		b.max = b.active
	}
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		b.active--
		b.mu.Unlock()
	}()
	select {
	case b.started <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case <-b.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	vectors := make([][]float64, len(inputs))
	for i := range inputs {
		vectors[i] = []float64{1}
	}
	return vectors, nil
}

func TestEnrichRunsBatchesConcurrently(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 40; i++ {
		writeSearchADR(t, dir, i, "accepted", "Body.")
	}
	embedder := &blockingEmbedder{started: make(chan struct{}, 4), release: make(chan struct{})}
	service := NewService(dir, "model", embedder)
	service.SetWorkers(4)
	service.SetLimiter(parallel.New(4))

	done := make(chan error, 1)
	go func() {
		_, err := service.Enrich(context.Background())
		done <- err
	}()
	for i := 0; i < 3; i++ {
		select {
		case <-embedder.started:
		case <-time.After(15 * time.Second):
			t.Fatal("embedding workers did not start concurrently")
		}
	}
	close(embedder.release)
	if err := <-done; err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	embedder.mu.Lock()
	maxConcurrent := embedder.max
	embedder.mu.Unlock()
	if maxConcurrent < 2 {
		t.Fatalf("max concurrent embeddings = %d, want at least 2", maxConcurrent)
	}
}

func TestSearchTreatsUnreadableCacheAsMissing(t *testing.T) {
	dir := t.TempDir()
	path, _ := writeSearchADR(t, dir, 0, "accepted", "Original body.")
	embedder := &fakeEmbedder{}
	service := NewService(dir, "test/model", embedder)

	cacheFile := cachePath(path, "test/model")
	if err := os.MkdirAll(filepath.Dir(cacheFile), 0o755); err != nil {
		t.Fatal(err)
	}
	// A directory at the cache path makes os.ReadFile fail on every platform,
	// simulating an unreadable or transiently locked sidecar.
	if err := os.Mkdir(cacheFile, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Search(context.Background(), "query", nil); err != nil {
		t.Fatalf("Search with unreadable cache: %v", err)
	}
	if len(embedder.inputs) != 1 || len(embedder.inputs[0]) != 2 {
		t.Fatalf("embedding batches = %v, want query and re-embedded document", batchSizes(embedder.inputs))
	}
}

func TestSearchCachesWholeDocumentsFiltersByStatusAndReembedsChanges(t *testing.T) {
	dir := t.TempDir()
	paths := make([]string, 0, 12)
	ids := make([]string, 0, 12)
	for index := 0; index < 12; index++ {
		status := "accepted"
		if index == 0 {
			status = "proposed"
		}
		path, id := writeSearchADR(t, dir, index, status, "Original body.")
		paths = append(paths, path)
		ids = append(ids, id)
	}
	embedder := &fakeEmbedder{}
	service := NewService(dir, "openai/text-embedding-3-small", embedder)

	result, err := service.Search(context.Background(), "query", []string{"accepted"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(result.Hits) != 11 || result.EligibleCount != 11 {
		t.Fatalf("hits=%d eligible=%d, want all 11 relevant accepted candidates", len(result.Hits), result.EligibleCount)
	}
	if result.StatusCounts["proposed"] != 1 || result.StatusCounts["accepted"] != 11 {
		t.Errorf("status counts = %v", result.StatusCounts)
	}
	if result.Hits[0].ID != ids[1] {
		t.Errorf("ordered first ID = %q, want highest-cosine accepted candidate %q", result.Hits[0].ID, ids[1])
	}
	if result.Hits[0].Score <= result.Hits[1].Score {
		t.Errorf("scores = %v then %v, want descending cosine similarity", result.Hits[0].Score, result.Hits[1].Score)
	}
	if len(embedder.inputs) != 1 || len(embedder.inputs[0]) != 13 {
		t.Fatalf("first embedding batch sizes = %v, want query plus all 12 complete ADRs", batchSizes(embedder.inputs))
	}

	if err := EnsureCacheGitignore(dir); err != nil {
		t.Fatalf("EnsureCacheGitignore: %v", err)
	}
	ignore, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatalf("read corpus .gitignore: %v", err)
	}
	if !strings.Contains(string(ignore), cacheIgnorePattern) {
		t.Errorf(".gitignore = %q, missing cache pattern", ignore)
	}
	cache := cachePath(paths[1], "openai/text-embedding-3-small")
	if filepath.Dir(cache) != filepath.Join(dir, ".embeddings") {
		t.Errorf("cache sidecar dir = %q, want .embeddings subdirectory", filepath.Dir(cache))
	}
	cacheBytes, err := os.ReadFile(cache)
	if err != nil {
		t.Fatalf("read cache sidecar: %v", err)
	}
	var metadata embeddingCache
	if err := json.Unmarshal(cacheBytes, &metadata); err != nil {
		t.Fatalf("decode cache sidecar: %v", err)
	}
	digest := sha256.Sum256(mustRead(t, paths[1]))
	if metadata.SchemaVersion != cacheSchemaVersion || metadata.Model != "openai/text-embedding-3-small" || metadata.SHA256 != hex.EncodeToString(digest[:]) || metadata.GeneratedAt.IsZero() || len(metadata.Vector) != 2 {
		t.Errorf("cache metadata = %+v", metadata)
	}

	if _, err := service.Search(context.Background(), "query", []string{"accepted"}); err != nil {
		t.Fatalf("second Search: %v", err)
	}
	if len(embedder.inputs) != 2 || len(embedder.inputs[1]) != 1 {
		t.Errorf("second embedding batch sizes = %v, want query only", batchSizes(embedder.inputs))
	}
	updated := strings.Replace(string(mustRead(t, paths[1])), "Original body.", "Changed body.", 1)
	if err := os.WriteFile(paths[1], []byte(updated), 0o644); err != nil {
		t.Fatalf("update ADR: %v", err)
	}
	if _, err := service.Search(context.Background(), "query", []string{"accepted"}); err != nil {
		t.Fatalf("search after document change: %v", err)
	}
	if len(embedder.inputs) != 3 || len(embedder.inputs[2]) != 2 {
		t.Errorf("third embedding batch sizes = %v, want query plus changed ADR", batchSizes(embedder.inputs))
	}
}

func TestSearchReturnsDescendingScoresWithoutRerankStage(t *testing.T) {
	dir := t.TempDir()
	writeSearchADR(t, dir, 1, "accepted", "Original body.")
	embedder := &fakeEmbedder{}
	service := NewService(dir, "embed-model", embedder)

	result, err := service.Search(context.Background(), "query", []string{"accepted"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(result.Hits) != 1 {
		t.Fatalf("hits=%d, want the single accepted candidate", len(result.Hits))
	}
	// The fake embedder assigns 0.99 cosine to Decision 1.
	if result.Hits[0].Score < 0.98 || result.Hits[0].Score > 1.0 {
		t.Errorf("score = %v, want the cosine similarity of the fixture", result.Hits[0].Score)
	}
}

func TestSearchUsesDistinctSidecarsForDifferentModelsAndRepairsMalformedCache(t *testing.T) {
	dir := t.TempDir()
	adrPath, _ := writeSearchADR(t, dir, 3, "accepted", "Original body.")
	firstEmbedder := &fakeEmbedder{}
	firstService := NewService(dir, "provider/embed-v1", firstEmbedder)
	if _, err := firstService.Search(context.Background(), "query", []string{"accepted"}); err != nil {
		t.Fatalf("first model search: %v", err)
	}
	firstCache := cachePath(adrPath, "provider/embed-v1")
	secondCache := cachePath(adrPath, "provider/embed-v2")
	if firstCache == secondCache {
		t.Fatalf("model-specific cache paths collided: %s", firstCache)
	}
	if _, err := os.Stat(firstCache); err != nil {
		t.Fatalf("first model cache is missing: %v", err)
	}
	secondEmbedder := &fakeEmbedder{}
	secondService := NewService(dir, "provider/embed-v2", secondEmbedder)
	if _, err := secondService.Search(context.Background(), "query", []string{"accepted"}); err != nil {
		t.Fatalf("second model search: %v", err)
	}
	if _, err := os.Stat(secondCache); err != nil {
		t.Fatalf("second model cache is missing: %v", err)
	}
	if got := batchSizes(secondEmbedder.inputs); len(got) != 1 || got[0] != 2 {
		t.Fatalf("new model embedding batches = %v, want query and document", got)
	}
	if err := os.WriteFile(secondCache, []byte("not json"), 0o644); err != nil {
		t.Fatalf("corrupt model cache: %v", err)
	}

	// The corrupt sidecar on disk is not consulted while the in-memory index
	// is warm: the search still succeeds from the resident float32 vector and
	// embeds only the query.
	if _, err := secondService.Search(context.Background(), "query", []string{"accepted"}); err != nil {
		t.Fatalf("warm search with corrupt sidecar on disk: %v", err)
	}
	if got := batchSizes(secondEmbedder.inputs); len(got) != 2 || got[1] != 1 {
		t.Fatalf("warm corrupt-cache batches = %v, want query only", got)
	}
	// A cold service re-reads the corrupt sidecar and repairs it by embedding
	// the document again.
	repairEmbedder := &fakeEmbedder{}
	repairService := NewService(dir, "provider/embed-v2", repairEmbedder)
	if _, err := repairService.Search(context.Background(), "query", []string{"accepted"}); err != nil {
		t.Fatalf("cold search with corrupt cache: %v", err)
	}
	if got := batchSizes(repairEmbedder.inputs); len(got) != 1 || got[0] != 2 {
		t.Errorf("corrupt-cache repair batches = %v, want query and re-embedded document", got)
	}
}

func TestSearchRejectsMalformedCorpusWithoutPartialEmbeddings(t *testing.T) {
	dir := t.TempDir()
	writeSearchADR(t, dir, 4, "accepted", "Valid document.")
	if err := os.WriteFile(filepath.Join(dir, "broken.md"), []byte("not an ADR"), 0o644); err != nil {
		t.Fatalf("write malformed ADR: %v", err)
	}
	embedder := &fakeEmbedder{}
	service := NewService(dir, "embed-model", embedder)
	if _, err := service.Search(context.Background(), "query", []string{"accepted"}); err == nil {
		t.Fatal("Search accepted a malformed corpus file")
	}
	if len(embedder.inputs) != 0 {
		t.Errorf("embedding calls = %d, want none for an incomplete corpus", len(embedder.inputs))
	}
}

func TestEnsureCacheGitignorePreservesExistingRulesAndIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".gitignore")
	if err := os.WriteFile(path, []byte("# existing\nlocal/"), 0o644); err != nil {
		t.Fatalf("write existing ignore: %v", err)
	}
	if err := EnsureCacheGitignore(dir); err != nil {
		t.Fatalf("EnsureCacheGitignore: %v", err)
	}
	first := mustRead(t, path)
	if err := EnsureCacheGitignore(dir); err != nil {
		t.Fatalf("second EnsureCacheGitignore: %v", err)
	}
	second := mustRead(t, path)
	if string(first) != string(second) || !strings.Contains(string(second), "# existing\nlocal/") || strings.Count(string(second), cacheIgnorePattern) != 1 {
		t.Errorf("ignore rules are not preserved and idempotent:\n%s", second)
	}
}

func TestCachePathCannotEscapeTheAdrDirectory(t *testing.T) {
	dir := t.TempDir()
	adrPath := filepath.Join(dir, "example_00000000-0000-4000-8000-000000000001.md")
	wantDir := filepath.Join(dir, ".embeddings")
	for _, model := range []string{"../../etc/passwd", "..\\..\\windows\\system32", "Provider/Model With Spaces", "..."} {
		path := cachePath(adrPath, model)
		if filepath.Dir(path) != wantDir {
			t.Errorf("cachePath(%q) = %q, want %q", model, path, wantDir)
		}
		if strings.ContainsAny(filepath.Base(path), `/\\`) {
			t.Errorf("cachePath(%q) basename contains a path separator: %q", model, path)
		}
	}
}

func TestCosineRejectsDimensionMismatch(t *testing.T) {
	if _, err := cosineSimilarity([]float64{1, 0}, []float64{1}); err == nil {
		t.Fatal("cosineSimilarity accepted vectors with different dimensions")
	}
	if _, err := cosineSimilarity([]float64{0, 0}, []float64{1, 0}); err == nil {
		t.Fatal("cosineSimilarity accepted a zero-magnitude vector")
	}
}

func TestRecalculateRegeneratesEveryEmbeddingSidecar(t *testing.T) {
	dir := t.TempDir()
	firstPath, _ := writeSearchADR(t, dir, 0, "accepted", "Original body.")
	writeSearchADR(t, dir, 1, "accepted", "Other body.")
	embedder := &fakeEmbedder{}
	service := NewService(dir, "openai/text-embedding-3-small", embedder)

	if _, err := service.Search(context.Background(), "query", nil); err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(embedder.inputs) != 1 || len(embedder.inputs[0]) != 3 {
		t.Fatalf("search batch sizes = %v, want the query plus both ADRs", batchSizes(embedder.inputs))
	}

	written, err := service.Recalculate(context.Background())
	if err != nil {
		t.Fatalf("Recalculate: %v", err)
	}
	if written != 2 {
		t.Errorf("recalculated %d sidecars, want 2", written)
	}
	if len(embedder.inputs) != 2 || len(embedder.inputs[1]) != 2 {
		t.Fatalf("recalculate batch sizes = %v, want both ADRs without a query", batchSizes(embedder.inputs))
	}
	if _, err := os.Stat(cachePath(firstPath, "openai/text-embedding-3-small")); err != nil {
		t.Errorf("recalculated sidecar missing: %v", err)
	}
}

func TestRecalculateOneWritesOnlyTheGivenADRSidecar(t *testing.T) {
	dir := t.TempDir()
	firstPath, _ := writeSearchADR(t, dir, 0, "accepted", "Original body.")
	secondPath, _ := writeSearchADR(t, dir, 1, "accepted", "Other body.")
	embedder := &fakeEmbedder{}
	service := NewService(dir, "openai/text-embedding-3-small", embedder)

	if err := service.RecalculateOne(context.Background(), firstPath); err != nil {
		t.Fatalf("RecalculateOne: %v", err)
	}
	if len(embedder.inputs) != 1 || len(embedder.inputs[0]) != 1 {
		t.Fatalf("embedding batches = %v, want one sidecar at a time", batchSizes(embedder.inputs))
	}
	if _, err := os.Stat(cachePath(firstPath, "openai/text-embedding-3-small")); err != nil {
		t.Errorf("first sidecar missing: %v", err)
	}
	if _, err := os.Stat(cachePath(secondPath, "openai/text-embedding-3-small")); !os.IsNotExist(err) {
		t.Errorf("second sidecar was written before its ADR: %v", err)
	}
}

func batchSizes(batches [][]string) []int {
	sizes := make([]int, len(batches))
	for index, batch := range batches {
		sizes[index] = len(batch)
	}
	return sizes
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}

// The chat tool calls search_adrs without a status filter unless the model
// narrows it; an omitted filter must search every status instead of returning
// an empty result (regression: "no ADRs matched" for every unfiltered query).
func TestSearchWithoutStatusFilterSearchesAllStatuses(t *testing.T) {
	dir := t.TempDir()
	writeSearchADR(t, dir, 0, "proposed", "Original body.")
	writeSearchADR(t, dir, 1, "accepted", "Original body.")
	writeSearchADR(t, dir, 2, "superseded", "Original body.")

	service := NewService(dir, "test-embedding-model", &fakeEmbedder{})

	unfiltered, err := service.Search(context.Background(), "query", nil)
	if err != nil {
		t.Fatalf("Search(nil statuses): %v", err)
	}
	if len(unfiltered.Hits) != 3 {
		t.Fatalf("unfiltered hits: got %d, want 3", len(unfiltered.Hits))
	}
	if unfiltered.EligibleCount != 3 {
		t.Fatalf("unfiltered eligible: got %d, want 3", unfiltered.EligibleCount)
	}

	filtered, err := service.Search(context.Background(), "query", []string{"accepted"})
	if err != nil {
		t.Fatalf("Search(accepted): %v", err)
	}
	if len(filtered.Hits) != 1 || filtered.Hits[0].Status != "accepted" {
		t.Fatalf("status filter broken: %+v", filtered.Hits)
	}
}
