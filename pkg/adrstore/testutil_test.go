package adrstore

import (
	"fmt"
	"os"
	"path/filepath"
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
