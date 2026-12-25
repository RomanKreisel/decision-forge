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

func collectAttachmentRefKeys(body string) []string {
	if body == "" {
		return nil
	}
	var refs []string
	adr.WalkBodyAttachmentRefs(body, func(ref adr.AttachmentRef) {
		refs = append(refs, ref.Owner+"/"+ref.Name)
	})
	return refs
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
	snap.shortIDs = adr.ShortestUniquePrefixes(snap.sortedUUIDs)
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
		fsAdr := &FSAdr{ADR: *parsed, Path: path, etag: etag, size: info.Size(), modTime: info.ModTime(), attachmentRefs: collectAttachmentRefKeys(parsed.Body)}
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

// MetadataCorpus returns a body-free adr.Corpus backed by the cached metadata
// snapshot, including per-ADR attachment references collected at scan time.
// In-flight validation uses it so existing ADR bodies are not read or walked.
func (r *FSAdrRepository) MetadataCorpus() (*adr.Corpus, error) {
	if adrOps.loadRepository != nil {
		entries, _, err := r.loadEntries()
		if err != nil {
			return nil, err
		}
		return metadataCorpusFromEntries(entries), nil
	}
	snap, err := r.snapshotView()
	if err != nil {
		return nil, err
	}
	return metadataCorpusFromEntries(snap.entries), nil
}

func metadataCorpusFromEntries(entries []*FSAdr) *adr.Corpus {
	metadata := make([]adr.CorpusMetadataEntry, 0, len(entries))
	filenames := make(map[string]bool, len(entries))
	for _, entry := range entries {
		meta := entry.ADR
		meta.Body = ""
		meta.ClearShape()
		meta.Frontmatter.DecisionMakers = append([]adr.RoleMember(nil), entry.Frontmatter.DecisionMakers...)
		meta.Frontmatter.Consulted = append([]adr.RoleMember(nil), entry.Frontmatter.Consulted...)
		meta.Frontmatter.Informed = append([]adr.RoleMember(nil), entry.Frontmatter.Informed...)
		meta.Frontmatter.Labels = append([]string(nil), entry.Frontmatter.Labels...)
		refs := append([]string(nil), entry.attachmentRefs...)
		if entry.attachmentRefs == nil && entry.Body != "" {
			refs = collectAttachmentRefKeys(entry.Body)
		}
		metadata = append(metadata, adr.CorpusMetadataEntry{ADR: &meta, AttachmentRefs: refs})
		filenames[strings.ToLower(filepath.Base(entry.Path))] = true
	}
	return adr.NewMetadataCorpus(metadata, filenames)
}

// SlugLookup returns a copy of the cached slug lookup plus an optional draft
// override, so reference normalization never loads or rescans the corpus.
func (r *FSAdrRepository) SlugLookup(override *adr.ADR) (adr.SlugLookup, error) {
	return r.lookupSlug(override)
}

// lookupSlug implements SlugLookup (and the body normalization path).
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
		copyEntry.attachmentRefs = append([]string(nil), entry.attachmentRefs...)
		copyEntry.ClearShape()
		out[i] = &copyEntry
	}
	return out
}

func (s *corpusSnapshot) copyDiagnostics() []adr.Diagnostic {
	return append([]adr.Diagnostic(nil), s.diagnostics...)
}

func cloneFSAdrMap(src map[string]*FSAdr) map[string]*FSAdr {
	out := make(map[string]*FSAdr, len(src)+1)
	for key, value := range src {
		out[key] = value
	}
	return out
}

func cloneFSAdrSliceMap(src map[string][]*FSAdr) map[string][]*FSAdr {
	out := make(map[string][]*FSAdr, len(src)+1)
	for key, value := range src {
		out[key] = value
	}
	return out
}

func cloneSlugLookup(src adr.SlugLookup) adr.SlugLookup {
	out := make(adr.SlugLookup, len(src)+1)
	for key, value := range src {
		out[key] = value
	}
	return out
}

func filterSnapshotDiagnostics(diags []adr.Diagnostic, removePaths []string) []adr.Diagnostic {
	if len(diags) == 0 || len(removePaths) == 0 {
		return diags
	}
	remove := make(map[string]bool, len(removePaths))
	for _, path := range removePaths {
		remove[snapshotPathKey(path)] = true
	}
	changed := false
	kept := make([]adr.Diagnostic, 0, len(diags))
	for _, d := range diags {
		if remove[snapshotPathKey(d.Path)] {
			changed = true
			continue
		}
		kept = append(kept, d)
	}
	if !changed {
		return diags
	}
	return kept
}

func updateSnapshotDiagnostics(base []adr.Diagnostic, removePaths []string, add []adr.Diagnostic) []adr.Diagnostic {
	filtered := filterSnapshotDiagnostics(base, removePaths)
	if len(add) == 0 {
		return filtered
	}
	out := make([]adr.Diagnostic, 0, len(filtered)+len(add))
	out = append(out, filtered...)
	out = append(out, add...)
	return out
}

// applySnapshotPatch publishes a new immutable snapshot with copy-on-write
// updates to only the maps and entries affected by the upserts/removals.
// In-place replacements keep the UUID set and short IDs stable; short IDs are
// recomputed with the linear helper only when the UUID set changes.
func applySnapshotPatch(base *corpusSnapshot, upserts []*FSAdr, removePaths []string, diagnostics []adr.Diagnostic) *corpusSnapshot {
	if base == nil {
		return nil
	}
	diagnosticsProvided := diagnostics != nil
	if diagnostics == nil {
		diagnostics = base.diagnostics
	}
	removeKeys := make(map[string]bool, len(removePaths))
	for _, path := range removePaths {
		removeKeys[snapshotPathKey(path)] = true
	}
	upsertByKey := make(map[string]*FSAdr, len(upserts))
	for _, entry := range upserts {
		if entry == nil {
			continue
		}
		key := snapshotPathKey(entry.Path)
		upsertByKey[key] = entry
		delete(removeKeys, key)
	}
	affected := make(map[string]bool, len(removeKeys)+len(upsertByKey))
	oldByKey := make(map[string]*FSAdr, len(removeKeys)+len(upsertByKey))
	newByKey := make(map[string]*FSAdr, len(upsertByKey))
	used := make(map[string]bool, len(upsertByKey))
	newEntries := make([]*FSAdr, 0, len(base.entries)+len(upsertByKey))
	needsSort := false
	for _, old := range base.entries {
		key := snapshotPathKey(old.Path)
		if up, ok := upsertByKey[key]; ok {
			affected[key] = true
			oldByKey[key] = old
			newByKey[key] = up
			used[key] = true
			newEntries = append(newEntries, up)
			continue
		}
		if removeKeys[key] {
			affected[key] = true
			oldByKey[key] = old
			needsSort = true
			continue
		}
		newEntries = append(newEntries, old)
	}
	for key, up := range upsertByKey {
		if used[key] {
			continue
		}
		affected[key] = true
		newByKey[key] = up
		newEntries = append(newEntries, up)
		needsSort = true
	}
	if len(affected) == 0 && !diagnosticsProvided {
		return base
	}
	if needsSort {
		sort.SliceStable(newEntries, func(i, j int) bool { return newEntries[i].Path < newEntries[j].Path })
	}

	var byPath map[string]*FSAdr
	var byUUID map[string][]*FSAdr
	var byFilename map[string]*FSAdr
	var bySlug map[string][]*FSAdr
	var slugLookup adr.SlugLookup
	byPathCloned, byUUIDCloned, byFilenameCloned, bySlugCloned, slugCloned := false, false, false, false, false
	ensureByPath := func() {
		if !byPathCloned {
			byPath = cloneFSAdrMap(base.byPath)
			byPathCloned = true
		}
	}
	ensureByFilename := func() {
		if !byFilenameCloned {
			byFilename = cloneFSAdrMap(base.byFilename)
			byFilenameCloned = true
		}
	}
	ensureByUUID := func() {
		if !byUUIDCloned {
			byUUID = cloneFSAdrSliceMap(base.byUUID)
			byUUIDCloned = true
		}
	}
	ensureBySlug := func() {
		if !bySlugCloned {
			bySlug = cloneFSAdrSliceMap(base.bySlug)
			bySlugCloned = true
		}
	}

	updateIDSlice := func(m map[string][]*FSAdr, ensure func(), oldKey, newKey string, old, new *FSAdr) {
		if oldKey == "" && newKey == "" {
			return
		}
		ensure()
		replaced := false
		if old != nil && oldKey != "" {
			slice := append([]*FSAdr(nil), m[oldKey]...)
			if new != nil && newKey == oldKey {
				for i, existing := range slice {
					if existing == old {
						slice[i] = new
						replaced = true
						break
					}
				}
			}
			if replaced {
				m[oldKey] = slice
			} else {
				filtered := make([]*FSAdr, 0, len(slice))
				for _, existing := range slice {
					if existing == old {
						continue
					}
					filtered = append(filtered, existing)
				}
				if len(filtered) == 0 {
					delete(m, oldKey)
				} else {
					m[oldKey] = filtered
				}
			}
		}
		if new != nil && newKey != "" && !replaced {
			slice := append([]*FSAdr(nil), m[newKey]...)
			slice = append(slice, new)
			m[newKey] = slice
		}
	}

	uuidSetChanged := false
	oldIDCounts := make(map[string]int)
	newIDCounts := make(map[string]int)
	affectedRawIDs := make(map[string]bool)
	for key := range affected {
		old := oldByKey[key]
		entry := newByKey[key]
		if old != nil {
			ensureByPath()
			delete(byPath, old.Path)
		}
		if entry != nil {
			ensureByPath()
			byPath[entry.Path] = entry
		}
		oldName, newName := "", ""
		if old != nil {
			oldName = strings.ToLower(filepath.Base(old.Path))
		}
		if entry != nil {
			newName = strings.ToLower(filepath.Base(entry.Path))
		}
		if old != nil || entry != nil {
			ensureByFilename()
			if old != nil && (entry == nil || oldName != newName) {
				delete(byFilename, oldName)
			}
			if entry != nil {
				byFilename[newName] = entry
			}
		}
		oldIDKey, newIDKey := "", ""
		if old != nil {
			oldIDKey = strings.ToLower(strings.TrimSpace(old.Frontmatter.ID))
			if old.Frontmatter.ID != "" {
				affectedRawIDs[old.Frontmatter.ID] = true
			}
		}
		if entry != nil {
			newIDKey = strings.ToLower(strings.TrimSpace(entry.Frontmatter.ID))
			if entry.Frontmatter.ID != "" {
				affectedRawIDs[entry.Frontmatter.ID] = true
			}
		}
		if oldIDKey != "" {
			oldIDCounts[oldIDKey]++
		}
		if newIDKey != "" {
			newIDCounts[newIDKey]++
		}
		if oldIDKey != "" || newIDKey != "" {
			ensureByUUID()
			updateIDSlice(byUUID, ensureByUUID, oldIDKey, newIDKey, old, entry)
		}

		oldSlug, newSlug := "", ""
		if old != nil {
			oldSlug = strings.ToLower(slugOfFilename(old.Path))
		}
		if entry != nil {
			newSlug = strings.ToLower(slugOfFilename(entry.Path))
		}
		if oldSlug != "" || newSlug != "" {
			ensureBySlug()
			updateIDSlice(bySlug, ensureBySlug, oldSlug, newSlug, old, entry)
		}
	}

	if len(affectedRawIDs) > 0 {
		if !slugCloned {
			slugLookup = cloneSlugLookup(base.slugLookup)
			slugCloned = true
		}
		slugs := make(map[string]string, len(affectedRawIDs))
		for _, entry := range newEntries {
			if entry == nil || !affectedRawIDs[entry.Frontmatter.ID] {
				continue
			}
			if slug := adr.KebabCase(entry.Title); slug != "" {
				slugs[entry.Frontmatter.ID] = slug
			}
		}
		for id := range affectedRawIDs {
			if slug, ok := slugs[id]; ok {
				slugLookup[id] = slug
			} else {
				delete(slugLookup, id)
			}
		}
	}

	for id := range oldIDCounts {
		if _, ok := newIDCounts[id]; !ok {
			newIDCounts[id] = 0
		}
	}
	for id, newCount := range newIDCounts {
		oldCount := oldIDCounts[id]
		baseCount := len(base.byUUID[id])
		if (baseCount > 0) != (baseCount-oldCount+newCount > 0) {
			uuidSetChanged = true
			break
		}
	}

	sortedUUIDs := base.sortedUUIDs
	shortIDs := base.shortIDs
	if uuidSetChanged {
		uuidSet := make(map[string]bool, len(newEntries))
		sorted := make([]string, 0, len(newEntries))
		for _, entry := range newEntries {
			id := strings.ToLower(strings.TrimSpace(entry.Frontmatter.ID))
			if id == "" || uuidSet[id] {
				continue
			}
			uuidSet[id] = true
			sorted = append(sorted, id)
		}
		sort.Strings(sorted)
		sortedUUIDs = sorted
		shortIDs = adr.ShortestUniquePrefixes(sorted)
	}

	if !byPathCloned {
		byPath = base.byPath
	}
	if !byUUIDCloned {
		byUUID = base.byUUID
	}
	if !byFilenameCloned {
		byFilename = base.byFilename
	}
	if !bySlugCloned {
		bySlug = base.bySlug
	}
	if !slugCloned {
		slugLookup = base.slugLookup
	}
	return &corpusSnapshot{
		entries:     newEntries,
		diagnostics: diagnostics,
		byPath:      byPath,
		byUUID:      byUUID,
		byFilename:  byFilename,
		bySlug:      bySlug,
		slugLookup:  slugLookup,
		sortedUUIDs: sortedUUIDs,
		shortIDs:    shortIDs,
	}
}

// ApplyChanges incrementally updates the cached metadata index for paths
// reported by the watcher or an internal bulk operation. All changes in one
// call publish a single immutable snapshot patch. Paths may be relative to the
// ADR directory or absolute.
func (r *FSAdrRepository) ApplyChanges(added, changed, removed []string) error {
	r.snapshotMu.Lock()
	defer r.snapshotMu.Unlock()
	base := r.snapshot
	if base == nil {
		// Nothing is resident yet; the next load scans the directory and sees
		// the changed files anyway.
		return nil
	}
	inCorpus := func(path string) bool {
		return snapshotPathKey(filepath.Dir(path)) == snapshotPathKey(r.dir)
	}
	upserts := make(map[string]*FSAdr)
	removes := make(map[string]bool)
	affectedPaths := make(map[string]bool)
	var newDiagnostics []adr.Diagnostic
	addDiag := func(diag *adr.Diagnostic) {
		if diag != nil {
			newDiagnostics = append(newDiagnostics, *diag)
		}
	}
	markRemoved := func(key string) {
		removes[key] = true
		delete(upserts, key)
	}
	markUpsert := func(key string, entry *FSAdr) {
		if entry == nil {
			markRemoved(key)
			return
		}
		upserts[key] = entry
		delete(removes, key)
	}
	for _, raw := range removed {
		path := r.resolveChangePath(raw)
		if !inCorpus(path) {
			continue
		}
		key := snapshotPathKey(path)
		affectedPaths[key] = true
		markRemoved(key)
		// A fast delete-and-recreate between watcher polls can deliver Removed
		// while the path already exists again (for example two API writes
		// replacing the same ADR). Treat that as a change instead of dropping
		// a live entry and leaving a 404 window until the next poll.
		if _, statErr := adrOps.statWithinRoot(r.dir, path); statErr == nil {
			next, diag := r.snapshotEntryAt(path)
			markUpsert(key, next)
			addDiag(diag)
		}
	}
	changedSet := make(map[string]bool)
	for _, list := range [][]string{changed, added} {
		for _, raw := range list {
			path := r.resolveChangePath(raw)
			if !inCorpus(path) {
				continue
			}
			key := snapshotPathKey(path)
			if changedSet[key] {
				continue
			}
			changedSet[key] = true
			affectedPaths[key] = true
			next, diag := r.snapshotEntryAt(path)
			for attempt := 0; next == nil && attempt < 2; attempt++ {
				time.Sleep(10 * time.Millisecond)
				next, diag = r.snapshotEntryAt(path)
			}
			markUpsert(key, next)
			addDiag(diag)
		}
	}
	if len(affectedPaths) == 0 {
		return nil
	}
	upsertList := make([]*FSAdr, 0, len(upserts))
	for _, entry := range upserts {
		upsertList = append(upsertList, entry)
	}
	sort.SliceStable(upsertList, func(i, j int) bool { return upsertList[i].Path < upsertList[j].Path })
	removeList := make([]string, 0, len(removes))
	for path := range removes {
		removeList = append(removeList, path)
	}
	sort.Strings(removeList)
	removeKeys := make([]string, 0, len(affectedPaths))
	for key := range affectedPaths {
		removeKeys = append(removeKeys, key)
	}
	diagnostics := updateSnapshotDiagnostics(base.diagnostics, removeKeys, newDiagnostics)
	r.snapshot = applySnapshotPatch(base, upsertList, removeList, diagnostics)
	corpusGeneration.Add(1)
	return nil
}

func (r *FSAdrRepository) resolveChangePath(path string) string {
	if path == "" || filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Clean(filepath.Join(r.dir, path))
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
	entry := &FSAdr{ADR: *parsed, Path: path, etag: adr.ComputeETag(data), size: info.Size(), modTime: info.ModTime(), attachmentRefs: collectAttachmentRefKeys(parsed.Body)}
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
	entry := &FSAdr{ADR: *parsed, Path: filepath.Clean(path), etag: adr.ComputeETag(content), size: size, modTime: modTime, attachmentRefs: collectAttachmentRefKeys(parsed.Body)}
	entry.Body = ""
	entry.ClearShape()
	r.snapshotMu.Lock()
	defer r.snapshotMu.Unlock()
	if r.snapshot == nil {
		return
	}
	filtered := filterSnapshotDiagnostics(r.snapshot.diagnostics, []string{entry.Path})
	var diagnostics []adr.Diagnostic
	if len(filtered) != len(r.snapshot.diagnostics) {
		diagnostics = filtered
	}
	r.snapshot = applySnapshotPatch(r.snapshot, []*FSAdr{entry}, nil, diagnostics)
	corpusGeneration.Add(1)
}

func (r *FSAdrRepository) removeSnapshotPath(path string) {
	path = filepath.Clean(path)
	r.snapshotMu.Lock()
	defer r.snapshotMu.Unlock()
	if r.snapshot == nil {
		return
	}
	filtered := filterSnapshotDiagnostics(r.snapshot.diagnostics, []string{path})
	var diagnostics []adr.Diagnostic
	if len(filtered) != len(r.snapshot.diagnostics) {
		diagnostics = filtered
	}
	r.snapshot = applySnapshotPatch(r.snapshot, nil, []string{path}, diagnostics)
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
