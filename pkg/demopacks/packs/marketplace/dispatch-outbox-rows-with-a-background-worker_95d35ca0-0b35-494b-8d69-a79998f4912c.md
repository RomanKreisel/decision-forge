---
id: 95d35ca0-0b35-494b-8d69-a79998f4912c
status: superseded
supersededBy: "publish-integration-events-through-an-outbox-and-a-broker_5a659577-6d66-4235-a165-539f44a7ca2a.md"
date: 2024-05-17
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Dispatch outbox rows with a background worker

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

In-process handlers coupled unrelated modules and could roll back a payment because an email failed.

## Decision

Write integration events to an outbox table in the same transaction and let a background worker dispatch them.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Publish to a broker from the outbox | Consumers scale independently | A broker to operate |
| Change data capture from the database | No dispatcher code | Another platform component and schema coupling |

## Consequences

### Positive

- Business commit is independent of handlers
- Retries are explicit

### Negative

- At-least-once delivery and duplicate handling
- A worker and a table to operate

## Relations

- [Publish integration events through an outbox and a broker](publish-integration-events-through-an-outbox-and-a-broker_5a659577-6d66-4235-a165-539f44a7ca2a.md) – Superseded by this decision.
