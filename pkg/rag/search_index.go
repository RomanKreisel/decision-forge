package rag

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

type pendingDoc struct {
	doc      MetadataDocument
	markdown []byte
}

// SearchBreakdown reports where one search spent its local time and how much
// I/O it performed. ProviderEmbed is the embedding provider call duration;
// subtracting it from the caller's measured total gives local overhead.
type SearchBreakdown struct {
	CorpusIndex   time.Duration
	VectorLoad    time.Duration
	ProviderEmbed time.Duration
	Cosine        time.Duration
	BodyReads     time.Duration
	SidecarReads  int
	BodyReadCount int
	EmbeddedDocs  int
}

// Search embeds the query on every call, filters and facets from cached
// metadata, scores resident float32 vectors with float64 accumulation, and
// reads only the selected top-K ADR bodies. Warm searches do not read
// embedding sidecars or scan per-hit repository files.
func (s *Service) Search(ctx context.Context, query string, statuses []string) (*SearchResult, error) {
	result, _, err := s.SearchWithBreakdown(ctx, query, statuses)
	return result, err
}

// SearchWithBreakdown is Search plus phase timings and I/O counters for the
// scale harness and diagnostics.
func (s *Service) SearchWithBreakdown(ctx context.Context, query string, statuses []string) (*SearchResult, SearchBreakdown, error) {
	var breakdown SearchBreakdown
	result, err := s.searchWithBreakdown(ctx, query, statuses, &breakdown)
	return result, breakdown, err
}

func (s *Service) searchWithBreakdown(ctx context.Context, query string, statuses []string, breakdown *SearchBreakdown) (*SearchResult, error) {
	if strings.TrimSpace(query) == "" {
		return nil, errors.New("semantic search query is empty")
	}
	if strings.TrimSpace(s.embeddingModel) == "" {
		return nil, errors.New("no embedding model is configured")
	}
	if s.embedder == nil {
		return nil, errors.New("embedding provider client is unavailable")
	}
	if err := validateCacheRoot(s.adrDir); err != nil {
		return nil, err
	}
	// The cache and its ignore rule are disposable. If the corpus cannot be
	// written (read-only mount, missing permissions), search still works from
	// memory; cache writes are skipped so no unignored sidecars are created.
	cacheWritable := EnsureCacheGitignore(s.adrDir) == nil

	corpusStart := time.Now()
	documents, _, err := s.metadataDocuments()
	breakdown.CorpusIndex = time.Since(corpusStart)
	if err != nil {
		return nil, err
	}
	docByKey := make(map[string]MetadataDocument, len(documents))
	for _, doc := range documents {
		docByKey[documentKey(doc)] = doc
	}
	statusFilter := make(map[string]bool, len(statuses))
	for _, status := range statuses {
		statusFilter[status] = true
	}
	allStatuses := len(statusFilter) == 0
	statusCounts := make(map[string]int)
	eligibleCount := 0
	for _, doc := range documents {
		statusCounts[doc.Status]++
		if allStatuses || statusFilter[doc.Status] {
			eligibleCount++
		}
	}
	if eligibleCount == 0 {
		return &SearchResult{Hits: []Hit{}, EligibleCount: 0, StatusCounts: statusCounts}, nil
	}

	index := s.ensureVectorIndex()
	index.mu.Lock()
	defer index.mu.Unlock()

	vectorStart := time.Now()
	validEntries, missing, sidecarReads, err := s.prepareIndexLocked(index, documents)
	breakdown.VectorLoad = time.Since(vectorStart)
	breakdown.SidecarReads += sidecarReads
	if err != nil {
		return nil, err
	}
	missingDocs := make([]pendingDoc, 0, len(missing))
	for _, doc := range missing {
		markdown, readErr := fsutil.ReadCorpusFileWithinRoot(s.adrDir, doc.Path)
		if readErr != nil {
			if errors.Is(readErr, fsutil.ErrUnsafePath) {
				return nil, fmt.Errorf("ADR file %s is a symlink or junction; refusing to embed content outside the ADR directory: %w", filepath.Base(doc.Path), readErr)
			}
			return nil, fmt.Errorf("read ADR file %s: %w", filepath.Base(doc.Path), readErr)
		}
		missingDocs = append(missingDocs, pendingDoc{doc: doc, markdown: markdown})
	}

	// Embed the query separately from document batches so one large corpus
	// refresh cannot put the query in an oversized provider request.
	embedStart := time.Now()
	queryVectors, err := s.embedder.Embeddings(ctx, s.embeddingModel, []string{query})
	breakdown.ProviderEmbed += time.Since(embedStart)
	if err != nil {
		index.entries = validEntries
		index.rebuildByID()
		index.loaded = true
		return nil, fmt.Errorf("embed query: %w", err)
	}
	if len(queryVectors) != 1 {
		sortVectorEntries(index.entries)
		index.rebuildByID()
		index.loaded = true
		return nil, errors.New("embedding provider returned an incomplete vector batch")
	}
	queryVector := queryVectors[0]
	if !validVector(queryVector) {
		sortVectorEntries(index.entries)
		index.rebuildByID()
		index.loaded = true
		return nil, errors.New("embedding provider returned an invalid query vector")
	}

	// Validate resident vectors against the query dimension. A sidecar whose
	// vector length disagrees with the embedding model is stale: drop it and
	// re-embed only that ADR instead of failing the whole search.
	queryDim := len(queryVector)
	mismatchedResident := make([]MetadataDocument, 0)
	if len(index.entries) > 0 {
		kept := make([]VectorEntry, 0, len(index.entries))
		for _, entry := range index.entries {
			if len(entry.Vector) != queryDim {
				if doc, ok := docByKey[entryKey(entry)]; ok {
					mismatchedResident = append(mismatchedResident, doc)
				}
				continue
			}
			kept = append(kept, entry)
		}
		if len(mismatchedResident) > 0 {
			index.entries = kept
			index.rebuildByID()
		}
	}
	if len(mismatchedResident) > 0 {
		pending := make([]pendingDoc, 0, len(mismatchedResident))
		for _, doc := range mismatchedResident {
			markdown, readErr := fsutil.ReadCorpusFileWithinRoot(s.adrDir, doc.Path)
			if readErr != nil {
				sortVectorEntries(index.entries)
				index.rebuildByID()
				index.loaded = true
				return nil, fmt.Errorf("read ADR file %s: %w", filepath.Base(doc.Path), readErr)
			}
			pending = append(pending, pendingDoc{doc: doc, markdown: markdown})
		}
		if embedErr := s.embedPendingDocuments(ctx, index, pending, queryDim, &cacheWritable, breakdown); embedErr != nil {
			return nil, fmt.Errorf("embed changed ADRs: %w", embedErr)
		}
	}
	if len(missingDocs) > 0 {
		if embedErr := s.embedPendingDocuments(ctx, index, missingDocs, queryDim, &cacheWritable, breakdown); embedErr != nil {
			return nil, fmt.Errorf("embed changed ADRs: %w", embedErr)
		}
		sortVectorEntries(index.entries)
		index.rebuildByID()
	}
	index.loaded = true

	type scoredEntry struct {
		entry VectorEntry
		score float64
	}
	cosineStart := time.Now()
	scored := make([]scoredEntry, 0, len(index.entries))
	for _, entry := range index.entries {
		if !allStatuses && !statusFilter[entry.Status] {
			continue
		}
		similarity, err := cosineSimilarity32(queryVector, entry.Vector)
		if err != nil {
			return nil, fmt.Errorf("compare ADR %s: %w", filepath.Base(entry.Path), err)
		}
		scored = append(scored, scoredEntry{entry: entry, score: similarity})
	}
	breakdown.Cosine = time.Since(cosineStart)
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].score == scored[j].score {
			return scored[i].entry.ID < scored[j].entry.ID
		}
		return scored[i].score > scored[j].score
	})
	cutoff := 0
	for cutoff < len(scored) && scored[cutoff].score >= relevanceThreshold {
		cutoff++
	}
	limit := cutoff
	if limit < minResults {
		limit = minResults
	}
	if limit > len(scored) {
		limit = len(scored)
	}
	selected := scored[:limit]
	result := &SearchResult{
		Hits: make([]Hit, 0, len(selected)), EligibleCount: eligibleCount, StatusCounts: statusCounts,
	}
	bodyStart := time.Now()
	breakdown.BodyReadCount += len(selected)
	for _, item := range selected {
		// Read only the final selected hit bodies; this is the warm path's
		// only ADR body I/O.
		data, readErr := fsutil.ReadCorpusFileWithinRoot(s.adrDir, item.entry.Path)
		if readErr != nil {
			if errors.Is(readErr, fsutil.ErrUnsafePath) {
				return nil, fmt.Errorf("ADR file %s is a symlink or junction; refusing to embed content outside the ADR directory: %w", filepath.Base(item.entry.Path), readErr)
			}
			return nil, fmt.Errorf("read ADR file %s: %w", filepath.Base(item.entry.Path), readErr)
		}
		parsed, parseErr := adr.ParseBytes(data)
		if parseErr != nil {
			return nil, fmt.Errorf("parse ADR file %s: %w", filepath.Base(item.entry.Path), parseErr)
		}
		entry := item.entry
		result.Hits = append(result.Hits, Hit{
			ID: entry.ID, Reference: entry.Reference, Title: entry.Title,
			Status: entry.Status, Date: entry.Date, Labels: append([]string(nil), entry.Labels...),
			Path: entry.Path, Filename: filepath.Base(entry.Path),
			Score: item.score, Body: parsed.Body,
		})
	}
	breakdown.BodyReads = time.Since(bodyStart)
	return result, nil
}

const (
	embeddingBatchMaxDocs  = embeddingRefreshBatchSize
	embeddingBatchMaxChars = 24_000
)

// embedPendingDocuments sends pending document bodies in bounded batches,
// validating and caching each batch as it arrives so a later failure keeps
// every earlier valid vector resident.
func (s *Service) embedPendingDocuments(ctx context.Context, index *VectorIndex, pending []pendingDoc, queryDim int, cacheWritable *bool, breakdown *SearchBreakdown) error {
	batches := batchPendingDocuments(pending)
	for _, batch := range batches {
		inputs := make([]string, len(batch))
		for i := range batch {
			inputs[i] = string(batch[i].markdown)
		}
		embedStart := time.Now()
		vectors, err := s.embedder.Embeddings(ctx, s.embeddingModel, inputs)
		breakdown.ProviderEmbed += time.Since(embedStart)
		if err != nil {
			sortVectorEntries(index.entries)
			index.rebuildByID()
			index.loaded = true
			return err
		}
		if len(vectors) != len(batch) {
			sortVectorEntries(index.entries)
			index.rebuildByID()
			index.loaded = true
			return errors.New("embedding provider returned an incomplete vector batch")
		}
		for i, item := range batch {
			vector := vectors[i]
			if len(vector) != queryDim || !validVector(vector) {
				sortVectorEntries(index.entries)
				index.rebuildByID()
				index.loaded = true
				return fmt.Errorf("embedding provider returned an invalid vector for %s", filepath.Base(item.doc.Path))
			}
			f32 := vectorToFloat32(vector)
			index.entries = append(index.entries, entryFromDocument(item.doc, f32))
			breakdown.EmbeddedDocs++
			if *cacheWritable {
				if err := writeCache(s.adrDir, item.doc.Path, s.embeddingModel, item.doc.ContentHash, vector); err != nil {
					// A cache write failure must not fail the search: the vector is
					// already in memory for this request.
					*cacheWritable = false
				}
			}
		}
		index.rebuildByID()
	}
	return nil
}

func batchPendingDocuments(pending []pendingDoc) [][]pendingDoc {
	var batches [][]pendingDoc
	current := make([]pendingDoc, 0, embeddingBatchMaxDocs)
	chars := 0
	for _, item := range pending {
		size := len(item.markdown)
		if size > embeddingBatchMaxChars {
			size = embeddingBatchMaxChars
		}
		if len(current) > 0 && (len(current) >= embeddingBatchMaxDocs || chars+size > embeddingBatchMaxChars) {
			batches = append(batches, current)
			current = make([]pendingDoc, 0, embeddingBatchMaxDocs)
			chars = 0
		}
		current = append(current, item)
		chars += size
	}
	if len(current) > 0 {
		batches = append(batches, current)
	}
	return batches
}

// metadataDocuments returns the current body-free corpus metadata from the
// configured provider or from the standalone local metadata cache.
func (s *Service) metadataDocuments() ([]MetadataDocument, int64, error) {
	if s.metadataProvider != nil {
		docs, generation, err := s.metadataProvider()
		if err != nil {
			return nil, 0, err
		}
		out := make([]MetadataDocument, len(docs))
		for i, doc := range docs {
			if doc.Filename == "" {
				doc.Filename = filepath.Base(doc.Path)
			}
			if doc.Reference == "" {
				doc.Reference = referenceForDocument(doc.Path, doc.ID)
			}
			out[i] = doc
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].Path < out[j].Path })
		return out, generation, nil
	}
	return s.localMetadataDocuments()
}

// localMetadataDocuments is the standalone Service path: it scans the ADR
// directory once, then reuses cached metadata while file size and modtime are
// unchanged. Only changed files are re-read and parsed.
func (s *Service) localMetadataDocuments() ([]MetadataDocument, int64, error) {
	s.localMu.Lock()
	defer s.localMu.Unlock()
	if err := fsutil.ValidateDirNotLinked(s.adrDir); err != nil {
		return nil, 0, fmt.Errorf("ADR directory: %w", err)
	}
	entries, err := fsutil.ReadDirWithinRoot(s.adrDir, s.adrDir)
	if err != nil {
		return nil, 0, fmt.Errorf("read ADR directory: %w", err)
	}
	next := make(map[string]MetadataDocument, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".md") || strings.EqualFold(entry.Name(), "README.md") {
			continue
		}
		path := filepath.Join(s.adrDir, entry.Name())
		info, statErr := fsutil.StatWithinRoot(s.adrDir, path)
		if statErr != nil {
			return nil, 0, fmt.Errorf("read ADR file %s: %w", entry.Name(), statErr)
		}
		if cached, ok := s.localDocs[path]; ok && cached.Size == info.Size() && cached.ModTime.Equal(info.ModTime()) {
			next[path] = cached
			continue
		}
		markdown, readErr := fsutil.ReadCorpusFileWithinRoot(s.adrDir, path)
		if readErr != nil {
			if errors.Is(readErr, fsutil.ErrUnsafePath) {
				return nil, 0, fmt.Errorf("ADR file %s is a symlink or junction; refusing to embed content outside the ADR directory: %w", entry.Name(), readErr)
			}
			return nil, 0, fmt.Errorf("read ADR file %s: %w", entry.Name(), readErr)
		}
		parsed, parseErr := adr.ParseBytes(markdown)
		if parseErr != nil {
			return nil, 0, fmt.Errorf("parse ADR file %s: %w", entry.Name(), parseErr)
		}
		digest := sha256.Sum256(markdown)
		doc := MetadataDocument{
			ID: parsed.Frontmatter.ID, Path: path, Filename: entry.Name(),
			Reference: referenceForDocument(path, parsed.Frontmatter.ID),
			Title:     parsed.Title, Status: parsed.Frontmatter.Status, Date: parsed.Frontmatter.Date,
			Labels:      append([]string(nil), parsed.Frontmatter.Labels...),
			ContentHash: hex.EncodeToString(digest[:]), Size: info.Size(), ModTime: info.ModTime(),
		}
		next[path] = doc
	}
	if len(next) != len(s.localDocs) {
		s.localGeneration++
	}
	for path := range next {
		if _, ok := s.localDocs[path]; !ok {
			s.localGeneration++
			break
		}
	}
	for path := range s.localDocs {
		if _, ok := next[path]; !ok {
			s.localGeneration++
			break
		}
	}
	s.localDocs = next
	generation := s.localGeneration

	docs := make([]MetadataDocument, 0, len(next))
	for _, doc := range next {
		docs = append(docs, doc)
	}
	sort.SliceStable(docs, func(i, j int) bool { return docs[i].Path < docs[j].Path })
	return docs, generation, nil
}

func (s *Service) ensureVectorIndex() *VectorIndex {
	resolved := s.adrDir
	if abs, err := filepath.Abs(s.adrDir); err == nil {
		resolved = abs
	}
	resolved = filepath.Clean(resolved)
	if s.vectorIndex == nil || s.vectorIndex.model != s.embeddingModel || s.vectorIndex.adrDir != resolved {
		s.vectorIndex = NewVectorIndex(s.adrDir, s.embeddingModel)
	}
	return s.vectorIndex
}

// prepareIndexLocked diffs the cached index against current metadata by
// (UUID/ContentHash), retains unchanged vectors without sidecar reads, loads
// sidecars once for cold/new/changed entries, and returns the documents that
// still need embedding. Valid entries are published even if the subsequent
// provider call fails.
func (s *Service) prepareIndexLocked(index *VectorIndex, docs []MetadataDocument) ([]VectorEntry, []MetadataDocument, int, error) {
	cold := !index.loaded || index.model != s.embeddingModel || len(index.entries) == 0
	existing := make(map[string]VectorEntry, len(index.entries))
	if !cold {
		for _, entry := range index.entries {
			existing[entryKey(entry)] = entry
		}
	}
	valid := make([]VectorEntry, 0, len(docs))
	toCheck := make([]MetadataDocument, 0)
	for _, doc := range docs {
		if !cold {
			if entry, ok := existing[documentKey(doc)]; ok && entry.ContentHash == doc.ContentHash {
				entry.Path = doc.Path
				entry.Reference = doc.Reference
				entry.Title = doc.Title
				entry.Status = doc.Status
				entry.Date = doc.Date
				entry.Labels = append([]string(nil), doc.Labels...)
				valid = append(valid, entry)
				continue
			}
		}
		toCheck = append(toCheck, doc)
	}
	missing := make([]MetadataDocument, 0)
	type loadedDoc struct {
		doc   MetadataDocument
		entry VectorEntry
	}
	loaded := make([]loadedDoc, 0, len(toCheck))
	sidecarReads := 0
	for _, doc := range toCheck {
		sidecarReads++
		vector, cacheErr := readCache(s.adrDir, doc.Path, s.embeddingModel, doc.ContentHash)
		if cacheErr != nil {
			return valid, nil, sidecarReads, cacheErr
		}
		if len(vector) > 0 && validVector(vector) {
			f32 := vectorToFloat32(vector)
			if validFloat32Vector(f32) {
				loaded = append(loaded, loadedDoc{doc: doc, entry: entryFromDocument(doc, f32)})
				continue
			}
		}
		missing = append(missing, doc)
	}
	if len(loaded) > 0 {
		// Validate dimension consistency across freshly loaded sidecars. An
		// outlier is stale and goes back through embedding.
		dimCounts := map[int]int{}
		for _, item := range loaded {
			dimCounts[len(item.entry.Vector)]++
		}
		majorityDim, majorityCount := 0, -1
		for dim, count := range dimCounts {
			if count > majorityCount || (count == majorityCount && dim < majorityDim) {
				majorityDim, majorityCount = dim, count
			}
		}
		multipleDims := len(dimCounts) > 1
		for _, item := range loaded {
			if multipleDims && len(item.entry.Vector) != majorityDim {
				missing = append(missing, item.doc)
				continue
			}
			valid = append(valid, item.entry)
		}
	}
	sortVectorEntries(valid)
	index.entries = valid
	index.rebuildByID()
	index.loaded = true
	return valid, missing, sidecarReads, nil
}
