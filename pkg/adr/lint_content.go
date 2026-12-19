package adr

import (
	"fmt"
	"strings"
)

// lintContentRules reports body and frontmatter problems that do not depend on
// the rest of the corpus: merge-conflict markers and unknown frontmatter keys.
func lintContentRules(a *ADR) []Finding {
	findings := lintConflictMarkers(a)
	for _, key := range a.unknownFrontmatterKeys() {
		findings = append(findings, Finding{
			Severity: SeverityWarning,
			Code:     "unknownFrontmatterKey",
			Field:    key,
			Message:  fmt.Sprintf("frontmatter key %q is not modeled; it is preserved on write", key),
		})
	}
	return findings
}

// lintConflictMarkers reports Git merge-conflict markers outside fenced code
// blocks. A marker set is only reported when all three lines appear, so a
// Markdown setext underline or a horizontal rule is not mistaken for a
// conflict.
func lintConflictMarkers(a *ADR) []Finding {
	lines := strings.Split(a.Body, "\n")
	depth := 0
	start := -1
	hasMiddle := false
	var findings []Finding
	for i, line := range lines {
		trimmed := strings.TrimRight(line, "\r")
		if strings.HasPrefix(strings.TrimSpace(trimmed), "```") {
			if depth == 0 {
				depth = 1
			} else {
				depth = 0
			}
			continue
		}
		if depth > 0 {
			continue
		}
		switch {
		case strings.HasPrefix(trimmed, "<<<<<<<"):
			start = i
			hasMiddle = false
		case strings.HasPrefix(trimmed, "=======") && start >= 0:
			hasMiddle = true
		case strings.HasPrefix(trimmed, ">>>>>>>") && start >= 0:
			if hasMiddle {
				findings = append(findings, Finding{
					Severity: SeverityError,
					Code:     "mergeConflictMarker",
					Field:    "body",
					Line:     start + 1,
					Message:  "merge-conflict markers left in the document",
				})
			}
			start = -1
			hasMiddle = false
		}
	}
	return findings
}
