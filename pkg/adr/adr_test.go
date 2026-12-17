package adr

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adrtemplate"
)

func writeADRFile(t *testing.T, dir, slug, id, title, status, date string) {
	t.Helper()
	content := fmt.Sprintf(`---
id: "%s"
status: "%s"
supersededBy: ""
date: %s
decision-makers:
  - name: "Roman Kreisel"
    email: "mail@romankreisel.de"

---

# %s

## Context

Some context about %s.

## Decision

We decided to %s.

## Alternatives Considered

| Alternative | Pros | Cons |
|---|---|---|
| Option A | Fast | Limited |

## Consequences

### Positive

- Good things happen.

### Negative

- Some trade-offs.

### Neutral

- Side effects.

## Relations

- [related-adr](some-adr_00000000-0000-4000-8000-000000000000.md) - Related
`, id, status, date, title, title, title)
	filename := slug + "_" + id + ".md"
	if err := os.WriteFile(filepath.Join(dir, filename), []byte(content), 0644); err != nil {
		t.Fatalf("WriteFile %s: %v", filename, err)
	}
}

func setupOrgDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	templatesDir := filepath.Join(dir, "templates")
	os.MkdirAll(templatesDir, 0755)
	os.WriteFile(filepath.Join(templatesDir, "adr-template.md"), adrtemplate.Content, 0644)

	os.WriteFile(filepath.Join(dir, "organization-config.yml"),
		[]byte("templates:\n  - name: \"Default ADR template\"\n    path: \"templates/adr-template.md\"\n"), 0644)

	writeADRFile(t, dir, "go-for-backend-and-cli", "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b", "Go for Backend and CLI", "accepted", "2026-05-16")
	writeADRFile(t, dir, "angular-with-signals-for-frontend", "8a0de2ea-df9c-42b1-9d8f-a018989b425f", "Angular with Signals for Frontend", "proposed", "2026-06-01")
	writeADRFile(t, dir, "cli-scope-and-local-server-pattern", "1ca8b748-a82e-4a23-8366-1e787956989d", "CLI Scope and Local Server Pattern", "proposed", "2026-06-12")
	writeADRFile(t, dir, "some-adr", "00000000-0000-4000-8000-000000000000", "Some ADR", "accepted", "2026-05-10")

	os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Architecture Decision Records\n\nThis directory contains ADRs.\n"), 0644)

	return dir
}

func TestParse_RealisticADR(t *testing.T) {
	dir := setupOrgDir(t)
	path := filepath.Join(dir, "go-for-backend-and-cli_1b44c84e-f70e-4d73-8d91-bbc97dca6e9b.md")

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	adr, err := ParseBytes(data)
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}

	if adr.Frontmatter.ID != "1b44c84e-f70e-4d73-8d91-bbc97dca6e9b" {
		t.Errorf("ID = %q", adr.Frontmatter.ID)
	}
	if adr.Title != "Go for Backend and CLI" {
		t.Errorf("Title = %q", adr.Title)
	}
	if adr.Frontmatter.Status != "accepted" {
		t.Errorf("Status = %q", adr.Frontmatter.Status)
	}
	if adr.Frontmatter.Date != "2026-05-16" {
		t.Errorf("Date = %q", adr.Frontmatter.Date)
	}
	if len(adr.Frontmatter.DecisionMakers) != 1 {
		t.Fatalf("DecisionMakers len = %d", len(adr.Frontmatter.DecisionMakers))
	}
	p := adr.Frontmatter.DecisionMakers[0]
	if p.Name != "Roman Kreisel" {
		t.Errorf("Decision maker Name = %q", p.Name)
	}
	if p.Email != "mail@romankreisel.de" {
		t.Errorf("Decision maker Email = %q", p.Email)
	}
	if adr.Body == "" {
		t.Error("Body is empty")
	}
	if !strings.Contains(adr.Body, "## Context") {
		t.Error("Body missing Context section")
	}
	if !strings.Contains(adr.Body, "## Decision") {
		t.Error("Body missing Decision section")
	}
}

func TestParse_EmbeddedTemplate(t *testing.T) {
	adr, err := ParseBytes([]byte(adrtemplate.Content))
	if err != nil {
		t.Fatalf("ParseBytes embedded template: %v", err)
	}

	if adr.Frontmatter.ID != "<uuid-v4>" {
		t.Errorf("ID = %q, want placeholder", adr.Frontmatter.ID)
	}
	if adr.Title != "<concise statement of what was decided>" {
		t.Errorf("Title = %q, want placeholder", adr.Title)
	}
	if adr.Frontmatter.Status != "<status>" {
		t.Errorf("Status = %q, want placeholder", adr.Frontmatter.Status)
	}
}

func TestParse_NoFrontmatter(t *testing.T) {
	content := []byte("# Just a markdown file\n\nNo frontmatter here.\n")

	_, err := ParseBytes(content)
	if err == nil {
		t.Fatal("ParseBytes should fail for content without frontmatter")
	}
}

func TestParse_DashesInsideBlockScalar(t *testing.T) {
	content := []byte("---\nid: \"33333333-3333-4333-8333-333333333333\"\nstatus: \"proposed\"\ndate: 2026-06-01\nnotes: |\n  Some notes with ---\n  and more text\n---\n\n# Test\n\n## Context\n\nBody.\n")

	adr, err := ParseBytes(content)
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}

	if adr.Frontmatter.ID != "33333333-3333-4333-8333-333333333333" {
		t.Errorf("ID = %q", adr.Frontmatter.ID)
	}
	if !strings.Contains(adr.Frontmatter.Notes, "---") {
		t.Errorf("Notes should contain '---' from block scalar, got %q", adr.Frontmatter.Notes)
	}
	if !strings.Contains(adr.Body, "## Context") {
		t.Error("Body missing Context section")
	}
}

func TestParse_MissingClosingDelimiter(t *testing.T) {
	content := []byte("---\nid: \"test\"\n")

	_, err := ParseBytes(content)
	if err == nil {
		t.Fatal("ParseBytes should fail for unclosed frontmatter")
	}
}

func TestParse_PreservesBodyContent(t *testing.T) {
	content := []byte("---\nid: \"22222222-2222-4222-8222-222222222222\"\nstatus: \"proposed\"\ndate: 2026-06-01\ndecision-makers:\n  - name: \"Test\"\n    email: \"test@test.com\"\n\n---\n\n# Test\n\n## Context\n\nBody text here.\n")

	adr, err := ParseBytes(content)
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}

	if !strings.Contains(adr.Body, "## Context") {
		t.Error("Body missing Context section")
	}
	if !strings.Contains(adr.Body, "Body text here.") {
		t.Error("Body missing text content")
	}
	if strings.Contains(adr.Body, "# Test") {
		t.Error("Body must not contain the H1 title line")
	}
}

func TestParse_NoH1(t *testing.T) {
	content := []byte("---\nid: \"22222222-2222-4222-8222-222222222222\"\nstatus: \"proposed\"\ndate: 2026-06-01\ndecision-makers:\n  - name: \"Test\"\n    email: \"test@test.com\"\n\n---\n\n## Context\n\nNo title here.\n")

	adr, err := ParseBytes(content)
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	if adr.Title != "" {
		t.Errorf("Title = %q, want empty", adr.Title)
	}
	if findings := Validate(adr); len(findings) == 0 {
		t.Error("expected titleRequired finding for body without H1")
	}
}

func TestParse_TitleNotFirstLine(t *testing.T) {
	content := []byte("---\nid: \"22222222-2222-4222-8222-222222222222\"\nstatus: \"proposed\"\ndate: 2026-06-01\ndecision-makers:\n  - name: \"Test\"\n    email: \"test@test.com\"\n\n---\n\nIntro text.\n\n# Late Title\n\n## Context\n\nBody.\n")

	adr, err := ParseBytes(content)
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	if adr.Title != "" {
		t.Errorf("Title = %q, want empty when the H1 is not the first body line", adr.Title)
	}
	if findings := Validate(adr); len(findings) == 0 {
		t.Error("expected titleRequired finding when the H1 is not first")
	}
}

func TestValidate_MultipleH1(t *testing.T) {
	adr := &ADR{
		Frontmatter: Frontmatter{
			ID:             "11111111-1111-4111-8111-111111111111",
			Status:         "accepted",
			Date:           "2026-06-01",
			DecisionMakers: []RoleMember{{Name: "Test", Email: "test@test.com"}},
		},
		Title: "First",
		Body:  "## Context\n\n# Second\n\nBody.\n",
	}

	findings := Validate(adr)
	found := false
	for _, f := range findings {
		if f.Code == "titleMultiple" {
			found = true
		}
	}
	if !found {
		t.Error("expected titleMultiple finding for a second H1 in the body")
	}
}

func TestValidate_H1InCodeFenceIsIgnored(t *testing.T) {
	adr := &ADR{
		Frontmatter: Frontmatter{
			ID:             "11111111-1111-4111-8111-111111111111",
			Status:         "accepted",
			Date:           "2026-06-01",
			DecisionMakers: []RoleMember{{Name: "Test", Email: "test@test.com"}},
		},
		Title: "First",
		Body:  "```markdown\n# Example heading\n```\n",
	}

	for _, f := range Validate(adr) {
		if f.Code == "titleMultiple" {
			t.Errorf("H1 inside a code fence must not count as a second title: %s", f.Message)
		}
	}
}

func TestMarshal_CanonicalLayout(t *testing.T) {
	a := &ADR{
		Frontmatter: Frontmatter{
			ID:             "11111111-1111-4111-8111-111111111111",
			Status:         "accepted",
			Date:           "2026-06-01",
			DecisionMakers: []RoleMember{{Name: "Test User", Email: "test@example.com"}},
		},
		Title: "Test Decision",
		Body:  "## Context\n\nBody.\n",
	}

	data, err := marshalADR(a)
	if err != nil {
		t.Fatalf("marshalADR: %v", err)
	}

	want := `---
id: 11111111-1111-4111-8111-111111111111
status: accepted
supersededBy: ""
date: 2026-06-01
decision-makers:
  - name: Test User
    email: test@example.com
notes: ""
---

# Test Decision

## Context

Body.
`
	if string(data) != want {
		t.Errorf("marshalADR output mismatch:\n--- got ---\n%s\n--- want ---\n%s", data, want)
	}
}

func TestMarshal_RoundTripByteStable(t *testing.T) {
	canonical := []byte(`---
id: 11111111-1111-4111-8111-111111111111
status: superseded
supersededBy: new-decision_22222222-2222-4222-8222-222222222222.md
date: 2026-06-01
decision-makers:
  - name: Test User
    email: test@example.com
notes: |
  Some notes.
  More notes.
---

# Test Decision

## Context

Body text.

## Relations

- [New](new-decision_22222222-2222-4222-8222-222222222222.md)
`)

	a, err := ParseBytes(canonical)
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}

	out, err := marshalADR(a)
	if err != nil {
		t.Fatalf("marshalADR: %v", err)
	}
	if string(out) != string(canonical) {
		t.Errorf("round-trip altered bytes:\n--- got ---\n%s\n--- want ---\n%s", out, canonical)
	}
}

func TestParse_ToleratesBOMAndCRLF(t *testing.T) {
	content := []byte("\uFEFF---\r\nid: \"22222222-2222-4222-8222-222222222222\"\r\nstatus: \"proposed\"\r\ndate: 2026-06-01\r\ndecision-makers:\r\n  - name: \"Test\"\r\n    email: \"test@test.com\"\r\n\r\n---\r\n\r\n# Title\r\n\r\nBody.\r\n")

	a, err := ParseBytes(content)
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	if a.Title != "Title" {
		t.Errorf("Title = %q, want 'Title'", a.Title)
	}
	if !strings.Contains(a.Body, "Body.") {
		t.Errorf("Body = %q, want it to contain 'Body.'", a.Body)
	}
}
