package adrstore

import (
	"fmt"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/romankreisel/decision-forge/pkg/adr"
)

// corpusSnapshot is an immutable, validated metadata view of the corpus. It
// deliberately does not retain ADR bodies: callers that need a body read one
// file (GetByUUID) or opt into a full body scan (LoadFullWithDiagnostics,
// All, AllIndexed).
//
// The snapshot is a cache, never a source of truth. App writes patch the
// affected entries, watcher notifications call ApplyChanges, and explicit
// reloads rebuild it. External edits that do not change size or modification
// time rely on a watcher hint or manual Reload (the documented caveat).
type corpusSnapshot struct {
	entries     []*FSAdr
	diagnostics []adr.Diagnostic

	byPath     map[string]*FSAdr
	byUUID     map[string][]*FSAdr
	byFilename map[string]*FSAdr
	bySlug     map[string][]*FSAdr
	slugLookup adr.SlugLookup

	sortedUUIDs []string
	shortIDs    map[string]string
}

// CorpusMetadataEntry is the body-free metadata of one parsed ADR file. It is
// the public seam semantic retrieval uses to avoid rescanning ADR bodies.
type CorpusMetadataEntry struct {
	UUID        string
	Path        string
	Filename    string
	Title       string
	Status      string
	Date        string
	Labels      []string
	ContentHash string
	Size        int64
	ModTime     time.Time
}

// Reload discards the cached metadata view and rebuilds it from disk.
func (r *FSAdrRepository) Reload() error {
	r.snapshotMu.Lock()
	defer r.snapshotMu.Unlock()
	snap, err := r.scanSnapshot()
	if err != nil {
		return err
	}
	r.snapshot = snap
	corpusGeneration.Add(1)
	return nil
}

// snapshot returns the current immutable metadata snapshot, building it on
// first use after startup, Invalidate, or Reload. Callers receive the pointer
// under a read lock only to inspect immutable fields; publication replaces
// the pointer atomically.
func (r *FSAdrRepository) snapshotView() (*corpusSnapshot, error) {
	r.snapshotMu.RLock()
	snap := r.snapshot
	r.snapshotMu.RUnlock()
	if snap != nil {
		return snap, nil
	}
	r.snapshotMu.Lock()
	defer r.snapshotMu.Unlock()
	if r.snapshot != nil {
		return r.snapshot, nil
	}
	built, err := r.scanSnapshot()
	if err != nil {
		return nil, err
	}
	r.snapshot = built
	corpusGeneration.Add(1)
	return built, nil
}

func snapshotPathKey(path string) string {
	clean := filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(clean)
	}
	return clean
}

func newCorpusSnapshot(entries []*FSAdr, diagnostics []adr.Diagnostic) *corpusSnapshot {
	// Keep exactly one metadata entry per on-disk path. Incremental updates
	// compare paths case-insensitively on Windows, and this final guard makes
	// duplicate publication impossible even if an external caller supplied a
	// stale or differently-cased entry.
	deduped := make([]*FSAdr, 0, len(entries))
	indexByKey := make(map[string]int, len(entries))
	for _, entry := range entries {
		key := snapshotPathKey(entry.Path)
		if i, ok := indexByKey[key]; ok {
			deduped[i] = entry
			continue
		}
		indexByKey[key] = len(deduped)
		deduped = append(deduped, entry)
	}
	entries = deduped
	snap := &corpusSnapshot{
		entries:     entries,
		diagnostics: diagnostics,
		byPath:      make(map[string]*FSAdr, len(entries)),
		byUUID:      make(map[string][]*FSAdr, len(entries)),
		byFilename:  make(map[string]*FSAdr, len(entries)),
		bySlug:      make(map[string][]*FSAdr, len(entries)),
		slugLookup:  make(adr.SlugLookup, len(entries)),
		shortIDs:    make(map[string]string, len(entries)),
		sortedUUIDs: make([]string, 0, len(entries)),
	}
	uuidSet := map[string]bool{}
	for _, entry := range entries {
		snap.addEntryMaps(entry)
		if id := strings.ToLower(strings.TrimSpace(entry.Frontmatter.ID)); id != "" && !uuidSet[id] {
			uuidSet[id] = true
			snap.sortedUUIDs = append(snap.sortedUUIDs, id)
		}
	}
	sort.Strings(snap.sortedUUIDs)
	for _, id := range snap.sortedUUIDs {
		snap.shortIDs[id] = adr.ShortestUniquePrefix(id, snap.sortedUUIDs)
	}
	return snap
}

func (s *corpusSnapshot) addEntryMaps(entry *FSAdr) {
	base := filepath.Base(entry.Path)
	s.byPath[entry.Path] = entry
	s.byFilename[strings.ToLower(base)] = entry
	if key := strings.ToLower(strings.TrimSpace(entry.Frontmatter.ID)); key != "" {
		s.byUUID[key] = append(s.byUUID[key], entry)
	}
	if slug := strings.ToLower(slugOfFilename(entry.Path)); slug != "" {
		s.bySlug[slug] = append(s.bySlug[slug], entry)
	}
	slugLookup := adr.SlugLookup{}
	slugLookup.Add(&entry.ADR)
	for id, slug := range slugLookup {
		s.slugLookup[id] = slug
	}
}

// scanSnapshot walks the ADR directory and builds the immutable metadata
// snapshot. Bodies are parsed for metadata but discarded before residency.
func (r *FSAdrRepository) scanSnapshot() (*corpusSnapshot, error) {
	entries, diagnostics, err := scanCorpusEntries(r.dir, false)
	if err != nil {
		return nil, err
	}
	return newCorpusSnapshot(entries, diagnostics), nil
}

// scanCorpusEntries walks dir and parses every ADR Markdown file. When full is
// false the returned entries are metadata-only (Body empty, raw shape
// cleared); when true they retain bodies and exact bytes for callers that
// explicitly scan the corpus.
func scanCorpusEntries(dir string, full bool) ([]*FSAdr, []adr.Diagnostic, error) {
	if err := adrOps.validateDirNotLinked(dir); err != nil {
		return nil, nil, fmt.Errorf("read org dir: %w", err)
	}
	entries, err := adrOps.readDirWithinRoot(dir, dir)
	if err != nil {
		return nil, nil, fmt.Errorf("read org dir: %w", err)
	}

	var adrs []*FSAdr
	var diagnostics []adr.Diagnostic
	for _, entry := range entries {
		name := entry.Name()
		path := filepath.Join(dir, name)
		if entry.IsDir() {
			if strings.HasPrefix(name, ".") || strings.EqualFold(name, adr.AttachmentsDirName) || strings.EqualFold(name, "templates") {
				continue
			}
			diagnostics = append(diagnostics, adr.Diagnostic{
				Path:    path,
				Kind:    adr.DiagnosticSubdirectory,
				Message: "nested directories are not part of the corpus",
			})
			continue
		}
		ext := filepath.Ext(name)
		if !strings.EqualFold(ext, ".md") {
			continue
		}
		if strings.EqualFold(name, "README.md") {
			continue
		}
		if ext != ".md" {
			diagnostics = append(diagnostics, adr.Diagnostic{
				Path:    path,
				Kind:    adr.DiagnosticUppercaseExtension,
				Message: "Markdown files must use the lowercase .md extension",
			})
			continue
		}

		data, info, readErr := readFileStableWithinRoot(dir, path)
		if readErr != nil {
			diagnostics = append(diagnostics, *readErrorDiagnostic(path, readErr))
			continue
		}
		parsed, parseErr := adr.ParseBytes(data)
		if parseErr != nil {
			diagnostics = append(diagnostics, adr.Diagnostic{Path: path, Kind: adr.DiagnosticUnparseable, Message: parseErr.Error()})
			continue
		}
		etag := adr.ComputeETag(data)
		if strings.TrimSpace(parsed.Frontmatter.ID) == "" {
			diagnostics = append(diagnostics, adr.Diagnostic{
				Path:    path,
				Kind:    adr.DiagnosticNonADRFile,
				Message: "Markdown file has no ADR id in its frontmatter",
			})
		}
		fsAdr := &FSAdr{ADR: *parsed, Path: path, etag: etag, size: info.Size(), modTime: info.ModTime()}
		if full {
			fsAdr.data = data
		} else {
			// Drop the body and parse shape so the resident index stays metadata-only.
			fsAdr.Body = ""
			fsAdr.ClearShape()
			fsAdr.Frontmatter.DecisionMakers = append([]adr.RoleMember(nil), parsed.Frontmatter.DecisionMakers...)
			fsAdr.Frontmatter.Consulted = append([]adr.RoleMember(nil), parsed.Frontmatter.Consulted...)
			fsAdr.Frontmatter.Informed = append([]adr.RoleMember(nil), parsed.Frontmatter.Informed...)
			fsAdr.Frontmatter.Labels = adr.NormalizeLabels(parsed.Frontmatter.Labels)
		}
		adrs = append(adrs, fsAdr)
	}
	return adrs, diagnostics, nil
}

// LoadFullWithDiagnostics scans every ADR body from disk and returns full
// entries plus diagnostics. It is the explicit opt-in for corpus-wide body
// work such as lint, export, keyword search, and reference rewriting.
//
// It deliberately does not publish the metadata snapshot: a transient
// external file observed by one full scan would otherwise outlive the file
// when it disappears between watcher polls. The metadata index is updated by
// writes, watcher ApplyChanges, Reload, or Invalidate.
func (r *FSAdrRepository) LoadFullWithDiagnostics() ([]*FSAdr, []adr.Diagnostic, error) {
	entries, diagnostics, err := scanCorpusEntries(r.dir, true)
	if err != nil {
		return nil, nil, err
	}
	return entries, diagnostics, nil
}

// loadFullEntriesForOperation returns body-bearing entries for corpus-wide
// operations. It honors the test load seam when installed and otherwise scans
// the filesystem so externally added files are seen.
func (r *FSAdrRepository) loadFullEntriesForOperation() ([]*FSAdr, []adr.Diagnostic, error) {
	if adrOps.loadRepository != nil {
		return r.loadEntries()
	}
	return r.LoadFullWithDiagnostics()
}

// SemanticMetadata returns the cached body-free corpus metadata used by
// semantic retrieval. No ADR files are read when the snapshot is warm.
func (r *FSAdrRepository) SemanticMetadata() ([]CorpusMetadataEntry, int64, error) {
	snap, err := r.snapshotView()
	if err != nil {
		return nil, 0, err
	}
	out := make([]CorpusMetadataEntry, 0, len(snap.entries))
	for _, entry := range snap.entries {
		out = append(out, CorpusMetadataEntry{
			UUID:        entry.Frontmatter.ID,
			Path:        entry.Path,
			Filename:    filepath.Base(entry.Path),
			Title:       entry.Title,
			Status:      entry.Frontmatter.Status,
			Date:        entry.Frontmatter.Date,
			Labels:      append([]string(nil), entry.Frontmatter.Labels...),
			ContentHash: string(entry.etag),
			Size:        entry.size,
			ModTime:     entry.modTime,
		})
	}
	return out, corpusGeneration.Load(), nil
}

// lookupSlug returns a copy of the cached slug lookup plus an optional draft
// override, so reference normalization never loads or rescans the corpus.
func (r *FSAdrRepository) lookupSlug(override *adr.ADR) (adr.SlugLookup, error) {
	// Tests install the loadRepository seam to script load failures and custom
	// corpus entries. Production (nil hook) uses the cached slug lookup without
	// touching files.
	if adrOps.loadRepository != nil {
		entries, _, err := r.loadEntries()
		if err != nil {
			return nil, err
		}
		adrs := make([]*adr.ADR, len(entries))
		for i := range entries {
			adrs[i] = &entries[i].ADR
		}
		lookup := adr.NewSlugLookup(adrs)
		lookup.Add(override)
		return lookup, nil
	}
	snap, err := r.snapshotView()
	if err != nil {
		return nil, err
	}
	lookup := make(adr.SlugLookup, len(snap.slugLookup)+1)
	for id, slug := range snap.slugLookup {
		lookup[id] = slug
	}
	lookup.Add(override)
	return lookup, nil
}

func (s *corpusSnapshot) copyEntries() []*FSAdr {
	out := make([]*FSAdr, len(s.entries))
	for i, entry := range s.entries {
		copyEntry := *entry
		copyEntry.Body = ""
		copyEntry.data = nil
		copyEntry.Frontmatter.DecisionMakers = append([]adr.RoleMember(nil), entry.Frontmatter.DecisionMakers...)
		copyEntry.Frontmatter.Consulted = append([]adr.RoleMember(nil), entry.Frontmatter.Consulted...)
		copyEntry.Frontmatter.Informed = append([]adr.RoleMember(nil), entry.Frontmatter.Informed...)
		copyEntry.Frontmatter.Labels = append([]string(nil), entry.Frontmatter.Labels...)
		copyEntry.ClearShape()
		out[i] = &copyEntry
	}
	return out
}

func (s *corpusSnapshot) copyDiagnostics() []adr.Diagnostic {
	return append([]adr.Diagnostic(nil), s.diagnostics...)
}

// ApplyChanges incrementally updates the cached metadata index for paths
// reported by the watcher or an internal bulk operation. Paths may be relative
// to the ADR directory or absolute. Removed paths are dropped; added and
// changed paths are re-read individually (one file each).
func (r *FSAdrRepository) ApplyChanges(added, changed, removed []string) error {
	r.snapshotMu.Lock()
	defer r.snapshotMu.Unlock()
	if r.snapshot == nil {
		// Nothing is resident yet; the next load scans the directory and sees
		// the changed files anyway.
		return nil
	}
	entries := append([]*FSAdr(nil), r.snapshot.entries...)
	diagnostics := append([]adr.Diagnostic(nil), r.snapshot.diagnostics...)
	changedSet := map[string]bool{}
	inCorpus := func(path string) bool {
		return snapshotPathKey(filepath.Dir(path)) == snapshotPathKey(r.dir)
	}
	for _, raw := range removed {
		path := r.resolveChangePath(raw)
		if !inCorpus(path) {
			continue
		}
		entries, diagnostics = removeSnapshotPath(entries, diagnostics, path)
		// A fast delete-and-recreate between watcher polls can deliver Removed
		// while the path already exists again (for example two API writes
		// replacing the same ADR). Treat that as a change instead of dropping
		// a live entry and leaving a 404 window until the next poll.
		if _, statErr := adrOps.statWithinRoot(r.dir, path); statErr == nil {
			next, diag := r.snapshotEntryAt(path)
			if next != nil {
				entries = append(entries, next)
			}
			if diag != nil {
				diagnostics = append(diagnostics, *diag)
			}
		}
	}
	for _, raw := range changed {
		path := r.resolveChangePath(raw)
		if !inCorpus(path) {
			continue
		}
		key := snapshotPathKey(path)
		if changedSet[key] {
			continue
		}
		changedSet[key] = true
		entries, diagnostics = removeSnapshotPath(entries, diagnostics, path)
		next, diag := r.snapshotEntryAt(path)
		for attempt := 0; next == nil && attempt < 2; attempt++ {
			time.Sleep(10 * time.Millisecond)
			next, diag = r.snapshotEntryAt(path)
		}
		if next != nil {
			entries = append(entries, next)
		}
		if diag != nil {
			diagnostics = append(diagnostics, *diag)
		}
	}
	for _, raw := range added {
		path := r.resolveChangePath(raw)
		if !inCorpus(path) {
			continue
		}
		key := snapshotPathKey(path)
		if changedSet[key] {
			continue
		}
		changedSet[key] = true
		entries, diagnostics = removeSnapshotPath(entries, diagnostics, path)
		next, diag := r.snapshotEntryAt(path)
		for attempt := 0; next == nil && attempt < 2; attempt++ {
			time.Sleep(10 * time.Millisecond)
			next, diag = r.snapshotEntryAt(path)
		}
		if next != nil {
			entries = append(entries, next)
		}
		if diag != nil {
			diagnostics = append(diagnostics, *diag)
		}
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	r.snapshot = newCorpusSnapshot(entries, diagnostics)
	corpusGeneration.Add(1)
	return nil
}

func (r *FSAdrRepository) resolveChangePath(path string) string {
	if path == "" || filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Clean(filepath.Join(r.dir, path))
}

func removeSnapshotPath(entries []*FSAdr, diagnostics []adr.Diagnostic, path string) ([]*FSAdr, []adr.Diagnostic) {
	removeKey := snapshotPathKey(path)
	kept := make([]*FSAdr, 0, len(entries))
	for _, entry := range entries {
		if snapshotPathKey(entry.Path) == removeKey {
			continue
		}
		kept = append(kept, entry)
	}
	diagKept := make([]adr.Diagnostic, 0, len(diagnostics))
	for _, d := range diagnostics {
		if snapshotPathKey(d.Path) == removeKey {
			continue
		}
		diagKept = append(diagKept, d)
	}
	return kept, diagKept
}

// snapshotEntryAt reads and parses one ADR file into metadata only.
func (r *FSAdrRepository) snapshotEntryAt(path string) (*FSAdr, *adr.Diagnostic) {
	name := filepath.Base(path)
	ext := filepath.Ext(name)
	if !strings.EqualFold(ext, ".md") || (ext != ".md") || strings.EqualFold(name, "README.md") {
		return nil, nil
	}
	data, info, err := readFileStableWithinRoot(r.dir, path)
	if err != nil {
		return nil, readErrorDiagnostic(path, err)
	}
	parsed, err := adr.ParseBytes(data)
	if err != nil {
		return nil, &adr.Diagnostic{Path: path, Kind: adr.DiagnosticUnparseable, Message: err.Error()}
	}
	entry := &FSAdr{ADR: *parsed, Path: path, etag: adr.ComputeETag(data), size: info.Size(), modTime: info.ModTime()}
	entry.Body = ""
	entry.ClearShape()
	var diag *adr.Diagnostic
	if strings.TrimSpace(entry.Frontmatter.ID) == "" {
		d := adr.Diagnostic{Path: path, Kind: adr.DiagnosticNonADRFile, Message: "Markdown file has no ADR id in its frontmatter"}
		diag = &d
	}
	return entry, diag
}

// patchSnapshotEntry replaces the metadata entry for path from bytes already
// written by this repository, without re-reading the file.
func (r *FSAdrRepository) patchSnapshotEntry(path string, content []byte) {
	parsed, err := adr.ParseBytes(content)
	if err != nil {
		r.removeSnapshotPath(path)
		return
	}
	info, statErr := adrOps.statWithinRoot(r.dir, path)
	var size int64
	var modTime time.Time
	if statErr == nil && info != nil {
		size = info.Size()
		modTime = info.ModTime()
	}
	entry := &FSAdr{ADR: *parsed, Path: filepath.Clean(path), etag: adr.ComputeETag(content), size: size, modTime: modTime}
	entry.Body = ""
	entry.ClearShape()
	r.snapshotMu.Lock()
	defer r.snapshotMu.Unlock()
	if r.snapshot == nil {
		return
	}
	entries := append([]*FSAdr(nil), r.snapshot.entries...)
	diagnostics := append([]adr.Diagnostic(nil), r.snapshot.diagnostics...)
	entries, diagnostics = removeSnapshotPath(entries, diagnostics, entry.Path)
	entries = append(entries, entry)
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	r.snapshot = newCorpusSnapshot(entries, diagnostics)
	corpusGeneration.Add(1)
}

func (r *FSAdrRepository) removeSnapshotPath(path string) {
	path = filepath.Clean(path)
	r.snapshotMu.Lock()
	defer r.snapshotMu.Unlock()
	if r.snapshot == nil {
		return
	}
	entries, diagnostics := removeSnapshotPath(r.snapshot.entries, r.snapshot.diagnostics, path)
	r.snapshot = newCorpusSnapshot(entries, diagnostics)
	corpusGeneration.Add(1)
}

// snapshotByUUID returns the entry for uuid (case-insensitive) and returns an
// ambiguity error when more than one file claims it.
func (s *corpusSnapshot) byUUIDPaths(uuid string) []*FSAdr {
	if s == nil {
		return nil
	}
	return s.byUUID[strings.ToLower(strings.TrimSpace(uuid))]
}

func uuidPaths(entries []*FSAdr) []string {
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		paths = append(paths, entry.Path)
	}
	return paths
}

func (s *corpusSnapshot) parsedIDs() string {
	if s == nil {
		return "<none>"
	}
	return parsedIDs(s.entries)
}
