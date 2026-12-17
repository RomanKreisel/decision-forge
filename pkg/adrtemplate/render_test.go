package adrtemplate

import (
	"strings"
	"testing"
)

func TestRender_ReplacesAllTokens(t *testing.T) {
	tmpl := []byte(`---
id: "<uuid-v4>"
title: "<concise statement of what was decided>"
status: "<status>"
date: <YYYY-MM-DD>
decision-makers:
  - name: "<Full Name>"
    email: "<email@example.com>"

---

## Context

Body text.
`)

	rendered := Render(tmpl, []Replacement{
		{"<uuid-v4>", "11111111-1111-4111-8111-111111111111"},
		{"<concise statement of what was decided>", "My Decision"},
		{"<status>", "proposed"},
		{"<YYYY-MM-DD>", "2026-06-22"},
	})

	s := string(rendered)

	if strings.Contains(s, "<uuid-v4>") {
		t.Error("rendered content still contains <uuid-v4>")
	}
	if strings.Contains(s, "<concise statement of what was decided>") {
		t.Error("rendered content still contains title placeholder")
	}
	if strings.Contains(s, "<status>") {
		t.Error("rendered content still contains <status>")
	}
	if strings.Contains(s, "<YYYY-MM-DD>") {
		t.Error("rendered content still contains <YYYY-MM-DD>")
	}

	if !strings.Contains(s, "11111111-1111-4111-8111-111111111111") {
		t.Error("rendered content missing UUID value")
	}
	if !strings.Contains(s, "My Decision") {
		t.Error("rendered content missing title value")
	}
	if !strings.Contains(s, "proposed") {
		t.Error("rendered content missing status value")
	}
	if !strings.Contains(s, "2026-06-22") {
		t.Error("rendered content missing date value")
	}
}

func TestRender_PreservesOtherPlaceholders(t *testing.T) {
	tmpl := []byte(`---
id: "<uuid-v4>"
title: "<concise statement of what was decided>"
status: "<status>"
date: <YYYY-MM-DD>
decision-makers:
  - name: "<Full Name>"
    email: "<email@example.com>"

notes: |
  <optional notes, references, or links>
---

## Context
`)

	rendered := Render(tmpl, []Replacement{
		{Token: "<uuid-v4>", Value: "11111111-1111-4111-8111-111111111111"},
		{Token: "<concise statement of what was decided>", Value: "My Decision"},
		{Token: "<status>", Value: "proposed"},
		{Token: "<YYYY-MM-DD>", Value: "2026-06-22"},
	})

	s := string(rendered)

	if !strings.Contains(s, "<Full Name>") {
		t.Error("rendered content should preserve <Full Name> placeholder")
	}
	if !strings.Contains(s, "<email@example.com>") {
		t.Error("rendered content should preserve <email@example.com> placeholder")
	}
	if !strings.Contains(s, "<optional notes, references, or links>") {
		t.Error("rendered content should preserve notes placeholder")
	}
}

func TestRender_PreservesBodyContent(t *testing.T) {
	tmpl := []byte(`---
id: "<uuid-v4>"
title: "<concise statement of what was decided>"
status: "<status>"
date: <YYYY-MM-DD>
---

## Context

Context text.

## Decision

Decision text.

## Alternatives Considered

| Alternative | Pros | Cons |
|---|---|---|
| A | good | bad |

## Consequences

### Positive

- Good.

## Relations

- [link](other_00000000-0000-4000-8000-000000000000.md) - Related
`)

	rendered := Render(tmpl, []Replacement{
		{Token: "<uuid-v4>", Value: "11111111-1111-4111-8111-111111111111"},
		{Token: "<concise statement of what was decided>", Value: "My Decision"},
		{Token: "<status>", Value: "proposed"},
		{Token: "<YYYY-MM-DD>", Value: "2026-06-22"},
	})

	s := string(rendered)

	sections := []string{"## Context", "## Decision", "## Alternatives Considered", "## Consequences", "### Positive", "## Relations"}
	for _, section := range sections {
		if !strings.Contains(s, section) {
			t.Errorf("rendered content missing section %q", section)
		}
	}
}

func TestRender_AgainstEmbeddedContent(t *testing.T) {
	rendered := Render(Content, []Replacement{
		{Token: "<uuid-v4>", Value: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"},
		{Token: "<concise statement of what was decided>", Value: "Rendered Title"},
		{Token: "<status>", Value: "accepted"},
		{Token: "<YYYY-MM-DD>", Value: "2026-06-22"},
	})

	s := string(rendered)

	if strings.Contains(s, "<uuid-v4>") || strings.Contains(s, "<concise") || strings.Contains(s, "<status>") || strings.Contains(s, "<YYYY-MM-DD>") {
		t.Error("embedded template render has unreplaced tokens")
	}
	if !strings.Contains(s, "Rendered Title") {
		t.Error("embedded template render missing title value")
	}
	if !strings.Contains(s, "accepted") {
		t.Error("embedded template render missing status value")
	}
}
