package adr

import (
	"fmt"
	"strings"
)

// looksLikeAttachment reports whether a destination is one of the two
// attachment forms. It is deliberately broader than ParseAttachmentRef so a
// malformed attachment link is reported instead of being treated as an ADR
// link.
func looksLikeAttachment(destination string) bool {
	d := strings.ToLower(strings.TrimSpace(destination))
	return strings.HasPrefix(d, "attachments/") || strings.HasPrefix(d, "adr://attachment/")
}

// lintAttachmentDestination validates one attachment link in a body.
func lintAttachmentDestination(idx corpusIndex, currentID, destination string) []Finding {
	ref, ok := ParseAttachmentRef(destination)
	if !ok {
		return []Finding{{
			Severity: SeverityError,
			Code:     "attachmentMalformedRef",
			Field:    "body",
			Target:   destination,
			Message:  fmt.Sprintf("attachment reference %q is malformed", destination),
		}}
	}
	owner := strings.ToLower(ref.Owner)
	var findings []Finding
	if !strings.EqualFold(currentID, owner) {
		findings = append(findings, Finding{
			Severity: SeverityError,
			Code:     "attachmentCrossAdr",
			Field:    "body",
			Target:   ref.Path(),
			Message:  fmt.Sprintf("attachment %q belongs to another ADR; duplicate it into this ADR instead", ref.Path()),
		})
	}
	if len(idx.byUUID[owner]) == 0 {
		findings = append(findings, Finding{
			Severity: SeverityError,
			Code:     "attachmentOwnerNotFound",
			Field:    "body",
			Target:   ref.Path(),
			Message:  fmt.Sprintf("attachment owner %q is not in the corpus", owner),
		})
		return findings
	}
	if idx.attachments.Owners != nil && !idx.attachments.Owners[owner][ref.Name] {
		findings = append(findings, Finding{
			Severity: SeverityError,
			Code:     "attachmentTargetNotFound",
			Field:    "body",
			Target:   ref.Path(),
			Message:  fmt.Sprintf("attachment %q is missing", ref.Path()),
		})
	}
	return findings
}
