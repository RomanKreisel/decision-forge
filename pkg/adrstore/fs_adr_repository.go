package adrstore

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/adr/bodylinks"
)

var _ adr.AdrRepository = (*FSAdrRepository)(nil)
var _ FSAdrOps = (*FSAdrRepository)(nil)

// quotedDateRe matches the date line emitted by the YAML encoder. yaml.v3
// quotes the string value because it looks like a timestamp; the canonical ADR
// format writes the date bare, so the quotes are removed after encoding.
var quotedDateRe = regexp.MustCompile(`(?m)^date: "(\d{4}-\d{2}-\d{2})"$`)

// FSAdr is an ADR together with the filesystem path and the exact stable-read
// bytes/hash it was parsed from. The bytes and ETag are captured in the same
// read as the parsed document so a caller can never receive an old
// representation paired with a later file's ETag.
type FSAdr struct {
	adr.ADR
	Path           string
	data           []byte
	etag           adr.ETag
	size           int64
	modTime        time.Time
	attachmentRefs []string
}

// FSAdrRepository is a filesystem-backed AdrRepository that reads and writes
// ADR files within an ADR directory.
type FSAdrRepository struct {
	dir             string
	bodyLinkAdapter adr.BodyLinkAdapter

	diagMu      sync.Mutex
	diagnostics []adr.Diagnostic

	obsMu    sync.Mutex
	observer ContentWriteObserver

	snapshotMu sync.RWMutex
	snapshot   *corpusSnapshot
}

// Invalidate discards the cached corpus view so the next load reads the
// filesystem again. Callers notify this method after watcher hints or config
// changes; app writes patch the affected entries instead of clearing the view.
func (r *FSAdrRepository) Invalidate() {
	r.snapshotMu.Lock()
	r.snapshot = nil
	r.snapshotMu.Unlock()
}

// ContentWrite describes a completed app-originated write. Deleted marks a
// removal; NewContent is empty in that case.
type ContentWrite struct {
	UUID       string
	Path       string
	NewContent string
	Deleted    bool
}

// ContentWriteObserver is notified after a successful content write. It lets
// the change store rebase a pending undo chain across manual saves and fixer
// writes. It must never write through the repository.
type ContentWriteObserver func(ContentWrite)

// SetContentWriteObserver installs the observer. Nil disables it.
func (r *FSAdrRepository) SetContentWriteObserver(observer ContentWriteObserver) {
	r.obsMu.Lock()
	defer r.obsMu.Unlock()
	r.observer = observer
}

// notifyContentWrite reports one app-originated write to the installed
// observer. Suppressed writes use the explicit Suppressed methods and never
// reach this helper, so a concurrent manual save cannot be masked.
func (r *FSAdrRepository) notifyContentWrite(event ContentWrite) {
	r.obsMu.Lock()
	observer := r.observer
	r.obsMu.Unlock()
	if observer == nil {
		return
	}
	observer(event)
}

// NewFSAdrRepository returns an FSAdrRepository rooted at the given
// directory.
func NewFSAdrRepository(dir string, opts ...RepoOption) *FSAdrRepository {
	r := &FSAdrRepository{dir: dir, bodyLinkAdapter: bodylinks.Adapter{}}
	for _, opt := range opts {
		if opt != nil {
			opt(r)
		}
	}
	return r
}

// Dir returns the ADR directory the repository reads from and writes to.
func (r *FSAdrRepository) Dir() string {
	return r.dir
}

// bodyLookup builds a lookup from the on-disk corpus. The optional override is
// the ADR being written, so self-references and a changed title resolve to the
// current filename before the file exists.
func (r *FSAdrRepository) bodyLookup(override *adr.ADR) (adr.SlugLookup, error) {
	return r.lookupSlug(override)
}

// normalizeReferences rewrites body links and supersededBy to their relative
// on-disk forms so every writer (CLI, API, AI tools) stores text that works
// when the file is opened directly in any Markdown viewer.
func (r *FSAdrRepository) normalizeReferences(a *adr.ADR) error {
	lookup, err := r.bodyLookup(a)
	if err != nil {
		return fmt.Errorf("load corpus for reference normalization: %w", err)
	}
	return adr.NormalizeReferences(a, lookup, r.bodyLinkAdapter)
}

func (r *FSAdrRepository) load() ([]*FSAdr, error) {
	entries, _, err := r.loadEntries()
	if err != nil {
		return nil, err
	}
	return entries, nil
}

// All returns every ADR in the repository by scanning and parsing each file.
func (r *FSAdrRepository) All() ([]*adr.ADR, error) {
	entries, _, err := r.LoadFullWithDiagnostics()
	if err != nil {
		return nil, err
	}
	adrs := make([]*adr.ADR, len(entries))
	for i := range entries {
		adrs[i] = &entries[i].ADR
	}
	return adrs, nil
}

// AllWithPaths returns every ADR paired with its on-disk path from the cached
// metadata index. The returned entries have no body; use
// LoadFullWithDiagnostics when a caller needs corpus-wide body content.
func (r *FSAdrRepository) AllWithPaths() ([]*FSAdr, error) {
	snap, err := r.snapshotView()
	if err != nil {
		return nil, err
	}
	return snap.copyEntries(), nil
}

// AllIndexed returns every ADR (with bodies) and the lowercased on-disk
// filenames for corpus indexing. It implements adr.IndexedRepository.
func (r *FSAdrRepository) AllIndexed() ([]*adr.ADR, map[string]bool, error) {
	entries, _, err := r.LoadFullWithDiagnostics()
	if err != nil {
		return nil, nil, err
	}
	adrs := make([]*adr.ADR, len(entries))
	filenames := make(map[string]bool, len(entries))
	for i := range entries {
		adrs[i] = &entries[i].ADR
		filenames[strings.ToLower(filepath.Base(entries[i].Path))] = true
	}
	return adrs, filenames, nil
}

// findByUUID locates the file for uuid in the cached metadata index and
// returns a fresh stable read so the parsed ADR, raw bytes, and ETag come from
// the same read.
func (r *FSAdrRepository) findByUUID(uuid string) (data []byte, _ *adr.ADR, path string, err error) {
	if adrOps.loadRepository != nil {
		entries, err := r.load()
		if err != nil {
			return nil, nil, "", err
		}
		paths := ambiguousPaths(entries, uuid)
		if len(paths) > 1 {
			return nil, nil, "", &adr.ErrAmbiguousID{UUID: uuid, Paths: paths}
		}
		if len(paths) == 0 {
			return nil, nil, "", fmt.Errorf("ADR with UUID %q not found (parsed ADR files: %s): %w", uuid, parsedIDs(entries), adr.ErrNotFound)
		}
		entry := adrOps.entryAt(entries, paths[0])
		if entry == nil {
			return nil, nil, "", fmt.Errorf("ADR with UUID %q not found: %w", uuid, adr.ErrNotFound)
		}
		if entry.data == nil {
			read, _, readErr := readFileStableWithinRoot(r.dir, entry.Path)
			if readErr != nil {
				return nil, nil, "", fmt.Errorf("read ADR file %s: %w", filepath.Base(entry.Path), readErr)
			}
			entry.data = read
			entry.etag = adr.ComputeETag(read)
		}
		return entry.data, &entry.ADR, entry.Path, nil
	}
	snap, err := r.snapshotView()
	if err != nil {
		return nil, nil, "", err
	}
	matches := snap.byUUIDPaths(uuid)
	paths := uuidPaths(matches)
	if len(paths) > 1 {
		return nil, nil, "", &adr.ErrAmbiguousID{UUID: uuid, Paths: paths}
	}
	if len(paths) == 0 {
		return nil, nil, "", fmt.Errorf("ADR with UUID %q not found (parsed ADR files: %s): %w", uuid, snap.parsedIDs(), adr.ErrNotFound)
	}
	path = paths[0]
	if adrOps.entryAt([]*FSAdr{matches[0]}, path) == nil {
		return nil, nil, "", fmt.Errorf("ADR with UUID %q not found: %w", uuid, adr.ErrNotFound)
	}
	read, _, readErr := readFileStableWithinRoot(r.dir, path)
	if readErr != nil {
		return nil, nil, "", fmt.Errorf("read ADR file %s: %w", filepath.Base(path), readErr)
	}
	parsed, parseErr := adr.ParseBytes(read)
	if parseErr != nil {
		return nil, nil, "", fmt.Errorf("parse ADR file %s: %w", filepath.Base(path), parseErr)
	}
	return read, parsed, path, nil
}

// entryAt returns the entry stored at path.
func entryAt(entries []*FSAdr, path string) *FSAdr {
	for _, entry := range entries {
		if entry.Path == path {
			return entry
		}
	}
	return nil
}

// parsedIDs summarizes the corpus for not-found diagnostics: the filename and
// parsed frontmatter ID of every entry the scan saw.
func parsedIDs(entries []*FSAdr) string {
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		ids = append(ids, filepath.Base(entry.Path)+"="+entry.Frontmatter.ID)
	}
	if len(ids) == 0 {
		return "<none>"
	}
	return strings.Join(ids, ", ")
}

// computeETag reads the file at path and returns its SHA-256 hex hash as an
// ETag, or an error if the file cannot be read.
func computeFileETag(path string) (adr.ETag, error) {
	data, err := adrOps.readFileWithinRoot(filepath.Dir(path), path)
	if err != nil {
		return "", err
	}
	return adr.ComputeETag(data), nil
}

// GetByUUID returns the ADR with the given UUID along with a content hash ETag.
func (r *FSAdrRepository) GetByUUID(uuid string) (*adr.ADR, adr.ETag, error) {
	data, doc, _, err := r.findByUUID(uuid)
	if err != nil {
		return nil, "", err
	}
	return doc, adr.ComputeETag(data), nil
}

// Create writes a new ADR file named from its kebab-cased title and UUID.
//
// Identity is enforced before any bytes are written: a second file with the
// same UUID or the same title is rejected as a conflict, because a duplicate
// would make Get/Update target an arbitrary copy. The file itself is created
// with an exclusive link, so two racing creates cannot both succeed.
func (r *FSAdrRepository) Create(a *adr.ADR) (*adr.ADR, error) {
	lock := r.projectLock()
	lock.Lock()
	defer lock.Unlock()

	// A create is a fresh document: the template's comments and placeholders
	// are not content to preserve, so the canonical serializer owns the output.
	a.ClearShape()
	a.Frontmatter.ID = strings.TrimSpace(a.Frontmatter.ID)
	if !adr.IsCanonicalUUIDv4(a.Frontmatter.ID) {
		return nil, fmt.Errorf("ADR id %q must be a canonical lowercase hyphenated UUID v4", a.Frontmatter.ID)
	}

	kebab := adr.KebabCase(a.Title)
	if kebab == "" {
		return nil, fmt.Errorf("title produces empty kebab-case name")
	}
	filename := adr.CanonicalFilename(a)
	path := filepath.Join(r.dir, filename)

	entries, _, err := r.loadEntries()
	if err != nil {
		return nil, err
	}
	if err := EnsureWritableCorpus(entries); err != nil {
		return nil, err
	}
	if uuidPaths, titlePaths := findDuplicates(entries, a.Frontmatter.ID, a.Title, ""); len(uuidPaths) > 0 || len(titlePaths) > 0 {
		if len(uuidPaths) > 0 {
			return nil, &adr.ErrDuplicateIdentity{Kind: "uuid", Value: a.Frontmatter.ID, Paths: uuidPaths}
		}
		return nil, &adr.ErrDuplicateIdentity{Kind: "title", Value: a.Title, Paths: titlePaths}
	}

	if err := r.normalizeReferences(a); err != nil {
		return nil, err
	}
	writeContent, err := marshalADR(a)
	if err != nil {
		return nil, err
	}

	if err := adrOps.writeFileExclusiveWithinRoot(r.dir, path, writeContent, 0o644); err != nil {
		if err == os.ErrExist {
			return nil, fmt.Errorf("ADR file already exists: %s: %w", filename, adr.ErrAlreadyExists)
		}
		return nil, fmt.Errorf("write ADR file: %w", err)
	}
	r.patchSnapshotEntry(path, writeContent)
	r.notifyContentWrite(ContentWrite{UUID: a.Frontmatter.ID, Path: path, NewContent: string(writeContent)})

	return a, nil
}

// Restore rewrites an existing ADR from recorded undo bytes. The bytes are the
// exact pre-image journaled before the change, so the write deliberately does
// not re-normalize references or re-run the corpus-wide title rule: a batch
// revert may restore the reference target in the same operation. The ETag guard
// is the same compare-and-swap contract as Update, so an external edit still
// refuses the restore.
func (r *FSAdrRepository) Restore(uuid string, content []byte, ifMatch adr.ETag) (adr.ETag, error) {
	return r.restore(uuid, content, ifMatch, true)
}

// RestoreSuppressed is Restore for undo writes, which must not rebase their
// own change set through the content-write observer.
func (r *FSAdrRepository) RestoreSuppressed(uuid string, content []byte, ifMatch adr.ETag) (adr.ETag, error) {
	return r.restore(uuid, content, ifMatch, false)
}

func (r *FSAdrRepository) restore(uuid string, content []byte, ifMatch adr.ETag, notify bool) (adr.ETag, error) {
	lock := r.projectLock()
	lock.Lock()
	defer lock.Unlock()

	if ifMatch == "" {
		return "", adr.ErrPreconditionRequired
	}
	parsed, err := adr.ParseBytes(content)
	if err != nil {
		return "", fmt.Errorf("parse ADR for undo: %w", err)
	}
	if !strings.EqualFold(parsed.Frontmatter.ID, uuid) {
		return "", fmt.Errorf("restore ADR %s: content belongs to %s", uuid, parsed.Frontmatter.ID)
	}

	entries, diagnostics, err := r.loadEntries()
	if err != nil {
		return "", err
	}
	r.mergeDiagnostics(diagnostics)
	paths := ambiguousPaths(entries, uuid)
	if len(paths) > 1 {
		return "", &adr.ErrAmbiguousID{UUID: uuid, Paths: paths}
	}
	if len(paths) == 0 {
		return "", fmt.Errorf("ADR with UUID %q not found: %w", uuid, adr.ErrNotFound)
	}
	path := paths[0]
	if err := r.replaceChecked(path, ifMatch, content); err != nil {
		return "", err
	}
	r.patchSnapshotEntry(path, content)
	if notify {
		r.notifyContentWrite(ContentWrite{UUID: parsed.Frontmatter.ID, Path: path, NewContent: string(content)})
	}
	return adr.ComputeETag(content), nil
}

// Recreate writes a deleted ADR back from its recorded undo bytes. It keeps the
// recorded filename when that is a valid ADR filename for the same UUID and
// otherwise falls back to the canonical title filename. It refuses an existing
// UUID or an occupied path, so a restore can never overwrite a different file,
// but it does not enforce the corpus-wide title rule: a later title change may
// still be pending in the same batch, and the caller validates the resulting
// corpus as a whole.
func (r *FSAdrRepository) Recreate(uuid, recordedPath string, content []byte) (adr.ETag, error) {
	return r.recreate(uuid, recordedPath, content, true)
}

// RecreateSuppressed is Recreate for undo writes, which must not notify the
// content-write observer.
func (r *FSAdrRepository) RecreateSuppressed(uuid, recordedPath string, content []byte) (adr.ETag, error) {
	return r.recreate(uuid, recordedPath, content, false)
}

func (r *FSAdrRepository) recreate(uuid, recordedPath string, content []byte, notify bool) (adr.ETag, error) {
	lock := r.projectLock()
	lock.Lock()
	defer lock.Unlock()

	parsed, err := adr.ParseBytes(content)
	if err != nil {
		return "", fmt.Errorf("parse ADR for undo: %w", err)
	}
	if !strings.EqualFold(parsed.Frontmatter.ID, uuid) {
		return "", fmt.Errorf("restore ADR %s: content belongs to %s", uuid, parsed.Frontmatter.ID)
	}

	entries, diagnostics, err := r.loadEntries()
	if err != nil {
		return "", err
	}
	r.mergeDiagnostics(diagnostics)
	if paths := ambiguousPaths(entries, uuid); len(paths) > 0 {
		return "", &adr.ErrDuplicateIdentity{Kind: "uuid", Value: uuid, Paths: []string{filepath.Base(paths[0])}}
	}
	path, err := r.RestorePath(recordedPath, parsed)
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if entry.Path == path {
			return "", &adr.ErrDuplicateIdentity{Kind: "uuid", Value: parsed.Frontmatter.ID, Paths: []string{filepath.Base(path)}}
		}
	}
	if err := adrOps.writeFileExclusiveWithinRoot(r.dir, path, content, 0o644); err != nil {
		if err == os.ErrExist {
			return "", fmt.Errorf("ADR file already exists: %s: %w", filepath.Base(path), adr.ErrAlreadyExists)
		}
		return "", fmt.Errorf("write ADR file: %w", err)
	}
	r.patchSnapshotEntry(path, content)
	if notify {
		r.notifyContentWrite(ContentWrite{UUID: parsed.Frontmatter.ID, Path: path, NewContent: string(content)})
	}
	return adr.ComputeETag(content), nil
}

// RestorePath returns the on-disk path a delete undo writes for parsed. The
// recorded filename wins when it is a valid ADR filename for the same UUID; a
// stale title slug is legal and preserved. Anything else falls back to the
// canonical filename derived from the restored title.
func (r *FSAdrRepository) RestorePath(recordedPath string, parsed *adr.ADR) (string, error) {
	base := filepath.Base(recordedPath)
	if ref, ok := adr.ParseAdrFilename(base); ok && strings.EqualFold(ref.UUID, parsed.Frontmatter.ID) {
		return filepath.Join(r.dir, base), nil
	}
	filename := adr.CanonicalFilename(parsed)
	if err := adr.ValidateFilename(filename); err != nil {
		return "", err
	}
	return filepath.Join(r.dir, filename), nil
}

// ResolveByUUIDPrefix returns the single ADR in the repository whose UUID starts
// with prefix, or an error if there is no match or the prefix is ambiguous.
func (r *FSAdrRepository) ResolveByUUIDPrefix(prefix string) (*adr.ADR, error) {
	if adrOps.loadRepository != nil {
		entries, _, err := r.loadEntries()
		if err != nil {
			return nil, fmt.Errorf("list ADRs: %w", err)
		}
		adrs := make([]*adr.ADR, len(entries))
		for i := range entries {
			adrs[i] = &entries[i].ADR
		}
		prefixLower := strings.ToLower(prefix)
		var matches []*adr.ADR
		for _, a := range adrs {
			if strings.HasPrefix(strings.ToLower(a.Frontmatter.ID), prefixLower) {
				matches = append(matches, a)
			}
		}
		if len(matches) == 0 {
			return nil, fmt.Errorf("no ADR with UUID prefix %q", prefix)
		}
		if len(matches) > 1 {
			var uuids []string
			for _, m := range matches {
				uuids = append(uuids, m.Frontmatter.ID)
			}
			return nil, fmt.Errorf("ambiguous UUID prefix %q; matches: %s", prefix, strings.Join(uuids, ", "))
		}
		return matches[0], nil
	}
	snap, err := r.snapshotView()
	if err != nil {
		return nil, fmt.Errorf("list ADRs: %w", err)
	}

	prefixLower := strings.ToLower(prefix)
	var matches []*FSAdr
	for _, lowerUUID := range snap.sortedUUIDs {
		if strings.HasPrefix(lowerUUID, prefixLower) {
			matches = append(matches, snap.byUUID[lowerUUID]...)
		}
	}

	if len(matches) == 0 {
		return nil, fmt.Errorf("no ADR with UUID prefix %q", prefix)
	}
	if len(matches) > 1 {
		var uuids []string
		for _, m := range matches {
			uuids = append(uuids, m.Frontmatter.ID)
		}
		return nil, fmt.Errorf("ambiguous UUID prefix %q; matches: %s", prefix, strings.Join(uuids, ", "))
	}

	copyEntry := *matches[0]
	return &copyEntry.ADR, nil
}

// FilePath returns the absolute path of the ADR with the given UUID.
func (r *FSAdrRepository) FilePath(uuid string) (string, error) {
	snap, err := r.snapshotView()
	if err != nil {
		return "", err
	}
	matches := snap.byUUIDPaths(uuid)
	if len(matches) > 1 {
		return "", &adr.ErrAmbiguousID{UUID: uuid, Paths: uuidPaths(matches)}
	}
	if len(matches) == 0 {
		return "", fmt.Errorf("ADR with UUID %q not found (parsed ADR files: %s): %w", uuid, snap.parsedIDs(), adr.ErrNotFound)
	}
	return matches[0].Path, nil
}

// Filename returns the base filename of the ADR with the given UUID.
func (r *FSAdrRepository) Filename(uuid string) (string, error) {
	snap, err := r.snapshotView()
	if err != nil {
		return "", err
	}
	matches := snap.byUUIDPaths(uuid)
	if len(matches) > 1 {
		return "", &adr.ErrAmbiguousID{UUID: uuid, Paths: uuidPaths(matches)}
	}
	if len(matches) == 0 {
		return "", fmt.Errorf("ADR with UUID %q not found (parsed ADR files: %s): %w", uuid, snap.parsedIDs(), adr.ErrNotFound)
	}
	return filepath.Base(matches[0].Path), nil
}

// ValidateFilename reports whether filename follows the ADR naming convention.
func (r *FSAdrRepository) ValidateFilename(filename string) error {
	return adr.ValidateFilename(filename)
}

// ValidateFilenameConsistency reports mismatches between an ADR's filename and
// its frontmatter UUID and title.
func (r *FSAdrRepository) ValidateFilenameConsistency(a *FSAdr) []adr.Finding {
	return adr.FilenameFindings(&a.ADR, a.Path)
}

func parseFile(path string) (*FSAdr, error) {
	return parseFileWithinRoot(filepath.Dir(path), path)
}

func parseFileWithinRoot(root, path string) (*FSAdr, error) {
	data, err := adrOps.readFileWithinRoot(root, path)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	a, err := adr.ParseBytes(data)
	if err != nil {
		return nil, err
	}
	return &FSAdr{ADR: *a, Path: path}, nil
}

// Update replaces an existing ADR file in place.
//
// The protocol is compare-and-swap on content: the write re-reads the file
// immediately before replacing it and refuses with *ConflictError when the
// bytes no longer match the caller's ETag. Identity is checked before and
// after the write: a duplicate UUID or title returns *ErrDuplicateIdentity, an
// ambiguous UUID returns *ErrAmbiguousID, and a corpus with a filename/UUID
// mismatch or a bad filename is refused by EnsureWritableCorpus.
//
// A title change does not rename the file. The filename slug is a derived
// cache; it is reconciled together with every reference by the corpus fixer
// (`dfcli adr lint --fix`), which is the only rename path. Keeping the write
// content-only removes the destructive window a rename used to have.
func (r *FSAdrRepository) Update(uuid string, updated *adr.ADR, ifMatch adr.ETag) (*adr.ADR, adr.ETag, error) {
	return r.update(uuid, updated, ifMatch, true)
}

// UpdateSuppressed is Update for undo writes, which must not notify the
// content-write observer.
func (r *FSAdrRepository) UpdateSuppressed(uuid string, updated *adr.ADR, ifMatch adr.ETag) (*adr.ADR, adr.ETag, error) {
	return r.update(uuid, updated, ifMatch, false)
}

func (r *FSAdrRepository) update(uuid string, updated *adr.ADR, ifMatch adr.ETag, notify bool) (*adr.ADR, adr.ETag, error) {
	lock := r.projectLock()
	lock.Lock()
	defer lock.Unlock()

	if updated.Frontmatter.ID != uuid {
		return nil, "", adr.ErrIDImmutable
	}
	if ifMatch == "" {
		return nil, "", adr.ErrPreconditionRequired
	}

	entries, diagnostics, err := r.loadEntries()
	if err != nil {
		return nil, "", err
	}
	r.mergeDiagnostics(diagnostics)

	if err := EnsureWritableCorpus(entries); err != nil {
		return nil, "", err
	}

	paths := ambiguousPaths(entries, uuid)
	if len(paths) == 0 {
		return nil, "", fmt.Errorf("ADR with UUID %q not found: %w", uuid, adr.ErrNotFound)
	}
	current := adrOps.entryAt(entries, paths[0])
	if current == nil {
		return nil, "", fmt.Errorf("ADR with UUID %q not found: %w", uuid, adr.ErrNotFound)
	}

	currentData := current.data
	if currentData == nil {
		// Fallback for snapshots created before the stable-read byte capture
		// was added (and for callers constructing entries directly).
		read, _, readErr := readFileStableWithinRoot(r.dir, current.Path)
		if readErr != nil {
			return nil, "", fmt.Errorf("read ADR file %s: %w", filepath.Base(current.Path), readErr)
		}
		currentData = read
		current.data = read
		current.etag = adr.ComputeETag(read)
	}
	if adr.ComputeETag(currentData) != ifMatch {
		return nil, "", &adr.ConflictError{UUID: uuid}
	}
	currentFresh, freshErr := adr.ParseBytes(currentData)
	if freshErr != nil {
		return nil, "", fmt.Errorf("parse ADR file %s: %w", filepath.Base(current.Path), freshErr)
	}

	// Carry the parsed frontmatter tree of the current file into the write, so
	// comments, unknown keys, key order, scalar styles, BOM, and line endings
	// survive even though the caller built a fresh ADR value.
	updated.CopyShapeFrom(currentFresh)

	if adr.KebabCase(updated.Title) == "" {
		return nil, "", fmt.Errorf("title produces empty kebab-case name")
	}

	if _, titlePaths := findDuplicates(entries, "", updated.Title, current.Path); len(titlePaths) > 0 {
		return nil, "", &adr.ErrDuplicateIdentity{Kind: "title", Value: updated.Title, Paths: titlePaths}
	}

	if err := r.normalizeReferences(updated); err != nil {
		return nil, "", err
	}

	writeContent, err := marshalADR(updated)
	if err != nil {
		return nil, "", fmt.Errorf("marshal updated ADR: %w", err)
	}
	if err := r.replaceChecked(current.Path, ifMatch, writeContent); err != nil {
		return nil, "", err
	}
	r.patchSnapshotEntry(current.Path, writeContent)

	// Post-check: the write must leave exactly one file with this UUID and no
	// duplicate title. A second file can only come from an external writer, so
	// it is reported rather than deleted. The cached metadata index now holds
	// the patched entry, so this check is a map lookup rather than a rescan.
	entries, diagnostics, err = r.loadEntries()
	if err != nil {
		return nil, "", err
	}
	r.mergeDiagnostics(diagnostics)
	if paths := ambiguousPaths(entries, updated.Frontmatter.ID); len(paths) > 1 {
		return nil, "", &adr.ErrDuplicateIdentity{Kind: "uuid", Value: updated.Frontmatter.ID, Paths: paths}
	}
	if _, titlePaths := findDuplicates(entries, updated.Frontmatter.ID, updated.Title, ""); len(titlePaths) > 1 {
		return nil, "", &adr.ErrDuplicateIdentity{Kind: "title", Value: updated.Title, Paths: titlePaths}
	}

	if notify {
		r.notifyContentWrite(ContentWrite{UUID: updated.Frontmatter.ID, Path: current.Path, NewContent: string(writeContent)})
	}
	return updated, adr.ComputeETag(writeContent), nil
}

// renameFile renames one ADR to its canonical filename and rewrites every
// reference to it. It is the fixer's rename primitive (Update never renames).
// The compensating sequence is unchanged: until the old file is removed, every
// failure deletes the new file again; after that point a reference-rewrite
// failure returns *PartialRenameError naming the applied filename.
func (r *FSAdrRepository) renameFile(current *FSAdr, updated *adr.ADR, ifMatch adr.ETag, newFilename string) ([]string, error) {
	newPath := filepath.Join(r.dir, newFilename)
	if newPath == current.Path {
		return nil, fmt.Errorf("rename target equals source")
	}
	if info, statErr := adrOps.statWithinRoot(r.dir, newPath); statErr == nil {
		_ = info
		return nil, &adr.ErrDuplicateIdentity{Kind: "title", Value: updated.Title, Paths: []string{newFilename}}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return nil, fmt.Errorf("stat rename target: %w", statErr)
	}

	writeContent, err := marshalADR(updated)
	if err != nil {
		return nil, fmt.Errorf("marshal renamed ADR: %w", err)
	}

	if err := adrOps.writeFileAtomicWithinRoot(r.dir, newPath, writeContent, 0o644); err != nil {
		return nil, fmt.Errorf("write new ADR file: %w", err)
	}

	// Until the old file is gone, every failure is fully compensated by
	// deleting the new file again: the corpus returns to its previous state.
	compensate := func(err error) ([]string, error) {
		_ = adrOps.removeWithinRoot(r.dir, newPath)
		return nil, err
	}

	// Verify the new file parses back before removing the old one, so a
	// serialization defect cannot destroy the only copy of the ADR.
	if _, err := parseFileWithinRoot(r.dir, newPath); err != nil {
		return compensate(fmt.Errorf("verify new ADR file: %w", err))
	}

	r.removeSidecars(current.Path)

	// Last content check before the destructive step: the caller's ETag must
	// still describe the old file.
	if err := checkUnchangedWithinRoot(r.dir, current.Path, ifMatch); err != nil {
		return compensate(err)
	}
	if err := adrOps.removeWithinRoot(r.dir, current.Path); err != nil {
		return compensate(fmt.Errorf("remove old ADR file: %w", err))
	}

	// From here the rename is applied. A reference rewrite can still fail on a
	// concurrent edit; the operation then reports which state was left behind
	// instead of pretending nothing happened.
	rewritten, err := rewriteReferences(r.dir, updated.Frontmatter.ID, filepath.Base(current.Path), newFilename, r.addDiagnostic)
	if err != nil {
		return rewritten, &adr.PartialRenameError{UUID: updated.Frontmatter.ID, NewFilename: newFilename, Err: fmt.Errorf("rewrite references: %w", err)}
	}
	r.removeSnapshotPath(current.Path)
	r.patchSnapshotEntry(newPath, writeContent)
	if len(rewritten) > 0 {
		changed := make([]string, 0, len(rewritten))
		for _, name := range rewritten {
			changed = append(changed, filepath.Join(r.dir, name))
		}
		_ = r.ApplyChanges(nil, changed, nil)
	}

	return rewritten, nil
}

// replaceChecked re-reads path, compares its hash with expected, and only then
// replaces it atomically. The re-read closes the window between the caller's
// check and the write; the remaining gap before the rename is the documented
// limit of CAS without locks.
func (r *FSAdrRepository) replaceChecked(path string, expected adr.ETag, content []byte) error {
	if err := checkUnchangedWithinRoot(r.dir, path, expected); err != nil {
		return err
	}
	if err := adrOps.writeFileAtomicWithinRoot(r.dir, path, content, 0o644); err != nil {
		return fmt.Errorf("write ADR file: %w", err)
	}
	return nil
}

// checkUnchanged reads path and returns *ConflictError when its hash differs
// from expected.
func checkUnchanged(path string, expected adr.ETag) error {
	return checkUnchangedWithinRoot(filepath.Dir(path), path, expected)
}

// checkUnchangedWithinRoot re-validates path inside root immediately before a
// compare-and-swap write or remove.
func checkUnchangedWithinRoot(root, path string, expected adr.ETag) error {
	data, err := adrOps.readFileWithinRoot(root, path)
	if err != nil {
		return fmt.Errorf("read ADR file %s: %w", filepath.Base(path), err)
	}
	if adr.ComputeETag(data) != expected {
		return &adr.ConflictError{UUID: filepath.Base(path)}
	}
	return nil
}

// removeSidecars drops the derived embedding and summary caches of a file.
func (r *FSAdrRepository) removeSidecars(path string) {
	_ = RemoveEmbeddingCacheSidecars(path)
	_ = RemoveSummaryCacheSidecars(path)
}

// NormalizeFile rewrites adr:// body links in one on-disk file to the
// relative form. The CLI uses it after an external editor writes a file
// directly, so that path shares the same stored-form invariant as Create and
// Update. It is compare-and-swap guarded: if the file changed after the editor
// closed, nothing is written.
func (r *FSAdrRepository) NormalizeFile(path string) error {
	lock := r.projectLock()
	lock.Lock()
	defer lock.Unlock()

	data, err := adrOps.readFileWithinRoot(r.dir, path)
	if err != nil {
		return fmt.Errorf("read ADR file for normalization: %w", err)
	}
	base := adr.ComputeETag(data)
	a, err := adr.ParseBytes(data)
	if err != nil {
		return fmt.Errorf("parse ADR file for normalization: %w", err)
	}
	before := a.Body
	if err := r.normalizeReferences(a); err != nil {
		return err
	}
	if a.Body == before {
		return nil
	}
	content, err := marshalADR(a)
	if err != nil {
		return fmt.Errorf("marshal normalized ADR: %w", err)
	}
	if err := r.replaceChecked(path, base, content); err != nil {
		return fmt.Errorf("write normalized ADR: %w", err)
	}
	r.patchSnapshotEntry(path, content)
	return nil
}

// Delete removes the ADR file for the given UUID after checking the If-Match
// ETag for optimistic locking. The hash is re-read immediately before the
// removal.
func (r *FSAdrRepository) Delete(uuid string, ifMatch adr.ETag) error {
	return r.delete(uuid, ifMatch, true)
}

// DeleteSuppressed is Delete for undo and AI writes, which record their own
// change set and must not notify the content-write observer.
func (r *FSAdrRepository) DeleteSuppressed(uuid string, ifMatch adr.ETag) error {
	return r.delete(uuid, ifMatch, false)
}

func (r *FSAdrRepository) delete(uuid string, ifMatch adr.ETag, notify bool) error {
	lock := r.projectLock()
	lock.Lock()
	defer lock.Unlock()

	if ifMatch == "" {
		return adr.ErrPreconditionRequired
	}

	entries, diagnostics, err := r.loadEntries()
	if err != nil {
		return err
	}
	r.mergeDiagnostics(diagnostics)

	paths := ambiguousPaths(entries, uuid)
	if len(paths) > 1 {
		return &adr.ErrAmbiguousID{UUID: uuid, Paths: paths}
	}
	if len(paths) == 0 {
		return fmt.Errorf("ADR with UUID %q not found: %w", uuid, adr.ErrNotFound)
	}
	path := paths[0]
	if err := checkUnchangedWithinRoot(r.dir, path, ifMatch); err != nil {
		return err
	}
	r.removeSidecars(path)
	if err := checkUnchangedWithinRoot(r.dir, path, ifMatch); err != nil {
		return err
	}
	if err := adrOps.removeWithinRoot(r.dir, path); err != nil {
		return err
	}
	r.removeSnapshotPath(path)
	if err := NewAttachmentStore(r.dir, 0).DeleteAll(uuid); err != nil {
		return fmt.Errorf("ADR deleted but attachment cleanup failed: %w", err)
	}
	if notify {
		r.notifyContentWrite(ContentWrite{UUID: uuid, Path: path, Deleted: true})
	}
	return nil
}

// Marshal serializes an ADR to the canonical on-disk format. It is the
// exported entry point for tools that need to produce canonical files, such as
// the one-off corpus migration.
func Marshal(a *adr.ADR) ([]byte, error) {
	return marshalADR(a)
}

// marshalADR serializes an ADR to the canonical on-disk format defined by the
// ADR structure definition: YAML frontmatter with the fixed field order, a
// blank line, the single H1 title line, a blank line, and the body. When the
// ADR was parsed from a file, only the modeled frontmatter fields are
// rewritten in the original node tree, so comments, key order, unknown keys,
// scalar styles, BOM, and line endings survive. The frontmatter is encoded with
// two-space indentation and the date is left unquoted, so the serialized form
// is a fixed point: reading a canonical file and writing it unchanged
// reproduces the same bytes.
func marshalADR(a *adr.ADR) ([]byte, error) {
	if shape, ok := a.Shape(); ok && shape.Frontmatter != nil {
		return marshalPreserving(a)
	}

	var fmBuf bytes.Buffer
	enc := adrOps.newYAMLEncoder(&fmBuf)
	enc.SetIndent(2)
	fm := a.Frontmatter
	fm.Labels = adr.NormalizeLabels(fm.Labels)
	if err := enc.Encode(fm); err != nil {
		return nil, fmt.Errorf("marshal frontmatter: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("marshal frontmatter: %w", err)
	}
	fmBytes := quotedDateRe.ReplaceAll(fmBuf.Bytes(), []byte("date: $1"))
	return composeADR(a.Title, a.Body, fmBytes, "\n", false), nil
}
