// Package adrsummary generates and caches short LLM summaries for ADRs.
// Summaries are disposable, model-specific sidecars stored in a hidden
// .summaries directory of the ADR corpus, mirroring the embedding cache.
package adrsummary

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/ai/prompts"
	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	"github.com/romankreisel/decision-forge/pkg/ai/sessionid"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
	"github.com/romankreisel/decision-forge/pkg/parallel"
)

const (
	// DirName is the hidden sidecar directory inside the ADR directory.
	DirName = ".summaries"
	// IgnorePattern is the .gitignore rule for DirName.
	IgnorePattern = ".summaries/"

	schemaVersion     = 1
	taskMarker        = "decision-forge:adr-summary"
	maxBatchDocuments = 12
	maxBatchChars     = 24_000
	maxSummaryRetries = 2
	maxDocumentRunes  = 6_000
	maxSummaryRunes   = 280
)

var modelSlugInvalid = regexp.MustCompile(`[^a-z0-9]+`)

// The cache identity includes the full prompt text hash: changing the
// server-owned prompt must invalidate every cached sidecar, not only a model
// change.
var (
	summarySystemPrompt = prompts.ADRSummary + "\n\nTask marker: " + taskMarker
	previewSystemPrompt = prompts.ADRPreview + "\n\nTask marker: decision-forge:adr-preview"
	summaryPromptHash   = promptFingerprint(summarySystemPrompt)
	previewPromptHash   = promptFingerprint(previewSystemPrompt)
)

// Test seams for operations that cannot be made to fail deterministically
// through the public API. Production always uses the json/fsutil defaults.
var (
	jsonMarshal         = json.Marshal
	jsonMarshalIndent   = json.MarshalIndent
	readFileWithinRoot  = fsutil.ReadCorpusFileWithinRoot
	writeFileWithinRoot = fsutil.WriteFileAtomicWithinRoot
	mkdirAllWithinRoot  = fsutil.MkdirAllWithinRoot
	checkPathWithinRoot = fsutil.CheckPathWithinRoot
	// batchCanceled reports whether a refresh was canceled between batches.
	batchCanceled = func(ctx context.Context) bool { return ctx.Err() != nil }
	// generateSummaryBatch is the per-batch generation entry point.
	generateSummaryBatch = func(s *Service, ctx context.Context, batch []*document) (map[string]Summary, []*document, error) {
		return s.generateWithRetries(ctx, batch)
	}
)

func promptFingerprint(prompt string) string {
	sum := sha256.Sum256([]byte(prompt))
	return hex.EncodeToString(sum[:])
}

// Summary is the cached LLM enrichment of one ADR.
type Summary struct {
	Summary string `json:"summary"`
}

// Completer is the non-streaming chat seam used to generate summaries.
type Completer interface {
	CompleteChat(ctx context.Context, model string, messages []provider.Message, jsonResponseFormat bool) (string, provider.Usage, error)
}

// Service generates and caches summaries for one ADR directory. The completer
// is injected so tests never contact a provider.
type Service struct {
	adrDir    string
	model     string
	completer Completer
	workers   int
	limiter   parallel.Limiter
	// sharedSession keeps concurrent batches on one provider session instead
	// of racing SetSessionID per batch.
	sharedSession bool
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

// ProgressFunc reports refresh progress. done and total are ADR counts, so a
// caller can show coverage rather than only the number of missing sidecars.
type ProgressFunc func(done, total int)

type incompleteSummaryBatchError struct {
	Requested int
	Received  int
	Retries   int
}

func (e *incompleteSummaryBatchError) Error() string {
	return fmt.Sprintf("summary provider returned %d of %d requested ADR summaries after %d retries", e.Received, e.Requested, e.Retries)
}

// SidecarStatus is the cache-coverage inventory for one summary model.
type SidecarStatus struct {
	Configured bool
	UpToDate   int
	Total      int
}

// SidecarStatus counts summary sidecars that match the current content and
// model. It reads files only and never calls the provider.
func (s *Service) SidecarStatus() (SidecarStatus, error) {
	status := SidecarStatus{Configured: strings.TrimSpace(s.model) != ""}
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
		if _, ok := readSidecar(s.adrDir, doc.path, s.model, doc.hash); ok {
			status.UpToDate++
		}
	}
	return status, nil
}

// NewService constructs a summary service. An empty model disables generation;
// callers resolve the selected provider's effective summary model first.
func NewService(adrDir, model string, completer Completer) *Service {
	return &Service{adrDir: adrDir, model: model, completer: completer}
}

type document struct {
	path string
	adr  *adr.ADR
	hash string
}

type sidecar struct {
	SchemaVersion int       `json:"schemaVersion"`
	Model         string    `json:"model"`
	PromptHash    string    `json:"promptHash"`
	SHA256        string    `json:"sha256"`
	GeneratedAt   time.Time `json:"generatedAt"`
	Summary       string    `json:"summary"`
}

type previewSidecar struct {
	SchemaVersion int       `json:"schemaVersion"`
	Model         string    `json:"model"`
	PromptHash    string    `json:"promptHash"`
	SHA256        string    `json:"sha256"`
	GeneratedAt   time.Time `json:"generatedAt"`
	Preview       string    `json:"preview"`
}

type summaryInput struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
	Date   string `json:"date"`
	Body   string `json:"body"`
}

type generatedSummary struct {
	ID      string `json:"id"`
	Summary string `json:"summary"`
}

// Enrich returns summaries keyed by ADR UUID. Cached sidecars are reused;
// missing or stale ones are generated in bounded batches. A provider failure is
// reported together with whatever cached or generated entries are available,
// so callers can still render a plain listing.
func (s *Service) Enrich(ctx context.Context) (map[string]Summary, error) {
	summaries, _, err := s.enrich(ctx, false, nil)
	return summaries, err
}

// EnrichWithProgress is Enrich plus the number of sidecars actually written
// and a progress callback.
func (s *Service) EnrichWithProgress(ctx context.Context, progress ProgressFunc) (map[string]Summary, int, error) {
	return s.enrich(ctx, false, progress)
}

// Recalculate regenerates every summary sidecar from the current ADR
// Markdown, ignoring the cache, and returns the number of sidecars written.
func (s *Service) Recalculate(ctx context.Context) (int, error) {
	_, written, err := s.enrich(ctx, true, nil)
	return written, err
}

// RecalculateWithProgress is Recalculate plus a progress callback.
func (s *Service) RecalculateWithProgress(ctx context.Context, progress ProgressFunc) (int, error) {
	_, written, err := s.enrich(ctx, true, progress)
	return written, err
}

// EnsureFor returns summaries for the given ADR IDs only. Cached sidecars are
// reused; missing or stale ones are generated concurrently with the service's
// workers and limiter. ADRs outside ids are neither sent to the provider nor
// written; partial results are returned together with the error when some
// accepted ADRs could not be summarized.
func (s *Service) EnsureFor(ctx context.Context, ids []string) (map[string]Summary, error) {
	only := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" {
			only[id] = true
		}
	}
	summaries, _, err := s.enrichScope(ctx, false, nil, only)
	return summaries, err
}

// RecalculateOne regenerates the summary sidecar for one ADR file, ignoring the
// cache. A maintenance job uses it to report progress per ADR.
func (s *Service) RecalculateOne(ctx context.Context, adrPath string) (Summary, error) {
	if strings.TrimSpace(s.model) == "" {
		return Summary{}, errors.New("no ADR summary model is configured")
	}
	if s.completer == nil {
		return Summary{}, errors.New("summary provider client is unavailable")
	}
	if err := validateCacheRoot(s.adrDir); err != nil {
		return Summary{}, err
	}
	if err := EnsureGitignore(s.adrDir); err != nil {
		return Summary{}, fmt.Errorf("prepare summary sidecars: %w", err)
	}
	markdown, err := readFileWithinRoot(s.adrDir, adrPath)
	if err != nil {
		return Summary{}, fmt.Errorf("read ADR file %s: %w", filepath.Base(adrPath), err)
	}
	parsed, err := adr.ParseBytes(markdown)
	if err != nil {
		return Summary{}, fmt.Errorf("parse ADR file %s: %w", filepath.Base(adrPath), err)
	}
	if parsed.Frontmatter.ID == "" {
		return Summary{}, fmt.Errorf("parse ADR file %s: missing id", filepath.Base(adrPath))
	}
	digest := sha256.Sum256(markdown)
	doc := &document{path: adrPath, adr: parsed, hash: hex.EncodeToString(digest[:])}
	generated, pending, err := generateSummaryBatch(s, ctx, []*document{doc})
	if err != nil {
		return Summary{}, err
	}
	summary, ok := generated[parsed.Frontmatter.ID]
	if !ok || len(pending) > 0 {
		return Summary{}, errors.New("summary provider returned no usable ADR summary")
	}
	if err := writeSidecar(s.adrDir, adrPath, s.model, doc.hash, summary); err != nil {
		return Summary{}, fmt.Errorf("write summary sidecar: %w", err)
	}
	return summary, nil
}

func (s *Service) enrich(ctx context.Context, force bool, progress ProgressFunc) (map[string]Summary, int, error) {
	return s.enrichScope(ctx, force, progress, nil)
}

// enrichScope is enrich limited to only[ID] when only is non-nil.
func (s *Service) enrichScope(ctx context.Context, force bool, progress ProgressFunc, only map[string]bool) (map[string]Summary, int, error) {
	if strings.TrimSpace(s.model) == "" {
		return nil, 0, errors.New("no ADR summary model is configured")
	}
	if s.completer == nil {
		return nil, 0, errors.New("summary provider client is unavailable")
	}
	if err := validateCacheRoot(s.adrDir); err != nil {
		return nil, 0, err
	}
	documents, err := readDocuments(s.adrDir)
	if err != nil {
		return nil, 0, err
	}
	if only != nil {
		scoped := documents[:0]
		for _, doc := range documents {
			if only[doc.adr.Frontmatter.ID] {
				scoped = append(scoped, doc)
			}
		}
		documents = scoped
	}
	summaries := make(map[string]Summary, len(documents))
	missing := make([]*document, 0, len(documents))
	for _, doc := range documents {
		if !force {
			cached, ok := readSidecar(s.adrDir, doc.path, s.model, doc.hash)
			if ok {
				summaries[doc.adr.Frontmatter.ID] = cached
				continue
			}
		}
		missing = append(missing, doc)
	}
	upToDate := len(documents) - len(missing)
	if progress != nil {
		progress(upToDate, len(documents))
	}
	if len(missing) == 0 {
		return summaries, 0, nil
	}

	// The sidecar cache is disposable. If the corpus is read-only, generation
	// still works for this listing without creating unignored files. A
	// recalculation is different: writing the new sidecars is the point.
	ignoreErr := EnsureGitignore(s.adrDir)
	if force && ignoreErr != nil {
		return nil, 0, fmt.Errorf("prepare summary sidecars: %w", ignoreErr)
	}
	cacheWritable := ignoreErr == nil

	batches := batchDocuments(missing)
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	workers := s.workers
	if workers < 1 {
		workers = 1
	}
	if workers > len(batches) {
		workers = len(batches)
	}
	if workers > 1 {
		ids := make([]string, 0, len(missing))
		for _, doc := range missing {
			ids = append(ids, doc.adr.Frontmatter.ID)
		}
		s.sharedSession = true
		setCompleterSession(s.completer, sessionid.ADRs(ids))
		defer func() { s.sharedSession = false }()
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	var firstErr error
	written := 0
	processed := 0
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
				if batchCanceled(runCtx) {
					return
				}
				if err := s.limiter.Acquire(runCtx); err != nil {
					if !errors.Is(err, context.Canceled) {
						fail(err)
					}
					return
				}
				generated, pending, generateErr := generateSummaryBatch(s, runCtx, batch)
				s.limiter.Release()

				mu.Lock()
				processed += len(batch)
				if progress != nil {
					progress(upToDate+processed, len(documents))
				}
				if generateErr != nil && firstErr == nil {
					firstErr = generateErr
				}
				byID := make(map[string]*document, len(batch))
				for _, doc := range batch {
					byID[doc.adr.Frontmatter.ID] = doc
				}
				for id, summary := range generated {
					doc, ok := byID[id]
					if !ok {
						continue
					}
					summaries[id] = summary
					if !cacheWritable {
						continue
					}
					if writeErr := writeSidecar(s.adrDir, doc.path, s.model, doc.hash, summary); writeErr != nil {
						cacheWritable = false
						if firstErr == nil && (force || errors.Is(writeErr, fsutil.ErrUnsafePath)) {
							firstErr = fmt.Errorf("write summary sidecar: %w", writeErr)
						}
					} else {
						written++
					}
				}
				if len(pending) > 0 && firstErr == nil {
					firstErr = &incompleteSummaryBatchError{
						Requested: len(batch),
						Received:  len(generated),
						Retries:   maxSummaryRetries,
					}
				}
				mu.Unlock()
				if generateErr != nil {
					var partial *incompleteSummaryBatchError
					if !errors.As(generateErr, &partial) {
						cancel()
						return
					}
				}
				if firstErr != nil {
					var partial *incompleteSummaryBatchError
					if !errors.As(firstErr, &partial) {
						cancel()
						return
					}
				}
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
		return summaries, written, firstErr
	}
	if ctx.Err() != nil {
		return summaries, written, ctx.Err()
	}
	return summaries, written, nil
}

// Preview returns a two- or three-sentence preview for one ADR. The preview is
// cached in the same disposable sidecar directory as the list summaries and is
// regenerated when the ADR content or model changes.
func (s *Service) Preview(ctx context.Context, adrID string) (string, error) {
	if strings.TrimSpace(s.model) == "" {
		return "", errors.New("no ADR summary model is configured")
	}
	if s.completer == nil {
		return "", errors.New("summary provider client is unavailable")
	}
	if err := validateCacheRoot(s.adrDir); err != nil {
		return "", err
	}
	documents, err := readDocuments(s.adrDir)
	if err != nil {
		return "", err
	}
	var target *document
	for _, doc := range documents {
		if doc.adr.Frontmatter.ID == adrID {
			target = doc
			break
		}
	}
	if target == nil {
		return "", adr.ErrNotFound
	}
	if cached, ok := readPreviewSidecar(s.adrDir, target.path, s.model, target.hash); ok {
		return cached, nil
	}
	fm := target.adr.Frontmatter
	input := summaryInput{
		ID: fm.ID, Title: target.adr.Title, Status: fm.Status, Date: fm.Date,
		Body: truncateRunes(target.adr.Body, maxDocumentRunes),
	}
	encoded, err := jsonMarshal(input)
	if err != nil {
		return "", fmt.Errorf("encode ADR preview input: %w", err)
	}
	messages := []provider.Message{
		{Role: provider.RoleSystem, Content: previewSystemPrompt},
		{Role: provider.RoleUser, Content: string(encoded)},
	}
	setCompleterSession(s.completer, sessionid.ADR(adrID))
	text, _, err := s.completer.CompleteChat(ctx, s.model, messages, false)
	if err != nil {
		return "", fmt.Errorf("generate ADR preview: %w", err)
	}
	preview := normalizePreview(text)
	if preview == "" {
		return "", errors.New("summary provider returned an empty ADR preview")
	}
	if EnsureGitignore(s.adrDir) == nil {
		if writeErr := writePreviewSidecar(s.adrDir, target.path, s.model, target.hash, preview); writeErr != nil && errors.Is(writeErr, fsutil.ErrUnsafePath) {
			return "", fmt.Errorf("write ADR preview sidecar: %w", writeErr)
		}
	}
	return preview, nil
}

func (s *Service) generate(ctx context.Context, batch []*document) (map[string]Summary, error) {
	inputs := make([]summaryInput, 0, len(batch))
	ids := make([]string, 0, len(batch))
	for _, doc := range batch {
		fm := doc.adr.Frontmatter
		inputs = append(inputs, summaryInput{
			ID: fm.ID, Title: doc.adr.Title, Status: fm.Status, Date: fm.Date,
			Body: truncateRunes(doc.adr.Body, maxDocumentRunes),
		})
		ids = append(ids, fm.ID)
	}
	encoded, err := jsonMarshal(inputs)
	if err != nil {
		return nil, fmt.Errorf("encode ADR summary input: %w", err)
	}
	messages := []provider.Message{
		{Role: provider.RoleSystem, Content: summarySystemPrompt},
		{Role: provider.RoleUser, Content: string(encoded)},
	}
	if !s.sharedSession {
		setCompleterSession(s.completer, sessionid.ADRs(ids))
	}
	text, _, err := s.completer.CompleteChat(ctx, s.model, messages, true)
	if err != nil {
		return nil, fmt.Errorf("generate ADR summaries: %w", err)
	}
	return parseGenerated(text, batch)
}

// generateWithRetries asks for the whole batch first, then retries only the
// missing ADR IDs up to maxSummaryRetries times. A provider error is retried
// as well so a transient parse or network failure does not fail the batch
// immediately. If ADR IDs still remain after the batch retries, each missing
// ADR is retried individually up to maxSummaryRetries more times.
func (s *Service) generateWithRetries(ctx context.Context, batch []*document) (map[string]Summary, []*document, error) {
	generated := make(map[string]Summary, len(batch))
	pending := batch
	var lastErr error
	merge := func(more map[string]Summary) {
		for id, summary := range more {
			if _, exists := generated[id]; !exists {
				generated[id] = summary
			}
		}
	}

	for attempt := 0; attempt <= maxSummaryRetries && len(pending) > 0; attempt++ {
		more, err := s.generate(ctx, pending)
		if err != nil {
			lastErr = err
			if ctx.Err() != nil {
				break
			}
			continue
		}
		lastErr = nil
		merge(more)
		pending = missingSummaryDocuments(batch, generated)
	}

	// A batch prompt that persistently omits one or more ADRs gets a per-ADR
	// fallback. This gives each remaining ADR its own request and retry budget
	// instead of asking for the whole batch again.
	if len(pending) > 0 && ctx.Err() == nil && len(batch) > 1 {
		for _, doc := range append([]*document(nil), pending...) {
			for attempt := 0; attempt <= maxSummaryRetries; attempt++ {
				if ctx.Err() != nil {
					break
				}
				more, err := s.generate(ctx, []*document{doc})
				if err != nil {
					lastErr = err
					continue
				}
				lastErr = nil
				merge(more)
				if _, ok := generated[doc.adr.Frontmatter.ID]; ok {
					break
				}
			}
		}
		pending = missingSummaryDocuments(batch, generated)
	}

	if len(pending) == 0 {
		return generated, nil, nil
	}
	if ctx.Err() != nil {
		return generated, pending, ctx.Err()
	}
	if len(generated) == 0 && lastErr != nil {
		return generated, pending, lastErr
	}
	return generated, pending, &incompleteSummaryBatchError{
		Requested: len(batch),
		Received:  len(generated),
		Retries:   maxSummaryRetries,
	}
}

func missingSummaryDocuments(batch []*document, generated map[string]Summary) []*document {
	missing := make([]*document, 0, len(batch))
	for _, doc := range batch {
		if _, ok := generated[doc.adr.Frontmatter.ID]; !ok {
			missing = append(missing, doc)
		}
	}
	return missing
}

// setCompleterSession gives providers that route or cache by conversation a
// stable session scoped to the current document set.
func setCompleterSession(completer Completer, id string) {
	if id == "" || completer == nil {
		return
	}
	if setter, ok := completer.(provider.SessionSetter); ok {
		setter.SetSessionID(id)
	}
}

func parseGenerated(text string, batch []*document) (map[string]Summary, error) {
	requested := make(map[string]bool, len(batch))
	for _, doc := range batch {
		requested[doc.adr.Frontmatter.ID] = true
	}
	cleaned := extractJSON(text)
	if cleaned == "" {
		return nil, errors.New("summary provider returned no JSON object")
	}

	var response struct {
		Summaries []generatedSummary `json:"summaries"`
	}
	if decodeErr := json.Unmarshal([]byte(cleaned), &response); decodeErr != nil || len(response.Summaries) == 0 {
		var keyed map[string]generatedSummary
		if keyedErr := json.Unmarshal([]byte(cleaned), &keyed); keyedErr != nil {
			if decodeErr != nil {
				return nil, fmt.Errorf("decode ADR summaries: %w", decodeErr)
			}
			return nil, fmt.Errorf("decode ADR summaries: %w", keyedErr)
		}
		for id, item := range keyed {
			item.ID = id
			response.Summaries = append(response.Summaries, item)
		}
	}

	out := make(map[string]Summary, len(response.Summaries))
	for _, item := range response.Summaries {
		if !requested[item.ID] {
			continue
		}
		summary := normalizeSummary(item.Summary)
		if summary == "" {
			continue
		}
		if _, exists := out[item.ID]; exists {
			continue
		}
		out[item.ID] = Summary{Summary: summary}
	}
	if len(out) == 0 {
		return nil, errors.New("summary provider returned no usable ADR summaries")
	}
	return out, nil
}

func extractJSON(text string) string {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "```") {
		if newline := strings.IndexByte(text, '\n'); newline >= 0 {
			text = text[newline+1:]
		}
		text = strings.TrimSpace(text)
		text = strings.TrimSuffix(text, "```")
		text = strings.TrimSpace(text)
	}
	start := strings.IndexByte(text, '{')
	end := strings.LastIndexByte(text, '}')
	if start >= 0 && end > start {
		return text[start : end+1]
	}
	return ""
}

func normalizeSummary(summary string) string {
	summary = strings.Join(strings.Fields(summary), " ")
	summary = strings.ReplaceAll(summary, "|", "/")
	return truncateRunes(summary, maxSummaryRunes)
}

func normalizePreview(preview string) string {
	preview = strings.TrimSpace(preview)
	preview = strings.TrimPrefix(preview, "```")
	preview = strings.TrimSuffix(preview, "```")
	preview = strings.Join(strings.Fields(preview), " ")
	preview = strings.Trim(preview, "\"'")
	return truncateRunes(preview, 600)
}

func truncateRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}

func batchDocuments(documents []*document) [][]*document {
	var batches [][]*document
	current := make([]*document, 0, maxBatchDocuments)
	chars := 0
	for _, doc := range documents {
		size := len(doc.adr.Body)
		if size > maxBatchChars {
			size = maxBatchChars
		}
		if len(current) > 0 && (len(current) >= maxBatchDocuments || chars+size > maxBatchChars) {
			batches = append(batches, current)
			current = make([]*document, 0, maxBatchDocuments)
			chars = 0
		}
		current = append(current, doc)
		chars += size
	}
	if len(current) > 0 {
		batches = append(batches, current)
	}
	return batches
}

func readDocuments(dir string) ([]*document, error) {
	if err := fsutil.ValidateDirNotLinked(dir); err != nil {
		return nil, fmt.Errorf("ADR directory: %w", err)
	}
	entries, err := fsutil.ReadDirWithinRoot(dir, dir)
	if err != nil {
		return nil, fmt.Errorf("read ADR directory: %w", err)
	}
	documents := make([]*document, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".md") || strings.EqualFold(entry.Name(), "README.md") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		markdown, err := readFileWithinRoot(dir, path)
		if err != nil {
			if errors.Is(err, fsutil.ErrUnsafePath) {
				return nil, fmt.Errorf("ADR file %s is a symlink or junction; refusing to summarize content outside the ADR directory", entry.Name())
			}
			return nil, fmt.Errorf("read ADR file %s: %w", entry.Name(), err)
		}
		parsed, err := adr.ParseBytes(markdown)
		if err != nil || parsed.Frontmatter.ID == "" {
			// The repository skips unparsable files too; a broken ADR must not
			// take down the listing or its summaries.
			continue
		}
		digest := sha256.Sum256(markdown)
		documents = append(documents, &document{
			path: path, adr: parsed, hash: hex.EncodeToString(digest[:]),
		})
	}
	return documents, nil
}

// validateCacheRoot rejects a linked ADR directory or a linked/junctioned
// `.summaries` cache root before any cache read or write. A missing cache
// directory is allowed and will be created on demand.
func validateCacheRoot(adrDir string) error {
	if err := fsutil.ValidateDirNotLinked(adrDir); err != nil {
		return fmt.Errorf("ADR directory: %w", err)
	}
	if _, _, err := fsutil.ResolveDirWithinRoot(adrDir, filepath.Join(adrDir, DirName)); err != nil {
		return fmt.Errorf("summary sidecar directory: %w", err)
	}
	return nil
}

// EnsureGitignore adds the summary-sidecar ignore rule to the configured ADR
// directory's .gitignore without replacing existing rules.
func EnsureGitignore(adrDir string) error {
	if strings.TrimSpace(adrDir) == "" {
		return errors.New("ADR directory is empty")
	}
	if err := fsutil.ValidateDirNotLinked(adrDir); err != nil {
		return fmt.Errorf("ADR directory: %w", err)
	}
	_, exists, err := fsutil.ResolveDirWithinRoot(filepath.Dir(adrDir), adrDir)
	if err != nil {
		return fmt.Errorf("stat ADR directory: %w", err)
	}
	if !exists {
		return fmt.Errorf("ADR path %q is not a directory", adrDir)
	}
	path := filepath.Join(adrDir, ".gitignore")
	data, err := readFileWithinRoot(adrDir, path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read corpus .gitignore: %w", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == IgnorePattern || trimmed == "/.summaries" || trimmed == "/.summaries/" {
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
	content += "# DecisionForge LLM ADR summary sidecars\n" + IgnorePattern + "\n"
	if err := writeFileWithinRoot(adrDir, path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write corpus .gitignore: %w", err)
	}
	return nil
}

func sidecarPath(adrPath, model string) string {
	digest := sha256.Sum256([]byte(model))
	modelHash := hex.EncodeToString(digest[:4])
	slug := strings.Trim(modelSlugInvalid.ReplaceAllString(strings.ToLower(model), "-"), "-")
	if slug == "" {
		slug = "model"
	}
	name := filepath.Base(adrPath) + ".summary." + slug + "-" + modelHash + ".json"
	return filepath.Join(filepath.Dir(adrPath), DirName, name)
}

func previewSidecarPath(adrPath, model string) string {
	digest := sha256.Sum256([]byte(model))
	modelHash := hex.EncodeToString(digest[:4])
	slug := strings.Trim(modelSlugInvalid.ReplaceAllString(strings.ToLower(model), "-"), "-")
	if slug == "" {
		slug = "model"
	}
	name := filepath.Base(adrPath) + ".preview." + slug + "-" + modelHash + ".json"
	return filepath.Join(filepath.Dir(adrPath), DirName, name)
}

// ensureSidecarDir creates the sidecar directory if needed and re-validates
// that it is a real directory inside the ADR directory, never a symlink or
// Windows junction.
func ensureSidecarDir(adrDir, adrPath string) (string, error) {
	if err := fsutil.ValidateDirNotLinked(adrDir); err != nil {
		return "", fmt.Errorf("ADR directory: %w", err)
	}
	dir := filepath.Join(filepath.Dir(adrPath), DirName)
	resolved, exists, err := fsutil.ResolveDirWithinRoot(adrDir, dir)
	if err != nil {
		return "", fmt.Errorf("summary sidecar directory: %w", err)
	}
	if exists {
		return resolved, nil
	}
	if err := mkdirAllWithinRoot(adrDir, dir, 0o755); err != nil {
		return "", fmt.Errorf("create summary sidecar directory: %w", err)
	}
	resolved, exists, err = fsutil.ResolveDirWithinRoot(adrDir, dir)
	if err != nil {
		return "", fmt.Errorf("summary sidecar directory: %w", err)
	}
	if !exists {
		return "", fmt.Errorf("summary sidecar directory was not created")
	}
	return resolved, nil
}

func readPreviewSidecar(adrDir, adrPath, model, contentHash string) (string, bool) {
	if err := fsutil.ValidateDirNotLinked(adrDir); err != nil {
		return "", false
	}
	path := previewSidecarPath(adrPath, model)
	data, err := readFileWithinRoot(adrDir, path)
	if err != nil {
		return "", false
	}
	var cached previewSidecar
	if err := json.Unmarshal(data, &cached); err != nil {
		return "", false
	}
	if cached.SchemaVersion != schemaVersion || cached.Model != model ||
		cached.PromptHash != previewPromptHash || cached.SHA256 != contentHash {
		return "", false
	}
	preview := normalizePreview(cached.Preview)
	if preview == "" {
		return "", false
	}
	return preview, true
}

func writePreviewSidecar(adrDir, adrPath, model, contentHash, preview string) error {
	if err := fsutil.ValidateDirNotLinked(adrDir); err != nil {
		return fmt.Errorf("ADR directory: %w", err)
	}
	if strings.TrimSpace(preview) == "" {
		return errors.New("ADR preview is empty")
	}
	cached := previewSidecar{
		SchemaVersion: schemaVersion, Model: model, PromptHash: previewPromptHash,
		SHA256: contentHash, GeneratedAt: time.Now().UTC(), Preview: normalizePreview(preview),
	}
	data, err := jsonMarshalIndent(cached, "", "  ")
	if err != nil {
		return fmt.Errorf("encode ADR preview sidecar: %w", err)
	}
	data = append(data, '\n')
	if _, err := ensureSidecarDir(adrDir, adrPath); err != nil {
		return err
	}
	path := previewSidecarPath(adrPath, model)
	target, err := checkPathWithinRoot(adrDir, path)
	if err != nil {
		return fmt.Errorf("summary sidecar path: %w", err)
	}
	fsutil.HidePath(filepath.Dir(target))
	return writeFileWithinRoot(adrDir, path, data, 0o644)
}

func readSidecar(adrDir, adrPath, model, contentHash string) (Summary, bool) {
	if err := fsutil.ValidateDirNotLinked(adrDir); err != nil {
		return Summary{}, false
	}
	path := sidecarPath(adrPath, model)
	data, err := readFileWithinRoot(adrDir, path)
	if err != nil {
		return Summary{}, false
	}
	var cached sidecar
	if err := json.Unmarshal(data, &cached); err != nil {
		return Summary{}, false
	}
	if cached.SchemaVersion != schemaVersion || cached.Model != model ||
		cached.PromptHash != summaryPromptHash || cached.SHA256 != contentHash {
		return Summary{}, false
	}
	summary := normalizeSummary(cached.Summary)
	if summary == "" {
		return Summary{}, false
	}
	return Summary{Summary: summary}, true
}

func writeSidecar(adrDir, adrPath, model, contentHash string, summary Summary) error {
	if err := fsutil.ValidateDirNotLinked(adrDir); err != nil {
		return fmt.Errorf("ADR directory: %w", err)
	}
	if strings.TrimSpace(summary.Summary) == "" {
		return errors.New("ADR summary is empty")
	}
	cached := sidecar{
		SchemaVersion: schemaVersion, Model: model, PromptHash: summaryPromptHash,
		SHA256: contentHash, GeneratedAt: time.Now().UTC(), Summary: normalizeSummary(summary.Summary),
	}
	data, err := jsonMarshalIndent(cached, "", "  ")
	if err != nil {
		return fmt.Errorf("encode ADR summary sidecar: %w", err)
	}
	data = append(data, '\n')
	if _, err := ensureSidecarDir(adrDir, adrPath); err != nil {
		return err
	}
	path := sidecarPath(adrPath, model)
	target, err := checkPathWithinRoot(adrDir, path)
	if err != nil {
		return fmt.Errorf("summary sidecar path: %w", err)
	}
	fsutil.HidePath(filepath.Dir(target))
	return writeFileWithinRoot(adrDir, path, data, 0o644)
}
