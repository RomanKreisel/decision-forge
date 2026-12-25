package adrstore

import "github.com/romankreisel/decision-forge/pkg/adr"

// RepoOption configures an FSAdrRepository.
type RepoOption func(*FSAdrRepository)

// WithBodyLinkAdapter injects a body-link adapter.
func WithBodyLinkAdapter(adapter adr.BodyLinkAdapter) RepoOption {
	return func(r *FSAdrRepository) {
		if adapter != nil {
			r.bodyLinkAdapter = adapter
		}
	}
}

// FSAdrOps extends adr.AdrRepository with filesystem-specific operations for
// ADRs stored as files on disk.
type FSAdrOps interface {
	adr.AdrRepository
	// AllWithPaths returns every ADR paired with its on-disk path.
	AllWithPaths() ([]*FSAdr, error)
	// FilePath returns the absolute path of the ADR with the given UUID.
	FilePath(uuid string) (string, error)
	// Filename returns the base filename of the ADR with the given UUID.
	Filename(uuid string) (string, error)
	// ValidateFilename reports whether filename follows the ADR naming convention.
	ValidateFilename(filename string) error
	// ValidateFilenameConsistency reports mismatches between an ADR's filename
	// and its frontmatter.
	ValidateFilenameConsistency(a *FSAdr) []adr.Finding
	// ResolveByUUIDPrefix returns the single ADR whose UUID starts with prefix,
	// or an error if there is no match or the prefix is ambiguous.
	ResolveByUUIDPrefix(prefix string) (*adr.ADR, error)
	// PlanChangeSet renders and validates a set of ADR writes without touching
	// the disk.
	PlanChangeSet(changes []adr.Change) (*adr.ChangeSetPlan, error)
	// ApplyChangeSet writes a planned change set with baseline ETag guards.
	ApplyChangeSet(plan *adr.ChangeSetPlan) error
	// FixCorpus reconciles filenames and references; it is the only rename path.
	FixCorpus(opts adr.FixOptions) (*adr.FixReport, error)
}
