---
id: e58abb2b-277e-4aa7-aac7-2a43aacb1936
status: accepted
supersededBy: ""
date: 2025-06-23
decision-makers:
  - name: Isaac
    email: isaac@union.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Separate sponsored results from organic results

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Sponsored listings were mixed into organic results without a label, and buyers distrusted the ordering once they noticed.

## Decision

Render sponsored results in a labeled block above organic results, capped at three per page, and **never let sponsorship change the organic score**.

## Consequences

### Positive

- Advertising is transparent
- Relevance evaluation stays clean

### Negative

- Sponsored blocks reduce organic impressions
