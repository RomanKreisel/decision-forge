package rag

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestSearchAndEnrichValidationErrors(t *testing.T) {
	dir := t.TempDir()
	embedder := &fakeEmbedder{}
	service := NewService(dir, "model", embedder)
	if _, err := service.Search(context.Background(), " ", nil); err == nil {
		t.Fatal("Search accepted an empty query")
	}
	noModel := NewService(dir, "", embedder)
	if _, err := noModel.Search(context.Background(), "query", nil); err == nil {
		t.Fatal("Search succeeded without a model")
	}
	if _, err := noModel.Enrich(context.Background()); err == nil {
		t.Fatal("Enrich succeeded without a model")
	}
	if _, err := noModel.Recalculate(context.Background()); err == nil {
		t.Fatal("Recalculate succeeded without a model")
	}
	noEmbedder := NewService(dir, "model", nil)
	if _, err := noEmbedder.Search(context.Background(), "query", nil); err == nil {
		t.Fatal("Search succeeded without an embedder")
	}
	if _, err := noEmbedder.Enrich(context.Background()); err == nil {
		t.Fatal("Enrich succeeded without an embedder")
	}
	if _, err := noEmbedder.Recalculate(context.Background()); err == nil {
		t.Fatal("Recalculate succeeded without an embedder")
	}
	if err := noEmbedder.RecalculateOne(context.Background(), filepath.Join(dir, "missing.md")); err == nil {
		t.Fatal("RecalculateOne succeeded without an embedder")
	}
	if err := service.RecalculateOne(context.Background(), filepath.Join(dir, "missing.md")); err == nil {
		t.Fatal("RecalculateOne succeeded for a missing file")
	}
}

func TestSidecarStatusAndProgressCallbacks(t *testing.T) {
	dir := t.TempDir()
	writeSearchADR(t, dir, 0, "accepted", "Body.")
	writeSearchADR(t, dir, 1, "accepted", "Body.")

	unconfigured := NewService(dir, "", &fakeEmbedder{})
	status, err := unconfigured.SidecarStatus()
	if err != nil || status.Configured || status.Total != 2 || status.UpToDate != 0 {
		t.Fatalf("unconfigured sidecar status = %+v, err=%v", status, err)
	}

	service := NewService(dir, "model", &fakeEmbedder{})
	status, err = service.SidecarStatus()
	if err != nil || !status.Configured || status.UpToDate != 0 {
		t.Fatalf("cold sidecar status = %+v, err=%v", status, err)
	}
	var progress [][2]int
	written, err := service.EnrichWithProgress(context.Background(), func(done, total int) {
		progress = append(progress, [2]int{done, total})
	})
	if err != nil || written != 2 {
		t.Fatalf("EnrichWithProgress written=%d err=%v", written, err)
	}
	if len(progress) < 2 || progress[0] != [2]int{0, 2} || progress[len(progress)-1] != [2]int{2, 2} {
		t.Fatalf("progress = %v", progress)
	}
	status, err = service.SidecarStatus()
	if err != nil || status.UpToDate != 2 {
		t.Fatalf("warm sidecar status = %+v, err=%v", status, err)
	}

	progress = nil
	recalculated, err := service.RecalculateWithProgress(context.Background(), func(done, total int) {
		progress = append(progress, [2]int{done, total})
	})
	if err != nil || recalculated != 2 {
		t.Fatalf("RecalculateWithProgress = %d, err=%v", recalculated, err)
	}
	if len(progress) < 2 || progress[len(progress)-1] != [2]int{2, 2} {
		t.Fatalf("recalculate progress = %v", progress)
	}
	if err := service.RecalculateOne(context.Background(), filepath.Join(dir, "missing.md")); err == nil {
		t.Fatal("RecalculateOne accepted a missing file")
	}
	badPath := filepath.Join(dir, "bad.md")
	if err := os.WriteFile(badPath, []byte("not an ADR"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := service.RecalculateOne(context.Background(), badPath); err == nil {
		t.Fatal("RecalculateOne accepted malformed content")
	}
}

func TestEnsureCacheGitignoreValidation(t *testing.T) {
	if err := EnsureCacheGitignore(""); err == nil {
		t.Fatal("EnsureCacheGitignore accepted an empty path")
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := EnsureCacheGitignore(file); err == nil {
		t.Fatal("EnsureCacheGitignore accepted a regular file")
	}
}
