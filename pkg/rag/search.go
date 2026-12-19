// Package rag implements local whole-document embedding retrieval over an ADR
// directory, with disposable per-document cache sidecars. Results are ordered
// by cosine similarity; the former LLM result-ordering/answer stage was
// retired when the chat feature replaced the semantic-search Q&A.
package rag

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
	"github.com/romankreisel/decision-forge/pkg/parallel"
)

const (
	cacheSchemaVersion = 1
	minResults         = 10
	relevanceThreshold = 0.40
	embeddingsDir      = ".embeddings"
	// cacheIgnorePattern is the .gitignore rule for the embeddings directory.
	cacheIgnorePattern = ".embeddings/"
)

var modelSlugInvalid = regexp.MustCompile(`[^a-z0-9]+`)

// SearchResult contains the semantic hits and status facets computed from the
// full corpus.
type SearchResult struct {
	Hits          []Hit
	EligibleCount int
	StatusCounts  map[string]int
}

// Hit is one candidate ADR in cosine-similarity order. Score is the raw
// cosine similarity of the whole-document embedding.
type Hit struct {
	ID     string
	Title  string
	Status string
	Date   string
	Score  float64
	// Body is the full ADR body used to ground the semantic-search answer.
	Body string
}

// Embedder performs OpenRouter embeddings requests.
type Embedder interface {
	Embeddings(ctx context.Context, model string, inputs []string) ([][]float64, error)
}

// Service searches a single ADR directory. The embedder is injected so tests
// never contact OpenRouter or read the user's keychain.
type Service struct {
	adrDir         string
	embeddingModel string
	embedder       Embedder
	workers        int
	limiter        parallel.Limiter
}

// NewService constructs a RAG search service for one ADR directory. An empty
// model disables search; callers resolve the selected provider's effective
// embedding model first.
func NewService(adrDir, embeddingModel string, embedder Embedder) *Service {
	return &Service{adrDir: adrDir, embeddingModel: embeddingModel, embedder: embedder}
}

// SetWorkers sets the refresh worker count. Values below one mean one.
func (s *Service) SetWorkers(workers int) {
	if workers < 1 {
		workers = 1
	}
	s.workers = workers
}

// SetLimiter bounds concurrent provider calls shared with other refreshes.
func (s *Service) SetLimiter(limiter parallel.Limiter) {
	s.limiter = limiter
}

type document struct {
	path     string
	markdown []byte
	adr      *adr.ADR
	hash     string
	vector   []float64
}

type embeddingCache struct {
	SchemaVersion int       `json:"schemaVersion"`
	Model         string    `json:"model"`
	SHA256        string    `json:"sha256"`
	GeneratedAt   time.Time `json:"generatedAt"`
	Vector        []float64 `json:"vector"`
}

type scoredDocument struct {
	doc   *document
	score float64
}

// Search embeds the query on every call, caches only complete ADR vectors,
// applies status filters, and orders results by cosine similarity.
func (s *Service) Search(ctx context.Context, query string, statuses []string) (*SearchResult, error) {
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
	documents, err := readDocuments(s.adrDir)
	if err != nil {
		return nil, err
	}
	statusFilter := make(map[string]bool, len(statuses))
	for _, status := range statuses {
		statusFilter[status] = true
	}
	// An omitted status filter means "all statuses": the chat tool sends no
	// filter unless the model narrows the search explicitly.
	allStatuses := len(statusFilter) == 0
	statusCounts := make(map[string]int)
	eligibleCount := 0
	for _, doc := range documents {
		statusCounts[doc.adr.Frontmatter.Status]++
		if allStatuses || statusFilter[doc.adr.Frontmatter.Status] {
			eligibleCount++
		}
	}
	if eligibleCount == 0 {
		return &SearchResult{Hits: []Hit{}, EligibleCount: 0, StatusCounts: statusCounts}, nil
	}

	inputs := make([]string, 1, len(documents)+1)
	inputs[0] = query
	missing := make([]*document, 0, len(documents))
	for _, doc := range documents {
		vector, cacheErr := readCache(s.adrDir, doc.path, s.embeddingModel, doc.hash)
		if cacheErr != nil {
			return nil, cacheErr
		}
		if vector != nil {
			doc.vector = vector
			continue
		}
		inputs = append(inputs, string(doc.markdown))
		missing = append(missing, doc)
	}
	vectors, err := s.embedder.Embeddings(ctx, s.embeddingModel, inputs)
	if err != nil {
		return nil, fmt.Errorf("embed query and changed ADRs: %w", err)
	}
	if len(vectors) != len(inputs) {
		return nil, errors.New("embedding provider returned an incomplete vector batch")
	}
	queryVector := vectors[0]
	for index, doc := range missing {
		doc.vector = vectors[index+1]
		if !cacheWritable {
			continue
		}
		if err := writeCache(s.adrDir, doc.path, s.embeddingModel, doc.hash, doc.vector); err != nil {
			// A cache write failure must not fail the search: the vector is
			// already in memory for this request.
			cacheWritable = false
		}
	}

	scored := make([]scoredDocument, 0, len(documents))
	for _, doc := range documents {
		similarity, err := cosineSimilarity(queryVector, doc.vector)
		if err != nil {
			return nil, fmt.Errorf("compare ADR %s: %w", filepath.Base(doc.path), err)
		}
		if allStatuses || statusFilter[doc.adr.Frontmatter.Status] {
			scored = append(scored, scoredDocument{doc: doc, score: similarity})
		}
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].score == scored[j].score {
			return scored[i].doc.adr.Frontmatter.ID < scored[j].doc.adr.Frontmatter.ID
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
	scored = scored[:limit]
	result := &SearchResult{
		Hits: make([]Hit, 0, len(scored)), EligibleCount: eligibleCount, StatusCounts: statusCounts,
	}
	for _, item := range scored {
		fm := item.doc.adr.Frontmatter
		result.Hits = append(result.Hits, Hit{
			ID: fm.ID, Title: item.doc.adr.Title, Status: fm.Status, Date: fm.Date,
			Score: item.score, Body: item.doc.adr.Body,
		})
	}
	return result, nil
}

// ProgressFunc reports refresh progress. done and total are ADR counts, so a
// caller can show coverage rather than only the number of missing sidecars.
type ProgressFunc func(done, total int)

// SidecarStatus is the cache-coverage inventory for one embedding model.
type SidecarStatus struct {
	Configured bool
	UpToDate   int
	Total      int
}

// embeddingRefreshBatchSize bounds one embeddings request during a refresh so
// large corpora still produce progress between requests.
const embeddingRefreshBatchSize = 16

// SidecarStatus counts embedding sidecars that match the current content and
// model. It reads files only and never calls the provider.
func (s *Service) SidecarStatus() (SidecarStatus, error) {
	status := SidecarStatus{Configured: strings.TrimSpace(s.embeddingModel) != ""}
	if err := validateCacheRoot(s.adrDir); err != nil {
		return status, err
	}
	documents, err := readDocuments(s.adrDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return status, nil
		}
		return status, err
	}
	status.Total = len(documents)
	if !status.Configured {
		return status, nil
	}
	for _, doc := range documents {
		vector, cacheErr := readCache(s.adrDir, doc.path, s.embeddingModel, doc.hash)
		if cacheErr != nil {
			return status, cacheErr
		}
		if vector != nil {
			status.UpToDate++
		}
	}
	return status, nil
}

// Enrich writes embedding sidecars only for documents whose cache is missing
// or stale. It returns the number of sidecars written. Unlike Recalculate it
// leaves current vectors untouched, so a CLI refresh does not spend tokens on
// unchanged ADRs.
func (s *Service) Enrich(ctx context.Context) (int, error) {
	return s.EnrichWithProgress(ctx, nil)
}

// EnrichWithProgress is Enrich plus a progress callback.
func (s *Service) EnrichWithProgress(ctx context.Context, progress ProgressFunc) (int, error) {
	if strings.TrimSpace(s.embeddingModel) == "" {
		return 0, errors.New("no embedding model is configured")
	}
	if s.embedder == nil {
		return 0, errors.New("embedding provider client is unavailable")
	}
	if err := validateCacheRoot(s.adrDir); err != nil {
		return 0, err
	}
	if err := EnsureCacheGitignore(s.adrDir); err != nil {
		return 0, fmt.Errorf("prepare embedding sidecars: %w", err)
	}
	documents, err := readDocuments(s.adrDir)
	if err != nil {
		return 0, err
	}
	missing := make([]*document, 0, len(documents))
	for _, doc := range documents {
		vector, cacheErr := readCache(s.adrDir, doc.path, s.embeddingModel, doc.hash)
		if cacheErr != nil {
			return 0, cacheErr
		}
		if vector == nil {
			missing = append(missing, doc)
		}
	}
	upToDate := len(documents) - len(missing)
	return s.embedDocuments(ctx, chunkDocuments(missing, embeddingRefreshBatchSize), len(documents), upToDate, progress, "embed changed ADRs")
}

// Recalculate regenerates every embedding sidecar from the current ADR
// Markdown, ignoring existing cached vectors. It returns the number of
// sidecars written. Search stays lazy; callers use this for an explicit,
// user-requested rebuild.
func (s *Service) Recalculate(ctx context.Context) (int, error) {
	return s.RecalculateWithProgress(ctx, nil)
}

// RecalculateWithProgress is Recalculate plus a progress callback.
func (s *Service) RecalculateWithProgress(ctx context.Context, progress ProgressFunc) (int, error) {
	if strings.TrimSpace(s.embeddingModel) == "" {
		return 0, errors.New("no embedding model is configured")
	}
	if s.embedder == nil {
		return 0, errors.New("embedding provider client is unavailable")
	}
	if err := validateCacheRoot(s.adrDir); err != nil {
		return 0, err
	}
	if err := EnsureCacheGitignore(s.adrDir); err != nil {
		return 0, fmt.Errorf("prepare embedding sidecars: %w", err)
	}
	documents, err := readDocuments(s.adrDir)
	if err != nil {
		return 0, err
	}
	return s.embedDocuments(ctx, chunkDocuments(documents, embeddingRefreshBatchSize), len(documents), 0, progress, "embed ADRs")
}

func chunkDocuments(documents []*document, size int) [][]*document {
	if len(documents) == 0 {
		return nil
	}
	if size < 1 {
		size = 1
	}
	batches := make([][]*document, 0, (len(documents)+size-1)/size)
	for start := 0; start < len(documents); start += size {
		end := min(start+size, len(documents))
		batches = append(batches, documents[start:end])
	}
	return batches
}

func (s *Service) embedDocuments(ctx context.Context, batches [][]*document, total, doneBase int, progress ProgressFunc, errorPrefix string) (int, error) {
	if progress != nil {
		progress(doneBase, total)
	}
	if len(batches) == 0 {
		return 0, nil
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	workers := s.workers
	if workers < 1 {
		workers = 1
	}
	if workers > len(batches) {
		workers = len(batches)
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	written := 0
	var firstErr error
	fail := func(err error) {
		mu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		mu.Unlock()
		cancel()
	}

	jobs := make(chan []*document)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for batch := range jobs {
				if runCtx.Err() != nil {
					return
				}
				if err := s.limiter.Acquire(runCtx); err != nil {
					if !errors.Is(err, context.Canceled) {
						fail(err)
					}
					return
				}
				inputs := make([]string, len(batch))
				for i, doc := range batch {
					inputs[i] = string(doc.markdown)
				}
				vectors, err := s.embedder.Embeddings(runCtx, s.embeddingModel, inputs)
				s.limiter.Release()
				if err != nil {
					fail(fmt.Errorf("%s: %w", errorPrefix, err))
					return
				}
				if len(vectors) != len(batch) {
					fail(errors.New("embedding provider returned an incomplete vector batch"))
					return
				}
				for i, doc := range batch {
					if !validVector(vectors[i]) {
						fail(fmt.Errorf("embedding provider returned an invalid vector for %s", filepath.Base(doc.path)))
						return
					}
					if err := writeCache(s.adrDir, doc.path, s.embeddingModel, doc.hash, vectors[i]); err != nil {
						fail(fmt.Errorf("write embedding sidecar: %w", err))
						return
					}
				}
				mu.Lock()
				written += len(batch)
				if progress != nil {
					progress(doneBase+written, total)
				}
				mu.Unlock()
			}
		}()
	}

send:
	for _, batch := range batches {
		select {
		case jobs <- batch:
		case <-runCtx.Done():
			break send
		}
	}
	close(jobs)
	wg.Wait()
	if firstErr != nil {
		return written, firstErr
	}
	if ctx.Err() != nil {
		return written, ctx.Err()
	}
	return written, nil
}

// RecalculateOne regenerates the embedding sidecar for one ADR file, ignoring
// any cached vector. A maintenance job uses it to report progress per ADR.
func (s *Service) RecalculateOne(ctx context.Context, adrPath string) error {
	if strings.TrimSpace(s.embeddingModel) == "" {
		return errors.New("no embedding model is configured")
	}
	if s.embedder == nil {
		return errors.New("embedding provider client is unavailable")
	}
	if err := validateCacheRoot(s.adrDir); err != nil {
		return err
	}
	if err := EnsureCacheGitignore(s.adrDir); err != nil {
		return fmt.Errorf("prepare embedding sidecars: %w", err)
	}
	markdown, err := os.ReadFile(adrPath)
	if err != nil {
		return fmt.Errorf("read ADR file %s: %w", filepath.Base(adrPath), err)
	}
	if _, err := adr.ParseBytes(markdown); err != nil {
		return fmt.Errorf("parse ADR file %s: %w", filepath.Base(adrPath), err)
	}
	digest := sha256.Sum256(markdown)
	vectors, err := s.embedder.Embeddings(ctx, s.embeddingModel, []string{string(markdown)})
	if err != nil {
		return fmt.Errorf("embed ADR %s: %w", filepath.Base(adrPath), err)
	}
	if len(vectors) != 1 {
		return errors.New("embedding provider returned an incomplete vector batch")
	}
	if err := writeCache(s.adrDir, adrPath, s.embeddingModel, hex.EncodeToString(digest[:]), vectors[0]); err != nil {
		return fmt.Errorf("write embedding sidecar: %w", err)
	}
	return nil
}

func readDocuments(dir string) ([]*document, error) {
	if err := fsutil.ValidateDirNotLinked(dir); err != nil {
		return nil, fmt.Errorf("ADR directory: %w", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read ADR directory: %w", err)
	}
	documents := make([]*document, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".md") || strings.EqualFold(entry.Name(), "README.md") {
			continue
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("ADR file %s is a symlink; refusing to embed content outside the ADR directory", entry.Name())
		}
		path := filepath.Join(dir, entry.Name())
		markdown, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read ADR file %s: %w", entry.Name(), err)
		}
		parsed, err := adr.ParseBytes(markdown)
		if err != nil {
			return nil, fmt.Errorf("parse ADR file %s: %w", entry.Name(), err)
		}
		digest := sha256.Sum256(markdown)
		documents = append(documents, &document{
			path: path, markdown: markdown, adr: parsed, hash: hex.EncodeToString(digest[:]),
		})
	}
	return documents, nil
}

// validateCacheRoot rejects a linked ADR directory or a linked/junctioned
// `.embeddings` cache root before any cache read or write. A missing cache
// directory is allowed and will be created on demand.
func validateCacheRoot(adrDir string) error {
	if err := fsutil.ValidateDirNotLinked(adrDir); err != nil {
		return fmt.Errorf("ADR directory: %w", err)
	}
	if _, _, err := fsutil.ResolveDirWithinRoot(adrDir, filepath.Join(adrDir, embeddingsDir)); err != nil {
		return fmt.Errorf("embeddings cache directory: %w", err)
	}
	return nil
}

// EnsureCacheGitignore adds the embedding-cache ignore rule to the configured
// ADR directory's .gitignore without replacing existing user rules.
func EnsureCacheGitignore(adrDir string) error {
	if strings.TrimSpace(adrDir) == "" {
		return errors.New("ADR directory is empty")
	}
	if err := fsutil.ValidateDirNotLinked(adrDir); err != nil {
		return fmt.Errorf("ADR directory: %w", err)
	}
	info, err := os.Stat(adrDir)
	if err != nil {
		return fmt.Errorf("stat ADR directory: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("ADR path %q is not a directory", adrDir)
	}
	path := filepath.Join(adrDir, ".gitignore")
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read corpus .gitignore: %w", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == cacheIgnorePattern || trimmed == "/.embeddings" || trimmed == "/.embeddings/" {
			return nil
		}
	}
	content := string(data)
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	if content != "" {
		content += "\n"
	}
	content += "# DecisionForge semantic-search embedding sidecars\n" + cacheIgnorePattern + "\n"
	if err := fsutil.WriteFileAtomic(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write corpus .gitignore: %w", err)
	}
	return nil
}

func cachePath(adrPath, model string) string {
	digest := sha256.Sum256([]byte(model))
	modelHash := hex.EncodeToString(digest[:4])
	slug := strings.Trim(modelSlugInvalid.ReplaceAllString(strings.ToLower(model), "-"), "-")
	if slug == "" {
		slug = "model"
	}
	name := filepath.Base(adrPath) + ".embedding." + slug + "-" + modelHash + ".json"
	return filepath.Join(filepath.Dir(adrPath), embeddingsDir, name)
}

func readCache(adrDir, adrPath, model, contentHash string) ([]float64, error) {
	if err := fsutil.ValidateDirNotLinked(adrDir); err != nil {
		return nil, nil
	}
	path := cachePath(adrPath, model)
	resolved, err := fsutil.ResolveFileWithinRoot(adrDir, path)
	if err != nil {
		// A sidecar is a disposable cache. A missing, unreadable, or unsafe
		// entry (including a transient Windows sharing violation or a
		// symlinked cache directory) is treated as missing and regenerated,
		// never read from outside the ADR directory.
		return nil, nil
	}
	data, err := os.ReadFile(resolved)
	if err != nil {
		return nil, nil
	}
	var cached embeddingCache
	if err := json.Unmarshal(data, &cached); err != nil {
		return nil, nil
	}
	if cached.SchemaVersion != cacheSchemaVersion || cached.Model != model || cached.SHA256 != contentHash || !validVector(cached.Vector) {
		return nil, nil
	}
	return cached.Vector, nil
}

func writeCache(adrDir, adrPath, model, contentHash string, vector []float64) error {
	if err := fsutil.ValidateDirNotLinked(adrDir); err != nil {
		return fmt.Errorf("ADR directory: %w", err)
	}
	if !validVector(vector) {
		return errors.New("embedding vector is empty or invalid")
	}
	cached := embeddingCache{
		SchemaVersion: cacheSchemaVersion, Model: model, SHA256: contentHash,
		GeneratedAt: time.Now().UTC(), Vector: vector,
	}
	data, err := json.MarshalIndent(cached, "", "  ")
	if err != nil {
		return fmt.Errorf("encode cache: %w", err)
	}
	data = append(data, '\n')
	path := cachePath(adrPath, model)
	cacheDir := filepath.Dir(path)
	if _, exists, err := fsutil.ResolveDirWithinRoot(adrDir, cacheDir); err != nil {
		return fmt.Errorf("embeddings cache directory: %w", err)
	} else if !exists {
		if err := os.MkdirAll(cacheDir, 0o755); err != nil {
			return fmt.Errorf("create embeddings cache directory: %w", err)
		}
		if _, exists, err := fsutil.ResolveDirWithinRoot(adrDir, cacheDir); err != nil {
			return fmt.Errorf("embeddings cache directory: %w", err)
		} else if !exists {
			return fmt.Errorf("embeddings cache directory was not created")
		}
	}
	target, err := fsutil.CheckPathWithinRoot(adrDir, path)
	if err != nil {
		return fmt.Errorf("embeddings cache path: %w", err)
	}
	fsutil.HidePath(filepath.Dir(target))
	return fsutil.WriteFileAtomic(target, data, 0o644)
}

func validVector(vector []float64) bool {
	if len(vector) == 0 {
		return false
	}
	for _, value := range vector {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return false
		}
	}
	return true
}

func cosineSimilarity(left, right []float64) (float64, error) {
	if len(left) == 0 || len(left) != len(right) || !validVector(left) || !validVector(right) {
		return 0, errors.New("embedding vectors are empty, invalid, or have different dimensions")
	}
	var dot, leftNorm, rightNorm float64
	for index, leftValue := range left {
		rightValue := right[index]
		dot += leftValue * rightValue
		leftNorm += leftValue * leftValue
		rightNorm += rightValue * rightValue
	}
	if leftNorm == 0 || rightNorm == 0 {
		return 0, errors.New("embedding vector has zero magnitude")
	}
	return dot / (math.Sqrt(leftNorm) * math.Sqrt(rightNorm)), nil
}
