---
id: e4975b62-1efb-4ee8-8300-ba737452a1a8
status: accepted
supersededBy: ""
date: 2024-07-26
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Require two approvals for schema changes

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A migration that dropped a column shipped on a Friday and broke a reporting job nobody had mapped.

## Decision

Require two approvals for migrations that drop or rename columns, including one from the owning data team. Additive migrations need one approval.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| One approval for every migration | Faster routine changes | Destructive changes get only one pair of eyes |
| Automated destructive-change detection only | No review bottleneck | Cannot judge intent |

## Consequences

### Positive

- Destructive changes get a second pair of eyes

### Negative

- Adds latency to a routine migration

## Relations

- [Forbid shared databases across teams](forbid-shared-databases-across-teams_2e58d62e-fe1f-4e45-96f8-70f0c86af7c1.md) – Ownership rules determine the second approver.
