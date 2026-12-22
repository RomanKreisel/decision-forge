package adr

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

// DiagnosticKind classifies a corpus entry the app saw but could not use.
type DiagnosticKind string

const (
	// DiagnosticUnparseable marks a file whose frontmatter or structure could
	// not be parsed. It is not listed, but it is reported instead of hidden.
	DiagnosticUnparseable DiagnosticKind = "unparseable"
	// DiagnosticSubdirectory marks a nested directory. Nested corpora are not
	// supported; the directory is reported and left untouched.
	DiagnosticSubdirectory DiagnosticKind = "subdirectory"
	// DiagnosticNonADRFile marks a Markdown file without an ADR identity (no
	// UUID). It is reported so the user can see why it is missing from the list.
	DiagnosticNonADRFile DiagnosticKind = "non-adr-file"
	// DiagnosticUnstable marks a file that kept changing while it was read.
	DiagnosticUnstable DiagnosticKind = "unstable-read"
	// DiagnosticSymlink marks a corpus entry that is a symbolic link or
	// Windows junction. The loader never follows links outside the ADR
	// directory.
	DiagnosticSymlink DiagnosticKind = "symlink"
	// DiagnosticTooLarge marks a file over the maximum size the loader reads.
	DiagnosticTooLarge DiagnosticKind = "file-too-large"
	// DiagnosticUppercaseExtension marks a Markdown file whose extension is not
	// the required lowercase .md. It is reported instead of silently skipped.
	DiagnosticUppercaseExtension DiagnosticKind = "uppercase-extension"
)

// Diagnostic describes one unusable corpus entry.
type Diagnostic struct {
	Path    string         `json:"path"`
	Kind    DiagnosticKind `json:"kind"`
	Message string         `json:"message"`
}

// maxADRFileBytes caps one ADR file read before parsing. ADRs are small
// Markdown documents; a huge or special file must not exhaust memory.
const maxADRFileBytes = 8 << 20

// readFileStableWithinRoot reads path and retries when the file changes between
// the stat before and after the read, rejecting links and non-regular files and
// bounding the read to maxADRFileBytes.
func readFileStableWithinRoot(root, path string) ([]byte, os.FileInfo, error) {
	data, info, err := adrOps.readFileStableWithinRoot(root, path, maxADRFileBytes)
	if err == nil {
		return data, info, nil
	}
	return nil, nil, err
}

// readFileStable is the relative-root form used by tests and helpers that
// already validated their parent directory.
func readFileStable(path string) ([]byte, os.FileInfo, error) {
	return readFileStableWithinRoot(filepath.Dir(path), path)
}

// readErrorDiagnostic classifies a stable-read failure for one corpus entry.
func readErrorDiagnostic(path string, err error) *Diagnostic {
	switch {
	case errors.Is(err, fsutil.ErrUnsafePath), errors.Is(err, fsutil.ErrFileNotRegular):
		return &Diagnostic{Path: path, Kind: DiagnosticSymlink, Message: err.Error()}
	case errors.Is(err, fsutil.ErrFileTooLarge):
		return &Diagnostic{Path: path, Kind: DiagnosticTooLarge, Message: err.Error()}
	case os.IsNotExist(err):
		return &Diagnostic{Path: path, Kind: DiagnosticUnstable, Message: "file disappeared while it was read"}
	default:
		return &Diagnostic{Path: path, Kind: DiagnosticUnstable, Message: err.Error()}
	}
}

func parseFileStable(path string) (*FSAdr, *Diagnostic) {
	data, _, err := readFileStable(path)
	if err != nil {
		return nil, readErrorDiagnostic(path, err)
	}
	parsed, err := ParseBytes(data)
	if err != nil {
		return nil, &Diagnostic{Path: path, Kind: DiagnosticUnparseable, Message: err.Error()}
	}
	return &FSAdr{ADR: *parsed, Path: path, data: data, etag: ComputeETag(data)}, nil
}

// LoadWithDiagnostics returns every parseable ADR plus a diagnostic for every
// entry that could not be used. The corpus stays usable while the problems are
// visible to the list API and to lint.
//
// The result doubles as a validated snapshot cache: every file is read again
// on each call so external edits (including same-size/same-mtime edits) are
// observed, but unchanged bytes reuse the parsed ADR and raw YAML tree instead
// of re-parsing the whole corpus. Every entry carries the exact bytes and ETag
// from the same stable read used to parse it.
func (r *FSAdrRepository) LoadWithDiagnostics() ([]*FSAdr, []Diagnostic, error) {
	r.snapshotMu.Lock()
	defer r.snapshotMu.Unlock()

	if err := adrOps.validateDirNotLinked(r.dir); err != nil {
		return nil, nil, fmt.Errorf("read org dir: %w", err)
	}
	entries, err := adrOps.readDirWithinRoot(r.dir, r.dir)
	if err != nil {
		return nil, nil, fmt.Errorf("read org dir: %w", err)
	}
	previous := make(map[string]*FSAdr)
	if r.snapshot != nil {
		for _, entry := range r.snapshot.entries {
			previous[entry.Path] = entry
		}
	}

	var adrs []*FSAdr
	var diagnostics []Diagnostic
	fingerprints := make(map[string]fileFingerprint)
	for _, entry := range entries {
		name := entry.Name()
		path := filepath.Join(r.dir, name)
		if entry.IsDir() {
			// Known derived directories are not nested corpora; only an
			// unexpected directory is worth a diagnostic.
			if strings.HasPrefix(name, ".") || strings.EqualFold(name, AttachmentsDirName) || strings.EqualFold(name, "templates") {
				continue
			}
			diagnostics = append(diagnostics, Diagnostic{
				Path:    path,
				Kind:    DiagnosticSubdirectory,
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
			diagnostics = append(diagnostics, Diagnostic{
				Path:    path,
				Kind:    DiagnosticUppercaseExtension,
				Message: "Markdown files must use the lowercase .md extension",
			})
			continue
		}

		data, info, readErr := readFileStableWithinRoot(r.dir, path)
		if readErr != nil {
			diagnostics = append(diagnostics, *readErrorDiagnostic(path, readErr))
			continue
		}
		var parsed *FSAdr
		if prev := previous[path]; prev != nil && prev.data != nil && bytes.Equal(prev.data, data) {
			reused := *prev
			reused.etag = ComputeETag(data)
			parsed = &reused
		} else {
			parsedADR, parseErr := ParseBytes(data)
			if parseErr != nil {
				diagnostics = append(diagnostics, Diagnostic{Path: path, Kind: DiagnosticUnparseable, Message: parseErr.Error()})
				continue
			}
			parsed = &FSAdr{ADR: *parsedADR, Path: path, data: data, etag: ComputeETag(data)}
		}
		fingerprints[path] = fileFingerprint{size: info.Size(), modTime: info.ModTime(), data: data}
		if strings.TrimSpace(parsed.Frontmatter.ID) == "" {
			// Keep the entry in the corpus so lint can report the missing id,
			// but name it in the diagnostics so the list API does not appear to
			// drop a file silently.
			diagnostics = append(diagnostics, Diagnostic{
				Path:    path,
				Kind:    DiagnosticNonADRFile,
				Message: "Markdown file has no ADR id in its frontmatter",
			})
		}
		adrs = append(adrs, parsed)
	}
	r.snapshot = &corpusSnapshot{entries: adrs, diagnostics: diagnostics, fingerprint: fingerprints}
	r.snapshotStat = nil
	corpusGeneration.Add(1)
	return append([]*FSAdr(nil), adrs...), append([]Diagnostic(nil), diagnostics...), nil
}

// Generation returns the number of completed corpus loads since start. The API
// exposes it so clients can tell a reloaded corpus from an unchanged one.
func (r *FSAdrRepository) Generation() int64 {
	return corpusGeneration.Load()
}

// mergeDiagnostics records the diagnostics of one load, deduplicated by path
// and kind, so the API can report skipped files alongside the list.
func (r *FSAdrRepository) mergeDiagnostics(ds []Diagnostic) {
	if len(ds) == 0 {
		return
	}
	r.diagMu.Lock()
	defer r.diagMu.Unlock()
	r.diagnostics = append(r.diagnostics, ds...)
}

// addDiagnostic records one write-time diagnostic, such as an unparseable file
// that a reference rewrite had to skip.
func (r *FSAdrRepository) addDiagnostic(d Diagnostic) {
	r.mergeDiagnostics([]Diagnostic{d})
}

// Diagnostics returns the diagnostics recorded since the repository was
// created, deduplicated by path and kind, newest last.
func (r *FSAdrRepository) Diagnostics() []Diagnostic {
	r.diagMu.Lock()
	defer r.diagMu.Unlock()
	seen := map[string]bool{}
	out := make([]Diagnostic, 0, len(r.diagnostics))
	for _, d := range r.diagnostics {
		key := d.Path + "\x00" + string(d.Kind)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, d)
	}
	return out
}

// corpusGeneration counts successful loads across the process. It is an
// observable freshness marker, not a cache version: every request still reads
// the files, and a per-request repository must not reset the counter.
var corpusGeneration atomic.Int64
