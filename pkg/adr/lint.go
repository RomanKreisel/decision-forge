package adr

import (
	"fmt"
	"sort"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adr/bodylinks"
)

// ADRFindings groups the lint findings for a single ADR together with the
// ADR itself and its index within the linted slice.
type ADRFindings struct {
	ADR      *ADR
	Index    int
	Path     string // set for corpus-level findings without an owning ADR
	Findings []Finding
}

// corpusIndex precomputes lookup sets over a corpus of ADRs for the
// corpus-aware lint rules. UUID and title keys are case-insensitive; filenames
// are lowercased too.
type corpusIndex struct {
	byUUID         map[string][]*ADR
	byTitle        map[string][]*ADR
	byFilename     map[string]bool
	attachments    AttachmentInventory
	attachmentRefs map[string]bool
	// allowedLabels enables project label membership checks when non-nil. A
	// pointer distinguishes "not configured" (skip the rule) from an explicit
	// empty taxonomy (every label is unknown).
	allowedLabels *[]string
}

// newCorpusIndex builds the lookup sets used by the corpus-aware lint rules.
// filenames, when non-nil, are the actual on-disk filenames of the corpus ADRs
// (lowercased); they take precedence over filenames derived from titles, since
// hand-authored slugs can differ from the kebab-case of a title.
func newCorpusIndex(adrs []*ADR, filenames map[string]bool) corpusIndex {
	return newCorpusIndexWithAttachments(adrs, filenames, AttachmentInventory{})
}

func newCorpusIndexWithAttachments(adrs []*ADR, filenames map[string]bool, attachments AttachmentInventory) corpusIndex {
	return buildCorpusIndex(adrs, filenames, attachments, nil)
}

// newCorpusIndexConfigured builds an index that also enforces the project's
// label taxonomy.
func newCorpusIndexConfigured(adrs []*ADR, filenames map[string]bool, attachments AttachmentInventory, allowed []string) corpusIndex {
	return buildCorpusIndex(adrs, filenames, attachments, &allowed)
}

func buildCorpusIndex(adrs []*ADR, filenames map[string]bool, attachments AttachmentInventory, allowedLabels *[]string) corpusIndex {
	return buildCorpusIndexWithRefs(adrs, filenames, attachments, allowedLabels, nil)
}

// buildCorpusIndexWithRefs builds the lint index. When attachmentRefs is
// non-nil it is the body-free snapshot of attachment references and the
// existing ADR bodies are not walked again.
func buildCorpusIndexWithRefs(adrs []*ADR, filenames map[string]bool, attachments AttachmentInventory, allowedLabels *[]string, attachmentRefs map[string]bool) corpusIndex {
	idx := corpusIndex{
		byUUID:         make(map[string][]*ADR, len(adrs)),
		byTitle:        make(map[string][]*ADR, len(adrs)),
		byFilename:     make(map[string]bool, len(adrs)),
		attachments:    attachments,
		attachmentRefs: make(map[string]bool),
		allowedLabels:  allowedLabels,
	}
	for _, a := range adrs {
		if a.Frontmatter.ID != "" {
			key := strings.ToLower(a.Frontmatter.ID)
			idx.byUUID[key] = append(idx.byUUID[key], a)
		}
		if key := NormalizeTitle(a.Title); key != "" {
			idx.byTitle[key] = append(idx.byTitle[key], a)
		}
		if filenames == nil {
			if name, ok := adrCanonicalFilename(a); ok {
				idx.byFilename[strings.ToLower(name)] = true
			}
		}
	}
	for name := range filenames {
		idx.byFilename[name] = true
	}
	if attachmentRefs != nil {
		for key := range attachmentRefs {
			idx.attachmentRefs[key] = true
		}
		return idx
	}
	for _, a := range adrs {
		addBodyAttachmentRefs(a.Body, idx.attachmentRefs)
	}
	return idx
}

func addBodyAttachmentRefs(body string, refs map[string]bool) {
	WalkBodyAttachmentRefs(body, func(ref AttachmentRef) {
		refs[ref.Owner+"/"+ref.Name] = true
	})
}

// adrCanonicalFilename returns the canonical on-disk filename for an ADR, or
// false when the ADR cannot have one (missing id or a title that produces an
// empty kebab-case slug).
func adrCanonicalFilename(a *ADR) (string, bool) {
	if a.Frontmatter.ID == "" {
		return "", false
	}
	kebab := KebabCase(a.Title)
	if kebab == "" {
		return "", false
	}
	return kebab + "_" + a.Frontmatter.ID + ".md", true
}

// NormalizeTitle returns the comparison key for duplicate-title detection:
// the title with surrounding whitespace removed and case folded, so titles that
// differ only in capitalization or padding still count as the same title.
// Empty titles are not comparable; titleRequired reports those instead.
func NormalizeTitle(title string) string {
	return strings.ToLower(strings.TrimSpace(title))
}

// lintDuplicateTitle reports a title that another ADR in the corpus already
// uses. The ADR itself is excluded so an update that keeps its own title stays
// clean; a second ADR with the same title is always an error.
func lintDuplicateTitle(idx corpusIndex, a *ADR) []Finding {
	key := NormalizeTitle(a.Title)
	if key == "" {
		return nil
	}
	for _, other := range idx.byTitle[key] {
		if other == a {
			continue
		}
		return []Finding{{
			Severity: SeverityError,
			Code:     "duplicateTitle",
			Field:    "title",
			Message:  fmt.Sprintf("another ADR already uses the title %q", a.Title),
		}}
	}
	return nil
}

// lintCorpusFindings runs the corpus-aware rules (duplicate title,
// supersededBy-target existence, and same-directory body-link targets) for a
// single ADR against the index.
func lintCorpusFindings(idx corpusIndex, a *ADR) []Finding {
	var findings []Finding
	findings = append(findings, lintDuplicateTitle(idx, a)...)
	findings = append(findings, lintSupersededByTarget(idx, a)...)
	findings = append(findings, lintBodyLinks(idx, a)...)
	return findings
}

// lintRefTarget resolves one canonical adr:// reference against the corpus and
// reports the N-08 findings: the target UUID must exist
// (referenceTargetNotFound), must be unique (referenceAmbiguous), and its slug
// should still match the target title (referenceSlugStale, a warning). The
// messages are field-neutral because the same rules serve supersededBy and
// body references.
func lintRefTarget(idx corpusIndex, ref AdrRef, field, target string) []Finding {
	targets := idx.byUUID[strings.ToLower(ref.UUID)]
	if len(targets) == 0 {
		return []Finding{{
			Severity: SeverityError,
			Code:     "referenceTargetNotFound",
			Field:    field,
			Target:   target,
			Message:  fmt.Sprintf("reference target %q does not exist in this corpus", target),
		}}
	}
	if len(targets) > 1 {
		return []Finding{{
			Severity: SeverityError,
			Code:     "referenceAmbiguous",
			Field:    field,
			Target:   target,
			Message:  fmt.Sprintf("reference %q matches %d ADRs in this corpus", target, len(targets)),
		}}
	}
	currentSlug := KebabCase(targets[0].Title)
	if currentSlug != ref.Slug {
		return []Finding{{
			Severity: SeverityWarning,
			Code:     "referenceSlugStale",
			Field:    field,
			Target:   target,
			Message:  fmt.Sprintf("reference slug %q is stale; the target title slug is %q", ref.Slug, currentSlug),
		}}
	}
	return nil
}

// lintSupersededByTarget resolves the frontmatter supersededBy reference.
// Malformed values are left to Validate's supersededByFormat rule.
func lintSupersededByTarget(idx corpusIndex, a *ADR) []Finding {
	fm := a.Frontmatter
	if fm.Status != "superseded" || fm.SupersededBy == "" {
		return nil
	}
	ref, ok := ParseAdrRefValue(fm.SupersededBy)
	if !ok {
		return nil
	}
	return lintRefTarget(idx, ref, "supersededBy", fm.SupersededBy)
}

// lintBodyLinks reports body reference problems. Relative same-directory links
// must point to an existing file (bodyLinkTargetNotFound). Canonical adr://
// destinations are resolved with the N-08 rules and additionally flagged with
// bodyLinkNotRelative because a stored body must use the relative form; the
// repository rewrites that form on the next save. Fenced code blocks are
// skipped by the shared walker.
func lintBodyLinks(idx corpusIndex, a *ADR) []Finding {
	var findings []Finding
	seen := map[string]bool{}
	add := func(f Finding) {
		key := f.Code + "|" + strings.ToLower(f.Target)
		if seen[key] {
			return
		}
		seen[key] = true
		findings = append(findings, f)
	}

	bodylinks.Scan(a.Body, func(m bodylinks.LinkMatch) {
		dest := m.Destination
		if looksLikeAttachment(dest) {
			for _, f := range lintAttachmentDestination(idx, a.Frontmatter.ID, dest) {
				add(f)
			}
			return
		}
		if strings.HasPrefix(strings.ToLower(dest), "adr://") {
			if ref, ok := ParseAdrReference(dest); ok {
				for _, f := range lintRefTarget(idx, ref, "body", dest) {
					add(f)
				}
			}
			add(Finding{
				Severity: SeverityWarning,
				Code:     "bodyLinkNotRelative",
				Field:    "body",
				Target:   dest,
				Message:  "a stored body link uses the adr:// form; saving through the tool rewrites it to a relative link",
			})
			return
		}
		if ids := bodylinks.WebURLUUIDs(dest); len(ids) > 0 {
			var corpusIDs []string
			for _, id := range ids {
				if len(idx.byUUID[id]) > 0 {
					corpusIDs = append(corpusIDs, id)
				}
			}
			switch len(corpusIDs) {
			case 0:
				// A web URL to a foreign project or an ordinary page.
			case 1:
				id := corpusIDs[0]
				targets := idx.byUUID[id]
				suggestion := "use the adr:// form instead"
				title := id
				if len(targets) > 0 {
					title = targets[0].Title
					if slug := KebabCase(title); slug != "" {
						suggestion = fmt.Sprintf("use adr://%s/%s.md instead", id, slug)
					}
				}
				add(Finding{
					Severity: SeverityWarning,
					Code:     "bodyLinkUsesHttpAdrUrl",
					Field:    "body",
					Target:   dest,
					Message:  fmt.Sprintf("link to ADR %q uses a web URL; %s", title, suggestion),
				})
			default:
				add(Finding{
					Severity: SeverityWarning,
					Code:     "bodyLinkAmbiguousAdrUrl",
					Field:    "body",
					Target:   dest,
					Message:  fmt.Sprintf("link contains %d ADRs from this corpus; replace it with one adr:// reference", len(corpusIDs)),
				})
			}
			return
		}
		target := strings.TrimPrefix(dest, "./")
		if strings.Contains(target, "/") || !strings.HasSuffix(strings.ToLower(target), ".md") {
			return
		}
		if idx.byFilename[strings.ToLower(target)] {
			return
		}
		add(Finding{
			Severity: SeverityWarning,
			Code:     "bodyLinkTargetNotFound",
			Field:    "body",
			Target:   dest,
			Message:  fmt.Sprintf("link to %q, which does not exist in this workspace", dest),
		})
	})
	return findings
}

// stripCodeFences removes fenced code blocks (``` or ~~~) so placeholder
// examples inside them are not treated as real links.
func stripCodeFences(body string) string {
	if !strings.Contains(body, "```") && !strings.Contains(body, "~~~") {
		return body
	}
	var lines []string
	fence := ""
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if fence == "" {
			if strings.HasPrefix(trimmed, "```") {
				fence = "```"
				continue
			}
			if strings.HasPrefix(trimmed, "~~~") {
				fence = "~~~"
				continue
			}
			lines = append(lines, line)
		} else if strings.HasPrefix(trimmed, fence) {
			fence = ""
		}
	}
	return strings.Join(lines, "\n")
}

// LintAll validates every ADR in adrs, reports duplicate IDs and titles, and
// applies the corpus-aware rules, returning one ADRFindings entry per ADR that
// has at least one finding, ordered by index.
func LintAll(adrs []*ADR) []ADRFindings {
	return lintAllWithIndex(adrs, newCorpusIndex(adrs, nil))
}

// LintAllWithFilenames runs the corpus lint using the exact on-disk filenames
// (lowercased) so hand-authored title slugs resolve like they do on disk.
func LintAllWithFilenames(adrs []*ADR, filenames map[string]bool) []ADRFindings {
	return lintAllWithIndex(adrs, newCorpusIndex(adrs, filenames))
}

// LintAllWithAttachments runs the corpus lint with the on-disk attachment
// inventory, so missing, cross-ADR, unreferenced, legacy, and malformed
// attachment references are reported.
func LintAllWithAttachments(adrs []*ADR, attachments AttachmentInventory) []ADRFindings {
	return lintAllWithIndex(adrs, newCorpusIndexWithAttachments(adrs, nil, attachments))
}

// LintAllConfigured runs the corpus lint and enforces the project's label
// taxonomy.
func LintAllConfigured(adrs []*ADR, allowed []string) []ADRFindings {
	return lintAllWithIndex(adrs, newCorpusIndexConfigured(adrs, nil, AttachmentInventory{}, allowed))
}

// LintAllWithAttachmentsConfigured is LintAllWithAttachments plus label
// membership checks.
func LintAllWithAttachmentsConfigured(adrs []*ADR, attachments AttachmentInventory, allowed []string) []ADRFindings {
	return lintAllWithIndex(adrs, newCorpusIndexConfigured(adrs, nil, attachments, allowed))
}

func lintAllWithIndex(adrs []*ADR, idx corpusIndex) []ADRFindings {
	uuidToIndex := map[string][]int{}
	for i, a := range adrs {
		if a.Frontmatter.ID != "" {
			uuidToIndex[a.Frontmatter.ID] = append(uuidToIndex[a.Frontmatter.ID], i)
		}
	}

	perADR := make([][]Finding, len(adrs))
	for i, a := range adrs {
		findings := Validate(a)
		findings = append(findings, lintContentRules(a)...)
		if idx.allowedLabels != nil {
			findings = append(findings, lintKnownLabels(a, *idx.allowedLabels)...)
		}
		findings = append(findings, lintCorpusFindings(idx, a)...)
		perADR[i] = findings
	}

	for id, indices := range uuidToIndex {
		if len(indices) > 1 {
			for i := 1; i < len(indices); i++ {
				perADR[indices[i]] = append(perADR[indices[i]], Finding{
					Severity: SeverityError,
					Code:     "duplicateId",
					Field:    "id",
					Message:  fmt.Sprintf("duplicate ID %q", id),
				})
			}
		}
	}

	adrIndex := map[string]int{}
	for i, a := range adrs {
		if id := strings.ToLower(a.Frontmatter.ID); id != "" {
			if _, ok := adrIndex[id]; !ok {
				adrIndex[id] = i
			}
		}
	}
	var synthetic []ADRFindings
	for owner, names := range idx.attachments.Owners {
		for name := range names {
			key := owner + "/" + name
			if idx.attachmentRefs[key] {
				continue
			}
			finding := Finding{
				Severity: SeverityError,
				Code:     "attachmentUnreferenced",
				Field:    "attachment",
				Target:   "attachments/" + key,
				Message:  fmt.Sprintf("attachment %q is not referenced by any ADR body", key),
			}
			if i, ok := adrIndex[owner]; ok {
				perADR[i] = append(perADR[i], finding)
			} else {
				synthetic = append(synthetic, ADRFindings{Index: -1, Path: "attachments/" + key, Findings: []Finding{finding}})
			}
		}
	}
	for _, legacy := range idx.attachments.Legacy {
		finding := Finding{
			Severity: SeverityError,
			Code:     "attachmentLegacyLayout",
			Field:    "attachment",
			Target:   "attachments/" + legacy,
			Message:  fmt.Sprintf("attachment %q uses the legacy flat layout", legacy),
		}
		synthetic = append(synthetic, ADRFindings{Index: -1, Path: "attachments/" + legacy, Findings: []Finding{finding}})
	}

	var results []ADRFindings
	for i, findings := range perADR {
		if len(findings) > 0 {
			sortFindings(findings)
			results = append(results, ADRFindings{ADR: adrs[i], Index: i, Findings: findings})
		}
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].Index < results[j].Index
	})

	return append(results, synthetic...)
}

// LintOne validates the single ADR identified by uuid, also reporting any
// duplicate IDs or titles among adrs and applying the corpus-aware rules. It
// returns nil if the ADR is not found or has no findings.
func LintOne(adrs []*ADR, uuid string) []ADRFindings {
	return lintOneWithIndex(adrs, newCorpusIndex(adrs, nil), uuid)
}

// LintOneWithAttachments validates one ADR with the attachment inventory.
func LintOneWithAttachments(adrs []*ADR, uuid string, attachments AttachmentInventory) []ADRFindings {
	return lintOneWithIndex(adrs, newCorpusIndexWithAttachments(adrs, nil, attachments), uuid)
}

// LintOneConfigured runs the single-ADR lint and enforces the label taxonomy.
func LintOneConfigured(adrs []*ADR, uuid string, allowed []string) []ADRFindings {
	return lintOneWithIndex(adrs, newCorpusIndexConfigured(adrs, nil, AttachmentInventory{}, allowed), uuid)
}

// LintOneWithAttachmentsConfigured is LintOneWithAttachments plus label
// membership checks.
func LintOneWithAttachmentsConfigured(adrs []*ADR, uuid string, attachments AttachmentInventory, allowed []string) []ADRFindings {
	return lintOneWithIndex(adrs, newCorpusIndexConfigured(adrs, nil, attachments, allowed), uuid)
}

func lintOneWithIndex(adrs []*ADR, idx corpusIndex, uuid string) []ADRFindings {
	var target *ADR
	targetIdx := -1
	for i, a := range adrs {
		if a.Frontmatter.ID == uuid {
			target = a
			targetIdx = i
			break
		}
	}
	if target == nil {
		return nil
	}

	findings := Validate(target)
	findings = append(findings, lintContentRules(target)...)
	if idx.allowedLabels != nil {
		findings = append(findings, lintKnownLabels(target, *idx.allowedLabels)...)
	}
	findings = append(findings, lintCorpusFindings(idx, target)...)
	if owner := strings.ToLower(target.Frontmatter.ID); owner != "" {
		for name := range idx.attachments.Owners[owner] {
			key := owner + "/" + name
			if idx.attachmentRefs[key] {
				continue
			}
			findings = append(findings, Finding{
				Severity: SeverityError,
				Code:     "attachmentUnreferenced",
				Field:    "attachment",
				Target:   "attachments/" + key,
				Message:  fmt.Sprintf("attachment %q is not referenced by any ADR body", key),
			})
		}
	}

	for i, a := range adrs {
		if i != targetIdx && a.Frontmatter.ID == uuid {
			findings = append(findings, Finding{
				Severity: SeverityError,
				Code:     "duplicateId",
				Field:    "id",
				Message:  fmt.Sprintf("duplicate ID %q", uuid),
			})
		}
	}

	sortFindings(findings)

	if len(findings) == 0 {
		return nil
	}

	return []ADRFindings{{ADR: target, Index: targetIdx, Findings: findings}}
}

// LintOneInFlight validates the in-flight ADR a against the on-disk corpus.
// When replace is true the in-flight ADR replaces the existing ADR with the
// same UUID (update semantics); otherwise it is appended (create semantics),
// so a colliding ID or title surfaces as a duplicate. It runs Validate plus the
// corpus-aware rules against the reconstructed corpus and returns the findings,
// or nil when the ADR is clean.
func LintOneInFlight(corpus *Corpus, a *ADR, replace bool) []Finding {
	return lintInFlight(corpus, a, replace, nil, AttachmentInventory{}, nil)
}

// LintOneInFlightWithAttachments validates an in-flight ADR with the on-disk
// attachment inventory, so a missing or cross-ADR attachment link blocks the
// write.
func LintOneInFlightWithAttachments(corpus *Corpus, a *ADR, replace bool, attachments AttachmentInventory) []Finding {
	return lintInFlight(corpus, a, replace, nil, attachments, nil)
}

// LintOneInFlightConfigured validates an in-flight ADR and enforces the
// project's label taxonomy.
func LintOneInFlightConfigured(corpus *Corpus, a *ADR, replace bool, allowed []string) []Finding {
	return lintInFlight(corpus, a, replace, nil, AttachmentInventory{}, &allowed)
}

// LintOneInFlightWithAttachmentsConfigured is
// LintOneInFlightWithAttachments plus label membership checks.
func LintOneInFlightWithAttachmentsConfigured(corpus *Corpus, a *ADR, replace bool, attachments AttachmentInventory, allowed []string) []Finding {
	return lintInFlight(corpus, a, replace, nil, attachments, &allowed)
}

// LintInFlightWith validates a against the corpus extended with related
// in-flight documents. Supersede needs this: the old ADR's supersededBy points
// at the new ADR, which exists only inside the same proposal.
func LintInFlightWith(corpus *Corpus, a *ADR, replace bool, also []*ADR) []Finding {
	return lintInFlight(corpus, a, replace, also, AttachmentInventory{}, nil)
}

// LintInFlightConfigured is LintInFlightWith plus label membership checks.
func LintInFlightConfigured(corpus *Corpus, a *ADR, replace bool, also []*ADR, allowed []string) []Finding {
	return lintInFlight(corpus, a, replace, also, AttachmentInventory{}, &allowed)
}

// LintInFlightWithAttachmentsConfigured validates a against the corpus extended
// with related in-flight documents, the on-disk attachment inventory, and the
// project's label taxonomy. It is the complete in-flight check shared by the
// HTTP API and the AI change-set flows.
func LintInFlightWithAttachmentsConfigured(corpus *Corpus, a *ADR, replace bool, also []*ADR, attachments AttachmentInventory, allowed []string) []Finding {
	return lintInFlight(corpus, a, replace, also, attachments, &allowed)
}

func lintInFlight(corpus *Corpus, a *ADR, replace bool, also []*ADR, attachments AttachmentInventory, allowedLabels *[]string) []Finding {
	adrs := make([]*ADR, 0, len(corpus.adrs)+1+len(also))
	replaced := false
	for _, existing := range corpus.adrs {
		if replace && !replaced && a.Frontmatter.ID != "" && existing.Frontmatter.ID == a.Frontmatter.ID {
			adrs = append(adrs, a)
			replaced = true
			continue
		}
		adrs = append(adrs, existing)
	}
	if !replaced {
		adrs = append(adrs, a)
	}
	adrs = append(adrs, also...)

	var refs map[string]bool
	if corpus.attachmentRefs != nil {
		refs = make(map[string]bool)
		replacedRefs := false
		for _, existing := range corpus.adrs {
			if replace && !replacedRefs && a.Frontmatter.ID != "" && existing.Frontmatter.ID == a.Frontmatter.ID {
				replacedRefs = true
				continue
			}
			for key := range corpus.attachmentRefs[existing] {
				refs[key] = true
			}
		}
		addBodyAttachmentRefs(a.Body, refs)
		for _, other := range also {
			if other != nil {
				addBodyAttachmentRefs(other.Body, refs)
			}
		}
	}
	idx := buildCorpusIndexWithRefs(adrs, corpus.byFilename, attachments, allowedLabels, refs)
	findings := Validate(a)
	findings = append(findings, lintContentRules(a)...)
	if idx.allowedLabels != nil {
		findings = append(findings, lintKnownLabels(a, *idx.allowedLabels)...)
	}
	findings = append(findings, lintCorpusFindings(idx, a)...)

	dupCount := 0
	for _, existing := range adrs {
		if a.Frontmatter.ID != "" && existing.Frontmatter.ID == a.Frontmatter.ID {
			dupCount++
		}
	}
	if dupCount > 1 {
		findings = append(findings, Finding{
			Severity: SeverityError,
			Code:     "duplicateId",
			Field:    "id",
			Message:  fmt.Sprintf("duplicate ID %q", a.Frontmatter.ID),
		})
	}

	sortFindings(findings)

	if len(findings) == 0 {
		return nil
	}
	return findings
}

// sortFindings orders findings line-first (with Line 0 findings last) to keep
// output stable across runs.
func sortFindings(findings []Finding) {
	sort.Slice(findings, func(a, b int) bool {
		if findings[a].Line == 0 && findings[b].Line != 0 {
			return false
		}
		if findings[a].Line != 0 && findings[b].Line == 0 {
			return true
		}
		return findings[a].Line < findings[b].Line
	})
}
