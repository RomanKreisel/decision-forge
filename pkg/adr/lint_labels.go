package adr

import (
	"fmt"
	"strings"
)

// lintKnownLabels reports labels that are blank or not members of the project
// taxonomy. Membership is case-sensitive after trimming surrounding whitespace;
// a blank value is a data defect, not a label.
func lintKnownLabels(a *ADR, allowed []string) []Finding {
	if len(a.Frontmatter.Labels) == 0 {
		return nil
	}
	known := make(map[string]bool, len(allowed))
	for _, label := range allowed {
		known[strings.TrimSpace(label)] = true
	}

	var findings []Finding
	for _, raw := range a.Frontmatter.Labels {
		label := strings.TrimSpace(raw)
		if label == "" {
			findings = append(findings, Finding{
				Severity: SeverityError,
				Code:     "blankLabel",
				Field:    "labels",
				Message:  "label must not be empty",
			})
			continue
		}
		if !known[label] {
			findings = append(findings, Finding{
				Severity: SeverityError,
				Code:     "unknownLabel",
				Field:    "labels",
				Target:   label,
				Message:  fmt.Sprintf("label %q is not defined for this project", label),
			})
		}
	}
	return findings
}
