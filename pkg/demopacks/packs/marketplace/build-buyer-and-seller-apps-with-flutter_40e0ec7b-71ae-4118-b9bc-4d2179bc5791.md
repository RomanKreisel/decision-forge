---
id: 40e0ec7b-71ae-4118-b9bc-4d2179bc5791
status: rejected
supersededBy: ""
date: 2026-11-03
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Build buyer and seller apps with Flutter

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A Flutter prototype covered both personas and promised one codebase for web and mobile.

## Decision

Do not adopt Flutter. The buyer web needs SSR for SEO, the seller portal reuses web components, and the team already ships the SPA.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Native apps | Best platform integration | Two mobile codebases |

## Consequences

### Positive

- No second UI stack

### Negative

- A native mobile app remains a separate project if funded
