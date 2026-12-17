---
id: cad0e6b0-3a68-4718-835f-ff398914cabc
status: accepted
supersededBy: ""
date: 2024-07-19
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Require ADRs for cross-team contracts

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Two teams changed the same event payload in one week and broke each other in production.

## Decision

Require an accepted ADR before changing a shared event schema, a public API, or a cross-domain database contract. Local implementation choices stay in pull requests.

## Consequences

### Positive

- Shared contracts have a written owner and rationale

### Negative

- A documentation step for contract changes
