package adrsummary

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

// ExportMode controls summary resolution for an export.
type ExportMode string

const (
	// ExportOff disables summaries.
	ExportOff ExportMode = "off"
	// ExportAuto uses cached summaries and generates missing ones when possible.
	ExportAuto ExportMode = "auto"
	// ExportRequire fails unless every requested ADR has a current summary.
	ExportRequire ExportMode = "require"
)

// ParseExportMode validates an export summary mode. Empty means auto.
func ParseExportMode(value string) (ExportMode, error) {
	switch ExportMode(value) {
	case ExportOff, ExportAuto, ExportRequire:
		return ExportMode(value), nil
	case "":
		return ExportAuto, nil
	default:
		return "", fmt.Errorf("invalid summaries mode %q (valid: off, auto, require)", value)
	}
}

// ExportResolution is the summary set and the reason it was or was not used.
type ExportResolution struct {
	Summaries map[string]Summary
	Used      bool
	Reason    string
}

// Cached returns current cached summaries for ids and the ids that need
// generation. It never calls a model and never writes.
func (s *Service) Cached(ids []string) (map[string]Summary, []string, error) {
	if err := validateCacheRoot(s.adrDir); err != nil {
		return nil, nil, err
	}
	documents, err := s.documentsFor(ids)
	if err != nil {
		return nil, nil, err
	}
	out := make(map[string]Summary, len(documents))
	missing := make([]string, 0)
	for _, doc := range documents {
		if cached, ok := readSidecar(s.adrDir, doc.path, s.model, doc.hash); ok {
			out[doc.adr.Frontmatter.ID] = cached
		} else {
			missing = append(missing, doc.adr.Frontmatter.ID)
		}
	}
	sort.Strings(missing)
	return out, missing, nil
}

// GenerateIDs generates missing or stale summaries for the requested ids.
// Cached entries are reused. When writeCache is false, sidecars and the corpus
// ignore rule are not touched.
func (s *Service) GenerateIDs(ctx context.Context, ids []string, writeCache bool) (map[string]Summary, error) {
	if s.completer == nil {
		return nil, errors.New("summary provider client is unavailable")
	}
	if err := validateCacheRoot(s.adrDir); err != nil {
		return nil, err
	}
	documents, err := s.documentsFor(ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]Summary, len(documents))
	missing := make([]*document, 0)
	for _, doc := range documents {
		if cached, ok := readSidecar(s.adrDir, doc.path, s.model, doc.hash); ok {
			out[doc.adr.Frontmatter.ID] = cached
		} else {
			missing = append(missing, doc)
		}
	}
	if len(missing) == 0 {
		return out, nil
	}
	cacheWritable := writeCache && EnsureGitignore(s.adrDir) == nil
	var firstErr error
	for _, batch := range batchDocuments(missing) {
		generated, _, generateErr := generateSummaryBatch(s, ctx, batch)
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
			out[id] = summary
			if !cacheWritable {
				continue
			}
			if writeErr := writeSidecar(s.adrDir, doc.path, s.model, doc.hash, summary); writeErr != nil {
				cacheWritable = false
				if errors.Is(writeErr, fsutil.ErrUnsafePath) && firstErr == nil {
					firstErr = fmt.Errorf("write summary sidecar: %w", writeErr)
				}
			}
		}
		if ctx.Err() != nil {
			break
		}
	}
	if firstErr != nil {
		return out, firstErr
	}
	for _, doc := range documents {
		if _, ok := out[doc.adr.Frontmatter.ID]; !ok {
			return out, fmt.Errorf("summary provider returned no summary for %s", doc.adr.Frontmatter.ID)
		}
	}
	return out, nil
}

// EnrichLimited resolves cached summaries for the whole corpus and generates
// at most maxDocuments missing or stale ones in one call. It never sends more
// than maxDocuments documents to the provider; partial results are returned
// together with the error. It is the bounded path for tool-triggered listing
// enrichment, where regenerating the whole corpus would be unbounded work.
func (s *Service) EnrichLimited(ctx context.Context, maxDocuments int) (map[string]Summary, error) {
	if maxDocuments < 1 {
		maxDocuments = 1
	}
	cached, missing, err := s.Cached(nil)
	if err != nil {
		return nil, err
	}
	out := make(map[string]Summary, len(cached)+maxDocuments)
	for id, summary := range cached {
		out[id] = summary
	}
	if len(missing) == 0 || s.completer == nil {
		return out, nil
	}
	if len(missing) > maxDocuments {
		missing = missing[:maxDocuments]
	}
	ids := make([]string, 0, len(cached)+len(missing))
	for id := range cached {
		ids = append(ids, id)
	}
	ids = append(ids, missing...)
	generated, genErr := s.GenerateIDs(ctx, ids, true)
	for id, summary := range generated {
		out[id] = summary
	}
	return out, genErr
}

// ResolveForExport applies the off/auto/require policy. Generation only covers
// the requested ids. auto never returns a partial set: it falls back to no
// summaries with a reason.
func (s *Service) ResolveForExport(ctx context.Context, ids []string, mode ExportMode, writeCache bool) (ExportResolution, error) {
	if mode == "" {
		mode = ExportAuto
	}
	if mode == ExportOff {
		return ExportResolution{Reason: "summaries are disabled"}, nil
	}
	if strings.TrimSpace(s.model) == "" {
		if mode == ExportRequire {
			return ExportResolution{}, errors.New("no ADR summary model is configured")
		}
		return ExportResolution{Reason: "no ADR summary model is configured; summaries were omitted"}, nil
	}
	cached, missing, err := s.Cached(ids)
	if err != nil {
		return ExportResolution{}, err
	}
	if len(missing) == 0 {
		return ExportResolution{Summaries: cached, Used: true, Reason: "using cached summaries"}, nil
	}
	if s.completer == nil {
		if mode == ExportRequire {
			return ExportResolution{}, errors.New("AI summaries are required but no summary provider is available")
		}
		return ExportResolution{Reason: "AI is unavailable; summaries were omitted"}, nil
	}
	generated, err := s.GenerateIDs(ctx, ids, writeCache)
	if err != nil {
		if mode == ExportRequire {
			return ExportResolution{}, err
		}
		return ExportResolution{Reason: "summary generation failed; summaries were omitted"}, nil
	}
	for _, id := range ids {
		if _, ok := generated[id]; !ok {
			if mode == ExportRequire {
				return ExportResolution{}, fmt.Errorf("AI summaries are required but %s has no current summary", id)
			}
			return ExportResolution{Reason: "summary generation was incomplete; summaries were omitted"}, nil
		}
	}
	return ExportResolution{Summaries: generated, Used: true, Reason: "generated summaries"}, nil
}

func (s *Service) documentsFor(ids []string) ([]*document, error) {
	documents, err := readDocuments(s.adrDir)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return documents, nil
	}
	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}
	filtered := make([]*document, 0, len(ids))
	for _, doc := range documents {
		if wanted[doc.adr.Frontmatter.ID] {
			filtered = append(filtered, doc)
		}
	}
	return filtered, nil
}
