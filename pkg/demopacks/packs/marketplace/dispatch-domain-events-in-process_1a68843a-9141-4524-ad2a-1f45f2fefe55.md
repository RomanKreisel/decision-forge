---
id: 1a68843a-9141-4524-ad2a-1f45f2fefe55
status: superseded
supersededBy: "dispatch-outbox-rows-with-a-background-worker_95d35ca0-0b35-494b-8d69-a79998f4912c.md"
date: 2024-05-10
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Dispatch domain events in process

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The monolith needed to react to order and catalog changes without direct calls between modules.

## Decision

Publish domain events through an in-process dispatcher synchronously inside the transaction.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| A transactional outbox | Handlers cannot roll back the business operation | At-least-once delivery |
| Direct module calls | Simplest and synchronous | Modules become coupled |

## Consequences

### Positive

- No infrastructure and immediate consistency

### Negative

- A failing handler rolls back the business operation
- No delivery outside the process

## Relations

- [Dispatch outbox rows with a background worker](dispatch-outbox-rows-with-a-background-worker_95d35ca0-0b35-494b-8d69-a79998f4912c.md) – Superseded by this decision.
