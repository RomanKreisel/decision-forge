package adr

import (
	"fmt"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adr/bodylinks"
)

// UnresolvedReferences reports API-form references on a draft that could not
// be mapped to a relative on-disk form.
type UnresolvedReferences struct {
	// BodyLinks lists adr:// destinations left in the body after relativizing,
	// excluding attachment references, which follow their own validation rules.
	BodyLinks []string
	// SupersededBy is the original frontmatter value when it could not be
	// resolved to a relative filename.
	SupersededBy string
}

// Err converts the unresolved references into the write errors callers map to
// validation failures. Body links are reported before supersededBy.
func (u UnresolvedReferences) Err() error {
	if len(u.BodyLinks) > 0 {
		return fmt.Errorf("%w: %s", ErrUnresolvedBodyLink, strings.Join(u.BodyLinks, ", "))
	}
	if u.SupersededBy != "" {
		return fmt.Errorf("%w: %q", ErrUnresolvedSupersededBy, u.SupersededBy)
	}
	return nil
}

// RelativizeReferences rewrites API-form body links and supersededBy to their
// relative on-disk forms against lookup so stored Markdown works when opened
// directly in any editor. It leaves any reference it cannot resolve unchanged
// and reports it, so validate-only callers can surface findings while write
// callers use NormalizeReferences to reject the draft.
func RelativizeReferences(a *ADR, lookup SlugLookup, adapter BodyLinkAdapter) UnresolvedReferences {
	var unresolved UnresolvedReferences
	if a == nil {
		return unresolved
	}
	if adapter != nil {
		a.Body = adapter.Relativize(a.Body, lookup)
		unresolved.BodyLinks = scanBodyAdrRefs(a.Body)
	}
	if strings.TrimSpace(a.Frontmatter.SupersededBy) != "" {
		normalized, ok := RelativizeSupersededBy(a.Frontmatter.SupersededBy, lookup)
		if ok {
			a.Frontmatter.SupersededBy = normalized
		} else {
			unresolved.SupersededBy = a.Frontmatter.SupersededBy
		}
	}
	return unresolved
}

// NormalizeReferences is RelativizeReferences plus the strict write check: the
// draft is rewritten in place and any reference that could not be resolved is
// returned as ErrUnresolvedBodyLink or ErrUnresolvedSupersededBy.
func NormalizeReferences(a *ADR, lookup SlugLookup, adapter BodyLinkAdapter) error {
	return RelativizeReferences(a, lookup, adapter).Err()
}

// scanBodyAdrRefs lists adr:// destinations left in a body after relativizing,
// excluding attachment references, which follow their own validation rules.
func scanBodyAdrRefs(body string) []string {
	var out []string
	bodylinks.Scan(body, func(m bodylinks.LinkMatch) {
		if strings.HasPrefix(strings.ToLower(m.Destination), "adr://") &&
			!strings.HasPrefix(strings.ToLower(m.Destination), "adr://attachment/") {
			out = append(out, m.Destination)
		}
	})
	return out
}
