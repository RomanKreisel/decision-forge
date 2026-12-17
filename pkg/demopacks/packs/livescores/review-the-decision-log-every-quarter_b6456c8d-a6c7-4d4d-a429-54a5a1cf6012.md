---
id: b6456c8d-a6c7-4d4d-a429-54a5a1cf6012
status: accepted
supersededBy: ""
date: 2026-10-29
decision-makers:
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
  - name: Data
    email: data@united-federation-of-plants.example
    stance: agree
---

# Review the decision log every quarter

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Several accepted ADRs described systems that no longer existed, and superseded chains were missing their successors.

## Decision

Review every accepted ADR once a quarter, mark obsolete ones deprecated, and close supersession gaps. Assign the review to the architecture review owner.

## Consequences

### Positive

- The corpus stays trustworthy for search and onboarding

### Negative

- A recurring maintenance cost
