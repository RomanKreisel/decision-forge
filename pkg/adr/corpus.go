package adr

import (
	"fmt"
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
	// attachmentRefs caches per-ADR "owner/name" attachment keys when the
	// corpus was built from metadata. Nil means bodies are the fallback source.
	attachmentRefs map[*ADR]map[string]bool
}

// CorpusMetadataEntry is the body-free lint metadata for one ADR. ADR carries
// frontmatter and title only; AttachmentRefs holds "owner/name" keys parsed
// from the body when the snapshot was scanned.
type CorpusMetadataEntry struct {
	ADR            *ADR
	AttachmentRefs []string
}

// NewMetadataCorpus builds a corpus from cached body-free metadata. Existing
// ADRs contribute cached attachment refs and metadata; in-flight lint walks
// only the draft and related drafts instead of every corpus body.
func NewMetadataCorpus(entries []CorpusMetadataEntry, filenames map[string]bool) *Corpus {
	adrs := make([]*ADR, 0, len(entries))
	refs := make(map[*ADR]map[string]bool, len(entries))
	for _, entry := range entries {
		if entry.ADR == nil {
			continue
		}
		adrs = append(adrs, entry.ADR)
		per := make(map[string]bool, len(entry.AttachmentRefs))
		for _, key := range entry.AttachmentRefs {
			per[key] = true
		}
		refs[entry.ADR] = per
	}
	built := buildCorpus(adrs, filenames)
	built.attachmentRefs = refs
	return built
}

// NewCorpus loads all ADRs from repo and builds a Corpus with UUID indexes and
// precomputed short IDs. When the repository supports indexed filenames the
// stored filenames are indexed as well, so body-link lookups match
// hand-authored slugs rather than kebab-case derived from titles.
func NewCorpus(repo AdrRepository) (*Corpus, error) {
	var adrs []*ADR
	byFilename := map[string]bool{}

	if indexed, ok := repo.(IndexedRepository); ok {
		var err error
		adrs, byFilename, err = indexed.AllIndexed()
		if err != nil {
			return nil, fmt.Errorf("load ADRs: %w", err)
		}
		if byFilename == nil {
			byFilename = map[string]bool{}
		}
	} else {
		var err error
		adrs, err = repo.All()
		if err != nil {
			return nil, fmt.Errorf("load ADRs: %w", err)
		}
	}

	return buildCorpus(adrs, byFilename), nil
}

func buildCorpus(adrs []*ADR, byFilename map[string]bool) *Corpus {
	if byFilename == nil {
		byFilename = map[string]bool{}
	} else {
		copied := make(map[string]bool, len(byFilename))
		for name := range byFilename {
			copied[name] = true
		}
		byFilename = copied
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

	lowerPrefixes := ShortestUniquePrefixes(lowers)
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
	}
}

// LintAll validates every ADR in the corpus and applies the corpus-aware
// rules, returning one ADRFindings entry per ADR that has at least one
// finding, ordered by index.
func (c *Corpus) LintAll() []ADRFindings {
	return lintAllWithIndex(c.adrs, c.indexWithAttachments(AttachmentInventory{}, nil))
}

// LintAllWithAttachments runs the corpus lint with the attachment inventory.
func (c *Corpus) LintAllWithAttachments(attachments AttachmentInventory) []ADRFindings {
	return lintAllWithIndex(c.adrs, c.indexWithAttachments(attachments, nil))
}

// LintAllConfigured runs the corpus lint and enforces the project's label
// taxonomy.
func (c *Corpus) LintAllConfigured(allowed []string) []ADRFindings {
	return lintAllWithIndex(c.adrs, c.indexWithAttachments(AttachmentInventory{}, &allowed))
}

// LintAllWithAttachmentsConfigured is LintAllWithAttachments plus label
// membership checks.
func (c *Corpus) LintAllWithAttachmentsConfigured(attachments AttachmentInventory, allowed []string) []ADRFindings {
	return lintAllWithIndex(c.adrs, c.indexWithAttachments(attachments, &allowed))
}

// LintOne validates the single ADR identified by uuid against the corpus,
// also reporting any duplicate IDs and applying the corpus-aware rules. It
// returns nil if the ADR is not found or has no findings.
func (c *Corpus) LintOne(uuid string) []ADRFindings {
	return lintOneWithIndex(c.adrs, c.indexWithAttachments(AttachmentInventory{}, nil), uuid)
}

// LintOneWithAttachments validates one ADR with the attachment inventory.
func (c *Corpus) LintOneWithAttachments(uuid string, attachments AttachmentInventory) []ADRFindings {
	return lintOneWithIndex(c.adrs, c.indexWithAttachments(attachments, nil), uuid)
}

// LintOneConfigured runs the single-ADR lint and enforces the label taxonomy.
func (c *Corpus) LintOneConfigured(uuid string, allowed []string) []ADRFindings {
	return lintOneWithIndex(c.adrs, c.indexWithAttachments(AttachmentInventory{}, &allowed), uuid)
}

// LintOneWithAttachmentsConfigured is LintOneWithAttachments plus label checks.
func (c *Corpus) LintOneWithAttachmentsConfigured(uuid string, attachments AttachmentInventory, allowed []string) []ADRFindings {
	return lintOneWithIndex(c.adrs, c.indexWithAttachments(attachments, &allowed), uuid)
}

func (c *Corpus) indexWithAttachments(attachments AttachmentInventory, allowedLabels *[]string) corpusIndex {
	var refs map[string]bool
	if c.attachmentRefs != nil {
		refs = make(map[string]bool)
		for _, per := range c.attachmentRefs {
			for key := range per {
				refs[key] = true
			}
		}
	}
	return buildCorpusIndexWithRefs(c.adrs, c.byFilename, attachments, allowedLabels, refs)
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

// ShortestUniquePrefixes computes the shortest unique prefix for every UUID
// in a sorted, lowercased slice in linear time. Each prefix only needs to be
// compared with its immediate neighbors in sorted order.
func ShortestUniquePrefixes(sorted []string) map[string]string {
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

// shortestUniquePrefixes keeps the package-internal helper used by existing
// tests and callers; it delegates to the exported linear implementation.
func shortestUniquePrefixes(sorted []string) map[string]string {
	return ShortestUniquePrefixes(sorted)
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
