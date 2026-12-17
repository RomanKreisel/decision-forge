package adr

import (
	"github.com/romankreisel/decision-forge/pkg/adr/bodylinks"
	"github.com/romankreisel/decision-forge/pkg/etag"
)

// ETag is an opaque content hash used to detect changes to an ADR.
type ETag string

// ComputeETag returns the bare SHA-256 hex hash of data as an ETag.
func ComputeETag(data []byte) ETag {
	return ETag(etag.Compute(data))
}

// ConflictError reports that an update or delete cannot proceed because the
// resource has been modified since the client last read it.
type ConflictError struct {
	UUID string
}

func (e *ConflictError) Error() string {
	return "conflict: ADR " + e.UUID + " has been modified"
}

// ReferenceLookup resolves ADR references for body-link canonicalization.
type ReferenceLookup = bodylinks.Lookup

// BodyLinkAdapter canonicalizes and relativizes body links.
type BodyLinkAdapter interface {
	Canonicalize(body string, lookup ReferenceLookup) string
	Relativize(body string, lookup ReferenceLookup) string
}

// RepoOption configures an FSAdrRepository.
type RepoOption func(*FSAdrRepository)

// WithBodyLinkAdapter injects a body-link adapter.
func WithBodyLinkAdapter(adapter BodyLinkAdapter) RepoOption {
	return func(r *FSAdrRepository) {
		if adapter != nil {
			r.bodyLinkAdapter = adapter
		}
	}
}

// AdrRepository provides access to a collection of ADRs.
type AdrRepository interface {
	// All returns every ADR in the repository.
	All() ([]*ADR, error)
	// GetByUUID returns the ADR with the given UUID along with its ETag.
	GetByUUID(uuid string) (*ADR, ETag, error)
	// Create persists a new ADR and returns the stored result.
	Create(adr *ADR) (*ADR, error)
	// Update replaces an existing ADR. The ifMatch ETag must match the current
	// on-disk content hash; on mismatch a *ConflictError is returned.
	Update(uuid string, adr *ADR, ifMatch ETag) (*ADR, ETag, error)
	// Delete removes the ADR with the given UUID. The ifMatch ETag must match
	// the current on-disk content hash; on mismatch a *ConflictError is returned.
	Delete(uuid string, ifMatch ETag) error
}

// FSAdrOps extends AdrRepository with filesystem-specific operations for ADRs
// stored as files on disk.
type FSAdrOps interface {
	AdrRepository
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
	ValidateFilenameConsistency(a *FSAdr) []Finding
	// ResolveByUUIDPrefix returns the single ADR whose UUID starts with prefix,
	// or an error if there is no match or the prefix is ambiguous.
	ResolveByUUIDPrefix(prefix string) (*ADR, error)
	// PlanChangeSet renders and validates a set of ADR writes without touching
	// the disk.
	PlanChangeSet(changes []Change) (*ChangeSetPlan, error)
	// ApplyChangeSet writes a planned change set with baseline ETag guards.
	ApplyChangeSet(plan *ChangeSetPlan) error
	// FixCorpus reconciles filenames and references; it is the only rename path.
	FixCorpus(opts FixOptions) (*FixReport, error)
}
