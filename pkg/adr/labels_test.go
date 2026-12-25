package adr

import (
	"slices"
	"testing"
)

func TestParseLabelsTrimsWhitespace(t *testing.T) {
	a, err := ParseBytes([]byte(`---
id: 11111111-1111-4111-8111-111111111111
status: accepted
date: 2026-12-06
labels:
  - Security
  - " Performance "
---

# Labeled

Body.
`))
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	want := []string{"Security", "Performance"}
	if !slices.Equal(a.Frontmatter.Labels, want) {
		t.Errorf("Labels = %v, want %v", a.Frontmatter.Labels, want)
	}
}

func TestParseWithoutLabelsLeavesNil(t *testing.T) {
	a, err := ParseBytes([]byte(`---
id: 11111111-1111-4111-8111-111111111111
status: accepted
date: 2026-12-06
---

# Unlabeled

Body.
`))
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	if a.Frontmatter.Labels != nil {
		t.Errorf("Labels = %v, want nil", a.Frontmatter.Labels)
	}
}

func TestLintContentRules_LabelsIsModeledKey(t *testing.T) {
	a, err := ParseBytes([]byte(`---
id: 11111111-1111-4111-8111-111111111111
status: proposed
date: 2026-12-06
labels:
  - Security
---

# Labeled

Body.
`))
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	for _, finding := range findingsByCode(lintContentRules(a), "unknownFrontmatterKey") {
		if finding.Field == "labels" {
			t.Fatalf("labels must be a modeled key, got finding %+v", finding)
		}
	}
}
