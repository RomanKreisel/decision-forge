---
id: a2688013-3659-4ab4-8e40-7c9fc5f66330
status: rejected
supersededBy: ""
date: 2024-06-30
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Use event sourcing for the whole domain

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

An event-sourced core was proposed so every state could be replayed. Most of the domain is simple CRUD over seller-owned records.

## Decision

Do not event-source the whole domain. Use an append-only ledger only where money requires it; other modules store current state and emit integration events.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Event sourcing everywhere | Full audit and replay | Projections, versioning, and migration burden for CRUD data |

## Consequences

### Positive

- The team avoids projection and replay infrastructure for catalog data

### Negative

- Some history is only visible in audit logs

## Relations

- [Derive balances from the ledger](derive-balances-from-the-ledger_dad32e5f-2582-486a-8e51-e5e8ae1e314e.md) – Defines the money model this decision relies on.
