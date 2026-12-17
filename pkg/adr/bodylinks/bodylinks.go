// Package bodylinks transforms ADR link destinations between the relative
// on-disk form and the canonical adr:// API form. It is a leaf package: it
// does not import pkg/adr and never resolves files itself.
package bodylinks

import (
	"net/url"
	"regexp"
	"sort"
	"strings"
)

var (
	inlineLinkRe = regexp.MustCompile(`\]\(\s*(<[^>\n]*>|[^)\s]+)(?:\s+["'][^"']*["'])?\s*\)`)
	refLinkRe    = regexp.MustCompile(`(?m)^[ \t]{0,3}\[[^\]\n]+\]:[ \t]*(<[^>\n]*>|[^\s]+)`)
	autolinkRe   = regexp.MustCompile(`<([^>\s]+)>`)

	// uuidRe finds UUID-shaped candidates. Corpus membership, not the shape,
	// decides whether a candidate is an ADR in this project.
	uuidRe = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)

	// webURLRe matches absolute http(s), protocol-relative, and root-relative
	// destinations. Relative filenames such as <slug>_<uuid>.md are excluded:
	// they are the correct on-disk form.
	webURLRe = regexp.MustCompile(`(?i)^(?:https?://|/)`)

	// attachmentUUIDRe matches a whole attachment owner segment.
	attachmentUUIDRe = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

// AttachmentRef is one attachment destination: the owning ADR UUID and the
// stored filename. The package is a leaf, so this type is defined here and
// re-exported by pkg/adr.
type AttachmentRef struct {
	Owner string
	Name  string
}

// Path returns the on-disk relative form.
func (r AttachmentRef) Path() string { return "attachments/" + r.Owner + "/" + r.Name }

// Ref returns the canonical API form.
func (r AttachmentRef) Ref() string { return "adr://attachment/" + r.Owner + "/" + r.Name }

// ParseAttachmentRef parses attachments/<adr-uuid>/<name> and
// adr://attachment/<adr-uuid>/<name>. It rejects the flat legacy shape,
// traversal, and nested names.
func ParseAttachmentRef(destination string) (AttachmentRef, bool) {
	d := strings.TrimSpace(destination)
	d = strings.Trim(d, "<>")
	if idx := strings.IndexAny(d, "?#"); idx >= 0 {
		d = d[:idx]
	}
	lower := strings.ToLower(d)
	var rest string
	switch {
	case strings.HasPrefix(lower, "adr://attachment/"):
		rest = d[len("adr://attachment/"):]
	case strings.HasPrefix(lower, "attachments/"):
		rest = d[len("attachments/"):]
	default:
		return AttachmentRef{}, false
	}
	parts := strings.Split(rest, "/")
	if len(parts) != 2 {
		return AttachmentRef{}, false
	}
	owner := strings.ToLower(strings.TrimSpace(parts[0]))
	name := strings.TrimSpace(parts[1])
	if !attachmentUUIDRe.MatchString(owner) {
		return AttachmentRef{}, false
	}
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) || strings.HasPrefix(name, ".") {
		return AttachmentRef{}, false
	}
	return AttachmentRef{Owner: owner, Name: name}, true
}

// LinkKind identifies the Markdown link form a destination came from.
type LinkKind int

// Supported link kinds.
const (
	LinkInline LinkKind = iota
	LinkReference
	LinkAutolink
)

// LinkMatch describes one destination and its byte range in a line.
type LinkMatch struct {
	Start       int
	End         int
	DestStart   int
	DestEnd     int
	Destination string
	Kind        LinkKind
}

// Lookup resolves ADR references for a single corpus.
type Lookup interface {
	ResolveUUID(uuid string) (slug string, ok bool)
	ResolveFilename(filename string) bool
	CurrentFilenameForUUID(uuid string) (filename string, slug string, ok bool)
}

// Adapter is the default Markdown body-link adapter.
type Adapter struct{}

func isFencedBlock(line string) bool {
	trimmed := strings.TrimSpace(line)
	return strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")
}

func fenceMarker(line string) string {
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "```") {
		return "```"
	}
	if strings.HasPrefix(trimmed, "~~~") {
		return "~~~"
	}
	return ""
}

// Walk rewrites link destinations line by line, skipping fenced code blocks.
// It preserves every byte the callback does not change, including link titles
// and angle brackets. It returns body unchanged when there is nothing to do.
func Walk(body string, cb func(m LinkMatch) (string, bool)) string {
	if body == "" {
		return body
	}
	lines := strings.Split(body, "\n")
	var fence string
	var out strings.Builder
	out.Grow(len(body))
	for i, line := range lines {
		if fence == "" {
			if isFencedBlock(line) {
				fence = fenceMarker(line)
				if i > 0 {
					out.WriteString("\n")
				}
				out.WriteString(line)
				continue
			}
		} else {
			if fenceMarker(line) == fence {
				fence = ""
				if i > 0 {
					out.WriteString("\n")
				}
				out.WriteString(line)
				continue
			}
			if i > 0 {
				out.WriteString("\n")
			}
			out.WriteString(line)
			continue
		}

		processed := processLine(line, cb)
		if i > 0 {
			out.WriteString("\n")
		}
		out.WriteString(processed)
	}
	return out.String()
}

// Scan visits every link destination outside fenced code blocks without
// rewriting anything.
func Scan(body string, cb func(LinkMatch)) {
	if body == "" {
		return
	}
	Walk(body, func(m LinkMatch) (string, bool) {
		cb(m)
		return m.Destination, false
	})
}

func processLine(line string, cb func(m LinkMatch) (string, bool)) string {
	result := line
	// process from right to left to keep indices stable
	matches := collectMatches(line)
	for i := len(matches) - 1; i >= 0; i-- {
		m := matches[i]
		rep, changed := cb(m)
		if !changed {
			continue
		}
		result = result[:m.DestStart] + rep + result[m.DestEnd:]
	}
	return result
}

func collectMatches(line string) []LinkMatch {
	var matches []LinkMatch
	add := func(m []int, kind LinkKind) {
		start, end := m[2], m[3]
		dest := line[start:end]
		// Angle-bracket destinations keep their brackets; only the inner
		// destination is replaced so the surrounding text stays byte-identical.
		if strings.HasPrefix(dest, "<") && strings.HasSuffix(dest, ">") {
			start++
			end--
			dest = dest[1 : len(dest)-1]
		}
		matches = append(matches, LinkMatch{Start: m[0], End: m[1], DestStart: start, DestEnd: end, Destination: dest, Kind: kind})
	}
	for _, m := range inlineLinkRe.FindAllStringSubmatchIndex(line, -1) {
		if len(m) < 4 {
			continue
		}
		add(m, LinkInline)
	}
	for _, m := range refLinkRe.FindAllStringSubmatchIndex(line, -1) {
		if len(m) < 4 {
			continue
		}
		add(m, LinkReference)
	}
	for _, m := range autolinkRe.FindAllStringSubmatchIndex(line, -1) {
		if len(m) < 4 {
			continue
		}
		dest := line[m[2]:m[3]]
		lower := strings.ToLower(dest)
		// Keep the existing .md autolinks (ADR references and relative
		// filenames) and add web autolinks so HTTP self-references are
		// visible to lint and the transformers. Other <...> text is an HTML
		// tag, not a link.
		if !strings.HasSuffix(lower, ".md") &&
			!strings.HasPrefix(lower, "http://") &&
			!strings.HasPrefix(lower, "https://") &&
			!strings.HasPrefix(lower, "//") {
			continue
		}
		matches = append(matches, LinkMatch{Start: m[0], End: m[1], DestStart: m[2], DestEnd: m[3], Destination: dest, Kind: LinkAutolink})
	}
	// Sort by destination start, widest first, so nested matches (an autolink
	// inside an angle-bracketed inline destination) are dropped in favor of the
	// enclosing link.
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].DestStart != matches[j].DestStart {
			return matches[i].DestStart < matches[j].DestStart
		}
		return matches[i].DestEnd > matches[j].DestEnd
	})
	kept := matches[:0]
	lastEnd := -1
	for _, m := range matches {
		if m.DestStart < lastEnd {
			continue
		}
		kept = append(kept, m)
		lastEnd = m.DestEnd
	}
	return kept
}

func normalizeDest(dest string) string {
	d := strings.TrimSpace(dest)
	d = strings.Trim(d, "<>")
	if idx := strings.IndexAny(d, "?#"); idx >= 0 {
		d = d[:idx]
	}
	if un, err := url.QueryUnescape(d); err == nil {
		d = un
	}
	return strings.TrimSpace(d)
}

func isHTTP(dest string) bool {
	ld := strings.ToLower(dest)
	return strings.HasPrefix(ld, "http://") || strings.HasPrefix(ld, "https://") || strings.HasPrefix(ld, "//") || strings.HasPrefix(ld, "mailto:")
}

func isWebURL(dest string) bool {
	return webURLRe.MatchString(strings.TrimSpace(dest))
}

// isAttachmentWebURL reports whether a web URL points at an attachment (API
// download route, static export, or a root-relative attachments path). Stored
// attachment filenames embed the owning ADR UUID, so without this exclusion a
// link to an attachment would look like a link to the ADR itself.
func isAttachmentWebURL(dest string) bool {
	parsed, err := url.Parse(strings.TrimSpace(dest))
	if err != nil {
		return false
	}
	for _, segment := range strings.Split(parsed.Path, "/") {
		if strings.EqualFold(segment, "attachments") {
			return true
		}
	}
	return false
}

// WebURLUUIDs returns the distinct, lowercased UUID-shaped substrings in a web
// URL. Relative destinations, adr:// references, and attachment URLs return
// nil. The caller decides which candidates belong to its corpus.
func WebURLUUIDs(dest string) []string {
	trimmed := strings.TrimSpace(dest)
	if !isWebURL(trimmed) || isAttachmentWebURL(trimmed) {
		return nil
	}
	candidates := []string{trimmed}
	if unescaped, err := url.PathUnescape(trimmed); err == nil && unescaped != trimmed {
		candidates = append(candidates, unescaped)
	}
	seen := make(map[string]bool)
	var ids []string
	for _, candidate := range candidates {
		for _, raw := range uuidRe.FindAllString(candidate, -1) {
			id := strings.ToLower(raw)
			if seen[id] {
				continue
			}
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids
}

// ResolveWebURL returns the UUID and current slug when dest is a non-attachment
// web URL that contains exactly one UUID belonging to lookup's corpus. Foreign
// UUIDs and URLs with several corpus UUIDs are left for the caller to report
// or ignore.
func ResolveWebURL(dest string, lookup Lookup) (uuid, slug string, ok bool) {
	if lookup == nil {
		return "", "", false
	}
	count := 0
	for _, id := range WebURLUUIDs(dest) {
		currentSlug, found := lookup.ResolveUUID(id)
		if !found {
			continue
		}
		count++
		uuid, slug = id, currentSlug
	}
	if count != 1 {
		return "", "", false
	}
	return uuid, slug, true
}

// FragmentSuffix returns the "#fragment" part of a destination, or "".
func FragmentSuffix(dest string) string {
	if idx := strings.IndexByte(dest, '#'); idx >= 0 {
		return dest[idx:]
	}
	return ""
}

// Canonicalize converts relative <slug>_<uuid>.md destinations to the canonical
// adr://<uuid>/<current-slug>.md form.
func Canonicalize(body string, lookup Lookup) string {
	if body == "" || lookup == nil {
		return body
	}
	return Walk(body, func(m LinkMatch) (string, bool) {
		dest := normalizeDest(m.Destination)
		if strings.HasPrefix(strings.ToLower(dest), "adr://") {
			return dest, false
		}
		if isWebURL(dest) {
			if uuid, slug, ok := ResolveWebURL(m.Destination, lookup); ok {
				return "adr://" + uuid + "/" + slug + ".md" + FragmentSuffix(m.Destination), true
			}
			return dest, false
		}
		if isHTTP(dest) {
			return dest, false
		}
		if ref, ok := ParseAttachmentRef(dest); ok {
			return ref.Ref(), true
		}
		if strings.Contains(dest, "/") {
			return dest, false
		}
		if !strings.HasSuffix(strings.ToLower(dest), ".md") {
			return dest, false
		}
		// expect <slug>_<uuid>.md
		base := strings.TrimSuffix(dest, ".md")
		if _, uuid, ok := strings.CutLast(base, "_"); ok && uuid != "" {
			if filename, slug, ok := lookup.CurrentFilenameForUUID(uuid); ok {
				if filename != "" {
					return "adr://" + uuid + "/" + slug + ".md" + FragmentSuffix(m.Destination), true
				}
			}
		}
		return dest, false
	})
}

// Relativize converts adr://<uuid>/<slug>.md destinations to the on-disk
// relative form. Unknown targets and attachment references are preserved.
func Relativize(body string, lookup Lookup) string {
	if body == "" || lookup == nil {
		return body
	}
	return Walk(body, func(m LinkMatch) (string, bool) {
		dest := normalizeDest(m.Destination)
		if isWebURL(dest) {
			if uuid, _, ok := ResolveWebURL(m.Destination, lookup); ok {
				if filename, _, found := lookup.CurrentFilenameForUUID(uuid); found && filename != "" {
					return filename + FragmentSuffix(m.Destination), true
				}
			}
			return dest, false
		}
		if isHTTP(dest) {
			return dest, false
		}
		if strings.HasPrefix(strings.ToLower(dest), "adr://attachment/") {
			if ref, ok := ParseAttachmentRef(dest); ok {
				return ref.Path(), true
			}
			return dest, false
		}
		if !strings.HasPrefix(strings.ToLower(dest), "adr://") {
			return dest, false
		}
		without := dest[len("adr://"):]
		if idx := strings.Index(without, "/"); idx >= 0 {
			uuid := without[:idx]
			if filename, _, ok := lookup.CurrentFilenameForUUID(uuid); ok && filename != "" {
				return filename + FragmentSuffix(m.Destination), true
			}
		}
		return dest, false
	})
}

// Canonicalize implements Adapter.
func (Adapter) Canonicalize(body string, lookup Lookup) string { return Canonicalize(body, lookup) }

// Relativize implements Adapter.
func (Adapter) Relativize(body string, lookup Lookup) string { return Relativize(body, lookup) }
