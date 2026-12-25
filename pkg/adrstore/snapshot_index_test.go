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
	if _, err := repo.MetadataCorpus(); err != nil {
		t.Fatalf("MetadataCorpus: %v", err)
	}
	if _, err := repo.SlugLookup(nil); err != nil {
		t.Fatalf("SlugLookup: %v", err)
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
	if reads != 1 || dirReads != 0 {
		t.Fatalf("Update reads = %d/%d, want only target read and no directory scan", reads, dirReads)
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

func snapshotConsistent(t *testing.T, repo *FSAdrRepository) {
	t.Helper()
	repo.snapshotMu.RLock()
	snap := repo.snapshot
	repo.snapshotMu.RUnlock()
	if snap == nil {
		t.Fatal("snapshot is nil")
	}
	if len(snap.entries) != len(snap.byPath) {
		t.Fatalf("entries=%d byPath=%d", len(snap.entries), len(snap.byPath))
	}
	seenUUID := map[string]int{}
	seenFilename := map[string]bool{}
	seenSlug := map[string]int{}
	for _, entry := range snap.entries {
		if snap.byPath[entry.Path] != entry {
			t.Fatalf("byPath[%q] does not point at entry", entry.Path)
		}
		name := strings.ToLower(filepath.Base(entry.Path))
		if snap.byFilename[name] != entry {
			t.Fatalf("byFilename[%q] does not point at entry", name)
		}
		seenFilename[name] = true
		if slug := strings.ToLower(slugOfFilename(entry.Path)); slug != "" {
			seenSlug[slug]++
			found := false
			for _, candidate := range snap.bySlug[slug] {
				if candidate == entry {
					found = true
				}
			}
			if !found {
				t.Fatalf("bySlug[%q] missing entry %q", slug, entry.Path)
			}
		}
		if id := strings.ToLower(strings.TrimSpace(entry.Frontmatter.ID)); id != "" {
			seenUUID[id]++
			found := false
			for _, candidate := range snap.byUUID[id] {
				if candidate == entry {
					found = true
				}
			}
			if !found {
				t.Fatalf("byUUID[%q] missing entry %q", id, entry.Path)
			}
		}
	}
	if len(seenFilename) != len(snap.byFilename) {
		t.Fatalf("byFilename has %d entries, want %d", len(snap.byFilename), len(seenFilename))
	}
	if len(seenSlug) != len(snap.bySlug) {
		t.Fatalf("bySlug has %d entries, want %d", len(snap.bySlug), len(seenSlug))
	}
	for slug, count := range seenSlug {
		if len(snap.bySlug[slug]) != count {
			t.Fatalf("bySlug[%q] has %d entries, want %d", slug, len(snap.bySlug[slug]), count)
		}
	}
	for id, count := range seenUUID {
		if len(snap.byUUID[id]) != count {
			t.Fatalf("byUUID[%q] has %d entries, want %d", id, len(snap.byUUID[id]), count)
		}
	}
	if len(seenUUID) != len(snap.sortedUUIDs) {
		t.Fatalf("sortedUUIDs=%d, distinct UUIDs=%d", len(snap.sortedUUIDs), len(seenUUID))
	}
	wantShort := adrdom.ShortestUniquePrefixes(snap.sortedUUIDs)
	if len(wantShort) != len(snap.shortIDs) {
		t.Fatalf("shortIDs=%d, want %d", len(snap.shortIDs), len(wantShort))
	}
	for id, prefix := range wantShort {
		if snap.shortIDs[id] != prefix {
			t.Fatalf("shortIDs[%q] = %q, want %q", id, snap.shortIDs[id], prefix)
		}
	}
	// slugLookup should match the last entry for each raw ID (mirroring Add).
	wantSlugs := map[string]string{}
	for _, entry := range snap.entries {
		if slug := adrdom.KebabCase(entry.Title); slug != "" && entry.Frontmatter.ID != "" {
			wantSlugs[entry.Frontmatter.ID] = slug
		}
	}
	for id, slug := range wantSlugs {
		if snap.slugLookup[id] != slug {
			t.Fatalf("slugLookup[%q] = %q, want %q", id, snap.slugLookup[id], slug)
		}
	}
	if len(wantSlugs) != len(snap.slugLookup) {
		t.Fatalf("slugLookup=%d, want %d", len(snap.slugLookup), len(wantSlugs))
	}
}

func TestSnapshotPatchConsistencyAndShortIDStability(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	if _, err := repo.AllWithPaths(); err != nil {
		t.Fatal(err)
	}
	snapshotConsistent(t, repo)
	repo.snapshotMu.RLock()
	beforeShort := make(map[string]string, len(repo.snapshot.shortIDs))
	for id, prefix := range repo.snapshot.shortIDs {
		beforeShort[id] = prefix
	}
	beforeSorted := append([]string(nil), repo.snapshot.sortedUUIDs...)
	repo.snapshotMu.RUnlock()

	// In-place content/title update keeps UUID set and short IDs stable.
	const id = "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b"
	_, etag, err := repo.GetByUUID(id)
	if err != nil {
		t.Fatal(err)
	}
	updated := coverageADR(id, "Go for Backend and CLI Retitled", "## Context\n\nUpdated.\n")
	if _, _, err := repo.Update(id, updated, etag); err != nil {
		t.Fatalf("Update: %v", err)
	}
	snapshotConsistent(t, repo)
	repo.snapshotMu.RLock()
	for id, prefix := range beforeShort {
		if repo.snapshot.shortIDs[id] != prefix {
			t.Fatalf("short ID for %s changed from %q to %q on in-place update", id, prefix, repo.snapshot.shortIDs[id])
		}
	}
	if strings.Join(repo.snapshot.sortedUUIDs, ",") != strings.Join(beforeSorted, ",") {
		t.Fatalf("sortedUUIDs changed on in-place update")
	}
	if repo.snapshot.slugLookup[id] != "go-for-backend-and-cli-retitled" {
		t.Fatalf("slugLookup after title change = %q", repo.snapshot.slugLookup[id])
	}
	repo.snapshotMu.RUnlock()

	// Duplicate identity attempts leave the snapshot unchanged.
	const dupID = "55555555-5555-4555-8555-555555555555"
	if _, err := repo.Create(coverageADR(dupID, "Go for Backend and CLI Retitled", "Body.\n")); err == nil {
		t.Fatal("Create accepted duplicate title")
	}
	snapshotConsistent(t, repo)
	entries, _ := repo.AllWithPaths()
	if len(entries) != 4 {
		t.Fatalf("entries after rejected duplicate = %d, want 4", len(entries))
	}

	// Create recomputes short IDs once with the linear helper.
	created, err := repo.Create(coverageADR(dupID, "Unique New Decision", "Body.\n"))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	_ = created
	snapshotConsistent(t, repo)
	repo.snapshotMu.RLock()
	if repo.snapshot.shortIDs[dupID] != "5" {
		t.Fatalf("shortID for new UUID = %q, want 5", repo.snapshot.shortIDs[dupID])
	}
	repo.snapshotMu.RUnlock()

	// Delete removes the entry and recomputes short IDs.
	_, etag, err = repo.GetByUUID(dupID)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Delete(dupID, etag); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	snapshotConsistent(t, repo)
	repo.snapshotMu.RLock()
	if _, ok := repo.snapshot.shortIDs[dupID]; ok {
		t.Fatal("shortID for deleted UUID still present")
	}
	repo.snapshotMu.RUnlock()

	// Restore/Recreate patch consistently too.
	originalBytes, err := os.ReadFile(filepath.Join(dir, "some-adr_00000000-0000-4000-8000-000000000000.md"))
	if err != nil {
		t.Fatal(err)
	}
	const restoreID = "00000000-0000-4000-8000-000000000000"
	_, restoreETag, err := repo.GetByUUID(restoreID)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Delete(restoreID, restoreETag); err != nil {
		t.Fatal(err)
	}
	snapshotConsistent(t, repo)
	if _, err := repo.Recreate(restoreID, "some-adr_"+restoreID+".md", originalBytes); err != nil {
		t.Fatalf("Recreate: %v", err)
	}
	snapshotConsistent(t, repo)
	_, restoreETag, err = repo.GetByUUID(restoreID)
	if err != nil {
		t.Fatal(err)
	}
	replacement := []byte(strings.Replace(string(originalBytes), "Some ADR", "Some ADR Restored", 1))
	if _, err := repo.Restore(restoreID, replacement, restoreETag); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	snapshotConsistent(t, repo)
}

func TestApplyChangesBatchesIntoOneConsistentPatch(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	if _, err := repo.AllWithPaths(); err != nil {
		t.Fatal(err)
	}
	const addedID = "66666666-6666-4666-8666-666666666666"
	addedPath := filepath.Join(dir, "batched-added_"+addedID+".md")
	writeFile(t, addedPath, addedID, "Batched Added")
	const changedID = "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b"
	changedPath := filepath.Join(dir, "go-for-backend-and-cli_"+changedID+".md")
	writeFile(t, changedPath, changedID, "Batched Changed")
	const removedID = "8a0de2ea-df9c-42b1-9d8f-a018989b425f"
	removedPath := filepath.Join(dir, "angular-with-signals-for-frontend_"+removedID+".md")
	if err := os.Remove(removedPath); err != nil {
		t.Fatal(err)
	}
	if err := repo.ApplyChanges([]string{addedPath}, []string{changedPath}, []string{removedPath}); err != nil {
		t.Fatalf("ApplyChanges batch: %v", err)
	}
	snapshotConsistent(t, repo)
	entries, _ := repo.AllWithPaths()
	byID := map[string]*FSAdr{}
	for _, entry := range entries {
		byID[entry.Frontmatter.ID] = entry
	}
	if byID[addedID] == nil || byID[addedID].Title != "Batched Added" {
		t.Fatalf("added entry = %+v", byID[addedID])
	}
	if byID[changedID] == nil || byID[changedID].Title != "Batched Changed" {
		t.Fatalf("changed entry = %+v", byID[changedID])
	}
	if byID[removedID] != nil {
		t.Fatalf("removed entry still present: %+v", byID[removedID])
	}
}

func TestSnapshotAttachmentRefsUpdateWithContent(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	const id = "77777777-7777-4777-8777-777777777777"
	body := "See ![pic](attachments/" + id + "/pic.png).\n"
	if _, err := repo.Create(coverageADR(id, "Attachment Decision", body)); err != nil {
		t.Fatalf("Create: %v", err)
	}
	inventory := adrdom.AttachmentInventory{Owners: map[string]map[string]bool{id: {"pic.png": true}}}
	hasUnreferenced := func() bool {
		corpus, err := repo.MetadataCorpus()
		if err != nil {
			t.Fatal(err)
		}
		for _, af := range corpus.LintAllWithAttachments(inventory) {
			for _, f := range af.Findings {
				if f.Code == "attachmentUnreferenced" {
					return true
				}
			}
		}
		return false
	}
	if hasUnreferenced() {
		t.Fatal("metadata corpus did not see cached attachment ref after create")
	}
	_, etag, err := repo.GetByUUID(id)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.Update(id, coverageADR(id, "Attachment Decision", "No attachment link now.\n"), etag); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if !hasUnreferenced() {
		t.Fatal("replacing the ADR did not drop its old cached attachment refs")
	}
	snapshotConsistent(t, repo)
}
