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

// AdrRepository provides access to a collection of ADRs.
type AdrRepository interface {
	// All returns every ADR in the repository.
	All() ([]*ADR, error)
	// GetByUUID returns the ADR with the given UUID along with its ETag.
	GetByUUID(uuid string) (*ADR, ETag, error)
	// Create persists a new ADR and returns the stored result.
	Create(adr *ADR) (*ADR, error)
	// Update replaces an existing ADR. The ifMatch ETag must match the current
	// stored content hash; on mismatch a *ConflictError is returned.
	Update(uuid string, adr *ADR, ifMatch ETag) (*ADR, ETag, error)
	// Delete removes the ADR with the given UUID. The ifMatch ETag must match
	// the current stored content hash; on mismatch a *ConflictError is returned.
	Delete(uuid string, ifMatch ETag) error
}

// IndexedRepository is optionally implemented by a repository that exposes the
// stored filenames of its ADRs so corpus indexing can match hand-authored
// slugs. AllIndexed returns every ADR and the lowercased stored filenames.
type IndexedRepository interface {
	AllIndexed() ([]*ADR, map[string]bool, error)
}
