---
id: 5a659577-6d66-4235-a165-539f44a7ca2a
status: accepted
supersededBy: ""
date: 2024-05-23
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Publish integration events through an outbox and a broker

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The outbox worker dispatched directly to handlers, which meant every consumer needed a database connection to the marketplace and a deploy to add a consumer.

Search, analytics, and notifications needed the same events in different runtimes.

## Decision

Keep the transactional outbox as the source of truth and publish events to a broker topic per domain. **Consumers are idempotent and own their offsets**; the outbox row is marked sent only after the broker acknowledges.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Publish directly to the broker in the request | Fewer moving parts | A broker failure rolls back or loses the business event |
| Poll the outbox handlers without a broker | No broker to operate | Every consumer needs database access |

## Consequences

### Positive

- Consumers scale independently of the writer
- One event contract for search, analytics, and notifications

### Negative

- A broker to operate and monitor
- Ordering guarantees differ per topic

### Neutral

- The outbox table stays the recovery point after a broker outage

## Example

```sql
CREATE TABLE outbox (
  id uuid PRIMARY KEY,
  topic text NOT NULL,
  payload jsonb NOT NULL,
  published_at timestamptz
);
```

## Relations

- [Index products from catalog events](index-products-from-catalog-events_4fcb8b60-1ccd-4c40-81dd-74432c1ce0af.md) – The search indexer is one of the broker consumers.
- [Emit clickstream events with schema version two](emit-clickstream-events-with-schema-version-two_282273ec-1d93-4e34-9baa-a806b92a502b.md) – Analytics consumes the same event infrastructure.
