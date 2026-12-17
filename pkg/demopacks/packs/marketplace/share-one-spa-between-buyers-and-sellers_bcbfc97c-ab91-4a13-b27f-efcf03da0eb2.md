---
id: bcbfc97c-ab91-4a13-b27f-efcf03da0eb2
status: accepted
supersededBy: ""
date: 2026-08-25
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Share one SPA between buyers and sellers

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Seller and buyer flows share auth, design system, and many components, and a second app would duplicate them.

## Decision

Serve both personas from one SPA with separate route trees and lazy-loaded seller modules. Do not fork the design system.

## Consequences

### Positive

- One build and one design system

### Negative

- A buyer-only change still ships the seller bundle metadata
