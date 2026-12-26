package rag

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
)

func TestBatchPendingDocumentsHonorsCountAndCharacterBudgets(t *testing.T) {
	many := make([]pendingDoc, 0, embeddingBatchMaxDocs+4)
	for i := 0; i < embeddingBatchMaxDocs+4; i++ {
		many = append(many, pendingDoc{markdown: []byte("doc")})
	}
	got := batchPendingDocuments(many)
	if len(got) != 2 || len(got[0]) != embeddingBatchMaxDocs || len(got[1]) != 4 {
		t.Fatalf("count batches = %d / %d, want %d / 4", len(got), len(got[0]), embeddingBatchMaxDocs)
	}

	big := bytes.Repeat([]byte("x"), embeddingBatchMaxChars/2)
	charDocs := []pendingDoc{
		{markdown: big},
		{markdown: big},
		{markdown: []byte("more")},
	}
	got = batchPendingDocuments(charDocs)
	if len(got) != 2 || len(got[0]) != 2 || len(got[1]) != 1 {
		t.Fatalf("character batches = %+v, want 2 then 1", batchSizesPending(got))
	}
}

func batchSizesPending(batches [][]pendingDoc) []int {
	sizes := make([]int, len(batches))
	for i := range batches {
		sizes[i] = len(batches[i])
	}
	return sizes
}

type failingBatchEmbedder struct {
	mu      sync.Mutex
	failOn  int
	calls   int
	batches [][]string
}

func (e *failingBatchEmbedder) Embeddings(_ context.Context, _ string, inputs []string) ([][]float64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls++
	e.batches = append(e.batches, append([]string(nil), inputs...))
	if e.calls == e.failOn {
		return nil, errors.New("batch outage")
	}
	vectors := make([][]float64, len(inputs))
	for i := range vectors {
		vectors[i] = []float64{1, 0}
	}
	return vectors, nil
}

func TestSearchBatchesColdEmbeddingsAndKeepsEarlierBatchesOnFailure(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 20; i++ {
		writeSearchADR(t, dir, i, "accepted", "Body.")
	}
	embedder := &failingBatchEmbedder{failOn: 3}
	service := NewService(dir, "embed-model", embedder)

	if _, err := service.Search(context.Background(), "query", []string{"accepted"}); err == nil {
		t.Fatal("Search succeeded despite the failing document batch")
	}
	got := batchSizes(embedder.batches)
	if len(got) != 3 || got[0] != 1 || got[1] != embeddingBatchMaxDocs || got[2] != 4 {
		t.Fatalf("batches before failure = %v, want query, %d, then 4", got, embeddingBatchMaxDocs)
	}

	embedder.mu.Lock()
	embedder.failOn = 0
	embedder.calls = 0
	embedder.batches = nil
	embedder.mu.Unlock()
	if _, err := service.Search(context.Background(), "query", []string{"accepted"}); err != nil {
		t.Fatalf("Search after recovery: %v", err)
	}
	got = batchSizes(embedder.batches)
	if len(got) != 2 || got[0] != 1 || got[1] != 4 {
		t.Fatalf("recovery batches = %v, want query then only the failed 4 ADRs", got)
	}
}
