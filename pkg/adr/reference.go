package adr

import (
	"regexp"
	"strings"
)

// AdrRef is a parsed canonical adr:// reference as defined by the
// canonical-references ADR: adr://<uuid>/<slug>.md. The UUID is the identity;
// the slug is a human-readable hint that may go stale without breaking the
// reference.
type AdrRef struct {
	UUID string
	Slug string
}

// String returns the canonical reference form.
func (r AdrRef) String() string {
	return "adr://" + r.UUID + "/" + r.Slug + ".md"
}

// adrRefRe matches adr://<uuid>/<kebab-slug>.md. The UUID portion is
// hex-shaped; the v4 version/variant check is done by Validate via
// uuid.Parse so it reuses the same error reporting as the id field.
var adrRefRe = regexp.MustCompile(`^adr://([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})/([a-z0-9]+(-[a-z0-9]+)*)\.md$`)

// ParseAdrReference parses a canonical adr:// reference. It reports ok=false
// for anything that is not exactly the canonical shape.
func ParseAdrReference(s string) (AdrRef, bool) {
	m := adrRefRe.FindStringSubmatch(s)
	if m == nil {
		return AdrRef{}, false
	}
	return AdrRef{UUID: strings.ToLower(m[1]), Slug: m[2]}, true
}

// Filename returns the on-disk form: <slug>_<uuid>.md.
func (r AdrRef) Filename() string {
	return r.Slug + "_" + r.UUID + ".md"
}

// adrFilenameRe matches the on-disk form <kebab-slug>_<uuid>.md.
var adrFilenameRe = regexp.MustCompile(`^([a-z0-9]+(?:-[a-z0-9]+)*)_([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})\.md$`)

// ParseAdrFilename parses the on-disk reference form <slug>_<uuid>.md.
func ParseAdrFilename(s string) (AdrRef, bool) {
	m := adrFilenameRe.FindStringSubmatch(s)
	if m == nil {
		return AdrRef{}, false
	}
	return AdrRef{UUID: strings.ToLower(m[2]), Slug: m[1]}, true
}

// ParseAdrRefValue parses either the on-disk filename form or the canonical
// adr:// API form. It is used where input may still be in the legacy/API form
// (migration, rename, lint).
func ParseAdrRefValue(s string) (AdrRef, bool) {
	if ref, ok := ParseAdrFilename(s); ok {
		return ref, true
	}
	return ParseAdrReference(s)
}

// RelativizeSupersededBy converts an adr:// reference or a stale filename to
// the current on-disk filename. It reports false when the value is malformed
// or its UUID is not in the corpus.
func RelativizeSupersededBy(value string, lookup ReferenceLookup) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", true
	}
	ref, ok := ParseAdrRefValue(value)
	if !ok || lookup == nil {
		return "", false
	}
	filename, _, ok := lookup.CurrentFilenameForUUID(ref.UUID)
	if !ok {
		return "", false
	}
	return filename, true
}

// CanonicalizeSupersededBy converts an on-disk filename to the adr:// API form,
// refreshing the slug from the corpus when the target is known.
func CanonicalizeSupersededBy(value string, lookup ReferenceLookup) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	ref, ok := ParseAdrRefValue(value)
	if !ok {
		return value
	}
	slug := ref.Slug
	if lookup != nil {
		if current, ok := lookup.ResolveUUID(ref.UUID); ok {
			slug = current
		}
	}
	return AdrRef{UUID: ref.UUID, Slug: slug}.String()
}

// SlugLookup resolves ADR UUIDs to their current title slug for body-link and
// API canonicalization. It is the single implementation shared by the
// filesystem repository and the HTTP handler.
type SlugLookup map[string]string

// NewSlugLookup builds a lookup from a set of ADRs.
func NewSlugLookup(adrs []*ADR) SlugLookup {
	lookup := make(SlugLookup, len(adrs))
	for _, a := range adrs {
		lookup.Add(a)
	}
	return lookup
}

// Add records the current title slug for a single ADR.
func (l SlugLookup) Add(a *ADR) {
	if a == nil || a.Frontmatter.ID == "" {
		return
	}
	if slug := KebabCase(a.Title); slug != "" {
		l[a.Frontmatter.ID] = slug
	}
}

// CurrentFilenameForUUID returns the canonical on-disk filename and slug.
func (l SlugLookup) CurrentFilenameForUUID(uuid string) (string, string, bool) {
	slug, ok := l[uuid]
	if !ok || slug == "" {
		return "", "", false
	}
	return slug + "_" + uuid + ".md", slug, true
}

// ResolveUUID returns the current slug for a UUID.
func (l SlugLookup) ResolveUUID(uuid string) (string, bool) {
	slug, ok := l[uuid]
	return slug, ok
}

// ResolveFilename reports whether the filename belongs to this corpus.
func (l SlugLookup) ResolveFilename(filename string) bool {
	for uuid, slug := range l {
		if slug+"_"+uuid+".md" == filename {
			return true
		}
	}
	return false
}
