---
id: 39b9c4c0-8605-4221-933d-14da52add3a5
status: accepted
supersededBy: ""
date: 2026-04-19
decision-makers:
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Use fraud scoring from a vendor

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Manual review became the checkout bottleneck, and the team had no consistent threshold for a block.

## Decision

Use a vendor score with a marketplace-owned policy: auto-approve below the low threshold, auto-block above the high threshold, and review the gray zone.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Rules-only scoring | No vendor | Rules go stale and miss linked accounts |
| Manual review for every flag | Human judgment | Does not scale past a few hundred orders a day |

## Consequences

### Positive

- Volume scales without proportional headcount

### Negative

- A vendor decision influences every payment

## Relations

- [Score fraud with a vendor in the first version](score-fraud-with-a-vendor-in-the-first-version_81ca095a-7714-415e-a8a5-ca9b483135e0.md) – Defines the fraud scoring path.
