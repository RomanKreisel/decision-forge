package adr

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// Corpus is an in-memory, indexed view over a set of ADRs providing fast
// lookups by UUID and short-ID resolution.
type Corpus struct {
	adrs        []*ADR
	byUUID      map[string]*ADR
	byLower     map[string]*ADR
	sortedUUIDs []string
	shortIDs    map[string]string
	byFilename  map[string]bool
}

// NewCorpus loads all ADRs from repo and builds a Corpus with UUID indexes and
// precomputed short IDs. When the repository supports filesystem operations
// the actual on-disk filenames are indexed as well, so body-link lookups match
// hand-authored slugs rather than kebab-case derived from titles.
func NewCorpus(repo AdrRepository) (*Corpus, error) {
	var adrs []*ADR
	byFilename := map[string]bool{}

	if fop, ok := repo.(FSAdrOps); ok {
		entries, err := fop.AllWithPaths()
		if err != nil {
			return nil, fmt.Errorf("load ADRs: %w", err)
		}
		adrs = make([]*ADR, len(entries))
		for i := range entries {
			adrs[i] = &entries[i].ADR
			byFilename[strings.ToLower(filepath.Base(entries[i].Path))] = true
		}
	} else {
		var err error
		adrs, err = repo.All()
		if err != nil {
			return nil, fmt.Errorf("load ADRs: %w", err)
		}
	}

	byUUID := make(map[string]*ADR, len(adrs))
	byLower := make(map[string]*ADR, len(adrs))
	var lowers []string

	for _, a := range adrs {
		if a.Frontmatter.ID == "" {
			continue
		}
		byUUID[a.Frontmatter.ID] = a
		lower := strings.ToLower(a.Frontmatter.ID)
		byLower[lower] = a
		lowers = append(lowers, lower)
	}

	sort.Strings(lowers)

	lowerPrefixes := shortestUniquePrefixes(lowers)
	shortIDs := make(map[string]string, len(lowerPrefixes))
	for lowerUUID, lowerPrefix := range lowerPrefixes {
		if a, ok := byLower[lowerUUID]; ok {
			shortIDs[a.Frontmatter.ID] = a.Frontmatter.ID[:len(lowerPrefix)]
		}
	}

	return &Corpus{
		adrs:        adrs,
		byUUID:      byUUID,
		byLower:     byLower,
		sortedUUIDs: lowers,
		shortIDs:    shortIDs,
		byFilename:  byFilename,
	}, nil
}

// LintAll validates every ADR in the corpus and applies the corpus-aware
// rules, returning one ADRFindings entry per ADR that has at least one
// finding, ordered by index.
func (c *Corpus) LintAll() []ADRFindings {
	return lintAllWithIndex(c.adrs, newCorpusIndex(c.adrs, c.byFilename))
}

// LintAllWithAttachments runs the corpus lint with the attachment inventory.
func (c *Corpus) LintAllWithAttachments(attachments AttachmentInventory) []ADRFindings {
	return lintAllWithIndex(c.adrs, newCorpusIndexWithAttachments(c.adrs, c.byFilename, attachments))
}

// LintAllConfigured runs the corpus lint and enforces the project's label
// taxonomy.
func (c *Corpus) LintAllConfigured(allowed []string) []ADRFindings {
	return lintAllWithIndex(c.adrs, newCorpusIndexConfigured(c.adrs, c.byFilename, AttachmentInventory{}, allowed))
}

// LintAllWithAttachmentsConfigured is LintAllWithAttachments plus label
// membership checks.
func (c *Corpus) LintAllWithAttachmentsConfigured(attachments AttachmentInventory, allowed []string) []ADRFindings {
	return lintAllWithIndex(c.adrs, newCorpusIndexConfigured(c.adrs, c.byFilename, attachments, allowed))
}

// LintOne validates the single ADR identified by uuid against the corpus,
// also reporting any duplicate IDs and applying the corpus-aware rules. It
// returns nil if the ADR is not found or has no findings.
func (c *Corpus) LintOne(uuid string) []ADRFindings {
	return lintOneWithIndex(c.adrs, newCorpusIndex(c.adrs, c.byFilename), uuid)
}

// LintOneWithAttachments validates one ADR with the attachment inventory.
func (c *Corpus) LintOneWithAttachments(uuid string, attachments AttachmentInventory) []ADRFindings {
	return lintOneWithIndex(c.adrs, newCorpusIndexWithAttachments(c.adrs, c.byFilename, attachments), uuid)
}

// LintOneConfigured runs the single-ADR lint and enforces the label taxonomy.
func (c *Corpus) LintOneConfigured(uuid string, allowed []string) []ADRFindings {
	return lintOneWithIndex(c.adrs, newCorpusIndexConfigured(c.adrs, c.byFilename, AttachmentInventory{}, allowed), uuid)
}

// LintOneWithAttachmentsConfigured is LintOneWithAttachments plus label checks.
func (c *Corpus) LintOneWithAttachmentsConfigured(uuid string, attachments AttachmentInventory, allowed []string) []ADRFindings {
	return lintOneWithIndex(c.adrs, newCorpusIndexConfigured(c.adrs, c.byFilename, attachments, allowed), uuid)
}

// ADRs returns all ADRs in the corpus.
func (c *Corpus) ADRs() []*ADR {
	return c.adrs
}

// ResolveByUUIDPrefix returns the single ADR whose UUID starts with prefix, or
// an error if there is no match or the prefix is ambiguous.
func (c *Corpus) ResolveByUUIDPrefix(prefix string) (*ADR, error) {
	prefixLower := strings.ToLower(prefix)
	var matches []*ADR
	for _, lowerUUID := range c.sortedUUIDs {
		if strings.HasPrefix(lowerUUID, prefixLower) {
			matches = append(matches, c.byLower[lowerUUID])
		}
	}

	if len(matches) == 0 {
		return nil, fmt.Errorf("no ADR with UUID prefix %q", prefix)
	}
	if len(matches) > 1 {
		var uuids []string
		for _, m := range matches {
			uuids = append(uuids, m.Frontmatter.ID)
		}
		return nil, fmt.Errorf("ambiguous UUID prefix %q; matches: %s", prefix, strings.Join(uuids, ", "))
	}
	return matches[0], nil
}

// ShortID returns the shortest unique prefix for the given UUID, or the UUID
// itself if it is not part of the corpus.
func (c *Corpus) ShortID(uuid string) string {
	if s, ok := c.shortIDs[uuid]; ok {
		return s
	}
	return uuid
}

func shortestUniquePrefixes(sorted []string) map[string]string {
	result := make(map[string]string, len(sorted))
	if len(sorted) == 0 {
		return result
	}

	for i, s := range sorted {
		need := 1
		if i > 0 {
			if l := commonPrefixLen(sorted[i-1], s) + 1; l > need {
				need = l
			}
		}
		if i < len(sorted)-1 {
			if l := commonPrefixLen(s, sorted[i+1]) + 1; l > need {
				need = l
			}
		}
		if need > len(s) {
			need = len(s)
		}
		result[s] = s[:need]
	}
	return result
}

func commonPrefixLen(a, b string) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			return i
		}
	}
	return n
}
