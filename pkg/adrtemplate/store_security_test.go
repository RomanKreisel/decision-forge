package adrtemplate

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/config"
)

func TestWriteDefaultTemplateRejectsSymlinkedTemplatesDirectory(t *testing.T) {
	base := t.TempDir()
	adrDir := filepath.Join(base, "adr")
	outside := filepath.Join(base, "outside")
	for _, dir := range []string{adrDir, outside} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	linkDirectoryForTemplateTest(t, outside, filepath.Join(adrDir, "templates"))

	if err := WriteDefaultTemplate(adrDir); err == nil {
		t.Fatal("WriteDefaultTemplate wrote through a symlinked templates directory")
	}
	if _, err := os.Stat(filepath.Join(outside, "adr-template.md")); !os.IsNotExist(err) {
		t.Fatalf("WriteDefaultTemplate created a file outside adr_dir: %v", err)
	}
}

func TestTemplateStoreAcceptsOnlyOneConcurrentWriteWithSameETag(t *testing.T) {
	store, _ := defaultStore(t)
	current, err := store.Read()
	if err != nil {
		t.Fatal(err)
	}
	etag := ETag(current.Content)
	const workers = 8
	var wg sync.WaitGroup
	results := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, err := store.Write([]byte("# concurrent\n"), etag)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	succeeded := 0
	conflicts := 0
	for err := range results {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, ErrTemplateConflict):
			conflicts++
		default:
			t.Fatalf("unexpected concurrent write error: %v", err)
		}
	}
	if succeeded != 1 || conflicts != workers-1 {
		t.Fatalf("concurrent writes: succeeded=%d conflicts=%d, want 1 and %d", succeeded, conflicts, workers-1)
	}
}

func TestCreateByNameDoesNotTreatReadErrorAsMissing(t *testing.T) {
	dir := t.TempDir()
	// A directory at the template path makes ReadByName fail with a non-
	// ErrTemplateNotFound error; CreateByName must propagate it instead of
	// trying to write.
	templatePath := filepath.Join(dir, "templates", "custom.md")
	if err := os.MkdirAll(templatePath, 0o755); err != nil {
		t.Fatal(err)
	}
	store := NewStore(dir, []config.TemplateRef{{Name: "Custom", Path: "templates/custom.md"}})
	if _, _, err := store.CreateByName("Custom", []byte("content")); err == nil || errors.Is(err, ErrTemplateAlreadyExists) {
		t.Fatalf("CreateByName error = %v, want the read error", err)
	}
}
