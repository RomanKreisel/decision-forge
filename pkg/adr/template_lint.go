package adr

import (
	"bytes"
	"fmt"
)

// Placeholder tokens that the CLI substitutes when it renders a new ADR from
// the template.
const (
	// TemplateIDPlaceholder is replaced with the new ADR's UUID v4.
	TemplateIDPlaceholder = "<uuid-v4>"
	// TemplateTitlePlaceholder is replaced with the new ADR's title.
	TemplateTitlePlaceholder = "<concise statement of what was decided>"
	// TemplateStatusPlaceholder is replaced with the initial status.
	TemplateStatusPlaceholder = "<status>"
	// TemplateDatePlaceholder is replaced with the creation date.
	TemplateDatePlaceholder = "<YYYY-MM-DD>"
)

// LintTemplate runs the reduced lint rules that make sense for an ADR
// template. Unlike LintAll it does not run corpus or filename rules, and it
// skips value-level validation because template fields legitimately contain
// placeholders. It checks the document structure and the placeholders the CLI
// needs to render a valid ADR.
func LintTemplate(content []byte) []Finding {
	a, err := ParseBytes(content)
	if err != nil {
		return []Finding{{
			Severity: SeverityError,
			Code:     "templateParseError",
			Field:    "template",
			Message:  fmt.Sprintf("template cannot be parsed as an ADR: %v", err),
		}}
	}

	var findings []Finding
	fm := a.Frontmatter

	if fm.ID == "" {
		findings = append(findings, Finding{Severity: SeverityError, Code: "idRequired", Field: "id", Message: "id is required"})
	}
	if a.Title == "" {
		findings = append(findings, Finding{Severity: SeverityError, Code: "titleRequired", Field: "title", Message: "title is required: the body must begin with a single H1 line (# <title>)"})
	} else if hasH1Line(stripCodeFences(a.Body)) {
		findings = append(findings, Finding{Severity: SeverityError, Code: "titleMultiple", Field: "title", Message: "the body must contain exactly one H1 line; found an additional H1 below the title"})
	}
	if fm.Status == "" {
		findings = append(findings, Finding{Severity: SeverityError, Code: "statusRequired", Field: "status", Message: "status is required"})
	}
	if fm.Date == "" {
		findings = append(findings, Finding{Severity: SeverityError, Code: "dateRequired", Field: "date", Message: "date is required"})
	}
	if len(fm.DecisionMakers) == 0 {
		findings = append(findings, Finding{Severity: SeverityError, Code: "decisionMakersRequired", Field: "decision-makers", Message: "at least one decision-maker is required"})
	}

	if !bytes.Contains(content, []byte(TemplateIDPlaceholder)) {
		findings = append(findings, Finding{
			Severity: SeverityError,
			Code:     "templateMissingIdPlaceholder",
			Field:    "id",
			Target:   TemplateIDPlaceholder,
			Message:  fmt.Sprintf("the template must contain the %s placeholder so new ADRs receive an ID", TemplateIDPlaceholder),
		})
	}
	if !bytes.Contains(content, []byte(TemplateTitlePlaceholder)) {
		findings = append(findings, Finding{
			Severity: SeverityWarning,
			Code:     "templateMissingTitlePlaceholder",
			Field:    "title",
			Target:   TemplateTitlePlaceholder,
			Message:  fmt.Sprintf("the template does not contain the %s placeholder; new ADRs would reuse the literal title", TemplateTitlePlaceholder),
		})
	}
	if !bytes.Contains(content, []byte(TemplateDatePlaceholder)) {
		findings = append(findings, Finding{
			Severity: SeverityWarning,
			Code:     "templateMissingDatePlaceholder",
			Field:    "date",
			Target:   TemplateDatePlaceholder,
			Message:  fmt.Sprintf("the template does not contain the %s placeholder; new ADRs would reuse the literal date", TemplateDatePlaceholder),
		})
	}

	sortFindings(findings)
	return findings
}
