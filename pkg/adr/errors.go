package adr

import "errors"

// ErrIDImmutable is returned when an Update attempts to change the ADR's UUID.
var ErrIDImmutable = errors.New("ADR id is immutable")

// ErrUnresolvedBodyLink is returned when a write would persist an adr:// body
// link that cannot be mapped to a relative on-disk path. Stored Markdown must
// keep working in plain editors, so the write fails instead of storing a
// non-functional reference.
var ErrUnresolvedBodyLink = errors.New("body contains an adr:// link that cannot be stored on disk")

// ErrUnresolvedSupersededBy is returned when supersededBy cannot be mapped to
// a relative filename in the current corpus.
var ErrUnresolvedSupersededBy = errors.New("supersededBy cannot be stored as a relative filename")

// ErrNotFound is returned when an ADR with the given UUID cannot be found.
var ErrNotFound = errors.New("ADR not found")

// ErrLossyWrite reports a write that would drop frontmatter content the model
// does not understand (comments, unknown keys, or scalar styles).
var ErrLossyWrite = errors.New("write would discard unmodeled frontmatter content")

// StateDirName is the project state directory DecisionForge owns.
const StateDirName = ".decision-forge"

// AttachmentsDirName is the attachment directory below the ADR directory.
const AttachmentsDirName = "attachments"

// ErrPreconditionRequired is returned when a mutating call omits the If-Match
// ETag. The API maps it to 428.
var ErrPreconditionRequired = errors.New("If-Match header is required for this operation")

// ErrAlreadyExists is returned when creating an ADR whose filename already
// exists.
var ErrAlreadyExists = errors.New("ADR already exists")
