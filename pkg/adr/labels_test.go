package adr

import (
	"bytes"
	"slices"
	"strings"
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

func TestMarshalOmitsAbsentLabels(t *testing.T) {
	a := &ADR{
		Frontmatter: Frontmatter{
			ID:             "11111111-1111-4111-8111-111111111111",
			Status:         "accepted",
			Date:           "2026-12-06",
			DecisionMakers: []RoleMember{{Name: "Test", Email: "test@example.com"}},
		},
		Title: "Unlabeled",
		Body:  "Body.\n",
	}
	data, err := marshalADR(a)
	if err != nil {
		t.Fatalf("marshalADR: %v", err)
	}
	if strings.Contains(string(data), "labels:") {
		t.Errorf("marshalADR output unexpectedly contains labels:\n%s", data)
	}
}

func TestMarshalPreservesLabelsAndUnknownKeys(t *testing.T) {
	input := []byte(`---
id: 11111111-1111-4111-8111-111111111111
status: accepted
date: 2026-12-06
decision-makers:
  - name: Test
    email: test@example.com
notes: ""
labels:
  - Security
  - Performance
customKey: keep me
---

# Labeled

Body.
`)
	a, err := ParseBytes(input)
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	out, err := marshalADR(a)
	if err != nil {
		t.Fatalf("marshalADR: %v", err)
	}
	text := string(out)
	if !strings.Contains(text, "labels:") {
		t.Fatalf("marshalADR dropped labels:\n%s", text)
	}
	if !strings.Contains(text, "customKey: keep me") {
		t.Fatalf("marshalADR dropped an unknown key:\n%s", text)
	}
	if !strings.Contains(text, "- Security") || !strings.Contains(text, "- Performance") {
		t.Fatalf("marshalADR dropped a label value:\n%s", text)
	}
}

func TestMarshalLabelsRoundTripIsByteStable(t *testing.T) {
	input := []byte(`---
id: 11111111-1111-4111-8111-111111111111
status: accepted
date: 2026-12-06
decision-makers:
  - name: Test
    email: test@example.com
notes: ""
labels:
  - Security
  - Performance
---

# Labeled

Body.
`)
	first, err := ParseBytes(input)
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	firstOut, err := marshalADR(first)
	if err != nil {
		t.Fatalf("marshalADR: %v", err)
	}
	second, err := ParseBytes(firstOut)
	if err != nil {
		t.Fatalf("ParseBytes round-trip: %v", err)
	}
	secondOut, err := marshalADR(second)
	if err != nil {
		t.Fatalf("marshalADR round-trip: %v", err)
	}
	if !bytes.Equal(firstOut, secondOut) {
		t.Errorf("labels round-trip is not byte-stable:\n--- first ---\n%s\n--- second ---\n%s", firstOut, secondOut)
	}
}

func TestMarshalPreservesExplicitEmptyLabels(t *testing.T) {
	input := []byte(`---
id: 11111111-1111-4111-8111-111111111111
status: accepted
date: 2026-12-06
labels: []
---

# Empty labels

Body.
`)
	a, err := ParseBytes(input)
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	if len(a.Frontmatter.Labels) != 0 {
		t.Fatalf("Labels = %v, want empty", a.Frontmatter.Labels)
	}
	out, err := marshalADR(a)
	if err != nil {
		t.Fatalf("marshalADR: %v", err)
	}
	if !strings.Contains(string(out), "labels: []") {
		t.Errorf("marshalADR did not preserve the explicit empty labels list:\n%s", out)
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
