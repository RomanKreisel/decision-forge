package adr

import "testing"

func findingsByCode(findings []Finding, code string) []Finding {
	var out []Finding
	for _, finding := range findings {
		if finding.Code == code {
			out = append(out, finding)
		}
	}
	return out
}

func TestLintContentRules_ConflictMarkers(t *testing.T) {
	a, err := ParseBytes([]byte(`---
id: 11111111-1111-4111-8111-111111111111
status: proposed
date: 2026-11-18
---

# Conflicted

## Context

<<<<<<< HEAD
ours
=======
theirs
>>>>>>> branch
`))
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}

	findings := findingsByCode(lintContentRules(a), "mergeConflictMarker")
	if len(findings) != 1 {
		t.Fatalf("findings = %+v, want exactly one mergeConflictMarker", findings)
	}
	if findings[0].Severity != SeverityError {
		t.Errorf("severity = %q, want error", findings[0].Severity)
	}
	if findings[0].Line == 0 {
		t.Errorf("line = 0, want the opening marker line")
	}
}

func TestLintContentRules_ConflictMarkerAtStartOfBody(t *testing.T) {
	content := "---\nid: 11111111-1111-4111-8111-111111111111\nstatus: proposed\ndate: 2026-11-18\n---\n\n# Conflicted At Start\n\n" +
		"<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> branch\n"
	a, err := ParseBytes([]byte(content))
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	findings := findingsByCode(lintContentRules(a), "mergeConflictMarker")
	if len(findings) != 1 {
		t.Fatalf("findings = %+v, want one mergeConflictMarker at the start of the body", findings)
	}
}

func TestLintInFlightReportsMergeConflictMarkers(t *testing.T) {
	dir := setupOrgDir(t)
	repo := NewFSAdrRepository(dir)
	corpus, err := NewCorpus(repo)
	if err != nil {
		t.Fatalf("NewCorpus: %v", err)
	}

	a := buildADR("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "Conflicted", "proposed", "",
		"<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> branch\n")
	findings := LintOneInFlight(corpus, a, false)
	if findFinding(t, findings, "mergeConflictMarker") == nil {
		t.Fatal("LintOneInFlight accepted an ADR body with merge-conflict markers")
	}
}

func TestLintContentRules_IgnoresMarkersInsideCodeFences(t *testing.T) {
	a, err := ParseBytes([]byte(`---
id: 11111111-1111-4111-8111-111111111111
status: proposed
date: 2026-11-18
---

# Example

` + "```" + `
<<<<<<< HEAD
ours
=======
theirs
>>>>>>> branch
` + "```" + `
`))
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	if findings := findingsByCode(lintContentRules(a), "mergeConflictMarker"); len(findings) != 0 {
		t.Fatalf("findings = %+v, want none inside a fenced block", findings)
	}
}

func TestLintContentRules_IgnoresLoneSetextUnderline(t *testing.T) {
	a, err := ParseBytes([]byte(`---
id: 11111111-1111-4111-8111-111111111111
status: proposed
date: 2026-11-18
---

# Heading

Title
=======

Body.
`))
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	if findings := findingsByCode(lintContentRules(a), "mergeConflictMarker"); len(findings) != 0 {
		t.Fatalf("findings = %+v, want none for a setext underline", findings)
	}
}

func TestLintContentRules_UnknownFrontmatterKeyIsAWarning(t *testing.T) {
	a, err := ParseBytes([]byte(`---
id: 11111111-1111-4111-8111-111111111111
status: proposed
date: 2026-11-18
deciders: "Team Platform"
---

# Extra frontmatter

Body.
`))
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}

	findings := findingsByCode(lintContentRules(a), "unknownFrontmatterKey")
	if len(findings) != 1 {
		t.Fatalf("findings = %+v, want one unknownFrontmatterKey", findings)
	}
	if findings[0].Severity != SeverityWarning {
		t.Errorf("severity = %q, want warning", findings[0].Severity)
	}
	if findings[0].Field != "deciders" {
		t.Errorf("field = %q, want deciders", findings[0].Field)
	}
}

func TestLintContentRules_ModeledKeysAreNotReported(t *testing.T) {
	a, err := ParseBytes([]byte(`---
id: 11111111-1111-4111-8111-111111111111
status: proposed
supersededBy: ""
date: 2026-11-18
decision-makers:
  - name: Test
    email: test@example.com

notes: ""
---

# Clean frontmatter

Body.
`))
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	if findings := findingsByCode(lintContentRules(a), "unknownFrontmatterKey"); len(findings) != 0 {
		t.Fatalf("findings = %+v, want none for modeled keys", findings)
	}
}
