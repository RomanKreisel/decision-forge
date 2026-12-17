---
id: 4cf45c4d-ead1-41ca-aed3-a8f896e3d67f
status: proposed
supersededBy: ""
date: 2026-11-16
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Ship a native iOS buyer app

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A meaningful share of buyers use iOS, where `PWA` push and background behavior are weakest.

## Decision

Proposal: build an iOS buyer app only, reusing the buyer API and design tokens, after the `PWA` proves retention. Do not commit to an Android app in the same project.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| PWA only | One codebase | Weak iOS push and background behavior |
| A cross-platform app for both stores | One mobile codebase | Android work the PWA already covers |

## Consequences

### Positive

- Covers the platform where the PWA is weakest

### Negative

- A second client and release pipeline for one platform
