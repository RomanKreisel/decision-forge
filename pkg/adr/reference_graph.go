package adr

import (
	"net/url"
	"path/filepath"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adr/bodylinks"
)

// RefKind identifies how one ADR references another.
type RefKind string

const (
	// RefBody is a Markdown link in the ADR body.
	RefBody RefKind = "body"
	// RefSupersededBy is the frontmatter supersededBy field.
	RefSupersededBy RefKind = "supersededBy"
)

// RefEdge is a resolved reference from one ADR to another.
type RefEdge struct {
	From        string
	To          string
	Kind        RefKind
	Anchor      string
	Destination string
}

// UnresolvedRef is a reference whose target is not part of the corpus.
type UnresolvedRef struct {
	From        string
	Kind        RefKind
	Destination string
}

// ReferenceGraph is the directed reference graph of one corpus.
type ReferenceGraph struct {
	Out        map[string][]RefEdge
	In         map[string][]RefEdge
	Unresolved []UnresolvedRef
}

// Outgoing returns the references emitted by uuid.
func (g *ReferenceGraph) Outgoing(uuid string) []RefEdge {
	if g == nil {
		return nil
	}
	return g.Out[uuid]
}

// Incoming returns the references pointing at uuid.
func (g *ReferenceGraph) Incoming(uuid string) []RefEdge {
	if g == nil {
		return nil
	}
	return g.In[uuid]
}

// BuildReferenceGraph resolves body links and supersededBy values for adrs.
// filenames maps a lower-case on-disk basename to its UUID; when nil, canonical
// filenames derived from the titles are used.
func BuildReferenceGraph(adrs []*ADR, filenames map[string]string) *ReferenceGraph {
	g := &ReferenceGraph{
		Out: make(map[string][]RefEdge),
		In:  make(map[string][]RefEdge),
	}
	ids := make(map[string]bool, len(adrs))
	resolvedFilenames := make(map[string]string, len(adrs))
	for _, a := range adrs {
		if a == nil || a.Frontmatter.ID == "" {
			continue
		}
		ids[a.Frontmatter.ID] = true
		if filenames != nil {
			for filename, id := range filenames {
				if id == a.Frontmatter.ID {
					resolvedFilenames[strings.ToLower(filename)] = strings.ToLower(a.Frontmatter.ID)
				}
			}
		}
		resolvedFilenames[strings.ToLower(CanonicalFilename(a))] = strings.ToLower(a.Frontmatter.ID)
	}

	add := func(from string, to string, kind RefKind, anchor, destination string) {
		if from == "" || to == "" || to == from {
			return
		}
		edge := RefEdge{From: from, To: to, Kind: kind, Anchor: anchor, Destination: destination}
		g.Out[from] = append(g.Out[from], edge)
		g.In[to] = append(g.In[to], edge)
	}

	for _, a := range adrs {
		if a == nil || a.Frontmatter.ID == "" {
			continue
		}
		from := a.Frontmatter.ID
		bodylinks.Scan(a.Body, func(m bodylinks.LinkMatch) {
			target, anchor, ok := resolveGraphDestination(m.Destination, ids, resolvedFilenames)
			if !ok {
				if isADRDestination(m.Destination) {
					g.Unresolved = append(g.Unresolved, UnresolvedRef{From: from, Kind: RefBody, Destination: m.Destination})
				}
				return
			}
			add(from, target, RefBody, anchor, m.Destination)
		})
		if a.Frontmatter.SupersededBy != "" {
			target, anchor, ok := resolveGraphDestination(a.Frontmatter.SupersededBy, ids, resolvedFilenames)
			if !ok {
				g.Unresolved = append(g.Unresolved, UnresolvedRef{From: from, Kind: RefSupersededBy, Destination: a.Frontmatter.SupersededBy})
			} else {
				add(from, target, RefSupersededBy, anchor, a.Frontmatter.SupersededBy)
			}
		}
	}
	return g
}

func isADRDestination(destination string) bool {
	d := strings.TrimSpace(destination)
	lower := strings.ToLower(d)
	if d == "" || strings.HasPrefix(d, "#") || strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "mailto:") ||
		strings.HasPrefix(lower, "//") || strings.HasPrefix(lower, "adr://attachment/") {
		return false
	}
	return strings.HasPrefix(lower, "adr://") || strings.Contains(lower, ".md")
}

func resolveGraphDestination(destination string, ids map[string]bool, filenames map[string]string) (string, string, bool) {
	d := strings.TrimSpace(destination)
	d = strings.Trim(d, "<>")
	if d == "" {
		return "", "", false
	}
	anchor := ""
	if idx := strings.IndexByte(d, '#'); idx >= 0 {
		anchor = d[idx+1:]
		d = d[:idx]
	}
	if idx := strings.IndexByte(d, '?'); idx >= 0 {
		d = d[:idx]
	}
	if unescaped, err := url.QueryUnescape(d); err == nil {
		d = unescaped
	}
	lower := strings.ToLower(d)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(lower, "//") ||
		strings.HasPrefix(lower, "adr://attachment/") || d == "" {
		return "", "", false
	}
	if ref, ok := ParseAdrReference(d); ok {
		if ids[ref.UUID] {
			return ref.UUID, anchor, true
		}
		return "", "", false
	}
	if ref, ok := ParseAdrFilename(filepath.Base(d)); ok {
		if ids[ref.UUID] {
			return ref.UUID, anchor, true
		}
		return "", "", false
	}
	if id, ok := filenames[strings.ToLower(filepath.Base(d))]; ok {
		return id, anchor, true
	}
	return "", "", false
}
