---
id: 0a1ab319-a403-48c6-ba85-20bcafd51895
status: accepted
supersededBy: ""
date: 2024-08-01
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Write RFCs for large features before implementation

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Large features started in tickets and only produced an ADR after the design was settled, so architecture feedback arrived too late.

## Decision

Write a short RFC for features that cross two or more domains, then record the resulting decisions as ADRs. Small features go straight to implementation.

## Consequences

### Positive

- Design feedback arrives before code

### Negative

- A second document type to maintain
