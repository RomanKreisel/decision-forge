package adr

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adr/bodylinks"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

// FixOptions scopes the fixer. UUIDs limits the rename step to the given
// ADRs; empty means the whole corpus. The reference pass always runs over the
// whole ADR directory because any file may link to a renamed target.
type FixOptions struct {
	UUIDs []string
}

// RenamedFile is one filename the fixer changed.
type RenamedFile struct {
	UUID string `json:"uuid"`
	From string `json:"from"`
	To   string `json:"to"`
}

// RemainingFinding is one finding that is still present after the fix.
type RemainingFinding struct {
	Path string `json:"path"`
	Finding
}

// FixReport describes what the fixer did and what it could not fix.
type FixReport struct {
	Renamed             []RenamedFile      `json:"renamed"`
	ReferencesRewritten []string           `json:"referencesRewritten"`
	Remaining           []RemainingFinding `json:"remaining"`
}

// Empty reports whether the fixer changed nothing.
func (r FixReport) Empty() bool {
	return len(r.Renamed) == 0 && len(r.ReferencesRewritten) == 0
}

// Fix kinds reported by ClassifyFix.
const (
	FixRenameTitle  = "rename-title"
	FixReference    = "reference"
	FixSupersededBy = "superseded-by"
	FixBodyLink     = "body-link"
)

// ClassifyFix is the single classifier behind every Fix count and control. idx
// is the corpus file index (reserved for resolution-aware rules); the current
// fixer rewrites filenames and UUID-driven references, so classification is by
// finding code and field.
func ClassifyFix(idx int, f Finding) (bool, string) {
	_ = idx
	switch f.Code {
	case "filenameTitleMismatch":
		return true, FixRenameTitle
	case "bodyLinkNotRelative", "bodyLinkUsesHttpAdrUrl":
		return true, FixBodyLink
	case "referenceSlugStale":
		if f.Field == "supersededBy" {
			return true, FixSupersededBy
		}
		return true, FixBodyLink
	case "referenceTargetNotFound":
		if f.Field == "supersededBy" {
			return true, FixSupersededBy
		}
		return true, FixBodyLink
	default:
		return false, ""
	}
}

// FixCorpus is the corpus reconciler: it renames ADRs whose filename slug no
// longer matches their title, then rewrites references by UUID, then re-lints.
// It is the only rename path in the application. A corpus with damaged identity
// (filename/UUID mismatch, bad filename, duplicate UUID or title) is refused
// before anything is written; those cases always need a human decision.
func (r *FSAdrRepository) FixCorpus(opts FixOptions) (*FixReport, error) {
	lock := r.projectLock()
	lock.Lock()
	defer lock.Unlock()

	entries, diagnostics, err := r.LoadWithDiagnostics()
	if err != nil {
		return nil, err
	}
	r.mergeDiagnostics(diagnostics)
	if err := EnsureWritableCorpus(entries); err != nil {
		return nil, err
	}

	scope := make(map[string]bool, len(opts.UUIDs))
	for _, id := range opts.UUIDs {
		scope[strings.ToLower(id)] = true
	}

	report := &FixReport{}
	for _, entry := range entries {
		if len(scope) > 0 && !scope[strings.ToLower(entry.Frontmatter.ID)] {
			continue
		}
		if !hasTitleMismatch(entry) {
			continue
		}
		data, readErr := fsutil.ReadFileWithinRoot(r.dir, entry.Path)
		if readErr != nil {
			return report, fmt.Errorf("read %s before rename: %w", filepath.Base(entry.Path), readErr)
		}
		updated := entry.ADR
		newFilename := CanonicalFilename(&updated)
		from := filepath.Base(entry.Path)
		if newFilename == from {
			continue
		}
		rewritten, err := r.renameFile(entry, &updated, ComputeETag(data), newFilename)
		if err != nil {
			return report, err
		}
		report.ReferencesRewritten = append(report.ReferencesRewritten, rewritten...)
		report.Renamed = append(report.Renamed, RenamedFile{
			UUID: entry.Frontmatter.ID,
			From: from,
			To:   newFilename,
		})
	}

	rewritten, err := r.rewriteAllReferences()
	if err != nil {
		return report, err
	}
	report.ReferencesRewritten = append(report.ReferencesRewritten, rewritten...)
	sort.Strings(report.ReferencesRewritten)

	remaining, err := r.remainingFindings()
	if err != nil {
		return report, err
	}
	report.Remaining = remaining
	r.notifyAllContentWrites()
	return report, nil
}

// notifyAllContentWrites tells the observer about every ADR after a bulk
// write. Unchanged files are a no-op for the change store.
func (r *FSAdrRepository) notifyAllContentWrites() {
	r.obsMu.Lock()
	observer := r.observer
	suppressed := r.suppressed > 0
	r.obsMu.Unlock()
	if observer == nil || suppressed {
		return
	}
	entries, err := r.AllWithPaths()
	if err != nil {
		return
	}
	for _, entry := range entries {
		data, err := fsutil.ReadFileWithinRoot(r.dir, entry.Path)
		if err != nil {
			continue
		}
		observer(ContentWrite{UUID: entry.Frontmatter.ID, Path: entry.Path, NewContent: string(data)})
	}
}

// hasTitleMismatch reports whether the file's slug differs from kebab(title).
func hasTitleMismatch(entry *FSAdr) bool {
	for _, f := range filenameConsistencyFindings(entry) {
		if f.Code == "filenameTitleMismatch" {
			return true
		}
	}
	return false
}

// rewriteAllReferences rewrites, in one pass over the whole ADR directory:
// missing same-directory body links whose UUID resolves to a current file,
// adr:// body links (including stale slugs) to the relative form, and
// supersededBy values to the target's current filename. README.md is never
// treated as an ADR, matching rewriteReferences.
func (r *FSAdrRepository) rewriteAllReferences() ([]string, error) {
	entries, _, err := r.LoadWithDiagnostics()
	if err != nil {
		return nil, err
	}
	byUUID := make(map[string]string, len(entries))
	existing := make(map[string]bool, len(entries))
	adrs := make([]*ADR, len(entries))
	for i, entry := range entries {
		filename := filepath.Base(entry.Path)
		existing[filename] = true
		adrs[i] = &entry.ADR
		if id := strings.ToLower(entry.Frontmatter.ID); id != "" {
			byUUID[id] = filename
		}
	}
	lookup := NewSlugLookup(adrs)

	rewritten := make([]string, 0)
	for _, entry := range entries {
		name := filepath.Base(entry.Path)
		if strings.EqualFold(name, "README.md") {
			continue
		}
		data, err := fsutil.ReadFileWithinRoot(r.dir, entry.Path)
		if err != nil {
			return rewritten, fmt.Errorf("read %s for reference repair: %w", name, err)
		}
		parsed, err := ParseBytes(data)
		if err != nil {
			continue
		}
		changed := false

		body := bodylinks.Walk(parsed.Body, func(m bodylinks.LinkMatch) (string, bool) {
			dest := m.Destination
			if strings.HasPrefix(strings.ToLower(dest), "adr://") {
				if strings.HasPrefix(strings.ToLower(dest), "adr://attachment/") {
					return dest, false
				}
				pathPart, suffix := dest, ""
				if idx := strings.IndexAny(dest, "?#"); idx >= 0 {
					pathPart, suffix = dest[:idx], dest[idx:]
				}
				ref, ok := ParseAdrReference(strings.TrimSpace(pathPart))
				if !ok {
					return dest, false
				}
				if filename, _, ok := lookup.CurrentFilenameForUUID(ref.UUID); ok && filename != "" {
					return filename + suffix, true
				}
				return dest, false
			}
			if uuid, _, ok := bodylinks.ResolveWebURL(dest, lookup); ok {
				if filename, _, found := lookup.CurrentFilenameForUUID(uuid); found && filename != "" {
					return filename + bodylinks.FragmentSuffix(dest), true
				}
			}
			if target, ok := repairTarget(dest, existing, byUUID); ok {
				return target, true
			}
			return dest, false
		})
		if body != parsed.Body {
			parsed.Body = body
			changed = true
		}

		value := strings.TrimSpace(parsed.Frontmatter.SupersededBy)
		if value != "" {
			ref, ok := ParseAdrRefValue(value)
			if ok {
				if filename := byUUID[strings.ToLower(ref.UUID)]; filename != "" && value != filename {
					parsed.Frontmatter.SupersededBy = filename
					changed = true
				}
			}
		}

		if !changed {
			continue
		}
		content, err := marshalADR(parsed)
		if err != nil {
			return rewritten, fmt.Errorf("marshal repaired %s: %w", name, err)
		}
		if err := r.replaceChecked(entry.Path, ComputeETag(data), content); err != nil {
			return rewritten, fmt.Errorf("write repaired %s: %w", name, err)
		}
		rewritten = append(rewritten, name)
	}
	sort.Strings(rewritten)
	return rewritten, nil
}

// remainingFindings re-lints the corpus after a fix, including the filename
// checks that the in-memory corpus rules do not know about.
func (r *FSAdrRepository) remainingFindings() ([]RemainingFinding, error) {
	entries, _, err := r.LoadWithDiagnostics()
	if err != nil {
		return nil, err
	}
	adrs := make([]*ADR, len(entries))
	filenames := make(map[string]bool, len(entries))
	for i, entry := range entries {
		adrs[i] = &entry.ADR
		filenames[strings.ToLower(filepath.Base(entry.Path))] = true
	}
	perADR := lintAllWithIndex(adrs, newCorpusIndex(adrs, filenames))
	remaining := make([]RemainingFinding, 0)
	for _, af := range perADR {
		path := filepath.Base(entries[af.Index].Path)
		for _, f := range af.Findings {
			remaining = append(remaining, RemainingFinding{Path: path, Finding: f})
		}
		for _, f := range filenameConsistencyFindings(entries[af.Index]) {
			remaining = append(remaining, RemainingFinding{Path: path, Finding: f})
		}
	}
	return remaining, nil
}
