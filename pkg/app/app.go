// Package app holds DecisionForge's application-layer ADR use cases shared by
// the HTTP API and the AI tool adapters. It coordinates reference
// normalization, in-flight lint, and the finding policy that decides whether a
// draft may be written. It contains no transport, AI provider, or filesystem
// mechanics; callers supply the repository and the project facts.
package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adr"
)

// Repo is the ADR repository surface the application layer needs. It is a
// subset of the filesystem repository and the seam a database repository will
// implement later.
type Repo interface {
	adr.AdrRepository
	// Dir returns the ADR directory root used for filenames.
	Dir() string
	// FilePath returns the absolute path of an existing ADR by UUID.
	FilePath(uuid string) (string, error)
}

// SlugLookupProvider is an optional repository capability that returns a
// cached slug lookup without loading ADR bodies. RelativizeDraft uses it when
// available so validation and writes avoid a full-body corpus scan.
type SlugLookupProvider interface {
	SlugLookup(override *adr.ADR) (adr.SlugLookup, error)
}

// MetadataCorpusProvider is an optional repository capability that returns a
// metadata-backed corpus with cached attachment refs. LintDrafts uses it when
// available so in-flight validation does not scan every ADR body.
type MetadataCorpusProvider interface {
	MetadataCorpus() (*adr.Corpus, error)
}

// Draft is one ADR being validated or written. Replace selects update
// semantics (the draft replaces the existing ADR with the same UUID) over
// create semantics (the draft is appended to the corpus).
type Draft struct {
	ADR     *adr.ADR
	Replace bool
}

// DraftsFromChangeSet returns the drafts a planned change set will write, with
// update semantics for planned updates and create semantics for planned
// creates.
func DraftsFromChangeSet(plan *adr.ChangeSetPlan) []Draft {
	if plan == nil {
		return nil
	}
	replaces := make(map[string]bool, len(plan.Files))
	for _, file := range plan.Files {
		replaces[strings.ToLower(file.UUID)] = file.Operation == adr.OpUpdate
	}
	drafts := make([]Draft, 0, len(plan.Resulting))
	for _, a := range plan.Resulting {
		replace := false
		if a != nil {
			replace = replaces[strings.ToLower(a.Frontmatter.ID)]
		}
		drafts = append(drafts, Draft{ADR: a, Replace: replace})
	}
	return drafts
}

// RelativizeDraft rewrites the draft's API-form references (body links and
// supersededBy) to their relative on-disk forms against the current corpus
// plus the draft itself and any other in-flight drafts. Unresolved references
// are left in place for in-flight lint to report as findings; it returns an
// error only when the corpus itself cannot be loaded.
func RelativizeDraft(repo Repo, adapter adr.BodyLinkAdapter, a *adr.ADR, also ...*adr.ADR) error {
	if a == nil {
		return fmt.Errorf("draft is nil")
	}
	var lookup adr.SlugLookup
	if provider, ok := repo.(SlugLookupProvider); ok {
		var err error
		lookup, err = provider.SlugLookup(a)
		if err != nil {
			return fmt.Errorf("load corpus for reference normalization: %w", err)
		}
		for _, other := range also {
			lookup.Add(other)
		}
	} else {
		adrs, err := repo.All()
		if err != nil {
			return fmt.Errorf("load corpus for reference normalization: %w", err)
		}
		lookup = adr.NewSlugLookup(adrs)
		lookup.Add(a)
		for _, other := range also {
			lookup.Add(other)
		}
	}
	adr.RelativizeReferences(a, lookup, adapter)
	return nil
}

// LintDraft validates one draft against the current corpus extended with the
// other drafts, the project's attachment inventory, and its allowed label
// taxonomy. Filename findings are included for the path the write will use.
func LintDraft(repo Repo, a *adr.ADR, replace bool, attachments adr.AttachmentInventory, allowedLabels []string) ([]adr.Finding, error) {
	results, err := LintDrafts(repo, []Draft{{ADR: a, Replace: replace}}, attachments, allowedLabels)
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, nil
	}
	return results[0], nil
}

// LintDrafts validates every draft against the current corpus extended with
// the other drafts, the project's attachment inventory, and its allowed label
// taxonomy. Findings are returned in the same order as drafts. Each draft also
// gets the filename-consistency findings for the path its write will use: the
// current file for an update and the canonical filename for a create.
func LintDrafts(repo Repo, drafts []Draft, attachments adr.AttachmentInventory, allowedLabels []string) ([][]adr.Finding, error) {
	var corpus *adr.Corpus
	if provider, ok := repo.(MetadataCorpusProvider); ok {
		var err error
		corpus, err = provider.MetadataCorpus()
		if err != nil {
			return nil, fmt.Errorf("load corpus for validation: %w", err)
		}
	} else {
		var err error
		corpus, err = adr.NewCorpus(repo)
		if err != nil {
			return nil, fmt.Errorf("load corpus for validation: %w", err)
		}
	}
	results := make([][]adr.Finding, len(drafts))
	for i, draft := range drafts {
		if draft.ADR == nil {
			continue
		}
		also := make([]*adr.ADR, 0, len(drafts)-1)
		for j, other := range drafts {
			if j != i && other.ADR != nil {
				also = append(also, other.ADR)
			}
		}
		findings := adr.LintInFlightWithAttachmentsConfigured(corpus, draft.ADR, draft.Replace, also, attachments, allowedLabels)
		if path := draftPath(repo, draft); path != "" {
			findings = append(findings, adr.FilenameFindings(draft.ADR, path)...)
		}
		results[i] = findings
	}
	return results, nil
}

// draftPath is the path the write will use for the draft: the current file for
// an update and the canonical filename for a create. An update whose UUID does
// not resolve to a file has no path to check.
func draftPath(repo Repo, draft Draft) string {
	if draft.Replace {
		if p, err := repo.FilePath(draft.ADR.Frontmatter.ID); err == nil {
			return p
		}
		return ""
	}
	return filepath.Join(repo.Dir(), adr.CanonicalFilename(draft.ADR))
}

// IsBlockingFinding reports whether a finding refuses a write. Warnings are
// informational. Filename findings are excluded because a title change leaves
// the filename stale until the fixer runs, and attachment findings are
// excluded because attachment state is enforced by the attachment store; both
// are reported to the user without blocking the write.
func IsBlockingFinding(f adr.Finding) bool {
	return f.Severity == adr.SeverityError && f.Field != "filename" && f.Field != "attachment"
}

// HasBlockingError reports whether any finding refuses a write.
func HasBlockingError(findings []adr.Finding) bool {
	for _, f := range findings {
		if IsBlockingFinding(f) {
			return true
		}
	}
	return false
}

// BlockingErrors returns the findings that refuse a write, preserving order.
func BlockingErrors(findings []adr.Finding) []adr.Finding {
	var out []adr.Finding
	for _, f := range findings {
		if IsBlockingFinding(f) {
			out = append(out, f)
		}
	}
	return out
}

// IsDuplicateConflict reports an identity conflict (a duplicate UUID or title),
// which transports map to 409 rather than a field validation error.
func IsDuplicateConflict(findings []adr.Finding) bool {
	for _, f := range findings {
		if f.Severity == adr.SeverityError && (f.Code == "duplicateId" || f.Code == "duplicateTitle") {
			return true
		}
	}
	return false
}
