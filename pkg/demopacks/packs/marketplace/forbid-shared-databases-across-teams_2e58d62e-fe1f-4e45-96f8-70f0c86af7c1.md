---
id: 2e58d62e-fe1f-4e45-96f8-70f0c86af7c1
status: accepted
supersededBy: ""
date: 2024-08-14
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Forbid shared databases across teams

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Two domains read each other tables directly, so a schema change in one broke the other without a contract.

## Decision

Each domain owns its database. Cross-domain reads go through an API or an event, **never through a shared connection or a database view**.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| A shared schema with views per domain | No API work | Schema changes still couple teams |
| One analytics replica everyone reads | Simple data access | Reporting reads become a hidden contract |

## Consequences

### Positive

- Schema changes have one owner
- Contracts are explicit

### Negative

- More APIs and event contracts to build
