---
id: 089b5767-4df5-432c-a8ab-045fd9debb47
status: accepted
supersededBy: ""
date: 2026-05-31
decision-makers:
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
---

# Scale reads with Postgres read replicas

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The public API is read-heavy and the primary was spending most of its time serving match pages and schedules.

## Decision

Add one read replica per delivery region and route read-only queries there. Accept bounded replication lag for schedules and keep score writes on the primary only.

## Consequences

### Positive

- Read traffic no longer competes with ingest writes

### Negative

- Replica lag can show a stale schedule briefly
- More database endpoints to configure and monitor

## Relations

- [Run ingest and delivery in two regions](run-ingest-and-delivery-in-two-regions_498e982c-a103-48c0-b67c-e504949aae13.md) – Defines the regional deployment.
