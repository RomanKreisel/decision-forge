---
id: 46cdc315-21cb-4c9c-a787-a1516f29c08c
status: accepted
supersededBy: ""
date: 2025-03-19
decision-makers:
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
---

# Key ingest by the vendor event id for idempotency

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The vendor retries deliveries after timeouts, and the first prototype occasionally double-counted a goal.

## Decision

Use the vendor event id as the idempotency key. Reject duplicates at the ingest boundary and keep a short-lived seen set plus a unique constraint in the event table.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Deduplicate on match, minute, and score | No vendor key dependency | Two genuine events can collide |
| Best-effort dedupe in memory | No storage cost | Retries after a restart duplicate events |

## Consequences

### Positive

- Retries cannot duplicate score changes

### Negative

- A vendor id change requires a migration and replay plan

## Relations

- [Publish score corrections as timestamped updates](publish-score-corrections-as-timestamped-updates_cdfe13c4-9361-430a-a8b7-d91559ed7854.md) – Duplicate suppression makes corrections safe to publish.
- [Normalize vendor events into one internal schema](normalize-vendor-events-into-one-internal-schema_c38153de-2b0e-48b6-8f90-4795537a01c4.md) – Defines the internal event contract.
