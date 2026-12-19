package rag

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func linkDirectoryForRAGTest(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err == nil {
		return
	} else if runtime.GOOS != "windows" {
		t.Skipf("directory symlinks are unavailable: %v", err)
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Skipf("directory symlinks and junctions are unavailable: %v: %s", err, strings.TrimSpace(string(out)))
	}
}

func TestSearchServiceRejectsSymlinkedEmbeddingsRoot(t *testing.T) {
	dir := t.TempDir()
	path, _ := writeSearchADR(t, dir, 0, "accepted", "Original body.")
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "precious.dat"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}

	digest := sha256.Sum256(mustRead(t, path))
	external := embeddingCache{
		SchemaVersion: cacheSchemaVersion, Model: "test/model",
		SHA256: hex.EncodeToString(digest[:]), GeneratedAt: time.Now().UTC(),
		Vector: []float64{1, 0},
	}
	encoded, err := json.MarshalIndent(external, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, filepath.Base(cachePath(path, "test/model"))), append(encoded, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDirectoryForRAGTest(t, outside, filepath.Join(dir, embeddingsDir))

	embedder := &fakeEmbedder{}
	service := NewService(dir, "test/model", embedder)
	if _, err := service.Search(context.Background(), "query", []string{"accepted"}); err == nil {
		t.Fatal("Search accepted a symlinked .embeddings root")
	}
	if len(embedder.inputs) != 0 {
		t.Fatalf("Search called the embedding provider after rejecting the symlinked cache root: %v", batchSizes(embedder.inputs))
	}
	entries, err := os.ReadDir(outside)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("Search wrote into the linked outside directory: %v", entries)
	}
	if _, err := service.Enrich(context.Background()); err == nil {
		t.Fatal("Enrich succeeded with a symlinked .embeddings root")
	}
}
