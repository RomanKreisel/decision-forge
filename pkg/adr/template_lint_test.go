package adr

import (
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adrtemplate"
)

func findingCodes(findings []Finding) []string {
	codes := make([]string, 0, len(findings))
	for _, f := range findings {
		codes = append(codes, f.Code)
	}
	return codes
}

func hasCode(findings []Finding, code string) bool {
	for _, f := range findings {
		if f.Code == code {
			return true
		}
	}
	return false
}

func TestLintTemplate_DefaultIsClean(t *testing.T) {
	findings := LintTemplate(adrtemplate.Content)
	if len(findings) != 0 {
		t.Fatalf("default template findings = %+v, want none", findings)
	}
}

func TestLintTemplate_ReportsParseErrors(t *testing.T) {
	findings := LintTemplate([]byte("# no frontmatter\n"))
	if len(findings) != 1 || findings[0].Code != "templateParseError" {
		t.Fatalf("findings = %+v, want a single templateParseError", findings)
	}
	if findings[0].Severity != SeverityError {
		t.Errorf("severity = %q, want %q", findings[0].Severity, SeverityError)
	}
}

func TestLintTemplate_RequiresIdPlaceholder(t *testing.T) {
	content := strings.Replace(string(adrtemplate.Content), TemplateIDPlaceholder, "11111111-1111-4111-8111-111111111111", 1)
	findings := LintTemplate([]byte(content))
	if !hasCode(findings, "templateMissingIdPlaceholder") {
		t.Fatalf("findings = %v, want templateMissingIdPlaceholder", findingCodes(findings))
	}
}

func TestLintTemplate_WarnsAboutMissingDateAndTitlePlaceholders(t *testing.T) {
	content := strings.Replace(string(adrtemplate.Content), TemplateDatePlaceholder, "2026-01-01", 1)
	content = strings.Replace(content, TemplateTitlePlaceholder, "Fixed Title", 1)
	findings := LintTemplate([]byte(content))
	if !hasCode(findings, "templateMissingDatePlaceholder") {
		t.Errorf("findings = %v, want templateMissingDatePlaceholder", findingCodes(findings))
	}
	if !hasCode(findings, "templateMissingTitlePlaceholder") {
		t.Errorf("findings = %v, want templateMissingTitlePlaceholder", findingCodes(findings))
	}
}

func TestLintTemplate_ReportsMissingStructure(t *testing.T) {
	content := `---
id: "<uuid-v4>"
date: <YYYY-MM-DD>
---
`
	findings := LintTemplate([]byte(content))
	if !hasCode(findings, "titleRequired") {
		t.Errorf("findings = %v, want titleRequired", findingCodes(findings))
	}
	if !hasCode(findings, "statusRequired") {
		t.Errorf("findings = %v, want statusRequired", findingCodes(findings))
	}
	if !hasCode(findings, "decisionMakersRequired") {
		t.Errorf("findings = %v, want decisionMakersRequired", findingCodes(findings))
	}
}

func TestLintTemplate_ReportsAdditionalH1(t *testing.T) {
	content := `---
id: "<uuid-v4>"
status: "<status>"
date: <YYYY-MM-DD>
decision-makers:
  - name: "<Full Name>"
    email: "<email@example.com>"

---

# <concise statement of what was decided>

## Context

# Another heading

More.
`
	findings := LintTemplate([]byte(content))
	if !hasCode(findings, "titleMultiple") {
		t.Fatalf("findings = %v, want titleMultiple", findingCodes(findings))
	}
}
