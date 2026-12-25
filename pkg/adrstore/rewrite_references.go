package adrstore

import (
	"fmt"
	"github.com/romankreisel/decision-forge/pkg/adr"
	"os"
	"path/filepath"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adr/bodylinks"
)

// rewriteReferences scans all ADR files in orgDir (excluding the ADR at
// renamedUUID) and, in one pass:
//
//   - replaces relative markdown links to oldFilename with newFilename in the
//     body, covering inline links, reference-style link definitions, and
//     autolinks;
//   - refreshes the slug of any inbound frontmatter supersededBy reference
//     whose UUID is renamedUUID.
//
// Only same-directory relative links are rewritten; links with a path
// separator are left to a future corpus-wide move operation. Files are only
// written when something actually changed, and are serialized through
// marshalADR so unmodeled content is preserved.
//
// Every write is compare-and-swap guarded against the bytes that were parsed:
// an external edit during the rewrite aborts with *ConflictError so the caller
// can roll the whole rename back. Files that cannot be read or parsed are
// reported through report instead of being skipped silently.
func rewriteReferences(orgDir, renamedUUID, oldFilename, newFilename string, report func(adr.Diagnostic)) ([]string, error) {
	if err := adrOps.validateDirNotLinked(orgDir); err != nil {
		return nil, fmt.Errorf("read org dir for reference rewrite: %w", err)
	}
	entries, err := adrOps.readDirWithinRoot(orgDir, orgDir)
	if err != nil {
		return nil, fmt.Errorf("read org dir for reference rewrite: %w", err)
	}

	newSlug := slugFromFilename(newFilename, renamedUUID)
	rewritten := make([]string, 0)

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".md") {
			continue
		}
		if strings.EqualFold(name, "README.md") {
			continue
		}

		path := filepath.Join(orgDir, name)
		if entry.Type()&os.ModeSymlink != 0 {
			reportReferenceProblem(report, path, "read referenced file: path traverses symlink")
			continue
		}

		data, _, err := readFileStableWithinRoot(orgDir, path)
		if err != nil {
			reportReferenceProblem(report, path, "read referenced file: "+err.Error())
			continue
		}

		a, err := adr.ParseBytes(data)
		if err != nil {
			reportReferenceProblem(report, path, "parse referenced file: "+err.Error())
			continue
		}

		if strings.EqualFold(a.Frontmatter.ID, renamedUUID) {
			continue
		}

		body := rewriteRelativeLinks(a.Body, oldFilename, newFilename)
		bodyChanged := body != a.Body

		fmChanged := false
		if newSlug != "" {
			if ref, ok := adr.ParseAdrRefValue(a.Frontmatter.SupersededBy); ok &&
				strings.EqualFold(ref.UUID, renamedUUID) {
				updated := adr.AdrRef{UUID: strings.ToLower(renamedUUID), Slug: newSlug}.Filename()
				if a.Frontmatter.SupersededBy != updated {
					a.Frontmatter.SupersededBy = updated
					fmChanged = true
				}
			}
		}

		if !bodyChanged && !fmChanged {
			continue
		}

		a.Body = body
		newContent, err := marshalADR(a)
		if err != nil {
			return rewritten, fmt.Errorf("marshal updated %s: %w", name, err)
		}

		if err := checkUnchangedWithinRoot(orgDir, path, adr.ComputeETag(data)); err != nil {
			return rewritten, err
		}
		if err := adrOps.writeFileAtomicWithinRoot(orgDir, path, newContent, 0o644); err != nil {
			return rewritten, fmt.Errorf("write updated %s: %w", name, err)
		}
		rewritten = append(rewritten, name)
	}
	return rewritten, nil
}

// reportReferenceProblem routes a reference-rewrite diagnostic to the caller.
func reportReferenceProblem(report func(adr.Diagnostic), path, message string) {
	if report == nil {
		return
	}
	report(adr.Diagnostic{Path: path, Kind: adr.DiagnosticUnparseable, Message: message})
}

// rewriteRelativeLinks replaces references to oldFilename with newFilename in
// the given Markdown text. Inline links, reference-style definitions, and
// autolinks are covered; fenced code blocks are left untouched so examples are
// not rewritten. Links that point to a different directory are also left
// untouched.
func rewriteRelativeLinks(text, oldFilename, newFilename string) string {
	return bodylinks.Walk(text, func(m bodylinks.LinkMatch) (string, bool) {
		if !sameRelativeTarget(m.Destination, oldFilename) {
			return m.Destination, false
		}
		return newFilename, true
	})
}

// sameRelativeTarget reports whether target addresses oldFilename within the
// same directory.
func sameRelativeTarget(target, oldFilename string) bool {
	return target == oldFilename || target == "./"+oldFilename
}

// slugFromFilename extracts the kebab-case title portion from an ADR filename
// of the shape <slug>_<uuid>.md.
func slugFromFilename(filename, uuid string) string {
	suffix := "_" + uuid + ".md"
	if strings.HasSuffix(strings.ToLower(filename), strings.ToLower(suffix)) {
		return filename[:len(filename)-len(suffix)]
	}
	return ""
}
