package adr

import (
	"fmt"
	"regexp"
	"strings"
)

var adrFileRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*_[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.md$`)

var collapseRe = regexp.MustCompile(`-+`)

// KebabCase converts a title to the lowercase alphanumeric-hyphen slug used in
// ADR filenames and title slugs. It returns an empty string when the title has
// no letters or digits.
func KebabCase(title string) string {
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

// CanonicalFilename returns the canonical on-disk filename of an ADR: the
// kebab-case title followed by the UUID. It is the single source of the naming
// convention used by writes and tooling that must predict a write path
// (proposal diffs, revert journal).
func CanonicalFilename(a *ADR) string {
	return KebabCase(a.Title) + "_" + a.Frontmatter.ID + ".md"
}

// ValidateFilename reports whether filename follows the ADR naming convention
// (<kebab-case-title>_<uuid>.md).
func ValidateFilename(filename string) error {
	if !adrFileRe.MatchString(filename) {
		return fmt.Errorf("filename %q does not match ADR convention (<kebab-case-title>_<uuid>.md)", filename)
	}
	return nil
}

// FilenameFindings reports mismatch findings between an ADR and its stored
// filename at path: a non-conventional name, a filename UUID that contradicts
// the frontmatter id, or a title slug that no longer matches the title. These
// are pure string checks; the repository decides whether to write the findings.
func FilenameFindings(a *ADR, path string) []Finding {
	var findings []Finding
	filename := baseName(path)

	if err := ValidateFilename(filename); err != nil {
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
		expectedKebab := KebabCase(a.Title)
		if fileKebab != expectedKebab {
			findings = append(findings, Finding{Severity: SeverityError, Code: "filenameTitleMismatch", Field: "filename", Message: fmt.Sprintf("filename title portion %q does not match kebab-case of title %q", fileKebab, expectedKebab)})
		}
	}

	return findings
}

// baseName returns the final element of a slash- or backslash-separated path.
// It is a pure string operation so the domain layer needs no path package.
func baseName(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[i+1:]
	}
	return p
}
