package adrstore

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	adrdom "github.com/romankreisel/decision-forge/pkg/adr"
)

func TestSnapshotCacheHitsAvoidFileAndDirectoryReads(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	var reads, dirReads int
	withCovHooks(t, func(h *adrHooks) {
		origRead := h.readFileStableWithinRoot
		h.readFileStableWithinRoot = func(root, path string, maxBytes int64) ([]byte, os.FileInfo, error) {
			reads++
			return origRead(root, path, maxBytes)
		}
		origDir := h.readDirWithinRoot
		h.readDirWithinRoot = func(root, dirPath string) ([]os.DirEntry, error) {
			if filepath.Clean(dirPath) == filepath.Clean(dir) {
				dirReads++
			}
			return origDir(root, dirPath)
		}
	})

	// Cold load scans the directory and parses metadata, but does not retain
	// bodies in the resident snapshot.
	entries, _, err := repo.LoadWithDiagnostics()
	if err != nil {
		t.Fatalf("cold LoadWithDiagnostics: %v", err)
	}
	if len(entries) == 0 || reads == 0 || dirReads == 0 {
		t.Fatalf("cold load did not scan: entries=%d reads=%d dirReads=%d", len(entries), reads, dirReads)
	}
	for _, entry := range entries {
		if entry.Body != "" || entry.data != nil {
			t.Fatalf("resident entry retained body bytes: %+v", entry)
		}
	}

	reads, dirReads = 0, 0
	if _, _, err := repo.LoadWithDiagnostics(); err != nil {
		t.Fatalf("warm LoadWithDiagnostics: %v", err)
	}
	if _, err := repo.AllWithPaths(); err != nil {
		t.Fatalf("warm AllWithPaths: %v", err)
	}
	id := "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b"
	if _, err := repo.FilePath(id); err != nil {
		t.Fatalf("FilePath: %v", err)
	}
	if _, err := repo.Filename(id); err != nil {
		t.Fatalf("Filename: %v", err)
	}
	if _, err := repo.ResolveByUUIDPrefix("1b44c"); err != nil {
		t.Fatalf("ResolveByUUIDPrefix: %v", err)
	}
	if _, _, err := repo.SemanticMetadata(); err != nil {
		t.Fatalf("SemanticMetadata: %v", err)
	}
	if reads != 0 || dirReads != 0 {
		t.Fatalf("warm cache hits performed file reads: reads=%d dirReads=%d", reads, dirReads)
	}

	// GetByUUID reads exactly the one requested file and returns its body.
	if _, _, err := repo.GetByUUID(id); err != nil {
		t.Fatalf("GetByUUID: %v", err)
	}
	if reads != 1 || dirReads != 0 {
		t.Fatalf("GetByUUID reads: reads=%d dirReads=%d, want 1/0", reads, dirReads)
	}
}

func TestApplyChangesPatchesOnlyAffectedEntries(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	if _, err := repo.AllWithPaths(); err != nil {
		t.Fatalf("warm AllWithPaths: %v", err)
	}
	var reads, dirReads int
	withCovHooks(t, func(h *adrHooks) {
		origRead := h.readFileStableWithinRoot
		h.readFileStableWithinRoot = func(root, path string, maxBytes int64) ([]byte, os.FileInfo, error) {
			reads++
			return origRead(root, path, maxBytes)
		}
		origDir := h.readDirWithinRoot
		h.readDirWithinRoot = func(root, dirPath string) ([]os.DirEntry, error) {
			if filepath.Clean(dirPath) == filepath.Clean(dir) {
				dirReads++
			}
			return origDir(root, dirPath)
		}
	})

	const newID = "44444444-4444-4444-8444-444444444444"
	newPath := filepath.Join(dir, "external-added_"+newID+".md")
	writeFile(t, newPath, newID, "External Added")
	reads, dirReads = 0, 0
	if err := repo.ApplyChanges([]string{newPath}, nil, nil); err != nil {
		t.Fatalf("ApplyChanges added: %v", err)
	}
	if reads != 1 || dirReads != 0 {
		t.Fatalf("added patch reads = %d/%d, want 1/0", reads, dirReads)
	}
	entries, _ := repo.AllWithPaths()
	found := false
	for _, entry := range entries {
		if strings.EqualFold(entry.Frontmatter.ID, newID) {
			found = true
		}
	}
	if !found {
		t.Fatal("ApplyChanges added did not add the entry")
	}

	writeFile(t, newPath, newID, "External Changed")
	reads = 0
	if err := repo.ApplyChanges(nil, []string{newPath}, nil); err != nil {
		t.Fatalf("ApplyChanges changed: %v", err)
	}
	if reads != 1 || dirReads != 0 {
		t.Fatalf("changed patch reads = %d/%d, want 1/0", reads, dirReads)
	}
	entry, _ := repo.AllWithPaths()
	for _, e := range entry {
		if strings.EqualFold(e.Frontmatter.ID, newID) && e.Title != "External Changed" {
			t.Fatalf("changed patch title = %q, want External Changed", e.Title)
		}
	}

	if err := os.Remove(newPath); err != nil {
		t.Fatal(err)
	}
	reads = 0
	if err := repo.ApplyChanges(nil, nil, []string{newPath}); err != nil {
		t.Fatalf("ApplyChanges removed: %v", err)
	}
	if reads != 0 || dirReads != 0 {
		t.Fatalf("removed patch reads = %d/%d, want 0/0", reads, dirReads)
	}
	entries, _ = repo.AllWithPaths()
	for _, e := range entries {
		if strings.EqualFold(e.Frontmatter.ID, newID) {
			t.Fatal("ApplyChanges removed did not remove the entry")
		}
	}
}

func TestOwnWritesPatchSnapshotWithoutRescanning(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	if _, err := repo.AllWithPaths(); err != nil {
		t.Fatalf("warm AllWithPaths: %v", err)
	}
	var reads, dirReads int
	withCovHooks(t, func(h *adrHooks) {
		origRead := h.readFileStableWithinRoot
		h.readFileStableWithinRoot = func(root, path string, maxBytes int64) ([]byte, os.FileInfo, error) {
			reads++
			return origRead(root, path, maxBytes)
		}
		origDir := h.readDirWithinRoot
		h.readDirWithinRoot = func(root, dirPath string) ([]os.DirEntry, error) {
			if filepath.Clean(dirPath) == filepath.Clean(dir) {
				dirReads++
			}
			return origDir(root, dirPath)
		}
	})

	const id = "55555555-5555-4555-8555-555555555555"
	created, err := repo.Create(coverageADR(id, "Snapshot Patched", "Body.\n"))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if reads != 0 || dirReads != 0 {
		t.Fatalf("Create scan reads = %d/%d, want 0/0", reads, dirReads)
	}
	entries, _ := repo.AllWithPaths()
	if len(entries) != 5 {
		t.Fatalf("entries after Create = %d, want 5", len(entries))
	}
	if repo.Generation() == 0 {
		t.Fatal("expected a nonzero corpus generation")
	}
	_ = created

	_, etag, err := repo.GetByUUID(id)
	if err != nil {
		t.Fatalf("GetByUUID: %v", err)
	}
	reads, dirReads = 0, 0
	updated := coverageADR(id, "Snapshot Retitled", "Body.\n")
	if _, _, err := repo.Update(id, updated, etag); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if dirReads != 0 {
		t.Fatalf("Update performed a directory scan: dirReads=%d", dirReads)
	}
	entries, _ = repo.AllWithPaths()
	foundTitle := ""
	for _, e := range entries {
		if e.Frontmatter.ID == id {
			foundTitle = e.Title
		}
	}
	if foundTitle != "Snapshot Retitled" {
		t.Fatalf("patched title = %q, want Snapshot Retitled", foundTitle)
	}

	_, etag, err = repo.GetByUUID(id)
	if err != nil {
		t.Fatalf("GetByUUID after update: %v", err)
	}
	reads, dirReads = 0, 0
	if err := repo.Delete(id, etag); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if reads != 0 {
		t.Fatalf("Delete performed ADR file reads = %d, want 0", reads)
	}
	entries, _ = repo.AllWithPaths()
	if len(entries) != 4 {
		t.Fatalf("entries after Delete = %d, want 4", len(entries))
	}
}

func TestApplyChangesRemovedPathRecreatedBeforeDeliveryKeepsEntry(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	if _, err := repo.AllWithPaths(); err != nil {
		t.Fatalf("warm AllWithPaths: %v", err)
	}
	const id = "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b"
	path := filepath.Join(dir, "go-for-backend-and-cli_"+id+".md")
	// Fast delete-and-recreate replaced the file before the watcher's Removed
	// set was applied. The entry must stay present with the new content.
	writeFile(t, path, id, "Recreated Before Apply")
	if err := repo.ApplyChanges(nil, nil, []string{path}); err != nil {
		t.Fatalf("ApplyChanges removed: %v", err)
	}
	entries, err := repo.AllWithPaths()
	if err != nil {
		t.Fatal(err)
	}
	found := ""
	for _, entry := range entries {
		if entry.Frontmatter.ID == id {
			found = entry.Title
		}
	}
	if found != "Recreated Before Apply" {
		t.Fatalf("title after recreated-removed apply = %q, want Recreated Before Apply", found)
	}
	if _, _, err := repo.GetByUUID(id); err != nil {
		t.Fatalf("GetByUUID after transient removal: %v", err)
	}
}

func TestSnapshotConcurrentReadsAndWrites(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	if _, err := repo.AllWithPaths(); err != nil {
		t.Fatal(err)
	}
	const id = "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b"
	var wg sync.WaitGroup
	errCh := make(chan error, 4)
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				if _, err := repo.AllWithPaths(); err != nil {
					errCh <- err
					return
				}
				if _, _, err := repo.SemanticMetadata(); err != nil {
					errCh <- err
					return
				}
				if _, _, err := repo.GetByUUID(id); err != nil {
					errCh <- err
					return
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for j := 0; j < 20; j++ {
			if err := repo.ApplyChanges(nil, []string{filepath.Join(dir, "go-for-backend-and-cli_"+id+".md")}, nil); err != nil {
				errCh <- err
				return
			}
		}
	}()
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent access: %v", err)
	}
	// The metadata view still describes the corpus.
	entries, err := repo.AllWithPaths()
	if err != nil || len(entries) != 4 {
		t.Fatalf("final entries = %d, err=%v", len(entries), err)
	}
	found := false
	for _, e := range entries {
		if e.Frontmatter.ID == id && e.Title == "Go for Backend and CLI" {
			found = true
		}
	}
	if !found {
		t.Fatal("final snapshot lost the target ADR")
	}
	if _, err := adrdom.ParseBytes([]byte("---\nid: x\n---\n# X\n\nBody\n")); err != nil {
		t.Fatal(err)
	}
}
