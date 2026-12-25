package adrstore

import (
	"bytes"
	adrdom "github.com/romankreisel/decision-forge/pkg/adr"
	"strings"
	"testing"
)

func TestMarshal_CanonicalLayout(t *testing.T) {
	a := &adrdom.ADR{
		Frontmatter: adrdom.Frontmatter{
			ID:             "11111111-1111-4111-8111-111111111111",
			Status:         "accepted",
			Date:           "2026-06-01",
			DecisionMakers: []adrdom.RoleMember{{Name: "Test User", Email: "test@example.com"}},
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

	a, err := adrdom.ParseBytes(canonical)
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

func TestMarshalOmitsAbsentLabels(t *testing.T) {
	a := &adrdom.ADR{
		Frontmatter: adrdom.Frontmatter{
			ID:             "11111111-1111-4111-8111-111111111111",
			Status:         "accepted",
			Date:           "2026-12-06",
			DecisionMakers: []adrdom.RoleMember{{Name: "Test", Email: "test@example.com"}},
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
	a, err := adrdom.ParseBytes(input)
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
	first, err := adrdom.ParseBytes(input)
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	firstOut, err := marshalADR(first)
	if err != nil {
		t.Fatalf("marshalADR: %v", err)
	}
	second, err := adrdom.ParseBytes(firstOut)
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
	a, err := adrdom.ParseBytes(input)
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
