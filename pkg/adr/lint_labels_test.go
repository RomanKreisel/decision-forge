package adr

import "testing"

func TestLintKnownLabelsFlagsUnknownAndBlank(t *testing.T) {
	a := &ADR{
		Frontmatter: Frontmatter{
			Labels: []string{" Security ", "Unknown", "", "security"},
		},
	}
	findings := lintKnownLabels(a, []string{"Security"})

	unknown := findingsByCode(findings, "unknownLabel")
	if len(unknown) != 2 {
		t.Fatalf("unknownLabel findings = %+v, want two (Unknown and security)", unknown)
	}
	targets := map[string]bool{}
	for _, finding := range unknown {
		targets[finding.Target] = true
		if finding.Severity != SeverityError {
			t.Errorf("unknownLabel severity = %q, want error", finding.Severity)
		}
		if finding.Field != "labels" {
			t.Errorf("unknownLabel field = %q, want labels", finding.Field)
		}
	}
	if !targets["Unknown"] || !targets["security"] {
		t.Errorf("unknownLabel targets = %v, want Unknown and security", targets)
	}

	blank := findingsByCode(findings, "blankLabel")
	if len(blank) != 1 {
		t.Fatalf("blankLabel findings = %+v, want one", blank)
	}
	if blank[0].Severity != SeverityError || blank[0].Field != "labels" {
		t.Errorf("blankLabel = %+v, want an error on labels", blank[0])
	}
}

func TestLintKnownLabelsTrimsForMembership(t *testing.T) {
	a := &ADR{Frontmatter: Frontmatter{Labels: []string{" Security "}}}
	if findings := lintKnownLabels(a, []string{" Security "}); len(findings) != 0 {
		t.Fatalf("findings = %+v, want none after trimming both sides", findings)
	}
}

func TestLintAllWithoutLabelsSkipsLabelChecks(t *testing.T) {
	a := &ADR{
		Frontmatter: Frontmatter{
			ID:     "11111111-1111-4111-8111-111111111111",
			Status: "accepted",
			Date:   "2026-12-06",
			Labels: []string{"NotInAnyProject"},
		},
		Title: "Legacy lint",
		Body:  "Body.\n",
	}
	for _, finding := range LintAll([]*ADR{a}) {
		for _, f := range finding.Findings {
			if f.Code == "unknownLabel" || f.Code == "blankLabel" {
				t.Fatalf("unconfigured LintAll reported a label finding: %+v", f)
			}
		}
	}
}

func TestLintAllConfiguredEnforcesLabels(t *testing.T) {
	a := &ADR{
		Frontmatter: Frontmatter{
			ID:     "11111111-1111-4111-8111-111111111111",
			Status: "accepted",
			Date:   "2026-12-06",
			Labels: []string{"Security", "Bogus"},
		},
		Title: "Configured lint",
		Body:  "Body.\n",
	}
	results := LintAllConfigured([]*ADR{a}, []string{"Security"})
	if len(results) != 1 {
		t.Fatalf("results = %+v, want one entry", results)
	}
	unknown := findingsByCode(results[0].Findings, "unknownLabel")
	if len(unknown) != 1 || unknown[0].Target != "Bogus" {
		t.Fatalf("unknownLabel findings = %+v, want Bogus", unknown)
	}
}

func TestLintOneConfiguredEnforcesLabels(t *testing.T) {
	a := &ADR{
		Frontmatter: Frontmatter{
			ID:     "11111111-1111-4111-8111-111111111111",
			Status: "accepted",
			Date:   "2026-12-06",
			Labels: []string{"Bogus"},
		},
		Title: "Configured single lint",
		Body:  "Body.\n",
	}
	results := LintOneConfigured([]*ADR{a}, a.Frontmatter.ID, []string{"Security"})
	if len(results) != 1 {
		t.Fatalf("results = %+v, want one entry", results)
	}
	if unknown := findingsByCode(results[0].Findings, "unknownLabel"); len(unknown) != 1 || unknown[0].Target != "Bogus" {
		t.Fatalf("unknownLabel findings = %+v, want Bogus", unknown)
	}
}
