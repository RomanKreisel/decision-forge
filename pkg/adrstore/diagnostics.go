package adrstore

import (
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

// maxADRFileBytes caps one ADR file read before parsing. ADRs are small
// Markdown documents; a huge or special file must not exhaust memory.
const maxADRFileBytes = fsutil.MaxCorpusFileBytes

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
func readErrorDiagnostic(path string, err error) *adr.Diagnostic {
	switch {
	case errors.Is(err, fsutil.ErrUnsafePath), errors.Is(err, fsutil.ErrFileNotRegular):
		return &adr.Diagnostic{Path: path, Kind: adr.DiagnosticSymlink, Message: err.Error()}
	case errors.Is(err, fsutil.ErrFileTooLarge):
		return &adr.Diagnostic{Path: path, Kind: adr.DiagnosticTooLarge, Message: err.Error()}
	case os.IsNotExist(err):
		return &adr.Diagnostic{Path: path, Kind: adr.DiagnosticUnstable, Message: "file disappeared while it was read"}
	default:
		return &adr.Diagnostic{Path: path, Kind: adr.DiagnosticUnstable, Message: err.Error()}
	}
}

func parseFileStable(path string) (*FSAdr, *adr.Diagnostic) {
	data, _, err := readFileStable(path)
	if err != nil {
		return nil, readErrorDiagnostic(path, err)
	}
	parsed, err := adr.ParseBytes(data)
	if err != nil {
		return nil, &adr.Diagnostic{Path: path, Kind: adr.DiagnosticUnparseable, Message: err.Error()}
	}
	return &FSAdr{ADR: *parsed, Path: path, data: data, etag: adr.ComputeETag(data)}, nil
}

// LoadWithDiagnostics returns every parseable ADR's cached metadata plus a
// diagnostic for every entry that could not be used. The corpus stays usable
// while the problems are visible to the list API and to lint.
//
// Cache hits are map lookups over the immutable metadata snapshot: no
// directory walk and no file read. Bodies are not retained; GetByUUID reads
// one file and LoadFullWithDiagnostics scans bodies when a caller explicitly
// needs them (lint, export, keyword search, reference rewriting).
func (r *FSAdrRepository) LoadWithDiagnostics() ([]*FSAdr, []adr.Diagnostic, error) {
	snap, err := r.snapshotView()
	if err != nil {
		return nil, nil, err
	}
	return snap.copyEntries(), snap.copyDiagnostics(), nil
}

// Generation returns the number of completed corpus loads since start. The API
// exposes it so clients can tell a reloaded corpus from an unchanged one.
func (r *FSAdrRepository) Generation() int64 {
	return corpusGeneration.Load()
}

// mergeDiagnostics records the diagnostics of one load, deduplicated by path
// and kind, so the API can report skipped files alongside the list.
func (r *FSAdrRepository) mergeDiagnostics(ds []adr.Diagnostic) {
	if len(ds) == 0 {
		return
	}
	r.diagMu.Lock()
	defer r.diagMu.Unlock()
	r.diagnostics = append(r.diagnostics, ds...)
}

// addDiagnostic records one write-time diagnostic, such as an unparseable file
// that a reference rewrite had to skip.
func (r *FSAdrRepository) addDiagnostic(d adr.Diagnostic) {
	r.mergeDiagnostics([]adr.Diagnostic{d})
}

// Diagnostics returns the diagnostics recorded since the repository was
// created, deduplicated by path and kind, newest last.
func (r *FSAdrRepository) Diagnostics() []adr.Diagnostic {
	r.diagMu.Lock()
	defer r.diagMu.Unlock()
	seen := map[string]bool{}
	out := make([]adr.Diagnostic, 0, len(r.diagnostics))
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

// corpusGeneration counts successful corpus reloads and patches across the
// process. It is an observable freshness marker for clients and derived caches.
var corpusGeneration atomic.Int64
