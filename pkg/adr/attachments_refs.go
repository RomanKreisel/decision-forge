package adr

import (
	"github.com/romankreisel/decision-forge/pkg/adr/bodylinks"
)

// AttachmentRef is one parsed attachment destination. It is an alias for the
// leaf-package type so callers do not depend on bodylinks directly.
type AttachmentRef = bodylinks.AttachmentRef

// WalkBodyAttachmentRefs visits every attachment reference in a body. It
// accepts both the relative `attachments/<adr-uuid>/<name>` form and the
// canonical `adr://attachment/<adr-uuid>/<name>` form.
func WalkBodyAttachmentRefs(body string, fn func(ref AttachmentRef)) {
	if fn == nil {
		return
	}
	bodylinks.Scan(body, func(m bodylinks.LinkMatch) {
		if ref, ok := bodylinks.ParseAttachmentRef(m.Destination); ok {
			fn(ref)
		}
	})
}

// WalkBodyAttachments visits attachment filenames referenced by a body. It is
// the filename-only compatibility helper; new code should use
// WalkBodyAttachmentRefs so it also sees the owner.
func WalkBodyAttachments(body string, fn func(filename string)) {
	if fn == nil {
		return
	}
	WalkBodyAttachmentRefs(body, func(ref AttachmentRef) { fn(ref.Name) })
}

// ParseAttachmentRef parses one attachment destination.
func ParseAttachmentRef(destination string) (AttachmentRef, bool) {
	return bodylinks.ParseAttachmentRef(destination)
}

// AttachmentFilename extracts the stored filename from an attachment
// destination. It is the filename-only compatibility helper.
func AttachmentFilename(destination string) (string, bool) {
	ref, ok := bodylinks.ParseAttachmentRef(destination)
	if !ok {
		return "", false
	}
	return ref.Name, true
}
