package adr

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

	"github.com/romankreisel/decision-forge/pkg/adr/bodylinks"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
	"gopkg.in/yaml.v3"
)

// ErrIDImmutable is returned when an Update attempts to change the ADR's UUID.
var ErrIDImmutable = fmt.Errorf("ADR id is immutable")

// ErrUnresolvedBodyLink is returned when a write would persist an adr:// body
// link that cannot be mapped to a relative on-disk path. Stored Markdown must
// keep working in plain editors, so the write fails instead of storing a
// non-functional reference.
var ErrUnresolvedBodyLink = errors.New("body contains an adr:// link that cannot be stored on disk")

// ErrUnresolvedSupersededBy is returned when supersededBy cannot be mapped to
// a relative filename in the current corpus.
var ErrUnresolvedSupersededBy = errors.New("supersededBy cannot be stored as a relative filename")

// ErrNotFound is returned when an ADR with the given UUID cannot be found.
var ErrNotFound = errors.New("ADR not found")

// StateDirName is the project state directory DecisionForge owns.
const StateDirName = ".decision-forge"

// AttachmentsDirName is the attachment directory below the ADR directory.
const AttachmentsDirName = "attachments"

// ErrPreconditionRequired is returned when a mutating call omits the If-Match
// ETag. The API maps it to 428.
var ErrPreconditionRequired = errors.New("If-Match header is required for this operation")

// ErrAlreadyExists is returned when creating an ADR whose filename already
// exists.
var ErrAlreadyExists = errors.New("ADR already exists")

var _ AdrRepository = (*FSAdrRepository)(nil)
var _ FSAdrOps = (*FSAdrRepository)(nil)

var adrFileRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*_[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.md$`)

// quotedDateRe matches the date line emitted by the YAML encoder. yaml.v3
// quotes the string value because it looks like a timestamp; the canonical ADR
// format writes the date bare, so the quotes are removed after encoding.
var quotedDateRe = regexp.MustCompile(`(?m)^date: "(\d{4}-\d{2}-\d{2})"$`)

var collapseRe = regexp.MustCompile(`-+`)

// FSAdr is an ADR together with the filesystem path and the exact stable-read
// bytes/hash it was parsed from. The bytes and ETag are captured in the same
// read as the parsed document so a caller can never receive an old
// representation paired with a later file's ETag.
type FSAdr struct {
	ADR
	Path string
	data []byte
	etag ETag
}

// FSAdrRepository is a filesystem-backed AdrRepository that reads and writes
// ADR files within an ADR directory.
type FSAdrRepository struct {
	dir             string
	bodyLinkAdapter BodyLinkAdapter

	diagMu      sync.Mutex
	diagnostics []Diagnostic

	obsMu      sync.Mutex
	observer   ContentWriteObserver
	suppressed int

	snapshotMu   sync.Mutex
	snapshot     *corpusSnapshot
	snapshotStat map[string][]byte
}

// corpusSnapshot is the validated in-memory view of the corpus. It is a cache,
// never a source of truth: every reuse compares the filesystem fingerprint
// (path, size, modtime and content) and falls back to a full read when unsure.
type corpusSnapshot struct {
	entries     []*FSAdr
	diagnostics []Diagnostic
	fingerprint map[string]fileFingerprint
}

type fileFingerprint struct {
	size    int64
	modTime time.Time
	data    []byte
}

// Invalidate discards the cached corpus view so the next load reads the
// filesystem again. Callers notify this method after watcher hints or config
// changes; the loader itself also revalidates every use.
func (r *FSAdrRepository) Invalidate() {
	r.snapshotMu.Lock()
	r.snapshot = nil
	r.snapshotStat = nil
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

// WithContentWritesSuppressed runs fn without notifying the observer. Undo
// uses it so its own writes are not mistaken for external edits.
func (r *FSAdrRepository) WithContentWritesSuppressed(fn func() error) error {
	r.obsMu.Lock()
	r.suppressed++
	r.obsMu.Unlock()
	defer func() {
		r.obsMu.Lock()
		r.suppressed--
		r.obsMu.Unlock()
	}()
	return fn()
}

func (r *FSAdrRepository) notifyContentWrite(event ContentWrite) {
	r.obsMu.Lock()
	observer := r.observer
	suppressed := r.suppressed > 0
	r.obsMu.Unlock()
	if observer == nil || suppressed {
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
func (r *FSAdrRepository) bodyLookup(override *ADR) (SlugLookup, error) {
	entries, err := r.load()
	if err != nil {
		return nil, err
	}
	adrs := make([]*ADR, len(entries))
	for i := range entries {
		adrs[i] = &entries[i].ADR
	}
	lookup := NewSlugLookup(adrs)
	lookup.Add(override)
	return lookup, nil
}

// normalizeReferences rewrites body links and supersededBy to their relative
// on-disk forms so every writer (CLI, API, future AI tools) stores text that
// works when the file is opened directly in any Markdown viewer.
func (r *FSAdrRepository) normalizeReferences(a *ADR) error {
	lookup, err := r.bodyLookup(a)
	if err != nil {
		return fmt.Errorf("load corpus for reference normalization: %w", err)
	}
	if r.bodyLinkAdapter != nil {
		a.Body = r.bodyLinkAdapter.Relativize(a.Body, lookup)

		// The stored form must stay readable outside the tool. Any adr:// link
		// that could not be mapped (unknown UUID, malformed reference) would be
		// a dead link in a plain Markdown viewer, so reject the write.
		var unresolved []string
		bodylinks.Scan(a.Body, func(m bodylinks.LinkMatch) {
			if strings.HasPrefix(strings.ToLower(m.Destination), "adr://") {
				unresolved = append(unresolved, m.Destination)
			}
		})
		if len(unresolved) > 0 {
			return fmt.Errorf("%w: %s", ErrUnresolvedBodyLink, strings.Join(unresolved, ", "))
		}
	}

	if strings.TrimSpace(a.Frontmatter.SupersededBy) != "" {
		normalized, ok := RelativizeSupersededBy(a.Frontmatter.SupersededBy, lookup)
		if !ok {
			return fmt.Errorf("%w: %q", ErrUnresolvedSupersededBy, a.Frontmatter.SupersededBy)
		}
		a.Frontmatter.SupersededBy = normalized
	}
	return nil
}

func (r *FSAdrRepository) load() ([]*FSAdr, error) {
	entries, _, err := r.LoadWithDiagnostics()
	if err != nil {
		return nil, err
	}
	return entries, nil
}

// All returns every ADR in the repository by loading and parsing each file.
func (r *FSAdrRepository) All() ([]*ADR, error) {
	entries, err := r.load()
	if err != nil {
		return nil, err
	}
	adrs := make([]*ADR, len(entries))
	for i := range entries {
		adrs[i] = &entries[i].ADR
	}
	return adrs, nil
}

// AllWithPaths returns every ADR paired with its on-disk path.
func (r *FSAdrRepository) AllWithPaths() ([]*FSAdr, error) {
	return r.load()
}

// findByUUID returns the raw data, parsed ADR, and on-disk path for the given
// UUID. A corpus with more than one file claiming the UUID is an error, not a
// coin flip.
func (r *FSAdrRepository) findByUUID(uuid string) (data []byte, adr *ADR, path string, err error) {
	entries, err := r.AllWithPaths()
	if err != nil {
		return nil, nil, "", err
	}
	paths := ambiguousPaths(entries, uuid)
	if len(paths) > 1 {
		return nil, nil, "", &ErrAmbiguousID{UUID: uuid, Paths: paths}
	}
	if len(paths) == 0 {
		return nil, nil, "", fmt.Errorf("ADR with UUID %q not found (parsed ADR files: %s): %w", uuid, parsedIDs(entries), ErrNotFound)
	}
	entry := entryAt(entries, paths[0])
	if entry == nil {
		return nil, nil, "", fmt.Errorf("ADR with UUID %q not found: %w", uuid, ErrNotFound)
	}
	if entry.data == nil {
		read, _, readErr := readFileStableWithinRoot(r.dir, entry.Path)
		if readErr != nil {
			return nil, nil, "", fmt.Errorf("read ADR file %s: %w", filepath.Base(entry.Path), readErr)
		}
		entry.data = read
		entry.etag = ComputeETag(read)
	}
	// The parsed ADR, raw bytes and ETag all come from the same stable read.
	return entry.data, &entry.ADR, entry.Path, nil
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
func computeFileETag(path string) (ETag, error) {
	data, err := fsutil.ReadFileWithinRoot(filepath.Dir(path), path)
	if err != nil {
		return "", err
	}
	return ComputeETag(data), nil
}

// GetByUUID returns the ADR with the given UUID along with a content hash ETag.
func (r *FSAdrRepository) GetByUUID(uuid string) (*ADR, ETag, error) {
	data, adr, _, err := r.findByUUID(uuid)
	if err != nil {
		return nil, "", err
	}
	return adr, ComputeETag(data), nil
}

// CanonicalFilename returns the canonical on-disk filename of an ADR: the
// kebab-case title followed by the UUID. It is the single source of the naming
// convention used by Create, Update, and tooling that must predict a write
// path (proposal diffs, revert journal).
func CanonicalFilename(a *ADR) string {
	return toKebab(a.Title) + "_" + a.Frontmatter.ID + ".md"
}

// Create writes a new ADR file named from its kebab-cased title and UUID.
//
// Identity is enforced before any bytes are written: a second file with the
// same UUID or the same title is rejected as a conflict, because a duplicate
// would make Get/Update target an arbitrary copy. The file itself is created
// with an exclusive link, so two racing creates cannot both succeed.
func (r *FSAdrRepository) Create(a *ADR) (*ADR, error) {
	lock := r.projectLock()
	lock.Lock()
	defer lock.Unlock()

	// A create is a fresh document: the template's comments and placeholders
	// are not content to preserve, so the canonical serializer owns the output.
	a.raw = nil
	a.Frontmatter.ID = strings.TrimSpace(a.Frontmatter.ID)
	if !isCanonicalUUIDv4(a.Frontmatter.ID) {
		return nil, fmt.Errorf("ADR id %q must be a canonical lowercase hyphenated UUID v4", a.Frontmatter.ID)
	}

	kebab := toKebab(a.Title)
	if kebab == "" {
		return nil, fmt.Errorf("title produces empty kebab-case name")
	}
	filename := CanonicalFilename(a)
	path := filepath.Join(r.dir, filename)

	entries, _, err := r.LoadWithDiagnostics()
	if err != nil {
		return nil, err
	}
	if err := EnsureWritableCorpus(entries); err != nil {
		return nil, err
	}
	if uuidPaths, titlePaths := findDuplicates(entries, a.Frontmatter.ID, a.Title, ""); len(uuidPaths) > 0 || len(titlePaths) > 0 {
		if len(uuidPaths) > 0 {
			return nil, &ErrDuplicateIdentity{Kind: "uuid", Value: a.Frontmatter.ID, Paths: uuidPaths}
		}
		return nil, &ErrDuplicateIdentity{Kind: "title", Value: a.Title, Paths: titlePaths}
	}

	if err := r.normalizeReferences(a); err != nil {
		return nil, err
	}
	writeContent, err := marshalADR(a)
	if err != nil {
		return nil, err
	}

	if err := fsutil.WriteFileExclusiveWithinRoot(r.dir, path, writeContent, 0o644); err != nil {
		if err == os.ErrExist {
			return nil, fmt.Errorf("ADR file already exists: %s: %w", filename, ErrAlreadyExists)
		}
		return nil, fmt.Errorf("write ADR file: %w", err)
	}
	r.notifyContentWrite(ContentWrite{UUID: a.Frontmatter.ID, Path: path, NewContent: string(writeContent)})

	return a, nil
}

// Restore rewrites an existing ADR from recorded undo bytes. The bytes are the
// exact pre-image journaled before the change, so the write deliberately does
// not re-normalize references or re-run the corpus-wide title rule: a batch
// revert may restore the reference target in the same operation. The ETag guard
// is the same compare-and-swap contract as Update, so an external edit still
// refuses the restore.
func (r *FSAdrRepository) Restore(uuid string, content []byte, ifMatch ETag) (ETag, error) {
	lock := r.projectLock()
	lock.Lock()
	defer lock.Unlock()

	if ifMatch == "" {
		return "", ErrPreconditionRequired
	}
	parsed, err := ParseBytes(content)
	if err != nil {
		return "", fmt.Errorf("parse ADR for undo: %w", err)
	}
	if !strings.EqualFold(parsed.Frontmatter.ID, uuid) {
		return "", fmt.Errorf("restore ADR %s: content belongs to %s", uuid, parsed.Frontmatter.ID)
	}

	entries, diagnostics, err := r.LoadWithDiagnostics()
	if err != nil {
		return "", err
	}
	r.mergeDiagnostics(diagnostics)
	paths := ambiguousPaths(entries, uuid)
	if len(paths) > 1 {
		return "", &ErrAmbiguousID{UUID: uuid, Paths: paths}
	}
	if len(paths) == 0 {
		return "", fmt.Errorf("ADR with UUID %q not found: %w", uuid, ErrNotFound)
	}
	path := paths[0]
	if err := r.replaceChecked(path, ifMatch, content); err != nil {
		return "", err
	}
	r.notifyContentWrite(ContentWrite{UUID: parsed.Frontmatter.ID, Path: path, NewContent: string(content)})
	return ComputeETag(content), nil
}

// Recreate writes a deleted ADR back from its recorded undo bytes. It keeps the
// recorded filename when that is a valid ADR filename for the same UUID and
// otherwise falls back to the canonical title filename. It refuses an existing
// UUID or an occupied path, so a restore can never overwrite a different file,
// but it does not enforce the corpus-wide title rule: a later title change may
// still be pending in the same batch, and the caller validates the resulting
// corpus as a whole.
func (r *FSAdrRepository) Recreate(uuid, recordedPath string, content []byte) (ETag, error) {
	lock := r.projectLock()
	lock.Lock()
	defer lock.Unlock()

	parsed, err := ParseBytes(content)
	if err != nil {
		return "", fmt.Errorf("parse ADR for undo: %w", err)
	}
	if !strings.EqualFold(parsed.Frontmatter.ID, uuid) {
		return "", fmt.Errorf("restore ADR %s: content belongs to %s", uuid, parsed.Frontmatter.ID)
	}

	entries, diagnostics, err := r.LoadWithDiagnostics()
	if err != nil {
		return "", err
	}
	r.mergeDiagnostics(diagnostics)
	if paths := ambiguousPaths(entries, uuid); len(paths) > 0 {
		return "", &ErrDuplicateIdentity{Kind: "uuid", Value: uuid, Paths: []string{filepath.Base(paths[0])}}
	}
	path, err := r.RestorePath(recordedPath, parsed)
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if entry.Path == path {
			return "", &ErrDuplicateIdentity{Kind: "uuid", Value: parsed.Frontmatter.ID, Paths: []string{filepath.Base(path)}}
		}
	}
	if err := fsutil.WriteFileExclusiveWithinRoot(r.dir, path, content, 0o644); err != nil {
		if err == os.ErrExist {
			return "", fmt.Errorf("ADR file already exists: %s: %w", filepath.Base(path), ErrAlreadyExists)
		}
		return "", fmt.Errorf("write ADR file: %w", err)
	}
	r.notifyContentWrite(ContentWrite{UUID: parsed.Frontmatter.ID, Path: path, NewContent: string(content)})
	return ComputeETag(content), nil
}

// RestorePath returns the on-disk path a delete undo writes for parsed. The
// recorded filename wins when it is a valid ADR filename for the same UUID; a
// stale title slug is legal and preserved. Anything else falls back to the
// canonical filename derived from the restored title.
func (r *FSAdrRepository) RestorePath(recordedPath string, parsed *ADR) (string, error) {
	base := filepath.Base(recordedPath)
	if ref, ok := ParseAdrFilename(base); ok && strings.EqualFold(ref.UUID, parsed.Frontmatter.ID) {
		return filepath.Join(r.dir, base), nil
	}
	filename := CanonicalFilename(parsed)
	if err := validateFilename(filename); err != nil {
		return "", err
	}
	return filepath.Join(r.dir, filename), nil
}

// ResolveByUUIDPrefix returns the single ADR in the repository whose UUID starts
// with prefix, or an error if there is no match or the prefix is ambiguous.
func (r *FSAdrRepository) ResolveByUUIDPrefix(prefix string) (*ADR, error) {
	adrs, err := r.All()
	if err != nil {
		return nil, fmt.Errorf("list ADRs: %w", err)
	}

	prefixLower := strings.ToLower(prefix)
	var matches []*ADR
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

// FilePath returns the absolute path of the ADR with the given UUID.
func (r *FSAdrRepository) FilePath(uuid string) (string, error) {
	_, _, path, err := r.findByUUID(uuid)
	if err != nil {
		return "", err
	}
	return path, nil
}

// Filename returns the base filename of the ADR with the given UUID.
func (r *FSAdrRepository) Filename(uuid string) (string, error) {
	p, err := r.FilePath(uuid)
	if err != nil {
		return "", err
	}
	return filepath.Base(p), nil
}

// ValidateFilename reports whether filename follows the ADR naming convention.
func (r *FSAdrRepository) ValidateFilename(filename string) error {
	return validateFilename(filename)
}

// ValidateFilenameConsistency reports mismatches between an ADR's filename and
// its frontmatter UUID and title.
func (r *FSAdrRepository) ValidateFilenameConsistency(a *FSAdr) []Finding {
	return filenameConsistencyFindings(a)
}

// filenameConsistencyFindings is the single implementation of the per-file
// filename checks, shared by lint, the writable-corpus guard, and the fixer.
func filenameConsistencyFindings(a *FSAdr) []Finding {
	var findings []Finding
	filename := filepath.Base(a.Path)

	if err := validateFilename(filename); err != nil {
		findings = append(findings, Finding{Severity: SeverityError, Code: "filenameConvention", Field: "filename", Message: err.Error()})
	}

	base := strings.TrimSuffix(filename, ".md")
	slug, fileUUID, hasSeparator := strings.CutLast(base, "_")

	if a.Frontmatter.ID != "" && hasSeparator {
		if fileUUID != a.Frontmatter.ID {
			findings = append(findings, Finding{Severity: SeverityError, Code: "filenameUuidMismatch", Field: "filename", Message: fmt.Sprintf("filename UUID %q does not match frontmatter id %q", fileUUID, a.Frontmatter.ID)})
		}
	}

	if a.Title != "" && hasSeparator {
		fileKebab := slug
		expectedKebab := toKebab(a.Title)
		if fileKebab != expectedKebab {
			findings = append(findings, Finding{Severity: SeverityError, Code: "filenameTitleMismatch", Field: "filename", Message: fmt.Sprintf("filename title portion %q does not match kebab-case of title %q", fileKebab, expectedKebab)})
		}
	}

	return findings
}

func parseFile(path string) (*FSAdr, error) {
	return parseFileWithinRoot(filepath.Dir(path), path)
}

func parseFileWithinRoot(root, path string) (*FSAdr, error) {
	data, err := fsutil.ReadFileWithinRoot(root, path)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	a, err := ParseBytes(data)
	if err != nil {
		return nil, err
	}
	return &FSAdr{ADR: *a, Path: path}, nil
}

func validateFilename(filename string) error {
	if !adrFileRe.MatchString(filename) {
		return fmt.Errorf("filename %q does not match ADR convention (<kebab-case-title>_<uuid>.md)", filename)
	}
	return nil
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
func (r *FSAdrRepository) Update(uuid string, updated *ADR, ifMatch ETag) (*ADR, ETag, error) {
	lock := r.projectLock()
	lock.Lock()
	defer lock.Unlock()

	if updated.Frontmatter.ID != uuid {
		return nil, "", ErrIDImmutable
	}
	if ifMatch == "" {
		return nil, "", ErrPreconditionRequired
	}

	entries, diagnostics, err := r.LoadWithDiagnostics()
	if err != nil {
		return nil, "", err
	}
	r.mergeDiagnostics(diagnostics)

	if err := EnsureWritableCorpus(entries); err != nil {
		return nil, "", err
	}

	paths := ambiguousPaths(entries, uuid)
	if len(paths) > 1 {
		return nil, "", &ErrAmbiguousID{UUID: uuid, Paths: paths}
	}
	if len(paths) == 0 {
		return nil, "", fmt.Errorf("ADR with UUID %q not found: %w", uuid, ErrNotFound)
	}
	current := entryAt(entries, paths[0])
	if current == nil {
		return nil, "", fmt.Errorf("ADR with UUID %q not found: %w", uuid, ErrNotFound)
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
		current.etag = ComputeETag(read)
	}
	if ComputeETag(currentData) != ifMatch {
		return nil, "", &ConflictError{UUID: uuid}
	}

	// Carry the parsed frontmatter tree of the current file into the write, so
	// comments, unknown keys, key order, scalar styles, BOM, and line endings
	// survive even though the caller built a fresh ADR value.
	updated.raw = current.raw

	if toKebab(updated.Title) == "" {
		return nil, "", fmt.Errorf("title produces empty kebab-case name")
	}

	if _, titlePaths := findDuplicates(entries, "", updated.Title, current.Path); len(titlePaths) > 0 {
		return nil, "", &ErrDuplicateIdentity{Kind: "title", Value: updated.Title, Paths: titlePaths}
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

	// Post-check: the write must leave exactly one file with this UUID and no
	// duplicate title. A second file can only come from an external writer, so
	// it is reported rather than deleted.
	entries, diagnostics, err = r.LoadWithDiagnostics()
	if err != nil {
		return nil, "", err
	}
	r.mergeDiagnostics(diagnostics)
	if paths := ambiguousPaths(entries, updated.Frontmatter.ID); len(paths) > 1 {
		return nil, "", &ErrDuplicateIdentity{Kind: "uuid", Value: updated.Frontmatter.ID, Paths: paths}
	}
	if _, titlePaths := findDuplicates(entries, updated.Frontmatter.ID, updated.Title, ""); len(titlePaths) > 1 {
		return nil, "", &ErrDuplicateIdentity{Kind: "title", Value: updated.Title, Paths: titlePaths}
	}

	r.notifyContentWrite(ContentWrite{UUID: updated.Frontmatter.ID, Path: current.Path, NewContent: string(writeContent)})
	return updated, ComputeETag(writeContent), nil
}

// renameFile renames one ADR to its canonical filename and rewrites every
// reference to it. It is the fixer's rename primitive (Update never renames).
// The compensating sequence is unchanged: until the old file is removed, every
// failure deletes the new file again; after that point a reference-rewrite
// failure returns *PartialRenameError naming the applied filename.
func (r *FSAdrRepository) renameFile(current *FSAdr, updated *ADR, ifMatch ETag, newFilename string) ([]string, error) {
	newPath := filepath.Join(r.dir, newFilename)
	if newPath == current.Path {
		return nil, fmt.Errorf("rename target equals source")
	}
	if info, statErr := fsutil.StatWithinRoot(r.dir, newPath); statErr == nil {
		_ = info
		return nil, &ErrDuplicateIdentity{Kind: "title", Value: updated.Title, Paths: []string{newFilename}}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return nil, fmt.Errorf("stat rename target: %w", statErr)
	}

	writeContent, err := marshalADR(updated)
	if err != nil {
		return nil, fmt.Errorf("marshal renamed ADR: %w", err)
	}

	if err := fsutil.WriteFileAtomicWithinRoot(r.dir, newPath, writeContent, 0o644); err != nil {
		return nil, fmt.Errorf("write new ADR file: %w", err)
	}

	// Until the old file is gone, every failure is fully compensated by
	// deleting the new file again: the corpus returns to its previous state.
	compensate := func(err error) ([]string, error) {
		_ = fsutil.RemoveWithinRoot(r.dir, newPath)
		return nil, err
	}

	// Verify the new file parses back before removing the old one, so a
	// serialization defect cannot destroy the only copy of the ADR.
	if _, err := parseFileWithinRoot(r.dir, newPath); err != nil {
		return compensate(fmt.Errorf("verify new ADR file: %w", err))
	}

	if err := r.removeSidecars(current.Path); err != nil {
		return compensate(err)
	}

	// Last content check before the destructive step: the caller's ETag must
	// still describe the old file.
	if err := checkUnchangedWithinRoot(r.dir, current.Path, ifMatch); err != nil {
		return compensate(err)
	}
	if err := fsutil.RemoveWithinRoot(r.dir, current.Path); err != nil {
		return compensate(fmt.Errorf("remove old ADR file: %w", err))
	}

	// From here the rename is applied. A reference rewrite can still fail on a
	// concurrent edit; the operation then reports which state was left behind
	// instead of pretending nothing happened.
	rewritten, err := rewriteReferences(r.dir, updated.Frontmatter.ID, filepath.Base(current.Path), newFilename, r.addDiagnostic)
	if err != nil {
		return rewritten, &PartialRenameError{UUID: updated.Frontmatter.ID, NewFilename: newFilename, Err: fmt.Errorf("rewrite references: %w", err)}
	}

	return rewritten, nil
}

// replaceChecked re-reads path, compares its hash with expected, and only then
// replaces it atomically. The re-read closes the window between the caller's
// check and the write; the remaining gap before the rename is the documented
// limit of CAS without locks.
func (r *FSAdrRepository) replaceChecked(path string, expected ETag, content []byte) error {
	if err := checkUnchangedWithinRoot(r.dir, path, expected); err != nil {
		return err
	}
	if err := fsutil.WriteFileAtomicWithinRoot(r.dir, path, content, 0o644); err != nil {
		return fmt.Errorf("write ADR file: %w", err)
	}
	return nil
}

// checkUnchanged reads path and returns *ConflictError when its hash differs
// from expected.
func checkUnchanged(path string, expected ETag) error {
	return checkUnchangedWithinRoot(filepath.Dir(path), path, expected)
}

// checkUnchangedWithinRoot re-validates path inside root immediately before a
// compare-and-swap write or remove.
func checkUnchangedWithinRoot(root, path string, expected ETag) error {
	data, err := fsutil.ReadFileWithinRoot(root, path)
	if err != nil {
		return fmt.Errorf("read ADR file %s: %w", filepath.Base(path), err)
	}
	if ComputeETag(data) != expected {
		return &ConflictError{UUID: filepath.Base(path)}
	}
	return nil
}

// removeSidecars drops the derived embedding and summary caches of a file.
func (r *FSAdrRepository) removeSidecars(path string) error {
	if err := RemoveEmbeddingCacheSidecars(path); err != nil {
		return fmt.Errorf("remove old ADR embedding caches: %w", err)
	}
	if err := RemoveSummaryCacheSidecars(path); err != nil {
		return fmt.Errorf("remove old ADR summary caches: %w", err)
	}
	return nil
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

	data, err := fsutil.ReadFileWithinRoot(r.dir, path)
	if err != nil {
		return fmt.Errorf("read ADR file for normalization: %w", err)
	}
	base := ComputeETag(data)
	a, err := ParseBytes(data)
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
	return nil
}

// Delete removes the ADR file for the given UUID after checking the If-Match
// ETag for optimistic locking. The hash is re-read immediately before the
// removal.
func (r *FSAdrRepository) Delete(uuid string, ifMatch ETag) error {
	lock := r.projectLock()
	lock.Lock()
	defer lock.Unlock()

	if ifMatch == "" {
		return ErrPreconditionRequired
	}

	entries, diagnostics, err := r.LoadWithDiagnostics()
	if err != nil {
		return err
	}
	r.mergeDiagnostics(diagnostics)

	paths := ambiguousPaths(entries, uuid)
	if len(paths) > 1 {
		return &ErrAmbiguousID{UUID: uuid, Paths: paths}
	}
	if len(paths) == 0 {
		return fmt.Errorf("ADR with UUID %q not found: %w", uuid, ErrNotFound)
	}
	path := paths[0]
	if err := checkUnchangedWithinRoot(r.dir, path, ifMatch); err != nil {
		return err
	}
	if err := r.removeSidecars(path); err != nil {
		return err
	}
	if err := checkUnchangedWithinRoot(r.dir, path, ifMatch); err != nil {
		return err
	}
	if err := fsutil.RemoveWithinRoot(r.dir, path); err != nil {
		return err
	}
	if err := NewAttachmentStore(r.dir, 0).DeleteAll(uuid); err != nil {
		return fmt.Errorf("ADR deleted but attachment cleanup failed: %w", err)
	}
	r.notifyContentWrite(ContentWrite{UUID: uuid, Path: path, Deleted: true})
	return nil
}

// Marshal serializes an ADR to the canonical on-disk format. It is the
// exported entry point for tools that need to produce canonical files, such as
// the one-off corpus migration.
func Marshal(a *ADR) ([]byte, error) {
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
func marshalADR(a *ADR) ([]byte, error) {
	if a.raw != nil && a.raw.frontmatter != nil {
		return marshalPreserving(a)
	}

	var fmBuf bytes.Buffer
	enc := yaml.NewEncoder(&fmBuf)
	enc.SetIndent(2)
	fm := a.Frontmatter
	fm.Labels = normalizeLabels(fm.Labels)
	if err := enc.Encode(fm); err != nil {
		return nil, fmt.Errorf("marshal frontmatter: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("marshal frontmatter: %w", err)
	}
	fmBytes := quotedDateRe.ReplaceAll(fmBuf.Bytes(), []byte("date: $1"))
	return composeADR(a.Title, a.Body, fmBytes, "\n", false), nil
}

func toKebab(title string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(title) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
		} else {
			sb.WriteRune('-')
		}
	}
	result := sb.String()
	result = collapseRe.ReplaceAllString(result, "-")
	result = strings.Trim(result, "-")
	return result
}
