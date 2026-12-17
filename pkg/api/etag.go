package api

import (
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adr"
)

// FormatETag wraps a bare ETag hash in RFC 7232 strong quoted form.
func FormatETag(e adr.ETag) string {
	return `"` + string(e) + `"`
}

// ParseIfMatch normalizes a single strong If-Match header value to a bare ETag
// hash. It trims surrounding whitespace and exactly one pair of double quotes.
// Lists, "*", weak validators ("W/"), and other garbage are passed through
// unmodified so the repository comparison fails safely with 412.
func ParseIfMatch(header string) adr.ETag {
	s := strings.TrimSpace(header)
	if strings.HasPrefix(s, `"`) && strings.HasSuffix(s, `"`) && len(s) >= 2 {
		s = s[1 : len(s)-1]
	}
	return adr.ETag(s)
}
