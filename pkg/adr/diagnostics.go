package adr

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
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
)

// Diagnostic describes one unusable corpus entry.
type Diagnostic struct {
	Path    string         `json:"path"`
	Kind    DiagnosticKind `json:"kind"`
	Message string         `json:"message"`
}

// stableReadAttempts and stableReadDelay bound the stat-read-stat retry that
// keeps a half-written external file from being classified as unparseable.
const (
	stableReadAttempts = 3
	stableReadDelay    = 20 * time.Millisecond
)

// readFileStable reads path and retries when the file changes between the
// stat before and after the read. It returns the bytes plus the file info of
// the stable read.
func readFileStable(path string) ([]byte, os.FileInfo, error) {
	var lastErr error
	for attempt := 0; attempt < stableReadAttempts; attempt++ {
		before, err := os.Stat(path)
		if err != nil {
			return nil, nil, err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			lastErr = err
			time.Sleep(stableReadDelay)
			continue
		}
		after, err := os.Stat(path)
		if err != nil {
			lastErr = err
			time.Sleep(stableReadDelay)
			continue
		}
		if before.Size() == after.Size() && before.ModTime().Equal(after.ModTime()) {
			return data, after, nil
		}
		lastErr = fmt.Errorf("file changed while it was read")
		time.Sleep(stableReadDelay)
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("file did not settle")
	}
	return nil, nil, lastErr
}

// parseFileStable parses one file after a stable read. A read that never
// settles is reported as an unstable diagnostic rather than as a parse error.
func parseFileStable(path string) (*FSAdr, *Diagnostic) {
	data, _, err := readFileStable(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, &Diagnostic{Path: path, Kind: DiagnosticUnstable, Message: "file disappeared while it was read"}
		}
		return nil, &Diagnostic{Path: path, Kind: DiagnosticUnstable, Message: err.Error()}
	}
	parsed, err := ParseBytes(data)
	if err != nil {
		return nil, &Diagnostic{Path: path, Kind: DiagnosticUnparseable, Message: err.Error()}
	}
	return &FSAdr{ADR: *parsed, Path: path}, nil
}

// LoadWithDiagnostics returns every parseable ADR plus a diagnostic for every
// entry that could not be used. The corpus stays usable while the problems are
// visible to the list API and to lint.
func (r *FSAdrRepository) LoadWithDiagnostics() ([]*FSAdr, []Diagnostic, error) {
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		return nil, nil, fmt.Errorf("read org dir: %w", err)
	}

	var adrs []*FSAdr
	var diagnostics []Diagnostic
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
		if !strings.HasSuffix(name, ".md") {
			continue
		}
		if strings.EqualFold(name, "README.md") {
			continue
		}

		parsed, diagnostic := parseFileStable(path)
		if diagnostic != nil {
			diagnostics = append(diagnostics, *diagnostic)
			continue
		}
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
	corpusGeneration.Add(1)
	return adrs, diagnostics, nil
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
