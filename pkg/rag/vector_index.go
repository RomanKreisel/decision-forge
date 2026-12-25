package rag

import (
	"errors"
	"math"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/romankreisel/decision-forge/pkg/adr"
)

// MetadataDocument is the cached, body-free description of one ADR file used
// to load and refresh the vector index. The shared API runtime supplies it
// from the repository snapshot; the standalone Service supplies its own local
// metadata cache.
type MetadataDocument struct {
	ID          string
	Path        string
	Filename    string
	Reference   string
	Title       string
	Status      string
	Date        string
	Labels      []string
	ContentHash string
	Size        int64
	ModTime     time.Time
}

// MetadataProvider returns the current corpus metadata without reading ADR
// bodies. Its generation is an opaque freshness marker.
type MetadataProvider func() ([]MetadataDocument, int64, error)

// VectorEntry is one ADR in the in-memory vector index. Vectors are stored as
// float32 to halve resident memory; cosine accumulation stays float64.
type VectorEntry struct {
	ID          string
	Path        string
	Reference   string
	Title       string
	Status      string
	Date        string
	Labels      []string
	ContentHash string
	Vector      []float32
}

// VectorIndex is a model-specific, in-memory float32 vector cache. It is keyed
// by the resolved ADR directory and embedding model ID; entries are kept in a
// contiguous slice with a by-ID map. The on-disk sidecars remain the
// disposable contract; the index is loaded once and refreshed incrementally.
type VectorIndex struct {
	mu sync.Mutex

	adrDir string
	model  string

	entries []VectorEntry
	byID    map[string]int
	loaded  bool
}

// NewVectorIndex creates an empty index for one ADR directory and embedding
// model. The resolved directory and model form the cache identity.
func NewVectorIndex(adrDir, model string) *VectorIndex {
	absDir := adrDir
	if resolved, err := filepath.Abs(adrDir); err == nil {
		absDir = resolved
	}
	return &VectorIndex{
		adrDir: filepath.Clean(absDir),
		model:  model,
		byID:   map[string]int{},
	}
}

// Invalidate clears the whole index so the next search reloads sidecars and
// re-embeds missing entries.
func (v *VectorIndex) Invalidate() {
	if v == nil {
		return
	}
	v.mu.Lock()
	v.entries = nil
	v.byID = map[string]int{}
	v.loaded = false
	v.mu.Unlock()
}

// InvalidatePaths removes only the entries whose ADR paths are affected, so
// the next search revalidates those files while keeping every other vector.
func (v *VectorIndex) InvalidatePaths(paths ...string) {
	if v == nil || len(paths) == 0 {
		return
	}
	remove := make(map[string]bool, len(paths))
	for _, p := range paths {
		clean := filepath.Clean(p)
		if !filepath.IsAbs(clean) {
			clean = filepath.Join(v.adrDir, clean)
		}
		remove[filepath.Clean(clean)] = true
		remove[strings.ToLower(filepath.Clean(clean))] = true
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	kept := v.entries[:0]
	for _, entry := range v.entries {
		if remove[filepath.Clean(entry.Path)] || remove[strings.ToLower(filepath.Clean(entry.Path))] {
			continue
		}
		kept = append(kept, entry)
	}
	v.entries = kept
	v.rebuildByID()
}

// InvalidateID removes one ADR by ID (or path when the ID is unknown).
func (v *VectorIndex) InvalidateID(id string) {
	if v == nil {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if idx, ok := v.byID[id]; ok {
		v.entries = append(v.entries[:idx], v.entries[idx+1:]...)
		v.rebuildByID()
		return
	}
	kept := v.entries[:0]
	for _, entry := range v.entries {
		if entry.ID == id {
			continue
		}
		kept = append(kept, entry)
	}
	v.entries = kept
	v.rebuildByID()
}

// Len returns the number of resident vectors.
func (v *VectorIndex) Len() int {
	if v == nil {
		return 0
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	return len(v.entries)
}

func (v *VectorIndex) rebuildByID() {
	v.byID = make(map[string]int, len(v.entries))
	for i := range v.entries {
		key := v.entries[i].ID
		if key == "" {
			key = v.entries[i].Path
		}
		v.byID[key] = i
	}
}

func documentKey(doc MetadataDocument) string {
	if doc.ID != "" {
		return doc.ID
	}
	return doc.Path
}

func entryKey(entry VectorEntry) string {
	if entry.ID != "" {
		return entry.ID
	}
	return entry.Path
}

func entryFromDocument(doc MetadataDocument, vector []float32) VectorEntry {
	return VectorEntry{
		ID: doc.ID, Path: doc.Path, Reference: doc.Reference, Title: doc.Title,
		Status: doc.Status, Date: doc.Date, Labels: append([]string(nil), doc.Labels...),
		ContentHash: doc.ContentHash, Vector: vector,
	}
}

func vectorToFloat32(vector []float64) []float32 {
	out := make([]float32, len(vector))
	for i, value := range vector {
		out[i] = float32(value)
	}
	return out
}

func validFloat32Vector(vector []float32) bool {
	if len(vector) == 0 {
		return false
	}
	for _, value := range vector {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return false
		}
	}
	return true
}

// cosineSimilarity32 compares a float64 query vector with a resident float32
// document vector while accumulating in float64.
func cosineSimilarity32(left []float64, right []float32) (float64, error) {
	if len(left) == 0 || len(left) != len(right) || !validVector(left) || !validFloat32Vector(right) {
		return 0, errors.New("embedding vectors are empty, invalid, or have different dimensions")
	}
	var dot, leftNorm, rightNorm float64
	for index, leftValue := range left {
		rightValue := float64(right[index])
		dot += leftValue * rightValue
		leftNorm += leftValue * leftValue
		rightNorm += rightValue * rightValue
	}
	if leftNorm == 0 || rightNorm == 0 {
		return 0, errors.New("embedding vector has zero magnitude")
	}
	return dot / (math.Sqrt(leftNorm) * math.Sqrt(rightNorm)), nil
}

func referenceForDocument(path, id string) string {
	if ref, ok := adr.ParseAdrFilename(filepath.Base(path)); ok {
		return ref.String()
	}
	return adr.AdrRef{UUID: id, Slug: id}.String()
}

func sortVectorEntries(entries []VectorEntry) {
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].Path == entries[j].Path {
			return entries[i].ID < entries[j].ID
		}
		return entries[i].Path < entries[j].Path
	})
}
