package adr

import (
	"errors"
	"strings"
)

var (
	// ErrAttachmentTooLarge reports an upload over the configured limit.
	ErrAttachmentTooLarge = errors.New("attachment exceeds the maximum size")
	// ErrAttachmentUnsupported is retained for API compatibility; unknown
	// types are now stored as non-inline downloads.
	ErrAttachmentUnsupported = errors.New("attachment type is not supported")
	// ErrAttachmentNotFound reports a missing attachment or one owned by another ADR.
	ErrAttachmentNotFound = errors.New("attachment not found")
	// ErrAttachmentInvalid reports an invalid filename or ownership reference.
	ErrAttachmentInvalid = errors.New("invalid attachment")
	// ErrAttachmentConflict reports a checked attachment write against a stale hash.
	ErrAttachmentConflict = errors.New("attachment was modified")
)

// Attachment is one stored file owned by an ADR.
type Attachment struct {
	Owner       string
	Filename    string
	Size        int64
	ContentType string
	Hash        string
	Inline      bool
}

// Ref returns the canonical API reference for the attachment.
func (a Attachment) Ref() string {
	return "adr://attachment/" + strings.ToLower(a.Owner) + "/" + a.Filename
}

// Path returns the on-disk relative path for the attachment.
func (a Attachment) Path() string {
	return "attachments/" + strings.ToLower(a.Owner) + "/" + a.Filename
}

// AttachmentInventory is the on-disk attachment state used by lint and
// cleanup. Owners maps a lowercased ADR UUID to its stored filenames; Legacy
// lists flat files directly under attachments/ from the pre-folder model.
type AttachmentInventory struct {
	Owners map[string]map[string]bool
	Legacy []string
}
